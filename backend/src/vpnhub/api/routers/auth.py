"""Роутеры авторизации и первичной настройки."""

from __future__ import annotations

from typing import Any, Literal
from urllib.parse import urlparse

from fastapi import APIRouter, Depends, File, Form, Request, Response, UploadFile
from fastapi.responses import RedirectResponse
from pydantic import BaseModel, ConfigDict, Field
from pydantic.alias_generators import to_camel

from vpnhub.api.config import get_settings
from vpnhub.api.deps import (
    COOKIE,
    clear_session_cookie,
    client_meta,
    current_identity,
    rate_limit,
    require_user,
    service,
    set_session_cookie,
)
from vpnhub.core.errors import BadRequest, Forbidden, Unauthorized
from vpnhub.core.i18n import resolve_lang, translate
from vpnhub.services.auth import AuthService, Identity
from vpnhub.services.backups import BackupService
from vpnhub.services.groups import GroupService
from vpnhub.services.moves import MoveService
from vpnhub.services.passkeys import PasskeyService
from vpnhub.services.servers import ServerService

router = APIRouter(prefix="/api/v1", tags=["auth"])


class RegisterIn(BaseModel):
    name: str = ""
    phone: str = ""
    password: str = ""
    password2: str = ""


class LoginIn(BaseModel):
    phone: str = ""
    password: str = ""


class ChangePasswordIn(BaseModel):
    current: str = ""
    new: str = ""


class PanelSettingsIn(BaseModel):
    """Меняется только то, что прислали."""

    model_config = ConfigDict(alias_generator=to_camel)
    menu_role_switch: bool | None = None
    theme: Literal["system", "light", "dark"] | None = None
    lang: Literal["ru", "en"] | None = None
    finance_currency: str | None = Field(default=None, pattern=r"^[A-Z]{3,8}$")


class PasskeyVerifyIn(BaseModel):
    challengeId: str = ""  # noqa: N815 — JSON-ключ фронтенда
    credential: dict[str, Any] = Field(default_factory=dict)


class PasskeyRenameIn(BaseModel):
    name: str = ""


class SetupIn(BaseModel):
    name: str = ""
    phone: str = ""
    password: str = ""
    password2: str = ""
    masterKey: str = ""  # noqa: N815 — поле совпадает с JSON-ключом фронтенда (мастер-ключ восстановления)


async def build_me(request: Request, ident: Identity) -> dict:
    moves: MoveService = await request.app.state.dishka_container.get(MoveService)
    role = "owner"
    if ident.kind == "user":
        servers: ServerService = await request.app.state.dishka_container.get(ServerService)
        groups: GroupService = await request.app.state.dishka_container.get(GroupService)
        has = bool(await servers.list(ident.id)) or bool(await groups.list(ident.id))
        role = "owner" if has else "member"
    return {
        "id": ident.id,
        "kind": ident.kind,
        "name": ident.name,
        "phone": ident.phone,
        "isAdmin": ident.kind == "admin",
        "role": role,
        "menuRoleSwitch": ident.menu_role_switch,
        "theme": ident.theme,
        "lang": ident.lang,
        "financeCurrency": ident.finance_currency,
        "onComputer": get_settings().on_computer,
        "moved": await moves.about() if ident.kind == "admin" else None,
    }


@router.get("/setup/status")
async def setup_status(auth: AuthService = Depends(service(AuthService))) -> dict:
    # keyFromEnv: ключ задан через VPNHUB_BACKUP_KEY → вводить его в форме не нужно
    return {
        "needed": await auth.setup_needed(),
        "keyFromEnv": bool(auth.settings.master_key),
        "onComputer": auth.settings.on_computer,
    }


