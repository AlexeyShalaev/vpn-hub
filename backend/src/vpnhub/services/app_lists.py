"""Lists of advertising and fraud sites for the apps: when they are loaded, and the switch of the administrator."""

from __future__ import annotations

import asyncio
import logging
from typing import Any

from vpnhub.api.config import Settings
from vpnhub.core import audit_types
from vpnhub.core.errors import NotFound
from vpnhub.infra.blocklists import BlocklistStore
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.audit import AuditService
from vpnhub.services.auth import Identity

_SWITCH = "app_lists"
logger = logging.getLogger("vpnhub.lists")


async def _on(tx: UowTransaction) -> bool:
    return await tx.settings.get_value(_SWITCH) != "off"


async def offered(tx: UowTransaction, store: BlocklistStore) -> dict[str, dict[str, Any]]:
    """What the profile of an app tells about the lists. Empty when there is nothing to take."""
    return store.lists() if await _on(tx) else {}


class AppListService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.store = BlocklistStore(settings)
        self._loading = asyncio.Lock()
        self._task: asyncio.Task[None] | None = None

    async def packed(self, name: str) -> tuple[bytes, str]:
        async with self.uow.query() as tx:
            on = await _on(tx)
        found = await asyncio.to_thread(self.store.packed, name) if on else None
        if found is None:
            raise NotFound(key="appLists.absent")
        return found

    async def current(self) -> dict[str, Any]:
        async with self.uow.query() as tx:
            on = await _on(tx)
        lists = {name: {"count": one["count"], "at": one["at"]} for name, one in self.store.lists().items()}
        return {"on": on, "lists": lists}

    async def switch(self, actor: Identity, on: bool) -> dict[str, Any]:
        async with self.uow.transaction() as tx:
            if await _on(tx) != on:
                await tx.settings.set_value(_SWITCH, "on" if on else "off")
                AuditService.record_tx(tx, actor=actor, type=audit_types.APP_LISTS, meta={"on": on})
        if on:
            self._task = asyncio.create_task(self.run_tick())
        return await self.current()

    async def run_tick(self) -> None:
        """Every hour. A source that has given its list is asked once a day, one that has failed again in an hour."""
        if self._loading.locked():
            return
        async with self._loading:
            async with self.uow.query() as tx:
                if not await _on(tx):
                    return
            try:
                errors = await asyncio.to_thread(self.store.refresh)
            except OSError as e:
                logger.warning("the lists cannot be kept: %s", e)
                return
            for source, error in errors.items():
                logger.warning("no new list from %s: %s", source, error)
