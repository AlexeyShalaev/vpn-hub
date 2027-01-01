"""The same server at another address: who answers there, what changes and what has to be handed out again."""

from __future__ import annotations

import json
import time

import pytest
from sqlalchemy import select

import vpnhub.services.server_address as mod
from tests.factories.orm import make_device, make_device_config, make_server, make_user, seed
from tests.integration.services.test_multihop_service import _make_xray_server
from vpnhub.core.errors import BadRequest, DomainError, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning.provisioners import ServerMaterial
from vpnhub.infra.provisioning.ssh import SshError, SshResult
from vpnhub.infra.security import encrypt_secret
from vpnhub.services import history
from vpnhub.services.devices import DeviceService
from vpnhub.services.provisioning import ProvisioningService
from vpnhub.services.server_address import ServerAddressService
from vpnhub.services.servers import ServerService

pytestmark = pytest.mark.integration

OLD, NEW = "203.0.113.10", "203.0.113.99"
KEY = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJ6u0nL0nHkW0Y1u8vOq2nUu0nqkq8Zb8m0o3m9z1x2y"
OTHER = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHqQv7mU2nqXn0Qe0gkqf1n1m2b3c4d5e6f7g8h9i0jK"


class Net:
    """Which machine answers at which address, and what was asked of it."""

    def __init__(self) -> None:
        self.keys: dict[str, str] = {NEW: KEY}
        self.login = True
        self.closed: set[int] = set()
        self.running = {"amnezia-xray", "shadowbox", "amnezia-awg2"}
        self.outline_fails = self.chain_fails = False
        self.logins: list[tuple[str, str | None]] = []
        self.uploads: list[str] = []
        self.chains: list[tuple[str, str, str]] = []


@pytest.fixture
def net(monkeypatch) -> Net:
    net = Net()

    async def read_host_key(host, port, *, like=None, timeout=10.0):
        if host not in net.keys:
            raise OSError("nobody")
        return net.keys[host]

    class Ssh:
        def __init__(self, creds, *, connect_timeout=20.0):
            self.creds = creds

        async def __aenter__(self):
            if self.creds.host_key:
                net.logins.append((self.creds.host, self.creds.host_key))
            if not net.login:
                raise SshError("Permission denied")
            return self

        async def __aexit__(self, *exc):
            return False

        async def run(self, command, *, stdin=None):
            if "docker ps" in command:
                return SshResult("".join(f"{name}|running\n" for name in net.running), "", 0)
            return SshResult("", "", 22 if net.outline_fails and "hostname-for" in command else 0)

        async def upload_to_host(self, data, path):
            net.uploads.append(data)

    async def probe(host, port, timeout):
        assert host == NEW
        return ProbeResult(port not in net.closed, 1, "")

    async def client_ids(self, server, sp):
        return {"exit-uuid"}

    async def set_chain(self, entry, entry_sp, *, exit_host, exit_uuid, **_):
        if net.chain_fails:
            raise SshError("down")
        net.chains.append((entry.name, exit_host, exit_uuid))

    async def checked(self, owner_id, sid):
        return None

    monkeypatch.setattr(mod, "read_host_key", read_host_key)
    monkeypatch.setattr(mod, "SshClient", Ssh)
    monkeypatch.setattr(mod, "probe_tcp", probe)
    monkeypatch.setattr(mod, "fingerprint", lambda key: "SHA256:" + key[-6:])
    monkeypatch.setattr(ProvisioningService, "client_ids", client_ids)
    monkeypatch.setattr(ProvisioningService, "set_chain", set_chain)
    monkeypatch.setattr(ServerService, "check_and_sync", checked)
    return net


