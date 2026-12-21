"""Owner-only observation history and comparisons. Never triggers an active check."""

from __future__ import annotations

import math
import time
from collections import defaultdict, deque
from dataclasses import dataclass, field
from datetime import UTC, date, datetime
from ipaddress import ip_network
from statistics import median
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field, field_validator
from sqlalchemy import select

from vpnhub.core import audit_types
from vpnhub.core.errors import NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.traffic_rollup import bucket_start

type Period = Literal["24h", "7d", "30d"]
_HOURS = {"24h": 24, "7d": 168, "30d": 720}
_MAX_ROWS = 250_000
_TIMELINE_SIZE = 50
# Client runs without VPN measure the owner's own network, not the server: shown, never alerted or paired.
BASELINE = "baseline"
_AUDIT = {
    audit_types.ACCESS_REVOKE: "access",
    audit_types.SERVER_PROTECTION: "protection",
    audit_types.SERVER_ARCHIVE: "archive",
    audit_types.SERVER_UNARCHIVE: "unarchive",
}


class NetworkNotes(BaseModel):
    """Manually verified network details. No registry lookups."""

    model_config = ConfigDict(extra="forbid")
    asn: int | None = Field(default=None, ge=1, le=4294967294, strict=True)
    prefix: str | None = Field(default=None, max_length=50)
    site: str | None = Field(default=None, max_length=96)
    source_date: date | None = Field(default=None, alias="sourceDate")

    @field_validator("prefix")
    @classmethod
    def validate_prefix(cls, value: str | None) -> str | None:
        if value is None:
            return None
        network = ip_network(value)
        if "/" not in value or network.prefixlen == network.max_prefixlen or "%" in value:
            raise ValueError("Expected a network prefix")
        return str(network)

    @field_validator("source_date")
    @classmethod
    def validate_date(cls, value: date | None) -> date | None:
        if value and value > datetime.now(UTC).date():
            raise ValueError("Date is in the future")
        return value


def record(
    tx: UowTransaction,
    sid: str,
    *,
    stage: str,
    source: str,
    protocol: str | None,
    transport: str | None,
    at: float,
    result: str,
    reason: str,
    latency_ms: int | None = None,
    run_id: str | None = None,
    owner_id: str | None = None,
    client_report: dict | None = None,
) -> None:
    """Append one validated, deduplicated observation inside the caller's transaction."""
    if result not in {"success", "failure", "degraded", "changed"}:
        return
    tx.session.add(
        m.ServerObservation(
            server_id=sid,
            owner_user_id=owner_id or select(m.Server.owner_user_id).where(m.Server.id == sid).scalar_subquery(),
            at=at,
            stage=stage,
            source=source,
            protocol=protocol,
            transport=transport,
            result=result,
            reason=reason,
            latency_ms=latency_ms,
            run_id=run_id,
            client_report=client_report,
        )
    )


def record_snapshot(tx: UowTransaction, server: m.Server, rows: list[dict[str, Any]], at: float, source: str) -> None:
    """Only save stages measured by this operation; never copy cached results from other stages."""
    for row in rows:
        if row["source"] == source and row["at"] == at:
            record(
                tx,
                server.id,
                owner_id=server.owner_user_id,
                stage=row["stage"],
                source=source,
                protocol=row["protocol"],
                transport=row["transport"],
                at=at,
                result=row["result"],
                reason=row["reason"],
                latency_ms=row["latencyMs"],
            )


@dataclass
class _Series:
    # Each non-empty hour contains total attempts, successes and failures; the remainder is degraded.
    hours: dict[int, list[int]] = field(default_factory=dict)
    windows: set[int] = field(default_factory=set)
    failures: set[int] = field(default_factory=set)
    latencies: list[int] = field(default_factory=list)
    failed: bool = False
    last_notice: float = 0

    def append(self, at: float, result: str, latency: int | None, *, incidents: bool = True) -> str | None:
        counts = self.hours.setdefault(bucket_start(at, 3600), [0, 0, 0])
        counts[0] += 1
        counts[1] += int(result == "success")
        counts[2] += int(result == "failure")
        if result == "success" and latency is not None:
            self.latencies.append(latency)
        if not incidents:
            return None
        window = bucket_start(at, 900)
        self.windows.add(window)
        if result == "failure":
            self.failures.add(window)
            if not self.failed:
                self.failed = True
                return "failure"
        if result == "success" and self.failed:
            self.failed = False
            return "recovery"
        return None

    def summary(self) -> dict:
        values = sorted(self.latencies)
        return {
            "attempts": sum(c[0] for c in self.hours.values()),
            "latencyCount": len(values),
            "successes": sum(c[1] for c in self.hours.values()),
            "failures": sum(c[2] for c in self.hours.values()),
            "hoursObserved": len(self.hours),
            "medianMs": median(values) if len(values) >= 3 else None,
            "p95Ms": values[math.ceil(0.95 * len(values)) - 1] if len(values) >= 20 else None,
            "hourly": [[hour, *counts] for hour, counts in self.hours.items()],
        }


