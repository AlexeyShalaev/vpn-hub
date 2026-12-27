"""The app says with its usual request for the profile which servers answer it."""

from __future__ import annotations

import json
import time

import pytest
from sqlalchemy import func, select, update

from tests.factories.orm import make_device_config, seed
from tests.integration.services.test_client_apps import PHONE, _ident, _world
from vpnhub.infra.db.orm import models as m
from vpnhub.services import history
from vpnhub.services.app_provisioning import AppProvisioner
from vpnhub.services.client_apps import KIND_APP, AppIdentity, ClientAppService
from vpnhub.services.hostmetrics import HostMetricsService
from vpnhub.services.servers import ServerService

pytestmark = pytest.mark.integration


@pytest.fixture
def svc(uow, settings, monkeypatch) -> ClientAppService:
    monkeypatch.setattr(AppProvisioner, "schedule", lambda self, device_id: None)
    return ClientAppService(uow, settings)


async def _phone(svc, session_maker, user, server) -> AppIdentity:
    code = (await svc.create_pairing(_ident(user), user_id=None, name=""))["code"]
    ident = await svc.resolve((await svc.pair(code, PHONE))["token"], KIND_APP)
    async with seed(session_maker) as s:
        for proto, key in (("AmneziaWG", "K"), ("Xray", "U")):
            await make_device_config(
                s, device_id=ident.device_id, server_id=server.id, vpn_type="amnezia", proto=proto, client_id=key + code
            )
    return ident


async def _say(svc, ident, server, *, net="mobile", rev=None, again=True, variants=None, **words) -> dict:
    if again:
        svc.diagnostics._reached.clear()  # a minute has passed
    if rev is None:
        rev = (await svc.profile(ident))[0]["revision"]
    raw = {"v": 1, "net": net, "rev": rev, "seen": {server.id: words}}
    if variants:
        raw["with"] = {f"{server.id}/{proto}": variant for proto, variant in variants.items()}
    raw = json.dumps(raw)
    return (await svc.profile(ident, raw))[0]


async def _reach(uow, settings, owner, server) -> dict | None:
    return (await ServerService(uow, settings).get(owner.id, server.id))["reach"]


async def _rows(session_maker, *conditions) -> int:
    async with session_maker() as s:
        o = m.ServerObservation
        return await s.scalar(select(func.count(o.id)).where(o.stage == history.REACH, *conditions))


SILENT = [0, 1800, 20]
ANSWERS = [80, 5, 5]
RAW = m.ServerObservation.result != "changed"


async def test_two_phones_lose_the_server_and_see_it_again(svc, uow, settings, session_maker) -> None:
    owner, member, server = await _world(session_maker, settings)
    phone, hers = await _phone(svc, session_maker, member, server), await _phone(svc, session_maker, member, server)

    profile = await _say(svc, phone, server, xray=SILENT, awg=SILENT)
    assert profile["servers"][0]["blockedOn"] == []  # one device is no proof
    found = await _reach(uow, settings, owner, server)
    assert (found["code"], found["networks"], found["protocols"]) == ("one", ["mobile"], ["awg", "xray"])

    before = await svc.profile(hers)
    profile = await _say(svc, hers, server, xray=SILENT)
    assert profile["servers"][0]["blockedOn"] == ["mobile"]
    assert profile["revision"] == before[0]["revision"]  # nobody reconnects because of it
    assert (await svc.profile(hers))[1] != before[1]
    found = await _reach(uow, settings, owner, server)
    assert (found["code"], found["devices"]) == ("blocked", 2)
    assert found["since"] == pytest.approx(time.time() - 1800, abs=5)

    # the same words again: the rows are rewritten, "since" stays, nothing new in the history
    await _say(svc, hers, server, xray=[0, 30, 10])
    assert (await _reach(uow, settings, owner, server))["since"] == pytest.approx(time.time() - 1800, abs=5)
    assert await _rows(session_maker, RAW) == 3

    profile = await _say(svc, hers, server, xray=ANSWERS)
    assert profile["servers"][0]["blockedOn"] == []
    await _say(svc, phone, server, xray=ANSWERS, awg=ANSWERS)
    assert (await _reach(uow, settings, owner, server))["code"] == "fine"

    shown = await history.overview(uow, owner.id, server.id, "24h", None)
    assert [event["kind"] for event in shown["timeline"]] == ["reachable", "blocked"]
    assert shown["series"] == []
    assert (await history.active_incidents(uow, owner.id))["incidents"] == []


