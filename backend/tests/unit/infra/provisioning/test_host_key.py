"""The host key against a real SSH server on this machine."""

from __future__ import annotations

import asyncssh
import pytest

from vpnhub.infra.provisioning.ssh import ServerCreds, SshClient, SshError, fingerprint, read_host_key


class _Door(asyncssh.SSHServer):
    asked: list[str] = []

    def begin_auth(self, username: str) -> bool:
        self.asked.append(username)
        return True

    def password_auth_supported(self) -> bool:
        return True

    def validate_password(self, username: str, password: str) -> bool:
        self.asked.append(password)
        return password == "secret"


@pytest.fixture
async def door():
    _Door.asked = []
    key = asyncssh.generate_private_key("ssh-ed25519")
    async with asyncssh.listen("127.0.0.1", 0, server_factory=_Door, server_host_keys=[key]) as server:
        yield server.get_port(), " ".join(key.export_public_key("openssh").decode().split()[:2])


async def test_the_key_is_read_without_a_login(door) -> None:
    port, public = door
    assert await read_host_key("127.0.0.1", port) == public
    assert await read_host_key("127.0.0.1", port, like=public) == public
    assert fingerprint(public).startswith("SHA256:")
    rsa = asyncssh.generate_private_key("ssh-rsa", key_size=2048).export_public_key("openssh").decode()
    assert await read_host_key("127.0.0.1", port, like=rsa) is None  # answers, but is not that server
    assert _Door.asked == []


async def test_nobody_answers(door) -> None:
    port, _ = door
    with pytest.raises(OSError):
        await read_host_key("127.0.0.1", port + 1 if port < 65535 else port - 1, timeout=2)


async def test_a_login_tells_the_key_and_a_pinned_one_keeps_strangers_out(door) -> None:
    port, public = door
    seen: list[str] = []

    async def told(key: str) -> None:
        seen.append(key)

    async with SshClient(ServerCreds("127.0.0.1", port, "root", "password", "secret", on_host_key=told)):
        assert seen == [public]
    async with SshClient(ServerCreds("127.0.0.1", port, "root", "password", "secret", host_key=public)):
        pass
    _Door.asked = []
    stranger = asyncssh.generate_private_key("ssh-ed25519").export_public_key("openssh").decode()
    with pytest.raises(SshError):
        await SshClient(ServerCreds("127.0.0.1", port, "root", "password", "secret", host_key=stranger)).connect()
    assert "secret" not in _Door.asked
