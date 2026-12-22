"""AmneziaWG builds end to end through the services: choose, record, observe, preview and update.

SSH is always a fake; nothing leaves the process.
"""

from __future__ import annotations

import asyncio
import json
from functools import partial

import pytest
from sqlalchemy import select

import vpnhub.services.configs as configs_mod
import vpnhub.services.provisioning as prov_mod
import vpnhub.services.sync as sync_mod
from tests.factories.orm import make_device, make_device_config, make_server, make_user, seed
from vpnhub.core.errors import BadRequest, DomainError
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning import awg_builds, script_runner
from vpnhub.infra.provisioning.errors import make as make_error
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ServerMaterial
from vpnhub.infra.provisioning.ssh import SshError, SshResult
from vpnhub.infra.security import encrypt_secret
from vpnhub.services import client_gate
from vpnhub.services.configs import ConfigService
from vpnhub.services.devices import DeviceService
from vpnhub.services.provisioning import ProvisioningService
from vpnhub.services.server_access import ServerAccessService
from vpnhub.services.servers import ServerService
from vpnhub.services.sync import SyncService
from vpnhub.services.sync_logic import ProtocolObservation

pytestmark = pytest.mark.integration

DEFAULT = awg_builds.default("awg")
NEWER = awg_builds.get("awg2-3.1.20261221")
_PARAMS = {"jc": "4", "jmin": "10", "jmax": "50", "s1": "72", "s2": "56", "s3": "32", "s4": "16"} | {
    f"h{i}": f"{i}00000000-{i}99999999" for i in range(1, 5)
}
_PARAMS |= {"protocol_version": "2", "subnet_address": "10.8.1.0", "subnet_cidr": "24"}


class _FakeSsh:
    """Connects; every command succeeds with empty output. Reads return the configured files."""

    files: dict[str, str] = {}
    outputs: dict[str, str] = {}

    def __init__(self, creds, *, connect_timeout=20.0):
        pass

    async def __aenter__(self):
        return self

    async def __aexit__(self, *exc):
        return False

    async def run(self, cmd, **_):
        out = next((v for k, v in self.outputs.items() if k in cmd), "")
        return SshResult(stdout=out, stderr="", exit_status=0)

    async def read_container_text(self, container, path):
        return self.files.get(path, "")


async def _server(session_maker, settings, *, mode: str = "normal", build: awg_builds.AwgBuild | None = DEFAULT):
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+12025550170")
        srv = await make_server(s, owner_id=owner.id, status="online")
        srv.protection_mode = mode
        s.add(
            m.ServerProtocol(
                server_id=srv.id,
                vendor="amnezia",
                proto="awg",
                container="amnezia-awg2",
                port="55424",
                state="installed",
                installed=True,
                running=True,
                params_json=json.dumps(_PARAMS),
                material_encrypted=encrypt_secret(
                    settings.secret_key, json.dumps(ServerMaterial(server_public_key="PUB", psk="PSK").as_dict())
                ),
                build_id=build.id if build else None,
                build_image=build.image if build else None,
            )
        )
    return owner.id, srv.id


async def _sp(uow, sid) -> m.ServerProtocol:
    async with uow.query() as tx:
        return (
            await tx.session.execute(
                select(m.ServerProtocol).where(m.ServerProtocol.server_id == sid, m.ServerProtocol.proto == "awg")
            )
        ).scalar_one()


async def test_install_validates_the_chosen_build(uow, settings, session_maker, monkeypatch) -> None:
    owner, sid = await _server(session_maker, settings)
    queued: list[dict | None] = []
    monkeypatch.setattr(
        ProvisioningService, "schedule_install", lambda self, *a, builds=None, **k: queued.append(builds)
    )
    svc = ServerService(uow, settings)
    for build, protos, experimental, key in (
        ("nope", ["awg"], False, "awg.unknown_build"),
        (NEWER.id, ["awg"], False, "awg.experimental_confirmation_required"),
        (NEWER.id, ["awg_legacy"], True, "awg.build_not_selected"),
    ):
        with pytest.raises(BadRequest) as error:
            await svc.vpn_op(owner, sid, "amnezia", "install", protos, awg_build=build, experimental=experimental)
        assert error.value.key == key
    assert queued == []
    await svc.vpn_op(owner, sid, "amnezia", "install", ["awg"], awg_build=NEWER.id, experimental=True)
    await svc.vpn_op(owner, sid, "amnezia", "install", ["awg"])
    assert queued == [{"awg": NEWER.id}, None]


