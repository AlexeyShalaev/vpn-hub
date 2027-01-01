"""The same server at another address: look first, then change it everywhere the hub can reach.

The hub never changes an address by itself. A machine at the new address is taken for the same server only by its
SSH host key, and it is asked for that key before any login: the password must not go to a stranger.

What follows the address: the apps and the subscription links (the profile is built from `servers.ip`), files
downloaded from now on, monitoring, Outline on the server, chains that leave through this server. What cannot:
files given out before (`device_configs.handed_ip` remembers them) and clients made past the hub.
"""

from __future__ import annotations

import asyncio
import time
from collections import Counter
from collections.abc import Coroutine
from dataclasses import replace
from typing import Any

import structlog
from sqlalchemy import and_, delete, select, update
from sqlalchemy.ext.asyncio import AsyncSession

from vpnhub.api.config import Settings
from vpnhub.common.net import is_valid_host
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, DomainError
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus, get_event_bus
from vpnhub.infra.probe import probe_tcp
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import hostsystem
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners.base import ServerMaterial
from vpnhub.infra.provisioning.provisioners.outline import OutlineProvisioner
from vpnhub.infra.provisioning.script_runner import list_known_containers
from vpnhub.infra.provisioning.ssh import SshClient, SshError, fingerprint, read_host_key
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services import history
from vpnhub.services.multihop import chain_operation
from vpnhub.services.provisioning import ProvisioningService

log = structlog.get_logger(__name__)

TCP_PROTOS = (pc.XRAY.id, pc.XRAY_XHTTP.id, pc.OUTLINE.id)
_FOLLOW_TIMEOUT = 45


async def move(tx: UowTransaction, server: m.Server, ip: str, now: float) -> None:
    """Everything the hub remembers about the old address goes; files already given out are marked with it."""
    session = tx.session
    await session.execute(
        update(m.DeviceConfig)
        .where(m.DeviceConfig.server_id == server.id, m.DeviceConfig.handed_ip.is_(None))
        .values(handed_ip=server.ip)
    )
    o = m.ServerObservation
    await session.execute(delete(o).where(o.server_id == server.id, o.stage == history.REACH, o.result != "changed"))
    server.previous_ip, server.ip, server.ip_changed_at = server.ip, ip, now
    server.network_notes = None


async def outdated(session: AsyncSession, server_id: str, current: str, target: str) -> list[dict[str, Any]]:
    """People with files that do not lead to `target`. An app and a subscription link take the address themselves."""
    config = m.DeviceConfig
    rows = await session.execute(
        select(m.User.name, m.Device.id, m.Device.name, m.Device.platform, config.proto, config.handed_ip)
        .join(m.Device, m.Device.user_id == m.User.id)
        .join(config, config.device_id == m.Device.id)
        .outerjoin(m.DeviceApp, and_(m.DeviceApp.device_id == m.Device.id, m.DeviceApp.program == config.program))
        .where(
            config.server_id == server_id,
            config.status != "revoked",
            m.DeviceApp.device_id.is_(None),
        )
        .order_by(m.User.name, m.Device.name, config.proto)
    )
    people: dict[str, dict[str, dict[str, Any]]] = {}
    for person, device_id, name, platform, proto, handed in rows:
        if (handed or current) != target:
            devices = people.setdefault(person, {})
            device = devices.setdefault(device_id, {"name": name, "platform": platform, "protos": []})
            device["protos"].append(proto)
    return [{"name": person, "devices": list(devices.values())} for person, devices in people.items()]


async def outdated_telegram(session: AsyncSession, server_id: str, target: str) -> list[str]:
    """People whose link for Telegram does not lead to `target`."""
    rows = await session.execute(
        select(m.User.name, m.TelegramLink.handed_to)
        .join(m.TelegramLink, m.TelegramLink.user_id == m.User.id)
        .where(m.TelegramLink.server_id == server_id)
        .order_by(m.User.name)
    )
    return [name for name, handed in rows if (handed or "").split(" ")[0] != target]


