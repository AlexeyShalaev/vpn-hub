""" "Help me" from the app: who reads it, what it concludes, how it goes away."""

from __future__ import annotations

import time

import pytest
from sqlalchemy import select

from tests.factories.orm import (
    add_member,
    grant_group_server,
    make_device_config,
    make_group,
    make_server,
    make_server_protocol,
    make_user,
    seed,
)
from tests.integration.services.test_client_apps import _ident, _paired, _set, _world
from vpnhub.core.errors import BadRequest, NotFound, TooManyRequests
from vpnhub.infra import ratelimit
from vpnhub.infra.db.orm import models as m
from vpnhub.services.admin import AdminService
from vpnhub.services.app_provisioning import AppProvisioner
from vpnhub.services.client_apps import AppIdentity, ClientAppService
from vpnhub.services.devices import DeviceService
from vpnhub.services.help import KEEP, PER_HOUR, HelpService, clean_seen

pytestmark = pytest.mark.integration


@pytest.fixture
def apps(uow, settings, monkeypatch) -> ClientAppService:
    monkeypatch.setattr(AppProvisioner, "schedule", lambda self, device_id: None)
    return ClientAppService(uow, settings)


@pytest.fixture
def svc(uow, settings, monkeypatch) -> HelpService:
    monkeypatch.setattr(ratelimit, "_limiter", ratelimit.RateLimiter())
    monkeypatch.setattr("vpnhub.services.help.get_limiter", ratelimit.get_limiter)
    return HelpService(uow, settings)


@pytest.fixture
async def family(apps, session_maker, settings):
    """The owner, the mother with a connected phone and a key on her server."""
    owner, member, server = await _world(session_maker, settings)
    phone = await _paired(apps, member)
    await _keys(session_maker, phone.device_id, server.id)
    return owner, member, server, phone.device_id


async def _keys(session_maker, device_id: str, server_id: str) -> None:
    async with seed(session_maker) as s:
        for proto, key in (("AmneziaWG", "K"), ("Xray", "U")):
            await make_device_config(
                s,
                program="vpnhub",
                device_id=device_id,
                server_id=server_id,
                vpn_type="amnezia",
                proto=proto,
                client_id=key + server_id,
                client_ip="10.8.1.3",
            )


async def _second_city(session_maker, settings, owner, member, like, name="Франкфурт"):
    async with seed(session_maker) as s:
        server = await make_server(s, owner_id=owner.id, name=name, status="online", installed_vpns=("amnezia",))
        for sp in (await s.scalars(select(m.ServerProtocol).where(m.ServerProtocol.server_id == like.id))).all():
            await make_server_protocol(
                s,
                server_id=server.id,
                proto=sp.proto,
                port="443",
                state="installed",
                installed=True,
                running=True,
                material_encrypted=sp.material_encrypted,
                params_json=sp.params_json,
            )
        group = await make_group(s, owner_id=owner.id, token=f"grp-{name}")
        await add_member(s, group_id=group.id, user_id=member.id)
        await grant_group_server(s, group_id=group.id, server_id=server.id, vpn_type="amnezia")
    return server


async def _read(svc, owner) -> dict:
    (request,) = await svc.list_for(_ident(owner))
    return request


async def _shown(apps, device_id, member) -> dict | None:
    return (await apps.profile(AppIdentity(device_id, member.id)))[0]["help"]["request"]


# ---- a request and its answer --------------------------------------------------


async def test_question_and_answer(apps, svc, family) -> None:
    owner, member, server, phone = family
    assert await _shown(apps, phone, member) is None
    before = await apps.profile(AppIdentity(phone, member.id))

    await svc.ask(phone, "nothing", "  ничего не работает ", {"found": "silent", "vpn": "on"})
    request = await _read(svc, owner)
    assert (request["user"]["name"], request["kind"], request["text"]) == ("Мама", "nothing", "ничего не работает")
    assert request["device"]["appVersion"] == "1.0.0"
    assert request["waiting"]
    assert (await _shown(apps, phone, member))["answer"] is None

    offer = {"do": "way", "server": server.id, "proto": "xray"}
    await svc.answer(_ident(owner), phone, "Попробуй так", offer)
    shown = await _shown(apps, phone, member)
    assert (shown["answer"]["text"], shown["answer"]["do"], shown["closed"]) == ("Попробуй так", offer, False)
    assert not (await _read(svc, owner))["waiting"]
    after = await apps.profile(AppIdentity(phone, member.id))
    assert after[1] != before[1]
    assert after[0]["revision"] == before[0]["revision"]  # an answer must not break the connection

    # she writes again: the owner sees it as new, the app does not show the old answer as if it were to this
    await svc.ask(phone, "slow", "", {})
    assert (await _read(svc, owner))["waiting"]
    assert (await _read(svc, owner))["answer"]["text"] == "Попробуй так"
    assert (await _shown(apps, phone, member))["answer"] is None

    await svc.close(_ident(owner), phone)
    assert await svc.list_for(_ident(owner)) == []
    assert (await _shown(apps, phone, member))["closed"]
    with pytest.raises(NotFound):
        await svc.answer(_ident(owner), phone, "поздно", None)
    await svc.close_own(phone)
    assert await _shown(apps, phone, member) is None

    # a new request starts clean
    await svc.ask(phone, "", "опять", {})
    request = await _read(svc, owner)
    assert (request["answer"], request["waiting"], request["text"]) == (None, True, "опять")


