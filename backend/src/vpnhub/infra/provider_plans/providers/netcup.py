"""Витрина VPS netcup: пять линеек × локации × срок договора (1, 12, 24 месяца), без авторизации и заказа.

Состояние страницы (Nuxt) содержит цены нетто: без НДС и без IPv4. Карточка показывает итог с НДС и IPv4,
по ним проверяем, что цены по-прежнему нетто, и получаем доплату за IPv4. На странице товара она
названа прямо: `networkingConfiguration` → `ipv4_ipv6`.
"""

from __future__ import annotations

import re
from decimal import Decimal
from typing import Any

from ..common import SourceFormatError, _quantity_gb, make_plan, slugify, sort_plans
from ..http import _fetch_url, run_io
from ..nuxt import find_dict_list, parse_nuxt_payload

_URL = "https://www.netcup.com/en/server/vps"
_CENT = Decimal("0.01")
_MAX_IPV4_CENTS = 500

_CARD_PRICE = re.compile(r'data-test="product-group-card-price">€(\d{1,5}\.\d{2})<')
_CARD_TERM = re.compile(r'data-test="product-group-card-price-info">(\d{1,2}) months? contract period, from monthly<')
_CARD_VAT = re.compile(r'data-test="product-group-card-vat-note">\(incl\. (\d{1,2}(?:\.\d{1,2})?)% VAT\)<')
# «iv» — действующая линейка; остальные товары карточки — снятые варианты без цены для заказа
_PRODUCT = re.compile(r"(?P<title>VPS .{1,40}) iv (?P<term>\d{1,2})M (?P<location>[A-Z]{2,4})")

# код в названии товара → (регион, страна); «EU» — локацию в Европе выбирает netcup
_LOCATIONS = {
    "EU": ("Europe (any location)", ""),
    "NUE": ("Nuremberg", "DE"),
    "VIE": ("Vienna", "AT"),
    "AMS": ("Amsterdam", "NL"),
    "MNZ": ("Manassas", "US"),
    "SIN": ("Singapore", "SG"),
}


def _specs(card: dict[str, Any]) -> tuple[int, float, int, str, bool]:
    """vCPU, RAM, диск, тип диска и «трафик включён» из списка характеристик карточки."""
    lines = [f"{f.get('highlightedText') or ''} {f.get('description') or ''}".strip() for f in card["features"]]
    text = " | ".join(lines)
    cpu = re.search(r"(\d+) vCore\s+\(x86\)", text)
    ram = next((_quantity_gb(line) for line in lines if line.endswith("RAM")), None)
    disk = next(((_quantity_gb(line), line.split()[-1]) for line in lines if re.search(r"\b(SSD|NVMe)$", line)), None)
    if cpu is None or not ram or disk is None or not disk[0]:
        raise SourceFormatError(f"netcup card changed specs: {text[:200]}")
    return int(cpu[1]), ram, int(disk[0]), disk[1], "Traffic included" in lines


def _ipv4_price(shown: list[tuple[Decimal, Decimal]], vat: Decimal) -> Decimal:
    """Доплата за IPv4: единственная прибавка, с которой нетто-цены дают итог всех карточек (до цента)."""

    def error(cents: int) -> Decimal:
        return max(abs((net + cents * _CENT) * (1 + vat / 100) - gross) for net, gross in shown)

    best = min(range(_MAX_IPV4_CENTS), key=error)
    if error(best) > _CENT:
        raise SourceFormatError("netcup card prices do not match the net prices")
    return best * _CENT


def parse_netcup_plans(html: str) -> list[dict[str, Any]]:
    """Все варианты заказа. Нет карточек вовсе — пустой список, карточки изменились — `SourceFormatError`."""
    cards = find_dict_list(parse_nuxt_payload(html), lambda c: "productGroup" in c and "features" in c)
    if not cards:
        return []
    gross = [Decimal(value) for value in _CARD_PRICE.findall(html)]
    terms = [int(value) for value in _CARD_TERM.findall(html)]
    rates = {Decimal(value) for value in _CARD_VAT.findall(html)}
    if not len(cards) == len(gross) == len(terms) or len(rates) != 1:
        raise SourceFormatError("netcup cards changed format")
    vat = rates.pop()

    offers: list[tuple[re.Match[str], Decimal, bool, tuple[int, float, int, str, bool]]] = []
    shown: list[tuple[Decimal, Decimal]] = []
    for card, total, term in zip(cards, gross, terms, strict=True):
        try:
            specs = _specs(card)
            found = [
                (match, Decimal(str(p["price"])), bool(p["availableToOrder"] and not p["soldOut"]))
                for p in card["productGroup"]["products"]
                if (match := _PRODUCT.fullmatch(p["name"])) and match["title"] == card["title"]
            ]
            shown.append((min(net for match, net, _ in found if int(match["term"]) == term), total))
        except (KeyError, TypeError, ValueError, ArithmeticError, AttributeError) as exc:
            raise SourceFormatError("netcup card changed format") from exc
        offers += [(*offer, specs) for offer in found]

    ipv4 = _ipv4_price(shown, vat)
    plans = []
    for match, net, available, (cpu, ram, disk, disk_type, flat) in offers:
        code = match["location"]
        region, country = _LOCATIONS.get(code, (code, ""))
        plans.append(
            make_plan(
                plan_id=f"netcup-{slugify(match[0])}",
                name=f"{match['title']} {match['term']}M",
                region=region,
                country=country,
                cpu=cpu,
                ram_gb=ram,
                disk_gb=disk,
                disk_type=disk_type,
                port_mbps=0,  # 1 или 2,5 Гбит/с в зависимости от локации — только на странице товара
                traffic_tb=None,
                traffic_known=flat and code != "SIN",  # для Сингапура netcup оговаривает другие правила
                price=net,
                currency="EUR",
                source_url=_URL,
                available=available,
                min_term_months=int(match["term"]),
                vat_included=False,
                vat_rate=vat,
                ipv4_included=False if ipv4 else None,
                ipv4_price=ipv4 or None,
                cpu_arch="x86",
            )
        )
    return sort_plans(plans)


async def fetch_netcup_plans() -> list[dict[str, Any]]:
    html = await _fetch_url(_URL, 10, redirects=False, deadline=20)
    return await run_io(parse_netcup_plans, html)
