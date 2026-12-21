"""Кэш динамических тарифов провайдеров: свежий ответ в памяти, последний принятый снимок — ещё и в БД."""

from __future__ import annotations

import asyncio
import time
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from typing import Any, Protocol

import structlog
from cashews import Cache

from .common import PartialCatalogError, _clone_plans, normalize_plan
from .keys import _provider_key

_PROVIDER_PLANS_CACHE_TTL_S = 30 * 60
_PROVIDER_PLANS_EMPTY_TTL_S = 5 * 60
_PlanFetcher = Callable[[], Awaitable[list[dict[str, Any]]]]
log = structlog.get_logger(__name__)

_PROVIDER_PLANS_CACHE = Cache()
_PROVIDER_PLANS_CACHE.setup("mem://")
_PROVIDER_PLANS_CACHE_VERSION = 0
_LAST_SUCCESS: dict[str, _Snapshot] = {}
_RESTORED: set[str] = set()  # источники, чей сохранённый снимок уже прочитан из хранилища в этом процессе
_PROVIDER_PLANS_PROVIDER_VERSIONS: dict[str, int] = {}
_PLANS_REFRESH_LOCKS: dict[str, asyncio.Lock] = {}
_PLANS_LOCK = asyncio.Lock()


class SnapshotStore(Protocol):
    """Где живёт последний принятый снимок источника между перезапусками (см. snapshots.py)."""

    async def load(self, provider_id: str) -> tuple[list[dict[str, Any]], int] | None: ...

    async def save(self, provider_id: str, plans: list[dict[str, Any]], fetched_at: int) -> None: ...


def clear_provider_plan_cache(provider_id: str | None = None) -> None:
    """Сбросить кэш процесса (тесты и ручная инвалидация); сохранённый снимок перечитается из хранилища."""
    global _PROVIDER_PLANS_CACHE_VERSION  # noqa: PLW0603 — синхронная инвалидация через namespace версии.
    if provider_id is None:
        _PROVIDER_PLANS_CACHE_VERSION += 1
        _PROVIDER_PLANS_PROVIDER_VERSIONS.clear()
        _PLANS_REFRESH_LOCKS.clear()
        _LAST_SUCCESS.clear()
        _RESTORED.clear()
        return
    key = _provider_key(provider_id)
    _PROVIDER_PLANS_PROVIDER_VERSIONS[key] = _PROVIDER_PLANS_PROVIDER_VERSIONS.get(key, 0) + 1
    _PLANS_REFRESH_LOCKS.pop(key, None)
    _LAST_SUCCESS.pop(key, None)
    _RESTORED.discard(key)


@dataclass(frozen=True)
class _Snapshot:
    plans: tuple[dict[str, Any], ...]
    fetched_at: int
    reason: str | None = None

    def rows(self, with_status: bool) -> list[dict[str, Any]]:
        rows = _clone_plans(self.plans)
        if with_status:
            for row in rows:
                row.update(fetchedAt=self.fetched_at, staleReason=self.reason)
        return rows


def _cache_key(provider_id: str, bucket: str) -> str:
    version = _PROVIDER_PLANS_PROVIDER_VERSIONS.get(provider_id, 0)
    return f"provider-plans:v{_PROVIDER_PLANS_CACHE_VERSION}:{provider_id}:v{version}:{bucket}"


def _unique(plans: list[dict[str, Any]]) -> dict[tuple[str, str], dict[str, Any]]:
    # У некоторых витрин один SKU встречается в нескольких локациях.
    unique: dict[tuple[str, str], dict[str, Any]] = {}
    for raw in plans:
        if not raw.get("id"):
            raise ValueError("Missing plan id")
        plan = normalize_plan(dict(raw))
        key = (str(plan["id"]), str(plan.get("region", "")))
        if unique.setdefault(key, plan) != plan:
            raise ValueError("Conflicting plan data")
    return unique


async def _refresh(fetcher: _PlanFetcher, previous: _Snapshot | None) -> _Snapshot:
    partial: dict[tuple[str, str], dict[str, Any]] = {}
    try:
        fresh = _unique(await fetcher())
    except PartialCatalogError as exc:
        reason = "partial"
        try:
            partial = _unique(exc.plans)
        except ValueError:
            reason = "source_error"
    except Exception as exc:
        log.warning("provider_plans_source_error", error=type(exc).__name__)
        reason = "source_error"
    else:
        if not fresh:
            reason = "empty"
        elif previous and len(_unique(list(previous.plans)).keys() - fresh.keys()) * 2 >= len(previous.plans):
            reason = "missing_plans"
        else:
            return _Snapshot(tuple(fresh.values()), int(time.time()))
    if previous:
        return _Snapshot(previous.plans, previous.fetched_at, reason)
    if partial:
        # Без прежнего снимка частичный список полезнее пустого, но успешным он не считается.
        return _Snapshot(tuple(partial.values()), int(time.time()), reason)
    return _Snapshot((), 0, reason)


async def _restore(store: SnapshotStore, key: str) -> _Snapshot | None:
    saved = await store.load(key)
    if saved is None:
        return None
    plans, fetched_at = saved
    try:
        return _Snapshot(tuple(_unique(plans).values()), fetched_at)
    except (ValueError, TypeError, AttributeError):
        log.warning("provider_plans_snapshot_unreadable", provider=key)
        return None


async def _cached_provider_plans(
    provider_id: str, fetcher: _PlanFetcher, *, with_status: bool = False, store: SnapshotStore | None = None
) -> list[dict[str, Any]]:
    """Свежий ответ живёт в памяти, ошибки ограничивают частоту повторных запросов.

    Последний принятый снимок дополнительно пишется в `store`: после перезапуска он читается при первом
    обновлении, поэтому проверка массового исчезновения тарифов и показ устаревшего снимка продолжают работать.
    """
    key = provider_id.strip().lower()
    async with _PLANS_LOCK:
        lock = _PLANS_REFRESH_LOCKS.setdefault(key, asyncio.Lock())
        fresh_key = _cache_key(key, "fresh")
    async with lock:
        cached: _Snapshot | None = await _PROVIDER_PLANS_CACHE.get(fresh_key)
        if cached is not None:
            return cached.rows(with_status)
        current = _PLANS_REFRESH_LOCKS.get(key) is lock
        if store is not None and key not in _RESTORED and key not in _LAST_SUCCESS:
            restored = await _restore(store, key)
            if current:
                _RESTORED.add(key)
                if restored is not None:
                    _LAST_SUCCESS[key] = restored
        previous = _LAST_SUCCESS.get(key)
        snapshot = await _refresh(fetcher, previous)
        if snapshot.reason:
            log.warning("provider_plans_refresh_rejected", provider=key, reason=snapshot.reason)
            ttl = _PROVIDER_PLANS_EMPTY_TTL_S
        else:
            # Только фиксированные id из реестра, максимум один последний снимок на источник.
            if _PLANS_REFRESH_LOCKS.get(key) is lock:
                _LAST_SUCCESS[key] = snapshot
                if store is not None:
                    await store.save(key, list(snapshot.plans), snapshot.fetched_at)
            ttl = _PROVIDER_PLANS_CACHE_TTL_S
        if ttl > 0:
            await _PROVIDER_PLANS_CACHE.set(fresh_key, snapshot, expire=ttl)
        return snapshot.rows(with_status)
