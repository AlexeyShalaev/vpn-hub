"""Synthetic panel and owner observations only."""

import time
from unittest.mock import AsyncMock

import pytest
from pydantic import ValidationError

from tests.factories.orm import make_server, make_server_protocol, make_user, seed
from vpnhub.core.errors import DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning.script_runner import list_known_containers
from vpnhub.infra.provisioning.ssh import SshError, SshResult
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
    assert rows["client", "transfer"]["state"] == "unknown"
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
