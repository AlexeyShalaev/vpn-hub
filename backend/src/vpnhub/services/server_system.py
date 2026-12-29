"""The operating system of a server: what runs there, protection at once, update with a restart.

The hub never updates or restarts a server by itself: `start_update` runs only on the owner's confirmed
request. The packages are updated by a unit on the server, the phase is kept in `servers.system_update`,
so a restart of the hub in the middle is safe: `resume` (called by the sync tick) goes on from there.

Phases: updating → restarting → checking → done | error (with a code the panel explains).
"""

from __future__ import annotations

import asyncio
import time
from collections import Counter
from typing import Any

import structlog
from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, DomainError
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus, get_event_bus
from vpnhub.infra.probe import probe_tcp
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import hostsystem, templates
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners.outline import OutlineProvisioner
from vpnhub.infra.provisioning.ssh import SshClient, SshError
from vpnhub.infra.uow import Uow
from vpnhub.services.multihop import chain_operation
from vpnhub.services.protection import guarded_creds
from vpnhub.services.provisioning import ProvisioningService
from vpnhub.services.server_address import TCP_PROTOS
from vpnhub.services.servers import ServerService

log = structlog.get_logger(__name__)

PACKAGES_EVERY = 22 * 3600
UPDATE_TIMEOUT = 45 * 60
RESTART_TIMEOUT = 10 * 60
CHECK_TIMEOUT = 4 * 60
POLL_SECONDS = 5.0
WATCH_LOST_FOR = 7 * 86400  # a server that did not come back is looked for this long
MAINTENANCE_SECONDS = 30 * 60

_UNIT = "vpnhub-update"
_DIR = "/var/lib/vpnhub"
_ACTIVE = ("updating", "restarting", "checking")
# What must be alive inside the container: a process name or a network interface. A container alone proves
# nothing, start.sh keeps it running without its VPN.
_ALIVE = {
    pc.AWG.id: "awg0",
    pc.AWG_LEGACY.id: "wg0",
    pc.XRAY.id: "xray",
    pc.XRAY_XHTTP.id: "xray",
    pc.OPENVPN.id: "openvpn",
    pc.OUTLINE.id: "outline-ss-serv",
    pc.HYSTERIA2.id: "hysteria",
    "telegram": "telemt",
}

_running: set[str] = set()  # servers this process is updating right now
_tasks: set[asyncio.Task] = set()


class UpdateFailedError(Exception):
    def __init__(self, code: str, detail: str | None = None) -> None:
        super().__init__(code)
        self.code, self.detail = code, detail


def _container(pid: str) -> str:
    return pc.TELEGRAM_CONTAINER if pid == "telegram" else pc.spec_by_id(pid).container


def is_updating(server: m.Server) -> bool:
    return (server.system_update or {}).get("phase") in _ACTIVE


