"""The proxy for Telegram: who gets a link, what takes it away, and that the VPN never sees it."""

from __future__ import annotations

import asyncio
import time
import tomllib
from urllib.parse import parse_qs, urlparse

import pytest
import pytest_asyncio
from sqlalchemy import select

import vpnhub.services.telegram_proxy as mod
from tests.factories.orm import add_member, make_group, make_pool, make_server, make_server_protocol, make_user, seed
from vpnhub.core.errors import BadRequest, DomainError, NotFound
from vpnhub.infra import keyring
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning import errors
from vpnhub.infra.provisioning.ssh import SshError
from vpnhub.infra.provisioning.telegram_proxy import PORTS, VERSION, Status
from vpnhub.infra.security import decrypt_secret
from vpnhub.services.admin import AdminService
from vpnhub.services.backups import BackupService
from vpnhub.services.groups import GroupService
from vpnhub.services.me import MeService
from vpnhub.services.pools import PoolService
from vpnhub.services.server_address import ServerAddressService
from vpnhub.services.servers import ServerService
from vpnhub.services.telegram_proxy import TelegramProxyService

pytestmark = pytest.mark.integration


class Node:
    """The machine: what is written on it and what it says."""

    def __init__(self) -> None:
        self.up = True  # SSH answers
        self.fail: str | None = None  # the installation breaks with this code
        self.text = ""  # the settings
        self.port: int | None = None
        self.usage: dict[str, tuple[int, int]] = {}
        self.telegram_ok = True
        self.logins = 0
        self.removed = 0
        self.gate = asyncio.Event()  # an installation waits here
        self.gate.set()

    @property
    def secrets(self) -> set[str]:
        users = tomllib.loads(self.text)["access"]["users"] if self.text else {}
        return {secret for name, secret in users.items() if name != "idle"}


@pytest.fixture
def node(monkeypatch) -> Node:
    node = Node()

    class Ssh:
        def __init__(self, creds, *, connect_timeout=20.0):
            self.creds = creds

        async def __aenter__(self):
            node.logins += 1
            if not node.up:
                raise SshError("no answer")
            return self

        async def __aexit__(self, *exc):
            return False

    async def prepare(ssh, port, taken, site, step):
        await step("server")
        await node.gate.wait()
        if node.fail:
            raise errors.make(node.fail)
        await step("image")
        return port or next(p for p in PORTS if p not in taken)

    async def start(ssh, port):
        node.port, node.text = port, ""

    async def apply(ssh, text):
        if node.port is None:
            raise errors.make("container_missing")
        node.text = text
        return Status(True, True, node.telegram_ok, VERSION, dict(node.usage))

    async def remove(ssh):
        node.port, node.text = None, ""
        node.removed += 1

    async def probe(host, port, timeout):
        return ProbeResult(True, 1, "")

    monkeypatch.setattr(mod, "SshClient", Ssh)
    monkeypatch.setattr(mod, "probe_tcp", probe)
    for name, fake in (("prepare", prepare), ("start", start), ("apply", apply), ("remove", remove)):
        monkeypatch.setattr(mod.node, name, fake)
    monkeypatch.setattr(mod.node, "wait_telegram", apply)
    return node


class Home:
    """An owner with a server, and a friend who reaches it through a pool."""

    owner: str
    friend: str
    stranger: str
    server: str
    group: str
    pool: str
    member: str
    node: Node


@pytest_asyncio.fixture
async def home(session_maker, node) -> Home:
    home = Home()
    home.node = node
    async with seed(session_maker) as s:
        owner = await make_user(s, name="Owner")
        friend = await make_user(s, phone="+79000000001", name="Friend")
        stranger = await make_user(s, phone="+79000000002", name="Stranger")
        server = await make_server(s, owner_id=owner.id, status="online", installed_vpns=("amnezia",))
        pool = await make_pool(s, owner_id=owner.id, server_ids=[server.id])
        group = await make_group(s, owner_id=owner.id)
        s.add(m.GroupPoolAccess(group_id=group.id, pool_id=pool.id))
        member = await add_member(s, group_id=group.id, user_id=friend.id)
        home.owner, home.friend, home.stranger = owner.id, friend.id, stranger.id
        home.server, home.group, home.pool, home.member = server.id, group.id, pool.id, member.id
    return home


@pytest.fixture
def telegram(uow, settings, node) -> TelegramProxyService:
    return TelegramProxyService(uow, settings)


async def done() -> None:
    while mod._tasks:
        await asyncio.gather(*mod._tasks)


async def install(telegram, home, port=None, site=None) -> dict:
    home.node.gate.clear()  # SQLite has one connection: the answer to the owner must not mix with the work
    await telegram.install(home.owner, home.server, port, site, confirmed=True)
    home.node.gate.set()
    await done()
    return await telegram.get(home.owner, home.server)


