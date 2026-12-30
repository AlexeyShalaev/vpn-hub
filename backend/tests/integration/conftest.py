"""Инфраструктура интеграционных тестов: UoW поверх in-memory SQLite.

Модели портируемы (String/Text/Integer/Boolean/float), поэтому сервисы можно гонять
на SQLite без Postgres и Docker. Единственная несовместимость — server_default
`timezone('UTC', now())` из DatetimeColumnsMixin: регистрируем SQLite-функцию-заглушку
`timezone(tz, ts) -> ts` на каждом соединении.

Движок — функционального скоупа: свежая чистая БД на каждый тест (полная изоляция).

VPNHUB_TEST_PG_URL=postgresql+asyncpg://… переключает те же тесты на одноразовый PostgreSQL:
каждый тест получает отдельную схему, которая удаляется после него. Так проверяются блокировки
строк, JSONB и ограничения, которые SQLite не воспроизводит. Не указывайте рабочую БД.
"""

from __future__ import annotations

import os
import socket
import uuid
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager

import pytest
import pytest_asyncio
from sqlalchemy import event, text
from sqlalchemy.ext.asyncio import (
    AsyncEngine,
    AsyncSession,
    async_sessionmaker,
    create_async_engine,
)
from sqlalchemy.pool import StaticPool
from sqlalchemy_foundation_kit import BaseTable

from vpnhub.infra.dial import Dialed, dial
from vpnhub.infra.uow import Uow, build_uow

_PG_URL = os.environ.get("VPNHUB_TEST_PG_URL", "")


def pytest_collection_modifyitems(items: list[pytest.Item]) -> None:
    if not _PG_URL:
        return
    skip = pytest.mark.skip(reason="checks SQLite behaviour; VPNHUB_TEST_PG_URL is set")
    for item in items:
        if item.get_closest_marker("sqlite_only"):
            item.add_marker(skip)


@asynccontextmanager
async def _pg_engine() -> AsyncIterator[AsyncEngine]:
    schema = f"test_{uuid.uuid4().hex[:16]}"
    admin = create_async_engine(_PG_URL)
    async with admin.begin() as conn:
        await conn.execute(text(f'CREATE SCHEMA "{schema}"'))
    eng = create_async_engine(_PG_URL, connect_args={"server_settings": {"search_path": schema}})
    try:
        async with eng.begin() as conn:
            await conn.run_sync(BaseTable.metadata.create_all)
        yield eng
    finally:
        await eng.dispose()
        async with admin.begin() as conn:
            await conn.execute(text(f'DROP SCHEMA "{schema}" CASCADE'))
        await admin.dispose()


@pytest.fixture(autouse=True)
def no_dialing_out(monkeypatch: pytest.MonkeyPatch) -> None:
    """Серверы в тестах выдуманы: соединение открывается только с этой машиной, вход подменяют сами тесты."""

    async def dial_here(host: str, port: int, timeout: float) -> Dialed:
        return await dial(host, port, timeout) if host == "127.0.0.1" else Dialed(socket.socket(), 1)

    monkeypatch.setattr("vpnhub.infra.provisioning.ssh.dial", dial_here)

    def no_globalping(*_: object) -> None:
        raise AssertionError("a test has asked the real Globalping")

    monkeypatch.setattr("vpnhub.infra.globalping._call", no_globalping)


@pytest_asyncio.fixture
async def engine() -> AsyncIterator[AsyncEngine]:
    """In-memory SQLite (одно соединение через StaticPool), схема создаётся с нуля."""
    if _PG_URL:
        async with _pg_engine() as pg:
            yield pg
        return
    eng = create_async_engine("sqlite+aiosqlite:///:memory:", poolclass=StaticPool)

    @event.listens_for(eng.sync_engine, "connect")
    def _register_pg_shims(dbapi_conn, _record) -> None:
        # PG server_default: timezone('UTC', now()); в SQLite такой функции нет.
        dbapi_conn.create_function("timezone", 2, lambda _tz, ts: ts)

    async with eng.begin() as conn:
        await conn.run_sync(BaseTable.metadata.create_all)
    yield eng
    await eng.dispose()


@pytest_asyncio.fixture
async def session_maker(engine: AsyncEngine) -> async_sessionmaker[AsyncSession]:
    """Фабрика сессий; expire_on_commit=False — атрибуты доступны после commit."""
    return async_sessionmaker(engine, expire_on_commit=False)


@pytest_asyncio.fixture
async def uow(session_maker: async_sessionmaker[AsyncSession]) -> Uow:
    """Unit of Work, который получают сервисы (та же БД, что и у сидов)."""
    return build_uow(session_maker)
