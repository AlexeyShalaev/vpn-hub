"""Контракт общего кэша тарифов, денег в плане, исходящих запросов и витрины MVPS.net, без сети."""

from __future__ import annotations

import asyncio
import io
import threading
import time
from dataclasses import replace
from decimal import Decimal
from typing import Any

import pytest

from vpnhub.infra import provider_plans
from vpnhub.infra.provider_plans import common, http
from vpnhub.infra.provider_plans.cache import SavedSnapshot
from vpnhub.infra.provider_plans.common import PartialCatalogError, SourceFormatError, make_plan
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


@pytest.fixture(autouse=True)
def _clean_cache() -> None:
    provider_plans.clear_provider_plan_cache()


def test_mvps_price_and_identity() -> None:
    (plan,) = mvps.parse_mvps_plans(_CARD)
    assert plan["price"] == 4.15 and isinstance(plan["price"], float)  # совместимое число
    assert plan["priceDecimal"] == "4.15"
    assert plan["currency"] == "EUR" and plan["country"] == "NL"
    assert plan["portMbps"] == 1000 and plan["trafficTb"] == 2
    assert plan["ramGb"] == 2 and plan["diskGb"] == 25 and plan["cpu"] == 1
    assert plan["id"] == mvps.parse_mvps_plans(_CARD.replace("4.15", "8.00"))[0]["id"]
    for unknown in ("renewPrice", "promoPrice", "minTermMonths", "setupFee", "vatIncluded", "cpuArch"):
        assert unknown not in plan  # витрина этого не публикует — поля нет, а не ноль


def test_mvps_page_without_cards_is_empty() -> None:
    assert mvps.parse_mvps_plans("") == []
    assert mvps.parse_mvps_plans("captcha") == []


@pytest.mark.parametrize("bad", [_CARD[:-12], _CARD + _CARD.replace("/ month", "/ year")])
def test_mvps_changed_card_is_a_format_error(bad: str) -> None:
    with pytest.raises(SourceFormatError):
        mvps.parse_mvps_plans(bad)


async def test_mvps_fetch(monkeypatch: pytest.MonkeyPatch) -> None:
    async def get(url: str, timeout: int, *, redirects: bool, deadline: float | None = None) -> str:
        assert url == "https://www.mvps.net/vps/netherlands" and timeout <= 10 and not redirects
        assert deadline == 12  # общий срок запроса — отсчёт после получения места в очереди
        return _CARD

    monkeypatch.setattr(mvps, "_fetch_url", get)
    (plan,) = await provider_plans.plans_for("MVPS.net", with_status=True)
    assert plan["price"] == 4.15 and plan["priceDecimal"] == "4.15"
    assert plan["fetchedAt"] > 0 and plan["staleReason"] is None


def test_make_plan_keeps_money_exact_and_unknown_terms_absent() -> None:
    base: dict[str, Any] = {
        "plan_id": "p",
        "name": "P",
        "region": "Amsterdam",
        "cpu": 1,
        "ram_gb": 1,
        "disk_gb": 10,
        "disk_type": "NVMe",
        "port_mbps": 0,
        "traffic_tb": None,
        "currency": "EUR",
        "source_url": "https://provider.example/vps",
    }
    plan = make_plan(
        **base,
        price=Decimal("0.10"),
        renew_price=Decimal("6.00"),
        promo_price="4.50",
        setup_fee=0,
        min_term_months=12,
        vat_included=False,
        vat_rate=Decimal("21"),
        ipv4_included=False,
        ipv4_price=Decimal("1.2"),
        traffic_period="month",
        cpu_arch="arm64",
    )
    assert (plan["price"], plan["priceDecimal"]) == (0.1, "0.1")
    assert (plan["renewPrice"], plan["promoPrice"], plan["setupFee"], plan["ipv4Price"]) == ("6", "4.5", "0", "1.2")
    assert (plan["minTermMonths"], plan["vatIncluded"], plan["vatRate"]) == (12, False, "21")
    assert (plan["ipv4Included"], plan["trafficPeriod"], plan["cpuArch"]) == (False, "month", "arm64")
    bare = make_plan(**base, price=5.99)
    assert bare["price"] == 5.99 and "priceDecimal" not in bare  # точную строку добавит кэш
    assert not {"renewPrice", "setupFee", "vatIncluded", "ipv4Included", "trafficPeriod"} & set(bare)


