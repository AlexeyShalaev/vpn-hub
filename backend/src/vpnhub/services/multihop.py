"""Мультихоп / цепочки серверов (entry → exit) поверх Xray outbound chaining.

Клиент подключается к entry-серверу (например, с российским IP), а его xray-контейнер на entry
выпускает трафик в интернет не напрямую (`freedom`), а через vless-коннект на exit-сервер в другой
стране. То есть entry становится обычным vless-клиентом exit — цепочка целиком на уровне конфигов
двух xray, без правки ядра/маршрутизации. См. tasks/05-multihop.md.

Оркестрация здесь: валидация (оба сервера owned/online, xray installed на обоих), заведение
клиента на exit (штатный add_client), переключение outbound на entry (set_chain) и запись связки
ChainLink. Реальная правка server.json — в XrayProvisioner.set_outbound_chain.
"""

from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator
from contextlib import AsyncExitStack, asynccontextmanager
from weakref import WeakValueDictionary

from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.provisioners.base import ServerMaterial
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.protection import require_changes
from vpnhub.services.provisioning import ProvisioningService

# Мультихоп поддержан для СЕМЕЙСТВА Xray (VLESS+Reality): xray (tcp) и xray_xhttp (XHTTP). entry
# предъявляет обычный vless-клиент exit; транспорт outbound на entry подстраивается под exit-протокол.
_DEFAULT_CHAIN_PROTO = "xray"


# Hub runs one replica. Protect the preflight -> SSH -> commit gap without holding DB connections.
_CHAIN_LOCKS: WeakValueDictionary[str, asyncio.Lock] = WeakValueDictionary()


@asynccontextmanager
async def chain_operation(*server_ids: str) -> AsyncIterator[None]:
    """Serialize topology changes with destructive operations in stable endpoint order."""
    async with AsyncExitStack() as stack:
        for sid in sorted(set(server_ids)):
            await stack.enter_async_context(_CHAIN_LOCKS.setdefault(sid, asyncio.Lock()))
        yield


async def require_detached(tx: UowTransaction, sid: str) -> None:
    if await tx.servers.in_chains(sid):
        raise BadRequest(key="multihop.detach_first")


def _is_chain_proto(proto: str) -> bool:
    """Пригоден ли протокол для мультихопа — семейство Xray (VLESS+Reality: xray / xray_xhttp)."""
    try:
        return pc.spec_by_id(proto).kind == "xray"
    except KeyError:
        return False


def chain_to_dict(link: m.ChainLink, *, exit_name: str = "") -> dict:
    return {
        "id": link.id,
        "entryServerId": link.entry_server_id,
        "exitServerId": link.exit_server_id,
        "exitServerName": exit_name,
        "proto": link.proto,
        "state": link.state,
        "error": link.error,
    }


