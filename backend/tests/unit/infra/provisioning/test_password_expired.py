"""A server that wants a new password, against a real SSH server on this machine."""

from __future__ import annotations

import asyncssh
import pytest

from vpnhub.core.i18n import request_lang
from vpnhub.infra.provisioning import remediation, script_runner
from vpnhub.infra.provisioning.constants import PROTOCOLS
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.ssh import PasswordExpiredError, ServerCreds, SshClient

# word for word from OpenSSH of Ubuntu 24.04 after `chage -d 0 root`
_SSHD = "WARNING: Your password has expired.\nPassword change required but no TTY available.\n"
_SUDO = "sudo: Account or password is expired, reset your password and try again\n"


class _Door(asyncssh.SSHServer):
    def begin_auth(self, username: str) -> bool:
        return False


@pytest.fixture
async def connect():
    servers = []

    async def _connect(stderr: str, status: int) -> SshClient:
        def answer(process: asyncssh.SSHServerProcess) -> None:
            process.stderr.write(stderr)
            process.exit(status)

        key = asyncssh.generate_private_key("ssh-ed25519")
        server = await asyncssh.listen(
            "127.0.0.1", 0, server_factory=_Door, server_host_keys=[key], process_factory=answer
        )
        servers.append(server)
        return SshClient(ServerCreds("127.0.0.1", server.get_port(), "root", "password", "x"))

    yield _connect
    for server in servers:
        server.close()
        await server.wait_closed()


@pytest.mark.parametrize("said", [_SSHD, _SUDO])
async def test_the_cause_is_named(connect, said: str) -> None:
    async with await connect(said, 1) as ssh:
        with pytest.raises(PasswordExpiredError):
            await ssh.run("uname -m")


async def test_a_command_that_worked_may_warn_about_the_password(connect) -> None:
    async with await connect(_SSHD, 0) as ssh:
        assert (await ssh.run("true")).exit_status == 0


async def test_an_installation_shows_what_to_do(connect) -> None:
    async with await connect(_SSHD, 1) as ssh:
        with pytest.raises(ProvisioningError) as awg:
            await AwgProvisioner(PROTOCOLS["awg"]).install(ssh, "192.0.2.1", "55424")
        with pytest.raises(ProvisioningError) as xray:
            await script_runner.setup_container(ssh, PROTOCOLS["xray"], {})
    assert awg.value.code == xray.value.code == "password_expired"
    hint = remediation.resolve(awg.value.code, str(awg.value))
    assert hint is not None and hint.kind == "manual" and hint.manual_steps


@pytest.mark.parametrize(
    ("lang", "title"), [("ru", "Сервер требует сменить пароль"), ("en", "The server wants a new password")]
)
def test_the_hint_speaks_both_languages(lang: str, title: str) -> None:
    token = request_lang.set(lang)  # type: ignore[arg-type]
    try:
        hint = remediation.resolve("password_expired", None)
        assert hint is not None
        shown = remediation.to_dict(hint)
    finally:
        request_lang.reset(token)
    assert shown["title"] == title
