"""The proxy for Telegram: install, hand out, revoke, remove. Kept apart from the VPN.

It has its own tables, so profiles, devices, limits, chains and "all protocols" never see it. The database says who
has a link, the server follows: every change writes the whole settings file again, and what a server did not confirm
stays `pending` until a sync succeeds.
"""

from __future__ import annotations

import asyncio
import ipaddress
import json
import secrets
import time
from collections.abc import Collection, Coroutine, Iterable
from dataclasses import dataclass
from typing import Any

import structlog
from sqlalchemy import delete, select, update

from vpnhub.api.config import Settings
from vpnhub.common.net import is_valid_host
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, DomainError, NotFound
from vpnhub.core.i18n import request_lang
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus, get_event_bus
from vpnhub.infra.probe import probe_tcp
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import telegram_proxy as node
from vpnhub.infra.provisioning.errors import MESSAGES, ProvisioningError, localize
from vpnhub.infra.provisioning.ssh import ServerCreds, SshClient, SshError
from vpnhub.infra.security import decrypt_secret, encrypt_secret
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.infra.updates import parse_version
from vpnhub.services.access import server_people
from vpnhub.services.multihop import chain_operation
from vpnhub.services.protection import guarded_creds
from vpnhub.services.servers import ServerService

log = structlog.get_logger(__name__)

_APPLY_TIMEOUT = 45
_FAILURES = (SshError, ProvisioningError, DomainError, OSError)  # TimeoutError is an OSError

_locks: dict[str, asyncio.Lock] = {}  # one job on the proxy of a server at a time
_installing: set[str] = set()  # by this process; a mark without it is left from a restart
_tasks: set[asyncio.Task] = set()


@dataclass(frozen=True)
class _Plan:
    creds: ServerCreds
    text: str  # the settings the server must have


def _spawn(work: Coroutine[Any, Any, None]) -> None:
    task = asyncio.ensure_future(work)
    _tasks.add(task)
    task.add_done_callback(_tasks.discard)


def _clean_site(raw: str) -> str:
    site = raw.strip().rstrip(".").lower()
    try:
        ipaddress.ip_address(site)
    except ValueError:
        if is_valid_host(site) and "." in site and len(site) <= 100:
            return site
    raise BadRequest(key="telegram.site_invalid")


def _tcp_ports(server: m.Server) -> dict[int, str]:
    """TCP ports of the VPN on the server, the stopped one included → what holds them."""
    held = {}
    for sp in server.protocols:
        spec = pc.PROTOCOLS.get(sp.proto)
        if spec and spec.transport == "tcp" and (sp.installed or sp.state == "installing") and sp.port.isdigit():
            held[int(sp.port)] = spec.label
    return held


def _endpoint(server: m.Server, proxy: m.TelegramProxy) -> str:
    return f"{server.ip} {proxy.port} {proxy.site}"


def _worked(proxy: m.TelegramProxy) -> bool:
    return proxy.checked_at is not None


def _usable(proxy: m.TelegramProxy) -> bool:
    """An update that failed early leaves the old proxy running."""
    return proxy.running and proxy.state != "installing"


async def drop_person(tx: UowTransaction, user_id: str) -> set[str]:
    """Take away every link of a person; the servers to tell about it go to `settle` after the commit."""
    links = m.TelegramLink
    sids = set((await tx.session.scalars(select(links.server_id).where(links.user_id == user_id))).all())
    await tx.session.execute(delete(links).where(links.user_id == user_id))
    await tx.session.execute(update(m.TelegramProxy).where(m.TelegramProxy.server_id.in_(sids)).values(pending=True))
    return sids


