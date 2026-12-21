"""Последний принятый снимок тарифов в БД: переживает перезапуск, ограничен по размеру."""

from __future__ import annotations

from typing import Any

import pytest

from vpnhub.infra import provider_plans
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
    await store.save("mvps", _PLANS[:2], 1_700_000_100)
    assert await store.load("mvps") == (_PLANS[:2], 1_700_000_100)
    async with uow.query() as tx:
        assert len(await tx.plan_snapshots.all()) == 1  # одна строка на источник
        row = await tx.plan_snapshots.get("mvps")
        assert row.plan_keys == [["mvps-nl-0", "Netherlands"], ["mvps-nl-1", "Netherlands"]]


async def test_oversized_snapshot_is_not_stored(uow: Uow) -> None:
    store = DbPlanSnapshotStore(uow, max_bytes=200)
    await store.save("mvps", _PLANS, 1)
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
