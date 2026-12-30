"""More addresses of this hub for the apps: a spare one, and the next one before a move.

The main address is VPNHUB_BASE_URL. An app asks it first and the others when it is silent, always with the same
token, so nobody has to sign in again. When the main address changes, the apps go over to the new one by themselves.
"""

from __future__ import annotations

import asyncio
import json
from typing import Any
from urllib.parse import urlsplit

from vpnhub.api.config import Settings
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest
from vpnhub.infra.hub_probe import Answer, hub_id, who_answers
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.audit import AuditService
from vpnhub.services.auth import Identity

MOST = 4
_KEY = "hub_addresses"


def clean(raw: str) -> str:
    """An address as the apps use it: "hub.example.com/" becomes "https://hub.example.com". Raises BadRequest."""
    text = raw.strip()
    error = BadRequest(key="hubAddress.invalid", params={"value": text[:80]})
    try:
        parts = urlsplit(text if "://" in text else f"https://{text}")
        host, port = (parts.hostname or "").rstrip(".").encode("idna").decode(), parts.port
    except (ValueError, UnicodeError) as e:
        raise error from e
    if parts.scheme != "https" or "@" in parts.netloc or not host or host == "localhost" or len(text) > 250:
        raise error
    host = f"[{host}]" if ":" in host else host
    return f"https://{host}{f':{port}' if port not in (None, 443) else ''}{parts.path.rstrip('/')}"


def main_address(settings: Settings) -> str | None:
    """None while the hub has no address that an app could use."""
    try:
        return clean(settings.base_url)
    except BadRequest:
        return None


async def _spare(tx: UowTransaction) -> list[str]:
    return list(json.loads(await tx.settings.get_value(_KEY) or "[]"))


async def hub_addresses(tx: UowTransaction, settings: Settings) -> list[str]:
    """For the profile of an app, the main one first. Empty without a spare one: the app stays where it is."""
    main, spare = main_address(settings), await _spare(tx)
    return [main, *(one for one in spare if one != main)] if main and spare else []


class HubAddressService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings

    @property
    def own_id(self) -> str:
        return hub_id(self.settings)

    async def current(self) -> dict[str, Any]:
        async with self.uow.query() as tx:
            return self._view(await _spare(tx))

    async def check(self, raw: str) -> Answer:
        return await asyncio.to_thread(who_answers, clean(raw), self.own_id)

    async def replace(self, actor: Identity, raw: list[str]) -> dict[str, Any]:
        main = main_address(self.settings)
        items = [one for one in dict.fromkeys(clean(value) for value in raw if value.strip()) if one != main]
        if len(items) > MOST:
            raise BadRequest(key="hubAddress.too_many", params={"max": MOST})
        async with self.uow.query() as tx:
            before = await _spare(tx)
        if new := [one for one in items if one not in before]:
            if main is None:
                raise BadRequest(key="hubAddress.no_main")
            # the apps bring their tokens there, so a stranger's site must not get into the list by a typo
            for one, answer in zip([main, *new], await asyncio.gather(*map(self.check, [main, *new])), strict=True):
                if answer == "other":
                    raise BadRequest(key="hubAddress.other", params={"value": one})
        if items != before:
            async with self.uow.transaction() as tx:
                await tx.settings.set_value(_KEY, json.dumps(items))
                AuditService.record_tx(tx, actor=actor, type=audit_types.HUB_ADDRESSES, meta={"items": items})
        return self._view(items)

    def _view(self, items: list[str]) -> dict[str, Any]:
        return {"main": main_address(self.settings), "items": items, "max": MOST}
