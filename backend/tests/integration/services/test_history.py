"""Local observation history and server ownership, with no network calls."""

from __future__ import annotations

import time
from unittest.mock import AsyncMock

import pytest
from pydantic import ValidationError
from sqlalchemy import select
from sqlalchemy.exc import IntegrityError

from tests.factories.orm import make_server, seed
from vpnhub.core.errors import DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.services import history
from vpnhub.services.history import NetworkNotes, record
from vpnhub.services.hostmetrics import HostMetricsService
from vpnhub.services.servers import ServerService

pytestmark = pytest.mark.integration


async def test_history_boundary_and_coverage(uow, settings, session_maker, monkeypatch) -> None:
    async with seed(session_maker) as session:
        server = await make_server(session, owner_id="owner")
        other = await make_server(session, owner_id="other")
    svc = ServerService(uow, settings)
    for owner, compare in (("other", None), ("owner", other.id)):
        with pytest.raises(NotFound):
            await svc.observation_history(owner, server.id, "7d", compare)
    assert not (await svc.observation_history("owner", server.id, "30d", None))["series"]
    probe = AsyncMock(return_value=ProbeResult(True, 7, "SSH"))
    monkeypatch.setattr("vpnhub.services.servers.probe_tcp", probe)
    await svc.check("owner", server.id)
    data = await svc.observation_history("owner", server.id, "24h", None)
    assert {row["stage"] for row in data["series"]} == {"tcp", "ssh"}
    for row in data["series"]:
        assert (row["hoursObserved"], row["attempts"], row["successes"]) == (1, 1, 1)
        assert row["medianMs"] is None and row["p95Ms"] is None
    probe.assert_awaited_once()


async def test_comparison_deduplicates_incidents_and_pairs_matching_sources(uow, session_maker) -> None:
    async with seed(session_maker) as session:
        a = await make_server(session, owner_id="owner")
        b = await make_server(session, owner_id="owner")
    now = int(time.time() // 3600) * 3600 - 7200
    async with uow.transaction() as tx:

        def add(sid: str, offset: int, result: str, source: str = "home", owner: str = "owner") -> None:
            record(
                tx,
                sid,
                owner_id=owner,
                stage="vpn",
                source=source,
                at=now + offset,
                result=result,
                protocol="awg",
                transport="udp",
                reason="synthetic",
                latency_ms=offset,
            )

        for i in range(1, 21):
            add(a.id, i, "success")
        add(a.id, 21, "failure")
        add(a.id, 22, "failure")
        add(a.id, 23, "success")
        add(a.id, 24, "failure")
        add(a.id, 901, "success")
        add(b.id, 10, "failure")
        add(b.id, 900, "success")
        add(b.id, 1800, "failure", "mobile")
        add(a.id, 2000, "failure", owner="previous-owner")
        add(a.id, -8 * 86400, "failure")
    data = await history.overview(uow, "owner", a.id, "7d", b.id)
    row = next(row for row in data["series"] if row["serverId"] == a.id)
    assert row["attempts"] == 25
    assert row["successes"] == 22
    assert row["medianMs"] == 11.5
    assert row["p95Ms"] == 23
    assert row["pairedWindows"] == 2
    assert row["jointFailures"] == 1
    assert row["hourly"] == [[now, 25, 22, 3]]
    timeline = [event for event in data["timeline"] if event["serverId"] == a.id]
    assert [event["kind"] for event in timeline] == ["recovery", "failure", "recovery", "failure"]
    assert sum(event["notice"] for event in timeline) == 1


async def test_notes_and_maintenance_require_normal_owner(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        server = await make_server(session, owner_id="owner")
    svc = ServerService(uow, settings)
    notes = NetworkNotes.model_validate(
        {"prefix": "192.0.2.0/24", "asn": 64501, "site": "A", "sourceDate": "2025-01-01"}
    )
    await svc.update_network_notes("owner", server.id, notes)
    with pytest.raises(NotFound):
        await svc.begin_maintenance("member", server.id)
    end = await svc.begin_maintenance("owner", server.id)
    assert end == await svc.begin_maintenance("owner", server.id)
    async with uow.transaction() as tx:
        record(
            tx,
            server.id,
            source="home",
            stage="vpn",
            protocol="awg",
            transport="udp",
            at=time.time(),
            result="failure",
            reason="timeout",
            owner_id="owner",
        )
    data = await history.overview(uow, "owner", server.id, "24h", None)
    assert data["servers"][server.id]["network"]["sourceDate"] == "2025-01-01"
    assert data["servers"][server.id]["maintenanceUntil"] == end["until"]
    assert data["timeline"][0]["kind"] == "failure" and not data["timeline"][0]["notice"]
    await svc.change_protection("owner", server.id, "isolated", 0, True)
    with pytest.raises(DomainError):
        await svc.update_network_notes("owner", server.id, notes)
    with pytest.raises(DomainError):
        await svc.begin_maintenance("owner", server.id)
    assert (await history.overview(uow, "owner", server.id, "24h", None))["series"]


@pytest.mark.parametrize(
    "data", [{"prefix": "192.0.2.1/32"}, {"prefix": "invalid"}, {"asn": True}, {"sourceDate": "2999-01-01"}]
)
def test_bad_notes(data: dict) -> None:
    with pytest.raises(ValidationError):
        NetworkNotes.model_validate(data)


async def test_report_unique_and_retention(uow, session_maker, settings) -> None:
    async with seed(session_maker) as session:
        server = await make_server(session, owner_id="owner")

    async def insert() -> None:
        async with uow.transaction() as tx:
            record(
                tx,
                server.id,
                stage="transfer",
                source="mobile",
                at=time.time() - 31 * 86400,
                result="success",
                reason="ok",
                protocol="awg",
                transport="HTTPS",
                run_id="run",
                client_report={"version": 1},
            )

    await insert()
    with pytest.raises(IntegrityError):
        await insert()
    async with uow.query() as tx:
        assert (await tx.session.scalar(select(m.ServerObservation))).client_report == {"version": 1}
    await HostMetricsService(uow, settings).rollup_tick()
    async with uow.query() as tx:
        assert not await tx.session.scalar(select(m.ServerObservation))