async def test_install_records_the_build(uow, settings, session_maker, monkeypatch) -> None:
    _, sid = await _server(session_maker, settings, build=None)
    used: list[str] = []

    async def fake_install(self, ssh, ip, port):
        used.append(self.build.id)
        return ServerMaterial(server_public_key="PUB", psk="PSK")

    monkeypatch.setattr(AwgProvisioner, "install", fake_install)
    monkeypatch.setattr(prov_mod, "SshClient", _FakeSsh)
    prov = ProvisioningService(uow, settings)
    async with uow.query() as tx:
        server = await tx.servers.get(sid)
    await prov._install_one(sid, "awg", prov.creds(server), server.ip, server.name, build=NEWER)
    sp = await _sp(uow, sid)
    assert used == [NEWER.id]
    assert (sp.build_id, sp.build_image, sp.observed_image) == (NEWER.id, NEWER.image, None)


async def test_update_requires_preview_confirmation_and_respects_protection(uow, settings, session_maker, monkeypatch):
    owner, sid = await _server(session_maker, settings)
    queued: list[tuple[str, str]] = []
    monkeypatch.setattr(
        ProvisioningService, "schedule_rebuild", lambda self, s, p, b, *, revision: queued.append((p, b))
    )
    svc = ServerService(uow, settings)
    for kwargs, key in (
        ({"awgBuild": NEWER.id}, "awg.update_confirm_required"),
        ({"awgBuild": NEWER.id, "confirmed": True}, "awg.experimental_confirmation_required"),
        ({"awgBuild": "legacy-20231003", "confirmed": True}, "awg.cross_profile"),
        ({"awgBuild": DEFAULT.id, "confirmed": True}, "awg.already_on_build"),
    ):
        with pytest.raises(BadRequest) as error:
            await svc.protocol_op(owner, sid, "awg", "update", kwargs)
        assert error.value.key == key
    assert queued == []
    result = await svc.protocol_op(
        owner, sid, "awg", "update", {"awgBuild": NEWER.id, "confirmed": True, "experimental": True}
    )
    assert next(p for p in result["protocols"] if p["proto"] == "awg")["state"] == "installing"
    assert queued == [("awg", NEWER.id)]
    async with uow.query() as tx:  # the refused attempts left no trace; the accepted one is on the timeline
        notes = (
            await tx.session.scalars(
                select(m.ServerObservation.protocol).where(
                    m.ServerObservation.server_id == sid, m.ServerObservation.reason == "rebuild"
                )
            )
        ).all()
    assert notes == ["awg"]
    with pytest.raises(BadRequest) as error:  # the same lock: no second rebuild while one runs
        await svc.protocol_op(owner, sid, "awg", "update", {"awgBuild": NEWER.id, "confirmed": True})
    assert error.value.key == "awg.update_in_progress"


@pytest.mark.parametrize("mode", ["locked", "isolated"])
async def test_update_is_refused_on_protected_servers(uow, settings, session_maker, mode) -> None:
    owner, sid = await _server(session_maker, settings, mode=mode)
    with pytest.raises(DomainError) as error:
        await ServerService(uow, settings).protocol_op(
            owner, sid, "awg", "update", {"awgBuild": NEWER.id, "confirmed": True, "experimental": True}
        )
    assert error.value.code == "SERVER_PROTECTED"
    assert (await _sp(uow, sid)).state == "installed"


async def test_rebuild_records_the_new_build_and_keeps_old_on_failure(uow, settings, session_maker, monkeypatch):
    _, sid = await _server(session_maker, settings)
    monkeypatch.setattr(prov_mod, "SshClient", _FakeSsh)
    seen: list[tuple[str, str]] = []

    async def ok(self, ssh, ip, port):
        seen.append((self.build.id, port))

    async def observe(self, ssh):
        return NEWER.image, False

    monkeypatch.setattr(AwgProvisioner, "rebuild", ok)
    monkeypatch.setattr(AwgProvisioner, "observe", observe)
    prov = ProvisioningService(uow, settings)
    await prov._rebuild_one(sid, "awg", NEWER.id, revision=0)
    sp = await _sp(uow, sid)
    assert seen == [(NEWER.id, "55424")]
    assert (sp.state, sp.installed, sp.running) == ("installed", True, True)
    assert (sp.build_id, sp.build_image, sp.observed_image) == (NEWER.id, NEWER.image, NEWER.image)
    assert json.loads(sp.params_json) == _PARAMS  # the same params

    async def failed_build(self, ssh, ip, port):
        raise script_runner.RebuildError(make_error("docker_failed", "pull"), intact=True)

    monkeypatch.setattr(AwgProvisioner, "rebuild", failed_build)
    await prov._rebuild_one(sid, "awg", DEFAULT.id, revision=0)
    sp = await _sp(uow, sid)
    assert (sp.state, sp.error_code, sp.installed, sp.running) == ("error", "docker_failed", True, True)
    assert sp.build_id == NEWER.id  # the record still names what runs
    async with uow.query() as tx:
        reasons = (
            await tx.session.execute(select(m.ServerObservation.result).where(m.ServerObservation.server_id == sid))
        ).scalars()
        assert sorted(reasons) == ["changed", "failure"]


