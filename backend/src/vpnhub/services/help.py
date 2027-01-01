""" "Help me": a person asks from the app, whoever gave them the VPN answers.

The request holds what the app found, as short codes: no sites, addresses or names of networks. The app shows
the person the same codes in words before it sends them. What the Hub knows itself is added when the request
is read, so the owner always sees how things are now. Nothing here changes a server or a device.
"""

from __future__ import annotations

import re
import time
from collections.abc import Sequence
from typing import Any

from sqlalchemy import delete, select

from vpnhub.api.config import Settings
from vpnhub.common import programs
from vpnhub.core.errors import BadRequest, NotFound, TooManyRequests
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_HELP, get_event_bus
from vpnhub.infra.ratelimit import get_limiter
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services import evidence
from vpnhub.services.app_profile import AppProfile, ServerState
from vpnhub.services.app_provisioning import failure_reason
from vpnhub.services.auth import Identity

KEEP = 30 * 86400  # after the request is closed
TEXT = 500
PER_HOUR = 10  # requests of one device
KINDS = ("nothing", "site", "slow", "breaks")
# the conclusion of the app, see app/lib/help.dart
FOUND = (
    "service",
    "access",
    "stuck",
    "offline",
    "closed",
    "off",
    "other_vpn",
    "listed",
    "paused",
    "limit",
    "entry",
    "city",
    "way",
    "frozen",
    "silent",
    "update",
    "fine",
)
ANSWERS = ("ok", "silent", "frozen")
# things on the device that explain a silent server better than the server does
_ON_DEVICE = ("service", "offline", "other_vpn", "listed", "entry", "closed", "off", "stuck")
OWN = "own"  # a city from a file of the person, the Hub does not know it
_VERSION = re.compile(r"[0-9]{1,4}(\.[0-9]{1,4}){1,3}")


def clean_seen(raw: dict[str, Any], allowed: dict[str, set[str]]) -> dict[str, Any]:
    """Only known codes and the servers of this very person; anything else is dropped, not stored."""

    def one_of(key: str, values: Sequence[str]) -> str:
        value = raw.get(key)
        return value if isinstance(value, str) and value in values else ""

    servers: dict[str, dict[str, str]] = {}
    said = raw.get("servers")
    for sid, words in said.items() if isinstance(said, dict) else ():
        if sid in allowed and isinstance(words, dict):
            servers[sid] = {p: w for p, w in words.items() if p in allowed[sid] and w in ANSWERS}
    update = raw.get("update")
    return {
        "found": one_of("found", FOUND),
        "vpn": one_of("vpn", ("on", "off")),
        "city": one_of("city", (*allowed, OWN)),  # empty: the app chooses by itself
        "other": raw.get("other") is True,
        "listed": raw.get("listed") is True,
        "update": update if isinstance(update, str) and _VERSION.fullmatch(update) else "",
        "servers": servers,
    }


def person_view(row: m.HelpRequest | None) -> dict[str, Any] | None:
    """What the app shows: the last request until the person closes it, also when the owner has solved it."""
    if row is None or row.closed_by == "person":
        return None
    answered = row.answered_at is not None and row.answered_at >= row.at
    return {
        "at": row.at,
        "kind": row.kind,
        "text": row.text,
        "answer": {"text": row.answer, "at": row.answered_at, "do": row.proposal} if answered else None,
        "closed": row.closed_at is not None,
    }