def test_decimal_text_never_leaks_binary_float_noise() -> None:
    assert common.decimal_text(0.1 + 0.2) == "0.30000000000000004"  # что получено, то и отдано
    assert common.decimal_text(5.42) == "5.42"
    assert common.decimal_text(Decimal("490.0000")) == "490"
    assert common.decimal_text(Decimal("1E+3")) == "1000"
    for bad in (float("nan"), float("inf"), "abc"):
        with pytest.raises(ValueError):
            common.decimal_text(bad)


async def test_cache_adds_exact_price_and_unknown_port_to_every_adapter() -> None:
    async def fetch() -> list[dict[str, Any]]:
        return [{"id": "a", "region": "X", "price": 5.99, "portMbps": 0}, {"id": "b", "price": 349, "portMbps": 200}]

    a, b = await provider_plans.cache._cached_provider_plans("timeweb", fetch, with_status=True)
    assert (a["priceDecimal"], a["portKnown"]) == ("5.99", False)
    assert b["priceDecimal"] == "349" and "portKnown" not in b


@pytest.mark.parametrize("src", provider_plans.PLAN_SOURCES, ids=lambda s: s.id)
@pytest.mark.parametrize("reason", ["source_error", "missing_plans", "empty", "malformed", "partial"])
async def test_catalog_refresh(src: provider_plans.PlanSource, reason: str, monkeypatch: pytest.MonkeyPatch) -> None:
    cache = provider_plans.cache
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
        if reason == "partial":
            raise PartialCatalogError([{"id": "a"}], 1)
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


