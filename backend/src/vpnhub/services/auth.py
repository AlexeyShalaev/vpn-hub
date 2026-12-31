"""Авторизация: регистрация, вход, сессии, bootstrap первого админа."""

from __future__ import annotations

import contextlib
import hmac
import json
import time
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import Any

from vpnhub.api.config import Settings
from vpnhub.common.serializers import session_to_dict
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, NotFound, Unauthorized
from vpnhub.infra import webauthn
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.security import (
    hash_password,
    hash_token,
    is_valid_phone,
    new_session_token,
    normalize_phone,
    validate_password,
    verify_password,
)
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.groups import bind_invites
from vpnhub.services.limits import SETTING_DEFAULT_DEVICES

ENTRY_TTL = 120
_SEEN_THROTTLE = 60  # не чаще раза в минуту обновляем «последняя активность» сессии

# Заглушка-хеш для входа постоянного времени: argon2-verify прогоняется даже когда телефон
# не найден — иначе по времени ответа отличить «нет такого телефона» от «неверный пароль».
_DUMMY_PASSWORD_HASH = hash_password("vpnhub-timing-equalizer")


@dataclass
class Identity:
    kind: str  # admin|user
    id: str
    name: str
    phone: str
    role: str  # owner|member (для user → member; admin → owner)
    # настройки панели; None — ещё не выбирали
    menu_role_switch: bool | None = None
    theme: str | None = None
    lang: str | None = None
    finance_currency: str | None = None


PANEL_SETTINGS = ("menu_role_switch", "theme", "lang", "finance_currency")


def _identity(kind: str, role: str, user: m.User) -> Identity:
    return Identity(kind, user.id, user.name, user.phone, role, **{key: getattr(user, key) for key in PANEL_SETTINGS})


