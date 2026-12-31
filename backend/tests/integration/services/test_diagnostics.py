"""Synthetic owner-only diagnostic workflow. Avoid real HTTP or VPN services."""

from __future__ import annotations

import asyncio
import hashlib
import ipaddress
import json
import os
import time
import uuid
from types import SimpleNamespace
from unittest.mock import AsyncMock

import pytest
from pydantic import ValidationError
from sqlalchemy import select
from starlette.requests import Request

from tests.factories.orm import (
    add_member,
    grant_group_server,
    make_group,
    make_server,
    make_server_protocol,
    make_user,
    seed,
)
from vpnhub.api.entrypoint import create_app
from vpnhub.api.routers.diagnostics import ingest, payload
from vpnhub.core.errors import BadRequest, DomainError, Forbidden, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import EventBus
from vpnhub.infra.uow import Uow
from vpnhub.services import history
from vpnhub.services.auth import AuthService, Identity
from vpnhub.services.diagnostics import SIZES, ClientReport, DiagnosticService
from vpnhub.services.hostmetrics import HostMetricsService
from vpnhub.services.metrics_retention import SETTING_RAW_RETENTION
from vpnhub.services.servers import ServerService

pytestmark = pytest.mark.integration


def sample(sid: str) -> dict:
    return {
        "version": 1,
        "runId": str(uuid.uuid4()),
        "at": int(time.time()),
        "serverId": sid,
        "mode": "tunnel",
        "network": "home",
        "protocol": "awg",
        "measurements": [
            {
                "expectedBytes": size,
                "receivedBytes": size,
                "status": 200,
                "ttfbMs": 20,
                "family": "ipv4",
                "integrity": True,
                "route": "unknown",
                "reason": "ok",
            }
            for size in SIZES
        ],
    }


@pytest.mark.parametrize(
    "bad",
    [
        {"version": True},
        {"version": 1.0},
        {"runId": "x"},
        {"at": "today"},
        {"ip": "192.0.2.1"},
        {"network": "x"},
        {"mode": "x"},
        {"protocol": "x"},
        {"dns": {"result": "ok", "ms": -1}},
        {"dns": {"result": "ok", "ms": 5, "address": "192.0.2.1"}},
        {"dns": {"result": "failed", "ms": 5}},  # the Hub answered, so its name did resolve
        {"measurements": []},
    ],
)
def test_report_rejects_bad_schema(bad: dict) -> None:
    with pytest.raises(ValidationError):
        ClientReport.model_validate(sample("test") | bad)


@pytest.fixture
async def sid(session_maker) -> str:
    async with seed(session_maker) as s:
        server = await make_server(s, owner_id="owner")
        await make_server_protocol(s, server_id=server.id, proto="awg", installed=True)
        return server.id


async def test_grant_sequence_and_policy(sid: str, uow, settings) -> None:
    svc = DiagnosticService(uow, EventBus())
    with pytest.raises(NotFound):
        await svc.issue("other", sid)
    token = await svc.issue("owner", sid)
    with pytest.raises(Forbidden):
        await svc.authorize(sid, token, SIZES[2])
    for size in SIZES:
        nonce = uuid.uuid4()
        request = Request({"type": "http", "headers": [(b"x-diagnostic-token", token.encode())]})
        response = await payload(sid, size, nonce, request, svc)
        assert response.body == hashlib.shake_256(str(nonce).encode()).digest(size)
        assert response.headers["X-Diagnostic-Nonce"] == str(nonce)
        assert response.headers["Cache-Control"] == "no-store"
    with pytest.raises(Forbidden):
        await svc.authorize(sid, token)
    pending = await svc.issue("owner", sid)
    servers = ServerService(uow, settings)
    await servers.change_protection("owner", sid, "isolated", 0, True)
    with pytest.raises(DomainError):
        await svc.authorize(sid, pending, SIZES[0])
    with pytest.raises(DomainError):
        await svc.issue("owner", sid)
    await servers.change_protection("owner", sid, "normal", 1, True)
    with pytest.raises(Forbidden):
        await svc.authorize(sid, pending, SIZES[0])


