"""Кэш тарифов провайдеров не входит в резервную копию и не стирается восстановлением (PostgreSQL)."""

from __future__ import annotations

import os

import pytest
from sqlalchemy import text

from vpnhub.api.config import Settings
from vpnhub.infra.provider_plans.snapshots import DbPlanSnapshotStore
from vpnhub.infra.uow import Uow
from vpnhub.services.backups import BackupService

pytestmark = [
    pytest.mark.integration,
    pytest.mark.skipif(not os.environ.get("VPNHUB_TEST_PG_URL"), reason="TRUNCATE/LOCK need PostgreSQL"),
]


async def test_dump_skips_plan_snapshots_and_restore_keeps_them(uow: Uow, tmp_path: object) -> None:
    async with uow.transaction() as tx:
        await tx.session.execute(text("CREATE TABLE alembic_version (version_num VARCHAR(32) NOT NULL)"))
        await tx.session.execute(text("INSERT INTO alembic_version VALUES ('test-rev')"))
    store = DbPlanSnapshotStore(uow)
    await store.save("mvps", [{"id": "mvps-nl-1", "region": "Netherlands", "price": 4.15}], 1_700_000_000)
    svc = BackupService(uow, Settings(_env_file=None, backup_dir=str(tmp_path)))

    dump = await svc._dump()

    assert "provider_plan_snapshots" not in dump["tables"]
    assert "servers" in dump["tables"]
    await store.save("mvps", [{"id": "mvps-nl-2", "region": "Netherlands", "price": 5}], 1_700_000_500)
    await svc._load(dump)
    saved = await store.load("mvps")
    assert saved is not None and saved.fetched_at == 1_700_000_500  # восстановление кэш не трогает
