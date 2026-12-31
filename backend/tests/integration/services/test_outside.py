"""The check from other networks, whole: the button, the check by itself, and what stays in the database."""

from __future__ import annotations

import asyncio
import json
import os
import time
from typing import Any

import pytest
from sqlalchemy import select

from tests.factories.orm import make_server, make_server_protocol, make_user, seed
from tests.integration.services.test_protection import _post
from vpnhub.api.deps import require_admin, require_user
from vpnhub.api.entrypoint import create_app
from vpnhub.core.errors import BadRequest, DomainError, NotFound, TooManyRequests
from vpnhub.infra import globalping
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.globalping import LimitError
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.uow import Uow
from vpnhub.services import outside
from vpnhub.services.auth import Identity
from vpnhub.services.evidence import record_probe
from vpnhub.services.outside import AUTO_PAUSE, AUTO_TRIES, OutsideService
from vpnhub.services.servers import ServerService

pytestmark = pytest.mark.integration

ADDRESS = "203.0.113.10"
RUSSIA = set(range(100, 109))
ABROAD = {200, 201}


class World:
    """Globalping and its probes: six homes and three data centres in Russia, one network each in DE and NL."""

    def __init__(self) -> None:
        self.silent: set[int] = set()
        self.refusing: set[int] = set()
        self.broken: set[int] = set()
        self.better: set[int] = set()  # they answer the second time
        self.error: list[Exception | None] = []
        self.stuck = False
        self.checks: list[dict[str, Any]] = []
        self.rows: dict[str, list[dict[str, Any]]] = {}

    def __call__(self, url: str, body: dict[str, Any] | None = None) -> Any:
        if body is None:
            rows = self.rows[url.rsplit("/", 1)[1]]
            return {"status": "in-progress" if self.stuck else "finished", "results": rows}
        error = self.error.pop(0) if self.error else None
        if error is not None:
            raise error
        self.checks.append(body)
        number = f"m{len(self.checks)}"
        self.rows[number] = [row for place in body["locations"] for row in self._ask(place)]
        return {"id": number}

    def _ask(self, place: dict[str, Any]) -> list[dict[str, Any]]:
        home = "eyeball-network" in place.get("tags", [])
        if "asn" in place:
            found = [place["asn"]] * place["limit"]
            self.silent -= self.better
        elif place["country"] == "RU":
            found = list(range(100, 106) if home else range(106, 109))
        else:
            found = [200 if place["country"] == "DE" else 201]
        return [self._row(asn, place["country"], home) for asn in found]

    def _row(self, asn: int, country: str, home: bool) -> dict[str, Any]:
        tags = ["eyeball-network" if home else "datacenter-network"]
        probe = {"country": country, "city": f"City {asn}", "asn": asn, "network": f"Net {asn}", "tags": tags}
        if self.stuck:
            return {"probe": probe, "result": {"status": "in-progress", "rawOutput": ""}}
        if asn in self.broken:
            return {"probe": probe, "result": {"status": "failed", "failureSource": "internal", "rawOutput": "x"}}
        lost = asn in self.silent | self.refusing
        took = 1050 if asn in self.refusing else 13990
        return {
            "probe": probe,
            "result": {
                "status": "finished",
                "rawOutput": f"3 packets transmitted, 0 received, 100% packet loss, time {took} ms" if lost else "",
                "stats": {"rcv": 0 if lost else 3, "avg": None if lost else 41.6},
            },
        }


@pytest.fixture
def world(monkeypatch) -> World:
    async def public_address(host: str) -> str | None:
        return None if host.startswith("10.") else host

    world = World()
    monkeypatch.setattr(globalping, "_call", world)
    monkeypatch.setattr(globalping, "_POLL", 0)
    monkeypatch.setattr(globalping, "public_address", public_address)
    monkeypatch.setattr(outside, "ROUND_GAP", 0)
    return world


async def _server(session_maker, *protos: str, silent: bool = True) -> tuple[str, str]:
    """A server that has answered the hub an hour ago and, when `silent`, not since."""
    async with seed(session_maker) as s:
        owner = await make_user(s)
        server = await make_server(s, owner_id=owner.id, name="Amsterdam", ip=ADDRESS)
        for proto in protos or ("xray", "awg"):
            await make_server_protocol(s, server_id=server.id, proto=proto, port="443", installed=True, running=True)
        now = time.time()
        record_probe(server, ProbeResult(True, 40, "SSH"), now - 3600)
        for ago in (400, 280, 160) if silent else ():
            record_probe(server, ProbeResult(False, None, "таймаут"), now - ago)
        server.status, server.last_check_at = "offline" if silent else "online", now - 160
        return owner.id, server.id


