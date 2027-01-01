"""Background creation of keys for devices that configure themselves (app or subscription link).

Runs right after a device connects and then together with the server sync, so a new server or protocol
reaches the app without anyone pressing a button. Everything goes through client_gate and the protection
checks; pauses and traffic limits are respected, never lifted.
"""

from __future__ import annotations

import asyncio
import time
from dataclasses import dataclass
from typing import Any

import structlog
from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.core.errors import DomainError
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.ssh import SshClient, SshError
from vpnhub.infra.uow import Uow
from vpnhub.services.access import effective_access
from vpnhub.services.app_profile import AppProfile, Connection, is_active
from vpnhub.services.client_gate import ProtocolBusy, client_operation
from vpnhub.services.configs import ConfigService
from vpnhub.services.provisioning import record_pending_revoke

log = structlog.get_logger()

_PARALLEL_SERVERS = 4
_FIRST_RETRY = 60.0
_LONGEST_RETRY = 3600.0

_background: set[asyncio.Task[None]] = set()


@dataclass
class _Failure:
    count: int
    retry_at: float


_Key = tuple[str, str, str, str]

# Hub runs one process (see client_gate), so this state may live in memory: after a restart every
# missing key is simply tried once more.
_failures: dict[_Key, _Failure] = {}  # (device, program, server, protocol)
_server_locks: dict[str, asyncio.Lock] = {}


def failure_reason(device_id: str, program: str) -> Any:
    """FailureLookup for this program: the app shows "still trying" instead of an endless wait."""
    return lambda server_id, proto_id: "retrying" if (device_id, program, server_id, proto_id) in _failures else None


def _failed(key: _Key) -> None:
    count = _failures[key].count + 1 if key in _failures else 1
    _failures[key] = _Failure(count, time.monotonic() + min(_FIRST_RETRY * 2 ** (count - 1), _LONGEST_RETRY))


def _due(key: _Key) -> bool:
    return key not in _failures or time.monotonic() >= _failures[key].retry_at


class AppProvisioner:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.profile = AppProfile(uow, settings)
        self.configs = ConfigService(uow, settings)

    def schedule(self, device_id: str) -> None:
        """Start creating keys now; the caller does not wait for the servers."""
        task = asyncio.create_task(self._quietly(device_id))
        _background.add(task)
        task.add_done_callback(_background.discard)

    async def _quietly(self, device_id: str) -> None:
        try:
            await self.provision(device_id)
        except Exception:  # the next tick tries again
            log.warning("app keys: device failed", device=device_id, exc_info=True)

    async def run_tick(self) -> int:
        async with self.uow.query() as tx:
            apps = {
                (row[0], row[1]) for row in await tx.session.execute(select(m.DeviceApp.device_id, m.DeviceApp.program))
            }
        for key in [key for key in _failures if key[:2] not in apps]:
            del _failures[key]
        for device_id in {device_id for device_id, _program in apps}:
            await self._quietly(device_id)
        return len(apps)

    async def provision(self, device_id: str) -> None:
        async with self.uow.query() as tx:
            device = await tx.devices.get(device_id)
            if device is None or not await is_active(tx, await tx.users.get(device.user_id)):
                return
            programs = [app.program for app in device.apps]
        for program in programs:
            await self._program(device_id, program)

    async def _program(self, device_id: str, program: str) -> None:
        async with self.uow.query() as tx:
            device = await tx.devices.get(device_id)
            if device is None or device.app(program) is None:
                return
            views = await self.profile.inspect(tx, device, program, failure_reason(device_id, program))
            server_ids = [view.server.id for view in views if any(conn.missing for conn in view.connections)]
        limit = asyncio.Semaphore(_PARALLEL_SERVERS)

        async def one(server_id: str) -> None:
            async with limit, _server_locks.setdefault(server_id, asyncio.Lock()):
                await self._server(device_id, program, server_id)

        results = await asyncio.gather(*(one(sid) for sid in server_ids), return_exceptions=True)
        for server_id, result in zip(server_ids, results, strict=True):
            if isinstance(result, Exception):
                log.warning("app keys: server failed", device=device_id, server=server_id, exc_info=result)

    async def _server(self, device_id: str, program: str, server_id: str) -> None:
        # planned again under the lock: a parallel run may have created the keys already
        async with self.uow.query() as tx:
            device = await tx.devices.get(device_id)
            if device is None or device.app(program) is None:
                return
            views = await self.profile.inspect(tx, device, program, failure_reason(device_id, program))
            view = next((v for v in views if v.server.id == server_id), None)
            if view is None:
                return
            todo = [
                conn
                for conn in view.connections
                if conn.missing and _due((device_id, program, server_id, conn.spec.id))
            ]
            creds = self.profile.creds(view.server)
            if not todo or creds is None:
                return
            address = view.server.ip
            user_id = device.user_id
            name = self.configs.client_name(await tx.users.get(user_id), device, program)

        left = {conn.spec.id for conn in todo}
        created: set[str] = set()
        try:
            async with SshClient(creds) as ssh:
                for conn in todo:
                    try:
                        await self._add(ssh, device_id, program, server_id, address, conn, name)
                    except ProtocolBusy:
                        pass  # the container is being rebuilt, this is not a failure
                    except (SshError, OSError, ProvisioningError, DomainError) as e:
                        log.info("app keys: not created", server=server_id, proto=conn.spec.id, error=str(e))
                        _failed((device_id, program, server_id, conn.spec.id))
                    else:
                        created.add(conn.spec.label)
                        _failures.pop((device_id, program, server_id, conn.spec.id), None)
                    left.discard(conn.spec.id)
        except (SshError, OSError, DomainError) as e:
            log.info("app keys: server unreachable", server=server_id, error=str(e))
            for proto_id in left:
                _failed((device_id, program, server_id, proto_id))
        if created:
            await self._drop_if_access_lost(user_id, device_id, server_id, created)

    async def _add(
        self,
        ssh: SshClient,
        device_id: str,
        program: str,
        server_id: str,
        address: str,
        conn: Connection,
        name: str,
    ) -> None:
        with client_operation(server_id, [conn.spec.id]):
            client = await conn.provisioner.add_client(ssh, address, conn.port, name)
            await self.configs.persist_client(device_id, program, server_id, conn.spec, client, name)

    async def _drop_if_access_lost(self, user_id: str, device_id: str, server_id: str, created: set[str]) -> None:
        """Access may have been taken away while SSH was running: that revocation did not see the new keys."""
        async with self.uow.transaction() as tx:
            device = await tx.devices.get(device_id)
            if device is None:
                return
            access, _ = await effective_access(tx, user_id)
            allowed = access.get(server_id, set())
            extra = [
                c
                for c in device.configs
                if c.server_id == server_id and c.proto in created and c.vpn_type not in allowed
            ]
            await record_pending_revoke(tx, [(server_id, c.proto or "", c.client_id or "") for c in extra])
            for config in extra:
                await tx.session.delete(config)
