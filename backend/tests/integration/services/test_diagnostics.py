"""Synthetic owner-only diagnostic workflow. Avoid real HTTP or VPN services."""

from __future__ import annotations

import hashlib
import json
import time
import uuid

import pytest
from pydantic import ValidationError
from sqlalchemy import select
from starlette.requests import Request

from tests.factories.orm import make_server, make_server_protocol, seed
from vpnhub.api.routers.diagnostics import ingest, payload
from vpnhub.core.errors import BadRequest, DomainError, Forbidden, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import EventBus
from vpnhub.services.auth import Identity
from vpnhub.services.diagnostics import SIZES, ClientReport, DiagnosticService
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
    assert len(await svc.recent("owner", sid)) == 2
    with pytest.raises(NotFound):
        await svc.recent("other", sid)
    async with uow.query() as tx:
        rows = (await tx.session.scalars(select(m.ServerObservation))).all()
        assert {r.source: r.reason for r in rows} == {"home": "interrupted", "mobile": "route_unconfirmed"}
        assert (await tx.servers.get(sid)).status == "unknown"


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
