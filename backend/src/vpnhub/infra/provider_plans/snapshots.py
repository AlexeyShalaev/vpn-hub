"""Последний принятый снимок тарифов источника в БД: переживает перезапуск панели.

Строк не больше, чем источников в реестре (`keys.PLAN_SOURCES`): ключ — id источника, запись
перезаписывается при каждом принятом обновлении. Слишком большой снимок не сохраняется вовсе
(остаётся только в памяти процесса), чтобы одна витрина не раздувала БД.
"""

from __future__ import annotations

import json
from typing import Any

import structlog
from sqlalchemy.exc import SQLAlchemyError

from vpnhub.infra.uow import Uow

log = structlog.get_logger(__name__)

MAX_SNAPSHOT_BYTES = 4_000_000


class DbPlanSnapshotStore:
    """`cache.SnapshotStore` поверх таблицы `provider_plan_snapshots`."""

    def __init__(self, uow: Uow, max_bytes: int = MAX_SNAPSHOT_BYTES) -> None:
        self.uow = uow
        self.max_bytes = max_bytes

    async def load(self, provider_id: str) -> tuple[list[dict[str, Any]], int] | None:
        try:
            async with self.uow.query() as tx:
                row = await tx.plan_snapshots.get(provider_id)
                if row is None:
                    return None
                plans, fetched_at = row.plans, row.fetched_at
        except SQLAlchemyError as exc:
            log.warning("provider_plans_snapshot_load_failed", provider=provider_id, error=type(exc).__name__)
            return None
        if not isinstance(plans, list) or not all(isinstance(p, dict) for p in plans):
            return None
        return plans, int(fetched_at)

    async def save(self, provider_id: str, plans: list[dict[str, Any]], fetched_at: int) -> None:
        try:
            size = len(json.dumps(plans, ensure_ascii=False).encode())
        except (TypeError, ValueError) as exc:
            log.warning("provider_plans_snapshot_not_json", provider=provider_id, error=str(exc))
            return
        if size > self.max_bytes:
            log.warning("provider_plans_snapshot_too_large", provider=provider_id, size=size)
            return
        keys = [[str(p["id"]), str(p.get("region", ""))] for p in plans]
        try:
            async with self.uow.transaction() as tx:
                await tx.plan_snapshots.put(provider_id, fetched_at, plans, keys)
        except SQLAlchemyError as exc:
            log.warning("provider_plans_snapshot_save_failed", provider=provider_id, error=type(exc).__name__)
