"""Помесячная витрина MVPS.net для Нидерландов, без авторизации и заказа."""

from __future__ import annotations

import asyncio
import re
from decimal import Decimal
from html import unescape
from typing import Any

from ..common import SourceFormatError, _norm, make_plan
from ..http import _fetch_url, run_io

_URL = "https://www.mvps.net/vps/netherlands"
_LABEL = re.compile(r'<label\s+for="plan(\d{1,8})"[^>]*>')
_PLAN = re.compile(
    r"(VPS [A-Z0-9 -]{1,48}) €(\d{1,5}\.\d{2}) EUR / month CPU Cores: ([1-9]\d{0,2}) "
    r"RAM: ([1-9]\d{0,3}) GB Disk space: ([1-9]\d{0,5}) GB NVMe IPs: \d+ Bandwidth: ([1-9]\d{0,3}) TB"
)


def parse_mvps_plans(html: str) -> list[dict[str, Any]]:
    """Не публикуем частичный результат при смене единиц, валюты или структуры карточки.

    Нет карточек вовсе — пустой список; карточка есть, но не совпала с форматом — `SourceFormatError`.
    """
    plans = []
    port = 1000 if re.search(r"Port:</strong>\s*1 Gbps shared", html) else 0
    for label in _LABEL.finditer(html):
        card, end, _ = html[label.end() : label.end() + 8192].partition("</label>")
        fields = _PLAN.fullmatch(_norm(unescape(re.sub(r"<[^>]*>", " ", card))))
        if not end or not fields:
            raise SourceFormatError(f"MVPS card plan{label[1]} changed format")
        name, amount, cores, ram, disk, traffic = fields.groups()
        plans.append(
            make_plan(
                plan_id=f"mvps-nl-{label[1]}",
                name=name,
                region="Netherlands",
                country="NL",
                cpu=int(cores),
                ram_gb=int(ram),
                disk_gb=int(disk),
                disk_type="NVMe",
                port_mbps=port,
                traffic_tb=int(traffic),
                price=Decimal(amount),
                currency="EUR",
                source_url=_URL,
            )
        )
    return plans


async def fetch_mvps_plans() -> list[dict[str, Any]]:
    """Загрузить только публичный прайс по фиксированному адресу."""
    async with asyncio.timeout(12):
        html = await _fetch_url(_URL, 8, redirects=False)
        return await run_io(parse_mvps_plans, html)
