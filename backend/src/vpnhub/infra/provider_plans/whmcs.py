"""Общий парсер витрин WHMCS (`cart.php?gid=N`, `/store/<группа>`) — биллинга большинства хостеров.

Тема корзины `standard_cart` рендерит товары группы на сервере одинаково у всех: имя — `#productN-name`,
описание (характеристики списком или строками) — до `#productN-price`, цена и цикл — в `#productN-price`
(«Starting from $5.00 USD Monthly», «Начиная от 2383.00₸ ежемесячно», «Desde $6,000CLP Mensualmente»),
остаток — `<span class="qty">0 Available</span>`. Вторая распространённая тема, Lagom 2, кладёт товар в
`<div class="package" id="productN">`: имя — `.package-title`, цена — `.package-price`, характеристики —
`.package-body`. Поэтому новый WHMCS-провайдер — это только конфиг витрин (`WhmcsPage`: URL группы, её
локация, валюта по умолчанию), а разбор общий.

Характеристики в описании пишут вольно («1 vCPU Core», «2 ядра», «1024MB» + «RAM» отдельной строкой,
«Traffic:» + «1 TB»), поэтому строки описания склеиваются в пары «значение + подпись» и разбираются по
ключевым словам на нескольких языках. Годовые/квартальные цены приводятся к месяцу (сервер в панели
тарифицируется помесячно), а цикл дописывается к имени тарифа.
"""

from __future__ import annotations

import asyncio
import html as html_lib
import re
import urllib.error
from collections.abc import Iterator, Mapping, Sequence
from dataclasses import dataclass, field
from decimal import ROUND_HALF_UP, Decimal, InvalidOperation
from typing import Any, NamedTuple

import structlog

from .common import (
    _quantity_gb,
    _speed_mbps,
    _storage_type_from_text,
    _traffic_tb_any,
    checked_pages,
    make_plan,
    slugify,
    sort_plans,
)
from .http import _fetch_browser_url, page_gone

log = structlog.get_logger(__name__)

_TIMEOUT = 10.0
_CONCURRENCY = 6


@dataclass(frozen=True)
class WhmcsPage:
    """Витрина (группа товаров) WHMCS и то, чего нет в самой разметке."""

    url: str
    region: str  # локация группы, как её покажет панель («Vienna, Austria»)
    country: str = ""  # ISO-код страны локации
    currency: str = ""  # валюта, если в цене только символ («$» у чилийских хостеров — это CLP)
    disk_type: str = ""  # тип диска, если описание его не называет
    # группа с товарами в разных локациях: фрагмент имени или описания товара → (локация, ISO-код);
    # первое совпадение по имени, затем по описанию, иначе — region/country группы
    regions: Mapping[str, tuple[str, str]] = field(default_factory=dict)


_TAG_RE = re.compile(r"<[^>]+>")
_BREAK_RE = re.compile(r"(?i)<\s*/?\s*(?:br|li|p|div|tr|td|h\d|ul)\b[^>]*>")
_NAME_RE = re.compile(r'id="product(\d+)-name"[^>]*>(.*?)</', re.S)
_QTY_RE = re.compile(r'class="qty"[^>]*>\s*(\d+)')
_LAGOM_RE = re.compile(r'<div class="package\b[^"]*" id="product\d+"')
_LAGOM_TITLE_RE = re.compile(r'class="package-title"[^>]*>(.*?)</', re.S)
_LAGOM_PRICE_RE = re.compile(r'class="package-price"[^>]*>(.*?)class="package-body"', re.S)
_LAGOM_BODY_RE = re.compile(r'class="package-body"[^>]*>(.*?)class="package-footer', re.S)
_DIGIT_RE = re.compile(r"\d")

