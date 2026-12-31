"""Репозитории доступа к данным (тонкие, на AsyncSession)."""

from __future__ import annotations

import secrets
import time
from typing import Any

from sqlalchemy import delete as sa_delete
from sqlalchemy import func, or_, select
from sqlalchemy.ext.asyncio import AsyncSession

from vpnhub.infra.db.orm import models as m
from vpnhub.infra.security import normalize_phone


class _Repo:
    model: type[Any]

    def __init__(self, session: AsyncSession) -> None:
        self.session = session

    async def get(self, id_: str) -> Any:
        return await self.session.get(self.model, id_)

    async def all(self) -> list[Any]:
        res = await self.session.execute(select(self.model))
        return list(res.scalars().all())

    def add(self, obj: Any) -> Any:
        self.session.add(obj)
        return obj

    async def delete(self, obj: Any) -> None:
        await self.session.delete(obj)


class AdminRepo(_Repo):
    model = m.Admin

    async def is_admin(self, user_id: str) -> bool:
        return (await self.session.get(m.Admin, user_id)) is not None

    async def user_ids(self) -> list[str]:
        res = await self.session.execute(select(m.Admin.user_id))
        return [r[0] for r in res.all()]

    async def count(self) -> int:
        res = await self.session.execute(select(func.count()).select_from(m.Admin))
        return int(res.scalar_one())

    async def first(self) -> m.User | None:
        """The one who has set the hub up."""
        res = await self.session.execute(select(m.Admin).order_by(m.Admin.created_at, m.Admin.user_id).limit(1))
        admin = res.scalar_one_or_none()
        return admin.user if admin else None


class UserRepo(_Repo):
    model = m.User

    async def by_phone(self, phone: str) -> m.User | None:
        res = await self.session.execute(select(m.User).where(m.User.phone == normalize_phone(phone)))
        return res.scalar_one_or_none()

    async def active(self, ids: set[str] | None = None) -> list[m.User]:
        """Активные пользователи; ids — ограничить выборку этими id (None — все)."""
        stmt = select(m.User).where(m.User.status == "active")
        if ids is not None:
            if not ids:
                return []
            stmt = stmt.where(m.User.id.in_(ids))
        res = await self.session.execute(stmt)
        return list(res.scalars().all())


class SessionRepo(_Repo):
    model = m.Session

    async def for_subject(self, subject_id: str) -> list[m.Session]:
        res = await self.session.execute(
            select(m.Session).where(m.Session.subject_id == subject_id).order_by(m.Session.created_at.desc())
        )
        return list(res.scalars().all())

    async def delete_for_subject(self, subject_id: str, except_id: str | None = None) -> int:
        stmt = sa_delete(m.Session).where(m.Session.subject_id == subject_id)
        if except_id is not None:
            stmt = stmt.where(m.Session.id != except_id)
        res = await self.session.execute(stmt)
        return int(res.rowcount or 0)  # type: ignore[attr-defined]


class PasskeyRepo(_Repo):
    model = m.Passkey

    async def for_user(self, user_id: str) -> list[m.Passkey]:
        res = await self.session.execute(
            select(m.Passkey).where(m.Passkey.user_id == user_id).order_by(m.Passkey.created_at, m.Passkey.id)
        )
        return list(res.scalars().all())

    async def by_credential_id(self, credential_id: bytes) -> m.Passkey | None:
        res = await self.session.execute(select(m.Passkey).where(m.Passkey.credential_id == credential_id))
        return res.scalar_one_or_none()


