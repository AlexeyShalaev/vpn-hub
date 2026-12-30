"""Is the server off, or is its address closed for some? Other people's networks are asked, see infra/globalping.py.

The hub stands in one place and the family in another: when neither gets an answer, both reasons look the same from
here. The check only says and offers, it never changes an address or a route. It runs when the owner presses the
button, or by itself when a server falls silent, if the administrator has switched that on.
"""

from __future__ import annotations

import asyncio
import time
from collections import defaultdict
from collections.abc import Collection
from dataclasses import dataclass
from typing import Any

import structlog

from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, NotFound, TooManyRequests
from vpnhub.infra import globalping
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus, get_event_bus
from vpnhub.infra.globalping import LimitError, Word
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services import evidence, history
from vpnhub.services.audit import AuditService
from vpnhub.services.auth import Identity
from vpnhub.services.protection import require_allowed

log = structlog.get_logger(__name__)

_SWITCH = "outside_check"
ROUND_GAP = 10.0  # seconds before the silent networks are asked once more
LEAST_AT_HOME = 4  # networks of the country that must have said something, or there is no conclusion
AUTO_PAUSE = 3600  # between two checks that the hub starts by itself for one server
AUTO_TRIES = 3  # for one silence, when the first ones have given no answer


@dataclass(frozen=True, slots=True)
class Net:
    """One network: it answers when any of its probes does, and is silent only after two rounds."""

    country: str
    city: str
    asn: int
    network: str
    home: bool
    ok: bool | None
    ms: int | None
    refused: bool

    def as_dict(self) -> dict[str, Any]:
        return {
            "country": self.country,
            "city": self.city,
            "network": self.network,
            "home": self.home,
            "ok": self.ok,
            "ms": self.ms,
            "refused": self.refused,
        }


def merge(first: Collection[Word], second: Collection[Word]) -> list[Net]:
    said: dict[tuple, list[Word]] = defaultdict(list)
    for word in (*first, *second):
        said[word.place].append(word)
    silent = [{word.place for word in words if word.ok is False} for words in (first, second)]
    nets = []
    for place, words in said.items():
        times = [word.ms for word in words if word.ok and word.ms]
        ok = True if any(word.ok for word in words) else False if all(place in one for one in silent) else None
        refused = ok is False and all(word.refused for word in words if word.ok is False)
        one = words[0]
        nets.append(
            Net(one.country, one.city, one.asn, one.network, one.home, ok, min(times) if times else None, refused)
        )
    return sorted(nets, key=lambda n: (n.country != globalping.RUSSIA, n.country, not n.home, n.city, n.network))


def verdict(nets: Collection[Net]) -> str:
    """closed   it answers abroad and in no network of Russia
    partly   two networks of Russia or more are silent, others answer
    open     it answers; one silent network is no sign
    nowhere  nobody gets an answer, here or abroad
    unknown  too few probes have said anything
    """
    here = [net for net in nets if net.country == globalping.RUSSIA and net.ok is not None]
    abroad = [net for net in nets if net.country != globalping.RUSSIA and net.ok is not None]
    if len(here) < LEAST_AT_HOME or not abroad:
        return "unknown"
    if any(net.ok for net in here):
        return "partly" if len({net.asn for net in here if not net.ok}) > 1 else "open"
    if any(net.ok for net in abroad):
        return "closed"
    return "nowhere" if len(abroad) > 1 else "unknown"


async def ask(address: str, port: int) -> list[Net]:
    """A probe can be broken by itself, so the silent ones are asked twice before they count."""
    first = await globalping.measure(address, port, globalping.PLACES)
    doubtful = [word for word in first if not word.ok]
    second: list[Word] = []
    if doubtful:
        await asyncio.sleep(ROUND_GAP)
        try:
            second = await globalping.measure(address, port, globalping.again(doubtful))
        except globalping.ERRORS as e:  # what has answered has answered, the rest stays unknown
            log.info("outside_check_half", error=str(e))
            if isinstance(e, LimitError) and verdict(merge(first, ())) == "unknown":
                raise
    return merge(first, second)


@dataclass(frozen=True, slots=True)
class _Job:
    sid: str
    host: str
    proto: str
    port: int
    started: float


def _known(server: m.Server) -> dict[str, Any]:
    return (server.probe_evidence or {}).get("outside") or {}


def _keep(server: m.Server, known: dict[str, Any]) -> None:
    server.probe_evidence = {**(server.probe_evidence or {}), "outside": known}


def _silence(server: m.Server) -> float | None:
    """One silence of a server lasts from its last answer to the next one."""
    at: float | None = (server.probe_evidence or {}).get("tcp", {}).get("lastSuccessAt")
    return at


def is_due(server: m.Server, now: float) -> bool:
    """Whether the hub should ask by itself: once for one silence, again only when nothing came out of it."""
    silence, known = _silence(server), _known(server)
    if (
        server.archived_at is not None
        or server.protection_mode == "isolated"
        or silence is None
        or not evidence.is_down(server)
        or evidence.is_updating(server)
        or now - (known.get("startedAt") or 0) < AUTO_PAUSE
    ):
        return False
    result = known.get("result")
    if result is not None and result["at"] > silence and result["code"] != "unknown":
        return False
    return known.get("silence") != silence or known.get("tries", 0) < AUTO_TRIES