_RAM_RE = re.compile(r"\b(?:ram|memory|mem[oó]ria|mem|ddr[345])\b|памят|озу|оперативн|arbeitsspeicher|mémoire", re.I)
# между числом и «ядрами» бывают тип и модель: «2 Shared Intel Xeon CPU Cores», «1x AMD Ryzen vCPU»
# (у бренда может стоять модель: «2 Intel Xeon E5 cores»), а число не должно быть хвостом модели («E5 cores»)
_CPU_BRAND = r"(?:shared|dedicated|physical|virtual|intel|amd|xeon|epyc|ryzen|milan|genoa|turin)"
_CPU_WORDS = rf"(?:{_CPU_BRAND}(?:\s+[a-z]{{0,2}}\d[\w-]*)?\s+){{0,4}}"
_CPU_RE = re.compile(
    rf"(?<![\w.,])(\d+)\s*(?:x\s*)?{_CPU_WORDS}"
    r"(?:v?cpu|v?cores?|vcore|ядр|ядер|процессор|cpu virtual|n[uú]cleos?|kerne)"
    r"|\b(?:v?cpu|cores?)\s*[:\-]?\s*(\d+)\b"
    r"|(\d+)\s*x\s*\d+(?:[.,]\d+)?\s*ghz"  # «1x2.1Ghz - 3.9Ghz CPU»
    r"|(\d+)\s*\*\s*\d+\s*[мг]гц",  # «Процессор - 1*2900 МГц»
    re.I,
)
_DISK_RE = re.compile(r"ssd|nvme|hdd|disk|storage|almacenamiento|espacio|hard drive|space|диск|накопител", re.I)
_TRAFFIC_RE = re.compile(r"bandwidth|traffic|transfer|transferencia|tr[aá]fego|tr[aá]fico|трафик", re.I)
_UNMETERED_RE = re.compile(r"unmetered|unlimited|ilimitad|безлимит|без огранич", re.I)
_PORT_RE = re.compile(r"\d\s*(?:[mg]bps|[mg]bit|[мг]бит)", re.I)
_MONTHLY_QUOTA_RE = re.compile(r"monthly|per month|/\s*mo(?:nth)?\b|в месяц|/\s*мес|mensal|mensual", re.I)
_GIGAS_RE = re.compile(r"(\d+(?:[.,]\d+)?)\s*gigas?\b", re.I)
_ROUND_MB_RE = re.compile(r"(\d+)000\s*(?:mb|мб)\b", re.I)  # «4000 МБ» у продавца — это 4 ГБ, а не 3,91

# валюта: явный код в тексте цены надёжнее символа
# код валюты может прилипать к числу («$6,000CLP»), поэтому границы — «не буква», а не \b
_CODE_RE = re.compile(
    r"(?<![A-Za-z])(USD|EUR|GBP|RUB|KZT|UAH|BYN|CLP|BRL|MXN|ARS|COP|PEN|INR|CNY|HKD|SGD|JPY|AUD|CAD|CHF|PLN|CZK|TRY"
    r"|ZAR|NZD|GEL|AZN|AMD|KGS|UZS|MDL|MNT|IDR|VND|THB|KRW|AED|SAR|HUF|RON|RSD|SEK|NOK|DKK)"
    r"(?![A-Za-z])"
)
_SYMBOLS: Mapping[str, str] = {
    "R$": "BRL",
    "руб": "RUB",
    "₾": "GEL",
    "€": "EUR",
    "£": "GBP",
    "₸": "KZT",
    "₮": "MNT",
    "₽": "RUB",
    "₴": "UAH",
    "₹": "INR",
    "$": "USD",
}
_NUMBER_RE = re.compile(r"\d[\d\s.,]*\d|\d")

# цикл оплаты → во сколько месяцев он; «одноразовые»/бесплатные товары пропускаем
_CYCLES: tuple[tuple[re.Pattern[str], int, str], ...] = (
    (re.compile(r"triennial|3 years|трёхлет|трехлет", re.I), 36, "3y"),
    (re.compile(r"biennial|2 years|двухлет", re.I), 24, "2y"),
    (re.compile(r"semi-?annual|6 months|полугод|semestral", re.I), 6, "6m"),
    (re.compile(r"annual|yearly|/\s*yr|/\s*year|годов|ежегод|anual|jährlich", re.I), 12, "yearly"),
    (re.compile(r"quarter|3 months|квартал|trimestral", re.I), 3, "quarterly"),
    (re.compile(r"month|/\s*mo\b|ежемесяч|месяц|/\s*мес|mensual|mensal|monatlich", re.I), 1, ""),
)