async def test_what_worked_for_one_is_offered_to_others(svc, uow, session_maker, settings) -> None:
    owner, member, server = await _world(session_maker, settings)
    phone, hers = await _phone(svc, session_maker, member, server), await _phone(svc, session_maker, member, server)
    before = await svc.profile(hers)
    assert before[0]["servers"][0]["helped"] == {}

    await _say(svc, phone, server, variants={"xray": "safari"}, xray=ANSWERS, awg=ANSWERS)
    after = await svc.profile(hers)
    assert after[0]["servers"][0]["helped"] == {"mobile": [{"proto": "xray", "variant": "safari", "devices": 1}]}
    assert after[1] != before[1]
    assert after[0]["revision"] == before[0]["revision"]  # nobody reconnects because of it
    profile = await _say(svc, hers, server, variants={"xray": "safari", "outline": "plain"}, xray=ANSWERS)
    assert profile["servers"][0]["helped"]["mobile"][0]["devices"] == 2
    await _say(svc, hers, server, net="other", variants={"awg": "quic"}, awg=ANSWERS)
    [shown] = await ServerService(uow, settings).list(owner.id)
    assert shown["helped"] == {
        "mobile": [{"proto": "xray", "variant": "safari", "devices": 2}],
        "other": [{"proto": "awg", "variant": "quic", "devices": 1}],
    }

    # it is silent again, or the usual settings work
    await _say(svc, phone, server, xray=[0, 1800, 1])
    profile = await _say(svc, hers, server, xray=ANSWERS)
    assert profile["servers"][0]["helped"] == {"other": [{"proto": "awg", "variant": "quic", "devices": 1}]}


async def test_a_word_about_other_settings_does_not_count(svc, session_maker, settings) -> None:
    _, member, server = await _world(session_maker, settings)
    phone = await _phone(svc, session_maker, member, server)
    await _say(svc, phone, server, rev="old", xray=SILENT)
    assert await _rows(session_maker) == 0


async def test_only_own_servers_and_their_protocols(svc, session_maker, settings) -> None:
    _, member, server = await _world(session_maker, settings)
    phone = await _phone(svc, session_maker, member, server)
    foreign = m.Server(id="somebody", owner_user_id="x", name="n", provider="p", ip="203.0.113.9")
    async with seed(session_maker) as s:
        s.add(foreign)
    await _say(svc, phone, foreign, xray=SILENT)
    await _say(svc, phone, server, outline=SILENT)
    assert await _rows(session_maker) == 0


async def test_not_more_often_than_once_a_minute(svc, session_maker, settings) -> None:
    _, member, server = await _world(session_maker, settings)
    phone = await _phone(svc, session_maker, member, server)
    await _say(svc, phone, server, xray=SILENT)
    await _say(svc, phone, server, again=False, xray=ANSWERS, awg=ANSWERS)
    assert await _rows(session_maker, RAW) == 1


@pytest.mark.parametrize(
    "raw", ["", "nonsense", '{"v":9}', '{"v":1,"net":"other","rev":"r","seen":{},"with":{"s/awg":"<b>"}}']
)
async def test_an_older_or_broken_app_gets_its_profile(svc, session_maker, settings, raw) -> None:
    _, member, server = await _world(session_maker, settings)
    phone = await _phone(svc, session_maker, member, server)
    assert (await svc.profile(phone, raw))[0]["servers"][0]["id"] == server.id


async def test_the_words_go_with_the_device_and_with_time(svc, uow, settings, session_maker) -> None:
    owner, member, server = await _world(session_maker, settings)
    phone, hers = await _phone(svc, session_maker, member, server), await _phone(svc, session_maker, member, server)
    await _say(svc, phone, server, xray=SILENT)
    await _say(svc, hers, server, xray=SILENT)
    async with seed(session_maker) as s:
        await s.delete(await s.get(m.Device, hers.device_id))
    assert (await _reach(uow, settings, owner, server))["code"] == "one"

    now = time.time()
    await history.rollup(uow, now + 7200, retained_from=now - 86400)
    async with session_maker() as s:
        assert await s.scalar(select(func.count(m.ServerObservationHourly.id))) == 0
        o = m.ServerObservation
        await s.execute(update(o).where(o.stage == history.REACH, RAW).values(at=now - 3 * 86400))
        await s.commit()
    assert await _reach(uow, settings, owner, server) is None
    await HostMetricsService(uow, settings)._observations(now)
    assert await _rows(session_maker, RAW) == 0