async def test_partial_catalog_without_snapshot_is_shown_but_not_accepted(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(provider_plans.cache, "_PROVIDER_PLANS_EMPTY_TTL_S", 0)
    store = _MemoryStore()
    results: list[Any] = [PartialCatalogError([{"id": "a"}], 2), [{"id": "a"}, {"id": "b"}]]

    async def fetch() -> list[dict[str, Any]]:
        item = results.pop(0)
        if isinstance(item, Exception):
            raise item
        return item

    (row,) = await provider_plans.cache._cached_provider_plans("edis-global", fetch, with_status=True, store=store)
    assert (row["id"], row["staleReason"]) == ("a", "partial")
    assert store.rows == {}  # частичный список не становится «последним успешным» снимком
    rows = await provider_plans.cache._cached_provider_plans("edis-global", fetch, with_status=True, store=store)
    assert [(r["id"], r["staleReason"]) for r in rows] == [("a", None), ("b", None)]  # без ложного missing_plans


class _MemoryStore:
    """Хранилище снимков, которое переживает «перезапуск» (сброс кэша процесса)."""

    def __init__(self) -> None:
        self.rows: dict[str, SavedSnapshot] = {}
        self.loads = 0

    async def load(self, provider_id: str) -> SavedSnapshot | None:
        self.loads += 1
        return self.rows.get(provider_id)

    async def save(self, provider_id: str, plans: list[dict[str, Any]], fetched_at: int) -> None:
        self.rows[provider_id] = SavedSnapshot([dict(p) for p in plans], fetched_at)

    async def save_pending(self, provider_id: str, digest: str, count: int) -> None:
        if row := self.rows.get(provider_id):
            self.rows[provider_id] = replace(row, pending_digest=digest, pending_count=count)


async def test_snapshot_survives_restart_and_mass_disappearance_still_rejected() -> None:
    store = _MemoryStore()
    four = [{"id": f"p{i}", "region": "NL", "price": 1} for i in range(4)]

    async def full() -> list[dict[str, Any]]:
        return four

    accepted = await provider_plans.cache._cached_provider_plans("mvps", full, with_status=True, store=store)
    assert [r["staleReason"] for r in accepted] == [None] * 4
    fetched_at = accepted[0]["fetchedAt"]
    assert store.rows["mvps"].fetched_at == fetched_at

    provider_plans.clear_provider_plan_cache()  # перезапуск процесса: память пуста, БД осталась

    async def shrunk() -> list[dict[str, Any]]:
        return four[:1]

    rows = await provider_plans.cache._cached_provider_plans("mvps", shrunk, with_status=True, store=store)
    assert [r["id"] for r in rows] == ["p0", "p1", "p2", "p3"]
    assert {(r["staleReason"], r["fetchedAt"]) for r in rows} == {("missing_plans", fetched_at)}
    assert store.rows["mvps"].plans[0]["id"] == "p0" and len(store.rows["mvps"].plans) == 4  # не перезаписан


async def test_snapshot_restored_once_per_process_and_used_on_source_error(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(provider_plans.cache, "_PROVIDER_PLANS_EMPTY_TTL_S", 0)
    store = _MemoryStore()
    store.rows["firstbyte"] = SavedSnapshot([{"id": "fb-1", "region": "RU", "price": 349}], 1_700_000_000)

    async def down() -> list[dict[str, Any]]:
        raise TimeoutError

    for _ in range(2):
        (row,) = await provider_plans.cache._cached_provider_plans("firstbyte", down, with_status=True, store=store)
        assert (row["id"], row["fetchedAt"], row["staleReason"]) == ("fb-1", 1_700_000_000, "source_error")
        assert row["priceDecimal"] == "349"
    assert store.loads == 1


async def test_unreadable_saved_snapshot_is_ignored() -> None:
    store = _MemoryStore()
    store.rows["xorek"] = SavedSnapshot([{"name": "no id"}], 1)

    async def ok() -> list[dict[str, Any]]:
        return [{"id": "x-1", "price": 1}]

    (row,) = await provider_plans.cache._cached_provider_plans("xorek", ok, with_status=True, store=store)
    assert (row["id"], row["staleReason"]) == ("x-1", None)


def _ids(prefix: str) -> list[dict[str, Any]]:
    return [{"id": f"{prefix}{i}", "region": "NL", "price": 1} for i in range(4)]


async def _lookup(fetch: Any, store: _MemoryStore) -> list[dict[str, Any]]:
    return await provider_plans.cache._cached_provider_plans("edis-global", fetch, with_status=True, store=store)


@pytest.fixture
def _no_ttl(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(provider_plans.cache, "_PROVIDER_PLANS_CACHE_TTL_S", 0)
    monkeypatch.setattr(provider_plans.cache, "_PROVIDER_PLANS_EMPTY_TTL_S", 0)


@pytest.mark.usefixtures("_no_ttl")
async def test_replaced_plans_are_accepted_after_consistent_rejections_across_restarts() -> None:
    """Провайдер переименовал все тарифы: новый набор не применяется сразу, но и не блокируется навсегда."""
    store = _MemoryStore()
    answer = _ids("p")

    async def fetch() -> list[dict[str, Any]]:
        return answer

    await _lookup(fetch, store)
    answer = _ids("q")
    for attempt in range(provider_plans.cache._REPLACE_AFTER_REJECTIONS - 1):
        provider_plans.clear_provider_plan_cache()  # каждый раз — перезапуск процесса
        rows = await _lookup(fetch, store)
        assert {(r["id"][0], r["staleReason"]) for r in rows} == {("p", "missing_plans")}, attempt
        assert store.rows["edis-global"].pending_count == attempt + 1
    provider_plans.clear_provider_plan_cache()

    replaced = await _lookup(fetch, store)

    assert [r["id"] for r in replaced] == ["q0", "q1", "q2", "q3"]
    assert {r["staleReason"] for r in replaced} == {"plans_replaced"}  # владелец видит, что произошло
    saved = store.rows["edis-global"]
    assert [p["id"] for p in saved.plans] == ["q0", "q1", "q2", "q3"] and saved.pending_count == 0
    assert {r["staleReason"] for r in await _lookup(fetch, store)} == {None}  # дальше — обычное обновление


@pytest.mark.usefixtures("_no_ttl")
async def test_changing_rejected_sets_do_not_add_up() -> None:
    store = _MemoryStore()
    answers = [_ids("p"), _ids("q"), _ids("r"), _ids("q"), _ids("r")]

    async def fetch() -> list[dict[str, Any]]:
        return answers.pop(0)

    await _lookup(fetch, store)
    for _ in range(4):
        rows = await _lookup(fetch, store)
        assert {(r["id"][0], r["staleReason"]) for r in rows} == {("p", "missing_plans")}
    assert store.rows["edis-global"].pending_count == 1


@pytest.mark.usefixtures("_no_ttl")
async def test_replaced_plans_are_accepted_when_the_snapshot_is_too_old() -> None:
    store = _MemoryStore()
    old = int(time.time()) - provider_plans.cache._REPLACE_AFTER_S
    store.rows["edis-global"] = SavedSnapshot(_ids("p"), old)

    async def fetch() -> list[dict[str, Any]]:
        return _ids("q")

    rows = await _lookup(fetch, store)

    assert [r["id"] for r in rows] == ["q0", "q1", "q2", "q3"]
    assert {r["staleReason"] for r in rows} == {"plans_replaced"}
    assert store.rows["edis-global"].fetched_at > old


# --- исходящие запросы ---------------------------------------------------------------------------


class _Resp(io.BytesIO):
    class _Headers:
        @staticmethod
        def get_content_charset() -> str:
            return "utf-8"

    headers = _Headers()


async def test_outbound_requests_share_a_global_concurrency_limit(monkeypatch: pytest.MonkeyPatch) -> None:
    lock = threading.Lock()
    active = peak = 0

    def fake_urlopen(req: Any, timeout: float, context: Any) -> _Resp:
        nonlocal active, peak
        with lock:
            active += 1
            peak = max(peak, active)
        time.sleep(0.02)
        with lock:
            active -= 1
        return _Resp(b"ok")

    monkeypatch.setattr(http, "MAX_CONCURRENT_REQUESTS", 3)
    monkeypatch.setattr(http, "_LIMITS", type(http._LIMITS)())
    monkeypatch.setattr(http.urllib.request, "urlopen", fake_urlopen)

    pages = await asyncio.gather(*(http._fetch_browser_url(f"https://p{i}.example/", 1) for i in range(12)))

    assert pages == ["ok"] * 12
    assert peak == 3


async def test_oversized_response_is_an_error_not_a_truncated_page(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(http, "MAX_PAGE_BYTES", 10)
    monkeypatch.setattr(http.urllib.request, "urlopen", lambda req, timeout, context: _Resp(b"x" * 11))

    with pytest.raises(http.ResponseTooLargeError):
        await http._fetch_browser_url("https://big.example/", 1)
    monkeypatch.setattr(http.urllib.request, "urlopen", lambda req, timeout, context: _Resp(b"x" * 10))
    assert await http._fetch_browser_url("https://big.example/", 1) == "x" * 10


async def _hold_slot(pool: http.Pool, release: threading.Event) -> None:
    await http.run_net(release.wait, 5, pool=pool)


@pytest.fixture
def one_slot(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(http, "MAX_CONCURRENT_REQUESTS", 1)
    monkeypatch.setattr(http, "MAX_CONCURRENT_BULK", 1)
    monkeypatch.setattr(http, "_LIMITS", type(http._LIMITS)())


@pytest.mark.usefixtures("one_slot")
async def test_request_deadline_starts_after_the_slot_is_acquired() -> None:
    release = threading.Event()
    holder = asyncio.create_task(_hold_slot("page", release))
    await asyncio.sleep(0.05)
    waiting = asyncio.create_task(http.run_net(lambda: "ok", deadline=0.2))
    await asyncio.sleep(0.4)  # ждём в очереди дольше собственного срока запроса
    assert not waiting.done()
    release.set()
    assert await waiting == "ok"
    await holder


@pytest.mark.usefixtures("one_slot")
async def test_bulk_downloads_and_fx_rates_do_not_wait_for_catalog_pages(monkeypatch: pytest.MonkeyPatch) -> None:
    release = threading.Event()
    holder = asyncio.create_task(_hold_slot("page", release))
    await asyncio.sleep(0.05)
    monkeypatch.setattr(http.urllib.request, "urlopen", lambda req, timeout, context: _Resp(b"rates"))
    try:
        assert await asyncio.wait_for(http.run_net(lambda: "bulk", pool="bulk"), 2) == "bulk"
        assert await asyncio.wait_for(http.fetch_direct("https://rates.example/", 1), 2) == "rates"
        bulk_release = threading.Event()
        bulk_holder = asyncio.create_task(_hold_slot("bulk", bulk_release))
        await asyncio.sleep(0.05)
        release.set()
        await holder
        assert await asyncio.wait_for(http.run_net(lambda: "page"), 2) == "page"  # выгрузка не держит страницы
        bulk_release.set()
        await bulk_holder
    finally:
        release.set()