def _text(fragment: str) -> str:
    return re.sub(r"\s+", " ", html_lib.unescape(_TAG_RE.sub(" ", fragment))).strip()


def _segments(fragment: str) -> list[str]:
    return [s for s in (_text(p) for p in _BREAK_RE.split(fragment)) if s]


def _value_then_label(cur: str, nxt: str) -> bool:  # «1024MB» + «RAM» (но не + «Traffic:» следующего значения)
    short = len(cur) <= 20 and len(nxt) <= 24
    return short and bool(_DIGIT_RE.search(cur)) and not _DIGIT_RE.search(nxt) and not nxt.endswith(":")


def _label_then_value(cur: str, nxt: str) -> bool:  # «Traffic:» + «1 TB»
    return cur.endswith(":") and len(cur) <= 24 and not _DIGIT_RE.search(cur) and bool(_DIGIT_RE.search(nxt))


def _spec_lines(segments: Sequence[str]) -> list[str]:
    """Склеить «значение» и «подпись», если тема разносит их по строкам: «1024MB»+«RAM», «Traffic:»+«1 TB».

    Клеим только короткое «голое» значение с короткой подписью без цифр (и подпись с двоеточием со
    следующим значением) — самодостаточные строки вроде «Almacenamiento 100 GB SSD» не трогаем.
    """
    out: list[str] = []
    i = 0
    while i < len(segments):
        cur = segments[i]
        nxt = segments[i + 1] if i + 1 < len(segments) else ""
        if nxt and (_value_then_label(cur, nxt) or _label_then_value(cur, nxt)):
            out.append(f"{cur} {nxt}")
            i += 2
        else:
            out.append(cur)
            i += 1
    return out


def _gb(line: str) -> float | None:
    if m := _GIGAS_RE.search(line):
        return float(m.group(1).replace(",", "."))
    if (m := _ROUND_MB_RE.search(line)) and _quantity_gb(line) == _quantity_gb(m.group(0)):
        return int(m.group(1))
    return _quantity_gb(line)


def _product_region(page: WhmcsPage, name: str, description: str) -> tuple[str, str]:
    for text in (name, description):
        low = text.lower()
        if found := next((loc for key, loc in page.regions.items() if key.lower() in low), None):
            return found
    return page.region, page.country


@dataclass
class _Specs:
    cpu: int | None = None
    ram_gb: float | None = None
    disk_gb: float | None = None
    disk_type: str = ""
    traffic_tb: float | None = None
    traffic_seen: bool = False
    port_mbps: int | None = None
    traffic_period: str | None = None  # «2000 GB Monthly Bandwidth», «1 TB/mo» — квота за месяц


def _parse_specs(lines: Sequence[str]) -> _Specs:
    specs = _Specs()
    for line in lines:
        if specs.cpu is None and (m := _CPU_RE.search(line)):
            specs.cpu = int(next(g for g in m.groups() if g))
            if not _RAM_RE.search(line):  # «1 vCPU with 2 GB DDR4 RAM» — ядра и память одной строкой
                continue
        if specs.ram_gb is None and _RAM_RE.search(line) and not _DISK_RE.search(line):
            specs.ram_gb = _gb(line)
            continue
        if not specs.traffic_seen and _TRAFFIC_RE.search(line):
            specs.traffic_seen = True
            unmetered = bool(_UNMETERED_RE.search(line))
            specs.traffic_tb = None if unmetered else _traffic_tb_any(line)
            if specs.traffic_tb is not None and _MONTHLY_QUOTA_RE.search(line):
                specs.traffic_period = "month"
            if specs.port_mbps is None and _PORT_RE.search(line):  # «200GB @ 100Mbps Bandwidth»
                specs.port_mbps = _speed_mbps(line)
            if not (unmetered and specs.disk_gb is None and _DISK_RE.search(line)):
                continue  # иначе «80GB NVMe Unmetered Bandwidth» — единственное число строки это диск
        if specs.disk_gb is None and _DISK_RE.search(line) and (gb := _gb(line)):
            specs.disk_gb = gb
            specs.disk_type = _storage_type_from_text(line)
            continue
        if specs.port_mbps is None and _PORT_RE.search(line):
            specs.port_mbps = _speed_mbps(line)
    if specs.disk_gb and not specs.disk_type:  # «20GB Disk Space» + ниже «100% SSD RAID Storage»
        specs.disk_type = next((t for t in map(_storage_type_from_text, lines) if t), "")
    return specs


