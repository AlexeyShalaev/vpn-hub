"""Local observation history and server ownership, with no network calls."""

from __future__ import annotations

import asyncio
import time
from unittest.mock import AsyncMock, MagicMock

import pytest
from pydantic import ValidationError
from sqlalchemy import select
from sqlalchemy.exc import IntegrityError

from tests.factories.orm import make_device, make_group, make_server, make_server_protocol, make_user, seed
from vpnhub.core.errors import BadRequest, DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial
from vpnhub.infra.provisioning.ssh import SshClient
from vpnhub.services import history
from vpnhub.services.configs import ConfigService
from vpnhub.services.groups import GroupService
from vpnhub.services.history import NetworkNotes, record
from vpnhub.services.hostmetrics import HostMetricsService
from vpnhub.services.metrics_retention import SETTING_RAW_RETENTION
from vpnhub.services.protection import guarded_creds
from vpnhub.services.provisioning import ProvisioningService
from vpnhub.services.servers import ServerService
from vpnhub.services.sync import SyncService
from vpnhub.services.sync_logic import ProtocolObservation
from vpnhub.services.traffic_rollup import bucket_start

pytestmark = pytest.mark.integration


def closed_hour(back: int) -> int:
    """Start of a fully closed hour `back` hours ago."""
    return bucket_start(time.time(), 3600) - back * 3600


async def add_rows(uow, rows: list[tuple]) -> None:
    """rows: (server, at, result, source, protocol, latency[, owner])."""
    async with uow.transaction() as tx:
        for sid, at, result, source, protocol, latency, *owner in rows:
            record(
                tx,
                sid,
                owner_id=owner[0] if owner else "owner",
                stage="vpn",
                source=source,
                at=at,
                result=result,
                protocol=protocol,
                transport="udp" if protocol == "awg" else "tcp",
                reason="synthetic",
                latency_ms=latency,
            )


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
    assert 96 <= data["windows"] <= 100  # the period starts on an hour boundary
    for row in data["series"]:
        assert (row["hoursObserved"], row["attempts"], row["successes"]) == (1, 1, 1)
        assert (row["windowsObserved"], row["windowsUp"]) == (1, 1)
        assert row["medianMs"] is None and row["p95Ms"] is None
    probe.assert_awaited_once()


async def test_comparison_deduplicates_incidents_and_pairs_matching_sources(uow, session_maker) -> None:
    async with seed(session_maker) as session:
        a = await make_server(session, owner_id="owner")
        b = await make_server(session, owner_id="owner")
    now = closed_hour(2)
    rows: list[tuple] = [(a.id, now + i, "success", "home", "awg", i) for i in range(1, 21)]
    rows += [
        (a.id, now + 21, "failure", "home", "awg", None),
        (a.id, now + 22, "failure", "home", "awg", None),
        (a.id, now + 23, "success", "home", "awg", 23),
        (a.id, now + 24, "failure", "home", "awg", None),
        (a.id, now + 901, "success", "home", "awg", 901),
        (b.id, now + 10, "failure", "home", "awg", None),
        (b.id, now + 900, "success", "home", "awg", 900),
        (b.id, now + 1800, "failure", "mobile", "awg", None),
        (a.id, now + 2000, "failure", "home", "awg", None, "previous-owner"),
        (a.id, now - 8 * 86400, "failure", "home", "awg", None),
    ]
    await add_rows(uow, rows)
    data = await history.overview(uow, "owner", a.id, "7d", b.id)
    row = next(row for row in data["series"] if row["serverId"] == a.id)
    assert row["attempts"] == 25
    assert row["successes"] == 22
    assert row["medianMs"] == 11.5
    assert row["p95Ms"] == 23
    assert row["pairedWindows"] == 2
    assert row["jointFailures"] == 1
    assert row["pairedBy"] == "series"
    # Two 15-minute windows have data and both have a success: time availability differs from the 22/25 share.
    assert (row["windowsObserved"], row["windowsUp"]) == (2, 2)
    assert row["hourly"] == [[now, 25, 22, 3]]
    timeline = [event for event in data["timeline"] if event["serverId"] == a.id]
    # A lone failure is a failed check; two in a row confirm the incident, and only that raises an alert.
    assert [event["kind"] for event in timeline] == ["check", "recovery", "failure", "check"]
    assert sum(event["notice"] for event in timeline) == 1


