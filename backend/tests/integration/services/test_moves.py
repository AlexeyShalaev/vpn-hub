"""The hub moves to the computer of its administrator, and copies of it go there every day."""

from __future__ import annotations

import asyncio
from types import SimpleNamespace

import pytest
from fastapi import Request
from sqlalchemy import select

from tests.factories.orm import make_device, make_server, make_server_protocol, make_user, seed
from vpnhub.api.deps import still_here
from vpnhub.core.errors import BadRequest, DomainError, Forbidden
from vpnhub.infra.db.orm import models as m
from vpnhub.services.auth import Identity
from vpnhub.services.moves import MoveService, manage_view
from vpnhub.services.protection import guarded_creds

pytestmark = pytest.mark.integration

PASSWORD = "Passw0rd!"


class Backups:
    """The files themselves are in test_backup_restore.py: they need PostgreSQL."""

    fails = False
    restored: bytes | None = None

    async def pack(self, *, automatic: bool = False) -> bytes:
        if self.fails:
            raise BadRequest(key="backup.encryption_key_not_set")
        return b"a copy every day" if automatic else b"a copy"

    async def restore_own(self, data: bytes, away: dict | None = None) -> None:
        assert away is not None
        self.restored = data


@pytest.fixture
def backups() -> Backups:
    return Backups()


@pytest.fixture
def moves(uow, settings, backups) -> MoveService:
    return MoveService(uow, settings, backups)


@pytest.fixture
async def home(session_maker) -> SimpleNamespace:
    """The administrator with two devices, and a relative."""
    async with seed(session_maker) as s:
        admin = await make_user(s, phone="+79001112233", admin=True)
        other = await make_user(s, phone="+79001112244")
        server = await make_server(s, owner_id=admin.id)
        return SimpleNamespace(
            admin=admin.id,
            other=other.id,
            server=server.id,
            computer=(await make_device(s, user_id=admin.id, name="Computer")).id,
            phone=(await make_device(s, user_id=admin.id, name="Phone")).id,
            theirs=(await make_device(s, user_id=other.id, name="Theirs")).id,
        )


async def view(uow, device: str) -> dict | None:
    async with uow.query() as tx:
        return await manage_view(tx, await tx.devices.get(device))


# ---- copies ----


async def test_copies_need_the_password_once(moves, home, uow):
    with pytest.raises(Forbidden):
        await moves.copy_for(home.computer, home.admin)
    with pytest.raises(BadRequest, match="Неверный пароль"):
        await moves.allow_copies(home.computer, home.admin, "wrong")

    await moves.allow_copies(home.computer, home.admin, PASSWORD)

    assert await moves.takers() == [{"id": home.computer, "name": "Computer", "at": None}]
    assert await moves.copy_for(home.computer, home.admin) == b"a copy every day"
    assert (await moves.takers())[0]["at"]
    assert (await view(uow, home.computer))["copies"] and not (await view(uow, home.phone))["copies"]
    with pytest.raises(Forbidden):  # the other device of the same person has not been allowed
        await moves.copy_for(home.phone, home.admin)

    await moves.forbid_copies(home.computer)

    with pytest.raises(Forbidden):
        await moves.copy_for(home.computer, home.admin)


async def test_only_an_administrator_takes_copies_and_moves_the_hub(moves, home, uow):
    with pytest.raises(Forbidden):
        await moves.allow_copies(home.theirs, home.other, PASSWORD)
    with pytest.raises(Forbidden):
        await moves.leave(home.theirs, home.other, PASSWORD, "Computer")
    assert await view(uow, home.theirs) is None


async def test_one_who_is_no_administrator_any_more_gets_no_copies(moves, home, uow):
    await moves.allow_copies(home.computer, home.admin, PASSWORD)
    async with uow.transaction() as tx:
        await tx.session.delete(await tx.admins.get(home.admin))
    with pytest.raises(Forbidden):
        await moves.copy_for(home.computer, home.admin)


async def test_a_deleted_device_leaves_the_list(moves, home, uow):
    await moves.allow_copies(home.phone, home.admin, PASSWORD)
    async with uow.transaction() as tx:
        await tx.session.delete(await tx.devices.get(home.phone))
    assert await moves.takers() == []


# ---- the move ----


