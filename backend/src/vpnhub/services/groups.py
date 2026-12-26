"""Группы, участники, доступы."""

from __future__ import annotations

import builtins
import json
import time
from collections.abc import Collection, Iterable
from dataclasses import dataclass
from typing import Literal

from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.common.serializers import OWNER_MARK, group_to_dict
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.security import format_phone, gen_token, mask_phone, normalize_phone
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.protection import group_changes_allowed, group_server_ids, require_changes, require_group
from vpnhub.services.provisioning import ProvisioningService

CANDIDATES_LIMIT = 50
_ROLES = ("admin", "member")

AccessAction = Literal["delete", "removeMember", "togglePool", "toggleServer", "toggleServerVpn"]


@dataclass(frozen=True)
class AccessChange:
    """Групповая операция, которая может сузить доступ. Общая для выполнения и пробного прогона."""

    action: AccessAction
    member_id: str = ""
    pool_id: str = ""
    server_id: str = ""
    vpn: str = ""


async def bind_invites(tx: UowTransaction, user: m.User) -> bool:
    """Привязать приглашения на телефон пользователя и активировать участников.

    Если группа выдаёт защищённый сервер, привязка откладывается: приглашение остаётся и
    подхватится при следующем входе или при снятии защиты. Регистрацию и вход это не блокирует.
    Возвращает True, если приглашение есть (владелец уже одобрил пользователя).
    """
    invited = False
    for mb in await tx.groups.members_by_phone(normalize_phone(user.phone)):
        invited = True
        group = await tx.groups.get(mb.group_id)
        if group and not await group_changes_allowed(tx, group):
            continue
        mb.user_id = user.id
        mb.status = "active"
    return invited


async def bind_waiting_invites(tx: UowTransaction, owner_id: str) -> None:
    """Подхватить отложенные защитой приглашения уже зарегистрированных пользователей владельца."""
    phones = (
        await tx.session.scalars(
            select(m.GroupMember.phone)
            .join(m.Group, m.Group.id == m.GroupMember.group_id)
            .where(
                m.Group.owner_user_id == owner_id,
                m.GroupMember.status == "invited",
                m.GroupMember.phone.is_not(None),
            )
            .distinct()
        )
    ).all()
    for phone in phones:
        user = await tx.users.by_phone(phone) if phone else None
        if user and user.status == "active":
            await bind_invites(tx, user)


def _already_in_group(g: m.Group, user: m.User) -> bool:
    """Пользователь уже в группе: привязан по user_id или висит приглашением на его телефон."""
    phone = normalize_phone(user.phone)
    return any(mb.user_id == user.id or (phone and mb.phone == phone) for mb in g.members)


