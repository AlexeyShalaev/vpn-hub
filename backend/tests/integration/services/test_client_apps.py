"""Self-configuring devices: connecting, profile states, background keys, subscription links."""

from __future__ import annotations

import base64
import json
import time
from contextlib import nullcontext
from urllib.parse import unquote

import pytest
import yaml
from fastapi import Request
from sqlalchemy import select, update

from tests.factories.orm import (
    add_member,
    grant_group_server,
    make_device,
    make_device_config,
    make_group,
    make_server,
    make_server_protocol,
    make_user,
    seed,
)
from vpnhub.api.routers.client import subscription
from vpnhub.core.errors import BadRequest, DomainError, Forbidden, NotFound, Unauthorized
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning.awg_params import generate as gen_awg_params
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners import ClientMaterial, ServerMaterial
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.xray import XrayProvisioner
from vpnhub.infra.provisioning.ssh import SshError
from vpnhub.infra.security import encrypt_secret
from vpnhub.services import app_provisioning
from vpnhub.services.app_provisioning import AppProvisioner
from vpnhub.services.auth import Identity
from vpnhub.services.client_apps import KIND_APP, KIND_LINK, AppInfo, ClientAppService, challenge_of
from vpnhub.services.client_gate import container_swap
from vpnhub.services.configs import ConfigService
from vpnhub.services.devices import DeviceService
from vpnhub.services.server_access import ServerAccessService
from vpnhub.services.sync_logic import parse_pending

pytestmark = pytest.mark.integration

PHONE = AppInfo("android", "Телефон", "1.0.0", "Android 15")


@pytest.fixture(autouse=True)
def _clean_state():
    app_provisioning._failures.clear()
    app_provisioning._server_locks.clear()


@pytest.fixture
def svc(uow, settings, monkeypatch) -> ClientAppService:
    # connecting starts background work; tests run it explicitly
    monkeypatch.setattr(AppProvisioner, "schedule", lambda self, device_id: None)
    return ClientAppService(uow, settings)


@pytest.fixture
def ssh(monkeypatch):
    """Servers answer at once; `calls` lists the protocols a key was added to."""
    calls: list[str] = []

    async def awg_add(self, ssh, server_ip, port, name):
        calls.append(self.spec.id)
        return ClientMaterial(
            client_id=f"WG{len(calls)}", client_private_key="P", client_public_key="K", client_ip="10.8.1.3"
        )

    async def xray_add(self, ssh, server_ip, port, name):
        calls.append(self.spec.id)
        return ClientMaterial(client_id=f"UUID{len(calls)}")

    monkeypatch.setattr(app_provisioning, "SshClient", lambda creds: nullcontext())
    monkeypatch.setattr(AwgProvisioner, "add_client", awg_add)
    monkeypatch.setattr(XrayProvisioner, "add_client", xray_add)
    return calls


def _ident(user: m.User, kind: str = "user") -> Identity:
    return Identity(kind, user.id, user.name, user.phone, "member")


async def _world(session_maker, settings, protos=("awg", "xray"), *, name="Амстердам"):
    """Owner with one server, and a family member who can use it."""
    material = {
        "awg": ServerMaterial(server_public_key="S", psk="P"),
        "xray": ServerMaterial(xray_public_key="X", short_id="0123456789abcdef", site="a.b"),
    }
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79000000001", name="Владелец", admin=True)
        member = await make_user(s, phone="+79000000002", name="Мама")
        server = await make_server(s, owner_id=owner.id, name=name, status="online", installed_vpns=("amnezia",))
        for proto in protos:
            await make_server_protocol(
                s,
                server_id=server.id,
                proto=proto,
                port="443",
                state="installed",
                installed=True,
                running=True,
                material_encrypted=encrypt_secret(settings.secret_key, json.dumps(material[proto].as_dict())),
                params_json=json.dumps(gen_awg_params(is_awg2=True).as_dict()) if proto == "awg" else None,
            )
        group = await make_group(s, owner_id=owner.id)
        await add_member(s, group_id=group.id, user_id=member.id)
        await grant_group_server(s, group_id=group.id, server_id=server.id, vpn_type="amnezia")
    return owner, member, server


async def _paired(svc, user):
    code = (await svc.create_pairing(_ident(user), user_id=None, name=""))["code"]
    result = await svc.pair(code, PHONE)
    return await svc.resolve(result["token"], KIND_APP)


async def _states(svc, ident) -> dict[str, tuple[str, str | None]]:
    profile, _ = await svc.profile(ident)
    return {c["proto"]: (c["state"], c["reason"]) for s in profile["servers"] for c in s["connections"]}


async def _set(session_maker, model, where, **values) -> None:
    async with session_maker() as s:
        await s.execute(update(model).where(where).values(**values))
        await s.commit()


