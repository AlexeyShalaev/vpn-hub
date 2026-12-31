"""The hub lives in one place at a time, and its copies go with the administrator.

An app of the administrator may take a copy every day. It may also take the hub away to the computer it runs on: then
this hub rests. It shows what it has, lets the apps read their settings and touches no server, because two hubs that
change one server at the same time erase the keys of each other. A restored copy is a hub at work again.
"""

from __future__ import annotations

import asyncio
import json
import time
from collections.abc import Awaitable, Callable
from typing import Any

import structlog
from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, Forbidden
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.security import verify_password
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.audit import AuditService
from vpnhub.services.auth import Identity
from vpnhub.services.backups import BackupService
from vpnhub.services.protection import MOVED, moved

log = structlog.get_logger(__name__)

_COPIES = "copies_at"  # {device: when it has taken the last copy, 0 for never}
_LONGEST_JOB = 90.0


async def _takers(tx: UowTransaction) -> dict[str, float]:
    return dict(json.loads(await tx.settings.get_value(_COPIES) or "{}"))


async def manage_view(tx: UowTransaction, device: m.Device) -> dict[str, Any] | None:
    """For the app of an administrator, None for all others."""
    if not await tx.admins.is_admin(device.user_id):
        return None
    return {"copies": device.id in await _takers(tx), "moved": await moved(tx)}


class MoveService:
    def __init__(self, uow: Uow, settings: Settings, backups: BackupService) -> None:
        self.uow = uow
        self.backups = backups
        self._running = 0

    def while_here[T](self, job: Callable[[], Awaitable[T]]) -> Callable[[], Awaitable[T | None]]:
        """A job of the scheduler that does nothing while the hub rests."""

        async def run() -> T | None:
            self._running += 1
            try:
                async with self.uow.query() as tx:
                    if await moved(tx):
                        return None
                return await job()
            finally:
                self._running -= 1

        return run

    async def _admin(self, tx: UowTransaction, user_id: str, password: str) -> Identity:
        user = await tx.users.get(user_id)
        if user is None or not await tx.admins.is_admin(user_id):
            raise Forbidden(key="deps.admin_required")
        if not verify_password(user.password_hash, password):
            raise BadRequest(key="moves.wrong_password")
        return Identity("admin", user.id, user.name, user.phone, "owner")

    # ---- copies for a computer ----

    async def allow_copies(self, device_id: str, user_id: str, password: str) -> None:
        """From now on this device takes copies without a password. They open only with the master key."""
        async with self.uow.transaction() as tx:
            actor = await self._admin(tx, user_id, password)
            takers = await _takers(tx)
            takers.setdefault(device_id, 0)
            await self._keep(tx, takers)
            AuditService.record_tx(
                tx, actor=actor, type=audit_types.COPIES_ON, target_kind="device", target_id=device_id
            )

    async def forbid_copies(self, device_id: str) -> None:
        async with self.uow.transaction() as tx:
            takers = await _takers(tx)
            if takers.pop(device_id, None) is not None:
                await self._keep(tx, takers)

    async def _keep(self, tx: UowTransaction, takers: dict[str, float]) -> None:
        there = set((await tx.session.scalars(select(m.Device.id).where(m.Device.id.in_(takers)))).all())
        await tx.settings.set_value(_COPIES, json.dumps({one: at for one, at in takers.items() if one in there}))

    async def copy_for(self, device_id: str, user_id: str) -> bytes:
        async with self.uow.query() as tx:
            if device_id not in await _takers(tx) or not await tx.admins.is_admin(user_id):
                raise Forbidden(key="moves.no_copies")
        packed = await self.backups.pack(automatic=True)
        async with self.uow.transaction() as tx:
            takers = await _takers(tx)
            if device_id in takers:
                takers[device_id] = int(time.time())
                await self._keep(tx, takers)
        return packed

    async def takers(self) -> list[dict[str, Any]]:
        async with self.uow.query() as tx:
            takers = await _takers(tx)
            names = await tx.session.execute(select(m.Device.id, m.Device.name).where(m.Device.id.in_(takers)))
            return [{"id": one, "name": name, "at": takers[one] or None} for one, name in names]

    # ---- the move ----

    async def leave(self, device_id: str, user_id: str, password: str, to: str) -> bytes:
        """The hub rests from now on, and its copy goes to the place where it works next."""
        async with self.uow.transaction() as tx:
            actor = await self._admin(tx, user_id, password)
            if await moved(tx):
                raise BadRequest(key="moves.moved_already")
            busy = select(m.ServerProtocol.id).where(m.ServerProtocol.state == "installing").limit(1)
            if await tx.session.scalar(busy):
                raise BadRequest(key="moves.busy")
            note = {"to": to[:120], "at": int(time.time()), "device": device_id}
            await tx.settings.set_value(MOVED, json.dumps(note, ensure_ascii=False))
            AuditService.record_tx(tx, actor=actor, type=audit_types.HUB_MOVED, meta={"to": note["to"]})
        try:
            await self._quiet()
            return await self.backups.pack()
        except BaseException:
            await self._wake()
            raise

    async def _quiet(self) -> None:
        """What has begun before writes to the database until its end, and the copy has to have it."""
        until = time.monotonic() + _LONGEST_JOB
        while self._running and time.monotonic() < until:
            await asyncio.sleep(0.1)

    async def _wake(self) -> None:
        async with self.uow.transaction() as tx:
            await tx.settings.drop(MOVED)

    async def stay(self, device_id: str) -> None:
        """The move has failed: the device that has asked for it takes it back."""
        async with self.uow.query() as tx:
            note = await moved(tx)
        if note is None:
            return
        if note["device"] != device_id:
            raise Forbidden(key="moves.another_device")
        await self._wake()

    async def back_here(self, actor: Identity) -> None:
        """A decision in the panel: the hub works here again, with the data that it had."""
        async with self.uow.transaction() as tx:
            if await moved(tx):
                AuditService.record_tx(tx, actor=actor, type=audit_types.HUB_RETURNED)
            await tx.settings.drop(MOVED)

    async def come_back(self, user_id: str, password: str, data: bytes, turn: int = 0) -> None:
        """The hub comes back from the computer with everything that has changed there."""
        async with self.uow.query() as tx:
            await self._admin(tx, user_id, password)
            note = await moved(tx)
        if note is None or note.get("turn", 0) != turn:
            raise BadRequest(key="moves.not_moved")
        await self.backups.restore_own(data, note)

    async def not_back(self, user_id: str) -> bool:
        """The computer has lost the answer to its copy and wants to go on by itself. Whatever it has sent before is
        refused from now on, however late it comes. False: the hub works here already."""
        async with self.uow.transaction() as tx:
            if not await tx.admins.is_admin(user_id):
                raise Forbidden(key="deps.admin_required")
            note = await moved(tx)
            if note is None:
                return False
            note["turn"] = note.get("turn", 0) + 1
            await tx.settings.set_value(MOVED, json.dumps(note, ensure_ascii=False))
            return True

    async def about(self) -> dict[str, Any] | None:
        async with self.uow.query() as tx:
            return await moved(tx)