class AuthService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings
        self._entered: dict[str, float] = {}  # links that have been used, until they would be too old anyway

    async def setup_needed(self) -> bool:
        async with self.uow.query() as tx:
            return (await tx.admins.count()) == 0 and not self.settings.admin_phone and not self.settings.on_computer

    async def create_first_admin(
        self, name: str, phone: str, password: str, password2: str = "", *, ip: str | None = None, ua: str | None = None
    ) -> str:
        np = normalize_phone(phone)
        if not name or not np or not password:
            raise BadRequest(key="auth.fill_name_phone_password")
        if not is_valid_phone(phone):
            raise BadRequest(key="auth.invalid_phone")
        validate_password(password)
        if password != password2:
            raise BadRequest(key="auth.passwords_mismatch")
        async with self.uow.transaction() as tx:
            if (await tx.admins.count()) > 0 or self.settings.on_computer:
                raise BadRequest(key="auth.admin_already_created")
            if await tx.users.by_phone(np):
                raise BadRequest(key="auth.phone_already_registered")
            # админ — это обычный пользователь + запись-признак в admins
            user = m.User(phone=np, name=name, password_hash=hash_password(password), status="active")
            tx.users.add(user)
            await tx.session.flush()
            tx.admins.add(m.Admin(user_id=user.id))
            return await self._make_session(tx, "admin", user.id, ip, ua)

    async def register(self, name: str, phone: str, password: str, password2: str) -> None:
        np = normalize_phone(phone)
        if not name or not np or not password:
            raise BadRequest(key="auth.fill_name_phone_password")
        if not is_valid_phone(phone):
            raise BadRequest(key="auth.invalid_phone")
        validate_password(password)
        if password != password2:
            raise BadRequest(key="auth.passwords_mismatch")
        async with self.uow.transaction() as tx:
            # админы тоже лежат в users, так что одной проверки достаточно
            if await tx.users.by_phone(np):
                raise BadRequest(key="auth.phone_already_registered")
            user = m.User(phone=np, name=name, password_hash=hash_password(password), status="pending")
            tx.users.add(user)
            await tx.session.flush()
            # приглашённого владельцем подтверждать не нужно — сразу активен
            if await bind_invites(tx, user):
                user.status = "active"

    async def login(self, phone: str, password: str, *, ip: str | None = None, ua: str | None = None) -> str:
        async with self.uow.transaction() as tx:
            return await self._finish_login(tx, await self.user_by_password(tx, phone, password), ip, ua)

    async def enter(
        self, until: int, nonce: str, to: str, sign: str, *, name: str, ip: str | None = None, ua: str | None = None
    ) -> str:
        """The app on the same computer lets its person in, see app/core/athome. A link works once, for two minutes.

        The first time there is nobody yet, so the owner is made here. They have neither a phone nor a password: a hub
        that only one computer reaches needs none, and they are asked for when it moves to a server.
        """
        key, now = self.settings.entry_key, time.time()
        ours = hmac.new(key.encode(), f"{until}\n{nonce}\n{to}".encode(), "sha256").hexdigest()
        good = bool(key) and hmac.compare_digest(ours.encode(), sign.encode()) and now < until <= now + ENTRY_TTL
        if not good or nonce in self._entered:
            raise Unauthorized(key="auth.entry_expired")
        self._entered = {one: end for one, end in self._entered.items() if end > now} | {nonce: until}
        async with self.uow.transaction() as tx:
            user = await tx.admins.first()
            if user is None:
                user = m.User(phone="", name=name, password_hash=hash_password(new_session_token()), status="active")
                tx.users.add(user)
                await tx.session.flush()
                tx.admins.add(m.Admin(user_id=user.id))
                # relatives have no accounts here, so all their devices are among those of the owner
                await tx.settings.set_value(SETTING_DEFAULT_DEVICES, "50")
            return await self._make_session(tx, "admin", user.id, ip, ua)

    @staticmethod
    async def user_by_password(tx: UowTransaction, phone: str, password: str) -> m.User:
        np = normalize_phone(phone)
        if not np or not password:
            raise BadRequest(key="auth.enter_phone_password")
        user = await tx.users.by_phone(np)
        # verify() всегда, даже без пользователя (заглушка-хеш) → постоянное время ответа.
        password_ok = verify_password(user.password_hash if user else _DUMMY_PASSWORD_HASH, password)
        if not user or not password_ok:
            raise Unauthorized(key="auth.invalid_credentials")
        return user

    @staticmethod
    async def admit(tx: UowTransaction, user: m.User) -> str:
        """Можно ли этому пользователю войти → admin|user. Общее для панели и приложения."""
        if await tx.admins.is_admin(user.id):
            return "admin"
        if user.status == "blocked":
            raise Unauthorized(key="auth.account_blocked")
        # подхватить приглашения, появившиеся после регистрации или отложенные защитой сервера
        if await bind_invites(tx, user) and user.status == "pending":
            user.status = "active"
        if user.status == "pending":
            raise Unauthorized(key="auth.account_pending")
        return "user"

    async def _finish_login(
        self, tx: UowTransaction, user: m.User, ip: str | None, ua: str | None, method: str | None = None
    ) -> str:
        """Общие правила входа после проверки учётных данных (пароль или ключ доступа)."""
        kind = await self.admit(tx, user)
        token = await self._make_session(tx, kind, user.id, ip, ua)
        self._audit_login(tx, kind, user, ip, method)
        return token

    # ---- вход по ключу доступа (passkey, WebAuthn) ----

    def _rp(self) -> webauthn.RelyingParty:
        rp = webauthn.relying_party(self.settings.base_url)
        if rp is None:
            raise BadRequest(key="passkey.unavailable")
        return rp

    async def passkey_login_options(self) -> dict:
        """Параметры navigator.credentials.get() для входа без логина (discoverable credentials)."""
        rp = self._rp()
        async with self.uow.transaction() as tx:
            challenge_id, challenge = await tx.webauthn_challenges.issue("login", webauthn.LOGIN_TTL)
        return {"challengeId": challenge_id, "publicKey": webauthn.authentication_options(rp, challenge=challenge)}

    async def passkey_login(
        self, challenge_id: str, credential: dict, *, ip: str | None = None, ua: str | None = None
    ) -> str:
        rp = self._rp()
        parsed = webauthn.parse_assertion(credential)
        # Челлендж сжигаем отдельной транзакцией ДО проверки: и удачная, и неудачная попытка его
        # расходуют, повтор того же ответа (replay) упрётся в пустую строку.
        async with self.uow.transaction() as tx:
            row = await tx.webauthn_challenges.consume(challenge_id) if challenge_id else None
        if row is None or row[1] != "login" or row[3] < time.time():
            raise Unauthorized(key="passkey.challenge_expired")
        async with self.uow.transaction() as tx:
            pk = await tx.passkeys.by_credential_id(bytes(parsed.raw_id))
            if pk is None or not webauthn.user_handle_matches(parsed, pk.user_id):
                raise Unauthorized(key="passkey.unknown_credential")
            verified = webauthn.verify_assertion(rp, parsed, row[0], public_key=pk.public_key, sign_count=pk.sign_count)
            user = await tx.users.get(pk.user_id)
            if user is None:
                raise Unauthorized(key="passkey.unknown_credential")
            pk.sign_count = verified.new_sign_count
            pk.backed_up = verified.backed_up
            pk.last_used_at = time.time()
            return await self._finish_login(tx, user, ip, ua, method="passkey")

    @staticmethod
    def _audit_login(tx: UowTransaction, kind: str, user: m.User, ip: str | None, method: str | None = None) -> None:
        """Записать событие входа в той же транзакции (актор = сам пользователь)."""
        # actor_id == user.id → owner увидит собственные login-события даже без owner_user_id
        meta: dict[str, str] = {}
        if ip:
            meta["ip"] = ip
        if method:
            meta["method"] = method
        tx.audit.add_event(
            at=time.time(),
            actor_kind=kind,
            actor_id=user.id,
            actor_name=user.name,
            type_=audit_types.AUTH_LOGIN,
            meta_json=json.dumps(meta, ensure_ascii=False) if meta else None,
        )

    async def _make_session(
        self, tx: UowTransaction, kind: str, subject_id: str, ip: str | None = None, ua: str | None = None
    ) -> str:
        token = new_session_token()
        expires = time.time() + self.settings.session_ttl_days * 86400
        tx.sessions.add(
            m.Session(
                id=hash_token(token),
                subject_kind=kind,
                subject_id=subject_id,
                expires_at=expires,
                ip=ip,
                user_agent=(ua or "")[:500] or None,
            )
        )
        return token

    def _touch(self, sess: m.Session) -> None:
        """Обновить «последняя активность» сессии (throttled), не роняя запрос при сбое."""
        with contextlib.suppress(Exception):
            if not sess.updated_at or time.time() - sess.updated_at.timestamp() > _SEEN_THROTTLE:
                sess.updated_at = datetime.now(UTC)

    async def resolve(self, token: str | None) -> Identity | None:
        if not token:
            return None
        async with self.uow.transaction() as tx:
            sess = await tx.sessions.get(hash_token(token))
            if not sess or sess.expires_at < time.time():
                return None
            self._touch(sess)
            if sess.subject_kind == "admin":
                admin = await tx.admins.get(sess.subject_id)
                if not admin or not admin.user:
                    return None
                return _identity("admin", "owner", admin.user)
            user = await tx.users.get(sess.subject_id)
            if not user or user.status != "active":
                return None
            return _identity("user", "member", user)

    async def logout(self, token: str | None) -> None:
        if not token:
            return
        async with self.uow.transaction() as tx:
            sess = await tx.sessions.get(hash_token(token))
            if sess:
                await tx.session.delete(sess)

    async def change_panel_settings(self, user_id: str, changes: dict[str, Any]) -> None:
        """Настройки панели хранятся у человека, а не в браузере: они одни на всех его устройствах."""
        async with self.uow.transaction() as tx:
            user = await tx.users.get(user_id)
            if user is None:
                raise NotFound(key="auth.session_not_found")
            for key in PANEL_SETTINGS:
                if key in changes:
                    setattr(user, key, changes[key])

    # ---- управление сессиями (устройствами) ----

    async def list_sessions(self, token: str | None, subject_id: str) -> list[dict]:
        current_id = hash_token(token) if token else ""
        async with self.uow.query() as tx:
            rows = await tx.sessions.for_subject(subject_id)
            live = [s for s in rows if s.expires_at >= time.time()]
            # сначала этот вход, потом недавние: старые и забытые оказываются внизу
            live.sort(key=lambda s: (s.id == current_id, s.updated_at), reverse=True)
            return [session_to_dict(s, s.id == current_id) for s in live]

    async def revoke_session(self, token: str | None, subject_id: str, session_id: str) -> None:
        async with self.uow.transaction() as tx:
            sess = await tx.sessions.get(session_id)
            if not sess or sess.subject_id != subject_id:
                raise NotFound(key="auth.session_not_found")
            await tx.session.delete(sess)

    async def revoke_others(self, token: str | None, subject_id: str) -> int:
        current_id = hash_token(token) if token else None
        async with self.uow.transaction() as tx:
            return await tx.sessions.delete_for_subject(subject_id, except_id=current_id)

    async def change_password(self, user_id: str, current_password: str, new_password: str, token: str | None) -> None:
        """Смена пароля самим пользователем: проверяем старый, применяем политику, гасим прочие сессии."""
        validate_password(new_password)
        async with self.uow.transaction() as tx:
            user = await tx.users.get(user_id)
            if not user or not verify_password(user.password_hash, current_password):
                raise BadRequest(key="auth.current_password_incorrect")
            user.password_hash = hash_password(new_password)
            # оставляем только текущую сессию
            await tx.sessions.delete_for_subject(user_id, except_id=hash_token(token) if token else None)
