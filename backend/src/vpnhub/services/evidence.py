"""Последние наблюдения по независимым стадиям. Никаких сетевых действий."""

from __future__ import annotations

import time
from collections import Counter, defaultdict
from collections.abc import Collection, Sequence
from dataclasses import dataclass
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field
from sqlalchemy import case, func, select
from sqlalchemy.ext.asyncio import AsyncSession

from vpnhub.api.config import Settings
from vpnhub.common.programs import OWN
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning.constants import PROTOCOLS
from vpnhub.services.history import BASELINE, REACH
from vpnhub.services.sync_logic import ProtocolObservation

# A transfer report is a point-in-time attempt, like an owner's VPN report.
CLIENT_TTL = 900
# Same window as the report list: older imports are not shown on the map.
CLIENT_WINDOW = 30 * 86400
# What the apps of the family say about a server: how long a word counts, and how long a server must be silent
# for a device before that means anything (a restart of a server is shorter).
REACH_WINDOW = 86400
REACH_SETTLED = 600
NETWORKS = ("mobile", "other")
# How the Hub itself gets through to a server: the last checks, half an hour of them at the usual pace.
PATH_CHECKS = 15
PATH_WINDOW = 3600
# So many checks in a row without an answer mean that the server is down and not that the way to it is bad.
PATH_DOWN = 3
# A check from other networks (services/outside.py) with these answers has seen the server alive.
OUTSIDE_ALIVE = ("closed", "partly", "open")
OUTSIDE_STUCK = 240  # a check that has not ended by then has died with its process


class VpnReport(BaseModel):
    """Owner's account of an active attempt just made. Never used for automation."""

    model_config = ConfigDict(extra="forbid")
    network: Literal["home", "mobile"]
    protocol: str = Field(min_length=1, max_length=24)
    result: Literal["session_established", "connection_failed", "session_interrupted"]


@dataclass(frozen=True, slots=True)
class Sighting:
    """The last word of one device about one protocol of a server in one kind of network."""

    device: str
    network: str
    protocol: str
    ok: bool
    since: float
    at: float
    variant: str | None = None  # the other settings it answers with, see app/core/variants.go


def reach_key(device: str, network: str, protocol: str) -> str:
    return f"{REACH}/{device}/{network}/{protocol}"


async def sightings(session: AsyncSession, sids: Collection[str]) -> dict[str, list[Sighting]]:
    """One query for all servers. A device that is no longer connected to Hub does not count."""
    if not sids:
        return {}
    o = m.ServerObservation
    rows = (
        await session.execute(
            select(o.server_id, o.run_id, o.result, o.at, o.client_report).where(
                o.server_id.in_(sids),
                o.stage == REACH,
                o.result != "changed",
                o.at >= time.time() - REACH_WINDOW,
            )
        )
    ).all()
    devices = {row.run_id.split("/")[1] for row in rows}
    # only our own app tells what it reaches: once it is gone, its word does not count
    own = select(m.DeviceApp.device_id).where(m.DeviceApp.device_id.in_(devices), m.DeviceApp.program == OWN)
    known = set(await session.scalars(own))
    out: dict[str, list[Sighting]] = defaultdict(list)
    for row in rows:
        _, device, network, protocol = row.run_id.split("/")
        if device in known:
            report = row.client_report or {}
            since, variant = report.get("since", row.at), report.get("variant")
            sighting = Sighting(device, network, protocol, row.result == "success", since, row.at, variant)
            out[row.server_id].append(sighting)
    return out


@dataclass(frozen=True, slots=True)
class _Network:
    """Who says what in one kind of network."""

    dead: dict[str, float]  # device → since when nothing of the server answers it
    heard: dict[str, float]  # device → when the server answered it last
    closed: dict[str, dict[str, float]]  # protocol → devices that reach the server, but not by this protocol

    @property
    def denied(self) -> bool:
        """Somebody was answered after the first device had lost the server."""
        return bool(self.dead) and any(at > min(self.dead.values()) for at in self.heard.values())