async def overview(uow: Uow, owner_id: str, sid: str, period: Period, compare: str | None) -> dict:
    """Group observed attempts, leaving missing hours empty. Compare only identical series."""
    now = time.time()
    since = now - _HOURS[period] * 3600
    ids = {sid, compare} if compare and compare != sid else {sid}
    streams: dict[tuple[str, str, str, str, str], _Series] = defaultdict(_Series)
    events: deque[dict[str, Any]] = deque(maxlen=_TIMELINE_SIZE)
    audit = m.AuditEvent
    row = m.ServerObservation
    async with uow.query() as tx:
        scope = select(m.Server.id, m.Server.name, m.Server.provider, m.Server.network_notes).where(
            m.Server.owner_user_id == owner_id, m.Server.id.in_(ids)
        )
        servers: dict[str, dict[str, Any]] = {
            item.id: {"name": item.name, "provider": item.provider, "network": item.network_notes or {}, "price": None}
            for item in await tx.session.execute(scope)
        }
        if set(servers) != ids:
            raise NotFound(key="server.not_found")

        price = m.ServerPrice
        prices = (
            select(price)
            .where(price.server_id.in_(ids), price.effective_from <= now, price.effective_to.is_(None))
            .order_by(price.effective_from)
        )
        for segment in await tx.session.scalars(prices):
            servers[segment.server_id]["price"] = {
                "micros": str(segment.amount_micros),
                "currency": segment.currency,
                "period": segment.period,
            }
        maintenance_until: dict[str, float] = {}
        maintenance = (
            select(row.server_id, row.at)
            .where(
                row.server_id.in_(ids),
                row.owner_user_id == owner_id,
                row.reason == "maintenance",
                row.at >= since - 3600,
                row.at < since,
            )
            .order_by(row.at)
        )
        for target, started in await tx.session.execute(maintenance):
            maintenance_until[target] = started + 3600

        query = (
            select(
                row.server_id,
                row.source,
                row.stage,
                row.protocol,
                row.transport,
                row.at,
                row.result,
                row.latency_ms,
                row.reason,
            )
            .where(row.server_id.in_(ids), row.owner_user_id == owner_id, row.at >= since, row.at < now)
            .order_by(row.at, row.id)
            .limit(_MAX_ROWS + 1)
            .execution_options(yield_per=1000)
        )
        rows = await tx.session.stream(query)
        count = 0
        async for server_id, source, stage, proto, transport, at, result, latency, reason in rows:
            count += 1
            if count > _MAX_ROWS:
                break
            key = (server_id, source, stage, proto or "", transport or "")
            notice = False
            if result == "changed":
                event = reason
                if reason == "maintenance":
                    maintenance_until[server_id] = at + 3600
            else:
                series_state = streams[key]
                event = series_state.append(at, result, latency, incidents=proto != BASELINE)
                if (
                    event == "failure"
                    and at >= maintenance_until.get(server_id, 0)
                    and at - series_state.last_notice >= 900
                ):
                    notice = True
                    series_state.last_notice = at
            if event:
                events.append(
                    {
                        "serverId": server_id,
                        "source": source,
                        "stage": stage,
                        "protocol": proto,
                        "transport": transport,
                        "at": at,
                        "kind": event,
                        "notice": notice,
                        "reason": reason,
                    }
                )
        await rows.close()

        changes = (
            select(audit.at, audit.type, audit.target_id)
            .where(
                audit.owner_user_id == owner_id,
                audit.target_kind == "server",
                audit.target_id.in_(ids),
                audit.type.in_(_AUDIT.keys()),
                audit.at >= since,
                audit.at < now,
            )
            .order_by(audit.at.desc())
            .limit(_TIMELINE_SIZE)
        )
        timeline = list(events)
        for when, code, target in await tx.session.execute(changes):
            timeline.append({"at": when, "kind": _AUDIT[code], "serverId": target})

    for target, until in maintenance_until.items():
        if until > now:
            servers[target]["maintenanceUntil"] = until
    series = []
    for (server_id, source, stage, proto, transport), stream in sorted(streams.items()):
        other = (
            streams.get((compare or "", source, stage, proto, transport))
            if server_id == sid and len(ids) == 2 and proto != BASELINE
            else None
        )
        series.append(
            {
                "serverId": server_id,
                "source": source,
                "stage": stage,
                "protocol": proto or None,
                "transport": transport or None,
                "pairedWindows": len(stream.windows & other.windows) if other else None,
                "jointFailures": len(stream.failures & other.failures) if other else None,
                **stream.summary(),
            }
        )
    return {
        "from": since,
        "to": now,
        "hours": (math.ceil(now / 3600) - math.floor(since / 3600)),
        "truncated": count > _MAX_ROWS,
        "servers": servers,
        "series": series,
        "timeline": sorted(timeline, key=lambda event: event["at"], reverse=True)[:_TIMELINE_SIZE],
    }
