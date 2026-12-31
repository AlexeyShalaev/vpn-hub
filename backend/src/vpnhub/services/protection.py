"""Server policy. Only TCP observations are allowed while changes are locked."""

from __future__ import annotations

import json
import time
from collections.abc import Iterable
from dataclasses import replace
from typing import Any, Literal

import structlog
from sqlalchemy import select, update
from sqlalchemy.exc import SQLAlchemyError

from vpnhub.core.errors import DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning.creds import server_creds
from vpnhub.infra.provisioning.ssh import ServerCreds
from vpnhub.infra.uow import Uow, UowTransaction

Mode = Literal["normal", "locked", "isolated"]
log = structlog.get_logger(__name__)


MOVED = "moved"


async def moved(tx: UowTransaction) -> dict[str, Any] | None:
    """Where the hub works now: {"to", "at", "device", "turn"}. None while it works here, see services/moves.py."""
    note: dict[str, Any] | None = json.loads(await tx.settings.get_value(MOVED) or "null")
    return note


async def require_here(uow: Uow) -> None:
    async with uow.query() as tx:
        if note := await moved(tx):
            raise DomainError("HUB_MOVED", http_status=409, key="moves.moved", params={"to": note["to"]})


def require_allowed(mode: str, *, tcp: bool = False) -> None:
    if mode != "normal" and not (tcp and mode == "locked"):
        raise DomainError("SERVER_PROTECTED", http_status=409, key="server.protected")


async def require_changes(tx: UowTransaction, ids: Iterable[str], owner: str | None = None) -> None:
    """Check all targets in stable lock order before changing any membership."""
    targets = set(ids)
    if not targets:
        return
    query = select(m.Server.id, m.Server.protection_mode).where(m.Server.id.in_(targets))
    if owner is not None:
        query = query.where(m.Server.owner_user_id == owner)
    rows = (await tx.session.execute(query.order_by(m.Server.id).with_for_update())).all()
    if owner is not None and len(rows) != len(targets):
        raise NotFound(key="server.not_found")
    for _, mode in rows:
        require_allowed(mode)


async def group_server_ids(tx: UowTransaction, group: m.Group) -> set[str]:
    """Servers a group reaches directly or through its pools."""
    direct = select(m.GroupServerAccess.server_id).where(m.GroupServerAccess.group_id == group.id)
    pooled = (
        select(m.PoolServer.server_id)
        .join(m.GroupPoolAccess, m.GroupPoolAccess.pool_id == m.PoolServer.pool_id)
        .where(m.GroupPoolAccess.group_id == group.id)
    )
    return set((await tx.session.scalars(direct.union(pooled))).all())


async def require_group(tx: UowTransaction, group: m.Group) -> None:
    await require_changes(tx, await group_server_ids(tx, group), group.owner_user_id)


async def group_changes_allowed(tx: UowTransaction, group: m.Group) -> bool:
    """Same check as require_group, for flows that postpone instead of failing."""
    try:
        await require_group(tx, group)
    except DomainError as error:
        if error.code != "SERVER_PROTECTED":
            raise
        return False
    return True


async def still_allowed(uow: Uow, sid: str, revision: int, *, tcp: bool = False) -> bool:
    async with uow.query() as tx:
        modes = ("normal", "locked") if tcp else ("normal",)
        return bool(
            await tx.session.scalar(
                select(m.Server.id).where(
                    m.Server.id == sid,
                    m.Server.protection_mode.in_(modes),
                    m.Server.protection_revision == revision,
                    m.Server.archived_at.is_(None),
                )
            )
        )


def guarded_creds(uow: Uow, server: m.Server, secret_key: str) -> ServerCreds:
    """Fence stale jobs, including retries in an already opened SSH session."""
    require_allowed(server.protection_mode)
    sid, revision = server.id, server.protection_revision

    async def authorize() -> None:
        await require_here(uow)
        if not await still_allowed(uow, sid, revision):
            raise DomainError("SERVER_PROTECTED", http_status=409, key="server.protected")

    owner = server.owner_user_id

    async def restarted(proto_id: str) -> None:
        await record_restart(uow, sid, owner, proto_id)

    host, port, known = server.ip, server.ssh_port, server.ssh_host_key

    async def answered(host_key: str) -> None:
        if host_key != known:
            await _remember_host_key(uow, sid, host, port, host_key)

    return replace(server_creds(server, secret_key), authorize=authorize, on_restart=restarted, on_host_key=answered)


async def _remember_host_key(uow: Uow, sid: str, host: str, port: str, host_key: str) -> None:
    """The key a machine had when Hub logged in: proof of the same server when its address changes."""
    try:
        async with uow.transaction() as tx:
            await tx.session.execute(
                update(m.Server)
                .where(m.Server.id == sid, m.Server.ip == host, m.Server.ssh_port == port)
                .values(ssh_host_key=host_key)
            )
    except SQLAlchemyError:
        log.warning("host key note failed", server=sid, exc_info=True)


async def record_restart(uow: Uow, sid: str, owner_id: str, proto_id: str) -> None:
    """Timeline note for a container restart Hub performed. The restart already happened, so a failed
    note is logged and never turns the finished operation into an error."""
    from vpnhub.services import history  # noqa: PLC0415 — history imports services that import this module

    try:
        async with uow.transaction() as tx:
            history.record(
                tx,
                sid,
                stage="service",
                source="panel",
                protocol=proto_id,
                transport=None,
                at=time.time(),
                result="changed",
                reason="restart",
                owner_id=owner_id,
            )
    except SQLAlchemyError:
        log.warning("restart note failed", server=sid, proto=proto_id, exc_info=True)
