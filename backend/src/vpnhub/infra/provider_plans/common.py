"""Общие нормализаторы и конвертеры для каталогов провайдеров."""

from __future__ import annotations

import math
import re
from collections.abc import Iterable, Mapping
from decimal import Decimal, InvalidOperation
from typing import Any

TIB = 1024**4  # 1 ТБ (бинарно, как в UI: ГБ = 1024³)
_SPACE_RE = re.compile(r"[\s ]+")

Money = Decimal | str | int | float


class SourceFormatError(ValueError):
    """Страница провайдера открылась, но её разметка не совпала с ожидаемой: публиковать нечего."""


class PartialCatalogError(Exception):
    """Часть страниц источника не загрузилась: тарифы есть, но каталог неполный.

    Кэш не принимает такой результат как успешный снимок: при наличии прежнего снимка показывается
    он, без него — частичный список с пометкой `staleReason="partial"`.
    """

    def __init__(self, plans: list[dict[str, Any]], failed: int) -> None:
        super().__init__(f"{failed} source page(s) failed")
        self.plans = plans
        self.failed = failed


def checked_pages(plans: list[dict[str, Any]], failed: int, total: int) -> list[dict[str, Any]]:
    """Итог многостраничного источника: ни одной страницы — ошибка, часть страниц — `PartialCatalogError`."""
    if failed and failed >= total:
        raise ConnectionError(f"none of {total} source page(s) loaded")
    if failed:
        raise PartialCatalogError(plans, failed)
    return plans


def decimal_text(value: Money) -> str:
    """Точная десятичная строка суммы без экспоненты и хвостовых нулей: «4.15», «490», «0.0012».

    float приходит из уже разобранного десятичного текста источника, поэтому берём его кратчайшее
    представление (repr), а не двоичное значение.
    """
    if isinstance(value, bool):
        raise TypeError("money must be a number")
    if isinstance(value, float):
        if not math.isfinite(value):
            raise ValueError("money must be finite")
        value = repr(value)
    try:
        dec = Decimal(value)
    except InvalidOperation as exc:
        raise ValueError(f"not a decimal amount: {value!r}") from exc
    if not dec.is_finite():
        raise ValueError("money must be finite")
    text = format(dec.normalize(), "f")
    return "0" if text in {"-0", "0"} else text


def normalize_plan(plan: dict[str, Any]) -> dict[str, Any]:
    """Общий контракт тарифа на выходе кэша для всех адаптеров.

    `priceDecimal` — точная цена строкой (у адаптеров, которые сами её не дали, — из разобранного
    числа), `portKnown: false` — скорость порта не опубликована (0 — не скорость, а «неизвестно»).
    """
    price = plan.get("price")
    if "priceDecimal" not in plan and isinstance(price, (int, float)) and not isinstance(price, bool):
        plan["priceDecimal"] = decimal_text(price)
    port = plan.get("portMbps")
    if isinstance(port, (int, float)) and port <= 0 and "portKnown" not in plan:
        plan["portKnown"] = False
    return plan


def _norm(text: str) -> str:
    return _SPACE_RE.sub(" ", text.replace("\xa0", " ")).strip()


def _int(text: str) -> int | None:
    if m := re.search(r"\d+", text.replace(" ", "")):
        return int(m.group(0))
    return None


def _tariff_name(text: str) -> str:
    name = _norm(text).replace("- ", "-").replace(" -", "-")
    name = re.sub(r"\s+", " ", name)
    return name.strip()


def _quantity_gb(text: str) -> float | None:
    low = text.lower().replace(",", ".")
    if not (m := re.search(r"(\d+(?:\.\d+)?)\s*(tb|тб|gb|гб|g\b|mb|мб)", low)):
        return None
    value = float(m.group(1))
    unit = m.group(2)
    if unit in {"tb", "тб"}:
        value *= 1024
    elif unit in {"mb", "мб"}:
        value /= 1024
    return int(value) if value.is_integer() else round(value, 2)


def _storage_type_from_text(text: str) -> str:
    up = text.upper()
    if "NVME" in up:
        return "NVMe"
    if "SSD" in up:
        return "SSD"
    if "HDD" in up:
        return "HDD"
    if "SAS" in up:
        return "SAS"
    return ""


def _traffic_tb_any(text: str) -> float | None:
    low = text.lower()
    if "безлим" in low or "unmetered" in low or "unlimited" in low:
        return None
    if m := re.search(r"(\d+(?:[.,]\d+)?)\s*(?:тб|tb)", low):
        tb = float(m.group(1).replace(",", "."))
        return int(tb) if tb.is_integer() else tb
    if m := re.search(r"(\d+(?:[.,]\d+)?)\s*(?:gb|гб)", low):
        tb = float(m.group(1).replace(",", ".")) / 1024
        return int(tb) if tb.is_integer() else round(tb, 3)
    return None


