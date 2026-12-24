"""Последние наблюдения по независимым стадиям. Никаких сетевых действий."""

from __future__ import annotations

import time
from collections import defaultdict
from collections.abc import Collection, Sequence
from dataclasses import dataclass
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field
from sqlalchemy import case, func, select
from sqlalchemy.ext.asyncio import AsyncSession

from vpnhub.api.config import Settings
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning.constants import PROTOCOLS
from vpnhub.services.history import BASELINE
from vpnhub.services.sync_logic import ProtocolObservation

# A transfer report is a point-in-time attempt, like an owner's VPN report.
CLIENT_TTL = 900
# Same window as the report list: older imports are not shown on the map.
CLIENT_WINDOW = 30 * 86400


class VpnReport(BaseModel):
    """Owner's account of an active attempt just made. Never used for automation."""

    model_config = ConfigDict(extra="forbid")
    network: Literal["home", "mobile"]
    protocol: str = Field(min_length=1, max_length=24)
    result: Literal["session_established", "connection_failed", "session_interrupted"]


def _snapshot(previous: dict, at: float, success: bool, reason: str) -> dict:
    return {"at": at, "reason": reason, "lastSuccessAt": at if success else previous.get("lastSuccessAt")}


def record_probe(server: m.Server, probe: ProbeResult, at: float) -> None:
    old = server.probe_evidence or {}
    banner = probe.ok and probe.detail == "SSH"
    server.probe_evidence = {
        "tcp": _snapshot(old.get("tcp", {}), at, probe.ok, probe.reason),
        "ssh": _snapshot(old.get("ssh", {}), at, banner, "banner" if banner else "no_banner" if probe.ok else "no_tcp"),
    }


def record_services(server: m.Server, observations: dict[str, ProtocolObservation], at: float) -> None:
    snapshot = dict(server.service_evidence or {})
    for pid, obs in observations.items():
        previous = snapshot.get(pid, {})
        if previous.get("at", 0) > at:
            continue
        if not obs.present and not previous:
            continue
        reason = "running" if obs.running else "stopped" if obs.present else "absent"
        snapshot[pid] = _snapshot(previous, at, obs.running, reason)
    server.service_evidence = snapshot


def record_report(server: m.Server, report: VpnReport) -> None:
    reports = dict(server.vpn_reports or {})
    key = f"{report.network}/{report.protocol}"
    reports[key] = _snapshot(reports.get(key, {}), time.time(), report.result == "session_established", report.result)
    server.vpn_reports = reports


@dataclass(frozen=True, slots=True)
class ClientRun:
    """Latest imported client transfer report for one network and protocol (or baseline)."""

    network: str
    protocol: str
    at: float
    result: str
    reason: str
    last_success_at: float | None
    measurements: Sequence[dict[str, Any]]
    dns_ms: int | None = None  # time to resolve the Hub name; None in reports of older clients


async def client_runs(session: AsyncSession, owner_id: str, sids: Collection[str]) -> dict[str, list[ClientRun]]:
    """One query for all servers: the latest report per server, network and protocol."""
    if not sids:
        return {}
    o = m.ServerObservation
    scope = (o.server_id, o.source, o.protocol)
    ranked = (
        select(
            o.server_id,
            o.source,
            o.protocol,
            o.at,
            o.result,
            o.reason,
            o.client_report,
            func.row_number().over(partition_by=scope, order_by=(o.at.desc(), o.id.desc())).label("rank"),
            func.max(case((o.result == "success", o.at))).over(partition_by=scope).label("last_success"),
        )
        .where(
            o.owner_user_id == owner_id,
            o.server_id.in_(sids),
            o.stage == "transfer",
            o.source.in_(("home", "mobile")),
            o.run_id.is_not(None),
            o.at >= time.time() - CLIENT_WINDOW,
        )
        .subquery()
    )
    runs: dict[str, list[ClientRun]] = defaultdict(list)
    for row in await session.execute(select(ranked).where(ranked.c.rank == 1)):
        report = row.client_report or {}
        runs[row.server_id].append(
            ClientRun(
                network=row.source,
                protocol=row.protocol or BASELINE,
                at=row.at,
                result=row.result,
                reason=row.reason,
                last_success_at=row.last_success,
                measurements=report.get("measurements") or [],
                dns_ms=(report.get("dns") or {}).get("ms"),
            )
        )
    return runs


def _route(measurements: Sequence[dict[str, Any]]) -> tuple[str, str]:
    routes = {row.get("route") for row in measurements}
    if "mismatch" in routes:
        return "failure", "mismatch"
    if routes == {"matched"}:
        return "success", "matched"
    return "degraded", "route_unconfirmed"


def reset_evidence(server: m.Server) -> None:
    server.status, server.latency_ms, server.last_check_at = "unknown", None, None
    server.probe_evidence = server.service_evidence = server.vpn_reports = None
    server.system_info = server.system_update = None


