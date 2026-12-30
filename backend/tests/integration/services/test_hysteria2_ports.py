"""Hysteria2 through the services: the update button, the spare UDP ports, their loss and their return.

SSH and the knock from outside are always fakes; nothing leaves the process.
"""

from __future__ import annotations

import json

import pytest

import vpnhub.services.provisioning as prov_mod
import vpnhub.services.sync as sync_mod
from tests.factories.orm import make_device, make_device_config, make_server, make_user, seed
from vpnhub.core.errors import BadRequest
from vpnhub.infra import hysteria_probe
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning import component_versions, script_runner
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.errors import make as make_error
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ServerMaterial
from vpnhub.infra.provisioning.provisioners.hysteria2 import HysteriaProvisioner
from vpnhub.infra.provisioning.ssh import SshResult
from vpnhub.infra.security import decrypt_secret, encrypt_secret
from vpnhub.services.provisioning import ProvisioningService
from vpnhub.services.server_access import ServerAccessService
from vpnhub.services.servers import ServerService
from vpnhub.services.sync import SyncService

pytestmark = pytest.mark.integration

SPEC = pc.HYSTERIA2
IP = "203.0.113.10"
RANGE = "20000-20999"
CID = "clientanna"
LATEST = component_versions.latest_version(SPEC.id)


class Node:
    """What the fake server answers. `ports` is the range of its rule, `open_` what is seen from outside."""

    def __init__(self) -> None:
        self.ports, self.open_, self.version = "", True, "v2.6.2"
        self.scripts: list[str] = []
        self.knocks = 0

    def ssh(self, creds, *, connect_timeout=20.0):
        return self

    async def __aenter__(self):
        return self

    async def __aexit__(self, *exc):
        return False

    async def run(self, cmd, **_):
        self.scripts.append(cmd)
        if "HUB_PORTS=" in cmd:
            if "systemctl enable" in cmd:  # open_ports.sh
                self.ports = RANGE
            return SshResult(f"HUB_PORTS={self.ports or 'none'}\n", "", 0)
        return SshResult(f"{SPEC.container}|running\n" if "docker ps -a" in cmd else "", "", 0)

    run_script = run

    async def container_exec(self, container, command, *, detach=False):
        return SshResult(f"Version:\tapp/{self.version}\n" if command == "hysteria version" else "", "", 0)

    async def read_container_text(self, container, path):
        return {SPEC.hysteria_config_path: "listen: :443", SPEC.hysteria_users_path: f"{CID} key"}.get(path, "")

    async def look(self, host, port, spare, password):
        self.knocks += 1
        assert (host, port, spare, password) == (IP, 443, self.ports, "OBFS")
        return self.open_


@pytest.fixture
def node(monkeypatch) -> Node:
    node = Node()
    monkeypatch.setattr(prov_mod, "SshClient", node.ssh)
    monkeypatch.setattr(sync_mod, "SshClient", node.ssh)
    monkeypatch.setattr(hysteria_probe, "spare_ports_open", node.look)
    return node


@pytest.fixture
async def ids(session_maker, settings) -> tuple[str, str]:
    settings.stats_auto_enable = False
    material = ServerMaterial(hysteria_obfs_password="OBFS", hysteria_cert_sha256="AA:BB", site="www.bing.com")
    # as an older hub wrote it: no word about spare ports
    stored = {k: v for k, v in material.as_dict().items() if not k.startswith("hop_")}
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+12025550180")
        server = await make_server(s, owner_id=owner.id, ip=IP, status="online")
        s.add(m.ServerVpn(server_id=server.id, type=SPEC.vendor, port="443", installed=True, running=True))
        s.add(
            m.ServerProtocol(
                server_id=server.id,
                vendor=SPEC.vendor,
                proto=SPEC.id,
                container=SPEC.container,
                port="443",
                state="installed",
                installed=True,
                running=True,
                image_version="v2.6.2",
                material_encrypted=encrypt_secret(settings.secret_key, json.dumps(stored)),
            )
        )
        device = await make_device(s, user_id=owner.id)
        await make_device_config(
            s, device_id=device.id, server_id=server.id, vpn_type=SPEC.vendor, proto=SPEC.label, client_id=CID
        )
        return owner.id, server.id