async def test_confirmed_failure_rule_and_fleet_incidents(uow, settings, session_maker, monkeypatch) -> None:
    async with seed(session_maker) as session:
        single = await make_server(session, owner_id="owner", name="single")
        repeated = await make_server(session, owner_id="owner", name="repeated")
        two_networks = await make_server(session, owner_id="owner", name="two-networks")
        recovered = await make_server(session, owner_id="owner", name="recovered")
        foreign = await make_server(session, owner_id="other", name="foreign")
    now = time.time() - 3000
    await add_rows(
        uow,
        [
            (single.id, now, "failure", "home", "awg", None),
            (repeated.id, now, "failure", "home", "awg", None),
            (repeated.id, now + 120, "failure", "home", "awg", None),
            (two_networks.id, now, "failure", "home", "awg", None),
            (two_networks.id, now + 300, "failure", "mobile", "awg", None),
            (recovered.id, now, "failure", "home", "awg", None),
            (recovered.id, now + 60, "failure", "home", "awg", None),
            (recovered.id, now + 120, "success", "home", "awg", 9),
            (foreign.id, now, "failure", "home", "awg", None, "other"),
            (foreign.id, now + 60, "failure", "home", "awg", None, "other"),
            (single.id, now + 30, "failure", "home", history.BASELINE, None),
            (single.id, now + 60, "failure", "home", history.BASELINE, None),
        ],
    )
    svc = ServerService(uow, settings)
    await svc.begin_maintenance("owner", repeated.id, 30)
    data = await svc.active_incidents("owner")
    opened = {(item["serverId"], item["source"]) for item in data["incidents"]}
    assert opened == {(repeated.id, "home"), (two_networks.id, "mobile")}
    assert set(data["servers"]) == {repeated.id, two_networks.id}
    by_server = {item["serverId"]: item for item in data["incidents"]}
    assert by_server[repeated.id]["since"] == now + 120
    assert by_server[repeated.id]["muted"] and not by_server[two_networks.id]["muted"]
    assert data["servers"][repeated.id]["maintenanceUntil"] > time.time()
    assert (await svc.active_incidents("other"))["servers"].keys() == {foreign.id}
    assert not (await svc.active_incidents("nobody"))["incidents"]
    assert not data["truncated"]
    monkeypatch.setattr(history, "_MAX_ROWS", 3)
    assert (await svc.active_incidents("owner"))["truncated"]


