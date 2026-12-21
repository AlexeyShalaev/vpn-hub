"""Синтетический SSH и локальное выполнение apply-скрипта без Docker и сети."""

from __future__ import annotations

import asyncio
import hashlib
import json
import os
import subprocess
from pathlib import Path
from types import SimpleNamespace
from urllib.parse import parse_qs, urlsplit

import pytest

from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import xray_edit
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners.base import ServerMaterial
from vpnhub.infra.provisioning.provisioners.xray import XrayProvisioner
from vpnhub.infra.provisioning.ssh import SshResult

pytestmark = pytest.mark.unit


class FakeSSH:
    creds = SimpleNamespace(host="test.invalid", port=22)

    def __init__(self) -> None:
        self.clients = [{"id": "boot"}]
        self.stream = {"security": "reality", "network": "tcp"}
        self.rows = []
        self.restarts = 0
        self.reported: list[str] = []

    async def restarted(self, proto_id: str) -> None:
        self.reported.append(proto_id)

    async def run(self, cmd: str, *, stdin: str | None = None) -> SshResult:
        if not stdin:
            doc = {
                "stats": {},
                "inbounds": [
                    {"protocol": "vless", "settings": {"clients": self.clients}, "streamSettings": self.stream}
                ],
            }
            raw = json.dumps(self.rows if "clientsTable" in cmd else doc)
            await asyncio.sleep(0)
            return SshResult(raw, "", 0)
        config, *table = stdin.splitlines()
        assert "test-user" not in cmd
        self.clients = json.loads(config)["inbounds"][0]["settings"]["clients"]
        if table:
            self.rows = json.loads(table[0])
        self.restarts += int(cmd.endswith(" yes"))
        return SshResult("", "", 0)


async def test_concurrent_add_and_batched_revoke() -> None:
    ssh = FakeSSH()
    a, b = await asyncio.gather(*(XrayProvisioner(pc.XRAY).add_client(ssh, "", "", "test-user") for _ in range(2)))
    ids = {a.client_id, b.client_id}
    assert len(ids) == 2
    assert {row["clientId"] for row in ssh.rows} == ids
    assert {row["id"] for row in ssh.clients} == ids | {"boot"}
    assert all(row["flow"] == pc.XRAY_DEFAULT_FLOW and row["email"] == row["id"] for row in ssh.clients[1:])
    prov = XrayProvisioner(pc.XRAY)
    for _ in range(2):
        await prov.change_clients(ssh, ids, remove=True, revoke=True)
    assert ssh.clients == [{"id": "boot"}]
    assert not ssh.rows
    assert ssh.restarts == 3
    # Every applied restart reaches the history timeline; the no-op second revoke reports nothing.
    assert ssh.reported == ["xray"] * 3


async def test_xhttp_matches_live_transport_and_export() -> None:
    ssh = FakeSSH()
    ssh.stream.update(network="xhttp", xhttpSettings={"path": "/path+one"})
    material = ServerMaterial(xhttp_path="/other")
    prov = XrayProvisioner(pc.XRAY_XHTTP, material)
    with pytest.raises(ProvisioningError, match="XHTTP"):
        await prov.add_client(ssh, "", "", "test-user")
    assert not ssh.restarts
    material.xhttp_path = "/path+one"
    client = await prov.add_client(ssh, "", "", "test-user")
    assert "flow" not in ssh.clients[-1]
    result = prov.build_artifact(server_ip="2001:db8::1", port="443", server_name="test", client=client)
    parts = urlsplit(result.vless_url)
    query = parse_qs(parts.query)
    assert parts.hostname == "2001:db8::1"
    assert query["path"] == ["/path+one"]
    assert query["type"] == ["xhttp"] and query["mode"] == ["auto"]
    assert "flow" not in query


# Override every host entry point, including sudo. Only the script's file operations are real.
_FAKE = """
PATH=/usr/bin:/bin
sudo() {
    test "$1 $2" = "-n docker" || exit 99
    shift 2
    if [ "$1" = restart ]; then
        echo restart >> restarts
        if [ "$SCENARIO" = rollback ] && [ "$(wc -l < restarts)" -eq 1 ]; then return 1; fi
        return 0
    fi
    test "$1" = exec || exit 99
    shift
    if [ "$1" = -i ]; then shift; fi
    shift
    test "$1" = sh || exit 99
    shift 2
    script=$1
    shift
    sh -ec 'xray() { test "$1 $2" = "run -test" && test "$SCENARIO" != invalid; }
            pidof() { test "$1" = xray; }
            '"$script" "$@"
}
"""


@pytest.mark.parametrize(
    ("scenario", "expected", "restarts"), [("ok", 0, 1), ("invalid", 41, 0), ("stale", 42, 0), ("rollback", 44, 2)]
)
def test_apply_script(tmp_path: Path, scenario: str, expected: int, restarts: int) -> None:
    shell = "C:/Program Files/Git/bin/bash.exe" if os.name == "nt" else "/bin/sh"
    if not Path(shell).is_file():
        pytest.skip("local POSIX shell required")
    (tmp_path / "server.json").write_bytes(b"old")
    (tmp_path / "clientsTable").write_bytes(b"[]")
    old_hash = hashlib.sha256(b"other" if scenario == "stale" else b"old").hexdigest()
    rows_hash = hashlib.sha256(b"[]").hexdigest()
    script = _FAKE + xray_edit._SCRIPT.replace("/opt/amnezia/xray", ".")
    result = subprocess.run(  # noqa: S603
        [shell, "-c", script, "sh", "fake", old_hash, rows_hash, "yes"],
        input=b"new\n[1]\n",
        cwd=tmp_path,
        env={**os.environ, "SCENARIO": scenario},
        timeout=20,
        check=False,
    )
    assert result.returncode == expected
    assert (tmp_path / "server.json").read_text().strip() == ("new" if not expected else "old")
    assert (tmp_path / "clientsTable").read_text().strip() == ("[1]" if not expected else "[]")
    count = tmp_path / "restarts"
    assert (len(count.read_text().splitlines()) if count.exists() else 0) == restarts
    assert not (tmp_path / ".hub-edit").exists()


def test_stats_never_activates_api_on_public_listener() -> None:
    from vpnhub.infra.provisioning.provisioners.xray import _apply_stats_config

    doc = {"inbounds": [{"tag": "api"}]}
    with pytest.raises(ProvisioningError, match=r"127\.0\.0\.1"):
        _apply_stats_config(doc)
    assert "api" not in doc