@pytest.fixture
async def ids(session_maker, settings) -> tuple[str, str]:
    """A server with Xray, AmneziaWG and Outline, that another server uses as its exit."""
    async with seed(session_maker) as s:
        owner = await make_user(s, name="Owner")
        server = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="exit", ip=OLD)
        entry = await _make_xray_server(s, settings=settings, owner_id=owner.id, name="entry", ip="203.0.113.7")
        server.ssh_host_key, server.network_notes = KEY, {"asn": 1}
        server.system_info = {"kernel": "6.8"}
        await s.refresh(server, ["protocols"])
        server.protocols[0].port = "443"
        for proto, vendor, port, material in (
            ("awg", "amnezia", "51820", ServerMaterial(psk="P")),
            ("outline", "outline", "9443", ServerMaterial(outline_api_url=f"https://{OLD}:1234/secret")),
        ):
            secret = encrypt_secret(settings.secret_key, json.dumps(material.as_dict()))
            s.add(
                m.ServerProtocol(
                    server_id=server.id,
                    vendor=vendor,
                    proto=proto,
                    port=port,
                    state="installed",
                    installed=True,
                    running=True,
                    external_clients=2 if proto == "awg" else 0,
                    material_encrypted=secret,
                )
            )
        s.add(
            m.ChainLink(
                owner_user_id=owner.id,
                entry_server_id=entry.id,
                exit_server_id=server.id,
                proto="xray",
                exit_client_id="exit-uuid",
                state="linked",
            )
        )
        for name, kind in (("Tablet", None), ("Phone", "app"), ("Router", "link")):
            device = await make_device(s, user_id=owner.id, name=name)
            await make_device_config(s, device_id=device.id, server_id=server.id, vpn_type="amnezia", proto="Xray")
            if kind:
                s.add(m.DeviceApp(device_id=device.id, program="", kind=kind, token_hash=name, connected_at=1))
    return owner.id, server.id


@pytest.fixture
def svc(uow, settings) -> ServerAddressService:
    return ServerAddressService(uow, settings)


async def _server(session_maker, sid) -> m.Server:
    async with session_maker() as s:
        return await s.get(m.Server, sid)


async def _refused(call, key) -> None:
    with pytest.raises(BadRequest) as error:
        await call
    assert error.value.key == key


async def test_the_same_server_moves_with_everything(svc, net, ids, uow, settings, session_maker) -> None:
    owner, sid = ids
    look = await svc.check(owner, sid, f" {NEW} ")
    assert (look["result"], look["login"], look["ip"]) == ("same", True, NEW)
    assert {s["proto"]: s["state"] for s in look["services"]} == {
        "xray": "answers",
        "awg": "running",
        "outline": "answers",
    }
    assert net.logins == [(NEW, KEY)]  # only a machine with this key gets the password
    # the app and the subscription link take the address themselves
    assert [(p["name"], [d["name"] for d in p["devices"]]) for p in look["people"]] == [("Owner", ["Tablet"])]
    assert (look["apps"], look["external"], look["chains"]) == (2, {"awg": 2}, [{"name": "entry", "ok": True}])
    assert (await _server(session_maker, sid)).ip == OLD  # looking changes nothing

    done = await svc.change(owner, sid, NEW)
    assert (done["ip"], done["previousIp"], done["outline"], done["chainsMoved"]) == (NEW, OLD, True, True)
    assert [p["name"] for p in done["people"]] == ["Owner"]
    assert net.chains == [("entry", NEW, "exit-uuid")]
    assert net.uploads == [json.dumps({"hostname": NEW})]

    server = await _server(session_maker, sid)
    assert (server.ip, server.ssh_host_key, server.network_notes) == (NEW, KEY, None)
    assert server.system_info == {"kernel": "6.8"}
    outline = next(p for p in server.protocols if p.proto == "outline")
    api = svc.prov.loaded_provisioner(outline).material.outline_api_url
    assert api == f"https://{NEW}:1234/secret"
    timeline = (await history.overview(uow, owner, sid, "24h", None))["timeline"]
    assert [event["kind"] for event in timeline] == ["endpoint"]

    devices = {d["name"]: d["configs"][0]["outdated"] for d in await DeviceService(uow, settings).list(owner)}
    assert devices == {"Tablet": True, "Phone": False, "Router": False}

    # the way back is the same action, and the old files are right again
    net.keys[OLD] = KEY
    back = await svc.change(owner, sid, OLD)
    assert (back["ip"], back["previousIp"], back["people"]) == (OLD, NEW, [])


async def test_a_file_taken_after_the_change_is_right(svc, net, ids, session_maker) -> None:
    owner, sid = ids
    await svc.change(owner, sid, NEW)
    async with seed(session_maker) as s:
        for config in await s.scalars(select(m.DeviceConfig)):
            config.handed_ip = NEW
    assert (await svc.info(owner, sid))["people"] == []


async def test_another_machine_never_gets_the_password(svc, net, ids, session_maker) -> None:
    owner, sid = ids
    net.keys[NEW] = OTHER
    look = await svc.check(owner, sid, NEW)
    assert (look["result"], look["services"]) == ("different", [])
    assert look["known"] != look["fingerprint"]
    await _refused(svc.change(owner, sid, NEW), "server.address_other_server")
    await _refused(svc.change(owner, sid, NEW, look["fingerprint"]), "server.address_other_server")
    assert net.logins == []
    assert (await _server(session_maker, sid)).ip == OLD