async def test_a_hub_that_has_left_rests(moves, home, uow, settings):
    worked = []

    async def job() -> str:
        worked.append(1)
        return "done"

    tick = moves.while_here(job)
    assert await tick() == "done"
    async with uow.query() as tx:
        creds = guarded_creds(uow, await tx.servers.get(home.server), settings.secret_key)
    await creds.authorize()

    assert await moves.leave(home.computer, home.admin, PASSWORD, "My computer") == b"a copy"

    assert await tick() is None and worked == [1]
    with pytest.raises(DomainError, match="My computer"):  # also a job that began before
        await creds.authorize()
    assert (await moves.about())["to"] == "My computer"
    assert (await view(uow, home.phone))["moved"]["to"] == "My computer"
    with pytest.raises(BadRequest, match="уже переехал"):
        await moves.leave(home.phone, home.admin, PASSWORD, "Another one")
    with pytest.raises(Forbidden):  # only the device that has taken it says that the move has failed
        await moves.stay(home.phone)

    await moves.stay(home.computer)

    assert await tick() == "done"
    await creds.authorize()
    await moves.stay(home.computer)  # nothing to do


async def test_the_panel_brings_it_back(moves, home, uow):
    await moves.leave(home.computer, home.admin, PASSWORD, "Computer")
    await moves.back_here(Identity("admin", home.admin, "Admin", "", "owner"))
    assert await moves.about() is None
    async with uow.query() as tx:
        types = (await tx.session.scalars(select(m.AuditEvent.type).order_by(m.AuditEvent.at))).all()
    assert types == ["hub.moved", "hub.returned"]


async def test_the_copy_waits_for_what_has_begun(moves, home):
    going, over = asyncio.Event(), asyncio.Event()

    async def job() -> None:
        going.set()
        await over.wait()

    running = asyncio.create_task(moves.while_here(job)())
    await going.wait()
    leaving = asyncio.create_task(moves.leave(home.computer, home.admin, PASSWORD, "Computer"))
    await asyncio.sleep(0.3)
    assert not leaving.done()
    over.set()
    assert await leaving == b"a copy"
    await running


async def test_without_a_copy_the_hub_stays(moves, home, backups):
    backups.fails = True
    with pytest.raises(BadRequest):
        await moves.leave(home.computer, home.admin, PASSWORD, "Computer")
    assert await moves.about() is None


async def test_no_move_while_a_vpn_is_being_installed(moves, home, session_maker):
    async with seed(session_maker) as s:
        await make_server_protocol(s, server_id=home.server, proto="xray", state="installing")
    with pytest.raises(BadRequest, match="ставится VPN"):
        await moves.leave(home.computer, home.admin, PASSWORD, "Computer")
    assert await moves.about() is None


async def test_it_comes_back_with_its_changes(moves, home, backups):
    with pytest.raises(BadRequest, match="никуда не переезжал"):
        await moves.come_back(home.admin, PASSWORD, b"newer")
    await moves.leave(home.computer, home.admin, PASSWORD, "Computer")
    with pytest.raises(BadRequest, match="Неверный пароль"):
        await moves.come_back(home.admin, "wrong", b"newer")
    assert backups.restored is None
    await moves.come_back(home.admin, PASSWORD, b"newer")
    assert backups.restored == b"newer"


async def test_a_copy_that_was_called_off_does_not_come(moves, home, backups, uow):
    assert not await moves.not_back(home.admin)  # it works here
    await moves.leave(home.computer, home.admin, PASSWORD, "Computer")
    with pytest.raises(Forbidden):
        await moves.not_back(home.other)
    assert await moves.not_back(home.admin)
    with pytest.raises(BadRequest, match="никуда не переезжал"):
        await moves.come_back(home.admin, PASSWORD, b"late", 0)
    assert backups.restored is None

    turn = (await view(uow, home.computer))["moved"]["turn"]
    await moves.come_back(home.admin, PASSWORD, b"newer", turn)

    assert backups.restored == b"newer"


async def test_the_panel_only_shows_while_the_hub_is_away(moves, home, uow):
    class Container:
        async def get(self, _: type) -> object:
            return uow

    app = SimpleNamespace(state=SimpleNamespace(dishka_container=Container()))

    async def ask(method: str, path: str) -> None:
        await still_here(
            Request({"type": "http", "method": method, "path": f"/api/v1/{path}", "headers": [], "app": app})
        )

    await ask("POST", "servers")
    await moves.leave(home.computer, home.admin, PASSWORD, "My computer")
    for path in ("servers", "client/pair", "configs"):
        with pytest.raises(DomainError, match="My computer") as refused:
            await ask("POST", path)
        assert refused.value.http_status == 409
        await ask("GET", path)
    for path in ("auth/login", "admin/system/move", "admin/system/backups/import", "client/move/back"):
        await ask("POST", path)
