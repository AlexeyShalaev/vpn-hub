"""Spare addresses of the hub: what the administrator may save, and what the apps get."""

from __future__ import annotations

import json
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from typing import Any

import pytest
from sqlalchemy import select

from tests.factories.orm import make_user, seed
from vpnhub.core.errors import BadRequest
from vpnhub.infra import hub_probe
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.hub_probe import hub_id, who_answers
from vpnhub.services import hub_addresses
from vpnhub.services.app_provisioning import AppProvisioner
from vpnhub.services.auth import Identity
from vpnhub.services.client_apps import KIND_APP, AppInfo, ClientAppService
from vpnhub.services.hub_addresses import MOST, HubAddressService, clean

pytestmark = pytest.mark.integration
MAIN, SPARE = "https://hub.example.com", "https://spare.example.org"


@pytest.mark.parametrize(
    ("raw", "stored"),
    [
        (" Hub.Example.com/ ", MAIN),
        ("https://hub.example.com:443", MAIN),
        ("https://hub.example.com:8443/vpn/?x=1", "https://hub.example.com:8443/vpn"),
        ("хаб.рф", "https://xn--80ac2d.xn--p1ai"),
        ("https://[2001:db8::1]/", "https://[2001:db8::1]"),
    ],
)
def test__clean__accepts_what_people_paste(raw, stored):
    assert clean(raw) == stored


@pytest.mark.parametrize(
    "raw",
    [
        "",
        "http://hub.example.com",
        "https://a:b@hub.example.com",
        "localhost:8000",
        "https://",
        "https://a:x",
        "ftp://a.b",
    ],
)
def test__clean__rejects(raw):
    with pytest.raises(BadRequest):
        clean(raw)


@pytest.fixture
async def world(uow, settings, session_maker, monkeypatch) -> Any:
    monkeypatch.setattr(AppProvisioner, "schedule", lambda self, device_id: None)
    monkeypatch.setattr(hub_addresses, "who_answers", lambda url, own: "other" if "stranger" in url else "ok")
    settings.base_url = MAIN
    async with seed(session_maker) as s:
        admin = await make_user(s, admin=True)
    return HubAddressService(uow, settings), Identity("admin", admin.id, admin.name, admin.phone, "owner")


async def _profile(uow, settings, ident) -> dict[str, Any]:
    apps = ClientAppService(uow, settings)
    code = (await apps.create_pairing(ident, user_id=None, name="phone"))["code"]
    token = (await apps.pair(code, AppInfo("android")))["token"]
    return (await apps.profile(await apps.resolve(token, KIND_APP)))[0]


async def test__the_apps_get_the_main_address_first(uow, settings, session_maker, world):
    svc, ident = world
    assert (await _profile(uow, settings, ident))["addresses"] == []

    assert await svc.replace(ident, [SPARE + "/", MAIN, "", SPARE]) == {"main": MAIN, "items": [SPARE], "max": MOST}
    assert (await _profile(uow, settings, ident))["addresses"] == [MAIN, SPARE]

    settings.base_url = SPARE  # the hub has moved
    assert (await _profile(uow, settings, ident))["addresses"] == [SPARE]
    await svc.replace(ident, [MAIN])
    assert (await _profile(uow, settings, ident))["addresses"] == [SPARE, MAIN]

    settings.base_url = "http://localhost:8000"  # not an address for anybody else: the apps stay where they are
    assert (await _profile(uow, settings, ident))["addresses"] == []
    assert await svc.replace(ident, []) == {"main": None, "items": [], "max": MOST}
    async with session_maker() as s:
        events = (await s.scalars(select(m.AuditEvent).where(m.AuditEvent.type == "hub.addresses"))).all()
    assert len(events) == 3


async def test__a_stranger_never_gets_into_the_list(settings, world):
    svc, ident = world
    with pytest.raises(BadRequest):
        await svc.replace(ident, ["https://stranger.example.net"])
    with pytest.raises(BadRequest):
        await svc.replace(ident, [f"https://{n}.example.org" for n in range(MOST + 1)])
    settings.base_url = "https://stranger.example.com"  # and the main one is a mistake
    with pytest.raises(BadRequest):
        await svc.replace(ident, [SPARE])
    settings.base_url = "http://localhost:8000"
    with pytest.raises(BadRequest):
        await svc.replace(ident, [SPARE])
    assert (await svc.current())["items"] == []


def test__who_answers(settings, monkeypatch):
    own, pages = hub_id(settings), {}

    class Site(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            code, body = pages[self.path.removesuffix("/api/v1/client/info")]
            self.send_response(code)
            if code == 302:
                self.send_header("Location", body)
            self.end_headers()
            self.wfile.write(body.encode())

        def log_message(self, *_: Any) -> None: ...

    site = HTTPServer(("127.0.0.1", 0), Site)
    threading.Thread(target=site.serve_forever, daemon=True).start()
    here = f"http://127.0.0.1:{site.server_port}"
    pages |= {
        "/this": (200, json.dumps({"app": "vpn-hub", "hub": own})),
        "/another": (200, json.dumps({"app": "vpn-hub", "hub": "0" * 32})),
        "/old": (200, json.dumps({"app": "vpn-hub"})),
        "/list": (200, "[]"),
        "/page": (200, "<html>"),
        "/none": (404, "{}"),
        "/moved": (302, f"{here}/this/api/v1/client/info"),
    }
    monkeypatch.setattr(hub_probe, "_TIMEOUT", 2)
    try:
        assert {path: who_answers(here + path, own) for path in pages} == dict.fromkeys(pages, "other") | {
            "/this": "ok"
        }
    finally:
        site.shutdown()
        site.server_close()
    assert who_answers(here, own) == "silent"


def test__the_id_tells_hubs_apart_and_does_not_show_the_key(settings):
    first = hub_id(settings)
    assert settings.secret_key not in first
    settings.secret_key = "another"
    assert len(first) == 32 and hub_id(settings) != first