class ChainService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings

    async def _owned(self, tx: UowTransaction, owner_id: str, sid: str) -> m.Server:
        s: m.Server | None = await tx.servers.get(sid)
        if not s or s.owner_user_id != owner_id:
            raise NotFound(key="multihop.server_not_found")
        return s

    @staticmethod
    def _chain_sp(server: m.Server, proto: str) -> m.ServerProtocol:
        """Установленный и запущенный Xray-семейства протокол `proto` сервера (иначе BadRequest)."""
        if not _is_chain_proto(proto):
            raise BadRequest(key="multihop.proto_not_chainable", params={"proto": proto})
        sp = next((p for p in server.protocols if p.proto == proto), None)
        if not sp or not sp.installed or not sp.running:
            raise BadRequest(key="multihop.xray_not_running", params={"server": server.name})
        if not sp.material_encrypted:
            raise BadRequest(key="multihop.xray_no_material", params={"server": server.name})
        return sp

    async def list_for_entry(self, owner_id: str, sid: str) -> list[dict]:
        """Цепочки, где данный сервер — вход (entry). Показывается в секции «Цепочка» его страницы."""
        async with self.uow.query() as tx:
            await self._owned(tx, owner_id, sid)
            rows = (
                (
                    await tx.session.execute(
                        select(m.ChainLink).where(
                            m.ChainLink.owner_user_id == owner_id, m.ChainLink.entry_server_id == sid
                        )
                    )
                )
                .scalars()
                .all()
            )
            out = []
            for link in rows:
                exit_srv = await tx.servers.get(link.exit_server_id)
                out.append(chain_to_dict(link, exit_name=exit_srv.name if exit_srv else ""))
            return out

    async def create(
        self,
        owner_id: str,
        entry_sid: str,
        exit_sid: str,
        *,
        entry_proto: str = _DEFAULT_CHAIN_PROTO,
        exit_proto: str = _DEFAULT_CHAIN_PROTO,
    ) -> dict:
        """Связать entry(entry_proto) → exit(exit_proto): завести клиента на exit и направить на него
        outbound entry-контейнера. Транспорт outbound строится под exit-протокол (tcp | xhttp+path).

        Валидация (owned/online/installed на нужном протоколе), затем два SSH-шага: add_client на exit
        и set_chain на entry. При сбое второго шага снимаем заведённого на exit клиента (best-effort).
        """
        if entry_sid == exit_sid:
            raise BadRequest(key="multihop.entry_exit_must_differ")

        async with chain_operation(entry_sid, exit_sid):
            return await self._create(owner_id, entry_sid, exit_sid, entry_proto, exit_proto)

    async def _create(self, owner_id: str, entry_sid: str, exit_sid: str, entry_proto: str, exit_proto: str) -> dict:
        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            await require_changes(tx, [entry_sid, exit_sid], owner_id)
            entry = await self._owned(tx, owner_id, entry_sid)
            exit_srv = await self._owned(tx, owner_id, exit_sid)
            for srv in (entry, exit_srv):
                if srv.archived_at is not None:
                    raise BadRequest(key="multihop.server_archived", params={"server": srv.name})
            if entry.status != "online" or exit_srv.status != "online":
                raise BadRequest(key="multihop.both_servers_must_be_online")
            entry_sp = self._chain_sp(entry, entry_proto)
            exit_sp = self._chain_sp(exit_srv, exit_proto)
            existing = (
                await tx.session.execute(
                    select(m.ChainLink).where(
                        m.ChainLink.entry_server_id == entry_sid, m.ChainLink.proto == entry_proto
                    )
                )
            ).scalar_one_or_none()
            if existing is not None:
                raise BadRequest(key="multihop.chain_already_exists")
            exit_material = ServerMaterial.from_dict(prov._dec(exit_sp.material_encrypted))
            exit_ip, exit_port = exit_srv.ip, exit_sp.port
            # транспорт outbound на entry обязан совпасть с inbound exit-контейнера
            exit_network = "xhttp" if pc.spec_by_id(exit_proto).xray_network == "xhttp" else "tcp"
            exit_path = exit_material.xhttp_path or ""

        # шаг 1: клиент на exit (entry предъявит его uuid как обычный vless-клиент)
        try:
            client = await prov.add_client(exit_srv, exit_sp, f"chain:{entry.name}")
        except Exception:
            raise BadRequest(key="multihop.exit_client_create_failed") from None

        # Record the exit credential before touching entry. A cancelled request or
        # crash during set_chain must leave a retryable cleanup operation.
        async with self.uow.transaction() as tx:
            link = m.ChainLink(
                owner_user_id=owner_id,
                entry_server_id=entry_sid,
                exit_server_id=exit_sid,
                proto=entry_proto,
                exit_client_id=client.client_id,
                state="error",
                error="entry_unconfirmed",
            )
            tx.session.add(link)
            await tx.session.flush()
            chain_id = link.id

        try:
            await prov.set_chain(
                entry,
                entry_sp,
                exit_host=exit_ip,
                exit_port=exit_port,
                exit_material=exit_material,
                exit_uuid=client.client_id,
                exit_network=exit_network,
                exit_path=exit_path,
            )
        except Exception:
            try:
                await prov.revoke_client(exit_srv, exit_sp, client.client_id)
            except Exception:
                raise BadRequest(key="multihop.entry_unconfirmed") from None
            async with self.uow.transaction() as tx:
                pending = await tx.session.get(m.ChainLink, chain_id)
                if pending is not None:
                    await tx.session.delete(pending)
            raise BadRequest(key="multihop.entry_chain_apply_failed") from None

        async with self.uow.transaction() as tx:
            current = await tx.session.get(m.ChainLink, chain_id)
            if current is None:
                raise NotFound(key="multihop.chain_not_found")
            current.state, current.error = "linked", None
            return chain_to_dict(current, exit_name=exit_srv.name)

    async def delete(self, owner_id: str, entry_sid: str, chain_id: str) -> dict:
        """Clear entry first, then revoke the exit credential. Keep the link on either failure."""
        prov = ProvisioningService(self.uow, self.settings)
        async with chain_operation(entry_sid):
            async with self.uow.transaction() as tx:
                link = await tx.session.get(m.ChainLink, chain_id)
                if link is None or link.owner_user_id != owner_id or link.entry_server_id != entry_sid:
                    raise NotFound(key="multihop.chain_not_found")
                await require_changes(tx, [entry_sid, link.exit_server_id], owner_id)
                entry = await self._owned(tx, owner_id, entry_sid)
                exit_srv = await self._owned(tx, owner_id, link.exit_server_id)
                exit_client_id = link.exit_client_id
                needs_clear = link.error != "exit_unconfirmed"
                entry_sp = self._chain_sp(entry, link.proto) if needs_clear else None
                # A crash during SSH must not leave the UI claiming the route is still linked.
                link.state = "error"
                if needs_clear:
                    link.error = "entry_unconfirmed"

            if entry_sp is not None:
                try:
                    await prov.clear_chain(entry, entry_sp)
                except Exception:
                    raise BadRequest(key="multihop.entry_unconfirmed") from None
                async with self.uow.transaction() as tx:
                    current = await tx.session.get(m.ChainLink, chain_id)
                    if current is None:
                        raise NotFound(key="multihop.chain_not_found")
                    current.error = "exit_unconfirmed"

            # Older links do not store the exit protocol. Absence can only be confirmed
            # after reading every installed Xray container, including XHTTP.
            candidates = [p for p in exit_srv.protocols if _is_chain_proto(p.proto) and p.installed]
            if (
                not candidates
                or not exit_client_id
                or any(not p.running or not p.material_encrypted for p in candidates)
            ):
                raise BadRequest(key="multihop.exit_unconfirmed")
            try:
                for exit_sp in candidates:
                    if exit_client_id in await prov.client_ids(exit_srv, exit_sp):
                        await prov.revoke_client(exit_srv, exit_sp, exit_client_id)
            except Exception:
                raise BadRequest(key="multihop.exit_unconfirmed") from None

            async with self.uow.transaction() as tx:
                await require_changes(tx, [entry_sid, exit_srv.id], owner_id)
                current = await tx.session.get(m.ChainLink, chain_id)
                if current is not None:
                    await tx.session.delete(current)
            return {"ok": True}
