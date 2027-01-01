"""Devices that configure themselves: connecting the VPN Hub app, its profile, and subscription links."""

from __future__ import annotations

import base64
import hashlib
import json
import re
import secrets
import time
from dataclasses import dataclass
from typing import Any
from urllib.parse import urlsplit

from sqlalchemy import delete, exists, select

from vpnhub.api.config import Settings
from vpnhub.common.programs import OWN, SOME_LINK, is_kind
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, Forbidden, NotFound, Unauthorized
from vpnhub.core.i18n import Lang
from vpnhub.infra.blocklists import BlocklistStore
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import get_event_bus
from vpnhub.infra.provisioning import core_config, link_list
from vpnhub.infra.security import hash_token, new_session_token
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services import evidence
from vpnhub.services.app_lists import offered
from vpnhub.services.app_notice import app_notice
from vpnhub.services.app_profile import AppProfile, ServerState, is_active
from vpnhub.services.app_provisioning import AppProvisioner, failure_reason
from vpnhub.services.audit import AuditService
from vpnhub.services.auth import AuthService, Identity
from vpnhub.services.devices import DeviceService, add_device
from vpnhub.services.diagnostics import DiagnosticService, ReachReport
from vpnhub.services.direct_sites import direct_sites
from vpnhub.services.help import person_view
from vpnhub.services.hub_addresses import hub_addresses
from vpnhub.services.moves import manage_view

SCHEMA = 1
PAIRING_TTL = 30 * 60
BROWSER_TTL = 3 * 60  # the browser hands the code over at once
CODE_LENGTH = 8
# no 0/O, 1/I/L, and nothing that sounds alike when read over the phone
CODE_ALPHABET = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
PLATFORMS = ("ios", "android", "mac", "windows", "linux")
KIND_APP = "app"
KIND_LINK = "link"
_SEEN_THROTTLE = 60
_CHALLENGE = re.compile(r"[A-Za-z0-9_-]{43}")


@dataclass(frozen=True)
class AppInfo:
    """What the app says about itself when it connects."""

    platform: str
    name: str = ""
    version: str = ""
    os: str = ""


@dataclass(frozen=True)
class AppIdentity:
    device_id: str
    user_id: str
    program: str = OWN


def clean_code(raw: str) -> str:
    return "".join(ch for ch in raw.upper() if ch.isalnum())


def challenge_of(verifier: str) -> str:
    """What the app shows in the browser instead of its secret: S256 of RFC 7636."""
    return base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()