async def test_two_networks_and_duplicate_import(sid: str, uow) -> None:
    svc = DiagnosticService(uow, EventBus())
    home = sample(sid)
    home["measurements"] = home["measurements"][:2]
    home["measurements"][1].update(receivedBytes=16384, reason="interrupted", integrity=False)
    report = ClientReport.model_validate(home)
    with pytest.raises(NotFound):
        await svc.ingest("foreign", sid, report)
    assert await svc.ingest("owner", sid, report) == {"duplicate": False}
    assert await svc.ingest("owner", sid, report) == {"duplicate": True}
    with pytest.raises(BadRequest):
        await svc.ingest("owner", sid, ClientReport.model_validate(home | {"network": "mobile"}))
    mobile = sample(sid) | {"network": "mobile"}
    await svc.ingest("owner", sid, ClientReport.model_validate(mobile))
    stored = await svc.recent("owner", sid)
    assert len(stored) == 2 and all("dns" not in row for row in stored)  # same shape as before the field existed
    with pytest.raises(NotFound):
        await svc.recent("other", sid)
    async with uow.query() as tx:
        rows = (await tx.session.scalars(select(m.ServerObservation))).all()
        assert {r.source: r.reason for r in rows} == {"home": "interrupted", "mobile": "route_unconfirmed"}
        assert (await tx.servers.get(sid)).status == "unknown"


async def test_report_with_dns_time_is_imported_once(sid: str, uow) -> None:
    svc = DiagnosticService(uow, EventBus())
    data = sample(sid) | {"dns": {"result": "ok", "ms": 12}}
    assert await svc.ingest("owner", sid, ClientReport.model_validate(data)) == {"duplicate": False}
    assert await svc.ingest("owner", sid, ClientReport.model_validate(data)) == {"duplicate": True}
    assert [row["dns"] for row in await svc.recent("owner", sid)] == [{"result": "ok", "ms": 12}]


async def test_bad_time_size_and_units(sid: str, uow) -> None:
    svc = DiagnosticService(uow, EventBus())
    for change in ({"at": 0}, {"at": int(time.time()) + 500}, {"serverId": "other"}):
        with pytest.raises(BadRequest):
            await svc.ingest("owner", sid, ClientReport.model_validate(sample(sid) | change))
    bad = sample(sid)
    bad["measurements"][0]["receivedBytes"] = 4
    with pytest.raises(ValidationError):
        ClientReport.model_validate(bad)
    for data in (b" " * 8193, json.dumps({"secret": "sensitive-placeholder"}).encode()):

        async def receive(data: bytes = data) -> dict:
            return {"type": "http.request", "body": data, "more_body": False}

        req = Request({"type": "http"}, receive)
        with pytest.raises(BadRequest) as err:
            await ingest(sid, req, Identity(kind="user", id="owner", name="demo", phone="", role="owner"), svc)
        assert "sensitive-placeholder" not in str(err.value)


def failed(sid: str, mode: str = "tunnel", reason: str = "connection") -> dict:
    """Early 4 KiB failure after a confirmed permission: no response, no bytes."""
    data = sample(sid) | {"mode": mode}
    data["measurements"] = [
        data["measurements"][0] | {"receivedBytes": 0, "status": None, "ttfbMs": None, "integrity": False}
    ]
    data["measurements"][0]["reason"] = reason
    return data


def unreached(sid: str, reason: str = "dns") -> dict:
    return failed(sid, reason=reason) | {"permission": "unconfirmed"}