async def _check(service: OutsideService, owner: str, sid: str) -> dict[str, Any]:
    await service.start(owner, sid)
    await asyncio.gather(*service._tasks)
    return await _seen(service, owner, sid)


async def _seen(service: OutsideService, owner: str, sid: str) -> dict[str, Any]:
    async with service.uow.query() as tx:
        server = await tx.session.get(m.Server, sid)
        assert server is not None
        return outside.evidence.outside(server)


async def _change(session_maker, sid: str, **evidence: Any) -> None:
    async with session_maker() as s, s.begin():
        server = await s.get(m.Server, sid)
        known = server.probe_evidence["outside"]
        server.probe_evidence = {**server.probe_evidence, "outside": {**known, **evidence}}


@pytest.fixture
def service(uow, world) -> OutsideService:
    return OutsideService(uow)


@pytest.mark.parametrize(
    ("silent", "refusing", "broken", "code"),
    [
        pytest.param(RUSSIA, set(), set(), "closed", id="closed in Russia"),
        pytest.param({100, 101, 107}, set(), set(), "partly", id="closed in a part of the networks"),
        pytest.param(set(), set(), set(), "open", id="works, the hub does not see it"),
        pytest.param(RUSSIA | ABROAD, set(), set(), "nowhere", id="off"),
        pytest.param(set(), RUSSIA | ABROAD, set(), "nowhere", id="the port is closed"),
        pytest.param(set(), set(), RUSSIA - {100, 101, 102}, "unknown", id="too few probes"),
    ],
)
async def test_the_button_and_the_five_conclusions(
    uow, settings, session_maker, world, service, silent, refusing, broken, code
) -> None:
    owner, sid = await _server(session_maker)
    world.silent, world.refusing, world.broken = silent, refusing, broken
    before = await service.start(owner, sid)
    assert before["running"] is True
    await asyncio.gather(*service._tasks)

    server = await ServerService(uow, settings).get(owner, sid)
    found = server["outside"]
    assert (found["running"], found["failed"], found["target"]) == (False, None, {"proto": "xray", "port": 443})
    result = found["result"]
    assert (result["code"], result["fresh"], result["port"], len(result["nets"])) == (code, True, 443, 11)
    assert [net["ok"] for net in result["nets"]].count(False) == len(silent | refusing)
    assert all(net["refused"] for net in result["nets"] if net["ok"] is False) is not bool(silent)
    assert server["reach"] is None, "nobody of the family has said anything, and the page still has the result"
    assert server["ip"] == ADDRESS

    asked = silent | refusing | broken
    assert [check["target"] for check in world.checks] == [ADDRESS] * (2 if asked else 1)
    assert {place["asn"] for check in world.checks[1:] for place in check["locations"]} == asked
    assert not any("Amsterdam" in json.dumps(check) or "VPN" in json.dumps(check) for check in world.checks)
    async with session_maker() as s:
        notes = await s.scalars(select(m.ServerObservation.reason).where(m.ServerObservation.server_id == sid))
        assert list(notes) == ([] if code == "unknown" else [f"outside_{code}"])


async def test_networks_that_answer_the_second_time_are_not_silent(session_maker, world, service) -> None:
    owner, sid = await _server(session_maker)
    world.silent, world.better = RUSSIA | {200}, RUSSIA
    result = (await _check(service, owner, sid))["result"]
    assert result["code"] == "open"
    assert [net["network"] for net in result["nets"] if not net["ok"]] == ["Net 200"]


async def test_a_server_with_udp_only_is_asked_by_ssh(session_maker, world, service) -> None:
    owner, sid = await _server(session_maker, "awg", "hysteria2")
    found = await _check(service, owner, sid)
    assert (found["target"], found["result"]["proto"]) == ({"proto": "ssh", "port": 22}, "ssh")
    assert world.checks[0]["measurementOptions"]["port"] == 22


async def test_no_tests_are_left__the_owner_hears_when_to_come_back(session_maker, world, service) -> None:
    owner, sid = await _server(session_maker)
    world.error = [LimitError(1500)]
    found = await _check(service, owner, sid)
    assert (found["running"], found["result"], found["failed"]["code"]) == (False, None, "limit")
    assert 1400 < found["failed"]["until"] - time.time() <= 1500
    with pytest.raises(TooManyRequests) as caught:
        await service.start(owner, sid)
    assert (caught.value.retry_after > 1400, caught.value.params) == (True, {"minutes": 25})
    assert world.checks == [], "nobody is asked before that"
    service._full_until = 0
    assert (await _check(service, owner, sid))["failed"] is None


