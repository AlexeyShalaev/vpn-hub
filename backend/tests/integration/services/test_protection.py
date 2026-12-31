"""Protection must reject work before dispatch, including stale jobs."""

from __future__ import annotations

import io
import json
import os
from unittest.mock import AsyncMock

import pytest
from sqlalchemy import select

from tests.factories.orm import (
    add_member,
    grant_group_pool,
    grant_group_server,
    make_device,
    make_device_config,
    make_group,
    make_pool,
    make_server,
    make_server_protocol,
    make_user,
    seed,
)
from vpnhub.api.deps import require_user
from vpnhub.api.entrypoint import create_app
from vpnhub.core.errors import DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning.ssh import SshClient
from vpnhub.infra.security import encrypt_secret
from vpnhub.infra.uow import Uow
from vpnhub.services.admin import AdminService
from vpnhub.services.auth import AuthService, Identity
from vpnhub.services.backups import BackupService
from vpnhub.services.devices import DeviceService
from vpnhub.services.finance import FinanceService
from vpnhub.services.groups import AccessChange, GroupService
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
        lambda: ServerAccessService(uow, settings).revoke_client("owner", sid, "cfg"),
        lambda: BackupService(uow, settings)._write_dump(io.BytesIO(), automatic=True),
        queued.connect,
        lambda: queued.run("true"),
    ):
        with pytest.raises(DomainError) as denied:
            await operation()
        assert denied.value.code == "SERVER_PROTECTED"
    # a revoke is never reported as done on a protected server
    assert await prov.revoke_on_servers([(sid, "awg", "synthetic")]) == {(sid, "awg", "synthetic")}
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


# ---- group operations, cascades and foreign callers ----------------------------------------


async def _isolated_group(session_maker, uow, settings):
    """Owner group with a member, a pool and a direct server; one of its servers is isolated."""
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001", name="Owner")
        member = await make_user(session, phone="+79001110002", name="Member")
        a = await make_server(session, owner_id=owner.id, name="a", installed_vpns=("amnezia",))
        b = await make_server(session, owner_id=owner.id, name="b", ip="192.0.2.2", installed_vpns=("amnezia",))
        pool = await make_pool(session, owner_id=owner.id, server_ids=(b.id,))
        group = await make_group(session, owner_id=owner.id)
        await grant_group_pool(session, group_id=group.id, pool_id=pool.id)
        await add_member(session, group_id=group.id, user_id=member.id, display_name="Member")
        device = await make_device(session, user_id=member.id)
        await make_device_config(
            session, device_id=device.id, server_id=b.id, vpn_type="amnezia", proto="AmneziaWG", client_id="pub-b"
        )
    await ServerService(uow, settings).change_protection(owner.id, b.id, "isolated", 0, True)
    return owner, member, a, b, pool, group


async def test_group_operations_on_isolated_server_make_zero_calls(uow, settings, session_maker, monkeypatch) -> None:
    tcp, ssh = AsyncMock(), AsyncMock()
    monkeypatch.setattr("vpnhub.services.servers.probe_tcp", tcp)
    monkeypatch.setattr("asyncssh.connect", ssh)
    owner, member, a, _b, pool, group = await _isolated_group(session_maker, uow, settings)
    mid = next(
        mb["id"] for mb in (await GroupService(uow, settings).get(owner.id, group.id))["members"] if mb["userId"]
    )
    groups = GroupService(uow, settings)
    for change, run in (
        (AccessChange("togglePool", pool_id=pool.id), lambda: groups.toggle_pool(owner.id, group.id, pool.id)),
        (AccessChange("toggleServer", server_id=a.id), lambda: groups.toggle_server(owner.id, group.id, a.id)),
        (AccessChange("removeMember", member_id=mid), lambda: groups.remove_member(owner.id, group.id, mid)),
        (AccessChange("delete"), lambda: groups.delete(owner.id, group.id)),
    ):
        preview = await groups.preview(owner.id, group.id, change)
        assert preview["allowed"] is False
        assert [(r["name"], r["blocked"]) for r in preview["servers"] if r["blocked"]] == [("b", True)]
        with pytest.raises(DomainError) as denied:
            await run()
        assert denied.value.code == "SERVER_PROTECTED"
    tcp.assert_not_called()
    ssh.assert_not_called()
    async with uow.query() as tx:
        kept = await tx.groups.get(group.id)
        assert [mb.user_id for mb in kept.members] == [member.id]
        assert await tx.groups.pool_ids(group.id) == [pool.id]
        assert await tx.groups.server_access(group.id) == {}
        assert len((await tx.devices.for_user(member.id))[0].configs) == 1