class OutsideService:
    def __init__(self, uow: Uow, bus: EventBus | None = None) -> None:
        self.uow = uow
        self.bus = bus or get_event_bus()
        self._tasks: set[asyncio.Task[None]] = set()
        self._full_until = 0.0  # no tests are left until then

    # ---- the switch of the administrator ----

    @staticmethod
    async def _on(tx: UowTransaction) -> bool:
        return await tx.settings.get_value(_SWITCH) == "on"

    async def current(self) -> dict[str, bool]:
        async with self.uow.query() as tx:
            return {"on": await self._on(tx)}

    async def switch(self, actor: Identity, on: bool) -> dict[str, bool]:
        async with self.uow.transaction() as tx:
            if await self._on(tx) != on:
                await tx.settings.set_value(_SWITCH, "on" if on else "off")
                AuditService.record_tx(tx, actor=actor, type=audit_types.OUTSIDE_CHECK, meta={"on": on})
        return {"on": on}

    # ---- the button of the owner ----

    async def start(self, owner_id: str, sid: str) -> dict[str, Any]:
        """Starts a check and does not wait for it: silence takes half a minute. The page hears of the end."""
        now = time.time()
        if now < self._full_until:
            raise _full(self._full_until - now)
        async with self.uow.query() as tx:
            host = self._ready(await tx.session.get(m.Server, sid), owner_id).ip
        if await globalping.public_address(host) is None:
            raise BadRequest(key="outside.not_public")
        async with self.uow.transaction() as tx:
            server = self._ready(await tx.session.get(m.Server, sid, with_for_update=True), owner_id)
            job = self._claim(server, time.time())
            view = evidence.outside(server)
        if job is not None:
            task = asyncio.create_task(self._run(job))
            self._tasks.add(task)
            task.add_done_callback(self._tasks.discard)
            self.bus.publish(TOPIC_SERVER, sid)
        return view

    @staticmethod
    def _ready(server: m.Server | None, owner_id: str) -> m.Server:
        if server is None or server.owner_user_id != owner_id:
            raise NotFound(key="server.not_found")
        if server.archived_at is not None:
            raise BadRequest(key="server.archived")
        if evidence.is_updating(server):
            raise BadRequest(key="server.system_updating")
        require_allowed(server.protection_mode, tcp=True)
        return server

    @staticmethod
    def _claim(server: m.Server, now: float) -> _Job | None:
        """Under the lock of the row: two hubs or two clicks give one check. None when one is on its way."""
        if evidence.outside(server, now)["running"]:
            return None
        known = {key: value for key, value in _known(server).items() if key != "failed"}
        _keep(server, {**known, "runningSince": now, "startedAt": now})
        proto, port = evidence.outside_target(server)
        return _Job(server.id, server.ip, proto, port, now)

    # ---- by itself ----

    async def run_tick(self) -> int:
        """After every look of the monitor. Servers one after another: they share the tests of one hour."""
        now = time.time()
        if now < self._full_until:
            return 0
        async with self.uow.query() as tx:
            if not await self._on(tx):
                return 0
            due = [server.id for server in await tx.servers.active() if is_due(server, now)]
        done = 0
        for sid in due:
            if time.time() < self._full_until:
                break
            job = await self._claim_due(sid)
            if job is not None:
                self.bus.publish(TOPIC_SERVER, sid)
                await self._run(job)
                done += 1
        return done

    async def _claim_due(self, sid: str) -> _Job | None:
        async with self.uow.transaction() as tx:
            server = await tx.session.get(m.Server, sid, with_for_update=True)
            now = time.time()
            if server is None or not await self._on(tx) or not is_due(server, now):
                return None
            silence, known = _silence(server), _known(server)
            tries = known.get("tries", 0) if known.get("silence") == silence else 0
            job = self._claim(server, now)
            if job is not None:
                _keep(server, {**_known(server), "silence": silence, "tries": tries + 1})
            return job

    # ---- the check ----

    async def _run(self, job: _Job) -> None:
        result: dict[str, Any] | None = None
        failed: dict[str, Any] | None = None
        try:
            address = await globalping.public_address(job.host)
            if address is None:
                raise ValueError("no public address")
            nets = await ask(address, job.port)
            result = {
                "at": time.time(),
                "proto": job.proto,
                "port": job.port,
                "code": verdict(nets),
                "nets": [net.as_dict() for net in nets],
            }
        except LimitError as e:
            self._full_until = time.time() + e.wait
            failed = {"at": time.time(), "code": "limit", "until": self._full_until}
        except globalping.ERRORS as e:
            log.warning("outside_check_failed", server=job.sid, error=str(e) or type(e).__name__)
            failed = {"at": time.time(), "code": "unavailable"}
        async with self.uow.transaction() as tx:
            server = await tx.session.get(m.Server, job.sid, with_for_update=True)
            # another address, or the evidence was reset meanwhile: these words are about nothing
            if server is None or server.ip != job.host or _known(server).get("runningSince") != job.started:
                return
            known = {**_known(server), "runningSince": None}
            _keep(server, {**known, "failed": failed} if result is None else {**known, "result": result})
            if result is not None and result["code"] != "unknown":
                history.record(
                    tx,
                    job.sid,
                    owner_id=server.owner_user_id,
                    stage="service",
                    source="panel",
                    protocol=None,
                    transport=None,
                    at=result["at"],
                    result="changed",
                    reason=f"outside_{result['code']}",
                )
        self.bus.publish(TOPIC_SERVER, job.sid)


def _full(seconds: float) -> TooManyRequests:
    wait = max(1, round(seconds))
    return TooManyRequests(retry_after=wait, key="outside.limit", params={"minutes": -(-wait // 60)})
