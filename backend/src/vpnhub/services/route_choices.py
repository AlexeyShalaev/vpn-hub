"""What a person sends through the VPN and what past it, the same on all their devices.

Only the choice comes here, "steam: past the VPN", never what the person opened or how much. The hub cannot use it, it
hands it to the other devices of the same person. It is encrypted, and neither the panel nor the event log shows it.

Devices merge line by line, and the latest change of a line wins. They tell how long ago a change was made, because the
clock of a device may be wrong. A device that sees a lower revision than before (an old backup is restored, the key is
lost) sends everything it has.
"""

from __future__ import annotations

import json
import re
import time
from collections.abc import Iterable
from dataclasses import dataclass
from typing import Any

from vpnhub.api.config import Settings
from vpnhub.core.errors import Unauthorized
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.security import decrypt_secret, encrypt_secret
from vpnhub.infra.uow import Uow

WAYS = frozenset({"vpn", "direct", "auto"})
MOST = 1000  # lines of one person
_FORGOTTEN = 180 * 86400  # until then a removed line is kept, so that a device that was away does not bring it back
_NAME = re.compile(r"[^\s/\\\x00-\x1f\x7f]{1,253}")


@dataclass(frozen=True)
class Line:
    """The way of a service or a site. Without a way the line is removed."""

    way: str | None
    at: float


def _load(text: str) -> dict[str, Line] | None:
    """None when it cannot be read: the master key has been lost."""
    try:
        return {name: Line(way, at) for name, (way, at) in json.loads(text).items()} if text else None
    except (ValueError, TypeError, AttributeError):
        return None


def _dump(lines: dict[str, Line]) -> str:
    return json.dumps({name: [line.way, line.at] for name, line in lines.items()}, ensure_ascii=False)


def merge(lines: dict[str, Line], changes: Iterable[tuple[str, str | None, float]], now: float) -> dict[str, Line]:
    """Adds changes made some seconds ago. What does not look like a line is left out."""
    result = dict(lines)
    for name, way, ago in changes:
        at = now - max(ago, 0)
        old = result.get(name)
        if (way is None or way in WAYS) and _NAME.fullmatch(name) and (old is None or at > old.at):
            result[name] = Line(way, at)
    living = sorted((n for n, line in result.items() if line.way), key=lambda n: result[n].at, reverse=True)
    gone = {n for n, line in result.items() if not line.way and now - line.at < _FORGOTTEN}
    # removed lines have a limit too, the latest stay
    last = sorted(gone, key=lambda n: result[n].at, reverse=True)[:MOST]
    kept = {*living[:MOST], *last}
    return {name: line for name, line in result.items() if name in kept}


def _ways(lines: dict[str, Line]) -> dict[str, str]:
    return {name: line.way for name, line in lines.items() if line.way}


class RouteChoiceService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings

    async def current(self, user_id: str) -> dict[str, Any]:
        async with self.uow.query() as tx:
            return self._view(await tx.session.get(m.RouteChoice, user_id))

    async def change(
        self, user_id: str, changes: Iterable[tuple[str, str | None, float]], *, on: bool | None = None
    ) -> dict[str, Any]:
        """Switched off, the hub forgets everything and takes nothing until a device switches it on again."""
        now = time.time()
        async with self.uow.transaction() as tx:
            # two devices may come at the same moment, also for the very first time
            if await tx.session.get(m.User, user_id, with_for_update=True) is None:
                raise Unauthorized(key="client.device_disconnected")
            row = await tx.session.get(m.RouteChoice, user_id)
            if row is None:
                row = m.RouteChoice(user_id=user_id, revision=0, data=encrypt_secret(self.settings.secret_key, "{}"))
                tx.session.add(row)
            if on is False:
                if row.data is not None or not row.revision:
                    row.revision += 1
                row.data, row.changed_at = None, now
                return self._view(row)
            if row.data is None and not on:
                return self._view(row)
            known = self._lines(row)
            before = known or {}
            after = merge(before, changes, now)
            if row.data is not None and known is None:
                row.revision = 1  # lower than the devices know, so they send everything again
            elif row.data is None or not row.revision or _ways(before) != _ways(after):
                row.revision += 1
            row.data, row.changed_at = encrypt_secret(self.settings.secret_key, _dump(after)), now
            return self._view(row)

    def _lines(self, row: m.RouteChoice) -> dict[str, Line] | None:
        return _load(decrypt_secret(self.settings.secret_key, row.data)) if row.data else None

    def _view(self, row: m.RouteChoice | None) -> dict[str, Any]:
        lines = self._lines(row) if row else None
        now = time.time()
        return {
            "on": row is None or row.data is not None,
            "revision": row.revision if row and (row.data is None or lines is not None) else 0,
            "items": [
                {"id": name, "way": line.way, "ago": max(0, round(now - line.at))}
                for name, line in sorted((lines or {}).items())
                if line.way
            ],
        }