async def test_previews_report_consequences(uow, settings, session_maker) -> None:
    owner, sid = await _server(session_maker, settings)
    async with seed(session_maker) as s:
        user = await make_user(s, phone="+12025550171")
        device = await make_device(s, user_id=user.id)
        s.add(
            m.DeviceConfig(
                device_id=device.id,
                server_id=sid,
                vpn_type="amnezia",
                proto="AmneziaWG",
                status="active",
                client_id="c",
            )
        )
    access = ServerAccessService(uow, settings)
    update = await access.awg_update_preview(owner, sid, "awg", NEWER.id)
    assert update["blocked"] is None and update["changes"]["peers"] == 1
    assert update["rollback"] == {"possible": True, "buildId": DEFAULT.id}
    migration = await access.awg_migration_preview(owner, sid, "awg")
    (target,) = migration["targets"]
    assert (target["configsToReissue"], target["usersAffected"], target["rollbackPossible"]) == (1, 1, False)
    with pytest.raises(BadRequest):
        await access.awg_migration_preview(owner, sid, "xray")


async def test_vpn_advanced_shows_recorded_vs_observed_and_hides_3_1_params(uow, settings, session_maker) -> None:
    owner, sid = await _server(session_maker, settings)
    async with seed(session_maker) as s:
        sp = (await s.execute(select(m.ServerProtocol).where(m.ServerProtocol.server_id == sid))).scalar_one()
        sp.observed_image = NEWER.image
        s.add(
            m.ServerProtocol(
                server_id=sid,
                vendor="amnezia",
                proto="awg_legacy",
                installed=True,
                params_json=json.dumps({"HeaderProtectionKey": "synthetic"}),
            )
        )
    result = await ServerAccessService(uow, settings).vpn_advanced(owner, sid, "amnezia")
    by_proto = {p["proto"]: p for p in result["protocols"]}
    build = by_proto["awg"]["awgCompatibility"]["build"]
    assert (build["recordedId"], build["observedId"], build["match"]) == (DEFAULT.id, NEWER.id, False)
    legacy = by_proto["awg_legacy"]
    assert legacy["params"] is None and legacy["awgCompatibility"]["savedProfile"] == "unsupported"
    assert legacy["awgCompatibility"]["build"]["recorded"] is None  # no record → unknown


async def test_sync_marks_refused_3_1_takeover_and_stores_observed_image(uow, settings, session_maker, monkeypatch):
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+12025550172")
        srv = await make_server(s, owner_id=owner.id, status="online")
    _FakeSsh.files = {
        "/opt/amnezia/awg/awg0.conf": "[Interface]\nJc = 4\nHeaderProtectionKey = synthetic\n",
        "/opt/amnezia/awg/wireguard_server_public_key.key": "PUB",
    }
    _FakeSsh.outputs = {"label {{": f"label {NEWER.repo}:{NEWER.tag}|{NEWER.index_digest}"}
    monkeypatch.setattr(sync_mod, "SshClient", _FakeSsh)

    async def containers(_ssh):
        return {"amnezia-awg2": True}

    monkeypatch.setattr(sync_mod, "list_known_containers", containers)
    try:
        result = await SyncService(uow, settings).sync_server(srv.id)
    finally:
        _FakeSsh.files, _FakeSsh.outputs = {}, {}
    assert result["reachable"] is True
    sp = await _sp(uow, srv.id)
    assert (sp.state, sp.error_code, sp.installed) == ("error", "awg_unsupported", True)
    assert sp.material_encrypted is None and sp.params_json is None  # nothing adopted
    assert sp.observed_image == NEWER.image and sp.build_id is None
    assert "synthetic" not in (sp.error or "")