class ClientAppService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings
        self.profiles = AppProfile(uow, settings)
        self.lists = BlocklistStore(settings)
        self.provisioner = AppProvisioner(uow, settings)
        self.diagnostics = DiagnosticService(uow, get_event_bus())

    # ------------------------------------------------------------- pairing ---

    async def create_pairing(
        self, actor: Identity, *, user_id: str | None, name: str, device_id: str | None = None
    ) -> dict:
        """One-time code for the app. Only an administrator may create one for somebody else.

        With `device_id` the app joins that device instead of adding a new one. Other programs there stay as they are.
        """
        now = time.time()
        code = "".join(secrets.choice(CODE_ALPHABET) for _ in range(CODE_LENGTH))
        async with self.uow.transaction() as tx:
            device = await self._existing(tx, actor, device_id)
            user = await self._target(tx, actor, device.user_id if device else user_id)
            await tx.session.execute(delete(m.DevicePairing).where(m.DevicePairing.expires_at < now))
            tx.session.add(
                m.DevicePairing(
                    code_hash=hash_token(code),
                    user_id=user.id,
                    device_name=device.name if device else name.strip()[:120],
                    device_id=device.id if device else None,
                    created_by=actor.id,
                    expires_at=now + PAIRING_TTL,
                )
            )
            return {"code": code, "expiresAt": now + PAIRING_TTL, "userName": user.name}

    async def authorize(self, actor: Identity, *, challenge: str, name: str, platform: str, wait: bool = False) -> dict:
        """The person has signed in to the panel in the browser and lets the app in under their name.

        The code goes back through a link that any app on the phone may catch, so it is bound to the secret
        of the app that asked, and is of no use without it.

        With `wait` nobody gets the code here: the app is on another device, a television, and asks for it itself.
        """
        self._check_platform(platform)
        if not _CHALLENGE.fullmatch(challenge):
            raise BadRequest(key="client.challenge_invalid")
        now = time.time()
        code = secrets.token_urlsafe(32)
        async with self.uow.transaction() as tx:
            user = await self._target(tx, actor, None)
            await tx.session.execute(delete(m.DevicePairing).where(m.DevicePairing.expires_at < now))
            tx.session.add(
                m.DevicePairing(
                    code_hash=hash_token(code),
                    user_id=user.id,
                    device_name=name.strip()[:120],
                    challenge=challenge,
                    waiting=wait,
                    created_by=actor.id,
                    expires_at=now + BROWSER_TTL,
                )
            )
        return {"code": "" if wait else code, "expiresAt": now + BROWSER_TTL}

    async def hand_over(self, verifier: str) -> dict:
        """The code for an app whose person has said yes on another device, see `authorize`. It is given once.

        The code is None while nobody has said yes, and also for a secret that this Hub has never heard of: from
        outside the two look the same. Only the hash is stored, so the code is made here.
        """
        now = time.time()
        code = secrets.token_urlsafe(32)
        async with self.uow.transaction() as tx:
            pairing = (
                await tx.session.scalars(
                    select(m.DevicePairing)
                    .where(
                        m.DevicePairing.challenge == challenge_of(verifier),
                        m.DevicePairing.waiting.is_(True),
                        m.DevicePairing.expires_at > now,
                    )
                    .order_by(m.DevicePairing.expires_at.desc())
                    .limit(1)
                    .with_for_update()
                )
            ).first()
            if pairing is None:
                return {"code": None}
            pairing.code_hash = hash_token(code)
            pairing.waiting = False
            pairing.expires_at = now + BROWSER_TTL
        return {"code": code}

    async def preview(self, raw_code: str, verifier: str = "") -> dict:
        """Whose account the code opens. Does not spend the code. With `verifier` as in `pair`."""
        code = raw_code.strip() if verifier else clean_code(raw_code)
        challenge = challenge_of(verifier) if verifier else None
        async with self.uow.query() as tx:
            pairing = await tx.session.get(m.DevicePairing, hash_token(code))
            user = await tx.users.get(pairing.user_id) if pairing else None
            if (
                pairing is None
                or user is None
                or pairing.challenge != challenge
                or pairing.waiting
                or pairing.expires_at < time.time()
            ):
                raise Unauthorized(key="client.browser_code_invalid" if verifier else "client.code_invalid")
            return {"userName": user.name, "deviceName": pairing.device_name, "expiresAt": pairing.expires_at}

    async def pair(self, raw_code: str, app: AppInfo, verifier: str = "") -> dict:
        """With `verifier` the code is one from the browser, see `authorize`; a wrong pair spends nothing."""
        self._check_platform(app.platform)
        code = raw_code.strip() if verifier else clean_code(raw_code)
        challenge = challenge_of(verifier) if verifier else None
        async with self.uow.transaction() as tx:
            # spent in the same transaction: if the device cannot be added (limit), the code stays valid
            row = (
                await tx.session.execute(
                    delete(m.DevicePairing)
                    .where(
                        m.DevicePairing.code_hash == hash_token(code),
                        m.DevicePairing.challenge == challenge,
                        m.DevicePairing.waiting.is_(False),
                    )
                    .returning(
                        m.DevicePairing.user_id,
                        m.DevicePairing.device_name,
                        m.DevicePairing.expires_at,
                        m.DevicePairing.device_id,
                    )
                )
            ).first()
            if row is None or row[2] < time.time():
                raise Unauthorized(key="client.browser_code_invalid" if verifier else "client.code_invalid")
            user_id, name, _expires_at, device_id = row
            user = await tx.users.get(user_id)
            if user is None or not await is_active(tx, user):
                raise Unauthorized(key="client.user_unavailable")
            device = await tx.devices.get(device_id) if device_id else None
            if device is not None and device.platform != app.platform:
                raise BadRequest(key="client.other_platform", params={"device": device.name})
            method = "browser" if verifier else "code"
            result = await self._connect(tx, user, name or app.name, app, OWN, method=method, device=device)
        self.provisioner.schedule(result["deviceId"])
        return result

    async def login(self, phone: str, password: str, app: AppInfo) -> dict:
        self._check_platform(app.platform)
        async with self.uow.transaction() as tx:
            user = await AuthService.user_by_password(tx, phone, password)
            await AuthService.admit(tx, user)
            result = await self._connect(tx, user, app.name, app, OWN, method="password")
        self.provisioner.schedule(result["deviceId"])
        return result

    async def create_link(
        self,
        actor: Identity,
        *,
        user_id: str | None,
        name: str,
        platform: str,
        device_id: str | None = None,
        program: str = SOME_LINK,
    ) -> dict:
        """Subscription link for a third-party client. The token is shown once and never stored."""
        if not is_kind(program, "link"):
            raise BadRequest(key="config.unknown_program")
        async with self.uow.transaction() as tx:
            device = await self._existing(tx, actor, device_id)
            if device is None:
                self._check_platform(platform)
            user = await self._target(tx, actor, device.user_id if device else user_id)
            app = AppInfo(device.platform if device else platform)
            result = await self._connect(tx, user, name, app, program, method="link", device=device)
        self.provisioner.schedule(result["deviceId"])
        return {"deviceId": result["deviceId"], "path": f"/sub/{result['token']}"}

    async def _target(self, tx: UowTransaction, actor: Identity, user_id: str | None) -> m.User:
        if user_id and user_id != actor.id and actor.kind != "admin":
            raise Forbidden(key="client.for_others_admin_only")
        user: m.User | None = await tx.users.get(user_id or actor.id)
        if user is None or not await is_active(tx, user):
            raise BadRequest(key="client.user_unavailable")
        return user

    async def _existing(self, tx: UowTransaction, actor: Identity, device_id: str | None) -> m.Device | None:
        if not device_id:
            return None
        device: m.Device | None = await tx.devices.get(device_id)
        if device is None or (device.user_id != actor.id and actor.kind != "admin"):
            raise NotFound(key="device.not_found")
        self._check_platform(device.platform)
        return device

    @staticmethod
    async def _left_by_app(tx: UowTransaction, user_id: str, name: str, platform: str) -> m.Device | None:
        """The app was signed out while other programs stayed on the device: it comes back to the same device."""
        found = await tx.session.scalars(
            select(m.Device)
            .where(
                m.Device.user_id == user_id,
                m.Device.name == name,
                m.Device.platform == platform,
                ~exists().where(m.DeviceApp.device_id == m.Device.id, m.DeviceApp.program == OWN),
            )
            .order_by(m.Device.id)
        )
        device: m.Device | None = found.first()
        return device

    @staticmethod
    def _check_platform(platform: str) -> None:
        if platform not in PLATFORMS:
            raise BadRequest(key="client.platform_unknown")

    async def _connect(
        self,
        tx: UowTransaction,
        user: m.User,
        name: str,
        app: AppInfo,
        program: str,
        *,
        method: str,
        device: m.Device | None = None,
    ) -> dict:
        if device is None and program == OWN:
            device = await self._left_by_app(tx, user.id, name.strip()[:120], app.platform)
        if device is None:
            device = await add_device(tx, user.id, name.strip()[:120], app.platform)
        else:  # the same program again: the old token or link stops working, the keys stay
            await tx.session.execute(
                delete(m.DeviceApp).where(m.DeviceApp.device_id == device.id, m.DeviceApp.program == program)
            )
        token = new_session_token()
        tx.session.add(
            m.DeviceApp(
                device_id=device.id,
                program=program,
                kind=KIND_APP if program == OWN else KIND_LINK,
                token_hash=hash_token(token),
                app_version=app.version[:32],
                os_version=app.os[:64],
                connected_at=time.time(),
            )
        )
        self._audit(tx, user, device, audit_types.DEVICE_CONNECT, method=method, program=program)
        return {"token": token, "deviceId": device.id}

    @staticmethod
    def _audit(tx: UowTransaction, user: m.User, device: m.Device, type_: str, **meta: str) -> None:
        AuditService.record_tx(
            tx,
            actor=Identity("user", user.id, user.name, user.phone, "member"),
            type=type_,
            target_kind="device",
            target_id=device.id,
            meta={"device": device.name, "platform": device.platform, **meta},
        )

    # -------------------------------------------------------- device token ---

    async def resolve(self, token: str, kind: str, *, version: str = "", os: str = "") -> AppIdentity:
        """Device behind the token. Blocked users and deleted devices lose access at once."""
        now = time.time()
        async with self.uow.transaction() as tx:
            app = (
                (
                    await tx.session.scalars(
                        select(m.DeviceApp).where(m.DeviceApp.token_hash == hash_token(token), m.DeviceApp.kind == kind)
                    )
                ).one_or_none()
                if token
                else None
            )
            device = await tx.devices.get(app.device_id) if app else None
            if app is None or device is None or not await is_active(tx, await tx.users.get(device.user_id)):
                raise Unauthorized(key="client.device_disconnected")
            if app.last_seen_at is None or now - app.last_seen_at > _SEEN_THROTTLE:
                app.last_seen_at = now
            if version and version[:32] != app.app_version:
                app.app_version = version[:32]
            if os and os[:64] != app.os_version:
                app.os_version = os[:64]
            return AppIdentity(device.id, device.user_id, app.program)

    async def disconnect(self, ident: AppIdentity) -> None:
        """The app leaves this Hub: its keys on the servers go, and the device too when nothing else is on it."""
        await DeviceService(self.uow, self.settings).leave(ident.user_id, ident.device_id, ident.program)
        async with self.uow.transaction() as tx:
            user = await tx.users.get(ident.user_id)
            if user is not None:
                AuditService.record_tx(
                    tx,
                    actor=Identity("user", user.id, user.name, user.phone, "member"),
                    type=audit_types.DEVICE_DISCONNECT,
                    target_kind="device",
                    target_id=ident.device_id,
                )

    # ------------------------------------------------------------- profile ---

    async def _views(self, tx: UowTransaction, ident: AppIdentity) -> tuple[m.Device, list[ServerState], list[str]]:
        device = await tx.devices.get(ident.device_id)
        if device is None:
            raise NotFound(key="device.not_found")
        views = await self.profiles.inspect(tx, device, ident.program, failure_reason(device.id, ident.program))
        return device, views, await direct_sites(tx)

    async def profile(self, ident: AppIdentity, reach: str = "") -> tuple[dict[str, Any], str]:
        """(profile, etag). Reads only the database: servers are never contacted from here.

        `revision` covers what the VPN core depends on, so the app reconnects only when it changes: a new name
        of a server must not break a call. The ETag covers everything, traffic counters included.

        reach: what the app says about the servers. It counts only when the app works with these very settings:
        a word about the old address of a server says nothing about the new one.
        """
        async with self.uow.query() as tx:
            device, views, sites = await self._views(tx, ident)
            lists = await offered(tx, self.lists)
            asked = person_view(await tx.session.get(m.HelpRequest, device.id))
            notice, addresses = await app_notice(tx), await hub_addresses(tx, self.settings)
            manage = await manage_view(tx, device)
        running = [
            [view.server.id, conn.spec.id, conn.core]
            for view in views
            for conn in view.connections
            if conn.core is not None
        ]
        revision = _digest({"connections": running, "directSites": sites})
        report = ReachReport.read(reach)
        if report is not None and report.rev == revision:
            allowed = {view.server.id: {conn.spec.id for conn in view.connections} for view in views}
            await self.diagnostics.reach(ident.device_id, allowed, report)
        async with self.uow.query() as tx:
            seen = await evidence.sightings(tx.session, [view.server.id for view in views])
        profile = {
            "schema": SCHEMA,
            "revision": revision,
            "device": {"id": device.id, "name": device.name},
            "directSites": sites,
            "lists": lists,
            "notice": notice,
            "addresses": addresses,
            # the key itself tells the app that this Hub takes requests for help
            "help": {"request": asked},
            "manage": manage,
            "servers": [
                {
                    "id": view.server.id,
                    "name": view.server.name,
                    "location": view.server.location,
                    "state": view.state,
                    "reason": view.reason,
                    "connections": [
                        {"proto": conn.spec.id, "state": conn.state, "reason": conn.reason, "core": conn.core}
                        for conn in view.connections
                    ],
                    "usage": {"used": view.used, "limit": view.limit},
                    # kinds of network where the family's devices cannot reach it: the app tries it last there
                    "blockedOn": evidence.blocked_on(view.server, seen.get(view.server.id, [])),
                    # and the settings that have helped there where the usual ones do not work: the app tries them first
                    "helped": evidence.helped(seen.get(view.server.id, [])),
                }
                for view in views
            ],
        }
        return profile, _digest(profile)

    async def subscription(self, ident: AppIdentity, *, as_links: bool = False) -> tuple[str, dict[str, str]]:
        """The config and the headers that the programs show next to it.

        Clash Mi, FlClash and Clash Verge take a Clash config; `as_links` is a list of links for INCY.
        """
        async with self.uow.query() as tx:
            _device, views, sites = await self._views(tx, ident)
            if as_links:
                lines = [
                    (view.server.name, [(c.spec, c.artifact) for c in view.connections if c.artifact is not None])
                    for view in views
                ]
                return link_list.subscription(lines, sites), self._about_link(views)
            servers = [
                (view.server.name, [(c.spec.label, c.core) for c in view.connections if c.core is not None])
                for view in views
            ]
            user = await tx.session.get(m.User, ident.user_id)
            lang: Lang = "en" if user is not None and user.lang == "en" else "ru"
            return core_config.subscription(servers, sites, lang), self._about_link(views)

    def _about_link(self, views: list[ServerState]) -> dict[str, str]:
        headers = {"Profile-Title": "VPN Hub"}
        panel = self.settings.base_url
        if panel.isascii() and urlsplit(panel).hostname not in (None, "localhost", "127.0.0.1"):
            headers["Profile-Web-Page-Url"] = panel
        # Each server has its own limit, the programs have one line for all of them. "Of 0" would mean no limit, or
        # nothing at all, so then there is no line.
        limits = [view.limit for view in views if view.limit]
        if limits and len(limits) == len(views):
            upload, download = sum(view.received for view in views), sum(view.sent for view in views)
            headers["Subscription-Userinfo"] = f"upload={upload}; download={download}; total={sum(limits)}"
        return headers


def _digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False).encode()).hexdigest()[:32]