async def test_member_and_foreign_admin_cannot_touch_owner_server(uow, settings, session_maker, monkeypatch) -> None:
    tcp, ssh = AsyncMock(), AsyncMock()
    monkeypatch.setattr("vpnhub.services.servers.probe_tcp", tcp)
    monkeypatch.setattr("asyncssh.connect", ssh)
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001")
        member = await make_user(session, phone="+79001110002")
        admin = await make_user(session, phone="+79001110003", admin=True)
        server = await make_server(session, owner_id=owner.id, installed_vpns=("amnezia",))
        group = await make_group(session, owner_id=owner.id)
        await add_member(session, group_id=group.id, user_id=member.id)
        await grant_group_server(session, group_id=group.id, server_id=server.id, vpn_type="amnezia")
        device = await make_device(session, user_id=member.id)
        config = await make_device_config(
            session, device_id=device.id, server_id=server.id, vpn_type="amnezia", proto="AmneziaWG", client_id="c"
        )
    svc = ServerService(uow, settings)
    access = ServerAccessService(uow, settings)
    for actor in (member.id, admin.id):
        for operation in (
            lambda actor=actor: svc.change_protection(actor, server.id, "normal", 0, True),
            lambda actor=actor: svc.change_protection(actor, server.id, "isolated", 0, True),
            lambda actor=actor: svc.check(actor, server.id),
            lambda actor=actor: svc.sync(actor, server.id),
            lambda actor=actor: access.set_paused_many(actor, server.id, [config.id], pause=True),
        ):
            with pytest.raises(NotFound):
                await operation()
    tcp.assert_not_called()
    ssh.assert_not_called()
    async with session_maker() as session:
        stored = await session.get(m.Server, server.id)
        assert (stored.protection_mode, stored.protection_revision) == ("normal", 0)
        assert (await session.get(m.DeviceConfig, config.id)).status == "active"
        assert (await session.scalars(select(m.AuditEvent))).all() == []


async def test_cascades_refuse_protected_server(uow, settings, session_maker, monkeypatch) -> None:
    ssh = AsyncMock()
    monkeypatch.setattr("asyncssh.connect", ssh)
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001")
        member = await make_user(session, phone="+79001110002")
        server = await make_server(session, owner_id=owner.id, installed_vpns=("amnezia",))
        group = await make_group(session, owner_id=owner.id)
        await add_member(session, group_id=group.id, user_id=member.id)
        await grant_group_server(session, group_id=group.id, server_id=server.id, vpn_type="amnezia")
        device = await make_device(session, user_id=member.id)
        await make_device_config(
            session, device_id=device.id, server_id=server.id, vpn_type="amnezia", proto="AmneziaWG", client_id="c"
        )
    finance = FinanceService(uow, settings)
    await finance.set_price(owner.id, server.id, 5, "EUR", "month", None)
    await ServerService(uow, settings).change_protection(owner.id, server.id, "locked", 0, True)
    admin = AdminService(uow, settings, BackupService(uow, settings))
    for operation in (
        lambda: admin.delete_user(owner.id),
        lambda: admin.delete_user(member.id),
        lambda: DeviceService(uow, settings).delete(member.id, device.id),
        lambda: finance.set_price(owner.id, server.id, 7, "EUR", "month", None),
        lambda: finance.set_price(owner.id, server.id, None, "EUR", "month", None),
    ):
        with pytest.raises(DomainError) as denied:
            await operation()
        assert denied.value.code == "SERVER_PROTECTED"
    ssh.assert_not_called()
    async with session_maker() as session:
        assert await session.get(m.User, owner.id) is not None
        assert await session.get(m.User, member.id) is not None
        assert await session.get(m.Device, device.id) is not None
        prices = (await session.scalars(select(m.ServerPrice).where(m.ServerPrice.server_id == server.id))).all()
        assert [(p.amount_micros, p.effective_to) for p in prices] == [(5_000_000, None)]


