"""Backup and restore through a real file (PostgreSQL): what is copied, what is left alone, both formats."""

from __future__ import annotations

import gzip
import json
import os
from collections.abc import Iterator
from pathlib import Path

import pytest
from sqlalchemy import func, select, text

from tests.factories.orm import make_device, make_server, make_user
from vpnhub.api.config import Settings
from vpnhub.core.errors import BadRequest
from vpnhub.infra import keyring
from vpnhub.infra.db import migrate
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provider_plans.snapshots import DbPlanSnapshotStore
from vpnhub.infra.security import data_secret, decrypt_secret, encrypt_secret
from vpnhub.infra.uow import Uow
from vpnhub.services import backups as bk
from vpnhub.services.backups import BackupService
from vpnhub.services.protection import MOVED, moved

KEY = "a long enough backup key"

pytestmark = [
    pytest.mark.integration,
    pytest.mark.skipif(not os.environ.get("VPNHUB_TEST_PG_URL"), reason="TRUNCATE/LOCK need PostgreSQL"),
]


@pytest.fixture
async def service(uow: Uow, tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> BackupService:
    monkeypatch.setattr(bk, "_BATCH", 10)
    monkeypatch.setattr(bk.keyring, "backup_key", lambda: KEY)
    async with uow.transaction() as tx:
        await tx.session.execute(text("CREATE TABLE alembic_version (version_num VARCHAR(32) NOT NULL)"))
        await tx.session.execute(text("INSERT INTO alembic_version VALUES (:rev)"), {"rev": migrate.head()})
        user = await make_user(tx.session, phone="+12025550180")
        server = await make_server(tx.session, owner_id=user.id)
        await make_device(tx.session, user_id=user.id)
        tx.session.add_all(
            m.ServerMetric(server_id=server.id, at=1_700_000_000.0 + i, cpu_pct=i + 0.5) for i in range(25)
        )
        tx.session.add(m.MetricSample(name="vpnhub_x", at=1.0, value=1.0))
    return BackupService(uow, Settings(_env_file=None, backup_dir=str(tmp_path)))


async def _rows(uow: Uow) -> dict[str, list]:
    async with uow.query() as tx:
        return {t.name: sorted(map(repr, (await tx.session.execute(select(t))).all())) for t in bk._backup_tables()}


async def test_round_trip_restores_every_row_in_batches(uow: Uow, service: BackupService, tmp_path: Path) -> None:
    before = await _rows(uow)
    made = await service.create_backup("auto")
    blob = (tmp_path / made["id"]).read_bytes()
    assert [p.name for p in tmp_path.iterdir()] == [made["id"]]  # no temporary file is left
    async with uow.transaction() as tx:
        await tx.session.execute(text("DELETE FROM server_metrics"))
        await tx.session.execute(text("UPDATE users SET name = 'changed'"))

    await service.restore_from_bytes(blob, KEY)

    assert await _rows(uow) == before
    assert len(before["server_metrics"]) == 25
    async with uow.query() as tx:  # an empty JSON column stays empty, it does not become the JSON value null
        assert await tx.session.scalar(text("SELECT count(*) FROM servers WHERE network_notes IS NULL")) == 1


async def test_restore_of_a_file_made_before_0_18(uow: Uow, service: BackupService) -> None:
    before = await _rows(uow)
    async with uow.query() as tx:
        tables = {
            t.name: [
                {k: bk._ser(v) for k, v in row.items()}
                for row in (await tx.session.execute(select(t))).mappings().all()
            ]
            for t in bk._backup_tables()
        }
    old = json.dumps({"app_version": "0.16.1", "alembic_revision": migrate.head(), "tables": tables}).encode()
    async with uow.transaction() as tx:
        await tx.session.execute(text("DELETE FROM devices"))

    await service.restore_from_bytes(bk._encrypt(gzip.compress(old), KEY), KEY)

    assert await _rows(uow) == before


async def test_own_caches_are_not_copied_and_survive_a_restore(
    uow: Uow, service: BackupService, tmp_path: Path
) -> None:
    store = DbPlanSnapshotStore(uow)
    await store.save("mvps", [{"id": "mvps-nl-1", "region": "Netherlands", "price": 4.15}], 1_700_000_000)
    made = await service.create_backup()
    blob = (tmp_path / made["id"]).read_bytes()
    names = {name for name, _ in bk._read_dump(bk._decrypt(blob, KEY))[1]}
    assert "servers" in names and names.isdisjoint({"provider_plan_snapshots", "metric_samples"})
    await store.save("mvps", [{"id": "mvps-nl-2", "region": "Netherlands", "price": 5}], 1_700_000_500)

    await service.restore_from_bytes(blob, KEY)

    saved = await store.load("mvps")
    assert saved is not None and saved.fetched_at == 1_700_000_500
    async with uow.query() as tx:
        assert await tx.session.scalar(select(func.count()).select_from(m.MetricSample)) == 1


# ---- copies of other hubs and other versions ----

MASTER, OTHER = "the master key of this hub", "the master key of another hub"


@pytest.fixture
def key_of_the_process() -> Iterator[None]:
    """The key of a hub is known to its whole process."""
    saved = dict(keyring._state)
    yield
    keyring._state.clear()
    keyring._state.update(saved)


async def _hub(uow: Uow, tmp_path: Path, **settings: str) -> BackupService:
    hub = Settings(_env_file=None, backup_dir=str(tmp_path), **settings)
    await keyring.resolve_keys(uow, hub)
    return BackupService(uow, hub)


async def _secret_opens(uow: Uow, hub: BackupService) -> str | None:
    async with uow.query() as tx:
        return decrypt_secret(hub.settings.secret_key, (await tx.servers.all())[0].ssh_secret_encrypted)


@pytest.fixture
async def copy_of_another(uow: Uow, tmp_path: Path, key_of_the_process: None) -> bytes:
    async with uow.transaction() as tx:
        await tx.session.execute(text("CREATE TABLE alembic_version (version_num VARCHAR(32) NOT NULL)"))
        await tx.session.execute(text("INSERT INTO alembic_version VALUES (:rev)"), {"rev": migrate.head()})
    hub = await _hub(uow, tmp_path, master_key=OTHER)
    async with uow.transaction() as tx:
        user = await make_user(tx.session, phone="+12025550180")
        server = await make_server(tx.session, owner_id=user.id)
        server.ssh_secret_encrypted = encrypt_secret(hub.settings.secret_key, "a password")
    packed = await hub.pack()
    async with uow.transaction() as tx:  # a fresh hub
        await tx.session.execute(text("TRUNCATE users, settings CASCADE"))
    return packed


@pytest.mark.parametrize("own", [{"master_key": MASTER}, {}], ids=["with a key of its own", "without a key"])
async def test_the_secrets_of_another_hub_open_at_once_and_after_a_restart(
    uow: Uow, tmp_path: Path, copy_of_another: bytes, own: dict[str, str]
) -> None:
    hub = await _hub(uow, tmp_path, **own)

    await hub.restore_from_bytes(copy_of_another, OTHER)

    assert await _secret_opens(uow, hub) == "a password"
    assert await _secret_opens(uow, await _hub(uow, tmp_path, **own)) == "a password"
    assert await hub.restore_from_bytes(
        await hub.pack(), own.get("master_key", OTHER)
    )  # and its copies open with its key


async def test_a_hub_that_has_moved_works_after_a_restore(uow: Uow, tmp_path: Path, copy_of_another: bytes) -> None:
    hub = await _hub(uow, tmp_path, master_key=OTHER)
    async with uow.transaction() as tx:
        await tx.settings.set_value(MOVED, '{"to": "Computer", "at": 1, "device": "d"}')
    packed = await hub.pack()

    await hub.restore_own(packed)

    async with uow.query() as tx:
        assert await moved(tx) is None


async def test_a_move_that_has_ended_in_another_way_takes_no_copy(
    uow: Uow, tmp_path: Path, copy_of_another: bytes
) -> None:
    hub = await _hub(uow, tmp_path, master_key=OTHER)
    note = {"to": "Computer", "at": 1, "device": "d"}
    async with uow.transaction() as tx:
        await tx.settings.set_value(MOVED, json.dumps(note | {"turn": 1}))
    packed = await hub.pack()

    with pytest.raises(BadRequest, match="никуда не переезжал"):
        await hub.restore_own(packed, note)

    async with uow.query() as tx:
        assert await moved(tx) == note | {"turn": 1}
    await hub.restore_own(packed, note | {"turn": 1})
    async with uow.query() as tx:
        assert await moved(tx) is None


async def test_the_owner_of_a_computer_gets_a_login_on_a_server(
    uow: Uow, tmp_path: Path, copy_of_another: bytes
) -> None:
    hub = await _hub(uow, tmp_path, master_key=OTHER)
    async with uow.transaction() as tx:
        tx.session.add(m.Admin(user_id=(await make_user(tx.session, phone="", name="Owner")).id))
    packed = await hub.pack()

    await hub.restore_from_bytes(packed, OTHER, "+12025550199", "Passw0rd!")
    await hub.restore_from_bytes(await hub.pack(), OTHER, "+12025550100", "Another1!")  # there is one already

    async with uow.query() as tx:
        assert (await tx.admins.first()).phone == "+12025550199"


async def test_a_copy_of_an_earlier_version_is_brought_up(uow: Uow, tmp_path: Path, copy_of_another: bytes) -> None:
    """The rows of 0.14.1, the same as in test_release_upgrade.py. What came later gets its defaults."""
    at = "2026-07-01T00:00:00+00:00"
    times = {"created_at": at, "updated_at": at}
    server = {"owner_user_id": "u1", "provider": "Example", "ip": "192.0.2.10", "ssh_user": "root", "ssh_port": "22"}
    server |= {"ssh_auth": "key", "location": "Lab", "status": "online", "provider_metadata": "{}", **times}
    rows = [
        (
            "users",
            {"id": "u1", "phone": "+10000000001", "name": "Owner", "password_hash": "x", "status": "active"} | times,
        ),
        (
            "servers",
            {"id": "s1", "name": "Lab A", "ssh_secret_encrypted": encrypt_secret(data_secret(OTHER), "old")} | server,
        ),
        ("devices", {"id": "d1", "user_id": "u1", "name": "Phone", "platform": "android"} | times),
    ]
    lines = [{"format": 2, "app_version": "0.14.1", "alembic_revision": "acdcfe917c16"}]
    lines += [{"table": name, "rows": [row]} for name, row in rows]
    old = bk._encrypt(gzip.compress(b"".join(map(bk._line, lines))), keyring.derive_backup_key(OTHER))
    hub = await _hub(uow, tmp_path, master_key=MASTER)

    await hub.restore_from_bytes(old, OTHER)

    assert await _secret_opens(uow, hub) == "old"
    async with uow.query() as tx:
        assert [(one.name, one.protection_mode) for one in await tx.servers.all()] == [("Lab A", "normal")]
        assert (await tx.devices.get("d1")).name == "Phone"
        left = "SELECT count(*) FROM information_schema.schemata WHERE schema_name LIKE 'restore\\_%'"
        assert await tx.session.scalar(text(left)) == 0


async def test_a_copy_of_a_later_version_is_refused(uow: Uow, tmp_path: Path, copy_of_another: bytes) -> None:
    head = bk._line({"format": 2, "app_version": "9.9.9", "alembic_revision": "ffffffffffff"})
    hub = await _hub(uow, tmp_path, master_key=OTHER)
    with pytest.raises(BadRequest, match="более новой версией"):
        await hub.restore_from_bytes(bk._encrypt(gzip.compress(head), keyring.derive_backup_key(OTHER)), OTHER)
