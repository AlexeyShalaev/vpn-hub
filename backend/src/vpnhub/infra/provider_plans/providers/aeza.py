"""Витрина виртуальных серверов Aeza: локации × класс CPU (Shared, Dedicated, Promo), без авторизации и заказа.

Состояние страницы (Next.js) содержит цены целыми центами без указания валюты. Часть тарифов
отрисована карточками с «€», по ним проверяем валюту и единицы: без совпадения ничего не публикуем.
"""

from __future__ import annotations

import json
import re
from decimal import Decimal
from html import unescape
from typing import Any

from ..common import SourceFormatError, _norm, make_plan, sort_plans
from ..http import _fetch_url, run_io

_URL = "https://aeza.net/virtual-servers"
_STATE = re.compile(r'<script id="__NEXT_DATA__"[^>]*>(.*?)</script>', re.S)
_ORDER = re.compile(r'<a href="https://my\.aeza\.net/order/vps/(\d{1,9})"[^>]*>(.{1,600}?)</a>', re.S)
_MONTHLY = re.compile(r"€ ?(\d{1,6}\.\d{2}) month")
_DISK = re.compile(r"\bGB (NVMe|SSD|HDD)\b")


def _text(html: str) -> str:
    return _norm(unescape(re.sub(r"<[^>]*>", " ", re.sub(r"<!--.*?-->", "", html, flags=re.S))))


def _shown_prices(html: str) -> dict[int, Decimal]:
    """id тарифа → цена за месяц в евро из отрисованных карточек."""
    shown = {}
    for order in _ORDER.finditer(html):
        if price := _MONTHLY.fullmatch(_text(order[2])):
            shown[int(order[1])] = Decimal(price[1])
    return shown


def _open(node: dict[str, Any]) -> bool:
    return bool(node["isAvailable"]) and not node["payload"].get("isDisabled")


def _euro(cents: object) -> Decimal:
    if not isinstance(cents, int) or isinstance(cents, bool) or cents <= 0:
        raise TypeError("price must be whole cents")
    return Decimal(cents) / 100


def _terms(group: dict[str, Any]) -> tuple[bool, bool | None]:
    """(трафик опубликован как безлимитный, IPv4 входит в цену или неизвестно)."""
    info = group.get("localedPayload") or {}
    text = " ".join(f"{key} {value}" for key, value in info.items())
    return "∞" in text, True if re.search(r"\b1 IPv4 address\b|\bipv4 1 address\b", text) else None


def parse_aeza_plans(html: str) -> list[dict[str, Any]]:
    """Публичные тарифы всех локаций. Нет состояния страницы — пустой список, иное — `SourceFormatError`."""
    state = _STATE.search(html)
    if state is None:
        return []
    shown = _shown_prices(html)
    disks = set(_DISK.findall(_text(html[: state.start()])))
    plans = []
    checked = 0
    try:
        page = json.loads(state[1])["props"]["pageProps"]
        for location in page["locations"]:
            if location["payload"].get("isPrivate"):
                continue
            for group in page["groups"].get(str(location["id"]), []):
                if group["payload"].get("isPrivate"):
                    continue
                unlimited, ipv4 = _terms(group)
                for plan in page["plans"].get(str(group["id"]), []):
                    if not plan["isPublic"]:
                        continue
                    price = _euro(plan["rawPrices"]["month"])
                    if plan["id"] in shown:
                        if shown[plan["id"]] != price:
                            raise SourceFormatError(f"Aeza plan {plan['id']}: card price differs from page state")
                        checked += 1
                    first = plan.get("firstPrices") or {}
                    specs = plan["parameters"]
                    plans.append(
                        make_plan(
                            plan_id=f"aeza-{int(plan['id'])}",
                            name=f"{plan['name']} {group['name']}",
                            region=location["name"],
                            country=location["payload"]["code"],
                            cpu=int(specs["cpu"]),
                            ram_gb=specs["ram"],
                            disk_gb=int(specs["rom"]),
                            disk_type=next(iter(disks)) if len(disks) == 1 else "",
                            port_mbps=int(specs["net"]),
                            traffic_tb=None,
                            traffic_known=unlimited,
                            price=price,
                            promo_price=_euro(first["month"]) if first.get("month") else None,
                            currency="EUR",
                            source_url=_URL,
                            available=_open(location) and _open(group) and bool(plan["isAvailable"]),
                            min_term_months=1,
                            ipv4_included=ipv4,
                        )
                    )
    except (KeyError, TypeError, ValueError, AttributeError) as exc:
        if isinstance(exc, SourceFormatError):
            raise
        raise SourceFormatError("Aeza page state changed format") from exc
    if plans and not checked:
        raise SourceFormatError("Aeza cards do not confirm currency and units")
    return sort_plans(plans)


async def fetch_aeza_plans() -> list[dict[str, Any]]:
    html = await _fetch_url(_URL, 10, redirects=False, deadline=20)
    return await run_io(parse_aeza_plans, html)