async def test_the_tests_end_between_the_two_rounds(session_maker, world, service) -> None:
    owner, sid = await _server(session_maker)
    world.silent, world.error = set(RUSSIA), [None, LimitError(60)]
    found = await _check(service, owner, sid)
    assert (found["result"], found["failed"]["code"]) == (None, "limit"), (
        "silence was not confirmed: no word of a block"
    )
    service._full_until = 0
    world.silent, world.error = {100}, [None, LimitError(60)]
    result = (await _check(service, owner, sid))["result"]
    assert (result["code"], [net["ok"] for net in result["nets"]].count(None)) == ("open", 1)


@pytest.mark.parametrize("error", [TimeoutError(), OSError("no route"), ValueError("not json"), KeyError("id")])
async def test_globalping_does_not_answer(session_maker, world, service, error) -> None:
    owner, sid = await _server(session_maker)
    known = (await _check(service, owner, sid))["result"]
    world.error = [error]
    found = await _check(service, owner, sid)
    assert (found["running"], found["failed"]["code"]) == (False, "unavailable")
    assert found["result"] == known, "what was known stays"


async def test_a_measurement_that_never_ends(session_maker, world, service, monkeypatch) -> None:
    monkeypatch.setattr(globalping, "_DEADLINE", 0.05)
    owner, sid = await _server(session_maker)
    world.stuck = True
    result = (await _check(service, owner, sid))["result"]
    assert (result["code"], {net["ok"] for net in result["nets"]}) == ("unknown", {None})


async def test_two_clicks_give_one_check(uow, session_maker, world, service, monkeypatch) -> None:
    monkeypatch.setattr(globalping, "_POLL", 0.5)  # the first one is still on its way when the others come
    owner, sid = await _server(session_maker)
    other = OutsideService(uow)  # another hub with the same database
    for hub in (service, service, other):
        assert (await hub.start(owner, sid))["running"] is True
    await asyncio.gather(*service._tasks, *other._tasks)
    assert len(world.checks) == 1
    await _change(session_maker, sid, runningSince=time.time() - 30)
    assert (await service.start(owner, sid))["running"] is True
    assert not service._tasks
    await _change(session_maker, sid, runningSince=time.time() - 900)  # its hub was restarted in the middle
    assert (await _check(service, owner, sid))["running"] is False
    assert len(world.checks) == 2


async def test_what_cannot_be_checked_is_refused_before_anything_is_sent(session_maker, world, service) -> None:
    owner, sid = await _server(session_maker)
    with pytest.raises(NotFound):
        await service.start("somebody", sid)
    with pytest.raises(NotFound):
        await service.start(owner, "nothing")
    for change, error in (
        ({"ip": "10.0.0.5"}, BadRequest),
        ({"archived_at": 1.0}, BadRequest),
        ({"system_update": {"phase": "restarting"}}, BadRequest),
        ({"protection_mode": "isolated"}, DomainError),
    ):
        async with session_maker() as s, s.begin():
            server = await s.get(m.Server, sid)
            before = {name: getattr(server, name) for name in change}
            for name, value in change.items():
                setattr(server, name, value)
        with pytest.raises(error):
            await service.start(owner, sid)
        async with session_maker() as s, s.begin():
            server = await s.get(m.Server, sid)
            for name, value in before.items():
                setattr(server, name, value)
    assert world.checks == []


async def test_a_new_address_forgets_the_check(uow, settings, session_maker, world, service, monkeypatch) -> None:
    owner, sid = await _server(session_maker)
    assert (await _check(service, owner, sid))["result"] is not None
    await ServerService(uow, settings).update(owner, sid, {"ip": "203.0.113.99"})
    assert (await _seen(service, owner, sid))["result"] is None

    async def moved_meanwhile(address: str, port: int) -> list:
        await ServerService(uow, settings).update(owner, sid, {"ip": "203.0.113.77"})
        return []

    monkeypatch.setattr(outside, "ask", moved_meanwhile)
    assert (await _check(service, owner, sid))["result"] is None, "the words are about the old address"


# ---- by itself ----


ADMIN = Identity("admin", "a", "Admin", "", "owner")


async def test_nothing_is_sent_while_the_switch_is_off(session_maker, world, service) -> None:
    await _server(session_maker)
    assert await service.current() == {"on": False}
    assert await service.run_tick() == 0
    await service.switch(ADMIN, True)
    await service.switch(ADMIN, True)  # nothing has changed: no event
    await service.switch(ADMIN, False)
    assert await service.run_tick() == 0
    assert world.checks == []
    async with session_maker() as s:
        found = await s.scalars(select(m.AuditEvent.meta_json).where(m.AuditEvent.type == "hub.outside_check"))
        assert sorted(json.loads(meta)["on"] for meta in found) == [False, True]


