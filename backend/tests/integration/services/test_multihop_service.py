"""Интеграционный тест ChainService: мультихоп-цепочка entry → exit (Xray outbound chaining).

SSH-шаги (add_client на exit, set_chain на entry, revoke/clear при удалении) подменяются фейками:
проверяем оркестрацию сервиса (владение/online/installed, заведение клиента exit, запись ChainLink,
откат при сбое, каскад удаления), а не эмуляцию сервера.
"""

from __future__ import annotations

import asyncio
import json
from unittest.mock import AsyncMock

import pytest

from tests.factories.orm import make_server, make_server_protocol, make_user, seed
from vpnhub.core.errors import BadRequest
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ServerMaterial
from vpnhub.infra.security import encrypt_secret
from vpnhub.services.multihop import ChainService
from vpnhub.services.provisioning import ProvisioningService
from vpnhub.services.servers import ServerService

pytestmark = pytest.mark.integration

XRAY = "xray"


async def _make_xray_server(session, *, settings, owner_id, name, ip, status="online", installed=True, running=True):
    server = await make_server(session, owner_id=owner_id, name=name, ip=ip, status=status)
    material = ServerMaterial(xray_public_key="PBK", short_id="deadbeef", bootstrap_uuid="boot", site="ex.example.com")
    await make_server_protocol(
        session,
        server_id=server.id,
        proto=XRAY,
        container="amnezia-xray",
        state="installed" if installed else "absent",
        installed=installed,
        running=running,
        material_encrypted=encrypt_secret(settings.secret_key, json.dumps(material.as_dict())),
    )
    return server


async def _make_xhttp_server(session, *, settings, owner_id, name, ip):
    server = await make_server(session, owner_id=owner_id, name=name, ip=ip, status="online")
    material = ServerMaterial(
        xray_public_key="PBK", short_id="deadbeef", bootstrap_uuid="boot", site="ex.example.com", xhttp_path="/xh"
    )
    await make_server_protocol(
        session,
        server_id=server.id,
        proto="xray_xhttp",
        container="amnezia-xray-xhttp",
        state="installed",
        installed=True,
        running=True,
        material_encrypted=encrypt_secret(settings.secret_key, json.dumps(material.as_dict())),
    )
    return server


def _patch_fakes(monkeypatch, captured: dict, *, set_chain_raises=False):
    import vpnhub.services.multihop as mh

    async def _add_client(self, server, sp, name):
        captured["add_client"] = {"server_id": server.id, "name": name}
        return ClientMaterial(client_id="exit-uuid-123")

    async def _set_chain(
        self, entry, entry_sp, *, exit_host, exit_port, exit_material, exit_uuid, exit_network="tcp", exit_path=""
    ):
        captured["set_chain"] = {
            "entry_id": entry.id,
            "entry_proto": entry_sp.proto,
            "exit_host": exit_host,
            "exit_port": exit_port,
            "exit_uuid": exit_uuid,
            "exit_network": exit_network,
            "exit_path": exit_path,
        }
        if set_chain_raises:
            raise RuntimeError("boom")

    async def _revoke(self, server, sp, client_id):
        captured.setdefault("revoke", []).append({"server_id": server.id, "proto": sp.proto, "client_id": client_id})

    async def _clear(self, entry, entry_sp):
        captured["clear"] = {"entry_id": entry.id}

    async def _client_ids(self, server, sp):
        # chain-клиент живёт на том exit-контейнере, куда его завёл add_client
        return {"exit-uuid-123"}

    monkeypatch.setattr(mh.ProvisioningService, "add_client", _add_client)
    monkeypatch.setattr(mh.ProvisioningService, "set_chain", _set_chain)
    monkeypatch.setattr(mh.ProvisioningService, "revoke_client", _revoke)
    monkeypatch.setattr(mh.ProvisioningService, "clear_chain", _clear)
    monkeypatch.setattr(mh.ProvisioningService, "client_ids", _client_ids)


async def test__create__links_entry_to_exit(uow, settings, session_maker, monkeypatch):
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79003330001")
        entry = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="RU", ip="203.0.113.1")
        exit_srv = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="NL", ip="203.0.113.2")

    captured: dict = {}
    _patch_fakes(monkeypatch, captured)

    svc = ChainService(uow, settings)
    out = await svc.create(owner.id, entry.id, exit_srv.id)

    assert out["state"] == "linked"
    assert out["exitServerId"] == exit_srv.id
    assert out["exitServerName"] == "NL"
    # клиент заведён на exit, а его uuid прописан в outbound entry
    assert captured["add_client"]["server_id"] == exit_srv.id
    assert captured["set_chain"]["entry_id"] == entry.id
    assert captured["set_chain"]["exit_host"] == "203.0.113.2"
    assert captured["set_chain"]["exit_uuid"] == "exit-uuid-123"

    async with uow.query() as tx:
        rows = (await tx.session.execute(m.ChainLink.__table__.select())).fetchall()
    assert len(rows) == 1

    listed = await svc.list_for_entry(owner.id, entry.id)
    assert len(listed) == 1 and listed[0]["exitServerName"] == "NL"


