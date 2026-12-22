"""Интеграционные тесты PoolService (без провижининга)."""

from __future__ import annotations

import json
from contextlib import nullcontext
from dataclasses import dataclass

import pytest
from sqlalchemy import select

import vpnhub.services.provisioning as prov_mod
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
from vpnhub.core.errors import BadRequest, DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.security import encrypt_secret
from vpnhub.services.pools import PoolChange, PoolService

pytestmark = pytest.mark.integration


async def test__list__only_owner_pools__excludes_foreign(uow, settings, session_maker):
    """list возвращает только пулы владельца, чужие пулы отфильтрованы."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110001")
        stranger = await make_user(s, phone="+79001110002")
        await make_pool(s, owner_id=owner.id, name="Мой пул")
        await make_pool(s, owner_id=stranger.id, name="Чужой пул")
    svc = PoolService(uow, settings)
    # Act
    pools = await svc.list(owner.id)
    # Assert
    assert [p["name"] for p in pools] == ["Мой пул"]


async def test__list__pool_with_servers__returns_server_ids(uow, settings, session_maker):
    """list отдаёт форму pool_to_dict (id/name/serverIds) с составом серверов пула."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110010")
        srv_a = await make_server(s, owner_id=owner.id, name="A", ip="203.0.113.1")
        srv_b = await make_server(s, owner_id=owner.id, name="B", ip="203.0.113.2")
        pool = await make_pool(s, owner_id=owner.id, name="Пул с серверами", server_ids=(srv_a.id, srv_b.id))
    svc = PoolService(uow, settings)
    # Act
    pools = await svc.list(owner.id)
    # Assert
    assert len(pools) == 1
    dto = pools[0]
    assert dto["id"] == pool.id
    assert dto["name"] == "Пул с серверами"
    assert sorted(dto["serverIds"]) == sorted([srv_a.id, srv_b.id])


async def test__list__no_pools__returns_empty_list(uow, settings, session_maker):
    """У владельца без пулов list возвращает пустой список."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110020")
    svc = PoolService(uow, settings)
    # Act
    pools = await svc.list(owner.id)
    # Assert
    assert pools == []


@pytest.mark.parametrize("bad_name", ["", None])
async def test__create__empty_name__raises_badrequest(uow, settings, session_maker, bad_name):
    """Пустое/отсутствующее название пула → BadRequest, пул не создаётся."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110030")
    svc = PoolService(uow, settings)
    # Act / Assert
    with pytest.raises(BadRequest) as exc:
        await svc.create(owner.id, bad_name, [])
    assert exc.value.http_status == 400
    assert await svc.list(owner.id) == []


async def test__create__with_servers__returns_dict_with_server_ids(uow, settings, session_maker):
    """create с непустым именем и серверами → dict формы pool_to_dict с serverIds."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110040")
        srv_a = await make_server(s, owner_id=owner.id, name="A", ip="203.0.113.11")
        srv_b = await make_server(s, owner_id=owner.id, name="B", ip="203.0.113.12")
    svc = PoolService(uow, settings)
    # Act
    dto = await svc.create(owner.id, "Новый пул", [srv_a.id, srv_b.id])
    # Assert
    assert set(dto.keys()) == {"id", "name", "serverIds"}
    assert dto["name"] == "Новый пул"
    assert dto["serverIds"] == [srv_a.id, srv_b.id]


async def test__create__persists_pool_and_servers(uow, settings, session_maker):
    """Созданный пул реально сохраняется вместе с составом серверов (виден в list)."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110050")
        srv = await make_server(s, owner_id=owner.id, name="A", ip="203.0.113.13")
    svc = PoolService(uow, settings)
    # Act
    created = await svc.create(owner.id, "Пул", [srv.id])
    # Assert
    pools = await svc.list(owner.id)
    assert len(pools) == 1
    assert pools[0]["id"] == created["id"]
    assert pools[0]["serverIds"] == [srv.id]