async def test_one_check_for_one_silence(session_maker, world, service) -> None:
    owner, sid = await _server(session_maker)
    await service.switch(ADMIN, True)
    assert [await service.run_tick(), await service.run_tick()] == [1, 0]
    await _change(session_maker, sid, startedAt=time.time() - AUTO_PAUSE - 1)
    assert await service.run_tick() == 0, "the answer is known"
    async with session_maker() as s, s.begin():  # it has come back and fallen silent once more
        server = await s.get(m.Server, sid)
        record_probe(server, ProbeResult(True, 40, "SSH"), time.time())
        for i in range(3):
            assert await service.run_tick() == 0
            record_probe(server, ProbeResult(False, None, "таймаут"), time.time() + i)
    assert await service.run_tick() == 1
    assert (await _seen(service, owner, sid))["result"]["code"] == "open"


@pytest.mark.skipif(not os.environ.get("VPNHUB_TEST_PG_URL"), reason="SQLite does not lock rows")
async def test_two_hubs_at_the_same_moment(uow, session_maker, world, service, monkeypatch) -> None:
    monkeypatch.setattr(globalping, "_POLL", 0.5)
    owner, sid = await _server(session_maker)
    await service.switch(ADMIN, True)
    other = OutsideService(uow)
    done = await asyncio.gather(service.run_tick(), other.run_tick())
    assert (sum(done), len(world.checks)) == (1, 1)
    await asyncio.gather(*(hub.start(owner, sid) for hub in (service, other, service, other)))
    await asyncio.gather(*service._tasks, *other._tasks)
    assert len(world.checks) == 2


async def test_a_failed_check_is_repeated_after_a_pause_and_not_for_ever(session_maker, world, service) -> None:
    _, sid = await _server(session_maker)
    await service.switch(ADMIN, True)
    for i in range(AUTO_TRIES + 2):
        world.error = [TimeoutError()]
        assert await service.run_tick() == (1 if i < AUTO_TRIES else 0)
        assert await service.run_tick() == 0, "a pause comes first"
        await _change(session_maker, sid, startedAt=time.time() - AUTO_PAUSE - 1)


async def test_the_hub_waits_when_no_tests_are_left(session_maker, world, service) -> None:
    await _server(session_maker)
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001112255")
        server = await make_server(s, owner_id=owner.id, status="offline", ip="203.0.113.20")
        record_probe(server, ProbeResult(True, 40, "SSH"), time.time() - 3600)
        for _ in range(3):
            record_probe(server, ProbeResult(False, None, "таймаут"), time.time())
    await service.switch(ADMIN, True)
    world.error = [LimitError(600)]
    assert await service.run_tick() == 1, "the second server is not asked about"
    assert await service.run_tick() == 0
    service._full_until = 0
    assert await service.run_tick() == 1


async def test_a_server_that_answers_is_left_alone(session_maker, world, service) -> None:
    await _server(session_maker, silent=False)
    await service.switch(ADMIN, True)
    assert await service.run_tick() == 0
    assert world.checks == []


async def test_the_routes(uow, settings, session_maker, world, service) -> None:
    owner, sid = await _server(session_maker)

    class Container:
        async def get(self, cls: type) -> Any:
            return {OutsideService: service, Uow: uow}.get(cls) or cls(uow, settings)

    app = create_app()
    app.state.dishka_container = Container()
    app.dependency_overrides[require_user] = lambda: Identity("user", owner, "Owner", "", "owner")
    status, body = await _post(app, f"/api/v1/servers/{sid}/outside", {})
    assert (status, body["running"]) == (202, True)
    await asyncio.gather(*service._tasks)
    service._full_until = time.time() + 90
    status, body = await _post(app, f"/api/v1/servers/{sid}/outside", {})
    assert (status, body["code"]) == (429, "TOO_MANY_REQUESTS")
    assert "2 мин" in body["message"]
    path = "/api/v1/admin/system/outside-check"
    assert (await _post(app, path, {"on": True}, "PUT"))[0] in (401, 403), "the switch is for the administrator"
    app.dependency_overrides[require_admin] = lambda: ADMIN
    assert await _post(app, path, {"on": True}, "PUT") == (200, {"on": True})
    assert (await _post(app, path, {"on": "yes"}, "PUT"))[0] == 422
