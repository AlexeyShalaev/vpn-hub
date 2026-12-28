"""What a person sends past the VPN: how devices agree, and what the hub keeps."""

from __future__ import annotations

import asyncio
import json
import os

import pytest
from sqlalchemy import select

import vpnhub.infra.keyring as kr
from tests.factories.orm import make_user, seed
from vpnhub.core.errors import Unauthorized
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.security import data_secret, decrypt_secret
from vpnhub.services import route_choices
from vpnhub.services.route_choices import MOST, Line, RouteChoiceService, merge

pytestmark = pytest.mark.integration
postgres_only = pytest.mark.skipif(
    not os.environ.get("VPNHUB_TEST_PG_URL"), reason="SQLite neither locks rows nor follows the deleted person"
)


@pytest.fixture
def svc(uow, settings) -> RouteChoiceService:
    return RouteChoiceService(uow, settings)


@pytest.fixture
async def person(session_maker) -> str:
    async with seed(session_maker) as s:
        return (await make_user(s, phone="+79000000001", name="Мама")).id


def _ways(view: dict) -> dict[str, str]:
    return {i["id"]: i["way"] for i in view["items"]}


async def _row(session_maker, user_id: str) -> m.RouteChoice | None:
    async with session_maker() as s:
        return await s.scalar(select(m.RouteChoice).where(m.RouteChoice.user_id == user_id))


async def test__the_devices_of_a_person_share_one_choice(svc, person, session_maker):
    async with seed(session_maker) as s:
        other = (await make_user(s, phone="+79000000002", name="Папа")).id
    assert await svc.current(person) == {"on": True, "revision": 0, "items": []}

    await svc.change(person, [("steam", "auto", 60)])
    view = await svc.change(person, [("shop.example", "direct", 0)])

    assert _ways(view) == {"steam": "auto", "shop.example": "direct"}
    assert view["revision"] == 2
    assert next(i["ago"] for i in view["items"] if i["id"] == "steam") in (60, 61)
    assert _ways(await svc.current(person)) == _ways(view)
    assert (await svc.current(other))["items"] == []


async def test__the_latest_change_of_a_line_wins__whoever_comes_last(svc, person):
    await svc.change(person, [("steam", "direct", 10)])
    late = await svc.change(person, [("steam", "vpn", 3600), ("youtube", "vpn", 3600)])  # was without a network
    assert _ways(late) == {"steam": "direct", "youtube": "vpn"}

    await svc.change(person, [("steam", None, 5)])
    back = await svc.change(person, [("steam", "vpn", 3600)])
    assert _ways(back) == {"youtube": "vpn"}, "a removed line does not come back from a device that was away"
    assert _ways(await svc.change(person, [("steam", "vpn", 0)])) == {"steam": "vpn", "youtube": "vpn"}


async def test__the_same_choice_again_is_no_news(svc, person):
    first = await svc.change(person, [("steam", "direct", 10)])
    again = await svc.change(person, [("steam", "direct", 0)])
    assert again["revision"] == first["revision"] == 1


async def test__switched_off_the_hub_forgets_and_takes_nothing(svc, person, session_maker):
    await svc.change(person, [("steam", "direct", 0)])

    off = await svc.change(person, [], on=False)
    assert off == {"on": False, "revision": 2, "items": []}
    assert (await _row(session_maker, person)).data is None
    assert await svc.change(person, [("youtube", "vpn", 0)]) == off
    assert await svc.change(person, [], on=False) == off

    on = await svc.change(person, [("steam", "auto", 0)], on=True)
    assert (on["on"], on["revision"], _ways(on)) == (True, 3, {"steam": "auto"})


async def test__it_can_be_switched_off_before_anything_is_kept(svc, person):
    assert (await svc.change(person, [], on=False)) == {"on": False, "revision": 1, "items": []}
    assert (await svc.current(person))["on"] is False


async def test__what_is_kept_is_encrypted_and_survives_a_new_master_key(svc, person, session_maker, uow, settings):
    await svc.change(person, [("secret.example", "direct", 0)])
    row = await _row(session_maker, person)
    assert "secret" not in row.data
    assert "secret.example" in decrypt_secret(settings.secret_key, row.data)

    before = dict(kr._state)
    try:
        await kr.apply_master(uow, settings, "another-long-master-key", source="env", persist=False)
        assert settings.secret_key == data_secret("another-long-master-key")
        assert _ways(await svc.current(person)) == {"secret.example": "direct"}
    finally:
        kr._state.update(before)


async def test__a_lost_key_makes_the_devices_send_everything_again(svc, person, settings):
    for i in range(3):
        await svc.change(person, [(f"site{i}.example", "direct", 0)])
    settings.secret_key = "quite another key"

    assert await svc.current(person) == {"on": True, "revision": 0, "items": []}
    view = await svc.change(person, [("steam", "vpn", 0)])
    assert (view["revision"], _ways(view)) == (1, {"steam": "vpn"})


@postgres_only
async def test__two_devices_come_at_once(svc, person):
    await asyncio.gather(*(svc.change(person, [(f"site{i}.example", "direct", 0)]) for i in range(5)))
    view = await svc.current(person)
    assert len(view["items"]) == view["revision"] == 5


@postgres_only
async def test__a_person_who_is_gone_takes_the_choice_along(svc, person, session_maker):
    await svc.change(person, [("steam", "direct", 0)])
    async with session_maker() as s:
        await s.delete(await s.get(m.User, person))
        await s.commit()
    assert await _row(session_maker, person) is None
    with pytest.raises(Unauthorized):
        await svc.change(person, [("steam", "direct", 0)])


def test__merge__leaves_out_what_is_not_a_line():
    lines = merge(
        {}, [("ok.example", "vpn", 0), ("a b", "vpn", 0), ("x/y", "vpn", 0), ("", "vpn", 0), ("s", "?", 0)], 100
    )
    assert list(lines) == ["ok.example"]
    assert merge({}, [("a", "vpn", -50)], 100) == {"a": Line("vpn", 100)}, "nothing comes from the future"


def test__merge__has_a_limit_and_the_latest_stay():
    lines = merge({}, [(f"s{i}", "vpn", i) for i in range(MOST + 5)], 10_000)
    assert len(lines) == MOST
    assert "s0" in lines
    assert f"s{MOST + 4}" not in lines


def test__merge__forgets_a_removed_line_after_a_long_time():
    old = {"steam": Line(None, 0)}
    assert merge(old, [], 100) == old
    assert merge(old, [], route_choices._FORGOTTEN + 1) == {}


def test__what_is_kept_can_be_read_back():
    lines = {"рф.example": Line("auto", 1.5), "gone": Line(None, 2)}
    assert route_choices._load(route_choices._dump(lines)) == lines
    for broken in ("", "[]", "{", json.dumps({"a": 1})):
        assert route_choices._load(broken) is None