class _NoSsh:
    """Any SSH attempt fails the test: refused operations must not reach the node."""

    def __init__(self, creds, *, connect_timeout=20.0):
        raise AssertionError("SSH must not be opened for a protocol that is being rebuilt")


async def _rebuilding_with_client(session_maker, settings) -> tuple[str, str, str, str, str]:
    owner, sid = await _server(session_maker, settings)
    async with seed(session_maker) as s:
        sp = (await s.execute(select(m.ServerProtocol).where(m.ServerProtocol.server_id == sid))).scalar_one()
        sp.state = "installing"  # what _update_awg sets for the duration of the rebuild
        device = await make_device(s, user_id=owner)
        cfg = m.DeviceConfig(
            device_id=device.id, server_id=sid, vpn_type="amnezia", proto="AmneziaWG", status="active", client_id="pk"
        )
        s.add(cfg)
        await s.flush()
        return owner, sid, cfg.id, device.id, "pk"


async def test_client_operations_are_refused_while_rebuilding(uow, settings, session_maker, monkeypatch) -> None:

    owner, sid, cfg_id, device_id, client_id = await _rebuilding_with_client(session_maker, settings)
    monkeypatch.setattr(prov_mod, "SshClient", _NoSsh)
    access = ServerAccessService(uow, settings)
    for operation in (
        lambda: access.revoke_client(owner, sid, cfg_id),
        lambda: access.set_paused_many(owner, sid, [cfg_id], pause=True),
        lambda: ConfigService(uow, settings)._generate_provisioned(
            "amnezia", owner, sid, device_id, "AmneziaWG", "ios"
        ),
        lambda: ServerService(uow, settings).set_protocol_params(owner, sid, "awg", preset="mobile"),
    ):
        with pytest.raises(BadRequest) as error:
            await operation()
        assert error.value.key == "server.protocol_busy"
    # revokes that cannot wait stay unconfirmed (never reported done) …
    prov = ProvisioningService(uow, settings)
    ref = (sid, "AmneziaWG", client_id)
    assert await prov.revoke_on_servers([ref]) == {ref}
    assert (
        await prov.suspend_configs([(sid, "AmneziaWG", prov.material_from_config(m.DeviceConfig(client_id=client_id)))])
        == set()
    )
    # … and deleting the device keeps the revoke in the ledger for sync to drain after the rebuild
    await DeviceService(uow, settings).delete(owner, device_id)
    sp = await _sp(uow, sid)
    assert json.loads(sp.pending_revoke_json) == [client_id]
    async with uow.query() as tx:
        assert await tx.session.get(m.DeviceConfig, cfg_id) is None


async def test_rebuild_reapplies_suspended_and_paused_clients(uow, settings, session_maker, monkeypatch) -> None:
    owner, sid = await _server(session_maker, settings)
    async with seed(session_maker) as s:
        device = await make_device(s, user_id=owner)
        for status, cid in (("suspended", "held-limit"), ("paused", "held-owner"), ("active", "free")):
            s.add(
                m.DeviceConfig(
                    device_id=device.id,
                    server_id=sid,
                    vpn_type="amnezia",
                    proto="AmneziaWG",
                    status=status,
                    client_id=cid,
                    client_ip="10.8.1.5",
                )
            )
    monkeypatch.setattr(prov_mod, "SshClient", _FakeSsh)
    held: list[str] = []

    async def ok(self, ssh, ip, port):
        return None

    async def observe(self, ssh):
        return NEWER.image, False

    async def suspend(self, ssh, material):
        held.append(material.client_id)

    monkeypatch.setattr(AwgProvisioner, "rebuild", ok)
    monkeypatch.setattr(AwgProvisioner, "observe", observe)
    monkeypatch.setattr(AwgProvisioner, "suspend_client", suspend)
    await ProvisioningService(uow, settings)._rebuild_one(sid, "awg", NEWER.id, revision=0)
    assert sorted(held) == ["held-limit", "held-owner"]
    assert (await _sp(uow, sid)).state == "installed"


