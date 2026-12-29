"""A connection that breaks while the server answers, against a real SSH server on this machine."""

from __future__ import annotations

import json
from types import SimpleNamespace

import asyncssh
import pytest

from vpnhub.infra.provisioning import script_runner, xray_edit
from vpnhub.infra.provisioning.constants import PROTOCOLS
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners import base
from vpnhub.infra.provisioning.ssh import DROPPED, ServerCreds, SshClient, SshError, SshResult

pytestmark = pytest.mark.unit

_PART = "amnezia-awg2|running\n"


class _Door(asyncssh.SSHServer):
    def begin_auth(self, username: str) -> bool:
        return False


@pytest.fixture
async def connect():
    servers = []

    async def _connect(end) -> SshClient:
        async def answer(process: asyncssh.SSHServerProcess) -> None:
            process.stdout.write(_PART)
            await process.stdout.drain()
            end(process)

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


def _abort(process) -> None:
    process.channel.get_connection().abort()


def _close_channel(process) -> None:
    process.close()


@pytest.mark.parametrize("end", [_abort, _close_channel])
async def test_a_part_of_an_answer_is_not_an_answer(connect, end) -> None:
    async with await connect(end) as ssh:
        with pytest.raises(SshError, match=DROPPED):
            await ssh.run("anything")


async def test_running_containers_are_not_reported_gone(connect) -> None:
    async with await connect(_abort) as ssh:
        with pytest.raises(SshError, match=DROPPED):
            await script_runner.already_installed_containers(ssh)


async def test_a_killed_command_is_still_an_answer(connect) -> None:
    async with await connect(lambda process: process.exit_with_signal("KILL")) as ssh:
        result = await ssh.run("anything")
    assert (result.stdout, result.exit_status) == (_PART, -1)


async def test_reading_xray_names_the_connection(connect) -> None:
    async with await connect(_abort) as ssh:
        with pytest.raises(ProvisioningError) as e:
            async with xray_edit.edit(ssh, PROTOCOLS["xray"]):
                pytest.fail("there is nothing to edit")
    assert e.value.code == "ssh"
    assert DROPPED in e.value.message


@pytest.mark.parametrize(
    ("stderr", "code"),
    [
        ("Error response from daemon: container 1f2e is not running", "container_stopped"),
        ("Error response from daemon: No such container: amnezia-xray", "container_missing"),
        ("cannot open server.json", "xray_read"),
    ],
)
async def test_reading_xray_names_the_cause(stderr: str, code: str) -> None:
    async def run(cmd: str, *, stdin: str | None = None) -> SshResult:
        return SshResult("", stderr, 1)

    ssh = SimpleNamespace(run=run, creds=SimpleNamespace(host="test.invalid", port=22))
    with pytest.raises(ProvisioningError) as e:
        async with xray_edit.edit(ssh, PROTOCOLS["xray"]):
            pytest.fail("there is nothing to edit")
    assert e.value.code == code


class _Table:
    """A container with a client table; `readable` is False while its reading fails."""

    def __init__(self, text: str, *, readable: bool = True) -> None:
        self.text, self.readable = text, readable

    async def read_container_text(self, container: str, path: str) -> str:
        return self.text if self.readable else ""

    async def run(self, cmd: str) -> SshResult:
        assert "test ! -s" in cmd
        return SshResult("", "", 0 if self.readable and not self.text else 1)

    async def upload_to_container(self, container: str, data: str, path: str, *, append: bool = False) -> None:
        self.text = data


_ROW = {"clientId": "old", "userData": {"clientName": "Old"}}


@pytest.mark.parametrize("change", ["append", "remove"])
async def test_an_unreadable_client_table_keeps_its_names(change: str) -> None:
    table = _Table(json.dumps([_ROW]), readable=False)
    if change == "append":
        await base.append_client_row(table, PROTOCOLS["awg"], "new", "New")
    else:
        await base.remove_client_row(table, PROTOCOLS["awg"], "old")
    assert json.loads(table.text) == [_ROW]


@pytest.mark.parametrize("text", ["", "[]", json.dumps([_ROW]), "{broken"])
async def test_a_readable_client_table_takes_a_new_row(text: str) -> None:
    table = _Table(text)
    await base.append_client_row(table, PROTOCOLS["awg"], "new", "New")
    ids = [row["clientId"] for row in json.loads(table.text)]
    assert ids == (["old", "new"] if "old" in text else ["new"])
    await base.remove_client_row(table, PROTOCOLS["awg"], "new")
    assert "new" not in table.text