async def _sp(uow, sid) -> m.ServerProtocol:
    async with uow.query() as tx:
        server = await tx.servers.get(sid)
        return next(p for p in server.protocols if p.proto == SPEC.id)


def _material(settings, sp) -> dict:
    return json.loads(decrypt_secret(settings.secret_key, sp.material_encrypted))


async def _link(uow, settings, sid) -> str:
    """What a person gets for this server now."""
    async with uow.query() as tx:
        server = await tx.servers.get(sid)
        sp = next(p for p in server.protocols if p.proto == SPEC.id)
        client = ClientMaterial(client_id=CID, client_private_key="key")
        return ProvisioningService(uow, settings).build_artifact(server, sp, client).conf_text


# ---- the button ----


async def test_update_keeps_the_protocol_working_and_replaces_the_container(uow, settings, ids, monkeypatch) -> None:
    owner, sid = ids
    queued: list[tuple] = []
    monkeypatch.setattr(ProvisioningService, "schedule_rebuild", lambda self, *a, revision: queued.append(a))
    monkeypatch.setattr(
        ProvisioningService, "schedule_install", lambda self, *a, **k: pytest.fail("this would lose people's keys")
    )
    svc = ServerService(uow, settings)
    await svc.update_protocol(owner, sid, SPEC.id)
    assert queued == [(sid, SPEC.id)]
    sp = await _sp(uow, sid)
    assert (sp.state, sp.installed, sp.running) == ("installing", True, True)
    with pytest.raises(BadRequest) as error:  # the second press
        await svc.update_protocol(owner, sid, SPEC.id)
    assert error.value.key == "awg.update_in_progress"


@pytest.mark.parametrize(
    ("change", "key"),
    [
        ({"image_version": LATEST}, "server.update_not_available"),
        ({"running": False}, "server.protocol_not_installed_or_stopped"),
    ],
)
async def test_update_is_refused(uow, settings, ids, change, key) -> None:
    owner, sid = ids
    async with uow.transaction() as tx:
        server = await tx.servers.get(sid)
        for name, value in change.items():
            setattr(server.protocols[0], name, value)
    with pytest.raises(BadRequest) as error:
        await ServerService(uow, settings).update_protocol(owner, sid, SPEC.id)
    assert error.value.key == key


async def test_update_records_the_version_and_the_open_range(uow, settings, ids, node, monkeypatch) -> None:
    _, sid = ids
    before = await _link(uow, settings, sid)

    async def rebuild(self, ssh, ip, port):
        assert (ip, port) == (IP, "443")
        node.version = LATEST

    monkeypatch.setattr(HysteriaProvisioner, "rebuild", rebuild)
    await ProvisioningService(uow, settings)._rebuild_one(sid, SPEC.id, None, revision=0)
    sp = await _sp(uow, sid)
    assert (sp.state, sp.installed, sp.running, sp.error, sp.image_version) == ("installed", True, True, None, LATEST)
    material = _material(settings, sp)
    assert (material["hop_ports"], material["hop_host"]) == (RANGE, IP)
    assert (material["hysteria_obfs_password"], material["hysteria_cert_sha256"]) == ("OBFS", "AA:BB")
    # the old link works on: the new one differs only by the spare ports
    assert (await _link(uow, settings, sid)).replace(f"&mport={RANGE}", "") == before


@pytest.mark.parametrize("intact", [True, False])
async def test_failed_update_says_whether_the_old_version_works(uow, settings, ids, node, monkeypatch, intact) -> None:
    _, sid = ids

    async def rebuild(self, ssh, ip, port):
        raise script_runner.RebuildError(make_error("rebuild_not_started"), intact=intact)

    monkeypatch.setattr(HysteriaProvisioner, "rebuild", rebuild)
    await ProvisioningService(uow, settings)._rebuild_one(sid, SPEC.id, None, revision=0)
    sp = await _sp(uow, sid)
    assert (sp.state, sp.error_code, sp.installed, sp.running) == ("error", "rebuild_not_started", intact, intact)
    assert (sp.image_version, node.ports) == ("v2.6.2", "")


