"""Последний принятый снимок тарифов в БД: переживает перезапуск, ограничен по размеру."""

from __future__ import annotations

from typing import Any

import pytest

from vpnhub.infra import provider_plans
from vpnhub.infra.provider_plans.cache import SavedSnapshot
from vpnhub.infra.provider_plans.snapshots import DbPlanSnapshotStore
from vpnhub.infra.uow import Uow

pytestmark = pytest.mark.integration

_PLANS = [{"id": f"mvps-nl-{i}", "region": "Netherlands", "price": 4.15, "priceDecimal": "4.15"} for i in range(4)]


@pytest.fixture(autouse=True)
def _fresh_process(monkeypatch: pytest.MonkeyPatch) -> None:
    provider_plans.clear_provider_plan_cache()
    monkeypatch.setattr(provider_plans.cache, "_PROVIDER_PLANS_CACHE_TTL_S", 0)


async def test_snapshot_round_trip_and_overwrite(uow: Uow) -> None:
    store = DbPlanSnapshotStore(uow)
    assert await store.load("mvps") is None
    await store.save("mvps", _PLANS, 1_700_000_000)
    await store.save_pending("mvps", "a" * 64, 2)
    assert await store.load("mvps") == SavedSnapshot(_PLANS, 1_700_000_000, "a" * 64, 2)
    await store.save("mvps", _PLANS[:2], 1_700_000_100)  # принятый снимок сбрасывает ожидание
    assert await store.load("mvps") == SavedSnapshot(_PLANS[:2], 1_700_000_100)
    await store.save_pending("absent", "b" * 64, 1)  # без снимка ждать нечему
    assert await store.load("absent") is None
    async with uow.query() as tx:
        assert len(await tx.plan_snapshots.all()) == 1  # одна строка на источник


async def test_oversized_snapshot_is_not_stored_and_drops_the_outdated_one(uow: Uow) -> None:
    await DbPlanSnapshotStore(uow).save("mvps", _PLANS[:1], 1)
    store = DbPlanSnapshotStore(uow, max_bytes=200)
    await store.save("mvps", _PLANS, 2)
    assert await store.load("mvps") is None


async def test_restart_keeps_mass_disappearance_check(uow: Uow) -> None:
    store = DbPlanSnapshotStore(uow)
    answers = [_PLANS, _PLANS[:1]]

    async def fetch() -> list[dict[str, Any]]:
        return answers.pop(0)

    first = await provider_plans.cache._cached_provider_plans("mvps", fetch, with_status=True, store=store)
    assert {r["staleReason"] for r in first} == {None}

    provider_plans.clear_provider_plan_cache()  # перезапуск: в памяти ничего, снимок — в БД
    after = await provider_plans.cache._cached_provider_plans("mvps", fetch, with_status=True, store=store)

    assert [r["id"] for r in after] == [p["id"] for p in _PLANS]
    assert {(r["staleReason"], r["fetchedAt"]) for r in after} == {("missing_plans", first[0]["fetchedAt"])}


async def test_plan_replacement_is_confirmed_across_restarts(uow: Uow, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(provider_plans.cache, "_PROVIDER_PLANS_EMPTY_TTL_S", 0)
    store = DbPlanSnapshotStore(uow)
    renamed = [dict(p, id=p["id"].replace("mvps-nl-", "mvps-nl-new-")) for p in _PLANS]
    answers = [_PLANS, renamed, renamed, renamed]

    async def fetch() -> list[dict[str, Any]]:
        return answers.pop(0)

    await provider_plans.cache._cached_provider_plans("mvps", fetch, with_status=True, store=store)
    reasons = []
    for _ in range(3):
        provider_plans.clear_provider_plan_cache()
        rows = await provider_plans.cache._cached_provider_plans("mvps", fetch, with_status=True, store=store)
        reasons.append(rows[0]["staleReason"])

    assert reasons == ["missing_plans", "missing_plans", "plans_replaced"]
    saved = await store.load("mvps")
    assert saved is not None and [p["id"] for p in saved.plans] == [p["id"] for p in renamed]