async def test__create__without_servers__has_empty_server_ids(uow, settings, session_maker):
    """create без серверов создаёт пул с пустым составом serverIds."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110060")
    svc = PoolService(uow, settings)
    # Act
    dto = await svc.create(owner.id, "Пустой пул", [])
    # Assert
    assert dto["serverIds"] == []
    assert (await svc.list(owner.id))[0]["serverIds"] == []


async def test__update__foreign_pool__raises_notfound(uow, settings, session_maker):
    """Обновление чужого пула → NotFound, имя не меняется."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110070")
        stranger = await make_user(s, phone="+79001110071")
        pool = await make_pool(s, owner_id=stranger.id, name="Чужой пул")
    svc = PoolService(uow, settings)
    # Act / Assert
    with pytest.raises(NotFound) as exc:
        await svc.update(owner.id, pool.id, "Взлом", [])
    assert exc.value.http_status == 404
    assert (await svc.list(stranger.id))[0]["name"] == "Чужой пул"


async def test__update__missing_pool__raises_notfound(uow, settings, session_maker):
    """Обновление несуществующего пула → NotFound."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110080")
    svc = PoolService(uow, settings)
    # Act / Assert
    with pytest.raises(NotFound):
        await svc.update(owner.id, "no-such-id", "Имя", [])


async def test__update__changes_name_and_servers(uow, settings, session_maker):
    """update меняет имя пула и полностью заменяет состав серверов."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110090")
        srv_old = await make_server(s, owner_id=owner.id, name="old", ip="203.0.113.21")
        srv_new = await make_server(s, owner_id=owner.id, name="new", ip="203.0.113.22")
        pool = await make_pool(s, owner_id=owner.id, name="Старое имя", server_ids=(srv_old.id,))
    svc = PoolService(uow, settings)
    # Act
    dto = await svc.update(owner.id, pool.id, "Новое имя", [srv_new.id])
    # Assert
    assert dto["name"] == "Новое имя"
    assert dto["serverIds"] == [srv_new.id]
    persisted = (await svc.list(owner.id))[0]
    assert persisted["name"] == "Новое имя"
    assert persisted["serverIds"] == [srv_new.id]


async def test__update__empty_name__keeps_previous_name(uow, settings, session_maker):
    """Пустое имя при update не затирает старое имя, но состав серверов обновляется."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110100")
        srv = await make_server(s, owner_id=owner.id, name="srv", ip="203.0.113.31")
        pool = await make_pool(s, owner_id=owner.id, name="Исходное имя")
    svc = PoolService(uow, settings)
    # Act
    dto = await svc.update(owner.id, pool.id, "", [srv.id])
    # Assert
    assert dto["name"] == "Исходное имя"
    assert dto["serverIds"] == [srv.id]


async def test__delete__foreign_pool__raises_notfound(uow, settings, session_maker):
    """Удаление чужого пула → NotFound, пул остаётся у владельца."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110110")
        stranger = await make_user(s, phone="+79001110111")
        pool = await make_pool(s, owner_id=stranger.id, name="Чужой пул")
    svc = PoolService(uow, settings)
    # Act / Assert
    with pytest.raises(NotFound) as exc:
        await svc.delete(owner.id, pool.id)
    assert exc.value.http_status == 404
    assert len(await svc.list(stranger.id)) == 1


async def test__delete__own_pool__removes_it(uow, settings, session_maker):
    """Удаление собственного пула убирает его из выборки владельца."""
    # Arrange
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110120")
        pool = await make_pool(s, owner_id=owner.id, name="На удаление")
    svc = PoolService(uow, settings)
    # Act
    result = await svc.delete(owner.id, pool.id)
    # Assert
    assert result == {"ok": True, "revokeFailed": []}
    assert await svc.list(owner.id) == []


# ---- a change of the pool takes away the configs it gave access to ----