async def test__create__same_server__bad_request(uow, settings, session_maker, monkeypatch):
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79003330002")
        entry = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="RU", ip="203.0.113.3")
    _patch_fakes(monkeypatch, {})
    svc = ChainService(uow, settings)
    with pytest.raises(BadRequest):
        await svc.create(owner.id, entry.id, entry.id)


async def test__create__offline_exit__bad_request(uow, settings, session_maker, monkeypatch):
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79003330003")
        entry = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="RU", ip="203.0.113.4")
        exit_srv = await _make_xray_server(
            s, settings=settings, owner_id=owner.id, name="NL", ip="203.0.113.5", status="offline"
        )
    _patch_fakes(monkeypatch, {})
    svc = ChainService(uow, settings)
    with pytest.raises(BadRequest):
        await svc.create(owner.id, entry.id, exit_srv.id)


async def test__create__exit_xray_absent__bad_request(uow, settings, session_maker, monkeypatch):
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79003330004")
        entry = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="RU", ip="203.0.113.6")
        exit_srv = await _make_xray_server(
            s, settings=settings, owner_id=owner.id, name="NL", ip="203.0.113.7", installed=False, running=False
        )
    _patch_fakes(monkeypatch, {})
    svc = ChainService(uow, settings)
    with pytest.raises(BadRequest):
        await svc.create(owner.id, entry.id, exit_srv.id)


async def test__create__entry_set_chain_fails__rolls_back_exit_client(uow, settings, session_maker, monkeypatch):
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79003330005")
        entry = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="RU", ip="203.0.113.8")
        exit_srv = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="NL", ip="203.0.113.9")

    captured: dict = {}
    _patch_fakes(monkeypatch, captured, set_chain_raises=True)
    svc = ChainService(uow, settings)
    with pytest.raises(BadRequest):
        await svc.create(owner.id, entry.id, exit_srv.id)

    # клиент exit откачен, связка не создана
    assert captured["revoke"][0]["client_id"] == "exit-uuid-123"
    async with uow.query() as tx:
        rows = (await tx.session.execute(m.ChainLink.__table__.select())).fetchall()
    assert rows == []


async def test__delete__clears_entry_and_revokes_exit(uow, settings, session_maker, monkeypatch):
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79003330006")
        entry = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="RU", ip="203.0.113.10")
        exit_srv = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="NL", ip="203.0.113.11")

    captured: dict = {}
    _patch_fakes(monkeypatch, captured)
    svc = ChainService(uow, settings)
    link = await svc.create(owner.id, entry.id, exit_srv.id)

    await svc.delete(owner.id, entry.id, link["id"])

    assert captured["clear"]["entry_id"] == entry.id
    assert any(r["client_id"] == "exit-uuid-123" for r in captured["revoke"])
    async with uow.query() as tx:
        rows = (await tx.session.execute(m.ChainLink.__table__.select())).fetchall()
    assert rows == []


async def test__create__xhttp_exit__outbound_uses_xhttp_transport(uow, settings, session_maker, monkeypatch):
    # выход через xray_xhttp → outbound entry строится по XHTTP-транспорту (network=xhttp + path)
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79003330007")
        entry = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="RU", ip="203.0.113.20")
        exit_srv = await _make_xhttp_server(s, settings=settings, owner_id=owner.id, name="NL", ip="203.0.113.21")
    captured: dict = {}
    _patch_fakes(monkeypatch, captured)
    svc = ChainService(uow, settings)
    out = await svc.create(owner.id, entry.id, exit_srv.id, exit_proto="xray_xhttp")

    assert out["state"] == "linked"
    assert captured["set_chain"]["entry_proto"] == "xray"
    assert captured["set_chain"]["exit_network"] == "xhttp"
    assert captured["set_chain"]["exit_path"] == "/xh"


async def test__create__xhttp_entry_to_tcp_exit__outbound_stays_tcp(uow, settings, session_maker, monkeypatch):
    # вход xray_xhttp, выход обычный xray(tcp) → outbound entry должен быть tcp (по EXIT, не по entry)
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79003330008")
        entry = await _make_xhttp_server(s, settings=settings, owner_id=owner.id, name="RU", ip="203.0.113.22")
        exit_srv = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="NL", ip="203.0.113.23")
    captured: dict = {}
    _patch_fakes(monkeypatch, captured)
    svc = ChainService(uow, settings)
    out = await svc.create(owner.id, entry.id, exit_srv.id, entry_proto="xray_xhttp")

    assert out["proto"] == "xray_xhttp"
    assert captured["set_chain"]["entry_proto"] == "xray_xhttp"
    assert captured["set_chain"]["exit_network"] == "tcp"


async def _endpoints(session_maker, settings) -> tuple[str, str]:
    async with seed(session_maker) as s:
        entry = await _make_xray_server(s, settings=settings, owner_id="owner", name="A", ip="192.0.2.1")
        exit_srv = await _make_xray_server(s, settings=settings, owner_id="owner", name="B", ip="192.0.2.2")
    return entry.id, exit_srv.id