@router.post("/setup/admin", dependencies=[Depends(rate_limit("setup", 5, 600))])
async def setup_admin(
    body: SetupIn,
    request: Request,
    response: Response,
    auth: AuthService = Depends(service(AuthService)),
    backups: BackupService = Depends(service(BackupService)),
) -> dict:
    key_from_env = bool(backups.settings.master_key)
    if not key_from_env:
        if not body.masterKey:
            raise BadRequest(key="authApi.master_key_required")
        if len(body.masterKey) < 8:
            raise BadRequest(key="authApi.master_key_too_short")
    ip, ua = client_meta(request)
    token = await auth.create_first_admin(body.name, body.phone, body.password, body.password2, ip=ip, ua=ua)
    set_session_cookie(response, token, request=request)
    if not key_from_env:
        await backups.set_key(body.masterKey)
    ident = await auth.resolve(token)
    assert ident is not None
    return await build_me(request, ident)


@router.post("/setup/restore", dependencies=[Depends(rate_limit("restore", 5, 600))])
async def setup_restore(
    file: UploadFile = File(...),
    key: str = Form(...),
    auth: AuthService = Depends(service(AuthService)),
    backups: BackupService = Depends(service(BackupService)),
) -> dict:
    """Развернуть систему из существующего бэкапа (только пока система не настроена)."""
    if not await auth.setup_needed():
        raise Forbidden(key="authApi.system_already_configured")
    await backups.restore_from_bytes(await file.read(), key)
    return {"ok": True}


@router.get("/auth/entry", include_in_schema=False)
async def enter(
    request: Request,
    until: int,
    nonce: str,
    sign: str,
    to: str = "/",
    auth: AuthService = Depends(service(AuthService)),
) -> Response:
    """A link that the app opens for the owner of a hub on the same computer. An old one leads to the panel as it is."""
    place = urlparse(to)
    if place.scheme or place.netloc or to.startswith("//") or "\\" in to:  # only a page of this hub
        to = "/"
    ip, ua = client_meta(request)
    name = translate("auth.owner", resolve_lang(request.headers.get("accept-language")))
    try:
        token = await auth.enter(until, nonce, to, sign, name=name, ip=ip, ua=ua)
    except Unauthorized:
        return RedirectResponse("/", status_code=303)
    response = RedirectResponse(to, status_code=303)
    set_session_cookie(response, token, request=request)
    return response


@router.post("/auth/register", dependencies=[Depends(rate_limit("register", 5, 600))])
async def register(
    body: RegisterIn,
    auth: AuthService = Depends(service(AuthService)),
) -> dict:
    # Номер не подтверждается по SMS — новая учётка создаётся в статусе pending
    # и активируется администратором (или автоматически при наличии приглашения).
    await auth.register(body.name, body.phone, body.password, body.password2)
    return {"ok": True}


@router.post("/auth/login", dependencies=[Depends(rate_limit("login", 10, 300))])
async def login(
    body: LoginIn,
    request: Request,
    response: Response,
    auth: AuthService = Depends(service(AuthService)),
) -> dict:
    ip, ua = client_meta(request)
    token = await auth.login(body.phone, body.password, ip=ip, ua=ua)
    set_session_cookie(response, token, request=request)
    ident = await auth.resolve(token)
    assert ident is not None
    return await build_me(request, ident)


# ---- ключи доступа (passkeys, WebAuthn) ----


@router.get("/auth/passkeys/config")
async def passkeys_config(svc: PasskeyService = Depends(service(PasskeyService))) -> dict:
    return svc.config()


@router.post("/auth/passkeys/login/options", dependencies=[Depends(rate_limit("passkey-options", 30, 300))])
async def passkey_login_options(auth: AuthService = Depends(service(AuthService))) -> dict:
    return await auth.passkey_login_options()


@router.post("/auth/passkeys/login", dependencies=[Depends(rate_limit("login", 10, 300))])
async def passkey_login(
    body: PasskeyVerifyIn,
    request: Request,
    response: Response,
    auth: AuthService = Depends(service(AuthService)),
) -> dict:
    ip, ua = client_meta(request)
    token = await auth.passkey_login(body.challengeId, body.credential, ip=ip, ua=ua)
    set_session_cookie(response, token, request=request)
    ident = await auth.resolve(token)
    assert ident is not None
    return await build_me(request, ident)