@pytest.mark.skipif(not os.environ.get("VPNHUB_TEST_PG_URL"), reason="restore locks tables; PostgreSQL only")
async def test_restore_refuses_while_any_server_is_protected(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        server = await make_server(session, owner_id="owner", name="kept")
    await ServerService(uow, settings).change_protection("owner", server.id, "locked", 0, True)
    with pytest.raises(DomainError) as denied:
        await BackupService(uow, settings)._load(None, [("servers", [])])
    assert denied.value.code == "SERVER_PROTECTED"
    async with session_maker() as session:
        assert (await session.get(m.Server, server.id)).name == "kept"


async def test_reconcile_skips_protected_server_and_records_debt(uow, settings, session_maker, monkeypatch) -> None:
    """A reconcile that meets a protected server (protection switched on after the group check)
    never stops the plan or opens SSH, records only real debt and keeps what it cannot record."""
    ssh = AsyncMock()
    monkeypatch.setattr("asyncssh.connect", ssh)
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001")
        member = await make_user(session, phone="+79001110002")
        protected = await make_server(session, owner_id=owner.id, name="protected", installed_vpns=("amnezia",))
        plain = await make_server(session, owner_id=owner.id, name="plain", ip="192.0.2.3", installed_vpns=("amnezia",))
        await make_server_protocol(session, server_id=protected.id, proto="awg", installed=True)
        device = await make_device(session, user_id=member.id)

        async def config(server, client_id, proto="AmneziaWG", vpn_type="amnezia", status="active"):
            return await make_device_config(
                session,
                device_id=device.id,
                server_id=server.id,
                vpn_type=vpn_type,
                proto=proto,
                client_id=client_id,
                status=status,
            )

        stale = await config(protected, "k1")
        gone = await config(protected, "k3", status="revoked")  # sync saw the key removed already
        orphan = await config(protected, "k4", proto="OpenVPN", vpn_type="openvpn")  # no ledger row
        kept = await config(plain, "k2")
    servers = ServerService(uow, settings)
    await servers.change_protection(owner.id, protected.id, "isolated", 0, True)
    prov = ProvisioningService(uow, settings)
    assert await prov.reconcile_users([member.id], owner_id="other", server_ids=[protected.id, plain.id]) == []
    result = await prov.reconcile_users([member.id], owner_id=owner.id, server_ids=[protected.id, plain.id])
    assert [(r["serverName"], r["proto"], r["configs"], r["reason"]) for r in result] == [
        ("plain", "AmneziaWG", 1, "unconfirmed"),
        ("protected", "AmneziaWG", 1, "protected"),
        ("protected", "OpenVPN", 1, "unconfirmed"),
    ]
    ssh.assert_not_called()
    async with session_maker() as session:
        assert await session.get(m.DeviceConfig, stale.id) is None
        assert (await session.get(m.DeviceConfig, gone.id)).status == "revoked"
        assert await session.get(m.DeviceConfig, orphan.id) is not None
        assert await session.get(m.DeviceConfig, kept.id) is not None  # повторит следующая сверка
    shown = await servers.get(owner.id, protected.id)
    assert shown["pendingRevocations"] == 1
    assert [p["pendingRevocations"] for p in shown["protocols"]] == [1]


async def test_group_change_never_touches_another_owner_server(uow, settings, session_maker, monkeypatch) -> None:
    """A stale config on owner B's protected server is out of scope for owner A's group change."""
    ssh = AsyncMock()
    monkeypatch.setattr("asyncssh.connect", ssh)
    async with seed(session_maker) as session:
        a = await make_user(session, phone="+79001110001", name="A")
        b = await make_user(session, phone="+79001110002", name="B")
        user = await make_user(session, phone="+79001110003", name="U")
        server_a = await make_server(session, owner_id=a.id, name="a-node", installed_vpns=("amnezia",))
        server_b = await make_server(session, owner_id=b.id, name="b-node", ip="192.0.2.7", installed_vpns=("amnezia",))
        await make_server_protocol(session, server_id=server_b.id, proto="awg", installed=True)
        pool_b = await make_pool(session, owner_id=b.id, server_ids=(server_b.id,))
        group_b = await make_group(session, owner_id=b.id, token="grp-b")
        await grant_group_pool(session, group_id=group_b.id, pool_id=pool_b.id)
        await add_member(session, group_id=group_b.id, user_id=user.id)
        group_a = await make_group(session, owner_id=a.id, token="grp-a")
        await grant_group_server(session, group_id=group_a.id, server_id=server_a.id, vpn_type="amnezia")
        member_a = await add_member(session, group_id=group_a.id, user_id=user.id)
        device = await make_device(session, user_id=user.id)
        stale = await make_device_config(
            session, device_id=device.id, server_id=server_b.id, vpn_type="amnezia", proto="AmneziaWG", client_id="kb"
        )
    # B narrows the pool (pools do not reconcile), then isolates the server
    await PoolService(uow, settings).update(b.id, pool_b.id, "B pool", [])
    await ServerService(uow, settings).change_protection(b.id, server_b.id, "isolated", 0, True)
    groups = GroupService(uow, settings)
    preview = await groups.preview(a.id, group_a.id, AccessChange("removeMember", member_id=member_a.id))
    assert (preview["allowed"], preview["configs"]) == (True, 0)
    assert [r["serverId"] for r in preview["servers"]] == [server_a.id]
    result = await groups.remove_member(a.id, group_a.id, member_a.id)
    assert result["revokeFailed"] == []
    assert server_b.id not in json.dumps(result) and "b-node" not in json.dumps(result)
    ssh.assert_not_called()
    async with session_maker() as session:
        assert await session.get(m.DeviceConfig, stale.id) is not None
        ledger = await session.scalar(
            select(m.ServerProtocol.pending_revoke_json).where(m.ServerProtocol.server_id == server_b.id)
        )
        assert ledger is None


async def test_device_delete_survives_isolation_after_commit(uow, settings, session_maker, monkeypatch) -> None:
    ssh = AsyncMock()
    monkeypatch.setattr("asyncssh.connect", ssh)
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001")
        server = await make_server(session, owner_id=owner.id, installed_vpns=("amnezia",))
        server.ssh_auth = "password"
        await make_server_protocol(
            session,
            server_id=server.id,
            proto="awg",
            installed=True,
            material_encrypted=encrypt_secret(settings.secret_key, "{}"),
        )
        device = await make_device(session, user_id=owner.id)
        await make_device_config(
            session, device_id=device.id, server_id=server.id, vpn_type="amnezia", proto="AmneziaWG", client_id="k1"
        )
    servers = ServerService(uow, settings)
    original = ProvisioningService.revoke_on_servers

    async def isolate_first(self, refs):
        await servers.change_protection(owner.id, server.id, "isolated", 0, True)
        return await original(self, refs)

    monkeypatch.setattr(ProvisioningService, "revoke_on_servers", isolate_first)
    await DeviceService(uow, settings).delete(owner.id, device.id)
    ssh.assert_not_called()
    async with session_maker() as session:
        assert await session.get(m.Device, device.id) is None
    assert (await servers.get(owner.id, server.id))["pendingRevocations"] == 1


async def test_invite_waits_for_protection_and_binds_after_unlock(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001")
        server = await make_server(session, owner_id=owner.id, installed_vpns=("amnezia",))
        group = await make_group(session, owner_id=owner.id)
        await grant_group_server(session, group_id=group.id, server_id=server.id, vpn_type="amnezia")
        invite = await add_member(session, group_id=group.id, phone="+79007778899", status="invited")
    servers = ServerService(uow, settings)
    await servers.change_protection(owner.id, server.id, "isolated", 0, True)
    auth = AuthService(uow, settings)
    await auth.register("Guest", "+79007778899", "Passw0rd!", "Passw0rd!")
    assert await auth.login("+79007778899", "Passw0rd!")
    async with uow.query() as tx:
        user = await tx.users.by_phone("+79007778899")
        assert user.status == "active"
        waiting = await tx.groups.member(invite.id)
        assert (waiting.user_id, waiting.status) == (None, "invited")
    await servers.change_protection(owner.id, server.id, "normal", 1, True)
    async with uow.query() as tx:
        bound = await tx.groups.member(invite.id)
        assert (bound.user_id, bound.status) == (user.id, "active")


async def test_preview_reports_impact_without_writing(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001")
        member = await make_user(session, phone="+79001110002")
        xray = await make_server(session, owner_id=owner.id, name="xray", installed_vpns=("amnezia",))
        awg = await make_server(session, owner_id=owner.id, name="awg", ip="192.0.2.4", installed_vpns=("amnezia",))
        foreign = await make_server(session, owner_id="other", name="foreign", ip="192.0.2.5")
        pool = await make_pool(session, owner_id=owner.id, server_ids=(xray.id, awg.id))
        group = await make_group(session, owner_id=owner.id)
        await grant_group_pool(session, group_id=group.id, pool_id=pool.id)
        mb = await add_member(session, group_id=group.id, user_id=member.id)
        device = await make_device(session, user_id=member.id)
        for sid, proto, cid in ((xray.id, "Xray", "x1"), (awg.id, "AmneziaWG", "a1"), (awg.id, "AmneziaWG", "a2")):
            await make_device_config(
                session, device_id=device.id, server_id=sid, vpn_type="amnezia", proto=proto, client_id=cid
            )
    groups = GroupService(uow, settings)
    preview = await groups.preview(owner.id, group.id, AccessChange("removeMember", member_id=mb.id))
    assert preview["allowed"] is True
    assert preview["configs"] == 3
    assert preview["xrayRestart"] is True
    assert [(r["name"], r["configs"], r["members"], r["protocols"], r["xrayRestart"]) for r in preview["servers"]] == [
        ("awg", 2, 1, ["AmneziaWG"], False),
        ("xray", 1, 1, ["Xray"], True),
    ]
    widen = await groups.preview(owner.id, group.id, AccessChange("toggleServer", server_id=awg.id))
    assert (widen["configs"], widen["xrayRestart"]) == (0, False)
    with pytest.raises(NotFound):
        await groups.preview(owner.id, group.id, AccessChange("toggleServer", server_id=foreign.id))
    with pytest.raises(NotFound):
        await groups.preview("other", group.id, AccessChange("delete"))
    async with uow.query() as tx:
        assert [x.user_id for x in (await tx.groups.get(group.id)).members] == [member.id]
        assert len((await tx.devices.for_user(member.id))[0].configs) == 3


# ---- HTTP contract of POST /servers/{sid}/protection -------------------------------------


async def _post(app, path: str, body: object, method: str = "POST") -> tuple[int, dict]:
    raw = json.dumps(body).encode()
    scope = {
        "type": "http",
        "method": method,
        "path": path,
        "raw_path": path.encode(),
        "headers": [(b"content-type", b"application/json"), (b"x-requested-with", b"test")],
        "query_string": b"",
        "client": ("192.0.2.9", 0),
        "server": ("test", 80),
        "scheme": "http",
        "http_version": "1.1",
    }
    sent = False
    status, chunks = 0, []

    async def receive() -> dict:
        nonlocal sent
        if sent:
            return {"type": "http.disconnect"}
        sent = True
        return {"type": "http.request", "body": raw, "more_body": False}

    async def send(message: dict) -> None:
        nonlocal status
        if message["type"] == "http.response.start":
            status = message["status"]
        elif message["type"] == "http.response.body":
            chunks.append(message.get("body", b""))

    await app(scope, receive, send)
    return status, json.loads(b"".join(chunks) or b"{}")


async def test_protection_endpoint_contract(uow, settings, session_maker) -> None:
    async with seed(session_maker) as session:
        owner = await make_user(session, phone="+79001110001")
        mine = await make_server(session, owner_id=owner.id)
        foreign = await make_server(session, owner_id="other", ip="192.0.2.6")

    class Container:
        async def get(self, cls):
            return uow if cls is Uow else cls(uow, settings)

    app = create_app()
    app.state.dishka_container = Container()
    app.dependency_overrides[require_user] = lambda: Identity("user", owner.id, "Owner", owner.phone, "owner")
    url = f"/api/v1/servers/{mine.id}/protection"
    assert (await _post(app, url, {"mode": "locked", "revision": 1, "confirmed": True}))[0] == 409
    status, body = await _post(app, url, {"mode": "locked", "revision": 0, "confirmed": False})
    assert (status, body["code"]) == (409, "POLICY_CHANGED")
    assert (await _post(app, url, {"mode": "normal", "revision": 0, "confirmed": True, "force": True}))[0] == 422
    assert (await _post(app, url, {"mode": "normal", "revision": 0, "confirmed": "yes"}))[0] == 422
    foreign_url = f"/api/v1/servers/{foreign.id}/protection"
    assert (await _post(app, foreign_url, {"mode": "normal", "revision": 0, "confirmed": True}))[0] == 404
    status, body = await _post(app, url, {"mode": "locked", "revision": 0, "confirmed": True})
    assert (status, body["protectionMode"], body["protectionRevision"]) == (200, "locked", 1)
    async with session_maker() as session:
        assert (await session.get(m.Server, foreign.id)).protection_mode == "normal"