@pytest.mark.parametrize("reason", ["dns", "connection", "tls", "timeout"])
async def test_unconfirmed_report_is_view_only(sid: str, uow, reason: str) -> None:
    svc = DiagnosticService(uow, EventBus())
    with pytest.raises(BadRequest) as err:
        await svc.ingest("owner", sid, ClientReport.model_validate(unreached(sid, reason)))
    assert err.value.key == "diagnostics.unconfirmed"
    async with uow.query() as tx:
        assert not (await tx.session.scalars(select(m.ServerObservation))).all()


@pytest.mark.parametrize(
    "data",
    [
        failed("test", reason="dns"),  # DNS precedes every request, so a confirmed run cannot fail there
        unreached("test", reason="interrupted"),
        unreached("test") | {"measurements": sample("test")["measurements"]},
        unreached("test") | {"permission": "maybe"},
        unreached("test") | {"dns": {"result": "ok", "ms": 5}},
        unreached("test", reason="tls") | {"dns": {"result": "timeout", "ms": 4000}},
    ],
)
def test_unconfirmed_report_shape(data: dict) -> None:
    with pytest.raises(ValidationError):
        ClientReport.model_validate(data)


@pytest.mark.parametrize("reason", ["connection", "tls", "timeout"])
async def test_early_failure_after_permission_is_recorded(sid: str, uow, reason: str) -> None:
    svc = DiagnosticService(uow, EventBus())
    assert await svc.ingest("owner", sid, ClientReport.model_validate(failed(sid, reason=reason))) == {
        "duplicate": False
    }
    async with uow.query() as tx:
        (row,) = (await tx.session.scalars(select(m.ServerObservation))).all()
    assert (row.result, row.reason, row.latency_ms) == ("failure", reason, None)


@pytest.mark.parametrize("mode", ["locked", "isolated"])
async def test_import_works_while_protected_but_grants_do_not(sid: str, uow, settings, mode: str) -> None:
    svc = DiagnosticService(uow, EventBus())
    pending = await svc.issue("owner", sid)
    await ServerService(uow, settings).change_protection("owner", sid, mode, 0, True)
    with pytest.raises(DomainError) as err:
        await svc.issue("owner", sid)
    assert err.value.http_status == 409
    with pytest.raises(DomainError):
        await svc.authorize(sid, pending)
    assert await svc.ingest("owner", sid, ClientReport.model_validate(sample(sid))) == {"duplicate": False}
    assert len(await svc.recent("owner", sid)) == 1
    async with uow.query() as tx:
        server = await tx.servers.get(sid)
        assert (server.protection_mode, server.status) == (mode, "unknown")


async def test_archived_server_refuses_grant_and_import(sid: str, uow, session_maker) -> None:
    async with seed(session_maker) as s:
        (await s.get(m.Server, sid)).archived_at = time.time()
    svc = DiagnosticService(uow, EventBus())
    for action in (svc.issue("owner", sid), svc.ingest("owner", sid, ClientReport.model_validate(sample(sid)))):
        with pytest.raises(BadRequest) as err:
            await action
        assert err.value.key == "server.archived"
    assert await svc.recent("owner", sid) == []


async def test_non_owners_and_reused_grant(sid: str, uow, session_maker) -> None:
    async with seed(session_maker) as s:
        member = await make_user(s, phone="+79001110001")
        admin = await make_user(s, phone="+79001110002", admin=True)
        stranger = await make_user(s, phone="+79001110003")
        group = await make_group(s, owner_id="owner")
        await add_member(s, group_id=group.id, user_id=member.id)
        await grant_group_server(s, group_id=group.id, server_id=sid, vpn_type="awg")
        foreign = await make_server(s, owner_id=stranger.id)
        await make_server_protocol(s, server_id=foreign.id, proto="awg", installed=True)
        sibling = await make_server(s, owner_id="owner", name="sibling")
    svc = DiagnosticService(uow, EventBus())
    for user in (member.id, admin.id, stranger.id):
        for action in (
            svc.issue(user, sid),
            svc.recent(user, sid),
            svc.ingest(user, sid, ClientReport.model_validate(sample(sid))),
        ):
            with pytest.raises(NotFound):
                await action
    token = await svc.issue("owner", sid)
    for other in (foreign.id, sibling.id):
        with pytest.raises(Forbidden):
            await svc.authorize(other, token)
        with pytest.raises(Forbidden):
            await svc.authorize(other, token, SIZES[0])
    assert await svc.authorize(sid, token) == "unknown"
    async with uow.query() as tx:
        assert not (await tx.session.scalars(select(m.ServerObservation))).all()