def _number(raw: str) -> Decimal | None:
    s = raw.replace(" ", "").replace(" ", "")
    if "." in s and "," in s:  # последний разделитель — десятичный: 1,234.56 / 1.234,56
        dec = "." if s.rfind(".") > s.rfind(",") else ","
        s = s.replace("," if dec == "." else ".", "").replace(dec, ".")
    elif "," in s:
        s = s.replace(",", ".") if re.search(r",\d{1,2}$", s) else s.replace(",", "")
    elif re.search(r"\.\d{3}$", s) and s.count(".") >= 1:
        s = s.replace(".", "")  # 9.990 — разделитель тысяч (CLP, KZT)
    try:
        amount = Decimal(s)
    except InvalidOperation:
        return None
    return amount if amount.is_finite() else None


_SETUP_RE = re.compile(r"(?<![\d.,])(\d[\d\s.,]*\d|\d)\s*(?:[A-Z]{3}\s*)?(?:setup|установ|подключени|instala)", re.I)
_CENT = Decimal("0.01")


class _Price(NamedTuple):
    monthly: Decimal  # цена за месяц: у многомесячного цикла — цена цикла / месяцев, до сотых
    currency: str
    months: int  # месяцев в опубликованном цикле — он же минимальный срок заказа
    cycle: str  # метка цикла для имени тарифа («yearly»), у месячного — пусто
    setup: Decimal | None = None  # разовая плата за установку, если витрина её показывает


def _parse_price(text: str, default_currency: str) -> _Price | None:
    """Цена, валюта, цикл и плата за установку из текста блока цены."""
    m = _NUMBER_RE.search(text)
    if m is None:
        return None
    amount = _number(m.group(0))
    if not amount or amount <= 0:
        return None
    code = _CODE_RE.search(text)
    currency = code.group(1) if code else ""
    if not currency:
        currency = next((cur for sym, cur in _SYMBOLS.items() if sym in text), "")
        if default_currency and (not currency or currency == "USD"):
            currency = default_currency  # «$» без кода у местного хостера — местная валюта
    if not currency:
        return None
    rest = text[m.end() :]
    # цикл — ближайший к цене: в «€2.54 /mo €30.50/yr» цена помесячная, годовая идёт следом
    setup = _number(found.group(1)) if (found := _SETUP_RE.search(rest)) else None
    cycles = [(hit.start(), months, label) for pattern, months, label in _CYCLES if (hit := pattern.search(rest))]
    if cycles:
        _, months, label = min(cycles)
        monthly = amount if months == 1 else (amount / months).quantize(_CENT, rounding=ROUND_HALF_UP)
        return _Price(monthly, currency, months, label, setup)
    if re.search(r"one ?time|free|бесплатно|единоразов", rest, re.I):
        return None
    return _Price(amount, currency, 1, "", setup)  # цикл не подписан — считаем месячным


@dataclass(frozen=True)
class _Product:
    name: str
    price: str  # текст блока цены
    description: str  # HTML характеристик
    sold_out: bool


def _standard_cart_products(html: str) -> Iterator[_Product]:
    matches = list(_NAME_RE.finditer(html))
    for idx, m in enumerate(matches):
        num, name = m.group(1), _text(m.group(2))
        end = matches[idx + 1].start() if idx + 1 < len(matches) else len(html)
        block = html[html.find(">", m.end()) + 1 : end]  # m.end() стоит на «</» закрывающего тега имени
        price_m = re.search(rf'id="product{num}-price"[^>]*>(.*?)</div>', block, re.S)
        if not name or price_m is None:
            continue
        qty = _QTY_RE.search(html[max(0, m.start() - 200) : m.end() + 400])
        yield _Product(name, _text(price_m.group(1)), block[: price_m.start()], bool(qty and int(qty.group(1)) == 0))


