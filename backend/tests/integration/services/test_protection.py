"""Protection must reject work before dispatch, including stale jobs."""

from __future__ import annotations

from unittest.mock import AsyncMock

import pytest
from sqlalchemy import select

from tests.factories.orm import grant_group_pool, make_group, make_pool, make_server, make_user, seed
from vpnhub.core.errors import DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning.ssh import SshClient
from vpnhub.services.backups import BackupService
from vpnhub.services.groups import GroupService
from vpnhub.services.hostmetrics import HostMetricsService
from vpnhub.services.pools import PoolService
from vpnhub.services.provisioning import ProvisioningService
from vpnhub.services.server_access import ServerAccessService
from vpnhub.services.servers import ServerService
from vpnhub.services.sync import SyncService

pytestmark = pytest.mark.integration


async def test_isolation_prevents_dispatch_and_stale_retries(uow, settings, session_maker, monkeypatch) -> None:
    tcp, ssh = AsyncMock(), AsyncMock()
    monkeypatch.setattr("vpnhub.services.servers.probe_tcp", tcp)
    monkeypatch.setattr("asyncssh.connect", ssh)
    async with seed(session_maker) as session:
        server = await make_server(session, owner_id="owner")
        server.ssh_auth = "password"
    sid = server.id
    svc = ServerService(uow, settings)
    prov = ProvisioningService(uow, settings)
    queued = SshClient(prov.creds(server))
    result = await svc.change_protection("owner", sid, "isolated", 0, True)
    assert result["protectionRevision"] == 1
    assert result["protectionMode"] == "isolated"
    assert await svc.run_tick() == 0
    assert await SyncService(uow, settings).run_tick() == 0
    await svc.check_and_sync("owner", sid)
    for operation in (
        lambda: svc.check("owner", sid),
        lambda: svc.sync("owner", sid),
        lambda: svc.archive("owner", sid),
        lambda: svc.delete("owner", sid),
        lambda: svc.update("owner", sid, {"protectionMode": "normal"}),
        lambda: svc.vpn_op("owner", sid, "amnezia", "install"),
        lambda: prov.revoke_on_servers([(sid, "awg", "synthetic")]),
        lambda: ServerAccessService(uow, settings).revoke_client("owner", sid, "cfg"),
        lambda: BackupService(uow, settings)._dump(automatic=True),
        queued.connect,
        lambda: queued.run("true"),
    ):
        with pytest.raises(DomainError) as denied:
            await operation()
        assert denied.value.code == "SERVER_PROTECTED"
    async with uow.query() as tx:
        protected = await tx.servers.get(sid)
    assert await HostMetricsService(uow, settings).collect_for(protected) is None
    await svc.change_protection("owner", sid, "normal", 1, True)
    with pytest.raises(DomainError):
        await queued.connect()
    await prov._install_vendor(sid, "amnezia", revision=0)
    tcp.assert_not_called()
    ssh.assert_not_called()


async def test_owner_confirmation_and_revision(uow, settings, session_maker, monkeypatch) -> None:
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+12025550123")
        server = await make_server(session, owner_id=owner.id)
    svc = ServerService(uow, settings)
    tcp = AsyncMock(return_value=ProbeResult(True, 12, "SSH"))
    monkeypatch.setattr("vpnhub.services.servers.probe_tcp", tcp)
    await svc.change_protection(owner.id, server.id, "locked", 0, True)
    await svc.check(owner.id, server.id)
    tcp.assert_awaited_once()
    with pytest.raises(NotFound):
        await svc.change_protection("other", server.id, "normal", 1, True)
    for revision, confirmed in [(0, True), (1, False)]:
        with pytest.raises(DomainError) as error:
            await svc.change_protection(owner.id, server.id, "normal", revision, confirmed)
        assert error.value.http_status == 409
    with pytest.raises(DomainError):
        await svc.sync(owner.id, server.id)
    assert (await svc.change_protection(owner.id, server.id, "normal", 1, True))["protectionRevision"] == 2
    async with uow.query() as tx:
        events = (await tx.session.scalars(select(m.AuditEvent).where(m.AuditEvent.type == "server.protection"))).all()
        assert len(events) == 2
        assert all(e.actor_id == owner.id and e.target_id == server.id for e in events)