class WebauthnChallengeRepo(_Repo):
    model = m.WebauthnChallenge

    async def issue(self, purpose: str, ttl: float, user_id: str | None = None) -> tuple[str, bytes]:
        """Новый одноразовый челлендж (id, bytes); попутно чистим протухшие, чтобы таблица не росла."""
        now = time.time()
        await self.purge_expired(now)
        challenge_id = secrets.token_hex(16)
        challenge = secrets.token_bytes(32)
        self.session.add(
            m.WebauthnChallenge(
                id=challenge_id, challenge=challenge, purpose=purpose, user_id=user_id, expires_at=now + ttl
            )
        )
        return challenge_id, challenge

    async def consume(self, challenge_id: str) -> tuple[bytes, str, str | None, float] | None:
        """Атомарно забрать челлендж (DELETE ... RETURNING): второй потребитель получит None.

        Возвращает (challenge, purpose, user_id, expires_at) — проверку срока/назначения делает вызывающий.
        """
        stmt = (
            sa_delete(m.WebauthnChallenge)
            .where(m.WebauthnChallenge.id == challenge_id)
            .returning(
                m.WebauthnChallenge.challenge,
                m.WebauthnChallenge.purpose,
                m.WebauthnChallenge.user_id,
                m.WebauthnChallenge.expires_at,
            )
        )
        row = (await self.session.execute(stmt)).first()
        return (row[0], row[1], row[2], row[3]) if row else None

    async def purge_expired(self, now: float) -> int:
        res = await self.session.execute(sa_delete(m.WebauthnChallenge).where(m.WebauthnChallenge.expires_at < now))
        return int(res.rowcount or 0)  # type: ignore[attr-defined]


class ServerRepo(_Repo):
    model = m.Server

    async def for_owner(self, owner_id: str) -> list[m.Server]:
        res = await self.session.execute(
            select(m.Server).where(m.Server.owner_user_id == owner_id).order_by(m.Server.created_at)
        )
        return list(res.scalars().all())

    async def active(self) -> list[m.Server]:
        """Все неархивные серверы — то, что обходят фоновые циклы (мониторинг, синк, метрики)."""
        res = await self.session.execute(
            select(m.Server).where(m.Server.archived_at.is_(None)).order_by(m.Server.created_at)
        )
        return list(res.scalars().all())

    async def archived_ids(self) -> set[str]:
        res = await self.session.execute(select(m.Server.id).where(m.Server.archived_at.is_not(None)))
        return {r[0] for r in res.all()}

    async def in_chains(self, server_id: str) -> bool:
        """Участвует ли сервер в мультихоп-цепочке (как вход или как выход)."""
        res = await self.session.execute(
            select(m.ChainLink.id)
            .where(or_(m.ChainLink.entry_server_id == server_id, m.ChainLink.exit_server_id == server_id))
            .limit(1)
        )
        return res.first() is not None


class PoolRepo(_Repo):
    model = m.Pool

    async def for_owner(self, owner_id: str) -> list[m.Pool]:
        res = await self.session.execute(select(m.Pool).where(m.Pool.owner_user_id == owner_id))
        return list(res.scalars().all())

    async def server_ids(self, pool_id: str) -> list[str]:
        res = await self.session.execute(select(m.PoolServer.server_id).where(m.PoolServer.pool_id == pool_id))
        return [r[0] for r in res.all()]

    async def set_servers(self, pool_id: str, server_ids: list[str]) -> None:
        await self.session.execute(sa_delete(m.PoolServer).where(m.PoolServer.pool_id == pool_id))
        for sid in dict.fromkeys(server_ids):
            self.session.add(m.PoolServer(pool_id=pool_id, server_id=sid))

    async def remove(self, pool: m.Pool) -> None:
        """Удалить пул вместе с составом и выдачами группам (не полагаясь на каскад БД)."""
        await self.session.execute(sa_delete(m.PoolServer).where(m.PoolServer.pool_id == pool.id))
        await self.session.execute(sa_delete(m.GroupPoolAccess).where(m.GroupPoolAccess.pool_id == pool.id))
        await self.session.delete(pool)

    async def pools_with_server(self, server_id: str) -> list[str]:
        res = await self.session.execute(select(m.PoolServer.pool_id).where(m.PoolServer.server_id == server_id))
        return [r[0] for r in res.all()]