async def test_rebuild_failure_is_not_intact_unless_proven(uow, settings, session_maker, monkeypatch) -> None:
    _, sid = await _server(session_maker, settings)
    monkeypatch.setattr(prov_mod, "SshClient", _FakeSsh)

    async def unexpected(self, ssh, ip, port):
        raise RuntimeError("bug after the swap")

    monkeypatch.setattr(AwgProvisioner, "rebuild", unexpected)
    prov = ProvisioningService(uow, settings)
    await prov._rebuild_one(sid, "awg", NEWER.id, revision=0)
    sp = await _sp(uow, sid)
    assert (sp.state, sp.installed, sp.running) == ("error", False, False)

    class _Unreachable(_FakeSsh):
        async def __aenter__(self):
            raise SshError("down")

    async with seed(session_maker) as s:
        row = (await s.execute(select(m.ServerProtocol).where(m.ServerProtocol.server_id == sid))).scalar_one()
        row.installed = row.running = True
    monkeypatch.setattr(prov_mod, "SshClient", _Unreachable)
    await prov._rebuild_one(sid, "awg", NEWER.id, revision=0)
    sp = await _sp(uow, sid)
    assert (sp.state, sp.error_code, sp.installed, sp.running) == ("error", "ssh", True, True)  # nothing ran


async def test_sync_keeps_3_1_mark_when_config_is_unreadable(uow, settings, session_maker, monkeypatch) -> None:
    _, sid = await _server(session_maker, settings)
    async with seed(session_maker) as s:
        sp = (await s.execute(select(m.ServerProtocol).where(m.ServerProtocol.server_id == sid))).scalar_one()
        sp.state, sp.error_code = "error", "awg_unsupported"
    monkeypatch.setattr(sync_mod, "SshClient", _FakeSsh)

    async def containers(_ssh):
        return {"amnezia-awg2": True}

    monkeypatch.setattr(sync_mod, "list_known_containers", containers)
    await SyncService(uow, settings).sync_server(sid)  # _FakeSsh.files is empty: every read fails
    sp = await _sp(uow, sid)
    assert (sp.state, sp.error_code) == ("error", "awg_unsupported")


# --- a rebuild that starts while a client operation is already running (see services/client_gate.py) ---


class _Race:
    """A fake node: the rebuild copies the peers that exist when it starts, the last writer wins."""

    def __init__(self, monkeypatch, settings) -> None:
        self.peers: set[str] = set()
        self.log: list[str] = []
        self.entered = asyncio.Event()
        self.release = asyncio.Event()
        race = self

        async def rebuild(self, ssh, ip, port):
            race.log.append("rebuild")
            copied = set(race.peers)
            await asyncio.sleep(0)
            race.peers = copied

        async def observe(self, ssh):
            return NEWER.image, False

        async def add(self, ssh, ip, port, name):
            await race.hold()
            race.peers.add("NEWPUB")
            race.log.append("added")
            return ClientMaterial(
                client_id="NEWPUB", client_private_key="priv", client_public_key="NEWPUB", client_ip="10.8.1.7"
            )

        async def revoke(self, ssh, client_id):
            await race.hold()
            race.peers.discard(client_id)
            race.log.append("revoked")

        async def suspend(self, ssh, material):
            if not race.release.is_set():
                await race.hold()
            race.log.append(f"held {material.client_id}")

        for module in (prov_mod, configs_mod):
            monkeypatch.setattr(module, "SshClient", _FakeSsh)
        for name, fake in (
            ("rebuild", rebuild),
            ("observe", observe),
            ("add_client", add),
            ("revoke_client", revoke),
            ("suspend_client", suspend),
        ):
            monkeypatch.setattr(AwgProvisioner, name, fake)

    async def hold(self) -> None:
        self.entered.set()
        await self.release.wait()

    async def overlap(self, operation, rebuild) -> object:
        """Start the operation, start the rebuild while it is on the server, then let it finish."""
        running = asyncio.create_task(operation)
        await asyncio.wait_for(self.entered.wait(), 5)
        rebuilding = asyncio.create_task(rebuild)
        for _ in range(20):
            await asyncio.sleep(0)
        assert "rebuild" not in self.log
        self.release.set()
        result, _ = await asyncio.wait_for(asyncio.gather(running, rebuilding), 10)
        return result


async def _config(session_maker, owner, sid, *, client_id: str = "pk") -> tuple[str, str]:
    async with seed(session_maker) as s:
        device = await make_device(s, user_id=owner)
        cfg = await make_device_config(
            s, device_id=device.id, server_id=sid, vpn_type="amnezia", proto="AmneziaWG", client_id=client_id
        )
        return device.id, cfg.id