def _peer(token: str, address: str) -> Request:
    return Request({"type": "http", "headers": [(b"x-diagnostic-token", token.encode())], "client": (address, 40000)})


async def test_server_side_route_comparison(sid: str, uow, monkeypatch) -> None:
    # Documentation addresses are not global; treat TEST-NET-3 as global so the comparison runs.
    net = ipaddress.ip_network("203.0.113.0/24")
    monkeypatch.setattr(ipaddress.IPv4Address, "is_global", property(lambda self: self in net))
    svc = DiagnosticService(uow, EventBus())
    routes = {}
    for peer in ("203.0.113.10", "203.0.113.99", "10.0.0.1"):
        token = await svc.issue("owner", sid)
        response = await payload(sid, SIZES[0], uuid.uuid4(), _peer(token, peer), svc)
        routes[peer] = response.headers["X-Diagnostic-Route"]
    assert routes == {"203.0.113.10": "matched", "203.0.113.99": "mismatch", "10.0.0.1": "unknown"}
    matched = sample(sid)
    for row in matched["measurements"]:
        row["route"] = "matched"
    bypassed = sample(sid)
    bypassed["measurements"][2]["route"] = "mismatch"
    for data in (matched, bypassed):
        await svc.ingest("owner", sid, ClientReport.model_validate(data))
    async with uow.query() as tx:
        rows = {r.run_id: (r.result, r.reason) for r in await tx.session.scalars(select(m.ServerObservation))}
    assert rows == {matched["runId"]: ("success", "ok"), bypassed["runId"]: ("degraded", "route_unconfirmed")}


async def test_baseline_failures_never_alert_or_pair(uow, session_maker) -> None:
    async with seed(session_maker) as s:
        a = await make_server(s, owner_id="owner")
        b = await make_server(s, owner_id="owner", name="standby")
        for server in (a, b):
            await make_server_protocol(s, server_id=server.id, proto="awg", installed=True)
    svc = DiagnosticService(uow, EventBus())
    at = int(time.time()) - 600
    for server in (a, b):
        await svc.ingest("owner", server.id, ClientReport.model_validate(failed(server.id, "baseline") | {"at": at}))
    data = await history.overview(uow, "owner", a.id, "24h", b.id)
    (row,) = [r for r in data["series"] if r["serverId"] == a.id]
    assert (row["protocol"], row["attempts"], row["failures"]) == ("baseline", 1, 1)
    assert row["pairedWindows"] is None and row["jointFailures"] is None
    assert not [e for e in data["timeline"] if e.get("stage") == "transfer"]
    for server in (a, b):
        await svc.ingest("owner", server.id, ClientReport.model_validate(failed(server.id) | {"at": at}))
    data = await history.overview(uow, "owner", a.id, "24h", b.id)
    tunnel = next(r for r in data["series"] if r["serverId"] == a.id and r["protocol"] == "awg")
    assert (tunnel["pairedWindows"], tunnel["jointFailures"]) == (1, 1)
    # One failed run per server is a failed check, not a confirmed incident.
    assert not [e for e in data["timeline"] if e.get("stage") == "transfer" and e["notice"]]
    for server in (a, b):
        await svc.ingest("owner", server.id, ClientReport.model_validate(failed(server.id) | {"at": at + 60}))
    data = await history.overview(uow, "owner", a.id, "24h", b.id)
    alerts = [e for e in data["timeline"] if e.get("stage") == "transfer" and e["notice"]]
    assert {(e["serverId"], e["protocol"]) for e in alerts} == {(a.id, "awg"), (b.id, "awg")}


