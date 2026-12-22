"""Пулы серверов."""

from __future__ import annotations

import builtins
from dataclasses import dataclass
from typing import Literal

from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.common.serializers import pool_to_dict
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.groups import access_impact, audit_group_access
from vpnhub.services.protection import require_changes
from vpnhub.services.provisioning import ProvisioningService

PoolAction = Literal["update", "delete"]


@dataclass(frozen=True)
class PoolChange:
    """Операция с пулом. Общая для выполнения и пробного прогона.

    `server_ids=None` — состав не меняется (переименование).
    """

    action: PoolAction
    name: str = ""
    server_ids: tuple[str, ...] | None = None


@dataclass(frozen=True)
class _Applied:
    before: builtins.list[str]
    after: builtins.list[str]
    user_ids: builtins.list[str]  # участники групп, которым выдан пул

    @property
    def removed(self) -> builtins.list[str]:
        return [sid for sid in self.before if sid not in self.after]


class PoolService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings

    async def list(self, owner_id: str) -> list[dict]:
        async with self.uow.query() as tx:
            out = []
            for p in await tx.pools.for_owner(owner_id):
                out.append(pool_to_dict(p, await tx.pools.server_ids(p.id)))
            return out

    async def create(self, owner_id: str, name: str, server_ids: builtins.list[str]) -> dict:
        if not name:
            raise BadRequest(key="pool.name_required")
        async with self.uow.transaction() as tx:
            await require_changes(tx, server_ids or [], owner_id)
            p = m.Pool(owner_user_id=owner_id, name=name)
            tx.pools.add(p)
            await tx.session.flush()
            await tx.pools.set_servers(p.id, server_ids or [])
            return pool_to_dict(p, server_ids or [])

    async def update(self, owner_id: str, pid: str, name: str, server_ids: builtins.list[str] | None) -> dict:
        """Переименовать пул и заменить состав (`None` — состав не трогать).

        В ответе `revokeFailed` — отзывы, которые Hub не подтвердил (как у групповых операций).
        """
        change = PoolChange("update", name, None if server_ids is None else tuple(server_ids))
        return await self._change(owner_id, pid, change)

    async def delete(self, owner_id: str, pid: str) -> dict:
        return await self._change(owner_id, pid, PoolChange("delete"))

    async def _change(self, owner_id: str, pid: str, change: PoolChange) -> dict:
        """Проверить защиту, записать изменение, затем снять конфиги, доступ к которым давал пул.

        Конфиг остаётся, если сервер доступен участнику иначе: через другой пул, группу или напрямую.
        """
        async with self.uow.transaction() as tx:
            p = await self._owned(tx, owner_id, pid)
            before = await tx.pools.server_ids(pid)
            await require_changes(tx, [*before, *(change.server_ids or ())], owner_id)
            applied = await self._apply(tx, p, change, before)
            await tx.session.flush()
            result = {"ok": True} if change.action == "delete" else pool_to_dict(p, applied.after)
        failed = (
            await ProvisioningService(self.uow, self.settings).reconcile_users(
                applied.user_ids, owner_id=owner_id, server_ids=applied.removed
            )
            if applied.removed and applied.user_ids
            else []
        )
        return {**result, "revokeFailed": failed}

    @staticmethod
    async def _owned(tx: UowTransaction, owner_id: str, pid: str) -> m.Pool:
        p: m.Pool | None = await tx.pools.get(pid)
        if not p or p.owner_user_id != owner_id:
            raise NotFound(key="pool.not_found")
        return p

    @staticmethod
    async def _apply(tx: UowTransaction, p: m.Pool, change: PoolChange, before: builtins.list[str]) -> _Applied:
        groups = await tx.groups.with_pool(p.id)
        user_ids = sorted({mb.user_id for g in groups for mb in g.members if mb.user_id})
        pool_name = p.name
        if change.action == "delete":
            after: builtins.list[str] = []
            await tx.pools.remove(p)
        else:
            after = before if change.server_ids is None else builtins.list(dict.fromkeys(change.server_ids))
            if change.name:
                p.name = change.name
            if change.server_ids is not None:
                await tx.pools.set_servers(p.id, after)
        applied = _Applied(before, after, user_ids)
        added = [sid for sid in after if sid not in before]
        for g in groups:
            await audit_group_access(tx, p.owner_user_id, g, applied.removed, {"pool": pool_name, "granted": False})
            await audit_group_access(tx, p.owner_user_id, g, added, {"pool": pool_name, "granted": True})
        return applied

    async def preview(self, owner_id: str, pid: str, change: PoolChange) -> dict:
        """Пробный прогон: применить в транзакции, посчитать последствия и откатить.

        Формат ответа тот же, что у `GroupService.preview`. На серверы ничего не отправляется.
        """
        async with self.uow.query() as tx:
            try:
                p = await self._owned(tx, owner_id, pid)
                before = await tx.pools.server_ids(pid)
                checked = {*before, *(change.server_ids or ())}
                owned = select(m.Server.id).where(m.Server.id.in_(checked), m.Server.owner_user_id == owner_id)
                if len((await tx.session.scalars(owned)).all()) != len(checked):
                    raise NotFound(key="server.not_found")
                applied = await self._apply(tx, p, change, before)
                await tx.session.flush()
                plan = await ProvisioningService.revoke_plan(
                    tx, applied.user_ids, owner_id=owner_id, server_ids=applied.removed
                )
                return await access_impact(tx, owner_id, checked, plan)
            finally:
                await tx.session.rollback()  # пробный прогон: ни одна запись не сохраняется