async def test_spare_ports_are_not_worth_a_failed_update(uow, settings, ids, node, monkeypatch) -> None:
    _, sid = ids

    async def rebuild(self, ssh, ip, port): ...

    async def open_ports(self, ssh, ip, port):
        raise RuntimeError("no nft, no iptables")

    monkeypatch.setattr(HysteriaProvisioner, "rebuild", rebuild)
    monkeypatch.setattr(HysteriaProvisioner, "open_ports", open_ports)
    await ProvisioningService(uow, settings)._rebuild_one(sid, SPEC.id, None, revision=0)
    sp = await _sp(uow, sid)
    assert (sp.state, sp.error) == ("installed", None)
    assert _material(settings, sp)["hop_ports"] == ""


# ---- installation and removal ----


async def test_installation_opens_the_range(uow, settings, ids, node, monkeypatch) -> None:
    _, sid = ids

    async def install(self, ssh, ip, port):
        self._material = ServerMaterial(hysteria_obfs_password="OBFS", hysteria_cert_sha256="CC:DD")
        return self._material

    monkeypatch.setattr(HysteriaProvisioner, "install", install)
    prov = ProvisioningService(uow, settings)
    async with uow.query() as tx:
        server = await tx.servers.get(sid)
    await prov._install_one(sid, SPEC.id, prov.creds(server), server.ip, server.name)
    material = _material(settings, await _sp(uow, sid))
    assert (material["hysteria_cert_sha256"], material["hop_ports"], material["hop_host"]) == ("CC:DD", RANGE, IP)


async def test_removal_closes_the_range(uow, settings, ids, node) -> None:
    _, sid = ids
    async with uow.query() as tx:
        server = await tx.servers.get(sid)
    await ProvisioningService(uow, settings).remove_protocol(server, SPEC.id)
    assert "vpnhub-hysteria-ports" in node.scripts[-1]
    assert "remove" in node.scripts[-1]


# ---- sync ----


async def test_sync_leaves_a_server_without_a_range_alone(uow, settings, ids, node) -> None:
    owner, sid = ids
    before, stored = await _link(uow, settings, sid), (await _sp(uow, sid)).material_encrypted
    assert (await SyncService(uow, settings).sync_server(sid))["reachable"]
    assert (await _sp(uow, sid)).material_encrypted == stored
    assert await _link(uow, settings, sid) == before
    assert "mport" not in before
    assert node.knocks == 0
    assert not any("systemctl enable" in script for script in node.scripts)
    details = await ServerAccessService(uow, settings).vpn_advanced(owner, sid, SPEC.vendor)
    assert details["protocols"][0]["sparePorts"] is None


async def test_sync_follows_the_firewall_of_the_hosting(uow, settings, ids, node) -> None:
    owner, sid = ids
    sync, access = SyncService(uow, settings), ServerAccessService(uow, settings)
    # seen from outside: closed, opened by the owner, no answer at all (nothing is known), closed again
    for open_, given in ((False, False), (True, True), (None, True), (False, False)):
        node.ports, node.open_ = RANGE, open_
        await sync.sync_server(sid)
        assert (f"&mport={RANGE}" in await _link(uow, settings, sid)) is given
        shown = (await access.vpn_advanced(owner, sid, SPEC.vendor))["protocols"][0]["sparePorts"]
        assert shown == {"range": RANGE, "open": given}
    node.open_ = True
    await sync.sync_server(sid)
    node.ports = ""  # the rule is gone and could not be put back
    await sync.sync_server(sid)
    assert "mport" not in await _link(uow, settings, sid)


async def test_another_address_is_another_question(uow, settings, ids, node) -> None:
    _, sid = ids
    node.ports = RANGE
    await SyncService(uow, settings).sync_server(sid)
    assert "mport" in await _link(uow, settings, sid)
    async with uow.transaction() as tx:
        (await tx.servers.get(sid)).ip = "203.0.113.99"
    assert "mport" not in await _link(uow, settings, sid)