async def _hourly(uow, sid: str) -> dict[tuple[int, str, str], int]:
    async with uow.query() as tx:
        rows = await tx.session.scalars(
            select(m.ServerObservationHourly).where(m.ServerObservationHourly.server_id == sid)
        )
        return {(r.bucket, r.stage, r.source): r.attempts for r in rows}


async def _vpn_rows(uow, sid: str, at: float, sources: list[str]) -> None:
    async with uow.transaction() as tx:
        for i, source in enumerate(sources):
            history.record(tx, sid, owner_id="owner", stage="vpn", source=source, protocol="awg", transport="udp",
                           at=at + i, result="success", reason="ok", latency_ms=10)  # fmt: skip


async def test_late_report_keeps_totals_whose_detailed_rows_are_purged(uow, settings, session_maker) -> None:
    async with seed(session_maker) as s:
        server = await make_server(s, owner_id="owner")
        await make_server_protocol(s, server_id=server.id, proto="awg", installed=True)
        s.add(m.Setting(key=SETTING_RAW_RETENTION, value="3"))
    at = int(time.time()) - 5 * 86400
    hour = at - at % 3600
    await _vpn_rows(uow, server.id, hour, ["home"] * 10 + ["mobile"])
    await HostMetricsService(uow, settings).rollup_tick()
    async with uow.query() as tx:
        assert not (await tx.session.scalars(select(m.ServerObservation))).all()  # detailed rows already purged
    svc = DiagnosticService(uow, EventBus())
    await svc.ingest("owner", server.id, ClientReport.model_validate(failed(server.id) | {"at": hour + 100}))
    await svc.ingest("owner", server.id, ClientReport.model_validate(sample(server.id) | {"at": hour + 200}))
    # The late reports join their own series; totals of the purged series stay as rolled up.
    expected = {(hour, "vpn", "home"): 10, (hour, "vpn", "mobile"): 1, (hour, "transfer", "home"): 2}
    assert await _hourly(uow, server.id) == expected
    await HostMetricsService(uow, settings).rollup_tick()  # the next hourly job keeps them too
    assert await _hourly(uow, server.id) == expected
    data = await history.overview(uow, "owner", server.id, "7d", None)
    transfer = next(r for r in data["series"] if r["stage"] == "transfer")
    # One failed run and one partial run (route unconfirmed): neither counts as available.
    assert (transfer["attempts"], transfer["successes"], transfer["failures"]) == (2, 0, 1)
    assert (transfer["windowsObserved"], transfer["windowsUp"]) == (1, 0)


@pytest.mark.skipif(not os.environ.get("VPNHUB_TEST_PG_URL"), reason="needs concurrent PostgreSQL transactions")
async def test_late_report_during_rollup_of_its_hour_is_counted_once(uow, settings, session_maker) -> None:
    async with seed(session_maker) as s:
        server = await make_server(s, owner_id="owner")
        await make_server_protocol(s, server_id=server.id, proto="awg", installed=True)
    newest = int(time.time()) // 3600 * 3600 - 3600
    await _vpn_rows(uow, server.id, newest - 3600, ["home"] * 3)
    await _vpn_rows(uow, server.id, newest, ["home"] * 3)
    await history.rollup(uow, time.time(), retained_from=0)
    svc = DiagnosticService(uow, EventBus())
    for i in range(5):
        report = ClientReport.model_validate(sample(server.id) | {"at": newest + 60 + i})
        await asyncio.gather(history.rollup(uow, time.time(), retained_from=0), svc.ingest("owner", server.id, report))
    expected = {(newest - 3600, "vpn", "home"): 3, (newest, "vpn", "home"): 3, (newest, "transfer", "home"): 5}
    assert await _hourly(uow, server.id) == expected
    await history.rollup(uow, time.time(), retained_from=0)
    assert await _hourly(uow, server.id) == expected