@pytest.fixture
def node(monkeypatch: pytest.MonkeyPatch) -> list[str]:
    """Fake SSH: collects revoked client ids; a client named "stuck" cannot be revoked."""
    revoked: list[str] = []

    async def revoke(self, ssh, client_id) -> None:
        if client_id == "stuck":
            raise ProvisioningError("awg_apply", "simulated failure")
        revoked.append(client_id)

    monkeypatch.setattr(prov_mod, "SshClient", lambda creds: nullcontext())
    monkeypatch.setattr(prov_mod.AwgProvisioner, "revoke_client", revoke)
    return revoked


@dataclass
class _Shared:
    owner: str
    member: str
    pool: str
    group: str
    a: str
    b: str


async def _shared(session_maker, settings, *, clients: tuple[str, str] = ("key-a", "key-b")) -> _Shared:
    """Pool of servers a and b granted to a group; its member has one config on each server."""
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79001110200")
        member = await make_user(s, phone="+79001110201")
        servers = [
            await make_server(s, owner_id=owner.id, name=name, ip=f"203.0.113.{40 + i}", installed_vpns=("amnezia",))
            for i, name in enumerate("ab")
        ]
        pool = await make_pool(s, owner_id=owner.id, server_ids=tuple(srv.id for srv in servers))
        group = await make_group(s, owner_id=owner.id, token="grp-pool")
        await add_member(s, group_id=group.id, user_id=member.id)
        await grant_group_pool(s, group_id=group.id, pool_id=pool.id)
        device = await make_device(s, user_id=member.id)
        for srv, client in zip(servers, clients, strict=True):
            await make_server_protocol(
                s,
                server_id=srv.id,
                proto="awg",
                installed=True,
                running=True,
                state="installed",
                material_encrypted=encrypt_secret(settings.secret_key, "{}"),
            )
            await make_device_config(
                s, device_id=device.id, server_id=srv.id, vpn_type="amnezia", proto="AmneziaWG", client_id=client
            )
        return _Shared(owner.id, member.id, pool.id, group.id, servers[0].id, servers[1].id)


async def _clients(session_maker) -> set[str | None]:
    async with session_maker() as s:
        return set((await s.scalars(select(m.DeviceConfig.client_id))).all())


async def test__update__removed_server__revokes_configs_and_records_it(uow, settings, session_maker, node):
    """Сервер убран из пула: конфиг участника снят с узла и удалён, на оставшемся сервере не тронут."""
    x = await _shared(session_maker, settings)
    result = await PoolService(uow, settings).update(x.owner, x.pool, "", [x.a])
    assert (result["serverIds"], result["revokeFailed"]) == ([x.a], [])
    assert node == ["key-b"]
    assert await _clients(session_maker) == {"key-a"}
    async with session_maker() as s:
        events = (await s.scalars(select(m.AuditEvent).where(m.AuditEvent.target_id == x.b))).all()
    assert len(events) == 1
    meta = json.loads(events[0].meta_json)
    assert (meta["pool"], meta["granted"]) == ("Пул", False)


async def test__delete__revokes_everything_the_pool_gave(uow, settings, session_maker, node):
    x = await _shared(session_maker, settings)
    result = await PoolService(uow, settings).delete(x.owner, x.pool)
    assert result == {"ok": True, "revokeFailed": []}
    assert sorted(node) == ["key-a", "key-b"]
    assert await _clients(session_maker) == set()
    async with session_maker() as s:
        assert not (await s.scalars(select(m.GroupPoolAccess))).all()
        assert not (await s.scalars(select(m.PoolServer))).all()


