"""The announcement of the administrator: who sees it and for how long."""

from __future__ import annotations

import time

import pytest
from sqlalchemy import select

from tests.factories.orm import make_user, seed
from vpnhub.core.errors import BadRequest
from vpnhub.infra.db.orm import models as m
from vpnhub.services import app_notice
from vpnhub.services.app_notice import LONGEST, TEXT, NoticeService
from vpnhub.services.app_provisioning import AppProvisioner
from vpnhub.services.auth import Identity
from vpnhub.services.client_apps import KIND_APP, AppInfo, ClientAppService

pytestmark = pytest.mark.integration


async def test__the_apps_show_it_until_its_time_is_over(uow, settings, session_maker, monkeypatch):
    monkeypatch.setattr(AppProvisioner, "schedule", lambda self, device_id: None)
    async with seed(session_maker) as s:
        admin, member = await make_user(s, admin=True), await make_user(s, phone="+79001112244")
    ident = Identity("admin", admin.id, admin.name, admin.phone, "owner")
    apps, svc = ClientAppService(uow, settings), NoticeService(uow, settings)
    code = (await apps.create_pairing(ident, user_id=member.id, name="phone"))["code"]
    app = await apps.resolve((await apps.pair(code, AppInfo("android")))["token"], KIND_APP)
    before, etag = await apps.profile(app)
    assert before["notice"] is None

    first = (await svc.say(ident, "  Сегодня ночью серверы обновятся \n", 2))["notice"]
    now, changed = await apps.profile(app)
    assert now["notice"] == first == (await svc.current())["notice"]
    assert first["text"] == "Сегодня ночью серверы обновятся"
    assert first["until"] - first["at"] == 2 * 3600
    assert changed != etag and now["revision"] == before["revision"]  # nobody connects again because of a text

    second = (await svc.say(ident, "Готово", LONGEST))["notice"]
    assert second["id"] != first["id"]  # who has closed the first one sees this one
    await svc.take_back(ident)
    assert (await apps.profile(app))[0]["notice"] is None
    await svc.take_back(ident)  # nothing is there, so no event

    await svc.say(ident, "Ещё раз", 1)
    monkeypatch.setattr(app_notice.time, "time", lambda real=time.time: real() + 3601)
    assert (await svc.current())["notice"] is None
    async with session_maker() as s:
        events = (await s.scalars(select(m.AuditEvent).where(m.AuditEvent.type == "hub.app_notice"))).all()
    assert len(events) == 4


@pytest.mark.parametrize(("text", "hours"), [("", 1), (" \n", 1), ("a" * (TEXT + 1), 1), ("a", 0), ("a", LONGEST + 1)])
async def test__what_nobody_could_read_is_refused(uow, settings, text, hours):
    with pytest.raises(BadRequest):
        await NoticeService(uow, settings).say(Identity("admin", "1", "", "", "owner"), text, hours)
