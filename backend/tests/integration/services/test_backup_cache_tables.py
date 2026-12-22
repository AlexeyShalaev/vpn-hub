"""Backup and restore through a real file (PostgreSQL): what is copied, what is left alone, both formats."""

from __future__ import annotations

import gzip
import json
import os
from pathlib import Path

import pytest
from sqlalchemy import func, select, text

from tests.factories.orm import make_device, make_server, make_user
from vpnhub.api.config import Settings
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provider_plans.snapshots import DbPlanSnapshotStore
from vpnhub.infra.uow import Uow
from vpnhub.services import backups as bk
from vpnhub.services.backups import BackupService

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
        await tx.session.execute(text("INSERT INTO alembic_version VALUES ('test-rev')"))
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
    old = json.dumps({"app_version": "0.16.1", "alembic_revision": "test-rev", "tables": tables}).encode()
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
