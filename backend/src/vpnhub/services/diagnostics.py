"""Short-lived, owner-issued grants and untrusted transfer reports. No outbound I/O."""

from __future__ import annotations

import hashlib
import ipaddress
import secrets
import time
from dataclasses import dataclass
from typing import Literal, Self

from pydantic import BaseModel, ConfigDict, Field, model_validator
from pydantic.alias_generators import to_camel
from sqlalchemy import select

from vpnhub.core.errors import BadRequest, Forbidden, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus
from vpnhub.infra.provisioning.constants import PROTOCOLS
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services import history
from vpnhub.services.protection import require_allowed

SIZES = (4096, 65536, 1048576)
UNREACHED = ("dns", "connection", "tls", "timeout")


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
