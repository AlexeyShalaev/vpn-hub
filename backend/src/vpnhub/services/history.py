"""Owner-only observation history, incidents and backup comparison. Never triggers an active check.

Detailed rows feed the timeline and the last day; closed hours are rolled up into
`server_observations_hourly` by the existing hourly job, so 7 and 30 day views read aggregates.
"""

from __future__ import annotations

import math
import time
from bisect import bisect_left
from collections import defaultdict, deque
from collections.abc import Iterable
from dataclasses import dataclass, field
from datetime import UTC, date, datetime
from ipaddress import ip_network
from statistics import median
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field, field_validator
from sqlalchemy import delete as sa_delete
from sqlalchemy import func, insert, or_, select

from vpnhub.core import audit_types
from vpnhub.core.errors import NotFound
from vpnhub.infra import fx
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.finance import PERIOD_SECONDS
from vpnhub.services.metrics_retention import raw_retention_override
from vpnhub.services.traffic_rollup import bucket_start, recompute_from

type Period = Literal["24h", "7d", "30d"]
type Key = tuple[str, str, str, str, str]  # server, source, stage, protocol, transport ("" = none)
_HOURS = {"24h": 24, "7d": 168, "30d": 720}
_MAX_ROWS = 250_000
_TIMELINE_SIZE = 50
_WINDOW = 900  # 15-minute windows for coverage, availability and pairing
_CONFIRM = 2  # consecutive failures of one series that confirm an incident
_COOLDOWN = 900  # minimum gap between two alerts of the same series
_SMALL_SAMPLE = 20
_CANDIDATES = 20
# Client runs without VPN measure the owner's own network, not the server: shown, never alerted or paired.
BASELINE = "baseline"
REACH = "reach"
# Successful latencies in hourly aggregates: bucket i holds values up to LATENCY_EDGES[i] ms, the last one the rest.
LATENCY_EDGES = (5, 10, 15, 20, 30, 40, 50, 75, 100, 150, 200, 300, 400, 500, 750, 1000, 1500, 2000, 3000, 5000, 10000)
_AUDIT = {
    audit_types.ACCESS_REVOKE: "access",
    audit_types.ACCESS_GRANT: "grant",
    audit_types.GROUP_ACCESS: "groupAccess",
    audit_types.SERVER_PROTECTION: "protection",
    audit_types.SERVER_ARCHIVE: "archive",
    audit_types.SERVER_UNARCHIVE: "unarchive",
}
_VERDICTS = ("suitable", "weaker", "risky", "insufficient")
_DATED_RATES = {"cbr", "cbr-stale"}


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
    """Append one validated, deduplicated observation inside the caller's transaction.

    Rows of stage REACH hold the last word of each device and are rewritten in place: only the changes
    noted from them belong to the history, the series and the hourly aggregates skip them.
    """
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


async def raw_retention_days(session: Any, settings: Any) -> int:
    """Days of detailed rows: the owner's metrics override when set, otherwise the observation default."""
    return await raw_retention_override(session) or settings.server_observations_retention_days


