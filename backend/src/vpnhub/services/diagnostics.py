"""Short-lived, owner-issued grants and untrusted transfer reports. No outbound I/O."""

from __future__ import annotations

import hashlib
import ipaddress
import secrets
import time
from collections.abc import Mapping
from dataclasses import dataclass
from typing import Annotated, Literal, Self

import structlog
from pydantic import BaseModel, ConfigDict, Field, ValidationError, model_validator
from pydantic.alias_generators import to_camel
from sqlalchemy import select
from sqlalchemy.exc import SQLAlchemyError

from vpnhub.core.errors import BadRequest, Forbidden, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus
from vpnhub.infra.provisioning.constants import PROTOCOLS
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services import evidence, history
from vpnhub.services.protection import require_allowed

log = structlog.get_logger(__name__)

SIZES = (4096, 65536, 1048576)
UNREACHED = ("dns", "connection", "tls", "timeout")
_REACH_BYTES = 8192
_REACH_EVERY = 60  # seconds between two reports of one device
# Conclusions that are noted in the history of a server.
_NOTED = {"blocked": "blocked", "some": "partlyBlocked", "protocol": "protocolClosed", "fine": "reachable"}


class Measurement(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True, alias_generator=to_camel)
    expected_bytes: int = Field(ge=4096, le=1048576)
    received_bytes: int = Field(ge=0, le=1048576)
    status: int | None = Field(ge=100, le=599)
    ttfb_ms: int | None = Field(ge=0, le=30000)
    family: Literal["ipv4", "ipv6"]
    route: Literal["matched", "mismatch", "unknown"]
    integrity: bool
    reason: Literal["ok", "timeout", "interrupted", "corrupt", "http", "invalid_response", "connection", "tls", "dns"]


class DnsLookup(BaseModel):
    """How the client resolved the Hub name, before any request. A cached answer takes about 0 ms."""

    model_config = ConfigDict(extra="forbid", strict=True, alias_generator=to_camel)
    result: Literal["ok", "timeout", "failed"]
    ms: int = Field(ge=0, le=30000)


class ClientReport(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True, alias_generator=to_camel)
    version: int = Field(ge=1, le=1)
    run_id: str = Field(pattern=r"^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$")
    server_id: str = Field(pattern=r"^[a-zA-Z0-9_-]{1,32}$")
    at: int = Field(ge=0, le=253402300799)
    network: Literal["home", "mobile"]
    mode: Literal["baseline", "tunnel"]
    protocol: str = Field(min_length=1, max_length=24)
    # "unconfirmed": the Hub was never reached before a permission answer. View-only, never imported.
    permission: Literal["confirmed", "unconfirmed"] = "confirmed"
    dns: DnsLookup | None = None  # absent in reports of older clients
    measurements: list[Measurement] = Field(min_length=1, max_length=3)

    @model_validator(mode="after")
    def consistent(self) -> Self:
        if self.protocol not in PROTOCOLS:
            raise ValueError("protocol")
        unreached = self.permission == "unconfirmed"
        if self.dns and (self.dns.result == "ok") == (self.measurements[0].reason == "dns"):
            raise ValueError("dns")
        for index, row in enumerate(self.measurements):
            # DNS is resolved once, before any request, so it can only fail an unconfirmed run.
            if row.reason == "dns" and not unreached:
                raise ValueError("unreached")
            if unreached and (
                len(self.measurements) != 1 or row.reason not in UNREACHED or row.received_bytes or row.status
            ):
                raise ValueError("unreached")
            if row.expected_bytes != SIZES[index] or row.received_bytes > row.expected_bytes:
                raise ValueError("size")
            if row.received_bytes and row.status != 200:
                raise ValueError("status")
            if row.family != self.measurements[0].family or (row.received_bytes and row.ttfb_ms is None):
                raise ValueError("sample")
            if row.integrity != (row.reason == "ok") or (not row.integrity and index != len(self.measurements) - 1):
                raise ValueError("integrity")
            if row.reason in ("ok", "corrupt") and (row.status != 200 or row.received_bytes != row.expected_bytes):
                raise ValueError("incomplete")
        if self.measurements[-1].integrity and len(self.measurements) != len(SIZES):
            raise ValueError("missing")
        return self


# milliseconds of the answer (0 — silent), for how many seconds it is so, how many seconds ago it was seen last
Word = tuple[
    Annotated[int, Field(ge=0, le=60_000)],
    Annotated[int, Field(ge=0)],
    Annotated[int, Field(ge=0, le=evidence.REACH_WINDOW)],
]


