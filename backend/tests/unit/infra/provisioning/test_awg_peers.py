"""AmneziaWG peers: the config file and the live interface must agree after every change.

The fake container keeps the config file and the live peer set apart, like a real container:
`syncconf` copies the file to the live interface only when it succeeds. Before the fix a failed
`syncconf` was ignored, so a revoked key kept working until the container restarted while the
Hub had already deleted its config.
"""

from __future__ import annotations

import asyncio
import re
from types import SimpleNamespace

import pytest

from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ServerMaterial
from vpnhub.infra.provisioning.ssh import SshResult

pytestmark = pytest.mark.unit

SPEC = pc.spec_by_id("awg")
CONF = SPEC.server_config_path
INTERFACE = "[Interface]\nPrivateKey = SERVER\nAddress = 10.8.1.0/24\nListenPort = 55424\n\n"


def _peer(key: str, ip: str) -> str:
    return f"[Peer]\nPublicKey = {key}\nPresharedKey = PSK\nAllowedIPs = {ip}/32\n\n"


def _file_peers(box: Container) -> list[str]:
    return re.findall(r"PublicKey = (\S+)", box.files[CONF])


_GLUED = re.compile(r"\S\[(Peer|Interface)\]")


class Container:
    """Config file + live interface. Failure switches model a broken `syncconf` / `set peer remove`.

    Like the real SshClient, reads are stripped; like the real `syncconf`, a section header glued
    to the previous line is rejected.
    """

    def __init__(self, conf: str, live: set[str] | None = None) -> None:
        self.creds = SimpleNamespace(host="203.0.113.10", port=22)
        self.files = {CONF: conf}
        self.live = set(re.findall(r"PublicKey = (\S+)", conf)) if live is None else live
        self.syncconf_ok = True
        self.remove_ok = True
        self.show_ok = True
        self.iptables_ok = True
        self.uploads: list[str] = []

    def _res(self, ok: bool, stdout: str = "", stderr: str = "boom") -> SshResult:
        return SshResult(stdout=stdout, stderr="" if ok else stderr, exit_status=0 if ok else 1)

    async def run(self, cmd: str, *, stdin: str | None = None) -> SshResult:
        if "syncconf" in cmd:
            ok = self.syncconf_ok and not _GLUED.search(self.files[CONF])
            if ok:
                self.live = set(re.findall(r"PublicKey = (\S+)", self.files[CONF]))
            return self._res(ok, stderr="Line unrecognized")
        if " show " in cmd and cmd.endswith(" peers"):
            return self._res(self.show_ok, stdout="\n".join(sorted(self.live)))
        if " set " in cmd and cmd.endswith(" remove"):
            if self.remove_ok:
                self.live.discard(cmd.split(" peer ", 1)[1].rsplit(" ", 1)[0].strip("'"))
            return self._res(self.remove_ok)
        if "iptables" in cmd:
            return self._res(self.iptables_ok)
        return self._res(True)

    async def read_container_text(self, container: str, path: str) -> str:
        text = self.files.get(path, "").strip()
        await asyncio.sleep(0)  # a real read returns a snapshot after a network round trip
        return text

    async def upload_to_container(self, container: str, text: str, path: str, append: bool = False) -> None:
        if path == CONF:
            self.uploads.append(text)
        self.files[path] = self.files.get(path, "") + text if append else text


def _prov() -> AwgProvisioner:
    from vpnhub.infra.provisioning.awg_params import generate

    return AwgProvisioner(SPEC, params=generate(True), material=ServerMaterial(server_public_key="S", psk="PSK"))


async def test_revoke_removes_the_peer_from_file_and_live_interface() -> None:
    box = Container(INTERFACE + _peer("A", "10.8.1.2") + _peer("B", "10.8.1.3"))
    await _prov().revoke_client(box, "A")
    assert _file_peers(box) == ["B"] and box.files[CONF].startswith("[Interface]")
    assert box.live == {"B"}


async def test_revoke_with_failed_syncconf_falls_back_to_direct_removal() -> None:
    box = Container(INTERFACE + _peer("A", "10.8.1.2"))
    box.syncconf_ok = False
    await _prov().revoke_client(box, "A")
    assert box.live == set() and _file_peers(box) == []


async def test_revoke_that_leaves_the_key_live_is_an_error() -> None:
    """The old code reported this as a successful revoke, and the Hub deleted the config."""
    box = Container(INTERFACE + _peer("A", "10.8.1.2"))
    box.syncconf_ok = box.remove_ok = False
    with pytest.raises(ProvisioningError) as error:
        await _prov().revoke_client(box, "A")
    assert error.value.code == "awg_apply_failed" and "Line unrecognized" in str(error.value)
    assert box.live == {"A"}


