"""Контракт общего кэша и публичной витрины MVPS.net, без сети."""

from __future__ import annotations

import asyncio
from decimal import Decimal
from typing import Any

import pytest

from vpnhub.infra import provider_plans
from vpnhub.infra.provider_plans.providers import mvps

pytestmark = pytest.mark.unit

_CARD = """
<span><strong>Port:</strong> 1 Gbps shared</span>
<label for="plan18" class="css-label"><div>
<h3>VPS TEST</h3><div><strong>&euro;4.15</strong> EUR / month</div>
<ul>
<li><span>CPU Cores:</span><span>1</span></li>
<li>RAM: 2     GB</li><li>Disk space: 25 GB NVMe</li>
<li>IPs: 1</li><li>Bandwidth: 2 TB</li>
</ul></div></label>
"""


def test_mvps_price_and_identity() -> None:
    (plan,) = mvps.parse_mvps_plans(_CARD)
    assert plan["price"] == Decimal("4.15")
    assert plan["priceDecimal"] == "4.15"
    assert plan["currency"] == "EUR" and plan["country"] == "NL"
    assert plan["portMbps"] == 1000 and plan["trafficTb"] == 2
    assert plan["ramGb"] == 2 and plan["diskGb"] == 25 and plan["cpu"] == 1
    assert plan["id"] == mvps.parse_mvps_plans(_CARD.replace("4.15", "8.00"))[0]["id"]


@pytest.mark.parametrize("bad", ["", "captcha", _CARD[:-12], _CARD + _CARD.replace("/ month", "/ year")])
def test_mvps_skips_unrecognised_format(bad: str) -> None:
    assert mvps.parse_mvps_plans(bad) == []


async def test_mvps_fetch(monkeypatch: pytest.MonkeyPatch) -> None:
    async def get(url: str, timeout: int, *, redirects: bool) -> str:
        assert url == "https://www.mvps.net/vps/netherlands" and timeout <= 10 and not redirects
        return _CARD

    monkeypatch.setattr(mvps, "_fetch_url", get)
    provider_plans.clear_provider_plan_cache("mvps")
    (plan,) = await provider_plans.plans_for("MVPS.net", with_status=True)
    assert plan["price"] == 4.15 and plan["priceDecimal"] == "4.15"
    assert plan["fetchedAt"] > 0 and plan["staleReason"] is None


@pytest.mark.parametrize("src", provider_plans.PLAN_SOURCES, ids=lambda s: s.id)
@pytest.mark.parametrize("reason", ["source_error", "missing_plans", "empty", "malformed"])
async def test_catalog_refresh(src: provider_plans.PlanSource, reason: str, monkeypatch: pytest.MonkeyPatch) -> None:
    cache = provider_plans.cache
    provider_plans.clear_provider_plan_cache(src.id)
    monkeypatch.setattr(cache, "_PROVIDER_PLANS_CACHE_TTL_S", 0)
    calls = 0

    async def fetch() -> list[dict[str, Any]]:
        nonlocal calls
        calls += 1
        await asyncio.sleep(0)
        if calls < 3:
            return [{"id": "a"}, {"id": "b"}, {"id": "a"}]
        if reason == "source_error":
            raise TimeoutError
        if reason == "missing_plans":
            return [{"id": "a"}, {"id": "c"}]
        if reason == "malformed":
            return [{"name": "unknown"}]
        return []

    async def lookup() -> list[dict[str, Any]]:
        return await cache._cached_provider_plans(src.id, fetch, with_status=True)

    first = await lookup()
    assert [row["id"] for row in first] == ["a", "b"]
    second = await lookup()
    assert [row["id"] for row in second] == ["a", "b"]
    expected = "source_error" if reason == "malformed" else reason
    for result in await asyncio.gather(lookup(), lookup()):
        assert result == [dict(row, staleReason=expected) for row in second]
    assert calls == 3