class ReachReport(BaseModel):
    """What the app of the family says about the servers of this Hub, and nothing else: no sites, no addresses,
    no names of networks. Ages instead of clock times: clocks of phones are wrong.

    with: "server/protocol" → id of the settings it answers with, when the usual ones do not work there."""

    model_config = ConfigDict(strict=True)
    v: Literal[1]
    net: Literal["mobile", "other"]
    rev: str = Field(max_length=64)  # revision of the profile the app works with
    seen: dict[str, dict[str, Word]] = Field(max_length=64)
    variants: dict[str, Annotated[str, Field(pattern="^[a-z0-9]{1,16}$")]] = Field({}, alias="with", max_length=64)

    @classmethod
    def read(cls, raw: str) -> ReachReport | None:
        """None for anything that is not a small correct report: the app gets its profile in any case."""
        if not raw or len(raw) > _REACH_BYTES:
            return None
        try:
            return cls.model_validate_json(raw)
        except ValidationError:
            return None


@dataclass
class _Grant:
    sid: str
    owner: str
    revision: int
    expires: float
    step: int = 0


def _digest(token: str) -> bytes:
    return hashlib.sha256(token.encode()).digest()


def _route(peer: str | None, expected: str) -> str:
    try:
        actual = ipaddress.ip_address(peer or "")
        exit_ip = ipaddress.ip_address(expected)
    except ValueError:
        return "unknown"
    if actual.version != exit_ip.version or not actual.is_global or not exit_ip.is_global:
        return "unknown"
    return "matched" if actual == exit_ip else "mismatch"


