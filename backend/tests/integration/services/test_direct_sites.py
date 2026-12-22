"""Shared list of sites that go past the VPN."""

from __future__ import annotations

import pytest
from sqlalchemy import select

from tests.factories.orm import make_user, seed
from vpnhub.core.errors import BadRequest
from vpnhub.infra.db.orm import models as m
from vpnhub.services.auth import Identity
from vpnhub.services.direct_sites import MAX_SITES, DirectSiteService, normalize

pytestmark = pytest.mark.integration


@pytest.mark.parametrize(
    ("raw", "stored"),
    [
        ("bank.ru", "bank.ru"),
        (" HTTPS://Online.Bank.RU/login?x=1 ", "online.bank.ru"),
        ("*.bank.ru", "bank.ru"),
        ("bank.ru:8443", "bank.ru"),
        ("госуслуги.рф", "xn--c1aapkosapc.xn--p1ai"),
        ("рф", "xn--p1ai"),
        ("203.0.113.7", "203.0.113.7/32"),
        ("203.0.113.7/24", "203.0.113.0/24"),
        ("2001:db8::1", "2001:db8::1/128"),
    ],
)
def test__normalize__accepts_what_people_paste(raw, stored):
    assert normalize(raw) == stored


@pytest.mark.parametrize(
    "raw", ["ru", "bank ru", "0.0.0.0/0", "::/0", "a,DIRECT", "bank.ru,x", "-a.ru", "1.2.3", "http://"]
)
def test__normalize__rejects(raw):
    with pytest.raises(BadRequest):
        normalize(raw)


async def test__replace__keeps_order_drops_duplicates_and_writes_audit(uow, settings, session_maker):
    async with seed(session_maker) as s:
        admin = await make_user(s, admin=True)
    ident = Identity("admin", admin.id, admin.name, admin.phone, "owner")
    svc = DirectSiteService(uow, settings)
    await svc.replace(ident, ["b.ru", "a.ru", "", "https://b.ru/"])
    assert (await svc.current())["items"] == ["b.ru", "a.ru"]
    await svc.replace(ident, ["a.ru", "c.ru"])
    assert (await svc.current())["items"] == ["a.ru", "c.ru"]
    await svc.replace(ident, ["a.ru", "c.ru"])  # nothing changed: no event
    async with session_maker() as s:
        events = (await s.scalars(select(m.AuditEvent).order_by(m.AuditEvent.at))).all()
    assert [e.type for e in events] == ["hub.direct_sites"] * 2
    assert '"added": ["c.ru"]' in events[1].meta_json


async def test__replace__too_many__nothing_saved(uow, settings, session_maker):
    async with seed(session_maker) as s:
        admin = await make_user(s, admin=True)
    ident = Identity("admin", admin.id, admin.name, admin.phone, "owner")
    svc = DirectSiteService(uow, settings)
    with pytest.raises(BadRequest):
        await svc.replace(ident, [f"s{i}.ru" for i in range(MAX_SITES + 1)])
    assert (await svc.current())["items"] == []