def _bit(at: float, hour: int) -> int:
    return 1 << ((int(at) - hour) // _WINDOW)


def _bin(latency: int) -> int:
    return bisect_left(LATENCY_EDGES, latency)


def _estimate(hist: list[int], rank: int, low: int, high: int) -> float:
    """Value at a 0-based rank, interpolated inside its histogram bucket and kept within the observed range."""
    seen = 0
    for index, count in enumerate(hist):
        if seen + count > rank:
            floor = LATENCY_EDGES[index - 1] if index else 0
            ceiling = LATENCY_EDGES[index] if index < len(LATENCY_EDGES) else high
            floor, ceiling = max(floor, low), min(ceiling, high)
            return floor + (ceiling - floor) * (rank - seen + 0.5) / count
        seen += count
    return high


@dataclass
class _Series:
    # Each non-empty hour: attempts, successes and failures (the rest is degraded) and three 4-bit window
    # masks: windows with data, with a success, with a failure.
    hours: dict[int, list[int]] = field(default_factory=dict)
    masks: dict[int, list[int]] = field(default_factory=dict)
    latencies: list[int] = field(default_factory=list)
    hist: list[int] = field(default_factory=lambda: [0] * (len(LATENCY_EDGES) + 1))
    approx: bool = False
    low: int | None = None
    high: int | None = None

    def add(self, at: float, result: str, latency: int | None) -> None:
        hour = bucket_start(at, 3600)
        counts = self.hours.setdefault(hour, [0, 0, 0])
        counts[0] += 1
        counts[1] += result == "success"
        counts[2] += result == "failure"
        bit = _bit(at, hour)
        mask = self.masks.setdefault(hour, [0, 0, 0])
        mask[0] |= bit
        if result == "success":
            mask[1] |= bit
        elif result == "failure":
            mask[2] |= bit
        if result == "success" and latency is not None:
            self.latencies.append(latency)

    def add_hour(self, row: m.ServerObservationHourly) -> None:
        self.hours[row.bucket] = [row.attempts, row.successes, row.failures]
        self.masks[row.bucket] = [row.window_mask, row.success_mask, row.failure_mask]
        if row.latency_count:
            self.approx = True
            for index, count in row.latency_hist or ():
                self.hist[index] += count
            self.low = row.latency_min if self.low is None else min(self.low, row.latency_min or self.low)
            self.high = row.latency_max if self.high is None else max(self.high, row.latency_max or self.high)

    def windows(self, index: int) -> int:
        return sum(mask[index].bit_count() for mask in self.masks.values())

    def _latency(self) -> tuple[int, float | None, float | None]:
        if not self.approx:
            values = sorted(self.latencies)
            p95 = values[math.ceil(0.95 * len(values)) - 1] if len(values) >= 20 else None
            return len(values), (median(values) if len(values) >= 3 else None), p95
        hist = list(self.hist)
        for value in self.latencies:
            hist[_bin(value)] += 1
        count = sum(hist)
        low = min([v for v in (self.low, *self.latencies) if v is not None])
        high = max([v for v in (self.high, *self.latencies) if v is not None])

        def at(rank: int) -> float:
            return round(_estimate(hist, rank, low, high), 1)

        mid = (at((count - 1) // 2) + at(count // 2)) / 2 if count >= 3 else None
        return count, mid, (at(math.ceil(0.95 * count) - 1) if count >= 20 else None)

    def summary(self) -> dict:
        count, mid, p95 = self._latency()
        return {
            "attempts": sum(c[0] for c in self.hours.values()),
            "latencyCount": count,
            "latencyApprox": self.approx,
            "successes": sum(c[1] for c in self.hours.values()),
            "failures": sum(c[2] for c in self.hours.values()),
            "hoursObserved": len(self.hours),
            "windowsObserved": self.windows(0),
            "windowsUp": self.windows(1),
            "medianMs": mid,
            "p95Ms": p95,
            "hourly": [[hour, *self.hours[hour]] for hour in sorted(self.hours)],
        }


def _merge(streams: Iterable[_Series]) -> _Series:
    """One network-level series: union of windows and summed attempts across stages and protocols."""
    out = _Series()
    for stream in streams:
        for hour, counts in stream.hours.items():
            target = out.hours.setdefault(hour, [0, 0, 0])
            for i in range(3):
                target[i] += counts[i]
        for hour, mask in stream.masks.items():
            target = out.masks.setdefault(hour, [0, 0, 0])
            for i in range(3):
                target[i] |= mask[i]
    return out


def _pair(a: _Series, b: _Series) -> tuple[int, int, int]:
    """Shared windows, windows where both failed, and shared windows where `a` failed."""
    paired = joint = failed = 0
    for hour, mine in a.masks.items():
        theirs = b.masks.get(hour)
        if theirs:
            shared = mine[0] & theirs[0]
            paired += shared.bit_count()
            joint += (mine[2] & theirs[2]).bit_count()
            failed += (mine[2] & shared).bit_count()
    return paired, joint, failed


async def _load_series(
    tx: UowTransaction, owner_id: str, ids: Iterable[str], since: int, now: float, *, hourly: bool
) -> tuple[dict[Key, _Series], bool]:
    """Closed hours from aggregates when asked, newer or unrolled hours from detailed rows."""
    streams: dict[Key, _Series] = defaultdict(_Series)
    raw_from: float = since
    if hourly:
        agg = m.ServerObservationHourly
        top = await tx.session.scalar(select(func.max(agg.bucket)))
        if top is not None and top >= since:
            raw_from = top + 3600
            rows = select(agg).where(
                agg.server_id.in_(ids), agg.owner_user_id == owner_id, agg.bucket >= since, agg.bucket < raw_from
            )
            for item in await tx.session.scalars(rows):
                streams[(item.server_id, item.source, item.stage, item.protocol, item.transport)].add_hour(item)
    row = m.ServerObservation
    query = (
        select(row.server_id, row.source, row.stage, row.protocol, row.transport, row.at, row.result, row.latency_ms)
        .where(
            row.server_id.in_(ids),
            row.owner_user_id == owner_id,
            row.at >= raw_from,
            row.at < now,
            row.result != "changed",
            row.stage != REACH,
        )
        .order_by(row.at, row.id)
        .limit(_MAX_ROWS + 1)
        .execution_options(yield_per=1000)
    )
    stream = await tx.session.stream(query)
    count = 0
    async for server_id, source, stage, proto, transport, at, result, latency in stream:
        count += 1
        if count > _MAX_ROWS:
            break
        streams[(server_id, source, stage, proto or "", transport or "")].add(at, result, latency)
    await stream.close()
    return streams, count > _MAX_ROWS


async def _maintenance(tx: UowTransaction, owner_id: str, ids: Iterable[str], since: float) -> dict[str, list]:
    window = m.ServerMaintenanceWindow
    query = select(window.server_id, window.starts_at, window.ends_at).where(
        window.server_id.in_(ids), window.owner_user_id == owner_id, window.ends_at > since
    )
    out: dict[str, list[tuple[float, float]]] = defaultdict(list)
    for target, start, end in await tx.session.execute(query):
        out[target].append((start, end))
    return out


@dataclass
class _State:
    streak: int = 0
    failed: bool = False
    opened: float = 0
    last_failure: float = 0
    last_notice: float = -math.inf


async def _events(
    tx: UowTransaction,
    owner_id: str,
    ids: Iterable[str],
    since: float,
    now: float,
    muted: dict[str, list[tuple[float, float]]],
) -> tuple[list[dict[str, Any]], dict[Key, _State], bool]:
    """Replay state changes. Repeated successes cannot change state, so the database drops them first.

    A failure opens an incident after `_CONFIRM` consecutive failures of the same series, or when another
    network has an unrecovered failure of the same check within 15 minutes. A lone failure is a failed check.
    """
    row = m.ServerObservation
    previous = (
        func.lag(row.result)
        .over(
            partition_by=(row.server_id, row.source, row.stage, row.protocol, row.transport), order_by=(row.at, row.id)
        )
        .label("previous")
    )
    scoped = (
        select(
            row.id,
            row.server_id,
            row.source,
            row.stage,
            row.protocol,
            row.transport,
            row.at,
            row.result,
            row.reason,
            previous,
        )
        .where(row.server_id.in_(ids), row.owner_user_id == owner_id, row.at >= since, row.at < now)
        .where(or_(row.stage != REACH, row.result == "changed"))
        .subquery()
    )
    c = scoped.c
    query = (
        select(c.server_id, c.source, c.stage, c.protocol, c.transport, c.at, c.result, c.reason)
        .where(or_(c.result != "success", c.previous != "success"))
        .order_by(c.at, c.id)
        .limit(_MAX_ROWS + 1)
        .execution_options(yield_per=1000)
    )
    events: deque[dict[str, Any]] = deque(maxlen=_TIMELINE_SIZE)
    states: dict[Key, _State] = defaultdict(_State)
    unrecovered: dict[tuple[str, str, str, str], dict[str, float]] = defaultdict(dict)
    stream = await tx.session.stream(query)
    count = 0
    async for server_id, source, stage, proto, transport, at, result, reason in stream:
        count += 1
        if count > _MAX_ROWS:
            break
        key = (server_id, source, stage, proto or "", transport or "")
        event: str | None = None
        notice = False
        if result == "changed":
            event = reason
        elif proto != BASELINE:
            state = states[key]
            others = unrecovered[(server_id, stage, key[3], key[4])]
            if result == "failure":
                state.streak += 1
                state.last_failure = at
                corroborated = any(src != source and at - when <= _WINDOW for src, when in others.items())
                others[source] = at
                if not state.failed:
                    if state.streak >= _CONFIRM or corroborated:
                        state.failed, state.opened, event = True, at, "failure"
                    else:
                        event = "check"
            elif result == "success":
                others.pop(source, None)
                state.streak = 0
                if state.failed:
                    state.failed, event = False, "recovery"
            if (
                event == "failure"
                and not any(start <= at < end for start, end in muted.get(server_id, ()))
                and at - state.last_notice >= _COOLDOWN
            ):
                notice = True
                state.last_notice = at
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
    await stream.close()
    return list(events), states, count > _MAX_ROWS


def _active_until(windows: list[tuple[float, float]], now: float) -> float | None:
    return max((end for start, end in windows if start <= now < end), default=None)


async def overview(
    uow: Uow,
    owner_id: str,
    sid: str,
    period: Period,
    compare: str | None,
    *,
    retention_days: int = 30,
    hourly: bool | None = None,
) -> dict:
    """Group observed attempts, leaving missing hours empty.

    The last day reads detailed rows; longer periods read hourly aggregates (`hourly` overrides this).
    Comparison pairs identical series, otherwise the same network and stage across protocols.
    """
    now = time.time()
    since = bucket_start(now - _HOURS[period] * 3600, 3600)
    ids = {sid, compare} if compare and compare != sid else {sid}
    audit = m.AuditEvent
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

        for segment in await tx.session.scalars(_current_prices(ids, now)):
            servers[segment.server_id]["price"] = {
                "micros": str(segment.amount_micros),
                "currency": segment.currency,
                "period": segment.period,
            }
        muted = await _maintenance(tx, owner_id, ids, since)
        streams, truncated = await _load_series(
            tx, owner_id, ids, since, now, hourly=period != "24h" if hourly is None else hourly
        )
        events_from = max(since, now - retention_days * 86400)
        events, _, events_truncated = await _events(tx, owner_id, ids, events_from, now, muted)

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
        timeline = events
        for when, code, target in await tx.session.execute(changes):
            timeline.append({"at": when, "kind": _AUDIT[code], "serverId": target})

    for target, windows in muted.items():
        if until := _active_until(windows, now):
            servers[target]["maintenanceUntil"] = until
    networks = {
        (server_id, source, stage): _merge(
            stream for (s, src, st, proto, _), stream in streams.items() if (s, src, st) == (server_id, source, stage)
        )
        for (server_id, source, stage, proto, _) in streams
        if server_id == compare and proto != BASELINE
    }
    series = []
    for (server_id, source, stage, proto, transport), stream in sorted(streams.items()):
        paired_by = other = None
        if server_id == sid and len(ids) == 2 and proto != BASELINE:
            if other := streams.get((compare or "", source, stage, proto, transport)):
                paired_by = "series"
            elif other := networks.get((compare or "", source, stage)):
                paired_by = "network"
        paired, joint, _ = _pair(stream, other) if other else (None, None, None)
        series.append(
            {
                "serverId": server_id,
                "source": source,
                "stage": stage,
                "protocol": proto or None,
                "transport": transport or None,
                "pairedWindows": paired,
                "jointFailures": joint,
                "pairedBy": paired_by,
                **stream.summary(),
            }
        )
    return {
        "from": since,
        "to": now,
        "hours": (math.ceil(now / 3600) - math.floor(since / 3600)),
        "windows": math.ceil((now - since) / _WINDOW),
        "eventsFrom": events_from,
        "truncated": truncated or events_truncated,
        "servers": servers,
        "series": series,
        "timeline": sorted(timeline, key=lambda event: event["at"], reverse=True)[:_TIMELINE_SIZE],
    }


def _current_prices(ids: Iterable[str], now: float) -> Any:
    price = m.ServerPrice
    return (
        select(price)
        .where(price.server_id.in_(ids), price.effective_from <= now, price.effective_to.is_(None))
        .order_by(price.effective_from)
    )


async def active_incidents(uow: Uow, owner_id: str) -> dict:
    """Confirmed incidents still open in the last day, from stored observations only."""
    now = time.time()
    since = now - 86400
    async with uow.query() as tx:
        scope = select(m.Server.id, m.Server.name, m.Server.protection_mode).where(
            m.Server.owner_user_id == owner_id, m.Server.archived_at.is_(None)
        )
        servers = {
            item.id: {"name": item.name, "protectionMode": item.protection_mode}
            for item in await tx.session.execute(scope)
        }
        if not servers:
            return {"from": since, "to": now, "truncated": False, "servers": {}, "incidents": []}
        muted = await _maintenance(tx, owner_id, servers, since)
        _, states, truncated = await _events(tx, owner_id, servers, since, now, muted)
    incidents: list[dict[str, Any]] = []
    for (server_id, source, stage, proto, transport), state in states.items():
        if state.failed:
            incidents.append(
                {
                    "serverId": server_id,
                    "source": source,
                    "stage": stage,
                    "protocol": proto or None,
                    "transport": transport or None,
                    "since": state.opened,
                    "lastFailureAt": state.last_failure,
                    "muted": _active_until(muted.get(server_id, []), now) is not None,
                }
            )
    incidents.sort(key=lambda item: item["since"], reverse=True)
    affected = {item["serverId"] for item in incidents}
    info = {}
    for target in affected:
        until = _active_until(muted.get(target, []), now)
        info[target] = {**servers[target], "maintenanceUntil": until}
    return {"from": since, "to": now, "truncated": truncated, "servers": info, "incidents": incidents}


def _monthly(price: m.ServerPrice | None) -> tuple[int, str] | None:
    if price is None or price.period not in PERIOD_SECONDS:
        return None
    return round(price.amount_micros * PERIOD_SECONDS["month"] / PERIOD_SECONDS[price.period]), price.currency


def _cost(monthly: tuple[int, str] | None, target: str | None, rates: dict[str, float] | None) -> dict | None:
    """Monthly cost; converted to the current server's currency only with a dated exchange rate."""
    if monthly is None:
        return None
    micros, currency = monthly
    if target and currency != target and rates and currency in rates and target in rates:
        converted = round(micros * rates[currency] / rates[target])
        return {"monthlyMicros": str(converted), "currency": target, "converted": True}
    return {"monthlyMicros": str(micros), "currency": currency, "converted": False}


def _overlaps(a: str | None, b: str | None) -> bool:
    if not a or not b:
        return False
    left, right = ip_network(a), ip_network(b)
    return left.version == right.version and left.overlaps(right)


async def backup_candidates(uow: Uow, owner_id: str, sid: str, period: Period) -> dict:
    """Explain how each other owned server compares as a backup in the networks this server is observed in."""
    now = time.time()
    since = bucket_start(now - _HOURS[period] * 3600, 3600)
    server = m.Server
    async with uow.query() as tx:
        current = await tx.session.scalar(select(server).where(server.id == sid, server.owner_user_id == owner_id))
        if current is None:
            raise NotFound(key="server.not_found")
        others = list(
            await tx.session.scalars(
                select(server)
                .where(server.owner_user_id == owner_id, server.id != sid, server.archived_at.is_(None))
                .order_by(server.name, server.id)
                .limit(_CANDIDATES)
            )
        )
        # The chosen backup is always described, even beyond the candidate limit or after archiving.
        preferred = next((item for item in others if item.id == current.preferred_backup_id), None)
        if preferred is None and current.preferred_backup_id is not None:
            preferred = await tx.session.scalar(
                select(server).where(server.id == current.preferred_backup_id, server.owner_user_id == owner_id)
            )
            if preferred is not None and preferred.archived_at is None:
                others.append(preferred)
        ids = {sid, *(item.id for item in others), *([preferred.id] if preferred else [])}
        prices = {segment.server_id: segment for segment in await tx.session.scalars(_current_prices(ids, now))}
        streams, truncated = await _load_series(tx, owner_id, ids, since, now, hourly=period != "24h")
    rates_payload = await fx.cached_rates()
    rates = rates_payload["rates"] if rates_payload and rates_payload.get("source") in _DATED_RATES else None
    nets: dict[tuple[str, str], list[_Series]] = defaultdict(list)
    for (server_id, source, _stage, proto, _), stream in streams.items():
        if proto != BASELINE:
            nets[(server_id, source)].append(stream)
    merged = {key: _merge(items) for key, items in nets.items()}
    needed = sorted(source for server_id, source in merged if server_id == sid)
    mine = _monthly(prices.get(sid))
    target = mine[1] if mine else None

    def describe(item: m.Server) -> dict:
        return {
            "id": item.id,
            "name": item.name,
            "provider": item.provider,
            "network": item.network_notes or {},
            "cost": _cost(_monthly(prices.get(item.id)), target, rates),
        }

    candidates = []
    for item in others:
        reasons: list[dict[str, Any]] = []
        networks = []
        shares: list[float] = []
        for source in needed:
            base = merged[(sid, source)]
            theirs = merged.get((item.id, source))
            if theirs is None:
                reasons.append({"code": "missing", "source": source})
                continue
            paired, joint, failed = _pair(base, theirs)
            their_summary, mine_summary = theirs.summary(), base.summary()
            attempts, successes = their_summary["attempts"], their_summary["successes"]
            networks.append(
                {
                    "source": source,
                    "attempts": attempts,
                    "successes": successes,
                    "windowsObserved": theirs.windows(0),
                    "windowsUp": theirs.windows(1),
                    "currentAttempts": mine_summary["attempts"],
                    "currentSuccesses": mine_summary["successes"],
                    "pairedWindows": paired,
                    "jointFailures": joint,
                    "currentFailedWindows": failed,
                }
            )
            if attempts < _SMALL_SAMPLE or paired < _SMALL_SAMPLE:
                reasons.append({"code": "smallSample", "source": source})
            if joint and joint * 2 >= failed:
                reasons.append({"code": "jointFailures", "source": source})
            share = successes / attempts if attempts else 0.0
            shares.append(share)
            if share < mine_summary["successes"] / mine_summary["attempts"]:
                reasons.append({"code": "lowerShare", "source": source})
        notes, theirs_notes = current.network_notes or {}, item.network_notes or {}
        flags = {
            "sameProvider": item.provider.strip().casefold() == current.provider.strip().casefold(),
            "sameAsn": bool(notes.get("asn")) and notes.get("asn") == theirs_notes.get("asn"),
            "samePrefix": _overlaps(notes.get("prefix"), theirs_notes.get("prefix")),
        }
        reasons.extend({"code": code} for code, on in flags.items() if on)
        if not needed:
            reasons.append({"code": "noCurrentData"})
        codes = {reason["code"] for reason in reasons}
        if codes & {"missing", "smallSample", "noCurrentData"}:
            verdict = "insufficient"
        elif codes & {"jointFailures", "sameProvider", "sameAsn", "samePrefix"}:
            verdict = "risky"
        elif "lowerShare" in codes:
            verdict = "weaker"
        else:
            verdict = "suitable"
        rank = (_VERDICTS.index(verdict), -min(shares, default=0.0), item.name)
        candidates.append(
            (rank, {**describe(item), "verdict": verdict, "reasons": reasons, "flags": flags, "networks": networks})
        )
    candidates.sort(key=lambda pair: pair[0])
    return {
        "from": since,
        "to": now,
        "period": period,
        "truncated": truncated,
        "rate": {"at": rates_payload["at"], "source": rates_payload["source"]} if rates_payload and rates else None,
        "current": {
            **describe(current),
            "preferredBackupId": current.preferred_backup_id,
            "preferredBackup": {**describe(preferred), "archived": preferred.archived_at is not None}
            if preferred
            else None,
            "networks": needed,
        },
        "candidates": [row for _, row in candidates],
    }


@dataclass
class _Hour:
    attempts: int = 0
    successes: int = 0
    failures: int = 0
    masks: list[int] = field(default_factory=lambda: [0, 0, 0])
    hist: dict[int, int] = field(default_factory=dict)
    low: int | None = None
    high: int | None = None

    def add(self, at: float, hour: int, result: str, latency: int | None) -> None:
        self.attempts += 1
        bit = _bit(at, hour)
        self.masks[0] |= bit
        if result == "success":
            self.successes += 1
            self.masks[1] |= bit
            if latency is not None:
                index = _bin(latency)
                self.hist[index] = self.hist.get(index, 0) + 1
                self.low = latency if self.low is None else min(self.low, latency)
                self.high = latency if self.high is None else max(self.high, latency)
        elif result == "failure":
            self.failures += 1
            self.masks[2] |= bit

    def columns(self) -> dict[str, Any]:
        return {
            "attempts": self.attempts,
            "successes": self.successes,
            "failures": self.failures,
            "degraded": self.attempts - self.successes - self.failures,
            "window_mask": self.masks[0],
            "success_mask": self.masks[1],
            "failure_mask": self.masks[2],
            "latency_count": sum(self.hist.values()),
            "latency_min": self.low,
            "latency_max": self.high,
            "latency_hist": [[index, self.hist[index]] for index in sorted(self.hist)] or None,
        }

    def merge_into(self, row: m.ServerObservationHourly) -> None:
        row.attempts += self.attempts
        row.successes += self.successes
        row.failures += self.failures
        row.degraded += self.attempts - self.successes - self.failures
        row.window_mask |= self.masks[0]
        row.success_mask |= self.masks[1]
        row.failure_mask |= self.masks[2]
        if self.hist:
            hist: dict[int, int] = dict(row.latency_hist or ())  # type: ignore[arg-type]
            for index, count in self.hist.items():
                hist[index] = hist.get(index, 0) + count
            row.latency_hist = [[index, hist[index]] for index in sorted(hist)]
            row.latency_count += sum(self.hist.values())
            row.latency_min = min(v for v in (row.latency_min, self.low) if v is not None)
            row.latency_max = max(v for v in (row.latency_max, self.high) if v is not None)


async def _rebuild(tx: UowTransaction, *conditions: Any) -> int:
    """Insert aggregates for the detailed rows matching `conditions` (callers delete the same hours first)."""
    row = m.ServerObservation
    query = (
        select(
            row.server_id,
            row.owner_user_id,
            row.source,
            row.stage,
            row.protocol,
            row.transport,
            row.at,
            row.result,
            row.latency_ms,
        )
        .where(row.result != "changed", row.stage != REACH, *conditions)
        .execution_options(yield_per=5000)
    )
    hours: dict[tuple[str, str, int, str, str, str, str], _Hour] = defaultdict(_Hour)
    stream = await tx.session.stream(query)
    async for server_id, owner, source, stage, proto, transport, at, result, latency in stream:
        hour = bucket_start(at, 3600)
        hours[(server_id, owner, hour, source, stage, proto or "", transport or "")].add(at, hour, result, latency)
    await stream.close()
    if hours:
        await tx.session.execute(
            insert(m.ServerObservationHourly),
            [
                {
                    "id": m._id(),
                    "server_id": server_id,
                    "owner_user_id": owner,
                    "bucket": hour,
                    "source": source,
                    "stage": stage,
                    "protocol": proto,
                    "transport": transport,
                    **acc.columns(),
                }
                for (server_id, owner, hour, source, stage, proto, transport), acc in hours.items()
            ],
        )
    return len(hours)


# "vpno"; migrations/env.py uses "vpnh"
_WATERMARK_LOCK_KEY = 0x76706E6F


async def _lock_watermark(tx: UowTransaction) -> None:
    """Serialise rollups and late merges until commit (SQLite has a single writer anyway).

    Both take this lock first, so a late row is either read from the detailed table by the rollup or
    merged after it against the new watermark, and the hourly unique key never sees two writers.
    An advisory lock, not a row lock: before the first rollup there is no row to lock, and a rollup
    deletes and reinserts the newest row, so whoever waited for that row would go on without a lock.
    """
    if tx.session.get_bind().dialect.name == "postgresql":
        await tx.session.execute(select(func.pg_advisory_xact_lock(_WATERMARK_LOCK_KEY)))


async def rollup(uow: Uow, now: float, *, retained_from: float) -> int:
    """Recompute closed hours from the newest aggregate onward. Idempotent; the open hour stays detailed.

    The newest aggregated hour is recomputed (rows written at the hour boundary may commit late) only
    while all its detailed rows are retained, i.e. it starts at or after `retained_from`.
    """
    closed = bucket_start(now, 3600)
    agg, row = m.ServerObservationHourly, m.ServerObservation
    async with uow.transaction() as tx:
        await _lock_watermark(tx)
        watermark = await tx.session.scalar(select(func.max(agg.bucket)))
        if watermark is not None and watermark < retained_from:
            watermark += 3600
        oldest = await tx.session.scalar(select(func.min(row.at)))
        start = recompute_from(watermark, oldest, 3600)
        if start is None or start >= closed:
            return 0
        await tx.session.execute(sa_delete(agg).where(agg.bucket >= start, agg.bucket < closed))
        return await _rebuild(tx, row.at >= start, row.at < closed)


async def merge_late(
    tx: UowTransaction,
    sid: str,
    owner_id: str,
    *,
    source: str,
    stage: str,
    protocol: str | None,
    transport: str | None,
    at: float,
    result: str,
    latency_ms: int | None,
) -> None:
    """Add one late row (imported client reports may be days old) to its already rolled hour.

    Only the row's own series changes. The hour is never rebuilt from detailed rows: older ones may
    already be purged by retention or the size cap, and a rebuild would drop their totals.
    """
    if result not in {"success", "failure", "degraded"}:
        return
    agg = m.ServerObservationHourly
    await _lock_watermark(tx)
    watermark = await tx.session.scalar(select(func.max(agg.bucket)))
    hour = bucket_start(at, 3600)
    if watermark is None or hour > watermark:
        return  # the hourly job has not reached this hour yet and will include the row
    acc = _Hour()
    acc.add(at, hour, result, latency_ms)
    key = {
        "server_id": sid,
        "owner_user_id": owner_id,
        "bucket": hour,
        "source": source,
        "stage": stage,
        "protocol": protocol or "",
        "transport": transport or "",
    }
    existing = await tx.session.scalar(select(agg).filter_by(**key))
    if existing is None:
        tx.session.add(agg(**key, **acc.columns()))
    else:
        acc.merge_into(existing)