async def test_person_takes_it_back(apps, svc, family) -> None:
    owner, member, _, phone = family
    await svc.ask(phone, "", "", {})
    await svc.close_own(phone)
    assert await svc.list_for(_ident(owner)) == []
    assert await _shown(apps, phone, member) is None


async def test_answer_must_say_something_possible(svc, family) -> None:
    owner, _, server, phone = family
    await svc.ask(phone, "", "", {})
    me = _ident(owner)
    with pytest.raises(BadRequest):
        await svc.answer(me, phone, "  ", None)
    for wrong in (
        {"do": "city", "server": "somebody-elses"},
        {"do": "way", "server": server.id, "proto": "openvpn"},
        {"do": "city"},
    ):
        with pytest.raises(BadRequest):
            await svc.answer(me, phone, "", wrong)
    await svc.answer(me, phone, "", {"do": "update"})


# ---- who reads it ----------------------------------------------------------------


async def test_only_those_who_gave_the_vpn_read_it(svc, family, session_maker) -> None:
    owner, member, server, phone = family
    async with seed(session_maker) as s:
        admin = await make_user(s, phone="+79000000003", name="Администратор", admin=True)
        other = await make_user(s, phone="+79000000004", name="Другой владелец")
        theirs = await make_server(s, owner_id=other.id, name="Чужой")
        s.add(m.Group(owner_user_id=other.id, name="Чужая группа", token="t-other"))
    await svc.ask(phone, "", "", {"servers": {theirs.id: {"xray": "ok"}, server.id: {"xray": "ok"}}})
    assert len(await svc.list_for(_ident(owner))) == 1
    for stranger in (_ident(member), _ident(other), _ident(admin, "admin")):
        assert await svc.list_for(stranger) == []
        with pytest.raises(NotFound):
            await svc.answer(stranger, phone, "привет", None)
        with pytest.raises(NotFound):
            await svc.close(stranger, phone)


async def test_two_owners_see_only_their_own_servers(svc, family, session_maker, settings) -> None:
    owner, member, server, phone = family
    async with seed(session_maker) as s:
        aunt = await make_user(s, phone="+79000000005", name="Тётя")
    hers = await _second_city(session_maker, settings, aunt, member, server, "Осло")
    await _keys(session_maker, phone, hers.id)
    await svc.ask(phone, "", "", {"city": hers.id, "servers": {hers.id: {"xray": "silent"}}})
    seen_by_owner, seen_by_aunt = await _read(svc, owner), await _read(svc, aunt)
    assert [s["name"] for s in seen_by_owner["servers"]] == ["Амстердам"]
    assert "Осло" not in str(seen_by_owner)
    assert seen_by_aunt["seen"]["city"] == "Осло"
    offer = {"do": "city", "server": hers.id}
    with pytest.raises(BadRequest):
        await svc.answer(_ident(owner), phone, "", offer)
    await svc.answer(_ident(aunt), phone, "Ко мне", offer)
    assert (await _read(svc, owner))["answer"]["do"] is None
    assert (await _read(svc, aunt))["answer"]["do"] == offer


async def test_administrator_reads_when_there_is_no_owner(apps, svc, session_maker) -> None:
    async with seed(session_maker) as s:
        admin = await make_user(s, phone="+79000000001", name="Администратор", admin=True)
        lonely = await make_user(s, phone="+79000000002", name="Без группы")
    phone = await _paired(apps, lonely)
    await svc.ask(phone.device_id, "", "нет ни одного города", {})
    (request,) = await svc.list_for(_ident(admin, "admin"))
    assert request["why"]["code"] == "no_access"
    await svc.answer(_ident(admin, "admin"), phone.device_id, "Сейчас добавлю", None)


# ---- limits and deletion -----------------------------------------------------------


async def test_a_device_cannot_flood(svc, family) -> None:
    *_, phone = family
    for _ in range(PER_HOUR):
        await svc.ask(phone, "", "x" * 2000, {})
    with pytest.raises(TooManyRequests):
        await svc.ask(phone, "", "", {})


async def test_only_known_codes_are_kept() -> None:
    allowed = {"s1": {"xray"}}
    seen = clean_seen(
        {
            "found": "silent; example.com",
            "vpn": ["on"],
            "city": "s2",
            "other": "yes",
            "update": "1.2.3 of example.com",
            "wifi": "Home",
            "servers": {"s1": {"xray": "ok", "awg": "ok", "ssh": "1.2.3.4"}, "s2": {"xray": "ok"}},
        },
        allowed,
    )
    assert seen == {
        "found": "",
        "vpn": "",
        "city": "",
        "other": False,
        "listed": False,
        "update": "",
        "servers": {"s1": {"xray": "ok"}},
    }
    assert clean_seen({"servers": [1], "found": {}}, allowed)["servers"] == {}