@pytest.mark.parametrize("protected_entry", [True, False])
async def test_protected_peer_cannot_lose_link_by_cascade(
    uow, settings, session_maker, monkeypatch, protected_entry
) -> None:
    a, b = await _endpoints(session_maker, settings)
    _patch_fakes(monkeypatch, {})
    chains = ChainService(uow, settings)
    servers = ServerService(uow, settings)
    link = await chains.create("owner", a, b)
    target, protected = (b, a) if protected_entry else (a, b)
    await servers.change_protection("owner", protected, "isolated", 0, True)
    ssh = AsyncMock()
    monkeypatch.setattr("asyncssh.connect", ssh)
    for operation in [
        lambda: servers.delete("owner", target),
        lambda: servers.migrate("owner", target, {"ip": "192.0.2.4"}),
        lambda: servers.update("owner", target, {"ip": "192.0.2.4"}),
        lambda: servers.vpn_op("owner", target, "amnezia", "remove"),
        lambda: servers.vpn_op("owner", target, "amnezia", "install"),
        lambda: servers.remove_protocol("owner", target, "xray"),
        lambda: servers.update_protocol("owner", target, "xray"),
        lambda: servers.set_reality("owner", target, "xray", rotate_short_id=True),
    ]:
        with pytest.raises(BadRequest) as error:
            await operation()
        assert error.value.key == "multihop.detach_first"
    ssh.assert_not_called()
    assert await chains.list_for_entry("owner", a) == [link]


@pytest.mark.parametrize("failure", ["clear_chain", "client_ids", "revoke_client"])
async def test_partial_removal_retains_reference_and_retries_only_pending_step(
    uow, settings, session_maker, monkeypatch, failure
) -> None:
    a, b = await _endpoints(session_maker, settings)
    captured: dict = {}
    _patch_fakes(monkeypatch, captured)
    svc = ChainService(uow, settings)
    link = await svc.create("owner", a, b)
    code = "entry_unconfirmed" if failure == "clear_chain" else "exit_unconfirmed"
    with monkeypatch.context() as patch:
        patch.setattr(ProvisioningService, failure, AsyncMock(side_effect=RuntimeError("fixture-sensitive")))
        with pytest.raises(BadRequest) as error:
            await svc.delete("owner", a, link["id"])
        assert error.value.key == "multihop." + code
        assert "fixture-sensitive" not in str(error.value)
    assert "revoke" not in captured
    [pending] = await svc.list_for_entry("owner", a)
    assert pending["state"] == "error" and pending["error"] == code
    captured.clear()
    assert await svc.delete("owner", a, link["id"]) == {"ok": True}
    assert ("clear" in captured) is (failure == "clear_chain")
    assert captured["revoke"][0]["client_id"] == "exit-uuid-123"
    assert await svc.list_for_entry("owner", a) == []


async def test_failed_setup_and_rollback_preserve_recovery_record(uow, settings, session_maker, monkeypatch) -> None:
    a, b = await _endpoints(session_maker, settings)
    _patch_fakes(monkeypatch, {}, set_chain_raises=True)
    svc = ChainService(uow, settings)
    monkeypatch.setattr(ProvisioningService, "revoke_client", AsyncMock(side_effect=RuntimeError()))
    with pytest.raises(BadRequest):
        await svc.create("owner", a, b)
    [pending] = await svc.list_for_entry("owner", a)
    assert pending["error"] == "entry_unconfirmed"


async def test_delete_waits_for_in_flight_create(uow, settings, session_maker, monkeypatch) -> None:
    a, b = await _endpoints(session_maker, settings)
    _patch_fakes(monkeypatch, {})
    svc = ChainService(uow, settings)
    started, release = asyncio.Event(), asyncio.Event()

    async def delayed(*args, **kwargs) -> None:
        started.set()
        await release.wait()

    monkeypatch.setattr(ProvisioningService, "set_chain", delayed)
    remove = AsyncMock()
    monkeypatch.setattr(ProvisioningService, "remove_vendor", remove)
    async with asyncio.timeout(10):
        setup = asyncio.create_task(svc.create("owner", a, b))
        await started.wait()
        deletion = asyncio.create_task(ServerService(uow, settings).delete("owner", b))
        await asyncio.sleep(0)
        release.set()
        await setup
        with pytest.raises(BadRequest) as error:
            await deletion
        assert error.value.key == "multihop.detach_first"
    remove.assert_not_called()


async def test_cancel_during_setup_retains_exit_reference(uow, settings, session_maker, monkeypatch) -> None:
    a, b = await _endpoints(session_maker, settings)
    _patch_fakes(monkeypatch, {})
    svc = ChainService(uow, settings)
    monkeypatch.setattr(ProvisioningService, "set_chain", AsyncMock(side_effect=asyncio.CancelledError()))
    with pytest.raises(asyncio.CancelledError):
        await svc.create("owner", a, b)
    [pending] = await svc.list_for_entry("owner", a)
    assert pending["error"] == "entry_unconfirmed"
    assert await svc.delete("owner", a, pending["id"]) == {"ok": True}
