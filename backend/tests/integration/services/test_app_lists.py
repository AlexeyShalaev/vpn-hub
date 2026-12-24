"""Lists of ads and fraud for the apps: the switch, the profile and the route."""

from __future__ import annotations

import asyncio
import gzip
import json
from typing import Any

import pytest
from sqlalchemy import select

from tests.factories.orm import make_user, seed
from vpnhub.api.entrypoint import create_app
from vpnhub.infra import blocklists
from vpnhub.infra.blocklists import ADS, FRAUD, Source
from vpnhub.infra.db.orm import models as m
from vpnhub.services.app_lists import AppListService
from vpnhub.services.app_provisioning import AppProvisioner
from vpnhub.services.auth import Identity
from vpnhub.services.client_apps import KIND_APP, AppInfo, ClientAppService

pytestmark = pytest.mark.integration


@pytest.fixture
def hub(settings, tmp_path, monkeypatch) -> Any:
    monkeypatch.setattr(AppProvisioner, "schedule", lambda self, device_id: None)
    monkeypatch.setattr(blocklists, "SOURCES", (
        Source("a", ADS, "https://a.example", "a", 1, 100), Source("f", FRAUD, "https://f.example", "f", 1, 100),
    ))  # fmt: skip
    monkeypatch.setattr(blocklists, "download", lambda url, limit: f"one.{url[8]}.example\ntwo.{url[8]}.example\n")
    settings.providers_file = str(tmp_path / "providers.yaml")
    return settings


async def _get(app: Any, path: str, **headers: str) -> tuple[int, dict[str, str], bytes]:
    sent: list[Any] = []

    async def receive() -> dict[str, Any]:
        return {"type": "http.request", "body": b"", "more_body": False}

    async def send(message: Any) -> None:
        sent.append(message)

    names = [(name.replace("_", "-").encode(), value.encode()) for name, value in headers.items()]
    await app(
        {
            "type": "http", "asgi": {"version": "3.0"}, "http_version": "1.1", "method": "GET", "scheme": "http",
            "path": path, "raw_path": path.encode(), "query_string": b"", "headers": [(b"host", b"testserver"), *names],
            "client": ("203.0.113.5", 1), "server": ("testserver", 80), "root_path": "",
        },
        receive,
        send,
    )  # fmt: skip
    got = {key.decode().lower(): value.decode() for key, value in sent[0]["headers"]}
    return sent[0]["status"], got, b"".join(part.get("body", b"") for part in sent[1:])


async def test__an_app_takes_the_lists_that_its_profile_names(uow, hub, session_maker) -> None:
    async with seed(session_maker) as s:
        member = await make_user(s)
        admin = await make_user(s, admin=True, phone="+79001112244")
    owner = Identity("admin", admin.id, admin.name, admin.phone, "owner")
    apps, lists = ClientAppService(uow, hub), AppListService(uow, hub)
    code = (await apps.create_pairing(Identity("user", member.id, "", "", "member"), user_id=None, name=""))["code"]
    token = (await apps.pair(code, AppInfo("android", "Phone", "1.0.0", "Android 16")))["token"]
    ident = await apps.resolve(token, KIND_APP)

    class Container:
        async def get(self, cls: type) -> Any:
            return {ClientAppService: apps, AppListService: lists}.get(cls) or cls(uow, hub)

    app = create_app()
    app.state.dishka_container = Container()
    bearer = f"Bearer {token}"

    before, _etag = await apps.profile(ident)
    assert before["lists"] == {}
    assert (await _get(app, "/api/v1/client/lists/fraud", authorization=bearer))[0] == 404

    await lists.run_tick()
    after, etag = await apps.profile(ident)
    assert after["revision"] == before["revision"], "a new list must not reconnect the apps"
    offered = after["lists"]["fraud"]
    assert (offered["count"], after["lists"]["ads"]["count"]) == (2, 2)
    status, headers, body = await _get(app, "/api/v1/client/lists/fraud", authorization=bearer)
    assert (status, headers["content-type"], headers["etag"]) == (200, "application/gzip", f'"{offered["digest"]}"')
    assert "content-encoding" not in headers  # or a client would unpack it on the way, and the digest is of these bytes
    assert gzip.decompress(body).decode().splitlines()[1:] == ["one.f.example", "two.f.example"]
    again = await _get(app, "/api/v1/client/lists/fraud", authorization=bearer, if_none_match=headers["etag"])
    assert (again[0], again[2]) == (304, b"")
    for path, how in (("fraud", ""), ("fraud", "Bearer x"), ("meta", bearer), ("..%2Fproviders", bearer)):
        assert (await _get(app, f"/api/v1/client/lists/{path}", authorization=how))[0] in (401, 404)
    assert (await _get(app, "/api/v1/client/lists", authorization=bearer))[0] in (401, 403)

    state = await lists.switch(owner, False)
    assert (state["on"], state["lists"]["ads"]["count"]) == (False, 2)
    off, etag2 = await apps.profile(ident)
    assert (off["lists"], etag2 != etag) == ({}, True)
    assert (await _get(app, "/api/v1/client/lists/fraud", authorization=bearer))[0] == 404
    await lists.switch(owner, True)
    await lists.switch(owner, True)  # nothing has changed: no event
    async with session_maker() as s:
        found = await s.scalars(select(m.AuditEvent).where(m.AuditEvent.type == "hub.app_lists"))
        events = sorted(json.loads(e.meta_json)["on"] for e in found)
    assert events == [False, True]
    assert (await apps.profile(ident))[0]["lists"] == after["lists"]


async def test__off__nothing_is_loaded_and_on_loads_at_once(uow, hub, session_maker, monkeypatch) -> None:
    async with seed(session_maker) as s:
        admin = await make_user(s, admin=True, phone="+79001112244")
    owner = Identity("admin", admin.id, admin.name, admin.phone, "owner")
    lists = AppListService(uow, hub)
    await lists.switch(owner, False)
    await lists.run_tick()
    assert (await lists.current())["lists"] == {}
    await lists.switch(owner, True)
    assert lists._task is not None
    await lists._task
    assert (await lists.current())["lists"]["fraud"]["count"] == 2

    def refuse(_self: object) -> dict[str, str]:
        raise OSError("no space")

    monkeypatch.setattr(blocklists.BlocklistStore, "refresh", refuse)
    await asyncio.gather(lists.run_tick(), lists.run_tick())
    assert (await lists.current())["lists"]["fraud"]["count"] == 2