def _speed_mbps(text: str) -> int | None:
    low = text.lower().replace(",", ".")
    if m := re.search(r"(\d+(?:\.\d+)?)\s*(?:gbps|gbit|гбит|гб/с)", low):
        return int(float(m.group(1)) * 1000)
    if m := re.search(r"(\d+(?:\.\d+)?)\s*(?:mbps|mbit|мбит|мб/с|мб|mb)", low):
        return int(float(m.group(1)))
    return None


def _clone_plans(plans: Iterable[Mapping[str, Any]]) -> list[dict[str, Any]]:
    return [dict(p) for p in plans]


def plan_bandwidth_bytes(plan: dict) -> int | None:
    """Квота трафика плана в байтах (None = безлимит/не указано)."""
    tb = plan.get("trafficTb")
    return int(tb * TIB) if tb else None


def make_plan(
    *,
    plan_id: str,
    name: str,
    region: str,
    cpu: int,
    ram_gb: float,
    disk_gb: int,
    disk_type: str,
    port_mbps: int,
    traffic_tb: float | None,
    price: Money,
    currency: str,
    source_url: str,
    period: str = "month",
    available: bool = True,
    country: str = "",
    traffic_known: bool = True,
    renew_price: Money | None = None,
    promo_price: Money | None = None,
    min_term_months: int | None = None,
    setup_fee: Money | None = None,
    vat_included: bool | None = None,
    vat_rate: Money | None = None,
    ipv4_included: bool | None = None,
    ipv4_price: Money | None = None,
    traffic_period: str | None = None,
    cpu_arch: str | None = None,
) -> dict[str, Any]:
    """Тариф в общем формате каталога (см. ProviderPlan во фронтенде).

    `country` — ISO-код страны, если провайдер отдаёт его явно (API облаков): тогда фильтр локаций не
    угадывает страну по названию города. Пусто — фронтенд сводит `region` к стране сам.
    `traffic_known=False` — провайдер квоту трафика не публикует: `trafficTb=None` тогда значит «не указано»,
    а не «безлимит» (флаг уходит в план как `trafficKnown: false`).

    Деньги: `price` остаётся числом для старых клиентов, точная сумма — строкой `priceDecimal`, если
    адаптер передал Decimal или строку. Необязательные условия (продление, промоцена, минимальный срок,
    установка, НДС, IPv4, период трафика, архитектура CPU) попадают в план только известными: `None` —
    источник их не публикует, и это не ноль.
    """
    exact = isinstance(price, (Decimal, str))
    plan: dict[str, Any] = {
        "id": plan_id,
        "name": name,
        "region": region,
        "cpu": cpu,
        "ramGb": int(ram_gb) if float(ram_gb).is_integer() else round(ram_gb, 2),
        "diskGb": disk_gb,
        "diskType": disk_type,
        "portMbps": port_mbps,
        "trafficTb": traffic_tb,
        "price": float(Decimal(price)) if exact else price,
        "currency": currency,
        "period": period,
        "available": available,
        "sourceUrl": source_url,
    }
    if exact:
        plan["priceDecimal"] = decimal_text(price)
    if country:
        plan["country"] = country.upper()
    if traffic_tb is None and not traffic_known:
        plan["trafficKnown"] = False
    money = {"renewPrice": renew_price, "promoPrice": promo_price, "setupFee": setup_fee, "ipv4Price": ipv4_price}
    plan.update({key: decimal_text(value) for key, value in money.items() if value is not None})
    if vat_rate is not None:
        plan["vatRate"] = decimal_text(vat_rate)
    optional = {
        "minTermMonths": min_term_months,
        "vatIncluded": vat_included,
        "ipv4Included": ipv4_included,
        "trafficPeriod": traffic_period,
        "cpuArch": cpu_arch,
    }
    plan.update({key: value for key, value in optional.items() if value is not None})
    return plan


def sort_plans(plans: Iterable[dict[str, Any]]) -> list[dict[str, Any]]:
    """Дедуп по id и стабильный порядок: регион → цена → id (как у остальных каталогов)."""
    by_id: dict[str, dict[str, Any]] = {}
    for plan in plans:
        by_id.setdefault(str(plan["id"]), plan)
    return sorted(
        by_id.values(), key=lambda p: (str(p["region"]).lower(), Decimal(decimal_text(p["price"])), str(p["id"]))
    )


def slugify(text: str) -> str:
    slug = re.sub(r"[^a-z0-9]+", "-", text.lower()).strip("-")
    return slug or text.encode("utf-8").hex()