class GroupService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings

    def _prov(self) -> ProvisioningService:
        return ProvisioningService(self.uow, self.settings)

    async def _ser(self, tx: UowTransaction, g: m.Group) -> dict:
        pools = await tx.groups.pool_ids(g.id)
        servers = await tx.groups.server_access(g.id)
        return group_to_dict(g, pools, servers)

    async def _owned(self, tx: UowTransaction, owner_id: str, gid: str) -> m.Group:
        g: m.Group | None = await tx.groups.get(gid)
        if not g or g.owner_user_id != owner_id:
            raise NotFound(key="group.not_found")
        return g

    async def list(self, owner_id: str) -> list[dict]:
        async with self.uow.query() as tx:
            return [await self._ser(tx, g) for g in await tx.groups.for_owner(owner_id)]

    async def get(self, owner_id: str, gid: str) -> dict:
        async with self.uow.query() as tx:
            return await self._ser(tx, await self._owned(tx, owner_id, gid))

    async def create(self, owner_id: str, owner_name: str, name: str) -> dict:
        if not name:
            raise BadRequest(key="group.name_required")
        async with self.uow.transaction() as tx:
            g = m.Group(owner_user_id=owner_id, name=name, token=gen_token("grp"))
            tx.groups.add(g)
            await tx.session.flush()
            tx.session.add(
                m.GroupMember(
                    group_id=g.id,
                    user_id=owner_id,
                    display_name=f"{owner_name}{OWNER_MARK}",
                    role="admin",
                    status="active",
                )
            )
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    async def update(self, owner_id: str, gid: str, name: str) -> dict:
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            if name:
                g.name = name
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    async def set_group_limit(self, owner_id: str, gid: str, max_devices: int | None) -> dict:
        """Override лимита устройств для участников группы (None/≤0 — снять, наследовать глобал)."""
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            g.max_devices = max_devices if (max_devices is not None and max_devices > 0) else None
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    async def set_member_limit(self, owner_id: str, gid: str, mid: str, max_devices: int | None) -> dict:
        """Персональный override лимита устройств участника (None/≤0 — снять, наследовать группу/глобал)."""
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            mb = next((x for x in g.members if x.id == mid), None)
            if mb is None:
                raise NotFound(key="group.member_not_found")
            mb.max_devices = max_devices if (max_devices is not None and max_devices > 0) else None
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    async def set_group_bytes(self, owner_id: str, gid: str, max_bytes: int | None) -> dict:
        """Override лимита трафика (байт per user/сервер за период) для участников группы (None/≤0 — снять)."""
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            g.max_bytes = max_bytes if (max_bytes is not None and max_bytes > 0) else None
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    async def set_member_bytes(self, owner_id: str, gid: str, mid: str, max_bytes: int | None) -> dict:
        """Персональный override лимита трафика участника (None/≤0 — снять, наследовать группу/глобал)."""
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            mb = next((x for x in g.members if x.id == mid), None)
            if mb is None:
                raise NotFound(key="group.member_not_found")
            mb.max_bytes = max_bytes if (max_bytes is not None and max_bytes > 0) else None
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    async def delete(self, owner_id: str, gid: str) -> dict:
        return await self._change(owner_id, gid, AccessChange("delete"))

    async def regen_token(self, owner_id: str, gid: str) -> dict:
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            g.token = gen_token("grp")
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    # ---- участники ----

    async def _eligible_users(
        self, tx: UowTransaction, owner_id: str, g: m.Group, *, is_admin: bool
    ) -> builtins.list[m.User]:
        """Кого владелец может добавить в группу из уже зарегистрированных.

        Админ панели видит всех активных пользователей. Обычный владелец группы — только тех,
        с кем уже состоит в общей группе: иначе любой пользователь получил бы справочник всех
        телефонов панели. Уже состоящие в группе (и приглашённые на их телефон) исключаются.
        """
        users = await tx.users.active(None if is_admin else await tx.groups.known_user_ids(owner_id))
        return [u for u in users if not _already_in_group(g, u)]

    async def candidates(self, owner_id: str, gid: str, q: str = "", *, is_admin: bool) -> builtins.list[dict]:
        """Список пользователей для выбора в диалоге «Добавить участника».

        Телефоны админ видит целиком, остальные — маскированными. Поиск: по имени, а у админа
        ещё и по цифрам телефона (по маске искать бессмысленно, а по полному номеру — утечка).
        """
        needle = (q or "").strip().casefold()
        digits = "".join(ch for ch in needle if ch.isdigit())
        async with self.uow.query() as tx:
            g = await self._owned(tx, owner_id, gid)
            users = await self._eligible_users(tx, owner_id, g, is_admin=is_admin)
        if needle:
            users = [
                u
                for u in users
                if needle in u.name.casefold() or (is_admin and digits and digits in normalize_phone(u.phone))
            ]
        users.sort(key=lambda u: (u.name.casefold(), u.phone))
        return [
            {"id": u.id, "name": u.name, "phone": format_phone(u.phone) if is_admin else mask_phone(u.phone)}
            for u in users[:CANDIDATES_LIMIT]
        ]

    async def add_user(self, owner_id: str, gid: str, user_id: str, role: str, *, is_admin: bool) -> dict:
        """Добавить в группу уже зарегистрированного пользователя (выбор из списка кандидатов)."""
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            user: m.User | None = await tx.users.get(user_id)
            if user and _already_in_group(g, user):
                raise BadRequest(key="group.member_already_added")
            # повторная проверка на сервере: id приходит от клиента, добавить можно только кандидата
            if not user or user.id not in {
                u.id for u in await self._eligible_users(tx, owner_id, g, is_admin=is_admin)
            }:
                raise NotFound(key="group.user_not_found")
            tx.session.add(
                m.GroupMember(
                    group_id=g.id,
                    user_id=user.id,
                    display_name=user.name,
                    role=role if role in _ROLES else "member",
                    status="active",
                    phone=normalize_phone(user.phone) or None,
                )
            )
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    async def add_member(self, owner_id: str, gid: str, name: str, role: str, phone: str | None) -> dict:
        if not name:
            raise BadRequest(key="group.member_name_required")
        np = normalize_phone(phone) if phone else None
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            # если телефон уже принадлежит зарегистрированному пользователю — сразу активный участник
            # с доступом; если пользователя ещё нет — «приглашён» (привяжется при регистрации/входе)
            user = await tx.users.by_phone(np) if np else None
            if (user and _already_in_group(g, user)) or (np and any(mb.phone == np for mb in g.members)):
                raise BadRequest(key="group.member_already_added")
            status = "active" if (user or not np) else "invited"
            tx.session.add(
                m.GroupMember(
                    group_id=g.id,
                    user_id=user.id if user else None,
                    display_name=name,
                    role=role or "member",
                    status=status,
                    phone=np,
                )
            )
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    # ---- присоединение по инвайт-ссылке ----

    async def peek_by_token(self, token: str) -> dict:
        """Публичная карточка приглашения (что за группа) — для экрана присоединения."""
        async with self.uow.query() as tx:
            g = await tx.groups.by_token(token)
            if not g:
                raise NotFound(key="group.invite_invalid")
            owner = await tx.users.get(g.owner_user_id)
            return {
                "id": g.id,
                "name": g.name,
                "ownerName": owner.name if owner else "",
                "memberCount": sum(1 for mb in g.members if mb.status == "active"),
            }

    async def join(self, user_id: str, user_name: str, token: str) -> dict:
        async with self.uow.transaction() as tx:
            g = await tx.groups.by_token(token)
            if not g:
                raise NotFound(key="group.invite_invalid")
            await require_group(tx, g)
            existing = next((mb for mb in g.members if mb.user_id == user_id), None)
            if existing:
                existing.status = "active"
            else:
                user = await tx.users.get(user_id)
                np = normalize_phone(user.phone) if user else None
                invited = next((mb for mb in g.members if mb.user_id is None and np and mb.phone == np), None)
                if invited:
                    invited.user_id = user_id
                    invited.status = "active"
                    if not invited.display_name:
                        invited.display_name = user_name
                else:
                    tx.session.add(
                        m.GroupMember(
                            group_id=g.id,
                            user_id=user_id,
                            display_name=user_name,
                            role="member",
                            status="active",
                            phone=np,
                        )
                    )
            await tx.session.flush()
            tx.audit.add_event(
                at=time.time(),
                actor_kind="user",
                actor_id=user_id,
                actor_name=user_name,
                type_=audit_types.GROUP_JOIN,
                target_kind="group",
                target_id=g.id,
                owner_user_id=g.owner_user_id,
                meta_json=json.dumps({"group": g.name}, ensure_ascii=False),
            )
            return {"id": g.id, "name": g.name, "ok": True}

    async def toggle_member_role(self, owner_id: str, gid: str, mid: str) -> dict:
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            mb = await tx.groups.member(mid)
            if not mb or mb.group_id != gid:
                raise NotFound(key="group.member_not_found")
            mb.role = "member" if mb.role == "admin" else "admin"
            await tx.session.flush()
            await tx.session.refresh(g)
            return await self._ser(tx, g)

    async def remove_member(self, owner_id: str, gid: str, mid: str) -> dict:
        return await self._change(owner_id, gid, AccessChange("removeMember", member_id=mid))

    # ---- access ----
    # После сужения доступа reconcile снимает конфиги, к которым юзер потерял доступ.
    # Вызов идемпотентен (при расширении доступа reconcile — no-op), поэтому зовём всегда.
    async def toggle_pool(self, owner_id: str, gid: str, pool_id: str) -> dict:
        return await self._change(owner_id, gid, AccessChange("togglePool", pool_id=pool_id))

    async def toggle_server(self, owner_id: str, gid: str, server_id: str) -> dict:
        return await self._change(owner_id, gid, AccessChange("toggleServer", server_id=server_id))

    async def toggle_server_vpn(self, owner_id: str, gid: str, server_id: str, vtype: str) -> dict:
        return await self._change(owner_id, gid, AccessChange("toggleServerVpn", server_id=server_id, vpn=vtype))

    async def _change(self, owner_id: str, gid: str, change: AccessChange) -> dict:
        """Проверить защиту всех затронутых серверов до записи, применить, затем снять конфиги.

        В ответе `revokeFailed` — отзывы, которые Hub не подтвердил (по серверу и протоколу).
        Сверяются только серверы, доступ к которым меняет операция (как в пробном прогоне).
        """
        async with self.uow.transaction() as tx:
            g = await self._owned(tx, owner_id, gid)
            await require_group(tx, g)
            targets = await self._targets(tx, owner_id, change)
            await require_changes(tx, targets, owner_id)
            scope = await group_server_ids(tx, g) | set(targets)
            granted = change.action == "togglePool" and change.pool_id not in await tx.groups.pool_ids(gid)
            user_ids = await self._apply(tx, g, change)
            await tx.session.flush()
            if change.action == "togglePool":
                pool = await tx.pools.get(change.pool_id)
                note = {"pool": pool.name if pool else "", "granted": granted}
                await audit_group_access(tx, owner_id, g, targets, note)
            elif change.action in ("toggleServer", "toggleServerVpn"):
                vpns = (await tx.groups.server_access(gid)).get(change.server_id, [])
                await audit_group_access(tx, owner_id, g, targets, {"vpns": sorted(vpns)})
            await tx.session.flush()
            result: dict = {"ok": True}
            if change.action != "delete":
                await tx.session.refresh(g)
                result = await self._ser(tx, g)
        failed = (
            await self._prov().reconcile_users(user_ids, owner_id=owner_id, server_ids=scope)
            if user_ids is not None
            else []
        )
        return {**result, "revokeFailed": failed}

    async def _targets(self, tx: UowTransaction, owner_id: str, change: AccessChange) -> builtins.list[str]:
        """Серверы, которые операция добавляет к текущему доступу группы."""
        if change.action == "togglePool":
            pool = await tx.pools.get(change.pool_id)
            if not pool or pool.owner_user_id != owner_id:
                raise NotFound(key="pool.not_found")
            return await tx.pools.server_ids(change.pool_id)
        if change.action in ("toggleServer", "toggleServerVpn"):
            return [change.server_id]
        return []

    async def _apply(self, tx: UowTransaction, g: m.Group, change: AccessChange) -> builtins.list[str] | None:
        """Записать изменение в транзакции. Вернуть пользователей для сверки (None — сверять некого)."""
        members = [mb.user_id for mb in g.members if mb.user_id]
        if change.action == "delete":
            await tx.session.delete(g)
            return members
        if change.action == "removeMember":
            mb = await tx.groups.member(change.member_id)
            if not mb or mb.group_id != g.id:
                return None
            await tx.session.delete(mb)
            return [mb.user_id] if mb.user_id else None
        current = await tx.groups.server_access(g.id)
        if change.action == "togglePool":
            await tx.groups.toggle_pool(g.id, change.pool_id)
        elif change.action == "toggleServer":
            if change.server_id in current:
                await tx.groups.set_server_vpns(g.id, change.server_id, [])
            else:
                srv = await tx.servers.get(change.server_id)
                installed = [v.type for v in srv.vpns if v.installed] if srv else []
                await tx.groups.set_server_vpns(g.id, change.server_id, installed)
        else:
            vpns = set(current.get(change.server_id, []))
            if change.vpn in vpns:
                vpns.discard(change.vpn)
            else:
                vpns.add(change.vpn)
            await tx.groups.set_server_vpns(g.id, change.server_id, builtins.list(vpns))
        return members

    async def preview(self, owner_id: str, gid: str, change: AccessChange) -> dict:
        """Пробный прогон операции: применить в транзакции, посчитать последствия и откатить.

        По каждому серверу: режим защиты, сколько конфигов и участников потеряют доступ, какие
        протоколы затронуты и перезапустится ли Xray. `allowed=false` — защита отклонит операцию
        целиком. Ничего не записывается и не отправляется на серверы.
        """
        async with self.uow.query() as tx:
            try:
                return await self._preview(tx, owner_id, gid, change)
            finally:
                await tx.session.rollback()  # пробный прогон: ни одна запись не сохраняется

    async def _preview(self, tx: UowTransaction, owner_id: str, gid: str, change: AccessChange) -> dict:
        g = await self._owned(tx, owner_id, gid)
        checked = await group_server_ids(tx, g)
        targets = set(await self._targets(tx, owner_id, change))
        owned = select(m.Server.id).where(m.Server.id.in_(targets), m.Server.owner_user_id == owner_id)
        if len((await tx.session.scalars(owned)).all()) != len(targets):
            raise NotFound(key="server.not_found")
        checked.update(targets)
        user_ids = await self._apply(tx, g, change)
        await tx.session.flush()
        plan = await ProvisioningService.revoke_plan(tx, user_ids or [], owner_id=owner_id, server_ids=checked)
        return await access_impact(tx, owner_id, checked, plan)


