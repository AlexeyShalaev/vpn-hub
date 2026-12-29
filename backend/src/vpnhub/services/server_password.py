"""A new server with a one-time password: the owner sets a new one from the panel, without a terminal.

The person types or accepts the new password in the panel, so it is never lost, whatever happens on the way.
"""

from __future__ import annotations

import asyncio
import re
from dataclasses import replace

import structlog

from vpnhub.api.config import Settings
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus, get_event_bus
from vpnhub.infra.provisioning.ssh import PasswordExpiredError, ServerCreds, SshClient, SshError
from vpnhub.infra.security import encrypt_secret
from vpnhub.infra.uow import Uow
from vpnhub.services.multihop import chain_operation
from vpnhub.services.protection import guarded_creds
from vpnhub.services.servers import ServerService

log = structlog.get_logger(__name__)

# goes through a terminal and through the rules of any system: printable ASCII without spaces
_GOOD = re.compile(r"[!-~]{12,64}")
_LOGIN_TRIES = 3
_RETRY_SECONDS = 2.0


async def note(uow: Uow, sid: str, expired: bool) -> bool:
    """Remember whether the server waits for a new password. True — it is news."""
    async with uow.transaction() as tx:
        server = await tx.session.get(m.Server, sid, with_for_update=True)
        if server is None or bool((server.system_info or {}).get("passwordExpired")) == expired:
            return False
        server.system_info = {**(server.system_info or {}), "passwordExpired": expired}
        return True


async def _works(creds: ServerCreds) -> bool:
    """True — commands run; False — a new password is wanted. SshError — could not log in."""
    try:
        async with SshClient(creds) as ssh:
            await ssh.run("true")
    except PasswordExpiredError:
        return False
    return True


def _reason(said: str) -> str:
    """The line that tells why `passwd` refused; the dialogue around it says nothing to the owner."""
    lines = [line.strip() for line in said.splitlines()]
    told = [
        line for line in lines if re.search(r"bad password|you must choose|too (short|simple)|unchanged", line, re.I)
    ]
    return told[0][:200] if told else ""


class ServerPasswordService:
    def __init__(self, uow: Uow, settings: Settings, bus: EventBus | None = None) -> None:
        self.uow = uow
        self.settings = settings
        self.bus = bus or get_event_bus()
        self.servers = ServerService(uow, settings, self.bus)

    async def renew(self, owner_id: str, sid: str, password: str) -> dict:
        if not _GOOD.fullmatch(password):
            raise BadRequest(key="server.password_rules")
        async with chain_operation(sid):
            async with self.uow.query() as tx:
                server = await self.servers._owned_live(tx, owner_id, sid)
                if server.ssh_auth != "password":
                    raise BadRequest(key="server.password_by_key")
                creds = guarded_creds(self.uow, server, self.settings.secret_key)
                endpoint = server.ip, server.ssh_port, server.ssh_user
            if password == creds.secret:
                raise BadRequest(key="server.password_same")
            await self._change(creds, password)
            async with self.uow.transaction() as tx:
                server = await self.servers._owned(tx, owner_id, sid)
                if endpoint != (server.ip, server.ssh_port, server.ssh_user):
                    raise BadRequest(key="server.password_unclear")
                server.ssh_secret_encrypted = encrypt_secret(self.settings.secret_key, password)
                server.system_info = {**(server.system_info or {}), "passwordExpired": False}
                for p in server.protocols:  # nothing was installed: these are free to be installed now
                    if p.error_code == PasswordExpiredError.code and not p.installed:
                        p.state, p.error, p.error_code = "absent", None, None
                await self.servers._audit(tx, owner_id, audit_types.SERVER_PASSWORD, server)
        log.info("server password renewed", server=sid)
        self.bus.publish(TOPIC_SERVER, sid)
        return await self.servers.get(owner_id, sid)

    async def _change(self, creds: ServerCreds, password: str) -> None:
        new = replace(creds, secret=password)
        try:
            if await _works(creds):
                raise BadRequest(key="server.password_not_expired")
            async with SshClient(creds) as ssh:
                said = await ssh.answer_password_change(password)
        except SshError as e:
            # an earlier attempt may have changed it and lost the connection right after that
            if await self._logs_in(new, tries=1):
                return
            raise BadRequest(key="server.password_failed", params={"error": str(e)}) from e
        if await self._logs_in(new):
            return
        if reason := _reason(said):
            raise BadRequest(key="server.password_refused", params={"error": reason})
        raise BadRequest(key="server.password_unclear")

    async def _logs_in(self, creds: ServerCreds, tries: int = _LOGIN_TRIES) -> bool:
        for left in reversed(range(tries)):
            try:
                return await _works(creds)
            except SshError:
                if left:
                    await asyncio.sleep(_RETRY_SECONDS)
        return False