@router.get("/auth/passkeys")
async def list_passkeys(
    ident: Identity = Depends(require_user), svc: PasskeyService = Depends(service(PasskeyService))
) -> list[dict]:
    return await svc.list(ident.id)


@router.post("/auth/passkeys/register/options", dependencies=[Depends(rate_limit("passkey-options", 30, 300))])
async def passkey_register_options(
    ident: Identity = Depends(require_user), svc: PasskeyService = Depends(service(PasskeyService))
) -> dict:
    return await svc.registration_options(ident.id)


@router.post("/auth/passkeys/register", dependencies=[Depends(rate_limit("passkey-register", 10, 300))])
async def passkey_register(
    body: PasskeyVerifyIn,
    request: Request,
    ident: Identity = Depends(require_user),
    svc: PasskeyService = Depends(service(PasskeyService)),
) -> dict:
    _, ua = client_meta(request)
    return await svc.register(ident, body.challengeId, body.credential, ua=ua)


@router.patch("/auth/passkeys/{pid}")
async def rename_passkey(
    pid: str,
    body: PasskeyRenameIn,
    ident: Identity = Depends(require_user),
    svc: PasskeyService = Depends(service(PasskeyService)),
) -> dict:
    return await svc.rename(ident.id, pid, body.name)


@router.delete("/auth/passkeys/{pid}")
async def delete_passkey(
    pid: str, ident: Identity = Depends(require_user), svc: PasskeyService = Depends(service(PasskeyService))
) -> dict:
    await svc.delete(ident, pid)
    return {"ok": True}


@router.post("/auth/change-password", dependencies=[Depends(rate_limit("change-password", 10, 300))])
async def change_password(
    body: ChangePasswordIn,
    request: Request,
    ident: Identity = Depends(require_user),
    auth: AuthService = Depends(service(AuthService)),
) -> dict:
    await auth.change_password(ident.id, body.current, body.new, request.cookies.get(COOKIE))
    return {"ok": True}


@router.get("/auth/sessions")
async def list_sessions(
    request: Request,
    ident: Identity = Depends(require_user),
    auth: AuthService = Depends(service(AuthService)),
) -> list[dict]:
    return await auth.list_sessions(request.cookies.get(COOKIE), ident.id)


@router.delete("/auth/sessions/{sid}")
async def revoke_session(
    sid: str,
    request: Request,
    ident: Identity = Depends(require_user),
    auth: AuthService = Depends(service(AuthService)),
) -> dict:
    await auth.revoke_session(request.cookies.get(COOKIE), ident.id, sid)
    return {"ok": True}


@router.post("/auth/sessions/revoke-others")
async def revoke_other_sessions(
    request: Request,
    ident: Identity = Depends(require_user),
    auth: AuthService = Depends(service(AuthService)),
) -> dict:
    n = await auth.revoke_others(request.cookies.get(COOKIE), ident.id)
    return {"ok": True, "revoked": n}


@router.post("/auth/logout")
async def logout(request: Request, response: Response, auth: AuthService = Depends(service(AuthService))) -> dict:
    await auth.logout(request.cookies.get("vpnhub_session"))
    clear_session_cookie(response)
    return {"ok": True}


@router.get("/auth/me")
async def me(request: Request) -> dict | None:
    ident = await current_identity(request)
    if not ident:
        return None
    return await build_me(request, ident)


@router.patch("/auth/me")
async def change_panel_settings(
    body: PanelSettingsIn,
    ident: Identity = Depends(require_user),
    auth: AuthService = Depends(service(AuthService)),
) -> dict:
    await auth.change_panel_settings(ident.id, body.model_dump(exclude_none=True))
    return {"ok": True}