_RESULTS = {
    "connected": "success",
    "banner": "success",
    "running": "success",
    "resolved": "success",
    "session_established": "success",
    "no_banner": "degraded",
    "session_interrupted": "degraded",
    "no_tcp": "not_applicable",
    "absent": "not_applicable",
    "unobserved": "unknown",
}


def observations(
    server: m.Server, settings: Settings, client: Sequence[ClientRun] | None = None
) -> list[dict[str, Any]]:
    """Project age and freshness at read time. Legacy checks establish TCP only.

    `client` holds imported transfer reports (see `client_runs`). Baseline runs measure the owner's
    network without the tunnel: they are listed as context under protocol "baseline", never as route.
    """
    now = time.time()
    rows: list[dict[str, Any]] = []

    def add(
        stage: str,
        source: str,
        sample: dict | None = None,
        *,
        protocol: str | None = None,
        transport: str | None = None,
        ttl: int = 900,
        enabled: bool = True,
        result: str | None = None,
        measured: dict[str, Any] | None = None,
        latency_ms: int | None = None,
    ) -> None:
        data = sample or {}
        at = data.get("at")
        age = max(0, int(now - at)) if at is not None else None
        reason = data.get("reason", "unobserved")
        result = result or _RESULTS.get(reason, "failure")
        state = result
        if at is not None and age is not None and (age >= ttl or at > now + 60):
            state = "stale"
        if (
            server.archived_at is not None
            or server.protection_mode == "isolated"
            or (server.protection_mode == "locked" and source != "panel")
            or (not enabled and at is None)
        ):
            state = "disabled"
        rows.append(
            {
                "source": source,
                "stage": stage,
                "protocol": protocol,
                "transport": transport,
                "at": at,
                "ageSeconds": age,
                "lastSuccessAt": data.get("lastSuccessAt"),
                "state": state,
                "result": result,
                "reason": reason,
                "latencyMs": server.latency_ms if stage == "tcp" and result == "success" else latency_ms,
                "receivedBytes": (measured or {}).get("receivedBytes"),
                "expectedBytes": (measured or {}).get("expectedBytes"),
            }
        )

    probe = server.probe_evidence or {}
    if not probe and server.last_check_at is not None and server.status in {"online", "offline"}:
        ok = server.status == "online"
        probe = {"tcp": _snapshot({}, server.last_check_at, ok, "connected" if ok else "connection_error")}
    for stage in ("tcp", "ssh"):
        add(
            stage,
            "panel",
            probe.get(stage),
            protocol="ssh",
            transport="tcp",
            ttl=max(60, 3 * settings.monitor_interval),
            enabled=settings.monitor_enabled,
        )

    services = server.service_evidence or {}
    installed = {p.proto for p in server.protocols if p.installed}
    for pid in sorted(installed | services.keys()):
        add(
            "service",
            "docker",
            services.get(pid),
            protocol=pid,
            ttl=max(60, 3 * settings.sync_interval),
            enabled=settings.sync_enabled,
        )
    if not installed and not services:
        add("service", "docker", enabled=settings.sync_enabled)

    reports = server.vpn_reports or {}
    for network in ("home", "mobile"):
        matches = [(key.split("/")[1], row) for key, row in reports.items() if key.startswith(f"{network}/")]
        if not matches:
            add("vpn", network)
        for pid, row in sorted(matches):
            spec = PROTOCOLS.get(pid)
            transport = None
            if spec is not None:
                transport = spec.xray_network if spec.kind == "xray" else spec.transport
            add("vpn", network, row, protocol=pid, transport=transport)
    for network in ("home", "mobile"):
        runs = sorted(
            (run for run in client or () if run.network == network),
            key=lambda run: (run.protocol == BASELINE, run.protocol),
        )
        tunnel = [run for run in runs if run.protocol != BASELINE]
        # Only the Hub name is resolved. A failed lookup ends the run before permission, and such a
        # report is not imported: a DNS row is either a measured success or missing.
        resolved = [run for run in runs if run.dns_ms is not None]
        for run in resolved:
            sample = {"at": run.at, "reason": "resolved", "lastSuccessAt": run.at}
            add("dns", network, sample, protocol=run.protocol, ttl=CLIENT_TTL, latency_ms=run.dns_ms)
        if not resolved:
            add("dns", network)
        for run in runs:
            sample = {"at": run.at, "reason": run.reason, "lastSuccessAt": run.last_success_at}
            last = run.measurements[-1] if run.measurements else None
            add(
                "transfer",
                network,
                sample,
                protocol=run.protocol,
                transport="HTTPS",
                ttl=CLIENT_TTL,
                result=run.result,
                measured=last,
            )
        if not tunnel:
            add("transfer", network)
        for run in tunnel:
            result, reason = _route(run.measurements)
            sample = {"at": run.at, "reason": reason, "lastSuccessAt": run.at if result == "success" else None}
            add("route", network, sample, protocol=run.protocol, transport="HTTPS", ttl=CLIENT_TTL, result=result)
        if not tunnel:
            add("route", network)
    return rows