async def test_rebuild_waits_for_a_config_being_issued(uow, settings, session_maker, monkeypatch) -> None:
    owner, sid = await _server(session_maker, settings)
    async with seed(session_maker) as s:
        device = await make_device(s, user_id=owner)
    race = _Race(monkeypatch, settings)
    await race.overlap(
        ConfigService(uow, settings)._generate_provisioned("amnezia", owner, sid, device.id, "AmneziaWG", "ios"),
        ProvisioningService(uow, settings)._rebuild_one(sid, "awg", NEWER.id, revision=0),
    )
    assert race.log == ["added", "rebuild"]
    assert race.peers == {"NEWPUB"}
    async with uow.query() as tx:
        saved = (await tx.session.scalars(select(m.DeviceConfig.client_id))).all()
    assert saved == ["NEWPUB"]


async def test_rebuild_waits_for_a_revoke_and_a_pause(uow, settings, session_maker, monkeypatch) -> None:
    owner, sid = await _server(session_maker, settings)
    _, cfg_id = await _config(session_maker, owner, sid)
    prov = ProvisioningService(uow, settings)
    race = _Race(monkeypatch, settings)
    race.peers = {"pk"}
    # the pause is saved before the swap, so the rebuild re-applies it in the new container
    result = await race.overlap(
        ServerAccessService(uow, settings).set_paused_many(owner, sid, [cfg_id], pause=True),
        prov._rebuild_one(sid, "awg", NEWER.id, revision=0),
    )
    assert result["applied"] == [cfg_id]
    assert race.log == ["held pk", "rebuild", "held pk"]

    race.log.clear()
    race.entered.clear()
    race.release.clear()
    failed = await race.overlap(
        prov.revoke_on_servers([(sid, "AmneziaWG", "pk")]), prov._rebuild_one(sid, "awg", NEWER.id, revision=0)
    )
    assert failed == set()
    assert race.log[:2] == ["revoked", "rebuild"]
    assert race.peers == set()


async def test_rebuild_gives_up_when_operations_do_not_finish(uow, settings, session_maker, monkeypatch) -> None:
    _, sid = await _server(session_maker, settings)
    monkeypatch.setattr(prov_mod, "SshClient", _NoSsh)
    monkeypatch.setattr(prov_mod, "container_swap", partial(client_gate.container_swap, timeout=0.01))
    with client_gate.client_operation(sid, ["awg"]):
        await ProvisioningService(uow, settings)._rebuild_one(sid, "awg", NEWER.id, revision=0)
    sp = await _sp(uow, sid)
    assert (sp.state, sp.error_code, sp.installed, sp.running) == ("error", "awg_clients_busy", True, True)
    assert sp.build_id == DEFAULT.id


async def test_sync_that_overlapped_a_rebuild_does_not_store_what_it_saw(uow, settings, session_maker) -> None:
    """Sync read the node while the old container was gone: live configs must survive that."""
    owner, sid = await _server(session_maker, settings)
    _, cfg_id = await _config(session_maker, owner, sid)
    marks = {"awg": client_gate.swap_mark(sid, "awg")}
    gone = {"awg": ProtocolObservation("awg", present=False, running=False, readable_clients=False)}
    sync = SyncService(uow, settings)

    async with client_gate.container_swap(sid, "awg"):
        await sync._apply(sid, set(), gone, {}, {}, {}, swap_marks=marks)
    await sync._apply(sid, set(), gone, {}, {}, {}, swap_marks=marks)  # finished before sync saved
    sp = await _sp(uow, sid)
    assert (sp.state, sp.installed, sp.running) == ("installed", True, True)
    async with uow.query() as tx:
        assert (await tx.session.get(m.DeviceConfig, cfg_id)).status == "active"

    # the same observation without a rebuild in between is stored
    await sync._apply(sid, set(), gone, {}, {}, {}, swap_marks={"awg": client_gate.swap_mark(sid, "awg")})
    assert (await _sp(uow, sid)).installed is False


async def test_sync_keeps_the_revoke_debt_while_the_container_is_replaced(uow, settings) -> None:
    sync = SyncService(uow, settings)
    seen = ProtocolObservation("awg", present=True, running=True, readable_clients=True, client_ids={"gone"})
    async with client_gate.container_swap("srv-debt", "awg"):
        assert await sync._drain_pending(None, "srv-debt", "awg", {"gone"}, seen, None) == set()