class TelegramProxyService:
    def __init__(self, uow: Uow, settings: Settings, bus: EventBus | None = None) -> None:
        self.uow = uow
        self.settings = settings
        self.bus = bus or get_event_bus()
        self.servers = ServerService(uow, settings, self.bus)

    # ------------------------------------------------------------ owner ---

    async def get(self, owner_id: str, sid: str) -> dict:
        async with self.uow.query() as tx:
            server = await self.servers._owned(tx, owner_id, sid)
            proxy = await tx.session.get(m.TelegramProxy, sid)
            held = _tcp_ports(server)
            free = next((p for p in node.PORTS if p not in held), node.PORTS[0])
            out: dict[str, Any] = {
                "state": proxy.state if proxy else "absent",
                "latestVersion": node.VERSION,
                "defaultSite": node.DEFAULT_SITE,
                "suggestedPort": free,
                "takenPorts": [{"port": port, "name": name} for port, name in sorted(held.items())],
            }
            if proxy is None:
                return out
            return {
                **out,
                "step": proxy.step,
                "error": localize(proxy.error, request_lang.get()),
                "errorCode": proxy.error_code,
                "port": proxy.port,
                "site": proxy.site,
                "version": proxy.version,
                "updateAvailable": bool(proxy.version)
                and parse_version(node.VERSION) > parse_version(proxy.version or ""),
                "running": proxy.running,
                "pending": proxy.pending,
                "telegramOk": proxy.telegram_ok,
                "portOk": proxy.port_ok,
                "checkedAt": proxy.checked_at,
                "people": await self._people(tx, server, proxy),
            }

    @staticmethod
    async def _people(tx: UowTransaction, server: m.Server, proxy: m.TelegramProxy) -> list[dict]:
        rows = await tx.session.scalars(select(m.TelegramLink).where(m.TelegramLink.server_id == server.id))
        links = {link.user_id: link for link in rows}
        ids = await server_people(tx, server) | set(links)
        users = await tx.session.scalars(select(m.User).where(m.User.id.in_(ids)).order_by(m.User.name))
        out = []
        for user in users:
            link = links.get(user.id)
            person: dict[str, Any] = {"userId": user.id, "name": user.name, "link": link is not None}
            if link is not None:
                person |= {
                    "createdAt": link.created_at,
                    "lastSeenAt": link.last_seen_at,
                    "outdated": link.handed_to != _endpoint(server, proxy),
                }
            out.append(person)
        return out

    async def install(self, owner_id: str, sid: str, port: int | None, site: str | None, confirmed: bool) -> dict:
        """Install, update, repair or move to another port or site: always the same steps from the beginning.

        port None — the present one, or a free one for a new proxy. The links of people keep their secrets.
        """
        if not confirmed:
            raise BadRequest(key="telegram.confirm_required")
        if port is not None and not 1 <= port <= 65535:
            raise BadRequest(key="telegram.port_invalid")
        clean = _clean_site(site) if site else None
        async with chain_operation(sid):
            async with self.uow.transaction() as tx:
                server = await self.servers._owned_live(tx, owner_id, sid)
                if any(p.state == "installing" for p in server.protocols):
                    raise BadRequest(key="server.protocol_busy")
                if sid in _installing:
                    raise BadRequest(key="telegram.busy")
                proxy = await tx.session.get(m.TelegramProxy, sid, with_for_update=True)
                port = port or (proxy.port if proxy else None)
                held = _tcp_ports(server)
                if port in held:
                    raise BadRequest(key="telegram.port_taken", params={"port": port, "name": held[port]})
                if proxy is None:
                    idle = encrypt_secret(self.settings.secret_key, secrets.token_hex(16))
                    proxy = m.TelegramProxy(server_id=sid, site=clean or node.DEFAULT_SITE, idle_secret_encrypted=idle)
                    tx.session.add(proxy)
                self._mark(proxy)
                await self.servers._audit(tx, owner_id, audit_types.TELEGRAM_INSTALL, server)
            self.schedule(sid, port, clean)
        return await self.get(owner_id, sid)

    @staticmethod
    def _mark(proxy: m.TelegramProxy) -> None:
        proxy.state, proxy.step, proxy.error, proxy.error_code = "installing", "server", None, None

    def schedule(self, sid: str, port: int | None, site: str | None = None) -> None:
        _installing.add(sid)
        self.bus.publish(TOPIC_SERVER, sid)
        _spawn(self._install(sid, port, site))

    async def _install(self, sid: str, port: int | None, site: str | None) -> None:
        async def step(name: str, **facts: Any) -> None:
            async with self.uow.transaction() as tx:
                await tx.session.execute(
                    update(m.TelegramProxy).where(m.TelegramProxy.server_id == sid).values(step=name, **facts)
                )
            self.bus.publish(TOPIC_SERVER, sid)

        try:
            async with _locks.setdefault(sid, asyncio.Lock()):
                async with self.uow.query() as tx:
                    server = await tx.servers.get(sid)
                    proxy = await tx.session.get(m.TelegramProxy, sid)
                if server is None or proxy is None:
                    return
                async with SshClient(guarded_creds(self.uow, server, self.settings.secret_key)) as ssh:
                    site = site or proxy.site
                    port = await node.prepare(ssh, port, _tcp_ports(server), site, step)
                    await step("start", port=port, site=site, running=False)  # from here on the old one is gone
                    await node.start(ssh, port)
                    await step("check")
                    async with self.uow.query() as tx:
                        plan = await self._plan(tx, sid)
                    if plan is None:
                        return
                    await node.apply(ssh, plan.text)
                    status = await node.wait_telegram(ssh, plan.text)
                await self._probe(sid)
                await self._note(sid, plan, status)
        except Exception as e:
            code = getattr(e, "code", None) or ("ssh" if isinstance(e, (SshError, OSError)) else "internal")
            log.warning("telegram proxy: install failed", server=sid, code=code, error=str(e))
            await self._fail(sid, code, getattr(e, "message", None) or str(e))
        finally:
            _installing.discard(sid)
            self.bus.publish(TOPIC_SERVER, sid)

    async def _fail(self, sid: str, code: str, message: str) -> None:
        async with self.uow.transaction() as tx:
            proxy = await tx.session.get(m.TelegramProxy, sid, with_for_update=True)
            if proxy is not None:
                proxy.state, proxy.error_code, proxy.error = "error", code, message
                if code == "container_missing":
                    proxy.running = False

    async def remove(self, owner_id: str, sid: str) -> dict:
        """Remove from the server first: a proxy the hub forgot would go on working."""
        async with self.uow.query() as tx:
            server = await self.servers._owned_live(tx, owner_id, sid)
            if await tx.session.get(m.TelegramProxy, sid) is None:
                raise NotFound(key="telegram.not_installed")
        if sid in _installing:
            raise BadRequest(key="telegram.busy")
        async with chain_operation(sid), _locks.setdefault(sid, asyncio.Lock()):
            if not await self.clear(server):
                raise BadRequest(key="telegram.remove_failed")
            async with self.uow.transaction() as tx:
                server = await self.servers._mutable(tx, owner_id, sid)
                await tx.session.execute(delete(m.TelegramLink).where(m.TelegramLink.server_id == sid))
                await tx.session.execute(delete(m.TelegramProxy).where(m.TelegramProxy.server_id == sid))
                await self.servers._audit(tx, owner_id, audit_types.TELEGRAM_REMOVE, server)
        self.bus.publish(TOPIC_SERVER, sid)
        return await self.get(owner_id, sid)

    async def clear(self, server: m.Server) -> bool:
        """Take the proxy off the machine. False — not confirmed."""
        try:
            async with (
                asyncio.timeout(_APPLY_TIMEOUT),
                SshClient(guarded_creds(self.uow, server, self.settings.secret_key)) as ssh,
            ):
                await node.remove(ssh)
        except _FAILURES as e:
            log.warning("telegram proxy: remove failed", server=server.id, error=str(e))
            return False
        return True

    async def renew(self, owner_id: str, sid: str, user_id: str) -> dict:
        """The old link stops working; the person gets the new one with the same button."""
        async with self.uow.transaction() as tx:
            server = await self.servers._owned_live(tx, owner_id, sid)
            proxy = await self._ready(tx, sid)
            link = await self._link(tx, sid, user_id)
            if link is None:
                raise NotFound(key="telegram.no_link")
            link.secret_encrypted = encrypt_secret(self.settings.secret_key, secrets.token_hex(16))
            link.handed_to, link.last_seen_at, link.created_at = None, None, time.time()
            proxy.pending = True
            person = await tx.users.get(user_id)
            await self._audit(tx, owner_id, audit_types.TELEGRAM_RENEW, server, person)
        await self._apply(sid)
        self.bus.publish(TOPIC_SERVER, sid)
        return await self.get(owner_id, sid)

    # ----------------------------------------------------------- person ---

    async def mine(self, user_id: str) -> list[dict]:
        """Servers where Telegram waits for this person. No secrets here."""
        async with self.uow.query() as tx:
            rows = await tx.session.execute(
                select(m.TelegramProxy, m.Server)
                .join(m.Server, m.Server.id == m.TelegramProxy.server_id)
                .where(m.Server.archived_at.is_(None), m.TelegramProxy.checked_at.is_not(None))
                .order_by(m.Server.name)
            )
            out = []
            for proxy, server in rows.all():
                if user_id not in await server_people(tx, server):
                    continue
                link = await self._link(tx, server.id, user_id)
                out.append(
                    {
                        "serverId": server.id,
                        "serverName": server.name,
                        "location": server.location,
                        "working": _usable(proxy),
                        "link": "none"
                        if link is None
                        else ("current" if link.handed_to == _endpoint(server, proxy) else "outdated"),
                    }
                )
            return out

    async def connect(self, user_id: str, sid: str) -> dict:
        """The person's own link; the first press makes it. ready False — the server has not confirmed it yet."""
        async with self.uow.transaction() as tx:
            server = await tx.servers.get(sid)
            if server is None or server.archived_at is not None or user_id not in await server_people(tx, server):
                raise NotFound(key="server.not_found")
            proxy = await self._ready(tx, sid)
            link = await self._link(tx, sid, user_id)
            if link is None:
                secret = secrets.token_hex(16)
                link = m.TelegramLink(
                    server_id=sid,
                    user_id=user_id,
                    secret_encrypted=encrypt_secret(self.settings.secret_key, secret),
                    created_at=time.time(),
                )
                tx.session.add(link)
                proxy.pending = True
                await self._audit(tx, user_id, audit_types.TELEGRAM_LINK, server)
            else:
                secret = decrypt_secret(self.settings.secret_key, link.secret_encrypted)
            link.handed_to = _endpoint(server, proxy)
            assert proxy.port is not None
            urls = node.links(server.ip, proxy.port, proxy.site, secret)
            ready = not proxy.pending
        if not ready:
            ready = await self._apply(sid)
            self.bus.publish(TOPIC_SERVER, sid)
        return {**urls, "ready": ready}

    @staticmethod
    async def _ready(tx: UowTransaction, sid: str) -> m.TelegramProxy:
        proxy = await tx.session.get(m.TelegramProxy, sid, with_for_update=True)
        if proxy is None or not _usable(proxy):
            raise BadRequest(key="telegram.not_ready" if proxy else "telegram.not_installed")
        return proxy

    @staticmethod
    async def _link(tx: UowTransaction, sid: str, user_id: str) -> m.TelegramLink | None:
        links = m.TelegramLink
        found: m.TelegramLink | None = await tx.session.scalar(
            select(links).where(links.server_id == sid, links.user_id == user_id)
        )
        return found

    @staticmethod
    async def _audit(
        tx: UowTransaction, actor_id: str, type_: str, server: m.Server, person: m.User | None = None
    ) -> None:
        """Only the fact: never the link."""
        actor = await tx.users.get(actor_id)
        tx.audit.add_event(
            at=time.time(),
            actor_kind="user",
            actor_id=actor_id,
            actor_name=actor.name if actor else "",
            type_=type_,
            target_kind="server",
            target_id=server.id,
            owner_user_id=server.owner_user_id,
            meta_json=json.dumps(
                {"server": server.name} | ({"user": person.name} if person else {}), ensure_ascii=False
            ),
        )

    # ------------------------------------------------- server follows the database ---

    async def reconcile(self, server_ids: Iterable[str]) -> list[dict]:
        """Revoke the links of people the servers are no longer open to; returns what is not confirmed yet."""
        dropped: dict[str, tuple[m.Server, int]] = {}
        async with self.uow.transaction() as tx:
            for sid in sorted(set(server_ids)):
                proxy = await tx.session.get(m.TelegramProxy, sid, with_for_update=True)
                server = await tx.servers.get(sid)
                if proxy is not None and server is not None and (gone := await self._prune(tx, server, proxy)):
                    dropped[sid] = server, gone
        failed = await self.settle(dropped)
        return [
            {
                "serverId": sid,
                "serverName": server.name,
                "proto": "Telegram",
                "configs": gone,
                "reason": "protected" if server.protection_mode != "normal" else "later",
            }
            for sid, (server, gone) in dropped.items()
            if sid in failed
        ]

    async def settle(self, server_ids: Collection[str]) -> set[str]:
        """Tell the servers now; returns those that did not confirm (sync repeats for them)."""
        sids = sorted(server_ids)
        done = await asyncio.gather(*(self._apply(sid) for sid in sids))
        for sid in sids:
            self.bus.publish(TOPIC_SERVER, sid)
        return {sid for sid, ok in zip(sids, done, strict=True) if not ok}

    @staticmethod
    async def _prune(tx: UowTransaction, server: m.Server, proxy: m.TelegramProxy) -> int:
        people = await server_people(tx, server)
        rows = await tx.session.scalars(select(m.TelegramLink).where(m.TelegramLink.server_id == server.id))
        gone = [link for link in rows if link.user_id not in people]
        for link in gone:
            await tx.session.delete(link)
        proxy.pending = proxy.pending or bool(gone)
        return len(gone)

    async def refresh(self, sid: str) -> None:
        """A part of every sync: finish what is pending, read who used it, see whether it works."""
        async with self.uow.transaction() as tx:
            server = await tx.servers.get(sid)
            proxy = await tx.session.get(m.TelegramProxy, sid, with_for_update=True)
            if server is None or proxy is None or sid in _installing:
                return
            if proxy.state == "installing":  # the hub was restarted in the middle
                code = "telegram_interrupted"
                proxy.state, proxy.error_code, proxy.error = "error", code, MESSAGES[code]
            if not _worked(proxy):
                return
            await self._prune(tx, server, proxy)
        if await self._apply(sid):
            await self._probe(sid)

    async def _plan(self, tx: UowTransaction, sid: str) -> _Plan | None:
        """None — the server must not be touched now."""
        server = await tx.servers.get(sid)
        proxy = await tx.session.get(m.TelegramProxy, sid)
        if server is None or proxy is None:
            return None
        if server.protection_mode != "normal" or server.archived_at is not None:
            return None
        if (server.system_update or {}).get("phase") in ("updating", "restarting"):
            return None
        return _Plan(guarded_creds(self.uow, server, self.settings.secret_key), await self._text(tx, proxy))

    async def _text(self, tx: UowTransaction, proxy: m.TelegramProxy) -> str:
        key = self.settings.secret_key
        links = await tx.session.scalars(select(m.TelegramLink).where(m.TelegramLink.server_id == proxy.server_id))
        return node.config(
            proxy.site,
            decrypt_secret(key, proxy.idle_secret_encrypted),
            {link.id: decrypt_secret(key, link.secret_encrypted) for link in links},
        )

    async def _apply(self, sid: str) -> bool:
        """Bring the server to what the database says. False — it did not confirm, the next sync repeats."""
        async with _locks.setdefault(sid, asyncio.Lock()):
            async with self.uow.query() as tx:
                plan = await self._plan(tx, sid)
            if plan is None:
                return False
            try:
                async with (
                    asyncio.timeout(_APPLY_TIMEOUT),
                    SshClient(plan.creds, connect_timeout=max(5.0, self.settings.monitor_timeout)) as ssh,
                ):
                    status = await node.apply(ssh, plan.text)
            except _FAILURES as e:
                log.warning("telegram proxy: not applied", server=sid, error=str(e))
                if isinstance(e, ProvisioningError):
                    await self._fail(sid, e.code, e.message)
                return False
            await self._note(sid, plan, status)
            return status.applied

    async def _note(self, sid: str, plan: _Plan, status: node.Status) -> None:
        now = time.time()
        async with self.uow.transaction() as tx:
            proxy = await tx.session.get(m.TelegramProxy, sid, with_for_update=True)
            if proxy is None:
                return
            proxy.state, proxy.error, proxy.error_code = "installed", None, None
            proxy.running, proxy.checked_at = status.running, now
            if not status.running:
                proxy.telegram_ok = None
                return
            proxy.version, proxy.telegram_ok = status.version or proxy.version, status.telegram_ok
            if status.applied and await self._text(tx, proxy) == plan.text:  # nothing changed meanwhile
                proxy.pending = False
            for link in await tx.session.scalars(select(m.TelegramLink).where(m.TelegramLink.server_id == sid)):
                open_now, octets = status.usage.get(link.id, (0, 0))
                if open_now or (octets and octets != link.octets):
                    link.last_seen_at = now
                link.octets = octets

    async def _probe(self, sid: str) -> None:
        """Whether the port opens from outside: a firewall of the hoster is not visible on the server."""
        async with self.uow.query() as tx:
            server = await tx.servers.get(sid)
            proxy = await tx.session.get(m.TelegramProxy, sid)
        if server is None or proxy is None or proxy.port is None:
            return
        answer = await probe_tcp(server.ip, proxy.port, max(5.0, self.settings.monitor_timeout))
        async with self.uow.transaction() as tx:
            await tx.session.execute(
                update(m.TelegramProxy).where(m.TelegramProxy.server_id == sid).values(port_ok=answer.ok)
            )

    async def move(self, tx: UowTransaction, sid: str) -> int | None:
        """The server moves to another machine: the port to install the proxy on there, with the same links."""
        proxy = await tx.session.get(m.TelegramProxy, sid, with_for_update=True)
        if proxy is None or not _worked(proxy):
            return None
        self._mark(proxy)
        proxy.running = False
        return proxy.port