def secret(link: dict) -> str:
    return parse_qs(urlparse(link["tg"]).query)["secret"][0][2:34]


# ---------------------------------------------------------------- install ---


async def test__install__only_with_consent(telegram, home, node) -> None:
    with pytest.raises(BadRequest, match="риск"):
        await telegram.install(home.owner, home.server, None, None, confirmed=False)
    assert node.logins == 0
    assert (await telegram.get(home.owner, home.server))["state"] == "absent"


async def test__install__shows_its_steps_and_ends_with_a_working_proxy(telegram, home, node) -> None:
    node.gate.clear()
    view = await telegram.install(home.owner, home.server, None, None, confirmed=True)
    assert (view["state"], view["step"]) == ("installing", "server")
    with pytest.raises(BadRequest, match="устанавливается"):
        await telegram.install(home.owner, home.server, None, None, confirmed=True)
    node.gate.set()
    await done()
    view = await telegram.get(home.owner, home.server)
    assert (view["state"], view["port"], view["running"], view["pending"]) == ("installed", 443, True, False)
    assert (view["telegramOk"], view["portOk"], view["updateAvailable"]) == (True, True, False)
    assert [(p["name"], p["link"]) for p in view["people"]] == [("Friend", False), ("Owner", False)]
    assert node.secrets == set()


async def test__install__the_port_of_a_vpn_is_left_alone(telegram, home, session_maker) -> None:
    async with seed(session_maker) as s:
        await make_server_protocol(
            s, server_id=home.server, proto="xray", port="443", state="installed", installed=True
        )
    view = await telegram.get(home.owner, home.server)
    assert (view["suggestedPort"], view["takenPorts"][0]["port"]) == (2053, 443)
    with pytest.raises(BadRequest, match="443"):
        await telegram.install(home.owner, home.server, 443, None, confirmed=True)
    assert (await install(telegram, home))["port"] == 2053


async def test__vpn_on_the_port_of_the_proxy_is_refused(telegram, home, uow, settings) -> None:
    await install(telegram, home)
    with pytest.raises(BadRequest, match="443"):
        await ServerService(uow, settings).vpn_op(home.owner, home.server, "amnezia", "install", ["xray"])
    server = await ServerService(uow, settings).get(home.owner, home.server)
    assert not any(p["state"] == "installing" for p in server["protocols"])


@pytest.mark.parametrize("site", ["203.0.113.1", "localhost", 'a.example"; rm -rf /', "x" * 99 + ".example"])
async def test__install__a_bad_site_is_refused(telegram, home, site) -> None:
    with pytest.raises(BadRequest):
        await telegram.install(home.owner, home.server, None, site, confirmed=True)


async def test__install__a_failure_is_told_and_can_be_repeated(telegram, home, node) -> None:
    node.fail = "telegram_site"
    view = await install(telegram, home)
    assert (view["state"], view["errorCode"], view["running"]) == ("error", "telegram_site", False)
    assert await telegram.mine(home.friend) == []
    await telegram.refresh(home.server)  # a sync does not touch what never worked
    assert (await telegram.get(home.owner, home.server))["state"] == "error"
    node.fail = None
    assert (await install(telegram, home))["state"] == "installed"


async def test__update__a_failure_leaves_the_old_proxy_working(telegram, home, node) -> None:
    await install(telegram, home)
    link = await telegram.connect(home.friend, home.server)
    node.fail = "docker_failed"
    view = await install(telegram, home, 2096, "other.example")
    assert (view["state"], view["port"], view["site"]) == ("error", 443, "www.bing.com")
    assert (await telegram.mine(home.friend))[0] | {"working": True, "link": "current"} == (
        await telegram.mine(home.friend)
    )[0]
    assert (await telegram.connect(home.friend, home.server))["tg"] == link["tg"]


async def test__a_restart_of_the_hub_leaves_no_eternal_installation(telegram, home, node, uow) -> None:
    await install(telegram, home)
    async with uow.transaction() as tx:
        (await tx.session.get(m.TelegramProxy, home.server)).state = "installing"
    node.up = False
    await telegram.refresh(home.server)
    assert (await telegram.get(home.owner, home.server))["errorCode"] == "telegram_interrupted"
    node.up = True
    await telegram.refresh(home.server)
    assert (await telegram.get(home.owner, home.server))["state"] == "installed"


async def test__other_owners_and_locked_servers(telegram, home, uow, node) -> None:
    for call in (telegram.get, telegram.remove):
        with pytest.raises(NotFound):
            await call(home.stranger, home.server)
    async with uow.transaction() as tx:
        (await tx.servers.get(home.server)).protection_mode = "locked"
    with pytest.raises(DomainError):
        await telegram.install(home.owner, home.server, None, None, confirmed=True)
    assert node.logins == 0


# ----------------------------------------------------------------- people ---