class ServerAddressService:
    def __init__(self, uow: Uow, settings: Settings, bus: EventBus | None = None) -> None:
        from vpnhub.services.servers import ServerService  # noqa: PLC0415 — it uses `move` from here

        self.uow = uow
        self.settings = settings
        self.bus = bus or get_event_bus()
        self.servers = ServerService(uow, settings, self.bus)
        self.prov = ProvisioningService(uow, settings)

    async def info(self, owner_id: str, sid: str) -> dict:
        """The address now and before, and whose files still lead to the old one."""
        async with self.uow.query() as tx:
            server = await self.servers._owned(tx, owner_id, sid)
            return await self._impact(tx, server, server.ip)

    async def _impact(self, tx: UowTransaction, server: m.Server, target: str) -> dict:
        link, other = m.ChainLink, m.Server
        chains = await tx.session.execute(
            select(other.name, link.state)
            .join(link, link.entry_server_id == other.id)
            .where(link.exit_server_id == server.id)
            .order_by(other.name)
        )
        apps = await tx.session.scalars(
            select(m.DeviceApp.device_id)
            .join(
                m.DeviceConfig,
                and_(m.DeviceConfig.device_id == m.DeviceApp.device_id, m.DeviceConfig.program == m.DeviceApp.program),
            )
            .where(m.DeviceConfig.server_id == server.id, m.DeviceConfig.status != "revoked")
            .distinct()
        )
        return {
            "ip": server.ip,
            "previousIp": server.previous_ip,
            "changedAt": server.ip_changed_at,
            "people": await outdated(tx.session, server.id, server.ip, target),
            "telegram": await outdated_telegram(tx.session, server.id, target),
            "apps": len(apps.all()),
            "external": dict(Counter({p.proto: p.external_clients for p in server.protocols if p.external_clients})),
            "chains": [{"name": name, "ok": state == "linked"} for name, state in chains],
            "hubHere": hostsystem.update_blocker(server.system_info or {}) == "hub",
        }

    async def check(self, owner_id: str, sid: str, raw_ip: str) -> dict:
        """Look at the machine at the new address. Changes nothing."""
        ip = raw_ip.strip()
        async with self.uow.query() as tx:
            server = await self._ready(tx, owner_id, sid, ip)
            impact = await self._impact(tx, server, ip)
            proxy = await tx.session.get(m.TelegramProxy, sid)
        found, host_key = await self._look(server, ip)
        services = await self._services(server, proxy, ip, host_key) if host_key else {"login": None, "services": []}
        return {**impact, "ip": ip, **found, **services}

    async def _ready(self, tx: UowTransaction, owner_id: str, sid: str, ip: str) -> m.Server:
        if not is_valid_host(ip):
            raise BadRequest(key="server.invalid_host")
        server = await self.servers._owned_live(tx, owner_id, sid)
        if ip == server.ip:
            raise BadRequest(key="server.address_same")
        taken = await tx.session.scalar(
            select(m.Server.name).where(m.Server.owner_user_id == owner_id, m.Server.ip == ip, m.Server.id != sid)
        )
        if taken is not None:
            raise BadRequest(key="server.address_taken", params={"server": taken})
        if any(p.state == "installing" for p in server.protocols):
            raise BadRequest(key="server.protocol_busy")
        proxy = await tx.session.get(m.TelegramProxy, sid)
        if proxy is not None and proxy.state == "installing":
            raise BadRequest(key="telegram.busy")
        return server

    async def _look(self, server: m.Server, ip: str) -> tuple[dict, str | None]:
        """Who answers there: same (then with its host key) | different | unknown (nothing to compare with) | silent."""
        port, timeout = int(server.ssh_port or 22), max(5.0, self.settings.monitor_timeout)
        known = server.ssh_host_key
        if known is None:
            try:
                known = await read_host_key(server.ip, port, timeout=timeout)
            except OSError:
                known = None
        found: dict[str, Any] = {"result": "silent", "fingerprint": None, "known": None}
        try:
            key = await read_host_key(ip, port, like=known, timeout=timeout)
            stranger = key is None or (known is not None and key != known)
            if key is None:
                key = await read_host_key(ip, port, timeout=timeout)
        except OSError:
            return found, None
        found |= {"fingerprint": fingerprint(key) if key else None, "known": fingerprint(known) if known else None}
        if stranger or known is None:
            return {**found, "result": "different" if stranger else "unknown"}, None
        return {**found, "result": "same"}, known

    async def _services(self, server: m.Server, proxy: m.TelegramProxy | None, ip: str, host_key: str) -> dict:
        """Whether the VPN is ready there: answers | closed | running (UDP: cannot be asked) | stopped."""
        # proto, container, its TCP port or None
        installed = [
            (p.proto, pc.spec_by_id(p.proto).container, int(p.port or 0) if p.proto in TCP_PROTOS else None)
            for p in server.protocols
            if p.installed and p.proto in pc.PROTOCOLS
        ]
        if proxy is not None and proxy.state == "installed":
            installed.append(("telegram", pc.TELEGRAM_CONTAINER, proxy.port))
        creds = replace(self.prov.creds(server), host=ip, host_key=host_key, on_host_key=None)
        try:
            async with SshClient(creds, connect_timeout=10) as ssh:
                containers = await list_known_containers(ssh)
        except (SshError, OSError) as e:
            log.info("address check: no login", server=server.id, error=str(e))
            return {"login": False, "services": [{"proto": proto, "state": "unknown"} for proto, _, _ in installed]}

        async def state(proto: str, container: str, port: int | None) -> dict[str, str]:
            if not containers.get(container):
                return {"proto": proto, "state": "stopped"}
            if port is None:
                return {"proto": proto, "state": "running"}
            probe = await probe_tcp(ip, port, max(5.0, self.settings.monitor_timeout))
            return {"proto": proto, "state": "answers" if probe.ok else "closed"}

        return {"login": True, "services": list(await asyncio.gather(*(state(*one) for one in installed)))}

    async def change(self, owner_id: str, sid: str, raw_ip: str, fingerprint_seen: str | None = None) -> dict:
        """Move the server. The same address again only repeats what did not work the last time."""
        ip = raw_ip.strip()
        async with self.uow.query() as tx:
            server = await self.servers._owned_live(tx, owner_id, sid)
            repeat = ip == server.ip and server.ip_changed_at is not None
            if not repeat:
                server = await self._ready(tx, owner_id, sid, ip)
            link = m.ChainLink
            entries = list(await tx.session.scalars(select(link.entry_server_id).where(link.exit_server_id == sid)))
        host_key = server.ssh_host_key
        if not repeat:
            look, _ = await self._look(server, ip)
            if look["result"] == "silent":
                raise BadRequest(key="server.address_silent")
            if look["result"] == "different":
                raise BadRequest(key="server.address_other_server")
            if look["result"] == "unknown" and look["fingerprint"] != fingerprint_seen:
                raise BadRequest(key="server.address_confirm_key")
        async with chain_operation(sid, *entries):
            if not repeat:
                old = server.ip, server.ssh_port, server.protection_revision
                async with self.uow.transaction() as tx:
                    server = await self.servers._owned_live(tx, owner_id, sid)
                    if old != (server.ip, server.ssh_port, server.protection_revision):
                        raise BadRequest(key="server.policy_changed")
                    now = time.time()
                    await move(tx, server, ip, now)
                    # the same machine: what is known about its system and containers stays true
                    server.status, server.latency_ms, server.last_check_at = "unknown", None, None
                    server.probe_evidence = server.vpn_reports = None
                    self.servers._note(tx, owner_id, sid, now, "endpoint")
                    await self.servers._audit(tx, owner_id, audit_types.SERVER_ADDRESS, server)
            log.info("server address changed", server=sid, repeat=repeat, known_key=host_key is not None)
            outline, chains = await self._follow(sid, entries)
        self.bus.publish(TOPIC_SERVER, sid)
        await self.servers.check_and_sync(owner_id, sid)
        self.bus.publish(TOPIC_SERVER, sid)
        return {**await self.info(owner_id, sid), "outline": outline, "chainsMoved": chains}

    async def _follow(self, sid: str, entries: list[str]) -> tuple[bool | None, bool | None]:
        """Tell the new address to Outline on the server and to the servers that leave through this one."""

        async def attempt(what: str, work: Coroutine[Any, Any, None]) -> bool:
            try:
                async with asyncio.timeout(_FOLLOW_TIMEOUT):
                    await work
            except (SshError, ProvisioningError, DomainError, OSError, ValueError) as e:
                log.warning("address change: not everywhere", server=sid, what=what, error=str(e))
                return False
            return True

        async with self.uow.query() as tx:
            server = await tx.servers.get(sid)
        assert server is not None
        outline = next((p for p in server.protocols if p.proto == pc.OUTLINE.id and p.material_encrypted), None)
        outline_ok = await attempt("outline", self._move_outline(server, outline)) if outline else None
        moved = [await attempt(f"chain {entry}", self._move_chains(server, entry)) for entry in dict.fromkeys(entries)]
        return outline_ok, all(moved) if moved else None

    async def _move_outline(self, server: m.Server, sp: m.ServerProtocol) -> None:
        provisioner = self.prov.loaded_provisioner(sp)
        assert isinstance(provisioner, OutlineProvisioner)
        async with SshClient(self.prov.creds(server)) as ssh:
            material = await provisioner.set_hostname(ssh, server.ip)
        async with self.uow.transaction() as tx:
            row = await tx.session.get(m.ServerProtocol, sp.id, with_for_update=True)
            if row is not None:
                row.material_encrypted = self.prov._enc(material.as_dict())

    async def _move_chains(self, server: m.Server, entry_id: str) -> None:
        """The entry server keeps the address of its exit in the settings of Xray."""
        async with self.uow.transaction() as tx:
            entry = await tx.servers.get(entry_id)
            links = list(
                await tx.session.scalars(
                    select(m.ChainLink).where(
                        m.ChainLink.entry_server_id == entry_id, m.ChainLink.exit_server_id == server.id
                    )
                )
            )
            for link in links:  # until it is confirmed, the page must not say that the chain works
                link.state, link.error = "error", "exit_moved"
        assert entry is not None
        exits = [p for p in server.protocols if pc.spec_by_id(p.proto).kind == "xray" and p.installed and p.running]
        clients = {p.proto: await self.prov.client_ids(server, p) for p in exits}
        for link in links:
            exit_sp = next((p for p in exits if link.exit_client_id in clients[p.proto]), None)
            entry_sp = next((p for p in entry.protocols if p.proto == link.proto and p.installed), None)
            if exit_sp is None or entry_sp is None or link.exit_client_id is None:
                raise ValueError("the two ends of the chain were not found")
            material = ServerMaterial.from_dict(self.prov._dec(exit_sp.material_encrypted))
            await self.prov.set_chain(
                entry,
                entry_sp,
                exit_host=server.ip,
                exit_port=exit_sp.port,
                exit_material=material,
                exit_uuid=link.exit_client_id,
                exit_network="xhttp" if pc.spec_by_id(exit_sp.proto).xray_network == "xhttp" else "tcp",
                exit_path=material.xhttp_path or "",
            )
            async with self.uow.transaction() as tx:
                row = await tx.session.get(m.ChainLink, link.id)
                if row is not None:
                    row.state, row.error = "linked", None