async def test_revoke_removes_a_key_that_is_only_on_the_live_interface() -> None:
    """A key left live by an earlier unapplied revoke is still revocable (retry is a no-op on the file)."""
    box = Container(INTERFACE, live={"A"})
    await _prov().revoke_client(box, "A")
    assert box.live == set() and box.uploads == []


async def test_revoke_never_writes_a_config_built_from_a_failed_read() -> None:
    """An empty read used to produce an empty awg0.conf: no interface key and no peers."""
    box = Container(INTERFACE + _peer("A", "10.8.1.2"))
    box.files[CONF] = ""
    with pytest.raises(ProvisioningError):
        await _prov().revoke_client(box, "A")
    assert box.uploads == []


async def test_add_client_that_does_not_reach_the_live_interface_is_rolled_back() -> None:
    box = Container(INTERFACE + _peer("A", "10.8.1.2"))
    box.syncconf_ok = False
    with pytest.raises(ProvisioningError) as error:
        await _prov().add_client(box, "203.0.113.10", "55424", "Alex · Laptop")
    assert error.value.code == "awg_apply_failed"
    assert _file_peers(box) == ["A"]  # no key nobody owns


async def test_add_client_is_live_and_in_the_file() -> None:
    box = Container(INTERFACE)
    client = await _prov().add_client(box, "203.0.113.10", "55424", "Alex · Laptop")
    assert client.client_id in box.live and _file_peers(box) == [client.client_id]


async def test_add_after_revoke_keeps_every_section_on_its_own_line() -> None:
    """The read is stripped, so a rewrite used to end without a newline and the next appended
    [Peer] was glued to the last line; syncconf then rejected the file for good."""
    box = Container(INTERFACE + _peer("A", "10.8.1.2") + _peer("B", "10.8.1.3"))
    prov = _prov()
    await prov.revoke_client(box, "A")
    client = await prov.add_client(box, "203.0.113.10", "55424", "Alex · Laptop")
    assert not _GLUED.search(box.files[CONF]) and box.files[CONF].endswith("\n")
    assert box.live == {"B", client.client_id}


async def test_a_glued_config_is_repaired_by_the_next_change() -> None:
    """Files written by older versions: every change failed while the file stayed glued."""
    glued = INTERFACE + _peer("A", "10.8.1.2").rstrip("\n") + _peer("B", "10.8.1.3")
    box = Container(glued, live={"A", "LEFT"})  # LEFT: revoked earlier, the change never reached the interface
    client = await _prov().add_client(box, "203.0.113.10", "55424", "Alex · Laptop")
    assert not _GLUED.search(box.files[CONF])
    assert _file_peers(box) == ["A", "B", client.client_id]
    assert box.live == {"A", "B", client.client_id}  # the first applied change also drops LEFT


async def test_params_change_that_is_not_applied_restores_the_file() -> None:
    """The DB keeps the old params on failure; the file must not carry params no client has."""
    from vpnhub.infra.provisioning.awg_params import generate

    box = Container(INTERFACE + _peer("A", "10.8.1.2"))
    before = box.files[CONF]
    box.syncconf_ok = False
    with pytest.raises(ProvisioningError):
        await _prov().set_params(box, generate(True))
    assert box.files[CONF].strip() == before.strip()


async def test_configs_issued_at_once_keep_both_peers() -> None:
    """Two configs issued at the same time on one server: the rewrite of one must not drop the other."""
    box = Container(INTERFACE)
    prov = _prov()
    first, second = await asyncio.gather(
        prov.add_client(box, "203.0.113.10", "55424", "A"), prov.add_client(box, "203.0.113.10", "55424", "B")
    )
    assert sorted(_file_peers(box)) == sorted([first.client_id, second.client_id])
    assert box.live == {first.client_id, second.client_id} and first.client_ip != second.client_ip


async def test_peer_ids_include_keys_live_but_missing_from_the_file() -> None:
    box = Container(INTERFACE + _peer("A", "10.8.1.2"), live={"A", "LEFT"})
    assert await _prov().list_peer_ids(box) == {"A", "LEFT"}


async def test_peer_ids_fail_when_the_live_interface_is_unreadable() -> None:
    """Unreadable is not "no peers": sync must not mark configs revoked or settle revoke debt."""
    box = Container(INTERFACE + _peer("A", "10.8.1.2"))
    box.show_ok = False
    with pytest.raises(ProvisioningError):
        await _prov().list_peer_ids(box)


async def test_suspend_that_does_not_apply_the_firewall_rule_is_an_error() -> None:
    box = Container(INTERFACE)
    box.iptables_ok = False
    with pytest.raises(ProvisioningError):
        await _prov().suspend_client(box, ClientMaterial(client_id="A", client_ip="10.8.1.2"))
