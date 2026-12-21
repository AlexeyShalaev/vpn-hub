"""Последние наблюдения по независимым стадиям. Никаких сетевых действий."""

from __future__ import annotations

import time
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field

from vpnhub.api.config import Settings
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning.constants import PROTOCOLS
from vpnhub.services.sync_logic import ProtocolObservation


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


def reset_evidence(server: m.Server) -> None:
    server.status, server.latency_ms, server.last_check_at = "unknown", None, None
    server.probe_evidence = server.service_evidence = server.vpn_reports = None


_RESULTS = {
    "connected": "success",
    "banner": "success",
    "running": "success",
    "session_established": "success",
    "no_banner": "degraded",
    "session_interrupted": "degraded",
    "no_tcp": "not_applicable",
    "absent": "not_applicable",
    "unobserved": "unknown",
}


def observations(server: m.Server, settings: Settings) -> list[dict[str, Any]]:
    """Project age and freshness at read time. Legacy checks establish TCP only."""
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
    ) -> None:
        data = sample or {}
        at = data.get("at")
        age = max(0, int(now - at)) if at is not None else None
        reason = data.get("reason", "unobserved")
        result = _RESULTS.get(reason, "failure")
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
                "latencyMs": server.latency_ms if stage == "tcp" and result == "success" else None,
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
    for stage in ("dns", "route", "transfer"):
        add(stage, "client")
    return rows