async def audit_group_access(
    tx: UowTransaction, owner_id: str, g: m.Group, server_ids: Iterable[str], change: dict
) -> None:
    """One event per affected server, so each server's history shows the group access change."""
    owner = await tx.users.get(owner_id)
    admin = bool(owner and await tx.admins.is_admin(owner_id))
    for server_id in server_ids:
        tx.audit.add_event(
            at=time.time(),
            actor_kind="admin" if admin else "user",
            actor_id=owner_id,
            actor_name=owner.name if owner else "",
            type_=audit_types.GROUP_ACCESS,
            target_kind="server",
            target_id=server_id,
            owner_user_id=owner_id,
            meta_json=json.dumps({"group": g.name, "groupId": g.id, **change}, ensure_ascii=False),
        )


async def access_impact(
    tx: UowTransaction, owner_id: str, checked: Collection[str], plan: list[tuple[str, str, str, str, str]]
) -> dict:
    """Preview payload for an access change: per server, who loses access and whether protection refuses it.

    `plan` comes from ProvisioningService.revoke_plan computed after the change was applied and flushed.
    """
    servers = (
        await tx.session.scalars(select(m.Server).where(m.Server.id.in_(checked), m.Server.owner_user_id == owner_id))
    ).all()
    rows = []
    for s in sorted(servers, key=lambda x: (x.name, x.id)):
        drops = [(uid, proto) for _cfg, uid, sid, proto, _cid in plan if sid == s.id]
        protocols = sorted({proto for _uid, proto in drops})
        normal = s.protection_mode == "normal"
        rows.append(
            {
                "serverId": s.id,
                "name": s.name,
                "protectionMode": s.protection_mode,
                "blocked": not normal and s.id in checked,
                "configs": len(drops),
                "members": len({uid for uid, _proto in drops}),
                "protocols": protocols,
                "xrayRestart": normal and any(_is_xray(proto) for proto in protocols),
            }
        )
    return {
        "allowed": not any(r["blocked"] for r in rows),
        "configs": sum(r["configs"] for r in rows),
        "xrayRestart": any(r["xrayRestart"] for r in rows),
        "servers": rows,
    }


def _is_xray(proto_label: str) -> bool:
    spec = pc.spec_by_label(proto_label)
    return spec is not None and spec.kind == "xray"
