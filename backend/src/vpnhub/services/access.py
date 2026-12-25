"""Расчёт эффективного доступа пользователя (пулы ∪ точечные серверы)."""

from __future__ import annotations

from sqlalchemy import select

from vpnhub.infra.db.orm import models as m
from vpnhub.infra.uow import UowTransaction


async def effective_access(tx: UowTransaction, user_id: str) -> tuple[dict[str, set[str]], dict[str, str]]:
    """Возвращает (server_id → доступные vpn-типы, server_id → имя группы-источника)."""
    access: dict[str, set[str]] = {}
    from_group: dict[str, str] = {}
    groups = await tx.groups.groups_for_user(user_id)
    for g in groups:
        # серверы из пулов группы → все установленные VPN
        for pid in await tx.groups.pool_ids(g.id):
            for sid in await tx.pools.server_ids(pid):
                srv = await tx.servers.get(sid)
                if not srv or srv.owner_user_id != g.owner_user_id:
                    continue
                installed = {v.type for v in srv.vpns if v.installed}
                access.setdefault(sid, set()).update(installed)
                from_group.setdefault(sid, g.name)
        # точечный доступ
        for sid, vtypes in (await tx.groups.server_access(g.id)).items():
            srv = await tx.servers.get(sid)
            if not srv or srv.owner_user_id != g.owner_user_id:
                continue
            installed = {v.type for v in srv.vpns if v.installed}
            access.setdefault(sid, set()).update(set(vtypes) & installed)
            from_group.setdefault(sid, g.name)
    # убрать пустые
    return {k: v for k, v in access.items() if v}, from_group


async def server_people(tx: UowTransaction, server: m.Server) -> set[str]:
    """Active people the server is open to, whatever is installed on it: its owner and the groups that reach it."""
    direct = select(m.GroupServerAccess.group_id).where(m.GroupServerAccess.server_id == server.id)
    pooled = (
        select(m.GroupPoolAccess.group_id)
        .join(m.PoolServer, m.PoolServer.pool_id == m.GroupPoolAccess.pool_id)
        .where(m.PoolServer.server_id == server.id)
    )
    members = (
        select(m.GroupMember.user_id)
        .join(m.Group, m.Group.id == m.GroupMember.group_id)
        .where(
            m.Group.owner_user_id == server.owner_user_id,
            m.GroupMember.status == "active",
            m.Group.id.in_(direct.union(pooled)),
        )
    )
    people = select(m.User.id).where(
        m.User.status == "active", (m.User.id == server.owner_user_id) | m.User.id.in_(members)
    )
    return set((await tx.session.scalars(people)).all())