async def test_mixed_pool_and_group_are_atomic(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        a = await make_server(session, owner_id="owner")
        b = await make_server(session, owner_id="owner", ip="192.0.2.1")
        pool = await make_pool(session, owner_id="owner", server_ids=(a.id, b.id))
        group = await make_group(session, owner_id="owner")
        await grant_group_pool(session, group_id=group.id, pool_id=pool.id)
    svc = ServerService(uow, settings)
    await svc.change_protection("owner", b.id, "isolated", 0, True)
    groups = GroupService(uow, settings)
    pools = PoolService(uow, settings)
    with pytest.raises(DomainError):
        await groups.delete("owner", group.id)
    with pytest.raises(DomainError):
        await groups.join("member", "Test", group.token)
    with pytest.raises(DomainError):
        await pools.update("owner", pool.id, "changed", [a.id])
    with pytest.raises(NotFound):
        await pools.create("other", "new", [a.id])
    async with uow.query() as tx:
        assert set(await tx.pools.server_ids(pool.id)) == {a.id, b.id}
        assert (await tx.pools.get(pool.id)).name == pool.name
        assert (await tx.groups.get(group.id)).members == []


@pytest.mark.parametrize("mode", ["locked", "isolated"])
@pytest.mark.parametrize("pause", [True, False])
async def test_protected_batch_never_dispatches(uow, settings, session_maker, monkeypatch, mode, pause) -> None:
    from tests.factories.orm import make_device, make_device_config, make_server_protocol
    from vpnhub.infra.security import encrypt_secret

    async with seed(session_maker) as session:
        owner = await make_user(session)
        server = await make_server(session, owner_id=owner.id)
        server.ssh_auth = "password"
        await make_server_protocol(
            session,
            server_id=server.id,
            proto="xray",
            installed=True,
            material_encrypted=encrypt_secret(settings.secret_key, "{}"),
        )
        device = await make_device(session, user_id=owner.id)
        config = await make_device_config(
            session,
            device_id=device.id,
            server_id=server.id,
            vpn_type="amnezia",
            proto="Xray",
            client_id="synthetic",
            status="active" if pause else "paused",
        )

    ssh = AsyncMock()
    monkeypatch.setattr("asyncssh.connect", ssh)
    await ServerService(uow, settings).change_protection(owner.id, server.id, mode, 0, True)
    with pytest.raises(DomainError) as denied:
        await ServerAccessService(uow, settings).set_paused_many(owner.id, server.id, [config.id], pause=pause)
    assert denied.value.code == "SERVER_PROTECTED"
    ssh.assert_not_called()
    async with session_maker() as session:
        assert (await session.get(m.DeviceConfig, config.id)).status == config.status


async def test_xray_apply_rechecks_policy_before_stdin(uow, settings, session_maker) -> None:
    from vpnhub.infra.provisioning import constants, xray_edit
    from vpnhub.infra.provisioning.ssh import SshResult

    async with seed(session_maker) as session:
        server = await make_server(session, owner_id="owner")
        server.ssh_auth = "password"
    ssh = SshClient(ProvisioningService(uow, settings).creds(server))
    connection = AsyncMock()
    connection.run.return_value = SshResult('{"inbounds":[]}', "", 0)
    ssh._conn = connection
    service = ServerService(uow, settings)
    with pytest.raises(DomainError) as denied:
        async with xray_edit.edit(ssh, constants.XRAY) as (doc, _):
            doc["stats"] = {}
            await service.change_protection("owner", server.id, "isolated", 0, True)
    assert denied.value.code == "SERVER_PROTECTED"
    await service.change_protection("owner", server.id, "normal", 1, True)
    with pytest.raises(DomainError) as stale:
        await ssh.run("true", stdin="synthetic")
    assert stale.value.code == "SERVER_PROTECTED"
    connection.run.assert_awaited_once()
    assert connection.run.await_args.kwargs["input"] is None