@pytest.mark.parametrize("other", ["pool", "group", "direct"])
async def test__delete__access_from_elsewhere__keeps_the_config(uow, settings, session_maker, node, other):
    """Конфиг остаётся, если сервер доступен через другой пул, другую группу или напрямую."""
    x = await _shared(session_maker, settings)
    async with seed(session_maker) as s:
        if other == "pool":
            second = await make_pool(s, owner_id=x.owner, name="Второй", server_ids=(x.a,))
            await grant_group_pool(s, group_id=x.group, pool_id=second.id)
        elif other == "group":
            group = await make_group(s, owner_id=x.owner, name="Вторая", token="grp-second")
            await add_member(s, group_id=group.id, user_id=x.member)
            await grant_group_server(s, group_id=group.id, server_id=x.a, vpn_type="amnezia")
        else:
            await grant_group_server(s, group_id=x.group, server_id=x.a, vpn_type="amnezia")
    await PoolService(uow, settings).delete(x.owner, x.pool)
    assert node == ["key-b"]
    assert await _clients(session_maker) == {"key-a"}


async def test__update__rename_or_growth__does_not_touch_servers(uow, settings, session_maker, node):
    """Переименование без состава и расширение пула ничего не отзывают."""
    x = await _shared(session_maker, settings)
    svc = PoolService(uow, settings)
    renamed = await svc.update(x.owner, x.pool, "Новое имя", None)
    assert (renamed["name"], sorted(renamed["serverIds"])) == ("Новое имя", sorted([x.a, x.b]))
    async with seed(session_maker) as s:
        extra = await make_server(s, owner_id=x.owner, name="c", ip="203.0.113.50")
    grown = await svc.update(x.owner, x.pool, "", [x.a, x.b, extra.id, extra.id])  # повтор id не ломает запись
    assert grown["serverIds"] == [x.a, x.b, extra.id]
    assert node == []
    assert await _clients(session_maker) == {"key-a", "key-b"}


async def test__update__unconfirmed_revoke__is_reported_and_kept(uow, settings, session_maker, node):
    x = await _shared(session_maker, settings, clients=("key-a", "stuck"))
    result = await PoolService(uow, settings).update(x.owner, x.pool, "", [x.a])
    assert result["revokeFailed"] == [
        {"serverId": x.b, "serverName": "b", "proto": "AmneziaWG", "configs": 1, "reason": "unconfirmed"}
    ]
    assert await _clients(session_maker) == {"key-a", "stuck"}  # повторит следующая сверка


async def test__preview__counts_impact_and_writes_nothing(uow, settings, session_maker, node):
    x = await _shared(session_maker, settings)
    svc = PoolService(uow, settings)
    shrink = await svc.preview(x.owner, x.pool, PoolChange("update", server_ids=(x.a,)))
    assert (shrink["allowed"], shrink["configs"]) == (True, 1)
    assert [(r["name"], r["configs"]) for r in shrink["servers"] if r["configs"]] == [("b", 1)]
    drop = await svc.preview(x.owner, x.pool, PoolChange("delete"))
    assert drop["configs"] == 2
    assert node == []
    assert await _clients(session_maker) == {"key-a", "key-b"}
    assert sorted((await svc.list(x.owner))[0]["serverIds"]) == sorted([x.a, x.b])
    async with session_maker() as s:
        assert not (await s.scalars(select(m.AuditEvent))).all()
        stranger = await make_user(s, phone="+79001110209")
        foreign = await make_server(s, owner_id=stranger.id, name="foreign", ip="203.0.113.60")
        await s.commit()
    with pytest.raises(NotFound):
        await svc.preview(stranger.id, x.pool, PoolChange("delete"))
    with pytest.raises(NotFound):
        await svc.preview(x.owner, x.pool, PoolChange("update", server_ids=(foreign.id,)))


async def test__protected_server__blocks_the_change_and_preview_says_so(uow, settings, session_maker, node):
    x = await _shared(session_maker, settings)
    async with seed(session_maker) as s:
        (await s.get(m.Server, x.b)).protection_mode = "maintenance"
    svc = PoolService(uow, settings)
    preview = await svc.preview(x.owner, x.pool, PoolChange("delete"))
    assert preview["allowed"] is False
    assert [r["name"] for r in preview["servers"] if r["blocked"]] == ["b"]
    with pytest.raises(DomainError):
        await svc.delete(x.owner, x.pool)
    assert node == []
    assert len(await svc.list(x.owner)) == 1