class HelpService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.profiles = AppProfile(uow, settings)
        self.bus = get_event_bus()

    # ---------------------------------------------------------- the person ---

    async def ask(self, device_id: str, kind: str, text: str, seen: dict[str, Any]) -> dict[str, Any] | None:
        """A second request of the same device replaces the first one: there is never a pile of them."""
        limiter, key = get_limiter(), f"help:{device_id}"
        if not limiter.allow(key, PER_HOUR, 3600):
            raise TooManyRequests(retry_after=limiter.retry_after(key, 3600))
        async with self.uow.transaction() as tx:
            device = await tx.session.get(m.Device, device_id, with_for_update=True)
            if device is None:
                raise NotFound(key="device.not_found")
            views = await self._views(tx, device)
            row = await tx.session.get(m.HelpRequest, device.id)
            if row is None or row.closed_at is not None:
                if row is not None:
                    await tx.session.delete(row)
                    await tx.session.flush()
                row = m.HelpRequest(device_id=device.id, answer="", closed_by="")
                tx.session.add(row)
            row.at = time.time()
            row.kind = kind if kind in KINDS else ""
            row.text = text.strip()[:TEXT]
            row.seen = clean_seen(seen, {v.server.id: {c.spec.id for c in v.connections} for v in views})
            result = person_view(row)
        self.bus.publish(TOPIC_HELP)
        return result

    async def close_own(self, device_id: str) -> None:
        async with self.uow.transaction() as tx:
            row = await tx.session.get(m.HelpRequest, device_id)
            if row is not None:
                self._close(row, "person")
        self.bus.publish(TOPIC_HELP)

    # ----------------------------------------------------------- the owner ---

    async def list_for(self, ident: Identity) -> list[dict[str, Any]]:
        async with self.uow.query() as tx:
            rows = await tx.session.execute(
                select(m.HelpRequest, m.Device)
                .join(m.Device, m.Device.id == m.HelpRequest.device_id)
                .where(m.HelpRequest.closed_at.is_(None))
                .order_by(m.HelpRequest.at.desc())
            )
            return [
                await self._owner_view(tx, ident, row, device)
                for row, device in rows.all()
                if await self._reads(tx, ident, device.user_id)
            ]

    async def answer(self, ident: Identity, device_id: str, text: str, do: dict[str, str] | None) -> None:
        async with self.uow.transaction() as tx:
            row, device = await self._open(tx, ident, device_id)
            text = text.strip()[:TEXT]
            if not text and not do:
                raise BadRequest(key="help.empty")
            if do is not None and do not in self._options(await self._own(tx, ident, device)):
                raise BadRequest(key="help.proposal_gone")
            row.answer, row.proposal, row.answered_at = text, do, time.time()
        self.bus.publish(TOPIC_HELP)

    async def close(self, ident: Identity, device_id: str) -> None:
        async with self.uow.transaction() as tx:
            row, _ = await self._open(tx, ident, device_id)
            self._close(row, "owner")
        self.bus.publish(TOPIC_HELP)

    async def purge_old(self) -> int:
        async with self.uow.transaction() as tx:
            gone: Any = await tx.session.execute(
                delete(m.HelpRequest).where(m.HelpRequest.closed_at < time.time() - KEEP)
            )
            return int(gone.rowcount or 0)

    # ------------------------------------------------------------ helpers ---

    @staticmethod
    def _close(row: m.HelpRequest, who: str) -> None:
        row.closed_at = row.closed_at or time.time()
        row.closed_by = who

    @staticmethod
    async def _reads(tx: UowTransaction, ident: Identity, user_id: str) -> bool:
        """The owners of the groups the person is in: they gave the VPN. Administrators only if there is nobody."""
        owners = {group.owner_user_id for group in await tx.groups.groups_for_user(user_id)}
        return ident.id in owners if owners else ident.kind == "admin"

    async def _open(self, tx: UowTransaction, ident: Identity, device_id: str) -> tuple[m.HelpRequest, m.Device]:
        device = await tx.session.get(m.Device, device_id, with_for_update=True)
        row = await tx.session.get(m.HelpRequest, device_id) if device else None
        if device is None or row is None or not await self._reads(tx, ident, device.user_id):
            raise NotFound(key="help.not_found")
        if row.closed_at is not None:
            raise NotFound(key="help.closed")
        return row, device

    async def _views(self, tx: UowTransaction, device: m.Device) -> list[ServerState]:
        return await self.profiles.inspect(tx, device, programs.OWN, failure_reason(device.id, programs.OWN))

    async def _own(self, tx: UowTransaction, ident: Identity, device: m.Device) -> list[ServerState]:
        """An owner sees and proposes only their own servers, also when the person has others."""
        return [view for view in await self._views(tx, device) if view.server.owner_user_id == ident.id]

    async def _owner_view(
        self, tx: UowTransaction, ident: Identity, row: m.HelpRequest, device: m.Device
    ) -> dict[str, Any]:
        user = await tx.users.get(device.user_id)
        views = await self._own(tx, ident, device)
        words = await evidence.sightings(tx.session, [view.server.id for view in views])
        states = [_Server(view, words.get(view.server.id, []), row.seen, device.id) for view in views]
        why = conclusion(row.seen, states)
        options = self._options(views)
        groups = await tx.groups.groups_for_user(device.user_id)
        app = device.app(programs.OWN)
        return {
            "device": {
                "id": device.id,
                "name": device.name,
                "platform": device.platform,
                "appVersion": app.app_version if app else "",
                "osVersion": app.os_version if app else "",
            },
            "user": {"id": device.user_id, "name": user.name if user else ""},
            "groupId": next((g.id for g in groups if g.owner_user_id == ident.id), None),
            "at": row.at,
            "kind": row.kind,
            "text": row.text,
            "answer": {
                "text": row.answer,
                "at": row.answered_at,
                "do": row.proposal if row.proposal in options else None,
            }
            if row.answered_at is not None
            else None,
            "waiting": row.answered_at is None or row.answered_at < row.at,
            "why": why,
            "seen": {key: row.seen.get(key) for key in ("found", "vpn", "other", "listed", "update")}
            # a city of another owner is not named
            | {
                "city": next((s.name for s in states if s.id == row.seen.get("city")), ""),
                "own": row.seen.get("city") == OWN,
            },
            "servers": [server.as_dict() for server in states],
            "options": options,
            "suggested": suggestion(why, row.seen, states),
        }

    @staticmethod
    def _options(views: list[ServerState]) -> list[dict[str, str]]:
        ready = [view for view in views if view.state == "ready"]
        return [
            {"do": "auto"},
            *({"do": "city", "server": view.server.id} for view in ready),
            *(
                {"do": "way", "server": view.server.id, "proto": conn.spec.id}
                for view in ready
                for conn in view.connections
                if conn.state == "ready"
            ),
            {"do": "update"},
        ]