async def test__connect__each_person_has_their_own_secret(telegram, home, node) -> None:
    await install(telegram, home)
    assert [x["link"] for x in await telegram.mine(home.friend)] == ["none"]
    friend = await telegram.connect(home.friend, home.server)
    owner = await telegram.connect(home.owner, home.server)
    assert friend["ready"] and owner["ready"]
    assert node.secrets == {secret(friend), secret(owner)}
    assert len(node.secrets) == 2
    assert await telegram.connect(home.friend, home.server) == friend  # the same link the second time
    assert "server=203.0.113.10&port=443" in friend["web"]
    mine = await telegram.mine(home.friend)
    assert mine[0]["link"] == "current"
    assert secret(friend) not in str(mine) + str(await telegram.get(home.owner, home.server))


async def test__connect__a_stranger_gets_nothing(telegram, home) -> None:
    await install(telegram, home)
    assert await telegram.mine(home.stranger) == []
    with pytest.raises(NotFound):
        await telegram.connect(home.stranger, home.server)


async def test__connect__a_silent_server_gets_the_link_with_the_next_sync(telegram, home, node) -> None:
    await install(telegram, home)
    node.up = False
    link = await telegram.connect(home.friend, home.server)
    assert not link["ready"]
    assert (await telegram.get(home.owner, home.server))["pending"]
    node.up = True
    await telegram.refresh(home.server)
    assert node.secrets == {secret(link)}
    assert (await telegram.connect(home.friend, home.server))["ready"]


async def test__renew__the_old_secret_is_gone_and_the_person_sees_it(telegram, home, node) -> None:
    await install(telegram, home)
    owner, old = [await telegram.connect(who, home.server) for who in (home.owner, home.friend)]
    view = await telegram.renew(home.owner, home.server, home.friend)
    assert secret(old) not in node.secrets
    assert secret(owner) in node.secrets
    assert next(p for p in view["people"] if p["name"] == "Friend")["outdated"]
    assert (await telegram.mine(home.friend))[0]["link"] == "outdated"
    new = await telegram.connect(home.friend, home.server)
    assert node.secrets == {secret(owner), secret(new)}
    with pytest.raises(NotFound):
        await telegram.renew(home.owner, home.server, home.stranger)


async def test__last_use__only_when_something_went_through(telegram, home, node, uow) -> None:
    await install(telegram, home)
    await telegram.connect(home.friend, home.server)

    async def seen() -> float | None:
        await telegram.refresh(home.server)
        people = (await telegram.get(home.owner, home.server))["people"]
        return next(p for p in people if p["name"] == "Friend")["lastSeenAt"]

    async with uow.query() as tx:
        lid = (await tx.session.scalars(select(m.TelegramLink))).one().id
    assert await seen() is None
    node.usage = {lid: (0, 700)}
    first = await seen()
    assert first and time.time() - first < 5
    assert await seen() == first  # the counter stands still
    node.usage = {lid: (0, 0)}  # the program was restarted
    assert await seen() == first
    node.usage = {lid: (1, 0)}
    assert await seen() > first


# ----------------------------------------------------------------- revoke ---


async def _leave_group(home, uow, settings) -> list:
    return (await GroupService(uow, settings).remove_member(home.owner, home.group, home.member))["revokeFailed"]


async def _close_pool(home, uow, settings) -> list:
    return (await PoolService(uow, settings).update(home.owner, home.pool, "Pool", []))["revokeFailed"]


async def _block(home, uow, settings) -> list:
    admin = AdminService(uow, settings, BackupService(uow, settings))
    await admin.update_user(home.friend, "Friend", "+79000000001", "blocked", None)
    return []


async def _delete(home, uow, settings) -> list:
    await AdminService(uow, settings, BackupService(uow, settings)).delete_user(home.friend)
    return []


@pytest.mark.parametrize("lose", [_leave_group, _close_pool, _block, _delete])
async def test__lost_access__revokes_at_once_and_only_this_person(telegram, home, node, uow, settings, lose) -> None:
    await install(telegram, home)
    owner = await telegram.connect(home.owner, home.server)
    await telegram.connect(home.friend, home.server)
    assert await lose(home, uow, settings) == []
    assert node.secrets == {secret(owner)}
    async with uow.query() as tx:
        assert [link.user_id for link in await tx.session.scalars(select(m.TelegramLink))] == [home.owner]


@pytest.mark.parametrize("lose", [_leave_group, _block])
async def test__lost_access__a_silent_server_is_told_later(telegram, home, node, uow, settings, lose) -> None:
    await install(telegram, home)
    await telegram.connect(home.friend, home.server)
    node.up = False
    failed = await lose(home, uow, settings)
    if lose is _leave_group:
        assert [(x["proto"], x["configs"], x["reason"]) for x in failed] == [("Telegram", 1, "later")]
    assert (await telegram.get(home.owner, home.server))["pending"]
    node.up = True
    await telegram.refresh(home.server)
    assert node.secrets == set()
    assert not (await telegram.get(home.owner, home.server))["pending"]