class DiagnosticService:
    def __init__(self, uow: Uow, bus: EventBus) -> None:
        self.uow = uow
        self.bus = bus
        self._grants: dict[bytes, _Grant] = {}
        self._reached: dict[str, float] = {}

    @staticmethod
    async def _owned(tx: UowTransaction, owner: str, sid: str, *, active: bool) -> m.Server:
        query = select(m.Server).where(m.Server.id == sid, m.Server.owner_user_id == owner)
        if active:
            query = query.with_for_update()
        server = await tx.session.scalar(query)
        if not server:
            raise NotFound(key="server.not_found")
        if active:
            require_allowed(server.protection_mode)
            if server.archived_at is not None:
                raise BadRequest(key="server.archived")
        return server

    async def issue(self, owner: str, sid: str) -> str:
        async with self.uow.transaction() as tx:
            server = await self._owned(tx, owner, sid, active=True)
            now = time.monotonic()
            self._grants = {k: g for k, g in self._grants.items() if g.expires > now and g.sid != sid}
            if len(self._grants) >= 512:
                raise Forbidden()
            token = secrets.token_urlsafe(32)
            self._grants[_digest(token)] = _Grant(sid, owner, server.protection_revision, now + 180)
            return token

    async def authorize(self, sid: str, token: str, size: int | None = None, peer: str | None = None) -> str:
        if len(token) != 43:
            raise Forbidden()
        key = _digest(token)
        grant = self._grants.get(key)
        if not grant or grant.sid != sid or grant.expires <= time.monotonic():
            raise Forbidden()
        async with self.uow.transaction() as tx:
            server = await self._owned(tx, grant.owner, sid, active=True)
            if (
                grant.revision != server.protection_revision
                or grant.expires <= time.monotonic()
                or self._grants.get(key) is not grant
            ):
                raise Forbidden()
            if size is not None:
                if size != SIZES[grant.step]:
                    raise Forbidden()
                grant.step += 1
                if grant.step == len(SIZES):
                    del self._grants[key]
            return _route(peer, server.ip)

    async def ingest(self, owner: str, sid: str, report: ClientReport) -> dict:
        if report.permission != "confirmed":
            raise BadRequest(key="diagnostics.unconfirmed")
        if report.server_id != sid or not time.time() - 30 * 86400 <= report.at <= time.time() + 60:
            raise BadRequest(key="diagnostics.invalid")
        async with self.uow.transaction() as tx:
            # Earlier results stay importable while protected: this only writes to the database.
            server = await self._owned(tx, owner, sid, active=False)
            if server.archived_at is not None:
                raise BadRequest(key="server.archived")
            o = m.ServerObservation
            data = report.model_dump(by_alias=True)
            if report.dns is None:
                del data["dns"]  # same shape as reports stored before the field existed: duplicates compare equal
            previous = await tx.session.scalar(
                select(o.client_report).where(o.server_id == sid, o.owner_user_id == owner, o.run_id == report.run_id)
            )
            if previous is not None:
                if previous != data:
                    raise BadRequest(key="diagnostics.invalid")
                return {"duplicate": True}
            if not any(p.proto == report.protocol and p.installed for p in server.protocols):
                raise BadRequest(key="server.protocol_not_installed")
            last = report.measurements[-1]
            reason: str = last.reason
            result = "success" if last.integrity else "failure"
            if last.integrity and report.mode == "tunnel" and any(r.route != "matched" for r in report.measurements):
                result, reason = "degraded", "route_unconfirmed"
            protocol = report.protocol if report.mode == "tunnel" else history.BASELINE
            history.record(
                tx,
                sid,
                owner_id=owner,
                stage="transfer",
                source=report.network,
                protocol=protocol,
                transport="HTTPS",
                at=report.at,
                result=result,
                reason=reason,
                latency_ms=last.ttfb_ms,
                run_id=report.run_id,
                client_report=data,
            )
            await history.merge_late(
                tx,
                sid,
                owner,
                source=report.network,
                stage="transfer",
                protocol=protocol,
                transport="HTTPS",
                at=report.at,
                result=result,
                latency_ms=last.ttfb_ms,
            )
        self.bus.publish(TOPIC_SERVER, sid)
        return {"duplicate": False}

    async def recent(self, owner: str, sid: str) -> list[dict]:
        async with self.uow.query() as tx:
            await self._owned(tx, owner, sid, active=False)
            o = m.ServerObservation
            reports = await tx.session.scalars(
                select(o.client_report)
                .where(
                    o.owner_user_id == owner,
                    o.server_id == sid,
                    o.stage == "transfer",
                    o.run_id.is_not(None),
                    o.at >= time.time() - 30 * 86400,
                )
                .order_by(o.at.desc())
                .limit(20)
            )
            return [r for r in reports if r]

    async def reach(self, device: str, allowed: Mapping[str, set[str]], report: ReachReport) -> None:
        """Keep the last word of a device about the servers it may use. Extra and unknown ones are dropped."""
        moment = time.monotonic()
        if moment - self._reached.get(device, -_REACH_EVERY) < _REACH_EVERY:
            return
        self._reached = {k: at for k, at in self._reached.items() if moment - at < _REACH_EVERY} | {device: moment}
        for sid, words in report.seen.items():
            known = {pid: word for pid, word in words.items() if pid in allowed.get(sid, ())}
            variants = {pid: report.variants.get(f"{sid}/{pid}") for pid in known}
            if not known:
                continue
            try:
                changed = await self._reach(device, sid, report.net, known, variants)
            except SQLAlchemyError:
                log.warning("reach report failed", server=sid, exc_info=True)
                continue
            if changed:
                self.bus.publish(TOPIC_SERVER, sid)

    async def _reach(
        self, device: str, sid: str, network: str, words: dict[str, Word], variants: dict[str, str | None]
    ) -> bool:
        now = time.time()
        o = m.ServerObservation
        async with self.uow.transaction() as tx:
            server = await tx.session.get(m.Server, sid, with_for_update=True)
            if server is None:
                return False
            keys = {evidence.reach_key(device, network, pid): pid for pid in words}
            rows = {
                row.run_id: row
                for row in await tx.session.scalars(select(o).where(o.server_id == sid, o.run_id.in_(keys)))
            }
            changed = False
            for key, pid in keys.items():
                ms, lasts, ago = words[pid]
                at, since, result = now - ago, now - max(lasts, ago), "success" if ms else "failure"
                if at <= (server.ip_changed_at or 0):
                    continue
                row = rows.get(key)
                if row is None:
                    changed = True
                    history.record(
                        tx,
                        sid,
                        stage=history.REACH,
                        source=network,
                        protocol=pid,
                        transport=None,
                        at=at,
                        result=result,
                        reason="answers" if ms else "silent",
                        latency_ms=ms or None,
                        run_id=key,
                        owner_id=server.owner_user_id,
                        client_report={"since": since, "variant": variants[pid]},
                    )
                elif at > row.at:
                    if row.result == result:
                        since = min(since, (row.client_report or {}).get("since", since))
                    else:
                        changed = True
                    row.at, row.result, row.latency_ms = at, result, ms or None
                    row.reason = "answers" if ms else "silent"
                    row.client_report = {"since": since, "variant": variants[pid]}
            await tx.session.flush()
            return await self._note(tx, server, now) or changed

    @staticmethod
    async def _note(tx: UowTransaction, server: m.Server, now: float) -> bool:
        """A line in the history when the family lost the server or sees it again."""
        o = m.ServerObservation
        seen = (await evidence.sightings(tx.session, [server.id])).get(server.id, [])
        found = evidence.conclude(server, seen, now)
        reason = _NOTED.get(found["code"]) if found else None
        if found is None or reason is None:
            return False
        last = await tx.session.scalar(
            select(o.reason)
            .where(o.server_id == server.id, o.stage == history.REACH, o.result == "changed")
            .order_by(o.at.desc())
            .limit(1)
        )
        if reason == last or (last is None and reason == "reachable"):
            return False
        closed = found["protocols"]
        history.record(
            tx,
            server.id,
            stage=history.REACH,
            source=found["networks"][0] if len(found["networks"]) == 1 else "panel",
            protocol=closed[0] if reason == "protocolClosed" and len(closed) == 1 else None,
            transport=None,
            at=now,
            result="changed",
            reason=reason,
            owner_id=server.owner_user_id,
        )
        return True