def _network(seen: Collection[Sighting]) -> _Network:
    """A phone that lay still after one failed try has seen no long silence: it must have tried at both ends of it."""
    devices: dict[str, list[Sighting]] = defaultdict(list)
    for s in seen:
        devices[s.device].append(s)
    dead: dict[str, float] = {}
    heard: dict[str, float] = {}
    closed: dict[str, dict[str, float]] = defaultdict(dict)
    for device, words in devices.items():
        answered = [s for s in words if s.ok]
        if not answered:
            since = max(s.since for s in words)
            if max(s.at for s in words) - since >= REACH_SETTLED:
                dead[device] = since
            continue
        heard[device] = max(s.at for s in answered)
        for s in words:
            if not s.ok and s.at - s.since >= REACH_SETTLED:
                closed[s.protocol][device] = s.since
    for protocol, silent in list(closed.items()):
        if any(s.ok and s.protocol == protocol and s.at > min(silent.values()) for s in seen):
            del closed[protocol]
    return _Network(dead, heard, closed)


def is_updating(server: m.Server) -> bool:
    return (server.system_update or {}).get("phase") in ("updating", "restarting", "checking")


def is_down(server: m.Server) -> bool:
    """Silent for the Hub so many times in a row that it is no accident."""
    last = (server.probe_evidence or {}).get("path", [])[-PATH_DOWN:]
    return server.status == "offline" and len(last) == PATH_DOWN and not any(check["ok"] for check in last)


def outside_target(server: m.Server) -> tuple[str, int]:
    """What other networks are asked about: a VPN that listens on TCP, else SSH. (protocol, port)"""
    for pid, spec in PROTOCOLS.items():
        if spec.transport == "tcp":
            port = next((p.port for p in server.protocols if p.proto == pid and p.installed and p.running), None)
            if port and str(port).isdigit():
                return pid, int(port)
    return "ssh", int(server.ssh_port) if str(server.ssh_port).isdigit() else 22


def outside(server: m.Server, now: float | None = None) -> dict[str, Any]:
    """The check from other networks as the page shows it. A word from before the silence says nothing about it."""
    now = time.time() if now is None else now
    known = (server.probe_evidence or {}).get("outside") or {}
    result, target = known.get("result"), outside_target(server)
    if result is not None:
        answered = (server.probe_evidence or {}).get("tcp", {}).get("lastSuccessAt") or 0
        old = result["at"] < now - REACH_WINDOW or (server.status == "offline" and result["at"] < answered)
        result = {**result, "fresh": not old and (result["proto"], result["port"]) == target}
    return {
        "running": now - OUTSIDE_STUCK < (known.get("runningSince") or 0),
        "failed": known.get("failed"),
        "result": result,
        "target": {"proto": target[0], "port": target[1]},
    }