async def test__sync__catches_access_that_narrowed_some_other_way(telegram, home, node, uow) -> None:
    await install(telegram, home)
    await telegram.connect(home.friend, home.server)
    async with uow.transaction() as tx:
        await tx.session.delete(await tx.session.get(m.GroupMember, home.member))
    await telegram.refresh(home.server)
    assert node.secrets == set()


# ------------------------------------------------------- apart from the VPN ---


async def test__the_vpn_does_not_see_it(telegram, home, uow, settings) -> None:
    before = await MeService(uow, settings).available(home.friend)
    server = await ServerService(uow, settings).get(home.owner, home.server)
    await install(telegram, home)
    await telegram.connect(home.friend, home.server)
    assert await MeService(uow, settings).available(home.friend) == before
    after = await ServerService(uow, settings).get(home.owner, home.server)
    assert (after["vpns"], after["protocols"]) == (server["vpns"], server["protocols"])
    async with uow.query() as tx:
        assert not (await tx.session.scalars(select(m.Device))).all()
        assert not (await tx.session.scalars(select(m.DeviceConfig))).all()


# ----------------------------------------------------- the life of a server ---


async def test__remove__nothing_is_left(telegram, home, node, uow) -> None:
    await install(telegram, home)
    await telegram.connect(home.friend, home.server)
    node.up = False
    with pytest.raises(BadRequest, match="не подтвердил"):
        await telegram.remove(home.owner, home.server)
    assert (await telegram.get(home.owner, home.server))["state"] == "installed"
    node.up = True
    assert (await telegram.remove(home.owner, home.server))["state"] == "absent"
    assert node.removed == 1
    async with uow.query() as tx:
        assert not (await tx.session.scalars(select(m.TelegramLink))).all()
        assert not (await tx.session.scalars(select(m.TelegramProxy))).all()
        notes = [(e.type, e.meta_json) for e in await tx.audit.all()]
    assert [kind for kind, _ in notes] == ["telegram.install", "telegram.link", "telegram.remove"]
    assert not any("secret" in meta for _, meta in notes)


async def test__delete_server__takes_the_proxy_along(telegram, home, node, uow, settings, monkeypatch) -> None:
    await install(telegram, home)

    async def remove_vendor(self, server, vendor):
        return None

    monkeypatch.setattr("vpnhub.services.provisioning.ProvisioningService.remove_vendor", remove_vendor)
    await ServerService(uow, settings).delete(home.owner, home.server)
    assert node.removed == 1


async def test__another_address__the_link_is_the_same_secret_at_the_new_place(
    telegram, home, node, uow, settings
) -> None:
    await install(telegram, home)
    old = await telegram.connect(home.friend, home.server)
    await ServerService(uow, settings).update(home.owner, home.server, {"ip": "203.0.113.99"})
    assert (await telegram.mine(home.friend))[0]["link"] == "outdated"
    assert (await ServerAddressService(uow, settings).info(home.owner, home.server))["telegram"] == ["Friend"]
    new = await telegram.connect(home.friend, home.server)
    assert "server=203.0.113.99" in new["tg"]
    assert secret(new) == secret(old)
    assert (await ServerAddressService(uow, settings).info(home.owner, home.server))["telegram"] == []


async def test__migrate__installs_it_on_the_new_machine_with_the_same_links(
    telegram, home, node, uow, settings
) -> None:
    await install(telegram, home, 2096)
    link = await telegram.connect(home.friend, home.server)
    node.port, node.text = None, ""  # an empty machine
    await ServerService(uow, settings).migrate(home.owner, home.server, {"ip": "203.0.113.99"})
    await done()
    assert (node.port, node.secrets) == (2096, {secret(link)})


async def test__container_removed_by_hand__is_told(telegram, home, node) -> None:
    await install(telegram, home)
    node.port = None
    await telegram.refresh(home.server)
    view = await telegram.get(home.owner, home.server)
    assert (view["state"], view["errorCode"], view["running"]) == ("error", "container_missing", False)
    with pytest.raises(BadRequest):
        await telegram.connect(home.friend, home.server)


async def test__another_master_key__keeps_the_links(telegram, home, node, uow, settings) -> None:
    await install(telegram, home)
    link = await telegram.connect(home.friend, home.server)
    old = settings.secret_key
    await keyring.apply_master(uow, settings, "another-master-key", source="setup", persist=True)
    async with uow.query() as tx:
        row = (await tx.session.scalars(select(m.TelegramLink))).one()
    assert decrypt_secret(old, row.secret_encrypted) == ""
    assert (await telegram.connect(home.friend, home.server))["tg"] == link["tg"]
