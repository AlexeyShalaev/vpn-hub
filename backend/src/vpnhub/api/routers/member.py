"""Роутеры участника: «доступно мне», устройства, получение конфигов."""

from __future__ import annotations

from typing import Any

from fastapi import APIRouter, Body, Depends, Request

from vpnhub.api.deps import client_meta, require_user, service
from vpnhub.services.auth import Identity
from vpnhub.services.configs import ConfigService
from vpnhub.services.devices import DeviceService
from vpnhub.services.groups import GroupService
from vpnhub.services.me import MeService
from vpnhub.services.telegram_proxy import TelegramProxyService

router = APIRouter(prefix="/api/v1", tags=["member"])


@router.get("/groups/by-token/{token}")
async def group_by_token(
    token: str, _: Identity = Depends(require_user), svc: GroupService = Depends(service(GroupService))
) -> dict:
    return await svc.peek_by_token(token)


@router.post("/groups/join/{token}")
async def join_group(
    token: str, ident: Identity = Depends(require_user), svc: GroupService = Depends(service(GroupService))
) -> dict:
    return await svc.join(ident.id, ident.name, token)


@router.get("/me/available")
async def available(
    ident: Identity = Depends(require_user), svc: MeService = Depends(service(MeService))
) -> list[dict]:
    return await svc.available(ident.id)


@router.get("/me/here")
async def here(
    request: Request, ident: Identity = Depends(require_user), svc: MeService = Depends(service(MeService))
) -> dict:
    ip, _ = client_meta(request)
    return await svc.here(ident.id, ip)


@router.get("/me/usage")
async def my_usage(ident: Identity = Depends(require_user), svc: MeService = Depends(service(MeService))) -> list[dict]:
    return await svc.usage(ident.id)


@router.get("/me/telegram")
async def my_telegram(
    ident: Identity = Depends(require_user), svc: TelegramProxyService = Depends(service(TelegramProxyService))
) -> list[dict]:
    """Servers with a proxy for Telegram that are open to me. The links themselves are not here."""
    return await svc.mine(ident.id)


@router.post("/me/telegram/{sid}")
async def connect_telegram(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: TelegramProxyService = Depends(service(TelegramProxyService)),
) -> dict:
    """My own link: tg:// for the app, https://t.me/ to send. The first call makes it. The link is a secret."""
    return await svc.connect(ident.id, sid)


@router.get("/me/devices")
async def list_devices(
    ident: Identity = Depends(require_user), svc: DeviceService = Depends(service(DeviceService))
) -> list[dict]:
    return await svc.list(ident.id)


@router.get("/me/devices/limit")
async def device_limit(
    ident: Identity = Depends(require_user), svc: DeviceService = Depends(service(DeviceService))
) -> dict:
    return await svc.limit_info(ident.id)


@router.post("/me/devices")
async def add_device(
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: DeviceService = Depends(service(DeviceService)),
) -> dict:
    return await svc.create(ident.id, body.get("name", ""), body.get("platform", "ios"))


@router.delete("/me/devices/{did}")
async def remove_device(
    did: str, ident: Identity = Depends(require_user), svc: DeviceService = Depends(service(DeviceService))
) -> dict:
    await svc.delete(ident.id, did)
    return {"ok": True}


@router.post("/me/devices/{did}/disconnect")
async def disconnect_program(
    did: str,
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: DeviceService = Depends(service(DeviceService)),
) -> dict:
    """One program of the device: its keys stop working, the other programs there go on."""
    await svc.disconnect(ident.id, did, str(body.get("program", "")))
    return {"ok": True}


@router.post("/configs")
async def gen_config(
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: ConfigService = Depends(service(ConfigService)),
) -> dict:
    # peek=true: список протоколов/приложений для выбора БЕЗ провижининга (модалка выдачи конфига)
    return await svc.generate(
        ident.id,
        body.get("serverId", ""),
        body.get("vpn", ""),
        body.get("deviceId"),
        body.get("proto"),
        bool(body.get("peek", False)),
        bool(body.get("bundle", True)),
        str(body.get("program", "")),
    )


@router.post("/configs/install")
async def install_config(
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: ConfigService = Depends(service(ConfigService)),
) -> dict:
    return await svc.install(
        ident.id,
        body.get("serverId", ""),
        body.get("vpn", ""),
        body.get("deviceId", ""),
        body.get("proto"),
        bool(body.get("bundle", True)),
        str(body.get("program", "")),
    )


@router.post("/configs/remove")
async def remove_config(
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: ConfigService = Depends(service(ConfigService)),
) -> dict:
    return await svc.remove(
        ident.id,
        body.get("serverId", ""),
        body.get("vpn", ""),
        body.get("deviceId", ""),
        body.get("proto"),
        str(body.get("program", "")),
    )
