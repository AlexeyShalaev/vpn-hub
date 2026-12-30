"""A word of the administrator to everybody who uses the app, such as "no VPN tonight between one and two"."""

from __future__ import annotations

import json
import secrets
import time
from typing import Any

from vpnhub.api.config import Settings
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.audit import AuditService
from vpnhub.services.auth import Identity

TEXT = 500
LONGEST = 31 * 24  # hours
_KEY = "app_notice"


async def app_notice(tx: UowTransaction) -> dict[str, Any] | None:
    """What the apps show now: until its time is over, or until the person closes it."""
    saved = json.loads(await tx.settings.get_value(_KEY) or "null")
    return saved if saved and saved["until"] > time.time() else None


class NoticeService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow

    async def current(self) -> dict[str, Any]:
        async with self.uow.query() as tx:
            return {"notice": await app_notice(tx), "max": TEXT}

    async def say(self, actor: Identity, text: str, hours: int) -> dict[str, Any]:
        """A new one replaces the one before, and everybody sees it, also those who have closed that one."""
        text = text.strip()
        if not text or len(text) > TEXT:
            raise BadRequest(key="notice.text", params={"max": TEXT})
        if not 1 <= hours <= LONGEST:
            raise BadRequest(key="notice.hours")
        now = int(time.time())
        said = {"id": secrets.token_hex(8), "text": text, "at": now, "until": now + hours * 3600}
        async with self.uow.transaction() as tx:
            await tx.settings.set_value(_KEY, json.dumps(said, ensure_ascii=False))
            AuditService.record_tx(tx, actor=actor, type=audit_types.APP_NOTICE, meta={"text": text, "hours": hours})
        return {"notice": said, "max": TEXT}

    async def take_back(self, actor: Identity) -> dict[str, Any]:
        async with self.uow.transaction() as tx:
            if await app_notice(tx):
                AuditService.record_tx(tx, actor=actor, type=audit_types.APP_NOTICE, meta={"text": ""})
            await tx.settings.set_value(_KEY, "null")
        return {"notice": None, "max": TEXT}