class GroupRepo(_Repo):
    model = m.Group

    async def for_owner(self, owner_id: str) -> list[m.Group]:
        res = await self.session.execute(select(m.Group).where(m.Group.owner_user_id == owner_id))
        return list(res.scalars().all())

    async def by_token(self, token: str) -> m.Group | None:
        res = await self.session.execute(select(m.Group).where(m.Group.token == token))
        return res.scalar_one_or_none()

    async def pool_ids(self, group_id: str) -> list[str]:
        res = await self.session.execute(
            select(m.GroupPoolAccess.pool_id).where(m.GroupPoolAccess.group_id == group_id)
        )
        return [r[0] for r in res.all()]

    async def with_pool(self, pool_id: str) -> list[m.Group]:
        """Группы, которым выдан пул (стабильный порядок)."""
        res = await self.session.execute(
            select(m.Group)
            .join(m.GroupPoolAccess, m.GroupPoolAccess.group_id == m.Group.id)
            .where(m.GroupPoolAccess.pool_id == pool_id)
            .order_by(m.Group.id)
        )
        return list(res.scalars().all())

    async def server_access(self, group_id: str) -> dict[str, list[str]]:
        res = await self.session.execute(
            select(m.GroupServerAccess.server_id, m.GroupServerAccess.vpn_type).where(
                m.GroupServerAccess.group_id == group_id
            )
        )
        out: dict[str, list[str]] = {}
        for sid, vt in res.all():
            out.setdefault(sid, []).append(vt)
        return out

    async def toggle_pool(self, group_id: str, pool_id: str) -> None:
        res = await self.session.execute(
            select(m.GroupPoolAccess).where(
                m.GroupPoolAccess.group_id == group_id, m.GroupPoolAccess.pool_id == pool_id
            )
        )
        row = res.scalar_one_or_none()
        if row:
            await self.session.delete(row)
        else:
            self.session.add(m.GroupPoolAccess(group_id=group_id, pool_id=pool_id))

    async def set_server_vpns(self, group_id: str, server_id: str, vpn_types: list[str]) -> None:
        await self.session.execute(
            sa_delete(m.GroupServerAccess).where(
                m.GroupServerAccess.group_id == group_id,
                m.GroupServerAccess.server_id == server_id,
            )
        )
        for vt in vpn_types:
            self.session.add(m.GroupServerAccess(group_id=group_id, server_id=server_id, vpn_type=vt))

    async def groups_for_user(self, user_id: str) -> list[m.Group]:
        res = await self.session.execute(
            select(m.Group)
            .join(m.GroupMember, m.GroupMember.group_id == m.Group.id)
            .where(m.GroupMember.user_id == user_id, m.GroupMember.status == "active")
        )
        return list(res.scalars().unique().all())

    async def known_user_ids(self, user_id: str) -> set[str]:
        """Пользователи, с которыми user_id уже состоит в общей группе.

        Участники групп, которыми он владеет, плюс участники групп, где он сам активный участник.
        """
        owned = select(m.Group.id).where(m.Group.owner_user_id == user_id)
        joined = select(m.GroupMember.group_id).where(
            m.GroupMember.user_id == user_id, m.GroupMember.status == "active"
        )
        res = await self.session.execute(
            select(m.GroupMember.user_id)
            .where(m.GroupMember.user_id.is_not(None))
            .where(m.GroupMember.group_id.in_(owned) | m.GroupMember.group_id.in_(joined))
            .distinct()
        )
        return {r[0] for r in res.all()}

    async def members_by_phone(self, phone: str) -> list[m.GroupMember]:
        res = await self.session.execute(
            select(m.GroupMember).where(m.GroupMember.phone == phone, m.GroupMember.status == "invited")
        )
        return list(res.scalars().all())

    async def member(self, member_id: str) -> m.GroupMember | None:
        return await self.session.get(m.GroupMember, member_id)


class DeviceRepo(_Repo):
    model = m.Device

    async def for_user(self, user_id: str) -> list[m.Device]:
        res = await self.session.execute(select(m.Device).where(m.Device.user_id == user_id))
        return list(res.scalars().all())