async def test_deletion(uow, svc, settings, family, session_maker) -> None:
    owner, member, _, phone = family

    async def left() -> int:
        async with session_maker() as s:
            return len((await s.scalars(select(m.HelpRequest.device_id))).all())

    await svc.ask(phone, "", "", {})
    old = time.time() - KEEP - 60
    await _set(session_maker, m.HelpRequest, m.HelpRequest.device_id == phone, at=old)
    assert await svc.purge_old() == 0  # an open one stays
    await svc.close(_ident(owner), phone)
    assert await svc.purge_old() == 0
    await _set(session_maker, m.HelpRequest, m.HelpRequest.device_id == phone, closed_at=old)
    assert await svc.purge_old() == 1
    assert await left() == 0

    await svc.ask(phone, "", "", {})
    await DeviceService(uow, settings).delete(member.id, phone)
    assert await left() == 0


async def test_deletion_of_the_person(uow, svc, settings, family, session_maker) -> None:
    _, member, _, phone = family
    await svc.ask(phone, "", "", {})
    await AdminService(uow, settings, None).delete_user(member.id)
    async with session_maker() as s:
        assert (await s.scalars(select(m.HelpRequest))).all() == []


# ---- conclusions ---------------------------------------------------------------------


async def _why(svc, owner, phone, **seen) -> tuple[str, dict | None]:
    ratelimit.get_limiter().reset(f"help:{phone}")
    await svc.ask(phone, "", "", seen)
    request = await _read(svc, owner)
    return request["why"]["code"], request["suggested"]


async def test_conclusions_of_the_hub(svc, family, session_maker) -> None:
    owner, _, server, phone = family
    works = {server.id: {"xray": "ok", "awg": "ok"}}
    assert (await _why(svc, owner, phone, servers=works))[0] == "fine"

    async def one(model, where, back, **values):
        await _set(session_maker, model, where, **values)
        code = (await _why(svc, owner, phone, found="other_vpn", servers=works))[0]
        await _set(session_maker, model, where, **back)
        return code

    keys = m.DeviceConfig.device_id == phone
    this = m.Server.id == server.id
    assert await one(m.DeviceConfig, keys, {"status": "active"}, status="paused") == "paused"
    assert await one(m.DeviceConfig, keys, {"status": "active"}, status="suspended") == "limit"
    assert await one(m.Server, this, {"status": "online"}, status="offline") == "offline"
    protocols = m.ServerProtocol.server_id == server.id
    assert await one(m.ServerProtocol, protocols, {"error_code": None}, error_code="awg_unsupported") == "unsupported"


async def test_config_missing_on_the_server(svc, family, session_maker) -> None:
    owner, _, server, phone = family
    async with seed(session_maker) as s:
        for config in (await s.scalars(select(m.DeviceConfig).where(m.DeviceConfig.device_id == phone))).all():
            await s.delete(config)
    assert (await _why(svc, owner, phone))[0] == "preparing"
    await _set(session_maker, m.ServerProtocol, m.ServerProtocol.server_id == server.id, running=False)
    assert (await _why(svc, owner, phone))[0] == "stopped"
    await _set(session_maker, m.Server, m.Server.id == server.id, protection_mode="locked")
    assert (await _why(svc, owner, phone))[0] == "protected"


async def test_blocked_server_comes_from_the_words_of_the_family(svc, family, session_maker, monkeypatch) -> None:
    owner, _, _, phone = family
    monkeypatch.setattr("vpnhub.services.evidence.conclude", lambda *_: {"code": "blocked", "protocols": []})
    assert (await _why(svc, owner, phone, found="silent"))[0] == "blocked"


async def test_what_the_app_saw(svc, family, session_maker, settings) -> None:
    owner, member, server, phone = family
    silent, works = {"xray": "silent", "awg": "silent"}, {"xray": "ok", "awg": "ok"}
    for found in ("other_vpn", "listed", "offline", "off", "entry", "stuck", "service"):
        assert (await _why(svc, owner, phone, found=found, servers={server.id: silent}))[0] == found.replace(
            "offline", "no_internet"
        )
    assert await _why(svc, owner, phone, servers={server.id: silent}) == ("silent", None)
    assert (await _why(svc, owner, phone, servers={server.id: {"xray": "frozen", "awg": "silent"}}))[0] == "frozen"
    assert await _why(svc, owner, phone, servers={server.id: works}, update="0.18.0") == ("update", {"do": "update"})
    assert await _why(svc, owner, phone, city=server.id, servers={server.id: {"xray": "silent", "awg": "ok"}}) == (
        "protocol",
        {"do": "way", "server": server.id, "proto": "awg"},
    )

    second = await _second_city(session_maker, settings, owner, member, server)
    await _keys(session_maker, phone, second.id)
    both = {server.id: silent, second.id: works}
    assert await _why(svc, owner, phone, city=server.id, servers=both) == ("silent", {"do": "auto"})
    # nobody chose the silent city: the app goes round it by itself
    assert (await _why(svc, owner, phone, servers=both))[0] == "fine"
    assert (await _why(svc, owner, phone, servers={server.id: silent, second.id: silent}))[0] == "nothing"