async def test_rollup_idempotent_and_matches_detailed_rows(uow, session_maker) -> None:
    async with seed(session_maker) as session:
        a = await make_server(session, owner_id="owner")
        b = await make_server(session, owner_id="owner")
    start = closed_hour(6)
    rows: list[tuple] = []
    for i in range(4 * 4 * 3):  # four hours, every 5 minutes
        at = start + i * 300
        result = "failure" if i % 7 == 0 else "degraded" if i % 11 == 0 else "success"
        rows.append((a.id, at, result, "home", "awg", 40 + i % 10 if result == "success" else None))
        if i % 2 == 0:
            rows.append((a.id, at + 1, "success" if i % 5 else "failure", "mobile", "awg", 120 + i))
        if i % 3 == 0:
            rows.append((b.id, at + 2, "failure" if i % 9 == 0 else "success", "home", "xray", 30 + i))
    rows.append((a.id, start, "failure", "home", "awg", None, "previous-owner"))
    await add_rows(uow, rows)
    detailed = await history.overview(uow, "owner", a.id, "7d", b.id, hourly=False)

    assert await history.rollup(uow, time.time(), retained_from=0) > 0
    async with uow.query() as tx:
        first = sorted(
            (r.server_id, r.owner_user_id, r.bucket, r.source, r.protocol, r.attempts, r.successes, r.window_mask)
            for r in await tx.session.scalars(select(m.ServerObservationHourly))
        )
    await history.rollup(uow, time.time(), retained_from=0)
    async with uow.query() as tx:
        second = sorted(
            (r.server_id, r.owner_user_id, r.bucket, r.source, r.protocol, r.attempts, r.successes, r.window_mask)
            for r in await tx.session.scalars(select(m.ServerObservationHourly))
        )
    assert first == second
    assert {row[1] for row in first} == {"owner", "previous-owner"}

    rolled = await history.overview(uow, "owner", a.id, "7d", b.id)
    exact = ("attempts", "successes", "failures", "hoursObserved", "windowsObserved", "windowsUp", "hourly")
    paired = ("pairedWindows", "jointFailures", "pairedBy", "latencyCount")
    assert len(rolled["series"]) == len(detailed["series"]) == 3
    for before, after in zip(detailed["series"], rolled["series"], strict=True):
        assert {k: before[k] for k in exact + paired} == {k: after[k] for k in exact + paired}
        assert not before["latencyApprox"] and after["latencyApprox"]
        # Aggregates keep a latency histogram: median and p95 are estimates within a bucket of the exact value.
        for key, tolerance in (("medianMs", 0.15), ("p95Ms", 0.25)):
            if before[key] is None:
                assert after[key] is None
            else:
                assert abs(before[key] - after[key]) <= tolerance * before[key]
    home = next(r for r in rolled["series"] if r["serverId"] == a.id and r["source"] == "home")
    # Another protocol of the candidate in the same network still pairs, labelled as a network-level pairing.
    assert home["pairedBy"] == "network" and home["pairedWindows"] == 16
    assert rolled["timeline"] == detailed["timeline"]

    async with uow.transaction() as tx:
        record(tx, a.id, owner_id="owner", stage="vpn", source="home", protocol="awg", transport="udp",
               at=start + 10, result="failure", reason="late")  # fmt: skip
        await history.merge_late(tx, a.id, "owner", source="home", stage="vpn", protocol="awg", transport="udp",
                                 at=start + 10, result="failure", latency_ms=None)  # fmt: skip
    late = await history.overview(uow, "owner", a.id, "7d", None)
    home = next(r for r in late["series"] if r["source"] == "home")
    before = next(r for r in detailed["series"] if r["serverId"] == a.id and r["source"] == "home")
    assert home["attempts"] == before["attempts"] + 1


