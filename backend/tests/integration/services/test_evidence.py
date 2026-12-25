"""Synthetic panel and owner observations only."""

import time
import uuid
from unittest.mock import AsyncMock

import pytest
from pydantic import ValidationError
from sqlalchemy import event

from tests.factories.orm import make_server, make_server_protocol, make_user, seed
from vpnhub.core.errors import DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import EventBus
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning.script_runner import list_known_containers
from vpnhub.infra.provisioning.ssh import SshError, SshResult
from vpnhub.services.diagnostics import SIZES, ClientReport, DiagnosticService
from vpnhub.services.evidence import VpnReport, observations, record_services
from vpnhub.services.servers import ServerService, _apply_probe
from vpnhub.services.sync_logic import ProtocolObservation

pytestmark = pytest.mark.integration


async def test_independent_observations_and_owner_boundary(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        owner = await make_user(session)
        server = await make_server(session, owner_id=owner.id)
        await make_server_protocol(
            session, server_id=server.id, proto="awg", vendor="amnezia", state="installed", installed=True, running=True
        )
        _apply_probe(server, ProbeResult(True, 12, "SSH"))
        record_services(server, {"awg": ProtocolObservation("awg", True, True, False)}, time.time())
    svc = ServerService(uow, settings)
    failure = VpnReport(network="home", protocol="awg", result="connection_failed")
    with pytest.raises(NotFound):
        await svc.report_vpn("foreign", server.id, failure)
    await svc.report_vpn(owner.id, server.id, failure)
    data = await svc.get(owner.id, server.id)
    assert data["status"] == "online"
    rows = {(row["source"], row["stage"]): row for row in data["observations"]}
    assert rows["panel", "tcp"]["latencyMs"] == 12
    assert rows["panel", "ssh"]["state"] == "success"
    assert rows["docker", "service"]["reason"] == "running"
    assert rows["home", "vpn"]["state"] == "failure"
    assert rows["home", "vpn"]["transport"] == "udp"
    assert rows["mobile", "vpn"]["state"] == "unknown"
    assert rows["home", "transfer"]["state"] == "unknown"
    await svc.update(owner.id, server.id, {"ip": "192.0.2.99"})
    assert all(row["state"] == "unknown" for row in (await svc.list(owner.id))[0]["observations"])
    await svc.change_protection(owner.id, server.id, "isolated", server.protection_revision, True)
    with pytest.raises(DomainError) as exc:
        await svc.report_vpn(owner.id, server.id, failure)
    assert exc.value.http_status == 409
    assert all(row["state"] == "disabled" for row in (await svc.get(owner.id, server.id))["observations"])


def test_tcp_history_and_no_banner(settings) -> None:
    server = m.Server(status="online", last_check_at=time.time() - 86400)
    tcp, ssh, *_ = observations(server, settings)
    assert (tcp["state"], tcp["result"], ssh["state"]) == ("stale", "success", "unknown")
    _apply_probe(server, ProbeResult(True, 8, "порт открыт"))
    tcp, ssh, *_ = observations(server, settings)
    assert tcp["state"] == "success"
    assert ssh["state"] == "degraded"
    assert ssh["lastSuccessAt"] is None
    _apply_probe(server, ProbeResult(False, None, "таймаут"))
    latest = observations(server, settings)
    assert latest[0]["reason"] == "timeout"
    assert latest[0]["lastSuccessAt"] == tcp["at"]
    assert latest[1]["state"] == "not_applicable"
    server.archived_at = time.time()
    assert all(item["state"] == "disabled" for item in observations(server, settings))


@pytest.mark.parametrize("exit_status,stdout", [(1, ""), (0, "malformed")])
async def test_failed_inventory_is_never_an_empty_inventory(exit_status: int, stdout: str) -> None:
    ssh = AsyncMock()
    ssh.run.return_value = SshResult(stdout, "private stderr", exit_status)
    with pytest.raises(SshError) as exc:
        await list_known_containers(ssh)
    assert "private" not in str(exc.value)


async def test_sync_reports_failure_without_raw_error(uow, settings, session_maker, monkeypatch) -> None:
    from vpnhub.services.sync import SyncService

    async with seed(session_maker) as session:
        owner = await make_user(session)
        server = await make_server(session, owner_id=owner.id)
    monkeypatch.setattr(SyncService, "sync_server", AsyncMock(return_value={"reachable": False, "error": "raw"}))
    result = await ServerService(uow, settings).sync(owner.id, server.id)
    assert result["syncSucceeded"] is False
    assert "raw" not in str(result)


def test_late_tick_cannot_replace_newer_success() -> None:
    server = m.Server()
    _apply_probe(server, ProbeResult(True, 12, "SSH"), 200)
    _apply_probe(server, ProbeResult(False, None, "таймаут"), 100)
    assert server.last_check_at == 200
    assert server.status == "online"


def test_rejects_raw_details() -> None:
    with pytest.raises(ValidationError):
        VpnReport.model_validate({"network": "home", "protocol": "awg", "result": "connection_failed", "log": "x"})


def client_report(
    sid: str,
    *,
    network: str,
    at: float,
    mode: str = "tunnel",
    route: str = "matched",
    cut: bool = False,
    dns: int | None = None,
) -> ClientReport:
    sizes = SIZES[:2] if cut else SIZES
    rows = [
        {
            "expectedBytes": size,
            "receivedBytes": 16384 if cut and size == sizes[-1] else size,
            "status": 200,
            "ttfbMs": 20,
            "family": "ipv4",
            "integrity": not (cut and size == sizes[-1]),
            "route": route,
            "reason": "interrupted" if cut and size == sizes[-1] else "ok",
        }
        for size in sizes
    ]
    return ClientReport.model_validate(
        {
            "version": 1,
            "runId": str(uuid.uuid4()),
            "at": int(at),
            "serverId": sid,
            "mode": mode,
            "network": network,
            "protocol": "awg",
            "measurements": rows,
        }
        | ({"dns": {"result": "ok", "ms": dns}} if dns is not None else {})
    )


async def _awg_server(session_maker, owner: str = "owner") -> str:
    async with seed(session_maker) as session:
        server = await make_server(session, owner_id=owner)
        await make_server_protocol(session, server_id=server.id, proto="awg", installed=True)
        return server.id


def _client_rows(data: dict) -> dict:
    return {
        (row["source"], row["stage"], row["protocol"]): row
        for row in data["observations"]
        if row["stage"] in {"dns", "route", "transfer"}
    }


async def test_client_reports_feed_transfer_and_route(uow, settings, session_maker) -> None:
    sid = await _awg_server(session_maker)
    reports = DiagnosticService(uow, EventBus())
    now = time.time()
    await reports.ingest("owner", sid, client_report(sid, network="home", at=now - 300))
    await reports.ingest("owner", sid, client_report(sid, network="home", at=now - 60, cut=True))
    await reports.ingest(
        "owner", sid, client_report(sid, network="home", at=now - 30, mode="baseline", route="mismatch")
    )
    await reports.ingest("owner", sid, client_report(sid, network="mobile", at=now - 7200, route="unknown"))
    svc = ServerService(uow, settings)

    rows = _client_rows(await svc.get("owner", sid))
    home = rows["home", "transfer", "awg"]
    assert (home["state"], home["reason"]) == ("failure", "interrupted")
    assert (home["receivedBytes"], home["expectedBytes"]) == (16384, 65536)
    assert home["lastSuccessAt"] == int(now - 300)
    assert home["ageSeconds"] >= 60
    assert rows["home", "route", "awg"]["state"] == "success"
    # Baseline is the owner's own network: listed as context, never as a route or tunnel result.
    assert rows["home", "transfer", "baseline"]["state"] == "success"
    assert ("home", "route", "baseline") not in rows
    mobile = rows["mobile", "transfer", "awg"]
    assert (mobile["state"], mobile["result"], mobile["reason"]) == ("stale", "degraded", "route_unconfirmed")
    route = rows["mobile", "route", "awg"]
    assert (route["result"], route["reason"]) == ("degraded", "route_unconfirmed")
    assert rows["home", "dns", None]["state"] == rows["mobile", "dns", None]["state"] == "unknown"  # not measured

    await svc.change_protection("owner", sid, "isolated", 0, True)
    isolated = _client_rows(await svc.get("owner", sid))
    assert isolated["home", "transfer", "awg"]["state"] == "disabled"
    assert isolated["home", "transfer", "awg"]["at"] == int(now - 60)


async def test_dns_time_comes_from_the_client_report(uow, settings, session_maker) -> None:
    sid = await _awg_server(session_maker)
    reports = DiagnosticService(uow, EventBus())
    now = time.time()
    await reports.ingest("owner", sid, client_report(sid, network="home", at=now - 60, dns=140))
    await reports.ingest("owner", sid, client_report(sid, network="home", at=now - 90, mode="baseline", dns=0))
    await reports.ingest("owner", sid, client_report(sid, network="mobile", at=now - 7200, dns=30))
    rows = _client_rows(await ServerService(uow, settings).get("owner", sid))
    tunnel, baseline = rows["home", "dns", "awg"], rows["home", "dns", "baseline"]
    assert (tunnel["state"], tunnel["reason"], tunnel["latencyMs"]) == ("success", "resolved", 140)
    assert baseline["latencyMs"] == 0  # a cached answer is still a measurement
    assert rows["mobile", "dns", "awg"]["state"] == "stale"
    assert ("home", "dns", None) not in rows
    assert rows["home", "transfer", "awg"]["latencyMs"] is None

    await reports.ingest("owner", sid, client_report(sid, network="home", at=now - 10))  # older client, no DNS
    rows = _client_rows(await ServerService(uow, settings).get("owner", sid))
    assert ("home", "dns", "awg") not in rows and ("home", "dns", "baseline") in rows


async def test_route_mismatch_and_missing_network(uow, settings, session_maker) -> None:
    sid = await _awg_server(session_maker)
    await DiagnosticService(uow, EventBus()).ingest(
        "owner", sid, client_report(sid, network="mobile", at=time.time() - 10, route="mismatch")
    )
    rows = _client_rows(await ServerService(uow, settings).get("owner", sid))
    assert (rows["mobile", "route", "awg"]["state"], rows["mobile", "route", "awg"]["reason"]) == (
        "failure",
        "mismatch",
    )
    assert rows["home", "transfer", None]["state"] == "unknown"
    assert rows["home", "route", None]["state"] == "unknown"


async def test_server_list_loads_client_reports_in_one_query(uow, settings, session_maker, engine) -> None:
    sids = [await _awg_server(session_maker) for _ in range(3)]
    await _awg_server(session_maker, owner="other")
    reports = DiagnosticService(uow, EventBus())
    for index, sid in enumerate(sids):
        await reports.ingest("owner", sid, client_report(sid, network="home", at=time.time() - 10, cut=index == 1))
    statements: list[str] = []

    def count(_conn, _cursor, statement, *_args) -> None:
        if "server_observations" in statement:
            statements.append(statement)

    event.listen(engine.sync_engine, "before_cursor_execute", count)
    try:
        listed = await ServerService(uow, settings).list("owner")
    finally:
        event.remove(engine.sync_engine, "before_cursor_execute", count)
    assert len(statements) == 2  # the reports of the owner and the words of the apps, each once for all servers
    states = {data["id"]: _client_rows(data)["home", "transfer", "awg"]["state"] for data in listed}
    assert states == {sids[0]: "success", sids[1]: "failure", sids[2]: "success"}