class ServerSystemService:
    def __init__(self, uow: Uow, settings: Settings, bus: EventBus | None = None) -> None:
        self.uow = uow
        self.settings = settings
        self.bus = bus or get_event_bus()
        self.servers = ServerService(uow, settings, self.bus)

    # ---- facts ----

    async def refresh(self, sid: str, *, packages: bool | None = None) -> bool:
        """Read the system of the server and store the facts. False — it could not be read.

        packages: whether to look for updates; None — only when the last look is a day old.
        """
        async with self.uow.query() as tx:
            server = await tx.servers.get(sid)
            if server is None or server.archived_at is not None or server.protection_mode != "normal":
                return False
            creds = guarded_creds(self.uow, server, self.settings.secret_key)
            endpoint = server.ip, server.ssh_port, server.protection_revision
            old = dict(server.system_info or {})
            installing = any(p.state == "installing" for p in server.protocols)
        now = time.time()
        async with SshClient(creds, connect_timeout=self.settings.monitor_timeout) as ssh:
            facts = await hostsystem.read_system(ssh)
            if not facts:
                return False
            due = now - (old.get("packagesAt") or 0) > PACKAGES_EVERY or old.get("bootId") != facts["bootId"]
            if packages or (packages is None and due and not installing):
                found = await hostsystem.read_packages(ssh)
                facts |= {**found, "packagesAt": now} if found else {}
        info = {**old, **facts, "checkedAt": now, "passwordExpired": False}
        if info.get("kernelOffered") in (info["kernel"], info["kernelInstalled"]):
            info["kernelOffered"] = None
        waits = info["kernelInstalled"] or info["rebootRequired"] or info.get("kernelOffered")
        info["pendingSince"] = (old.get("pendingSince") or now) if waits else None
        async with self.uow.transaction() as tx:
            server = await tx.session.get(m.Server, sid, with_for_update=True)
            if server is None or endpoint != (server.ip, server.ssh_port, server.protection_revision):
                return False
            server.system_info = info
        return True

    async def check(self, owner_id: str, sid: str) -> dict:
        """The owner asks to look again, package lists included."""
        async with self.uow.query() as tx:
            await self.servers._owned_live(tx, owner_id, sid)
        await self._look(sid)
        return await self.servers.get(owner_id, sid)

    async def _look(self, sid: str) -> None:
        try:
            if await self.refresh(sid, packages=True):
                return
        except (SshError, OSError) as e:
            raise BadRequest(key="server.operation_failed", params={"error": str(e)}) from e
        raise BadRequest(key="server.system_unreadable")

    # ---- protection at once ----

    async def protect(self, owner_id: str, sid: str) -> dict:
        """The "Fix" of an unprotected server: drop IPv4 TCP packets with IP options. Needs no restart."""
        async with self.uow.query() as tx:
            server = await self.servers._owned_live(tx, owner_id, sid)
        try:
            await ProvisioningService(self.uow, self.settings).run_fix(server, "guard_ip_options")
        except (SshError, ProvisioningError) as e:
            raise BadRequest(key="server.fix_failed", params={"error": str(e)}) from e
        await self._look(sid)
        async with self.uow.transaction() as tx:
            server = await self.servers._owned(tx, owner_id, sid)
            await self.servers._audit(tx, owner_id, audit_types.SERVER_GUARD, server)
        self.bus.publish(TOPIC_SERVER, sid)
        return await self.servers.get(owner_id, sid)

    # ---- update with a restart ----

    async def update_preview(self, owner_id: str, sid: str) -> dict:
        """Who will be without VPN while the server restarts."""
        async with self.uow.query() as tx:
            server = await self.servers._owned(tx, owner_id, sid)
            rows = await tx.session.execute(
                select(m.User.name, m.Device.id)
                .join(m.Device, m.Device.user_id == m.User.id)
                .join(m.DeviceConfig, m.DeviceConfig.device_id == m.Device.id)
                .where(m.DeviceConfig.server_id == sid, m.DeviceConfig.status == "active")
                .distinct()
            )
            people = Counter(name for name, _ in rows)
            chains = await tx.session.scalars(
                select(m.Server.name)
                .join(m.ChainLink, m.ChainLink.entry_server_id == m.Server.id)
                .where(m.ChainLink.exit_server_id == sid)
                .distinct()
            )
            return {
                "people": [{"name": name, "devices": n} for name, n in sorted(people.items())],
                "external": sum(p.external_clients for p in server.protocols if p.installed),
                "chainedServers": sorted(chains),
                "blocker": hostsystem.update_blocker(server.system_info or {}),
            }

    async def start_update(self, owner_id: str, sid: str, *, confirmed: bool) -> dict:
        if not confirmed:
            raise BadRequest(key="server.update_confirm_required")
        async with chain_operation(sid), self.uow.transaction() as tx:
            server = await self.servers._owned_live(tx, owner_id, sid)
            if server.status != "online":
                raise BadRequest(key="server.must_be_online")
            if not server.system_info or hostsystem.update_blocker(server.system_info):
                raise BadRequest(key="server.update_by_hand")
            if any(p.state == "installing" for p in server.protocols):
                raise BadRequest(key="server.protocol_busy")
            proxy = await tx.session.get(m.TelegramProxy, sid)
            if proxy is not None and proxy.state == "installing":
                raise BadRequest(key="telegram.busy")
            now = time.time()
            server.system_update = {"phase": "updating", "code": "lists", "startedAt": now}
            if not await self.servers._active_windows(tx, owner_id, sid, now):
                window = m.ServerMaintenanceWindow(
                    server_id=sid, owner_user_id=owner_id, starts_at=now, ends_at=now + MAINTENANCE_SECONDS
                )
                tx.session.add(window)
                await tx.session.flush()
                server.system_update = {**server.system_update, "windowId": window.id}
            await self.servers._audit(tx, owner_id, audit_types.SERVER_UPDATE, server)
        self.bus.publish(TOPIC_SERVER, sid)
        self.spawn(sid)
        return await self.servers.get(owner_id, sid)

    async def resume(self) -> None:
        """Go on with updates a restart of the hub interrupted, and look for servers that did not come back."""
        async with self.uow.query() as tx:
            servers = await tx.servers.active()
        for server in servers:
            job = server.system_update or {}
            lost = job.get("code") == "not_back" and time.time() - job["startedAt"] < WATCH_LOST_FOR
            if is_updating(server) or lost:
                self.spawn(server.id)

    def spawn(self, sid: str) -> None:
        if sid in _running:
            return
        _running.add(sid)
        task = asyncio.ensure_future(self._run(sid))
        _tasks.add(task)
        task.add_done_callback(_tasks.discard)
        task.add_done_callback(lambda _: _running.discard(sid))

    async def _run(self, sid: str) -> None:
        try:
            job = await self._job(sid)
            if job.get("phase") == "updating":
                await self._update_packages(sid, job)
                job = await self._save(sid, phase="restarting", code=None, restartAt=time.time())
            if job.get("phase") in ("restarting", "error"):
                if not await self._restart(sid, job):
                    return
                job = await self._save(sid, phase="checking", code=None, detail=None)
            if job.get("phase") == "checking":
                code = await self._check(sid, job)
                await self._finish(sid, "done", code)
        except UpdateFailedError as e:
            await self._finish(sid, "error", e.code, e.detail)
        except (SshError, OSError) as e:
            await self._finish(sid, "error", "ssh", str(e))
        except DomainError:  # protection was switched on or the server was archived meanwhile
            await self._finish(sid, "error", "stopped")
        except Exception as e:
            log.exception("system update failed", server=sid)
            await self._finish(sid, "error", "internal", type(e).__name__)

    async def _server(self, sid: str) -> m.Server:
        async with self.uow.query() as tx:
            server: m.Server | None = await tx.servers.get(sid)
        if server is None:
            raise UpdateFailedError("stopped")
        return server

    async def _job(self, sid: str) -> dict[str, Any]:
        return dict((await self._server(sid)).system_update or {})

    async def _save(self, sid: str, **changes: Any) -> dict[str, Any]:
        async with self.uow.transaction() as tx:
            server = await tx.session.get(m.Server, sid, with_for_update=True)
            if server is None:
                raise UpdateFailedError("stopped")
            server.system_update = {**(server.system_update or {}), **changes}
            job = dict(server.system_update)
        self.bus.publish(TOPIC_SERVER, sid)
        return job

    async def _finish(self, sid: str, phase: str, code: str | None, detail: str | None = None) -> None:
        log.info("system update finished", server=sid, phase=phase, code=code)
        async with self.uow.transaction() as tx:
            server = await tx.session.get(m.Server, sid, with_for_update=True)
            if server is None:
                return
            job = server.system_update or {}
            changes = {"phase": phase, "code": code, "detail": detail, "finishedAt": time.time()}
            server.system_update = {**job, **changes}
            window = await tx.session.get(m.ServerMaintenanceWindow, job.get("windowId", ""))
            if window is not None and code != "not_back":
                window.ends_at = min(window.ends_at, time.time())
        self.bus.publish(TOPIC_SERVER, sid)

    async def _ssh(self, sid: str) -> SshClient:
        creds = guarded_creds(self.uow, await self._server(sid), self.settings.secret_key)
        return SshClient(creds, connect_timeout=10)

    async def _update_packages(self, sid: str, job: dict[str, Any]) -> None:
        """Start the unit on the server (once) and follow its status file."""
        if not job.get("before"):
            async with await self._ssh(sid) as ssh:
                facts = await hostsystem.read_system(ssh)
                if not facts:
                    raise UpdateFailedError("internal")
                before = await self._health(sid, ssh)
                script = templates.load_shared("update_system.sh")
                await ssh.run(
                    f"sudo -n sh -c 'mkdir -p {_DIR} && rm -f {_DIR}/update.status && cat > {_DIR}/update.sh'",
                    stdin=script,
                )
                await self._save(sid, before=before, bootId=facts["bootId"], kernel=facts["kernel"])
                started = await ssh.run(
                    f"sudo -n systemctl reset-failed {_UNIT} 2>/dev/null; "
                    f"sudo -n systemd-run --collect --unit={_UNIT} "
                    f"sh -c 'exec sh {_DIR}/update.sh > {_DIR}/update.log 2>&1'"
                )
                if started.exit_status != 0:
                    raise UpdateFailedError("internal", started.output[-300:])

        deadline = job["startedAt"] + UPDATE_TIMEOUT
        idle = 0
        while time.time() < deadline:
            try:
                async with await self._ssh(sid) as ssh:
                    while time.time() < deadline:
                        # the unit first: a status written before it ended is still read after it
                        alive = (await ssh.run(f"systemctl is-active {_UNIT}")).stdout.strip() in (
                            "active",
                            "activating",
                        )
                        status = (await ssh.run(f"sudo -n cat {_DIR}/update.status")).stdout.strip()
                        if status == "ready":
                            return
                        if status.startswith("error "):
                            raise UpdateFailedError(status.removeprefix("error "), await self._log_tail(ssh))
                        idle = 0 if alive else idle + 1
                        if idle >= 3:
                            raise UpdateFailedError("interrupted", await self._log_tail(ssh))
                        if status and status != job.get("code"):
                            job = await self._save(sid, code=status)
                        await asyncio.sleep(POLL_SECONDS)
            except (SshError, OSError):
                await asyncio.sleep(POLL_SECONDS)
        raise UpdateFailedError("timeout")

    @staticmethod
    async def _log_tail(ssh: SshClient) -> str | None:
        out = (await ssh.run(f"sudo -n tail -n 40 {_DIR}/update.log")).stdout
        lines = [line for line in out.splitlines() if line.startswith(("E:", "dpkg: error", "Err:"))]
        return "\n".join(lines[-3:])[:600] or None

    async def _restart(self, sid: str, job: dict[str, Any]) -> bool:
        """Restart the server and wait until it answers with another boot id.

        A server that did not come back in time is only looked at, once per tick. False — still away.
        """
        lost = job.get("phase") == "error"
        deadline = time.time() if lost else job["restartAt"] + RESTART_TIMEOUT
        asked = answered = False
        while True:
            try:
                async with await self._ssh(sid) as ssh:
                    boot_id = (await ssh.run("cat /proc/sys/kernel/random/boot_id")).stdout.strip()
                    if boot_id and boot_id != job.get("bootId"):
                        return True
                    answered = True
                    if boot_id and not asked and not lost:
                        # delayed, so that this session ends in order
                        sent = await ssh.run(
                            "sudo -n systemd-run --on-active=2 --timer-property=AccuracySec=100ms systemctl reboot"
                        )
                        asked = sent.exit_status == 0
            except (SshError, OSError):
                answered = False
            if lost:
                return False
            if time.time() >= deadline:
                raise UpdateFailedError("not_restarted" if answered else "not_back")
            await asyncio.sleep(POLL_SECONDS)

    async def _check(self, sid: str, job: dict[str, Any]) -> str | None:
        """Everything that worked before works again; what the owner had stopped stays stopped."""
        before: dict[str, str] = job.get("before") or {}
        deadline = time.time() + CHECK_TIMEOUT
        down = sorted(before)
        while True:
            try:
                async with await self._ssh(sid) as ssh:
                    if pc.OUTLINE.id in before:  # its firewall rule does not survive a restart
                        port = await self._port(sid, pc.OUTLINE.id)
                        await OutlineProvisioner(pc.OUTLINE).open_firewall(ssh, port)
                    now = await self._health(sid, ssh)
                    for pid, state in before.items():
                        # `docker stop` does not outlive a restart of Docker (--restart always)
                        if state == "stopped" and now.get(pid, "stopped") != "stopped":
                            await ssh.run(f"sudo -n docker stop {_container(pid)}")
                order = ("stopped", "started", "alive", "answers")
                down = [
                    pid for pid, state in before.items() if order.index(now.get(pid, "stopped")) < order.index(state)
                ]
            except (SshError, OSError):
                pass
            if not down or time.time() >= deadline:
                break
            await asyncio.sleep(POLL_SECONDS)

        from vpnhub.services.sync import SyncService  # noqa: PLC0415 — sync calls this module

        # also puts back the pauses AmneziaWG keeps in memory only
        await SyncService(self.uow, self.settings, self.bus).sync_server(sid)
        try:
            await self.refresh(sid, packages=True)
        except (SshError, OSError) as e:
            log.warning("system facts after update failed", server=sid, error=str(e))
        if down:
            raise UpdateFailedError("protocols_down", ",".join(sorted(down)))
        info = (await self._server(sid)).system_info or {}
        return "old_kernel" if info.get("kernel") == job.get("kernel") and info.get("kernelInstalled") else None

    async def _port(self, sid: str, proto_id: str) -> str:
        server = await self._server(sid)
        return next((p.port for p in server.protocols if p.proto == proto_id and p.port), "") or ""

    async def _health(self, sid: str, ssh: SshClient) -> dict[str, str]:
        """proto → stopped | started (container only) | alive (its VPN runs) | answers (its TCP port opens)."""
        server = await self._server(sid)
        async with self.uow.query() as tx:
            proxy = await tx.session.get(m.TelegramProxy, sid)
        installed = [
            (sp.proto, int(sp.port or 0) if sp.proto in TCP_PROTOS else None) for sp in server.protocols if sp.installed
        ]
        if proxy is not None and proxy.state == "installed":
            installed.append(("telegram", proxy.port))
        out: dict[str, str] = {}
        for pid, port in installed:
            if pid not in _ALIVE:
                continue
            box = _container(pid)
            res = await ssh.run(
                f"sudo -n docker inspect -f '{{{{.State.Running}}}}' {box} && "
                f"sudo -n docker exec {box} sh -c 'cat /proc/[0-9]*/comm; ls /sys/class/net'"
            )
            words = res.stdout.split()
            if not words or words[0] != "true":
                out[pid] = "stopped"
            elif _ALIVE[pid] not in words:
                out[pid] = "started"
            elif port is not None and (await probe_tcp(server.ip, port, self.settings.monitor_timeout)).ok:
                out[pid] = "answers"
            else:
                out[pid] = "alive"
        return out