async def test_retention_keeps_aggregates_longer(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        server = await make_server(session, owner_id="owner")
    now = time.time()
    await add_rows(
        uow,
        [
            (server.id, now - 95 * 86400, "success", "home", "awg", 10),
            (server.id, now - 31 * 86400, "success", "home", "awg", 10),
            (server.id, now - 5 * 86400, "failure", "home", "awg", None),
            (server.id, now - 2 * 86400, "success", "home", "awg", 10),
        ],
    )
    metrics = HostMetricsService(uow, settings)
    await metrics.rollup_tick()
    async with uow.query() as tx:
        raw = sorted(r.at for r in await tx.session.scalars(select(m.ServerObservation)))
        buckets = sorted(r.bucket for r in await tx.session.scalars(select(m.ServerObservationHourly)))
    assert raw == [now - 5 * 86400, now - 2 * 86400]
    assert buckets == [bucket_start(at, 3600) for at in (now - 31 * 86400, now - 5 * 86400, now - 2 * 86400)]
    async with uow.transaction() as tx:
        tx.session.add(m.Setting(key=SETTING_RAW_RETENTION, value="3"))
    await metrics.rollup_tick()
    data = await ServerService(uow, settings).observation_history("owner", server.id, "30d", None)
    (row,) = data["series"]
    # Detailed rows of the last 3 days only; the 30-day view still counts the older hour from aggregates.
    assert (row["attempts"], row["failures"]) == (2, 1)
    assert data["eventsFrom"] >= now - 3 * 86400
    async with uow.query() as tx:
        assert [r.at for r in await tx.session.scalars(select(m.ServerObservation))] == [now - 2 * 86400]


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
    with pytest.raises(NotFound):
        await svc.end_maintenance("member", server.id)
    end = (await svc.begin_maintenance("owner", server.id, 120))["until"]
    assert time.time() + 7100 < end <= time.time() + 7200
    shorter = (await svc.begin_maintenance("owner", server.id, 15))["until"]
    assert shorter < end
    at = time.time()
    await add_rows(
        uow, [(server.id, at, "failure", "home", "awg", None), (server.id, at + 1e-3, "failure", "home", "awg", None)]
    )
    await asyncio.sleep(0.01)
    data = await history.overview(uow, "owner", server.id, "24h", None)
    assert data["servers"][server.id]["network"]["sourceDate"] == "2025-01-01"
    assert data["servers"][server.id]["maintenanceUntil"] == shorter
    failure = next(event for event in data["timeline"] if event["kind"] == "failure")
    assert not failure["notice"]

    assert await svc.end_maintenance("owner", server.id) == {"until": None}
    at = time.time()
    await add_rows(
        uow,
        [
            (server.id, at, "success", "home", "awg", 5),
            (server.id, at + 1e-3, "failure", "home", "awg", None),
            (server.id, at + 2e-3, "failure", "home", "awg", None),
        ],
    )
    await asyncio.sleep(0.01)
    data = await history.overview(uow, "owner", server.id, "24h", None)
    assert "maintenanceUntil" not in data["servers"][server.id]
    kinds = [event["kind"] for event in data["timeline"]]
    assert "maintenanceEnd" in kinds and kinds.count("maintenance") == 2
    assert [event["notice"] for event in data["timeline"] if event["kind"] == "failure"] == [True, False]

    await svc.change_protection("owner", server.id, "isolated", 0, True)
    with pytest.raises(DomainError):
        await svc.update_network_notes("owner", server.id, notes)
    with pytest.raises(DomainError):
        await svc.begin_maintenance("owner", server.id)
    with pytest.raises(DomainError):
        await svc.end_maintenance("owner", server.id)
    assert (await history.overview(uow, "owner", server.id, "24h", None))["series"]


async def test_endpoint_change_resets_network_notes(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        server = await make_server(session, owner_id="owner")
    svc = ServerService(uow, settings)
    await svc.update_network_notes("owner", server.id, NetworkNotes.model_validate({"asn": 64501}))
    await svc.update("owner", server.id, {"name": "renamed"})
    data = await history.overview(uow, "owner", server.id, "24h", None)
    assert data["servers"][server.id]["network"] == {"asn": 64501}
    await svc.update("owner", server.id, {"ip": "198.51.100.20"})
    data = await history.overview(uow, "owner", server.id, "24h", None)
    assert data["servers"][server.id]["network"] == {}
    assert [event["kind"] for event in data["timeline"]] == ["endpoint"]


async def test_timeline_records_operations_and_access(uow, settings, session_maker, monkeypatch) -> None:
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001", name="Owner")
        member = await make_user(session, phone="+79001110002", name="Member")
        server = await make_server(session, owner_id=owner.id, status="online", installed_vpns=("amnezia",))
        other = await make_server(session, owner_id="other", status="online")
        for sid in (server.id, other.id):
            await make_server_protocol(
                session, server_id=sid, proto="awg", installed=True, running=True, state="installed"
            )
            await make_server_protocol(
                session, server_id=sid, proto="xray", installed=True, running=True, state="installed"
            )
        group = await make_group(session, owner_id=owner.id, token="grp-history")
        device = await make_device(session, user_id=member.id)
    async with uow.transaction() as tx:
        sp = await tx.session.scalar(
            select(m.ServerProtocol).where(m.ServerProtocol.server_id == server.id, m.ServerProtocol.proto == "xray")
        )
        sp.image_version = "1.0"
    svc = ServerService(uow, settings)
    monkeypatch.setattr(ProvisioningService, "lifecycle_protocol", AsyncMock())
    monkeypatch.setattr(ProvisioningService, "schedule_install", MagicMock())
    monkeypatch.setattr(ProvisioningService, "reconcile_users", AsyncMock())
    monkeypatch.setattr("vpnhub.infra.provisioning.component_versions.update_available", lambda *_: True)

    await svc.protocol_op(owner.id, server.id, "awg", "stop")
    await svc.protocol_op(owner.id, server.id, "awg", "start")
    await svc.update_protocol(owner.id, server.id, "xray")
    async with uow.query() as tx:
        target = await tx.servers.get(server.id)
    await SshClient(guarded_creds(uow, target, settings.secret_key)).restarted("xray")
    async with uow.transaction() as tx:  # the mocked install task has finished
        sp = await tx.session.scalar(
            select(m.ServerProtocol).where(m.ServerProtocol.server_id == server.id, m.ServerProtocol.proto == "xray")
        )
        sp.state = "installed"
    observed = {"xray": ProtocolObservation("xray", present=True, running=True, readable_clients=True)}
    await SyncService(uow, settings)._apply(
        server.id, set(), observed, {}, {}, {"xray": "1.1"}, observed_at=time.time()
    )
    await GroupService(uow, settings).toggle_server(owner.id, group.id, server.id)
    await ConfigService(uow, settings).persist_client(
        device.id, "amnezia", server.id, pc.spec_by_id("awg"), ClientMaterial(client_id="client-1"), "Member iPhone"
    )

    data = await history.overview(uow, owner.id, server.id, "24h", None)
    kinds = {(event["kind"], event.get("protocol")) for event in data["timeline"]}
    assert kinds >= {
        ("stop", "awg"),
        ("start", "awg"),
        ("rebuild", "xray"),
        ("restart", "xray"),
        ("version", "xray"),
        ("groupAccess", None),
        ("grant", None),
    }
    assert not {kind for kind, _ in kinds} & {"failure", "check"}  # a sync snapshot alone is no incident
    # Another owner's history stays empty: events are scoped to the server's owner.
    assert not (await history.overview(uow, "other", other.id, "24h", None))["timeline"]
    with pytest.raises(NotFound):
        await history.overview(uow, "other", server.id, "24h", None)


async def test_backup_candidates_explain_verdicts(uow, settings, session_maker, monkeypatch) -> None:
    async with seed(session_maker) as session:
        current = await make_server(session, owner_id="owner", name="current")
        good = await make_server(session, owner_id="owner", name="good")
        twin = await make_server(session, owner_id="owner", name="twin")
        await make_server(session, owner_id="owner", name="empty")
        foreign = await make_server(session, owner_id="other", name="foreign")
        for item, provider, asn in ((current, "Alpha", 64500), (good, "Beta", 64501), (twin, "alpha", 64500)):
            item.provider, item.network_notes = provider, {"asn": asn}
        session.add_all(
            [
                m.ServerPrice(server_id=current.id, amount_micros=10_000_000, currency="EUR", period="month",
                              effective_from=0),
                m.ServerPrice(server_id=good.id, amount_micros=1_000_000, currency="RUB", period="day",
                              effective_from=0),
            ]
        )  # fmt: skip
    start = closed_hour(30)
    rows: list[tuple] = []
    for i in range(30):
        at = start + i * 900
        rows.append((current.id, at, "failure" if i % 3 == 0 else "success", "home", "awg", 20))
        rows.append((good.id, at + 1, "success", "home", "xray", 25))
        rows.append((twin.id, at + 2, "failure" if i % 3 == 0 else "success", "home", "awg", 20))
        rows.append((foreign.id, at, "success", "home", "awg", 20, "other"))
    await add_rows(uow, rows)
    svc = ServerService(uow, settings)

    monkeypatch.setattr(history.fx, "cached_rates", AsyncMock(return_value=None))
    data = await svc.backup_candidates("owner", current.id, "7d")
    assert [row["name"] for row in data["candidates"]] == ["good", "twin", "empty"]
    by_name = {row["name"]: row for row in data["candidates"]}
    assert by_name["good"]["verdict"] == "suitable" and by_name["good"]["reasons"] == []
    assert by_name["twin"]["verdict"] == "risky"
    assert {r["code"] for r in by_name["twin"]["reasons"]} == {"jointFailures", "sameProvider", "sameAsn"}
    assert by_name["empty"]["verdict"] == "insufficient"
    assert by_name["empty"]["reasons"] == [{"code": "missing", "source": "home"}]
    (network,) = by_name["good"]["networks"]
    assert (network["attempts"], network["successes"], network["pairedWindows"], network["jointFailures"]) == (
        30,
        30,
        30,
        0,
    )
    # Day price normalised to a month; without a dated rate the currency stays as is.
    assert by_name["good"]["cost"] == {"monthlyMicros": "30437500", "currency": "RUB", "converted": False}
    assert data["rate"] is None and data["current"]["networks"] == ["home"]

    monkeypatch.setattr(
        history.fx,
        "cached_rates",
        AsyncMock(return_value={"source": "cbr", "at": 1.0, "rates": {"RUB": 1.0, "EUR": 100.0}}),
    )
    data = await svc.backup_candidates("owner", current.id, "24h")
    good_row = next(row for row in data["candidates"] if row["name"] == "good")
    assert good_row["cost"] == {"monthlyMicros": "304375", "currency": "EUR", "converted": True}
    assert good_row["verdict"] == "insufficient"  # 24h holds only a few of the windows: small sample
    monkeypatch.setattr(
        history.fx, "cached_rates", AsyncMock(return_value={"source": "fallback", "at": 1.0, "rates": {"EUR": 98.0}})
    )
    assert (await svc.backup_candidates("owner", current.id, "7d"))["rate"] is None
    with pytest.raises(NotFound):
        await svc.backup_candidates("other", current.id, "7d")


async def test_preferred_backup_is_a_manual_owned_choice(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        current = await make_server(session, owner_id="owner", name="current")
        backup = await make_server(session, owner_id="owner", name="backup")
        archived = await make_server(session, owner_id="owner", name="archived")
        archived.archived_at = time.time()
        foreign = await make_server(session, owner_id="other", name="foreign")
    svc = ServerService(uow, settings)
    with pytest.raises(NotFound):
        await svc.set_preferred_backup("owner", current.id, foreign.id)
    with pytest.raises(NotFound):
        await svc.set_preferred_backup("other", current.id, backup.id)
    for invalid in (current.id, archived.id):
        with pytest.raises(BadRequest):
            await svc.set_preferred_backup("owner", current.id, invalid)
    assert await svc.set_preferred_backup("owner", current.id, backup.id) == {"preferredBackupId": backup.id}
    assert (await svc.get("owner", current.id))["preferredBackupId"] == backup.id
    assert {s["id"]: s["preferredBackupId"] for s in await svc.list("owner")}[current.id] == backup.id
    data = await svc.backup_candidates("owner", current.id, "7d")
    assert data["current"]["preferredBackupId"] == backup.id
    assert data["current"]["preferredBackup"]["name"] == "backup"
    # Beyond the candidate limit the chosen backup is still compared; once archived it is still named.
    async with seed(session_maker) as session:
        for i in range(21):
            await make_server(session, owner_id="owner", name=f"a{i:02}")
    data = await svc.backup_candidates("owner", current.id, "7d")
    assert len(data["candidates"]) == 21 and backup.id in {row["id"] for row in data["candidates"]}
    await svc.archive("owner", backup.id)
    data = await svc.backup_candidates("owner", current.id, "7d")
    assert backup.id not in {row["id"] for row in data["candidates"]}
    assert (data["current"]["preferredBackup"]["name"], data["current"]["preferredBackup"]["archived"]) == (
        "backup",
        True,
    )
    await svc.change_protection("owner", current.id, "locked", 0, True)
    with pytest.raises(DomainError):
        await svc.set_preferred_backup("owner", current.id, None)
    await svc.change_protection("owner", current.id, "normal", 1, True)
    await svc.set_preferred_backup("owner", current.id, None)
    assert (await svc.get("owner", current.id))["preferredBackupId"] is None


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
