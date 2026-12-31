"""A hub on the computer of its owner: the app lets the person in with a signed link, see app/core/athome."""

from __future__ import annotations

import hmac
import time

import pytest

from tests.factories.orm import make_user, seed
from vpnhub.core.errors import BadRequest, Unauthorized
from vpnhub.services.auth import AuthService
from vpnhub.services.devices import DeviceService

pytestmark = pytest.mark.integration

KEY = "key-of-the-app"


def link(until: float, nonce: str = "one", to: str = "/", key: str = KEY) -> dict:
    words = f"{int(until)}\n{nonce}\n{to}".encode()
    sign = hmac.new(key.encode(), words, "sha256").hexdigest()
    return {"until": int(until), "nonce": nonce, "to": to, "sign": sign, "name": "Owner"}


@pytest.fixture
def auth(uow, settings) -> AuthService:
    settings.on_computer, settings.entry_key = True, KEY
    return AuthService(uow, settings)


async def test__enter__first_time__makes_the_owner(auth, uow):
    ident = await auth.resolve(await auth.enter(**link(time.time() + 60)))
    assert (ident.kind, ident.name, ident.phone) == ("admin", "Owner", "")
    again = await auth.resolve(await auth.enter(**link(time.time() + 60, "two")))
    assert again.id == ident.id
    assert (await DeviceService(uow, auth.settings).limit_info(ident.id))["limit"] == 50


async def test__enter__hub_that_came_from_a_server__takes_its_first_admin(auth, session_maker):
    async with seed(session_maker) as s:
        await make_user(s, phone="+79001112233")
        admin = await make_user(s, phone="+79001112244", admin=True)
    assert (await auth.resolve(await auth.enter(**link(time.time() + 60)))).id == admin.id


async def test__enter__link_works_once(auth):
    await auth.enter(**link(time.time() + 60))
    with pytest.raises(Unauthorized):
        await auth.enter(**link(time.time() + 60))


@pytest.mark.parametrize(
    "wrong",
    [
        link(time.time() - 1),
        link(time.time() + 3600),
        link(time.time() + 60, key="another"),
        link(time.time() + 60) | {"to": "/system"},
        link(time.time() + 60) | {"sign": "ы"},
    ],
    ids=["old", "for too long", "of somebody else", "to another page", "not a signature"],
)
async def test__enter__wrong_link__is_refused(auth, wrong):
    with pytest.raises(Unauthorized):
        await auth.enter(**wrong)


async def test__enter__usual_hub__has_no_such_way(uow, settings):
    with pytest.raises(Unauthorized):
        await AuthService(uow, settings).enter(**link(time.time() + 60, key=""))


async def test__setup__nobody_else_can_become_the_owner(auth):
    """Between the start and the first link another program of this computer could come first."""
    assert await auth.setup_needed() is False
    with pytest.raises(BadRequest):
        await auth.create_first_admin("Stranger", "+79001112233", "Passw0rd!", "Passw0rd!")
