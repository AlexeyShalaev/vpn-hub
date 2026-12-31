"""Накат миграций самим приложением при старте.

Одновременный запуск нескольких инстансов (k8s multi-replica, rolling-деплой) сериализуется
транзакционным advisory-lock в `migrations/env.py` — гонок по `alembic_version` нет.
"""

from __future__ import annotations

import asyncio
from pathlib import Path

import structlog
from alembic import command
from alembic.config import Config
from alembic.script import ScriptDirectory
from alembic.util import CommandError
from sqlalchemy import Connection

from vpnhub.api.config import Settings

log = structlog.get_logger(__name__)
_BACKEND_DIR = Path(__file__).resolve().parents[4]  # .../backend (src/vpnhub/infra/db/migrate.py)


def _scripts() -> Config:
    cfg = Config(str(_BACKEND_DIR / "alembic.ini"))
    cfg.set_main_option("script_location", str(_BACKEND_DIR / "migrations"))
    return cfg


def head() -> str | None:
    return ScriptDirectory.from_config(_scripts()).get_current_head()


def is_known(revision: str) -> bool:
    """False for a revision of a later version of the hub."""
    try:
        return ScriptDirectory.from_config(_scripts()).get_revision(revision) is not None
    except CommandError:
        return False


def upgrade_schema(conn: Connection, schema: str, revision: str) -> None:
    """Migrate a schema in the transaction of the caller, whose search_path stays there."""
    cfg = _scripts()
    cfg.attributes.update(connection=conn, target_schema=schema)
    command.upgrade(cfg, revision)


def _config(dsn: str) -> Config:
    cfg = _scripts()
    # Config поверх configparser с интерполяцией: `%` из URL-кодированного пароля (%28, %7C, ...)
    # иначе роняет старт ValueError. Экранируем, get_main_option в env.py вернёт исходный DSN.
    cfg.set_main_option("sqlalchemy.url", dsn.replace("%", "%%"))
    return cfg


def _upgrade(dsn: str) -> None:
    command.upgrade(_config(dsn), "head")


async def run_migrations(settings: Settings) -> None:
    if not settings.run_migrations:
        log.info("migrations skipped (VPNHUB_RUN_MIGRATIONS=false)")
        return
    log.info("running migrations")
    await asyncio.to_thread(_upgrade, settings.async_dsn)
    log.info("migrations up to date")