async def test_nobody_answers_at_the_new_address(svc, net, ids, session_maker) -> None:
    owner, sid = ids
    net.keys.clear()
    assert (await svc.check(owner, sid, NEW))["result"] == "silent"
    await _refused(svc.change(owner, sid, NEW), "server.address_silent")
    assert (await _server(session_maker, sid)).ip == OLD


async def test_the_hub_has_no_key_to_compare_with(svc, net, ids, session_maker) -> None:
    owner, sid = ids
    async with seed(session_maker) as s:
        (await s.get(m.Server, sid)).ssh_host_key = None
    # the old address still answers: its key is asked now
    net.keys[OLD] = KEY
    assert (await svc.check(owner, sid, NEW))["result"] == "same"
    del net.keys[OLD]
    look = await svc.check(owner, sid, NEW)
    assert look["result"] == "unknown"
    await _refused(svc.change(owner, sid, NEW), "server.address_confirm_key")
    await _refused(svc.change(owner, sid, NEW, "SHA256:wrong"), "server.address_confirm_key")
    assert (await svc.change(owner, sid, NEW, look["fingerprint"]))["ip"] == NEW


async def test_what_the_vpn_does_there(svc, net, ids) -> None:
    owner, sid = ids
    net.running.discard("shadowbox")
    net.closed.add(443)
    states = {s["proto"]: s["state"] for s in (await svc.check(owner, sid, NEW))["services"]}
    assert states == {"xray": "closed", "awg": "running", "outline": "stopped"}
    net.login = False
    look = await svc.check(owner, sid, NEW)
    assert (look["result"], look["login"]) == ("same", False)
    assert {s["state"] for s in look["services"]} == {"unknown"}


async def test_what_did_not_follow_is_told_and_repeated(svc, net, ids, session_maker) -> None:
    owner, sid = ids
    net.outline_fails = net.chain_fails = True
    done = await svc.change(owner, sid, NEW)
    assert (done["ip"], done["outline"], done["chainsMoved"]) == (NEW, False, False)
    assert done["chains"] == [{"name": "entry", "ok": False}]
    net.outline_fails = net.chain_fails = False
    done = await svc.change(owner, sid, NEW)
    assert (done["previousIp"], done["outline"], done["chainsMoved"]) == (OLD, True, True)
    assert done["chains"] == [{"name": "entry", "ok": True}]


async def test_addresses_that_cannot_be_right(svc, net, ids, session_maker) -> None:
    owner, sid = ids
    await _refused(svc.check(owner, sid, "not an address"), "server.invalid_host")
    await _refused(svc.check(owner, sid, OLD), "server.address_same")
    await _refused(svc.check(owner, sid, "203.0.113.7"), "server.address_taken")
    with pytest.raises(NotFound):
        await svc.check("somebody", sid, NEW)
    async with seed(session_maker) as s:
        (await s.get(m.Server, sid)).protection_mode = "locked"
    with pytest.raises(DomainError):
        await svc.change(owner, sid, NEW)


async def test_an_address_typed_into_the_form_is_remembered_too(uow, settings, session_maker) -> None:
    async with seed(session_maker) as s:
        owner = await make_user(s)
        server = await make_server(s, owner_id=owner.id, ip=OLD)
        server.ssh_host_key = KEY
        device = await make_device(s, user_id=owner.id)
        await make_device_config(s, device_id=device.id, server_id=server.id, vpn_type="amnezia", proto="Xray")
        run_id = f"reach/{device.id}/other/xray"
        s.add(
            m.ServerObservation(
                server_id=server.id,
                owner_user_id=owner.id,
                at=time.time(),
                stage="reach",
                source="other",
                result="failure",
                reason="silent",
                run_id=run_id,
            )
        )
    await ServerService(uow, settings).update(owner.id, server.id, {"ip": NEW})
    moved = await _server(session_maker, server.id)
    assert (moved.ip, moved.previous_ip, moved.ssh_host_key) == (NEW, OLD, None)
    async with session_maker() as s:
        assert (await s.scalars(select(m.DeviceConfig.handed_ip))).all() == [OLD]
        assert (await s.scalars(select(m.ServerObservation.run_id))).all() == [None]