def _lagom_products(html: str) -> Iterator[_Product]:
    starts = [m.start() for m in _LAGOM_RE.finditer(html)]
    for idx, start in enumerate(starts):
        block = html[start : starts[idx + 1] if idx + 1 < len(starts) else len(html)]
        title, price, body = (rx.search(block) for rx in (_LAGOM_TITLE_RE, _LAGOM_PRICE_RE, _LAGOM_BODY_RE))
        if title is None or price is None or body is None or not (name := _text(title.group(1))):
            continue
        qty = _QTY_RE.search(block)
        yield _Product(name, _text(price.group(1)), body.group(1), bool(qty and int(qty.group(1)) == 0))


def parse_whmcs_page(provider_id: str, page: WhmcsPage, html: str) -> list[dict[str, Any]]:
    """Тарифы одной витрины WHMCS (тема `standard_cart` или Lagom 2)."""
    plans: list[dict[str, Any]] = []
    for product in list(_standard_cart_products(html)) or list(_lagom_products(html)):
        name = product.name
        priced = _parse_price(product.price, page.currency)
        lines = _spec_lines(_segments(product.description))
        specs = _parse_specs(lines)
        if priced is None or not specs.cpu or not specs.ram_gb or not specs.disk_gb:
            continue
        region, country = _product_region(page, name, " ".join(lines))
        cycle = priced.cycle
        plans.append(
            make_plan(
                plan_id=f"{provider_id}-{slugify(region)}-{slugify(name)}",
                name=f"{name}{f' ({cycle})' if cycle else ''} · {region.split(',')[0]}",
                region=region,
                country=country,
                cpu=specs.cpu,
                ram_gb=specs.ram_gb,
                disk_gb=int(specs.disk_gb),
                disk_type=specs.disk_type or page.disk_type,
                port_mbps=specs.port_mbps or 0,
                traffic_tb=specs.traffic_tb,
                traffic_known=specs.traffic_seen,
                price=priced.monthly,
                currency=priced.currency,
                source_url=page.url,
                available=not product.sold_out,
                min_term_months=priced.months,
                traffic_period=specs.traffic_period,
                setup_fee=priced.setup,
            )
        )
    return plans


def parse_whmcs_plans(provider_id: str, pages: Mapping[str, str], config: Sequence[WhmcsPage]) -> list[dict[str, Any]]:
    """Тарифы провайдера по всем его витринам (HTML по URL витрины)."""
    by_url = {p.url: p for p in config}
    plans: list[dict[str, Any]] = []
    for url, html in pages.items():
        if (page := by_url.get(url)) is not None:
            plans.extend(parse_whmcs_page(provider_id, page, html))
    return sort_plans(plans)


async def fetch_whmcs_plans(
    provider_id: str, config: Sequence[WhmcsPage], timeout: float = _TIMEOUT
) -> list[dict[str, Any]]:
    """Скачать витрины WHMCS провайдера (с ограничением параллелизма) и вернуть тарифы.

    Витрина, которой больше нет (404/410), просто не даёт тарифов. Любая другая ошибка загрузки — сбой
    источника: не открылась ни одна витрина — исключение, открылась часть — `PartialCatalogError`, чтобы
    каталог не стал молча меньше.
    """
    sem = asyncio.Semaphore(_CONCURRENCY)

    async def load(page: WhmcsPage) -> tuple[str, str | None, bool]:
        async with sem:
            try:
                return page.url, await _fetch_browser_url(page.url, timeout), False
            except (TimeoutError, OSError, UnicodeDecodeError, urllib.error.URLError) as exc:
                log.warning("provider_plans_fetch_failed", provider=provider_id, url=page.url, error=str(exc))
                return page.url, None, not page_gone(exc)

    results = await asyncio.gather(*(load(p) for p in config))
    plans = parse_whmcs_plans(provider_id, {url: html for url, html, _ in results if html}, config)
    return checked_pages(plans, sum(broken for *_, broken in results), len(results))