@pytest.mark.skipif(not os.environ.get("VPNHUB_TEST_PG_URL"), reason="needs concurrent PostgreSQL transactions")
async def test_first_rollup_races_with_late_reports(uow, settings, session_maker) -> None:
    """Before the first rollup there is no hourly row to lock: concurrent first writers must still take turns."""
    async with seed(session_maker) as s:
        servers = [await make_server(s, owner_id="owner", name=f"s{i}", ip=f"203.0.113.{i + 1}") for i in range(3)]
        for server in servers:
            await make_server_protocol(s, server_id=server.id, proto="awg", installed=True)
    newest = int(time.time()) // 3600 * 3600 - 3600
    for server in servers:
        await _vpn_rows(uow, server.id, newest - 3600, ["home"] * 3)
        await _vpn_rows(uow, server.id, newest, ["home"] * 3)
    svc = DiagnosticService(uow, EventBus())
    reports = [
        svc.ingest("owner", server.id, ClientReport.model_validate(sample(server.id) | {"at": newest + 60 + i}))
        for server in servers
        for i in range(3)
    ]
    rollups = [history.rollup(uow, time.time(), retained_from=0) for _ in range(4)]
    await asyncio.gather(*rollups[:2], *reports, *rollups[2:])
    await history.rollup(uow, time.time(), retained_from=0)
    for server in servers:
        assert await _hourly(uow, server.id) == {
            (newest - 3600, "vpn", "home"): 3,
            (newest, "vpn", "home"): 3,
            (newest, "transfer", "home"): 3,
        }


class _Container:
    """Real diagnostic service; no session resolves, as for a request without a cookie."""

    def __init__(self, svc: DiagnosticService) -> None:
        nobody = SimpleNamespace(resolve=AsyncMock(return_value=None))
        self.items = {DiagnosticService: svc, AuthService: nobody, Uow: svc.uow}

    async def get(self, cls: type) -> object:
        return self.items[cls]


async def _http(app, method: str, target: str, headers: dict[str, str]) -> int:
    path, _, query = target.partition("?")
    scope = {
        "type": "http",
        "method": method,
        "path": path,
        "raw_path": path.encode(),
        "query_string": query.encode(),
        "headers": [(k.encode(), v.encode()) for k, v in headers.items()],
        "client": ("198.51.100.7", 40000),
        "server": ("hub.example.org", 443),
        "scheme": "https",
        "http_version": "1.1",
        "app": app,
    }
    status = {}

    async def receive() -> dict:
        return {"type": "http.request", "body": json.dumps(sample("x")).encode(), "more_body": False}

    async def send(message: dict) -> None:
        if message["type"] == "http.response.start":
            status["code"] = message["status"]

    await app(scope, receive, send)
    return status["code"]


async def test_unauthenticated_http_requests_are_refused(sid: str, uow) -> None:
    app = create_app()
    svc = DiagnosticService(uow, EventBus())
    app.state.dishka_container = _Container(svc)
    base = f"/api/v1/servers/{sid}/diagnostics"
    ajax = {"x-requested-with": "XMLHttpRequest", "content-type": "application/json"}
    assert await _http(app, "GET", f"{base}/reports", {}) == 401
    assert await _http(app, "POST", f"{base}/grant", ajax) == 401
    assert await _http(app, "POST", f"{base}/reports", ajax) == 401
    nonce = uuid.uuid4()
    assert await _http(app, "GET", f"{base}/permission?nonce={nonce}", {}) == 403
    assert await _http(app, "GET", f"{base}/payload/4096?nonce={nonce}", {"x-diagnostic-token": "Z" * 43}) == 403
    assert not svc._grants
    async with uow.query() as tx:
        assert not (await tx.session.scalars(select(m.ServerObservation))).all()