# ---- connecting --------------------------------------------------------------


async def test__pair__code_works_once_and_in_any_spelling(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    pairing = await svc.create_pairing(_ident(member), user_id=None, name="Планшет")
    code = pairing["code"]
    typed = f" {code[:4].lower()}-{code[4:]} "
    assert (await svc.preview(typed))["userName"] == "Мама"
    result = await svc.pair(typed, PHONE)
    async with session_maker() as s:
        device = await s.get(m.Device, result["deviceId"])
        app = await s.get(m.DeviceApp, (result["deviceId"], "vpnhub"))
        events = (await s.scalars(select(m.AuditEvent.type))).all()
    assert (device.name, device.platform, device.user_id) == ("Планшет", "android", member.id)
    assert (app.kind, app.app_version) == ("app", "1.0.0")
    assert result["token"] not in (app.token_hash, code)
    assert "device.connect" in events
    for call in (svc.pair(code, PHONE), svc.preview(code)):
        with pytest.raises(Unauthorized):
            await call


async def test__pair__expired_code__refused(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    code = (await svc.create_pairing(_ident(member), user_id=None, name=""))["code"]
    await _set(session_maker, m.DevicePairing, m.DevicePairing.user_id == member.id, expires_at=time.time() - 1)
    with pytest.raises(Unauthorized):
        await svc.pair(code, PHONE)


async def test__pair__device_limit__code_stays_valid(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    async with seed(session_maker) as s:
        extra = [await make_device(s, user_id=member.id, name=f"d{i}") for i in range(5)]
    code = (await svc.create_pairing(_ident(member), user_id=None, name=""))["code"]
    with pytest.raises(BadRequest) as error:
        await svc.pair(code, PHONE)
    assert error.value.key == "device.limit_reached"
    async with session_maker() as s:
        await s.delete(await s.get(m.Device, extra[0].id))
        await s.commit()
    assert (await svc.pair(code, PHONE))["token"]


async def _from_browser(svc, user, verifier: str = "v" * 43, **values) -> str:
    asked = {"challenge": challenge_of(verifier), "name": "Телефон мамы", "platform": "android", **values}
    return (await svc.authorize(_ident(user), **asked))["code"]


def test__challenge__is_the_one_of_the_standard():
    # the example of RFC 7636, the app has the same one in its tests
    assert challenge_of("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk") == "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"


async def test__code_from_the_browser__works_once_for_the_app_that_asked(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    code = await _from_browser(svc, member)
    result = await svc.pair(code, PHONE, "v" * 43)
    async with session_maker() as s:
        device = await s.get(m.Device, result["deviceId"])
        event = (await s.scalars(select(m.AuditEvent).where(m.AuditEvent.type == "device.connect"))).one()
    assert (device.name, device.user_id) == ("Телефон мамы", member.id)
    assert '"browser"' in event.meta_json
    with pytest.raises(Unauthorized) as error:
        await svc.pair(code, PHONE, "v" * 43)
    assert error.value.key == "client.browser_code_invalid"


async def test__code_from_the_browser__caught_by_another_app__useless_and_not_spent(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    code = await _from_browser(svc, member)
    for call in (svc.pair(code, PHONE), svc.pair(code, PHONE, "x" * 43), svc.preview(code)):
        with pytest.raises(Unauthorized):
            await call
    assert (await svc.pair(code, PHONE, "v" * 43))["token"]


async def test__code_from_the_panel__does_not_take_a_secret(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    code = (await svc.create_pairing(_ident(member), user_id=None, name=""))["code"]
    with pytest.raises(Unauthorized):
        await svc.pair(code, PHONE, "v" * 43)
    assert (await svc.pair(code, PHONE))["token"]


async def test__code_from_the_browser__lives_for_minutes(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    code = await _from_browser(svc, member)
    async with session_maker() as s:
        pairing = (await s.scalars(select(m.DevicePairing))).one()
    assert code not in pairing.code_hash
    assert pairing.expires_at < time.time() + 5 * 60
    await _set(session_maker, m.DevicePairing, m.DevicePairing.user_id == member.id, expires_at=time.time() - 1)
    with pytest.raises(Unauthorized):
        await svc.pair(code, PHONE, "v" * 43)


async def test__authorize__damaged_request_or_blocked_person__refused(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    for values in ({"challenge": ""}, {"challenge": "a b" * 14 + "c"}, {"platform": "toaster"}):
        with pytest.raises(BadRequest):
            await _from_browser(svc, member, **values)
    code = await _from_browser(svc, member)
    await _set(session_maker, m.User, m.User.id == member.id, status="blocked")
    with pytest.raises(BadRequest):
        await _from_browser(svc, member)
    with pytest.raises(Unauthorized):  # blocked between the browser and the app
        await svc.pair(code, PHONE, "v" * 43)


async def test__television__comes_for_the_code_once_after_the_yes(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    tv = "v" * 43
    assert await svc.hand_over(tv) == {"code": None}
    assert await _from_browser(svc, member, name="Гостиная", wait=True) == ""  # the browser does not get it
    async with session_maker() as s:
        assert (await s.scalars(select(m.DevicePairing))).one().waiting
    for stranger in ("x" * 43, "", challenge_of(tv)):  # who has seen the picture knows the challenge only
        assert await svc.hand_over(stranger) == {"code": None}
    code = (await svc.hand_over(tv))["code"]
    assert await svc.hand_over(tv) == {"code": None}
    with pytest.raises(Unauthorized):
        await svc.preview(code, "x" * 43)
    assert (await svc.preview(code, tv))["userName"] == member.name
    result = await svc.pair(code, PHONE, tv)
    async with session_maker() as s:
        assert (await s.get(m.Device, result["deviceId"])).name == "Гостиная"
        assert (await s.scalars(select(m.DevicePairing))).all() == []


async def test__television__a_late_one_or_two_answers__one_device_at_most(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    await _from_browser(svc, member, wait=True)
    await _set(session_maker, m.DevicePairing, m.DevicePairing.user_id == member.id, expires_at=time.time() - 1)
    assert await svc.hand_over("v" * 43) == {"code": None}
    # the person has pressed twice
    await _from_browser(svc, member, wait=True)
    await _from_browser(svc, member, wait=True)
    first, second = [(await svc.hand_over("v" * 43))["code"] for _ in range(2)]
    assert first
    assert second != first
    # a code that went to a browser does not wait for anybody
    await _set(session_maker, m.DevicePairing, m.DevicePairing.user_id == member.id, expires_at=time.time() - 1)
    await _from_browser(svc, member)
    assert await svc.hand_over("v" * 43) == {"code": None}


async def test__pairing_for_another_person__admin_only(svc, settings, session_maker):
    owner, member, _server = await _world(session_maker, settings)
    with pytest.raises(Forbidden):
        await svc.create_pairing(_ident(member), user_id=owner.id, name="")
    with pytest.raises(Forbidden):
        await svc.create_link(_ident(member), user_id=owner.id, name="x", platform="ios")
    code = (await svc.create_pairing(_ident(owner, "admin"), user_id=member.id, name="Телефон мамы"))["code"]
    device_id = (await svc.pair(code, PHONE))["deviceId"]
    async with session_maker() as s:
        assert (await s.get(m.Device, device_id)).user_id == member.id


async def test__code_for_an_existing_device__keeps_its_name_and_the_other_keys(svc, settings, session_maker, ssh):
    _owner, member, server = await _world(session_maker, settings)
    async with seed(session_maker) as s:
        device = await make_device(s, user_id=member.id, name="Мамин телефон", platform="android")
        config = await make_device_config(
            s, device_id=device.id, server_id=server.id, vpn_type="amnezia", proto="Xray", client_id="OLD"
        )
        for i in range(4):  # at the limit: nothing is added, so it does not matter
            await make_device(s, user_id=member.id, name=f"d{i}")
    pairing = await svc.create_pairing(_ident(member), user_id=None, name="", device_id=device.id)
    assert (await svc.preview(pairing["code"]))["deviceName"] == "Мамин телефон"
    with pytest.raises(BadRequest) as error:
        await svc.pair(pairing["code"], AppInfo("mac"))
    assert error.value.key == "client.other_platform"
    result = await svc.pair(pairing["code"], PHONE)
    assert result["deviceId"] == device.id
    await svc.provisioner.provision(device.id)
    assert sorted(ssh) == ["awg", "xray"]  # the app never takes a key that another program uses
    async with session_maker() as s:
        old = await s.get(m.DeviceConfig, config.id)
        assert (old.client_id, old.program) == ("OLD", "")
        assert (await s.get(m.Device, device.id)).name == "Мамин телефон"


async def test__existing_device__one_program_does_not_end_another(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    first = await svc.login("+79000000002", "Passw0rd!", PHONE)
    link = await svc.create_link(_ident(member), user_id=None, name="", platform="", device_id=first["deviceId"])
    assert link["deviceId"] == first["deviceId"]
    incy = await svc.create_link(
        _ident(member), user_id=None, name="", platform="", device_id=first["deviceId"], program="incy"
    )
    assert (await svc.resolve(first["token"], KIND_APP)).program == "vpnhub"
    for path, program in ((link["path"], "link"), (incy["path"], "incy")):
        ident = await svc.resolve(path.removeprefix("/sub/"), KIND_LINK)
        assert (ident.device_id, ident.program) == (first["deviceId"], program)


async def test__the_same_program_again__the_old_link_stops_and_the_keys_stay(svc, uow, settings, session_maker, ssh):
    _owner, member, _server = await _world(session_maker, settings, ("xray",))
    args = {"user_id": None, "name": "iPhone", "platform": "ios", "program": "incy"}
    old = await svc.create_link(_ident(member), **args)
    await AppProvisioner(uow, settings).provision(old["deviceId"])
    new = await svc.create_link(_ident(member), **args, device_id=old["deviceId"])
    with pytest.raises(Unauthorized):
        await svc.resolve(old["path"].removeprefix("/sub/"), KIND_LINK)
    await svc.resolve(new["path"].removeprefix("/sub/"), KIND_LINK)
    await AppProvisioner(uow, settings).provision(old["deviceId"])
    assert ssh == ["xray"]


@pytest.mark.parametrize("program", ["vpnhub", "amnezia", "no-such"])
async def test__link__only_for_a_program_that_takes_links(svc, settings, session_maker, program):
    _owner, member, _server = await _world(session_maker, settings)
    with pytest.raises(BadRequest) as error:
        await svc.create_link(_ident(member), user_id=None, name="d", platform="ios", program=program)
    assert error.value.key == "config.unknown_program"


async def test__two_programs__each_has_its_own_keys_and_goes_alone(svc, uow, settings, session_maker, ssh, monkeypatch):
    _owner, member, server = await _world(session_maker, settings, ("xray",))
    monkeypatch.setattr("vpnhub.services.configs.SshClient", lambda creds: nullcontext())
    revoked: list[str] = []

    async def revoke(self, refs):
        revoked.extend(client_id for _server, _proto, client_id in refs)
        return set()

    monkeypatch.setattr("vpnhub.services.devices.ProvisioningService.revoke_on_servers", revoke)
    ident = await _paired(svc, member)
    await AppProvisioner(uow, settings).provision(ident.device_id)
    configs = ConfigService(uow, settings)

    async def key(program: str, name: str = "Xray") -> str:
        answer = await configs.generate(
            member.id, server.id, "amnezia", ident.device_id, name, bundle=False, program=program
        )
        return next(f["text"] for f in answer["formats"] if f["id"] == "xray")

    amnezia, karing = await key("amnezia"), await key("karing")
    assert amnezia != karing
    assert await key("karing") == karing  # the second time it is the same key
    async with session_maker() as s:
        rows = {c.program: c for c in await s.scalars(select(m.DeviceConfig))}
    assert set(rows) == {"vpnhub", "amnezia", "karing"}
    assert len({c.client_id for c in rows.values()}) == 3
    assert rows["karing"].client_name == "Мама · Телефон · Karing"
    assert rows["vpnhub"].client_name == "Мама · Телефон"

    devices = DeviceService(uow, settings)
    [view] = await devices.list(member.id)
    assert [app["program"] for app in view["apps"]] == ["vpnhub"]
    assert {c["program"] for c in view["configs"]} == set(rows)
    await devices.disconnect(member.id, ident.device_id, "karing")
    assert revoked == [rows["karing"].client_id]

    # the app leaves by itself: the device stays for the program that is still on it
    await svc.disconnect(ident)
    assert revoked == [rows["karing"].client_id, rows["vpnhub"].client_id]
    [view] = await devices.list(member.id)
    assert (view["apps"], [c["program"] for c in view["configs"]]) == ([], ["amnezia"])

    # and it comes back to the same device, whatever the limit
    again = await svc.login(member.phone, "Passw0rd!", AppInfo("android", "Телефон"))
    assert again["deviceId"] == ident.device_id
    another = await svc.login(member.phone, "Passw0rd!", AppInfo("android", "Телефон"))
    assert another["deviceId"] != ident.device_id
    with pytest.raises(NotFound):
        await devices.disconnect("somebody else", ident.device_id, "amnezia")


async def test__key__not_for_a_program_that_takes_its_keys_itself(uow, settings, session_maker):
    _owner, member, server = await _world(session_maker, settings)
    for program in ("vpnhub", "incy", "no-such"):
        with pytest.raises(BadRequest) as error:
            await ConfigService(uow, settings).generate(member.id, server.id, "amnezia", "any", "Xray", program=program)
        assert error.value.key == "config.unknown_program"


async def test__program_disconnected_during_ssh__new_key_is_revoked(
    svc, uow, settings, session_maker, ssh, monkeypatch
):
    _owner, member, _server = await _world(session_maker, settings, ("xray",))
    ident = await _paired(svc, member)
    async with session_maker() as s:  # something else is on the device, so it stays
        s.add(m.DeviceConfig(device_id=ident.device_id, server_id="gone", vpn_type="amnezia", program="amnezia"))
        await s.commit()

    async def leave_then_add(self, ssh, server_ip, port, name):
        await svc.disconnect(ident)
        return ClientMaterial(client_id="LATE")

    monkeypatch.setattr(XrayProvisioner, "add_client", leave_then_add)
    await AppProvisioner(uow, settings).provision(ident.device_id)
    async with session_maker() as s:
        assert [c.program for c in await s.scalars(select(m.DeviceConfig))] == ["amnezia"]
        assert parse_pending((await s.scalars(select(m.ServerProtocol))).one().pending_revoke_json) == {"LATE"}


async def test__existing_device__only_of_the_person_or_for_an_administrator(svc, settings, session_maker):
    owner, member, _server = await _world(session_maker, settings)
    async with seed(session_maker) as s:
        theirs = await make_device(s, user_id=owner.id, name="d", platform="android")
        mine = await make_device(s, user_id=member.id, name="d", platform="android")
        router = await make_device(s, user_id=member.id, name="r", platform="router")
    for device_id in (theirs.id, "no-such"):
        with pytest.raises(NotFound):
            await svc.create_pairing(_ident(member), user_id=None, name="", device_id=device_id)
        with pytest.raises(NotFound):
            await svc.create_link(_ident(member), user_id=None, name="", platform="ios", device_id=device_id)
    with pytest.raises(BadRequest):
        await svc.create_pairing(_ident(member), user_id=None, name="", device_id=router.id)
    code = (await svc.create_pairing(_ident(owner, "admin"), user_id=None, name="", device_id=mine.id))["code"]
    ident = await svc.resolve((await svc.pair(code, PHONE))["token"], KIND_APP)
    assert (ident.device_id, ident.user_id) == (mine.id, member.id)


async def test__login__password_and_account_state(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    assert (await svc.login("+7 900 000-00-02", "Passw0rd!", PHONE))["token"]
    with pytest.raises(Unauthorized):
        await svc.login("+79000000002", "wrong", PHONE)
    await _set(session_maker, m.User, m.User.id == member.id, status="blocked")
    with pytest.raises(Unauthorized) as error:
        await svc.login("+79000000002", "Passw0rd!", PHONE)
    assert error.value.key == "auth.account_blocked"


async def test__unknown_platform__refused(svc, settings, session_maker):
    await _world(session_maker, settings)
    with pytest.raises(BadRequest):
        await svc.login("+79000000002", "Passw0rd!", AppInfo("toaster", "x"))


async def test__token__only_for_its_kind_and_dies_with_the_account(svc, settings, session_maker):
    _owner, member, _server = await _world(session_maker, settings)
    app_token = (await svc.login("+79000000002", "Passw0rd!", PHONE))["token"]
    link_token = (await svc.create_link(_ident(member), user_id=None, name="iPhone", platform="ios"))["path"][5:]
    assert await svc.resolve(app_token, KIND_APP, version="1.1.0")
    assert await svc.resolve(link_token, KIND_LINK)
    for token, kind in ((app_token, KIND_LINK), (link_token, KIND_APP), ("", KIND_APP), ("nope", KIND_APP)):
        with pytest.raises(Unauthorized):
            await svc.resolve(token, kind)
    async with session_maker() as s:
        assert "1.1.0" in (await s.scalars(select(m.DeviceApp.app_version))).all()
    await _set(session_maker, m.User, m.User.id == member.id, status="blocked")
    with pytest.raises(Unauthorized):
        await svc.resolve(app_token, KIND_APP)


async def test__disconnect__removes_device_and_owes_the_revocation(svc, uow, settings, session_maker, ssh, monkeypatch):
    _owner, member, _server = await _world(session_maker, settings, ("xray",))
    ident = await _paired(svc, member)
    await AppProvisioner(uow, settings).provision(ident.device_id)

    async def unreachable(self, refs):
        return set(refs)

    monkeypatch.setattr("vpnhub.services.devices.ProvisioningService.revoke_on_servers", unreachable)
    await svc.disconnect(ident)
    async with session_maker() as s:
        assert await s.get(m.Device, ident.device_id) is None
        assert (await s.scalars(select(m.DeviceApp))).all() == []
        assert parse_pending((await s.scalars(select(m.ServerProtocol))).one().pending_revoke_json) == {"UUID1"}


# ---- profile and background keys ---------------------------------------------


async def test__provision__creates_missing_keys_once(svc, uow, settings, session_maker, ssh):
    _owner, member, server = await _world(session_maker, settings)
    ident = await _paired(svc, member)
    before, etag = await svc.profile(ident)
    assert await _states(svc, ident) == {"awg": ("preparing", None), "xray": ("preparing", None)}
    assert before["servers"][0]["state"] == "preparing"

    worker = AppProvisioner(uow, settings)
    await worker.provision(ident.device_id)
    await worker.run_tick()
    assert sorted(ssh) == ["awg", "xray"]

    profile, etag2 = await svc.profile(ident)
    assert etag2 != etag
    assert profile["revision"] != before["revision"]
    [view] = profile["servers"]
    assert (view["id"], view["name"], view["state"]) == (server.id, "Амстердам", "ready")
    assert [c["proto"] for c in view["connections"]] == ["xray", "awg"]  # Xray is tried first
    assert view["connections"][0]["core"]["uuid"].startswith("UUID")
    # nothing changed: the same answer, so the app gets 304
    assert (await svc.profile(ident))[1] == etag2


async def test__profile__traffic_counter_does_not_reconnect_the_app(svc, uow, settings, session_maker, ssh):
    from vpnhub.services.limits import period_start

    _owner, member, server = await _world(session_maker, settings)
    ident = await _paired(svc, member)
    await AppProvisioner(uow, settings).provision(ident.device_id)
    before, etag = await svc.profile(ident)
    async with session_maker() as s:
        s.add(
            m.TrafficUsage(
                server_id=server.id,
                user_id=member.id,
                period_start=period_start(time.time(), None),
                rx_bytes=10,
                tx_bytes=5,
                updated_at=time.time(),
            )
        )
        (await s.get(m.Server, server.id)).name = "Амстердам 2"  # a new name is nothing for the core either
        await s.commit()
    after, etag2 = await svc.profile(ident)
    assert after["servers"][0]["name"] == "Амстердам 2"
    assert after["servers"][0]["usage"] == {"used": 15, "limit": None}
    assert etag2 != etag
    assert after["revision"] == before["revision"]


async def test__paused_and_suspended__no_settings_and_no_new_key(svc, uow, settings, session_maker, ssh):
    _owner, member, server = await _world(session_maker, settings)
    ident = await _paired(svc, member)
    async with seed(session_maker) as s:
        for proto, status in (("AmneziaWG", "paused"), ("Xray", "suspended")):
            await make_device_config(
                s,
                device_id=ident.device_id,
                server_id=server.id,
                vpn_type="amnezia",
                proto=proto,
                status=status,
                client_id=proto,
                program="vpnhub",
            )
    await AppProvisioner(uow, settings).provision(ident.device_id)
    assert ssh == []
    assert await _states(svc, ident) == {"awg": ("paused", None), "xray": ("suspended", "traffic_limit")}
    profile, _ = await svc.profile(ident)
    assert [c["core"] for c in profile["servers"][0]["connections"]] == [None, None]

    # a pause holds the whole device: a key for another program is no way around it
    with pytest.raises(BadRequest) as error:
        await ConfigService(uow, settings).generate(
            member.id, server.id, "amnezia", ident.device_id, "AmneziaWG", bundle=False, program="amnezia"
        )
    assert error.value.key == "config.on_pause"
    await svc.create_link(_ident(member), user_id=None, name="", platform="", device_id=ident.device_id, program="incy")
    await AppProvisioner(uow, settings).provision(ident.device_id)
    async with session_maker() as s:
        rows = [(c.program, c.proto) for c in await s.scalars(select(m.DeviceConfig))]
    assert ("incy", "AmneziaWG") not in rows


@pytest.mark.parametrize(
    ("model", "values", "expected"),
    [
        (m.Server, {"protection_mode": "locked"}, ("unavailable", "protected")),
        (m.ServerProtocol, {"running": False}, ("unavailable", "stopped")),
        (m.ServerProtocol, {"state": "installing"}, ("preparing", "updating")),
        (m.ServerProtocol, {"max_clients": 0}, ("unavailable", "config_limit")),
        (m.ServerProtocol, {"error_code": "awg_unsupported"}, ("unavailable", "unsupported")),
        (m.ServerProtocol, {"material_encrypted": None}, ("unavailable", "misconfigured")),
        (m.GroupMember, {"max_bytes": 0}, ("suspended", "traffic_limit")),
    ],
)
async def test__key_cannot_be_created__reason_in_profile(
    svc, uow, settings, session_maker, ssh, model, values, expected
):
    _owner, member, _server = await _world(session_maker, settings, ("awg",))
    ident = await _paired(svc, member)
    await _set(session_maker, model, model.id.isnot(None), **values)
    await AppProvisioner(uow, settings).provision(ident.device_id)
    assert ssh == []
    assert await _states(svc, ident) == {"awg": expected}


async def test__archived_or_not_shared_server__not_in_profile(svc, uow, settings, session_maker, ssh):
    _owner, member, server = await _world(session_maker, settings)
    ident = await _paired(svc, member)
    await _set(session_maker, m.Server, m.Server.id == server.id, archived_at=time.time())
    await AppProvisioner(uow, settings).provision(ident.device_id)
    assert (await svc.profile(ident))[0]["servers"] == []
    assert ssh == []


async def test__one_protocol_fails__others_are_ready_and_retry_waits(
    svc, uow, settings, session_maker, ssh, monkeypatch
):
    _owner, member, _server = await _world(session_maker, settings)
    ident = await _paired(svc, member)
    attempts = []

    async def broken(self, ssh, server_ip, port, name):
        attempts.append(1)
        raise ProvisioningError("xray_apply", "simulated")

    monkeypatch.setattr(XrayProvisioner, "add_client", broken)
    worker = AppProvisioner(uow, settings)
    await worker.provision(ident.device_id)
    await worker.provision(ident.device_id)
    assert len(attempts) == 1  # the second run came before the retry time
    assert await _states(svc, ident) == {"awg": ("ready", None), "xray": ("preparing", "retrying")}
    for failure in app_provisioning._failures.values():
        failure.retry_at = 0
    await worker.provision(ident.device_id)
    assert len(attempts) == 2


async def test__server_unreachable__retried_later(svc, uow, settings, session_maker, monkeypatch):
    _owner, member, _server = await _world(session_maker, settings)
    ident = await _paired(svc, member)

    class Dead:
        def __init__(self, creds):
            pass

        async def __aenter__(self):
            raise SshError("no route")

        async def __aexit__(self, *exc):
            return None

    monkeypatch.setattr(app_provisioning, "SshClient", Dead)
    await AppProvisioner(uow, settings).run_tick()
    assert set((await _states(svc, ident)).values()) == {("preparing", "retrying")}


async def test__container_being_replaced__not_counted_as_failure(svc, uow, settings, session_maker, ssh):
    _owner, member, server = await _world(session_maker, settings, ("awg",))
    ident = await _paired(svc, member)
    async with container_swap(server.id, "awg"):
        await AppProvisioner(uow, settings).provision(ident.device_id)
    assert ssh == []
    assert app_provisioning._failures == {}


async def test__access_taken_away_during_ssh__new_key_is_revoked(svc, uow, settings, session_maker, ssh, monkeypatch):
    _owner, member, _server = await _world(session_maker, settings, ("xray",))
    ident = await _paired(svc, member)

    async def add_while_access_is_removed(self, ssh, server_ip, port, name):
        await _set(session_maker, m.GroupMember, m.GroupMember.user_id == member.id, status="removed")
        return ClientMaterial(client_id="LATE")

    monkeypatch.setattr(XrayProvisioner, "add_client", add_while_access_is_removed)
    await AppProvisioner(uow, settings).provision(ident.device_id)
    async with session_maker() as s:
        assert (await s.scalars(select(m.DeviceConfig))).all() == []
        assert parse_pending((await s.scalars(select(m.ServerProtocol))).one().pending_revoke_json) == {"LATE"}


async def test__device_deleted_during_ssh__new_key_is_revoked(svc, uow, settings, session_maker, ssh, monkeypatch):
    _owner, member, _server = await _world(session_maker, settings, ("xray",))
    ident = await _paired(svc, member)

    async def add_while_device_is_deleted(self, ssh, server_ip, port, name):
        async with session_maker() as s:
            await s.delete(await s.get(m.Device, ident.device_id))
            await s.commit()
        return ClientMaterial(client_id="LATE")

    monkeypatch.setattr(XrayProvisioner, "add_client", add_while_device_is_deleted)
    await AppProvisioner(uow, settings).provision(ident.device_id)
    async with session_maker() as s:
        assert parse_pending((await s.scalars(select(m.ServerProtocol))).one().pending_revoke_json) == {"LATE"}


async def test__ordinary_device__worker_leaves_it_alone(uow, settings, session_maker, ssh):
    _owner, member, _server = await _world(session_maker, settings)
    async with seed(session_maker) as s:
        device = await make_device(s, user_id=member.id)
    worker = AppProvisioner(uow, settings)
    assert await worker.run_tick() == 0
    await worker.provision(device.id)
    assert ssh == []


async def test__single_key_of_a_managed_device__cannot_be_deleted(svc, uow, settings, session_maker, ssh):
    owner, member, server = await _world(session_maker, settings, ("xray",))
    ident = await _paired(svc, member)
    await AppProvisioner(uow, settings).provision(ident.device_id)
    async with session_maker() as s:
        config = (await s.scalars(select(m.DeviceConfig))).one()
    for call in (
        ConfigService(uow, settings).remove(member.id, server.id, "amnezia", ident.device_id, "Xray", "vpnhub"),
        ServerAccessService(uow, settings).revoke_client(owner.id, server.id, config.id),
    ):
        with pytest.raises(DomainError) as error:
            await call
        assert error.value.key == "device.app_managed"


# ---- subscription link -------------------------------------------------------


async def test__subscription__ready_connections_only(svc, uow, settings, session_maker, ssh):
    _owner, member, _server = await _world(session_maker, settings)
    path = (await svc.create_link(_ident(member), user_id=None, name="iPhone", platform="ios"))["path"]
    ident = await svc.resolve(path.removeprefix("/sub/"), KIND_LINK)
    empty = yaml.safe_load((await svc.subscription(ident))[0])
    assert empty["proxies"] == []
    async with seed(session_maker) as s:
        s.add(m.DirectSite(value="bank.ru", position=0))
    await AppProvisioner(uow, settings).run_tick()
    config = yaml.safe_load((await svc.subscription(ident))[0])
    assert [p["name"] for p in config["proxies"]] == ["Амстердам · Xray", "Амстердам · AmneziaWG"]
    assert config["rules"][0] == "DOMAIN-SUFFIX,bank.ru,DIRECT"
    assert config["proxy-groups"][0]["proxies"][0] == "Авто"
    async with seed(session_maker) as s:
        await s.execute(update(m.User).where(m.User.id == member.id).values(lang="en"))
    assert yaml.safe_load((await svc.subscription(ident))[0])["proxy-groups"][0]["proxies"][0] == "Automatic"


async def test__subscription__tells_the_program_about_the_panel_and_the_traffic(svc, settings, session_maker):
    from vpnhub.services.limits import period_start

    _owner, member, server = await _world(session_maker, settings)
    path = (await svc.create_link(_ident(member), user_id=None, name="iPhone", platform="ios"))["path"]
    ident = await svc.resolve(path.removeprefix("/sub/"), KIND_LINK)
    async with seed(session_maker) as s:
        s.add(
            m.TrafficUsage(
                server_id=server.id,
                user_id=member.id,
                period_start=period_start(time.time(), None),
                rx_bytes=10,
                tx_bytes=50,
                updated_at=time.time(),
            )
        )
    # the address of the panel is not set and nobody limits the traffic
    assert (await svc.subscription(ident))[1] == {"Profile-Title": "VPN Hub"}

    settings.base_url = "https://hub.example.com"
    await _set(session_maker, m.GroupMember, m.GroupMember.user_id == member.id, max_bytes=1000)
    assert (await svc.subscription(ident))[1] == {
        "Profile-Title": "VPN Hub",
        "Profile-Web-Page-Url": "https://hub.example.com",
        "Subscription-Userinfo": "upload=10; download=50; total=1000",
    }
    await _set(session_maker, m.GroupMember, m.GroupMember.user_id == member.id, max_bytes=0)
    assert "Subscription-Userinfo" not in (await svc.subscription(ident))[1]


async def test__subscription__incy_gets_the_same_servers_as_links(svc, uow, settings, session_maker, ssh):
    _owner, member, _server = await _world(session_maker, settings)
    path = (await svc.create_link(_ident(member), user_id=None, name="iPhone", platform="ios"))["path"]
    ident = await svc.resolve(path.removeprefix("/sub/"), KIND_LINK)
    async with seed(session_maker) as s:
        s.add(m.DirectSite(value="bank.ru", position=0))
    assert [line.split("/onadd/")[0] for line in (await svc.subscription(ident, as_links=True))[0].splitlines()] == [
        "incy://routing"
    ]
    await AppProvisioner(uow, settings).run_tick()
    text, about = await svc.subscription(ident, as_links=True)
    xray, awg, routing = text.splitlines()
    assert xray.startswith("vless://")
    assert unquote(xray).endswith("#Амстердам · Xray")
    assert awg.startswith("awg://")
    assert unquote(awg).endswith("#Амстердам · AmneziaWG")
    assert "domain:bank.ru" in base64.b64decode(routing.rsplit("/", 1)[1]).decode()
    assert about == (await svc.subscription(ident))[1]


@pytest.mark.parametrize(
    ("program", "links"),
    [("INCY/3.9.13/linux", True), ("incy/1.0", True), ("ClashMeta/1.19", False), ("clash-verge/v2 INCY/1", False)],
)
async def test__subscription__the_page_knows_the_program(program, links):
    class Service:
        async def resolve(self, token, kind):
            assert (token, kind) == ("s3cret", KIND_LINK)

        async def subscription(self, _ident, *, as_links):
            return "links" if as_links else "proxies: []", {"Profile-Title": "VPN Hub"}

    request = Request({"type": "http", "headers": [(b"user-agent", program.encode())]})
    answer = await subscription("s3cret", request, Service())
    assert answer.body == (b"links" if links else b"proxies: []")
    assert answer.media_type == ("text/plain" if links else "text/yaml")
    assert answer.headers["profile-title"] == "VPN Hub"
    assert answer.headers["profile-update-interval"] == "1"
    assert answer.headers["cache-control"] == "private, no-store"