class AuditRepo(_Repo):
    model = m.AuditEvent

    def add_event(
        self,
        *,
        at: float,
        actor_kind: str,
        actor_id: str | None,
        actor_name: str,
        type_: str,
        target_kind: str | None = None,
        target_id: str | None = None,
        owner_user_id: str | None = None,
        meta_json: str | None = None,
    ) -> m.AuditEvent:
        ev = m.AuditEvent(
            at=at,
            actor_kind=actor_kind,
            actor_id=actor_id,
            actor_name=actor_name,
            type=type_,
            target_kind=target_kind,
            target_id=target_id,
            owner_user_id=owner_user_id,
            meta_json=meta_json,
        )
        self.session.add(ev)
        return ev

    async def list(
        self,
        *,
        type_: str | None = None,
        actor_id: str | None = None,
        target_id: str | None = None,
        owner_user_id: str | None = None,
        owner_or_actor: str | None = None,
        since: float | None = None,
        until: float | None = None,
        limit: int = 100,
    ) -> list[m.AuditEvent]:
        """События по фильтрам, отсортированные по `at desc`.

        `owner_or_actor`: ролевая видимость owner — события своих ресурсов (owner_user_id) ИЛИ
        свои собственные действия (actor_id), напр. login-события, где owner_user_id не проставлен.
        """
        stmt = select(m.AuditEvent)
        if type_:
            stmt = stmt.where(m.AuditEvent.type == type_)
        if actor_id:
            stmt = stmt.where(m.AuditEvent.actor_id == actor_id)
        if target_id:
            stmt = stmt.where(m.AuditEvent.target_id == target_id)
        if owner_user_id:
            stmt = stmt.where(m.AuditEvent.owner_user_id == owner_user_id)
        if owner_or_actor:
            stmt = stmt.where(
                (m.AuditEvent.owner_user_id == owner_or_actor) | (m.AuditEvent.actor_id == owner_or_actor)
            )
        if since is not None:
            stmt = stmt.where(m.AuditEvent.at >= since)
        if until is not None:
            stmt = stmt.where(m.AuditEvent.at <= until)
        stmt = stmt.order_by(m.AuditEvent.at.desc()).limit(limit)
        res = await self.session.execute(stmt)
        return list(res.scalars().all())

    async def purge_old(self, cutoff: float) -> int:
        res = await self.session.execute(sa_delete(m.AuditEvent).where(m.AuditEvent.at < cutoff))
        return int(res.rowcount or 0)  # type: ignore[attr-defined]


class PlanSnapshotRepo(_Repo):
    model = m.ProviderPlanSnapshot

    async def put(self, provider_id: str, fetched_at: int, plans: list[dict[str, Any]]) -> None:
        """Принятый снимок; отклонённый набор, ждавший подтверждения, при этом забывается."""
        row = await self.session.get(m.ProviderPlanSnapshot, provider_id)
        if row is None:
            self.session.add(m.ProviderPlanSnapshot(provider_id=provider_id, fetched_at=fetched_at, plans=plans))
            return
        row.fetched_at, row.plans, row.pending_digest, row.pending_count = fetched_at, plans, None, None

    async def set_pending(self, provider_id: str, digest: str, count: int) -> None:
        row = await self.session.get(m.ProviderPlanSnapshot, provider_id)
        if row is not None:
            row.pending_digest, row.pending_count = digest, count

    async def drop(self, provider_id: str) -> None:
        await self.session.execute(
            sa_delete(m.ProviderPlanSnapshot).where(m.ProviderPlanSnapshot.provider_id == provider_id)
        )


class SettingRepo(_Repo):
    model = m.Setting

    async def get_value(self, key: str) -> str | None:
        row = await self.session.get(m.Setting, key)
        return row.value if row else None

    async def set_value(self, key: str, value: str) -> None:
        row = await self.session.get(m.Setting, key)
        if row:
            row.value = value
        else:
            self.session.add(m.Setting(key=key, value=value))

    async def drop(self, key: str) -> None:
        await self.session.execute(sa_delete(m.Setting).where(m.Setting.key == key))
