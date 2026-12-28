"""The first password of a new server, changed from the panel. The server is a real SSH server on this machine."""

from __future__ import annotations

import asyncssh
import pytest

import vpnhub.services.server_password as mod
from tests.factories.orm import make_server, make_server_protocol, make_user, seed
from vpnhub.core.errors import BadRequest, DomainError
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.security import decrypt_secret, encrypt_secret
from vpnhub.services.server_password import ServerPasswordService, note
from vpnhub.services.sync import SyncService

pytestmark = pytest.mark.integration

OLD, NEW = "from-the-letter", "Kp7wq-T2mzx-9hRtc"


class Host:
    """Behaves like sshd and `passwd` of Debian after `chage -d 0 root`."""

    def __init__(self) -> None:
        self.password, self.expired = OLD, True
        self.refuses = self.hangs_up = False
        self.port = 0

    async def session(self, process: asyncssh.SSHServerProcess) -> None:
        if process.command:
            if self.expired:
                process.stderr.write("Password change required but no TTY available.\n")
            process.exit(1 if self.expired else 0)
            return
        process.stdout.write("You must change your password now and login again!\nCurrent password: ")
        old = (await process.stdin.readline()).strip()
        process.stdout.write("\nNew password: ")
        first = (await process.stdin.readline()).strip()
        if self.refuses:
            process.stdout.write("\nBAD PASSWORD: it is based on a dictionary word\n")
            process.exit(1)
            return
        process.stdout.write("\nRetype new password: ")
        if old == self.password and first == (await process.stdin.readline()).strip():
            self.password, self.expired = first, False
        if self.hangs_up:
            process.channel.get_connection().abort()
            return
        process.exit(0)


@pytest.fixture
async def host(monkeypatch):
    it = Host()
    monkeypatch.setattr(mod, "_RETRY_SECONDS", 0)

    class Door(asyncssh.SSHServer):
        def password_auth_supported(self) -> bool:
            return True

        def validate_password(self, username: str, password: str) -> bool:
            return password == it.password

    key = asyncssh.generate_private_key("ssh-ed25519")
    async with asyncssh.listen(
        "127.0.0.1", 0, server_factory=Door, server_host_keys=[key], process_factory=it.session
    ) as server:
        it.port = server.get_port()
        yield it


@pytest.fixture
async def ready(uow, settings, session_maker, host):
    async with seed(session_maker) as session:
        owner = await make_user(session)
        server = await make_server(session, owner_id=owner.id, ip="127.0.0.1")
        server.ssh_port, server.ssh_auth = str(host.port), "password"
        server.ssh_secret_encrypted = encrypt_secret(settings.secret_key, OLD)
        broken = await make_server_protocol(session, server_id=server.id, proto="awg")
        broken.state, broken.installed, broken.running = "error", False, False
        broken.error, broken.error_code = "…", "password_expired"
    return ServerPasswordService(uow, settings), owner.id, server.id


async def _server(uow, sid: str) -> m.Server:
    async with uow.query() as tx:
        return await tx.servers.get(sid)


async def test_the_panel_sees_it_and_sets_a_new_password(ready, host, uow, settings) -> None:
    svc, owner, sid = ready
    assert (await SyncService(uow, settings).sync_server(sid))["reachable"] is False
    assert (await svc.servers.get(owner, sid))["passwordExpired"] is True

    result = await svc.renew(owner, sid, NEW)

    assert host.password == NEW and host.expired is False
    assert result["passwordExpired"] is False and result["secret"] == NEW
    assert [(p["state"], p["errorCode"]) for p in result["protocols"]] == [("absent", None)]


async def test_a_refused_password_changes_nothing_and_says_why(ready, host, uow, settings) -> None:
    svc, owner, sid = ready
    host.refuses = True
    with pytest.raises(BadRequest) as error:
        await svc.renew(owner, sid, NEW)
    assert "dictionary word" in str(error.value.params)
    assert decrypt_secret(settings.secret_key, (await _server(uow, sid)).ssh_secret_encrypted) == OLD


async def test_a_connection_lost_after_the_change_does_not_lose_the_password(ready, host, uow, settings) -> None:
    svc, owner, sid = ready
    host.hangs_up = True
    assert (await svc.renew(owner, sid, NEW))["secret"] == NEW


async def test_the_same_password_can_be_sent_again(ready, host, uow, settings) -> None:
    svc, owner, sid = ready
    host.password, host.expired = NEW, False  # changed by an attempt whose answer never came
    assert (await svc.renew(owner, sid, NEW))["secret"] == NEW


async def test_a_server_that_asks_for_nothing_is_left_alone(ready, host) -> None:
    svc, owner, sid = ready
    host.expired = False
    with pytest.raises(BadRequest) as error:
        await svc.renew(owner, sid, NEW)
    assert error.value.key == "server.password_not_expired" and host.password == OLD


@pytest.mark.parametrize("bad", ["short", "with space 12345", "пароль-по-русски", "line\nbreak-123456", OLD])
async def test_a_password_that_will_not_do(ready, host, bad: str) -> None:
    svc, owner, sid = ready
    with pytest.raises(BadRequest):
        await svc.renew(owner, sid, bad)
    assert host.password == OLD


async def test_only_the_owner_and_only_without_protection(ready, host, uow, settings) -> None:
    svc, owner, sid = ready
    with pytest.raises(DomainError):
        await svc.renew("somebody", sid, NEW)
    await svc.servers.change_protection(owner, sid, "isolated", 0, True)
    with pytest.raises(DomainError):
        await svc.renew(owner, sid, NEW)
    assert host.password == OLD


async def test_a_server_with_a_key_needs_a_terminal(ready, host, uow) -> None:
    svc, owner, sid = ready
    async with uow.transaction() as tx:
        (await tx.servers.get(sid)).ssh_auth = "key"
    with pytest.raises(BadRequest) as error:
        await svc.renew(owner, sid, NEW)
    assert error.value.key == "server.password_by_key"


async def test_the_note_is_news_only_once(ready, uow) -> None:
    _, _, sid = ready
    assert [await note(uow, sid, x) for x in (False, True, True, False)] == [False, True, False, True]
