"""Upgrade a populated 0.14.1 schema to head and back on PostgreSQL.

The gauntlet checks an empty schema. This test keeps synthetic rows of every table touched by the
new revisions and checks that upgrade keeps them, adds safe defaults, schedules nothing, and that
downgrade refuses to silently drop a protection the owner enabled.
"""

from __future__ import annotations

import os
import uuid
from pathlib import Path

import pytest
from alembic import command
from alembic.config import Config
from sqlalchemy import Connection, text
from sqlalchemy.ext.asyncio import create_async_engine

pytestmark = pytest.mark.integration

_DB_URL = os.environ.get("DATABASE_URL", "")
# Head of the 0.14.1 release; the revisions after it are additive.
PREVIOUS_RELEASE_HEAD = "acdcfe917c16"
_ALEMBIC_INI = Path(__file__).resolve().parents[2] / "alembic.ini"

_SEED = [
    "INSERT INTO users (id, phone, name, password_hash, status) VALUES ('u1', '+10000000001', 'Owner', 'x', 'active')",
    "INSERT INTO servers (id, owner_user_id, name, provider, ip, ssh_user, ssh_port, ssh_auth, location, status,"
    " provider_metadata) VALUES ('s1', 'u1', 'Lab A', 'Example', '192.0.2.10', 'root', '22', 'key', 'Lab', 'online',"
    " '{}'), ('s2', 'u1', 'Lab B', 'Example', '192.0.2.11', 'root', '22', 'key', 'Lab', 'offline', '{}')",
    "INSERT INTO server_protocols (id, server_id, vendor, proto, container, port, state, installed, running,"
    " external_clients) VALUES ('p1', 's1', 'amnezia', 'xray', 'amnezia-xray', '443', 'installed', true, true, 0),"
    " ('p2', 's2', 'amnezia', 'xray', 'amnezia-xray', '443', 'installed', true, true, 0)",
    "INSERT INTO groups (id, owner_user_id, name, token) VALUES ('g1', 'u1', 'Family', 'tok')",
    "INSERT INTO devices (id, user_id, name, platform) VALUES ('d1', 'u1', 'Phone', 'android')",
    "INSERT INTO device_configs (id, device_id, server_id, vpn_type, status) VALUES ('c1', 'd1', 's1', 'amnezia',"
    " 'active')",
    "INSERT INTO chain_links (id, owner_user_id, entry_server_id, exit_server_id, proto, state) VALUES ('l1', 'u1',"
    " 's1', 's2', 'xray', 'linked')",
]
_COUNTS = "SELECT (SELECT count(*) FROM {t}) AS n"
_TABLES = ("users", "servers", "server_protocols", "groups", "devices", "device_configs", "chain_links")


def _alembic(conn: Connection, schema: str, action: str, revision: str) -> None:
    cfg = Config(str(_ALEMBIC_INI))
    cfg.set_main_option("script_location", str(_ALEMBIC_INI.parent / "migrations"))
    cfg.attributes["connection"] = conn
    cfg.attributes["target_schema"] = schema
    getattr(command, action)(cfg, revision)


def _counts(conn: Connection) -> dict[str, int]:
    return {t: conn.execute(text(_COUNTS.format(t=t))).scalar_one() for t in _TABLES}


def _scenario(conn: Connection, schema: str) -> None:
    _alembic(conn, schema, "upgrade", PREVIOUS_RELEASE_HEAD)
    for stmt in _SEED:
        conn.execute(text(stmt))
    before = _counts(conn)

    _alembic(conn, schema, "upgrade", "head")
    assert _counts(conn) == before
    rows = conn.execute(
        text(
            "SELECT id, protection_mode, protection_revision, probe_evidence, service_evidence, vpn_reports,"
            " network_notes, ip FROM servers ORDER BY id"
        )
    ).all()
    assert [tuple(r) for r in rows] == [
        ("s1", "normal", 0, None, None, None, None, "192.0.2.10"),
        ("s2", "normal", 0, None, None, None, None, "192.0.2.11"),
    ]
    # No backfill: the upgrade itself records no observations and fakes no history.
    assert conn.execute(text("SELECT count(*) FROM server_observations")).scalar_one() == 0
    # No invented AWG build record: protocols installed before the record stay unknown.
    unknown = "SELECT count(*) FROM server_protocols WHERE build_id IS NULL AND build_image IS NULL"
    assert conn.execute(text(unknown)).scalar_one() == before["server_protocols"]

    # Downgrade must not silently drop a protection the owner enabled.
    conn.execute(text("UPDATE servers SET protection_mode = 'isolated', protection_revision = 1 WHERE id = 's2'"))
    with pytest.raises(RuntimeError, match="Protected servers"):
        _alembic(conn, schema, "downgrade", PREVIOUS_RELEASE_HEAD)
    conn.execute(text("UPDATE servers SET protection_mode = 'normal' WHERE id = 's2'"))

    _alembic(conn, schema, "downgrade", PREVIOUS_RELEASE_HEAD)
    assert _counts(conn) == before
    assert conn.execute(text("SELECT version_num FROM alembic_version")).scalar_one() == PREVIOUS_RELEASE_HEAD


@pytest.mark.skipif("postgresql" not in _DB_URL, reason="needs Postgres — set DATABASE_URL to a postgresql+asyncpg DSN")
async def test__populated_previous_release__upgrades_and_downgrades_without_data_loss() -> None:
    schema = f"upgrade_{uuid.uuid4().hex[:12]}"
    engine = create_async_engine(_DB_URL)
    try:
        async with engine.connect() as conn:
            await conn.execute(text(f'CREATE SCHEMA "{schema}"'))
            await conn.commit()
            try:
                await conn.run_sync(_scenario, schema)
            finally:
                await conn.rollback()
                await conn.execute(text(f'DROP SCHEMA "{schema}" CASCADE'))
                await conn.commit()
    finally:
        await engine.dispose()