def conclude(
    server: m.Server, seen: Collection[Sighting], now: float | None = None, *, checked: bool = True
) -> dict[str, Any] | None:
    """What the words of the family's devices mean together. Never used to change anything by itself.

    A fresh check from other networks tells a server that is off from one whose address is closed. It adds to the
    words of the family and does not replace them; `checked=False` leaves it out.

    blocked   two devices or more get no answer and nobody does
    some      two devices or more get no answer, others do
    protocol  the server answers, one or more protocols are silent for two devices or more
    one       a single device: no sign against the server
    off       Hub does not see the server either
    stopped   the silent protocols are stopped on the server
    fine      everybody who said something is answered
    """
    now = time.time() if now is None else now
    installed = {p.proto: p.running for p in server.protocols if p.installed}
    seen = [s for s in seen if s.protocol in installed and s.at >= now - REACH_WINDOW]
    if not seen or is_updating(server) or server.archived_at is not None:
        return None
    check = outside(server, now)["result"] if checked else None
    elsewhere = check["code"] if check and check["fresh"] and check["code"] != "unknown" else None
    nets = {name: _network([s for s in seen if s.network == name]) for name in NETWORKS}
    dead = {device for net in nets.values() for device in net.dead}
    denied = any(net.denied for net in nets.values())

    def result(code: str, networks: list[str], since: float | None, devices: set[str], protocols: set[str]) -> dict:
        return {
            "code": code,
            "networks": networks,
            "fineOn": [name for name, net in nets.items() if net.heard and name not in networks],
            "unknownOn": [name for name, net in nets.items() if not net.heard and not net.dead],
            "since": since,
            "at": max(s.at for s in seen),
            "devices": len(devices),
            "of": len({s.device for s in seen}),
            "protocols": [pid for pid in PROTOCOLS if pid in protocols],
            "whole": bool(dead),  # false: these devices reach the server by other protocols
            "hubSees": server.status == "online",
            "outside": elsewhere,
        }

    def lost(networks: list[str]) -> tuple[list[str], float, set[str], set[str]]:
        devices = {device for name in networks for device in nets[name].dead}
        since = min(at for name in networks for at in nets[name].dead.values())
        words = [s for s in seen if s.network in networks and s.device in devices and not s.ok]
        return networks, since, devices, {s.protocol for s in words}

    if dead:
        silent = [name for name, net in nets.items() if net.dead]
        blocked = [name for name in silent if len(nets[name].dead) > 1 and not nets[name].denied]
        if not blocked and not denied and (len(dead) > 1 or elsewhere == "closed"):
            blocked = silent  # one device is enough when no network of the country gets through either
        many = [name for name in silent if len(nets[name].dead) > 1]
        where = lost(blocked or many or silent)
        if server.status == "offline" and elsewhere not in OUTSIDE_ALIVE:
            return result("off", *where)
        if not any(installed[protocol] for protocol in where[3]):
            return result("stopped", *where)
        return result("blocked" if blocked else "some" if many else "one", *where)

    for limit in (2, 1):
        parts = [(name, pid, who) for name, net in nets.items() for pid, who in net.closed.items() if len(who) >= limit]
        if parts:
            running = [part for part in parts if installed[part[1]]]
            code = "stopped" if not running else "protocol" if limit > 1 else "one"
            parts = running or parts
            return result(
                code,
                [name for name in NETWORKS if any(part[0] == name for part in parts)],
                min(at for _, _, who in parts for at in who.values()),
                {device for _, _, who in parts for device in who},
                {pid for _, pid, _ in parts},
            )
    if any(net.heard for net in nets.values()):
        heard = {device for net in nets.values() for device in net.heard}
        return result("fine", [], None, heard, set())
    return None


def blocked_on(server: m.Server, seen: Collection[Sighting]) -> list[str]:
    """Kinds of network where the apps should try this server last. Only their own words decide that."""
    found = conclude(server, seen, checked=False)
    return found["networks"] if found and found["code"] == "blocked" else []


def helped(seen: Collection[Sighting]) -> dict[str, list[dict[str, Any]]]:
    """Settings that work where the usual ones do not, per kind of network: other devices try them first there."""
    count = Counter((s.network, s.protocol, s.variant) for s in seen if s.ok and s.variant)
    out: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for (network, protocol, variant), devices in sorted(count.items()):
        out[network].append({"proto": protocol, "variant": variant, "devices": devices})
    return out


def _snapshot(previous: dict, at: float, success: bool, reason: str) -> dict:
    return {"at": at, "reason": reason, "lastSuccessAt": at if success else previous.get("lastSuccessAt")}


def record_probe(server: m.Server, probe: ProbeResult, at: float) -> None:
    old = server.probe_evidence or {}
    banner = probe.ok and probe.detail == "SSH"
    server.probe_evidence = {
        **old,
        "tcp": _snapshot(old.get("tcp", {}), at, probe.ok, probe.reason),
        "ssh": _snapshot(old.get("ssh", {}), at, banner, "banner" if banner else "no_banner" if probe.ok else "no_tcp"),
        "path": [*old.get("path", []), {"at": at, "ok": probe.ok, "lost": probe.lost}][-PATH_CHECKS:],
    }


def shaky(server: m.Server, now: float | None = None) -> dict[str, int] | None:
    """The server is alive, but the Hub gets through to it only now and then: {answered, checks}, else None.

    A restart or an outage is one trouble however long it lasts, so it takes several separate ones.
    """
    now = time.time() if now is None else now
    path = [c for c in (server.probe_evidence or {}).get("path", []) if c["at"] > now - PATH_WINDOW]
    if not any(c["ok"] for c in path[-PATH_DOWN:]):
        return None
    troubles = calm = 0
    failing = False
    for check in path:
        if not check["ok"]:
            troubles += not failing
        elif check["lost"]:
            troubles += 1
        else:
            calm += 1
        failing = not check["ok"]
    if troubles < 3 or troubles * 3 < calm:
        return None
    return {"answered": calm, "checks": len(path)}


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