class _Server:
    """One server of the person: what the Hub knows and what the device said."""

    def __init__(self, view: ServerState, words: list[evidence.Sighting], seen: dict[str, Any], device: str) -> None:
        self.id, self.name = view.server.id, view.server.name
        self.view = view
        self.reach = evidence.conclude(view.server, words)
        self.checked: dict[str, str] = (seen.get("servers") or {}).get(self.id) or {
            s.protocol: "ok" if s.ok else "silent" for s in sorted(words, key=lambda s: s.at) if s.device == device
        }

    @property
    def answers(self) -> bool:
        return "ok" in self.checked.values()

    @property
    def silent(self) -> list[str]:
        return [proto for proto, word in self.checked.items() if word != "ok"]

    @property
    def trouble(self) -> str | None:
        """Why the server gives no VPN at all, None when the Hub knows no reason."""
        state, reason = self.view.state, self.view.reason
        if state in ("paused", "suspended"):
            return "paused" if state == "paused" else "limit"
        if state == "unavailable":
            return reason or "misconfigured"
        reach = self.reach["code"] if self.reach else ""
        if reach in ("blocked", "stopped"):
            return str(reach)
        if self.view.server.status == "offline" or reach == "off":
            return "offline"
        if state == "preparing":
            return "failed" if reason not in (None, "updating") else "preparing"
        return None

    def as_dict(self) -> dict[str, Any]:
        return {
            "id": self.id,
            "name": self.name,
            "trouble": self.trouble,
            "used": self.view.used,
            "limit": self.view.limit,
            "checked": self.checked,
        }


def conclusion(seen: dict[str, Any], servers: list[_Server]) -> dict[str, Any]:
    """The likely reason: what the Hub knows for sure first, then what the app saw on the device."""

    def result(code: str, server: _Server | None = None, protocols: Sequence[str] = ()) -> dict[str, Any]:
        return {"code": code, "server": server.id if server else None, "protocols": list(protocols)}

    if not servers:
        return result("no_access")
    # with a chosen city only that city matters; without one the app goes round a server that does not work
    focus = [server for server in servers if server.id == seen.get("city")] or servers
    if all(server.trouble for server in focus):
        return result(str(focus[0].trouble), focus[0])
    if seen.get("found") in _ON_DEVICE:
        # "offline" of the Hub is about a server
        return result("no_internet" if seen["found"] == "offline" else seen["found"])
    focus = [server for server in focus if not server.trouble]
    if all(server.checked and not server.answers for server in focus):
        if len(focus) > 1:
            return result("nothing")
        return result("frozen" if "frozen" in focus[0].checked.values() else "silent", focus[0])
    if len(focus) == 1:
        silent = focus[0].silent
        if not silent and focus[0].reach and focus[0].reach["code"] == "protocol":
            silent = focus[0].reach["protocols"]
        if silent:
            return result("protocol", focus[0], silent)
    return result("update" if seen.get("update") else "fine")


def suggestion(why: dict[str, Any], seen: dict[str, Any], servers: list[_Server]) -> dict[str, str] | None:
    """What to offer the person as one button. The owner may take another one or none."""
    chosen = next((server for server in servers if server.id == seen.get("city")), None)
    if why["code"] == "update":
        return {"do": "update"}
    if chosen is None or why["server"] != chosen.id:
        return None
    if why["code"] == "protocol":
        way = next((proto for proto, word in chosen.checked.items() if word == "ok"), None)
        return {"do": "way", "server": chosen.id, "proto": way} if way else None
    others = [s for s in servers if s is not chosen and not s.trouble and s.view.state == "ready"]
    return {"do": "auto"} if any(s.answers or not s.checked for s in others) else None
