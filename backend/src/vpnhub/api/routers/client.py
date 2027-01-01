"""API of the VPN Hub app, and subscription links for third-party clients.

The device token goes in `Authorization: Bearer` and is accepted only here: the rest of the API knows
only the panel's cookie session, and the panel session does not open a profile.
"""

from __future__ import annotations

import asyncio
import logging
from typing import Any

from fastapi import APIRouter, Depends, File, Form, Request, UploadFile
from fastapi.responses import JSONResponse, PlainTextResponse, Response, StreamingResponse
from pydantic import BaseModel, Field
from starlette.types import Receive, Scope, Send

from vpnhub.api.deps import client_meta, rate_limit, require_admin, require_user, service
from vpnhub.common.programs import SOME_LINK
from vpnhub.infra.app_files import APP_FILES, AppFile, open_app_file
from vpnhub.services.app_lists import AppListService
from vpnhub.services.app_notice import NoticeService
from vpnhub.services.auth import Identity
from vpnhub.services.client_apps import KIND_APP, KIND_LINK, AppIdentity, AppInfo, ClientAppService
from vpnhub.services.direct_sites import DirectSiteService
from vpnhub.services.help import TEXT, HelpService
from vpnhub.services.hub_addresses import HubAddressService
from vpnhub.services.moves import MoveService
from vpnhub.services.route_choices import RouteChoiceService

router = APIRouter(prefix="/api/v1/client", tags=["client"])
links_router = APIRouter(tags=["client"])

API_LEVEL = 1
_PRIVATE = {"Cache-Control": "private, no-store"}
_FILE_SECONDS = 15 * 60
logger = logging.getLogger("vpnhub.client")
Apps = Depends(service(ClientAppService))
Notices = Depends(service(NoticeService))
Addresses = Depends(service(HubAddressService))
Moves = Depends(service(MoveService))


class PairingIn(BaseModel):
    userId: str | None = None  # noqa: N815 — JSON field name
    name: str = Field("", max_length=120)
    deviceId: str | None = None  # noqa: N815 — a device that already exists


class LinkIn(PairingIn):
    platform: str = "ios"
    program: str = Field(SOME_LINK, max_length=24)


class CodeIn(BaseModel):
    code: str = Field("", max_length=64)
    verifier: str = Field("", max_length=128)  # for a code from the browser


class VerifierIn(BaseModel):
    verifier: str = Field("", max_length=128)


class AppIn(BaseModel):
    platform: str = ""
    name: str = Field("", max_length=120)
    appVersion: str = Field("", max_length=32)  # noqa: N815
    osVersion: str = Field("", max_length=64)  # noqa: N815

    def info(self) -> AppInfo:
        return AppInfo(self.platform, self.name, self.appVersion, self.osVersion)


class PairIn(AppIn):
    code: str = Field("", max_length=64)
    verifier: str = Field("", max_length=128)  # for a code from the browser


class AuthorizeIn(BaseModel):
    challenge: str = Field("", max_length=64)
    name: str = Field("", max_length=120)
    platform: str = ""
    wait: bool = False  # the device comes for the code itself


class LoginIn(AppIn):
    phone: str = Field("", max_length=64)
    password: str = Field("", max_length=1024)


class PasswordIn(BaseModel):
    password: str = Field("", max_length=1024)


class MoveIn(PasswordIn):
    to: str = Field("", max_length=120)  # the name of the computer


class ListsIn(BaseModel):
    on: bool


class NoticeIn(BaseModel):
    text: str = Field("", max_length=2000)
    hours: int = 24


class AddressesIn(BaseModel):
    items: list[str] = Field(default_factory=list, max_length=20)


class AddressIn(BaseModel):
    url: str = Field("", max_length=300)


class HelpIn(BaseModel):
    kind: str = Field("", max_length=16)
    text: str = Field("", max_length=TEXT)
    seen: dict[str, Any] = Field(default_factory=dict)


class RuleIn(BaseModel):
    id: str = Field(max_length=253)  # a service or a site
    way: str | None = Field(None, max_length=8)  # vpn | direct | auto, without it the line is removed
    ago: float = Field(0, ge=0, allow_inf_nan=False)  # seconds since the person has chosen it


class RulesIn(BaseModel):
    on: bool | None = None
    items: list[RuleIn] = Field(default_factory=list, max_length=2000)


class SitesIn(BaseModel):
    items: list[str] = Field(default_factory=list, max_length=2000)


async def require_app(request: Request, svc: ClientAppService = Apps) -> AppIdentity:
    scheme, _, token = request.headers.get("authorization", "").partition(" ")
    return await svc.resolve(
        token.strip() if scheme.lower() == "bearer" else "",
        KIND_APP,
        version=request.headers.get("x-app-version", ""),
        os=request.headers.get("x-os-version", ""),
    )


@router.get("/info")
async def info(svc: HubAddressService = Addresses) -> dict:
    """Lets the app tell a VPN Hub from any other site before asking for a password, and this hub from another one."""
    ways = ["code", "password", "browser", "waiting"]
    return {"app": "vpn-hub", "hub": svc.own_id, "api": API_LEVEL, "login": ways}


class AppFileResponse(StreamingResponse):
    """Sends the file and frees its place in any case, also when the other side stops reading."""

    def __init__(self, name: str, file: AppFile) -> None:
        headers = {"Content-Disposition": f'attachment; filename="{name}"', "Cache-Control": "no-store"}
        if file.size:
            headers["Content-Length"] = file.size
        super().__init__(file.chunks(), media_type=APP_FILES[name], headers=headers)
        self.file = file

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        try:
            async with asyncio.timeout(_FILE_SECONDS):
                await super().__call__(scope, receive, send)
        except TimeoutError:
            logger.info("the download of an app file took too long")
        finally:
            self.file.close()


@router.get("/files/{name}", dependencies=[Depends(rate_limit("client-files", 20, 3600))])
async def app_file(name: str, request: Request) -> AppFileResponse:
    """The installer of the app for a network where GitHub does not open."""
    ip, _ = client_meta(request)
    return AppFileResponse(name, await open_app_file(name, ip or ""))


@links_router.get("/tv", include_in_schema=False, dependencies=[Depends(rate_limit("client-files", 20, 3600))])
async def tv_file(request: Request) -> AppFileResponse:
    """The same file for a television, where every letter of an address is typed with the remote."""
    return await app_file("vpn-hub.apk", request)


@router.post("/pairings")
async def create_pairing(
    body: PairingIn, ident: Identity = Depends(require_user), svc: ClientAppService = Apps
) -> dict:
    return await svc.create_pairing(ident, user_id=body.userId, name=body.name, device_id=body.deviceId)


@router.post("/links")
async def create_link(body: LinkIn, ident: Identity = Depends(require_user), svc: ClientAppService = Apps) -> dict:
    return await svc.create_link(
        ident,
        user_id=body.userId,
        name=body.name,
        platform=body.platform,
        device_id=body.deviceId,
        program=body.program,
    )


@router.post("/authorize", dependencies=[Depends(rate_limit("client-authorize", 10, 300))])
async def authorize(
    body: AuthorizeIn, ident: Identity = Depends(require_user), svc: ClientAppService = Apps
) -> Response:
    """The page /connect of the panel asks for this after the person has confirmed the device."""
    result = await svc.authorize(
        ident, challenge=body.challenge, name=body.name, platform=body.platform, wait=body.wait
    )
    return JSONResponse(result, headers=_PRIVATE)


@router.post("/pair/preview", dependencies=[Depends(rate_limit("client-pair", 20, 300))])
async def preview(body: CodeIn, svc: ClientAppService = Apps) -> dict:
    return await svc.preview(body.code, body.verifier)


@router.post("/pair/waiting", dependencies=[Depends(rate_limit("client-waiting", 200, 300))])
async def waiting(body: VerifierIn, svc: ClientAppService = Apps) -> JSONResponse:
    """A television asks every few seconds whether the person has confirmed it on the phone."""
    return JSONResponse(await svc.hand_over(body.verifier), headers=_PRIVATE)


@router.post("/pair", dependencies=[Depends(rate_limit("client-pair", 20, 300))])
async def pair(body: PairIn, svc: ClientAppService = Apps) -> JSONResponse:
    return JSONResponse(await svc.pair(body.code, body.info(), body.verifier), headers=_PRIVATE)


@router.post("/login", dependencies=[Depends(rate_limit("login", 10, 300))])
async def login(body: LoginIn, svc: ClientAppService = Apps) -> JSONResponse:
    return JSONResponse(await svc.login(body.phone, body.password, body.info()), headers=_PRIVATE)


@router.get("/profile")
async def profile(
    request: Request, ident: AppIdentity = Depends(require_app), svc: ClientAppService = Apps
) -> Response:
    body, digest = await svc.profile(ident, request.headers.get("x-reach", ""))
    headers = {"ETag": f'"{digest}"', **_PRIVATE}
    if digest in request.headers.get("if-none-match", ""):
        return Response(status_code=304, headers=headers)
    return JSONResponse(body, headers=headers)


@router.get("/lists/{name}", dependencies=[Depends(rate_limit("client-lists", 60, 300))])
async def app_list(
    name: str,
    request: Request,
    _: AppIdentity = Depends(require_app),
    svc: AppListService = Depends(service(AppListService)),
) -> Response:
    """Names of ads or of fraud, one in a line, always compressed. The profile tells the digest of the newest one."""
    body, digest = await svc.packed(name)
    headers = {"ETag": f'"{digest}"', "Cache-Control": "private, no-cache"}
    if digest in request.headers.get("if-none-match", ""):
        return Response(status_code=304, headers=headers)
    return Response(body, media_type="application/gzip", headers=headers)


@router.delete("/device")
async def disconnect(ident: AppIdentity = Depends(require_app), svc: ClientAppService = Apps) -> dict:
    await svc.disconnect(ident)
    return {"ok": True}


@router.post("/help", dependencies=[Depends(rate_limit("client-help", 30, 3600))])
async def ask_for_help(
    body: HelpIn, ident: AppIdentity = Depends(require_app), svc: HelpService = Depends(service(HelpService))
) -> JSONResponse:
    """The person has pressed "send" in the app; nothing calls this by itself."""
    return JSONResponse({"request": await svc.ask(ident.device_id, body.kind, body.text, body.seen)}, headers=_PRIVATE)


@router.delete("/help")
async def close_help(
    ident: AppIdentity = Depends(require_app), svc: HelpService = Depends(service(HelpService))
) -> dict:
    await svc.close_own(ident.device_id)
    return {"ok": True}


@router.get("/rules")
async def rules(
    request: Request,
    ident: AppIdentity = Depends(require_app),
    svc: RouteChoiceService = Depends(service(RouteChoiceService)),
) -> Response:
    """What the person sends past the VPN, for all their devices."""
    body = await svc.current(ident.user_id)
    etag = f'"{body["revision"]}"'
    if etag in request.headers.get("if-none-match", ""):
        return Response(status_code=304, headers={"ETag": etag, **_PRIVATE})
    return JSONResponse(body, headers={"ETag": etag, **_PRIVATE})


@router.put("/rules", dependencies=[Depends(rate_limit("client-rules", 120, 300))])
async def put_rules(
    body: RulesIn,
    ident: AppIdentity = Depends(require_app),
    svc: RouteChoiceService = Depends(service(RouteChoiceService)),
) -> Response:
    """Adds the changes of one device to the common choice and answers with all of it."""
    result = await svc.change(ident.user_id, [(i.id, i.way, i.ago) for i in body.items], on=body.on)
    return JSONResponse(result, headers={"ETag": f'"{result["revision"]}"', **_PRIVATE})


@router.put("/copies", dependencies=[Depends(rate_limit("login", 10, 300))])
async def allow_copies(body: PasswordIn, ident: AppIdentity = Depends(require_app), svc: MoveService = Moves) -> dict:
    """The app of an administrator keeps copies of the hub on its computer."""
    await svc.allow_copies(ident.device_id, ident.user_id, body.password)
    return {"ok": True}


@router.delete("/copies")
async def forbid_copies(ident: AppIdentity = Depends(require_app), svc: MoveService = Moves) -> dict:
    await svc.forbid_copies(ident.device_id)
    return {"ok": True}


@router.get("/copies", dependencies=[Depends(rate_limit("client-copies", 10, 3600))])
async def take_copy(ident: AppIdentity = Depends(require_app), svc: MoveService = Moves) -> Response:
    return _copy(await svc.copy_for(ident.device_id, ident.user_id))


@router.post("/move", dependencies=[Depends(rate_limit("login", 10, 300))])
async def leave(body: MoveIn, ident: AppIdentity = Depends(require_app), svc: MoveService = Moves) -> Response:
    """The hub goes to the computer of the administrator, here it only shows what it has."""
    return _copy(await svc.leave(ident.device_id, ident.user_id, body.password, body.to))


@router.delete("/move")
async def stay(ident: AppIdentity = Depends(require_app), svc: MoveService = Moves) -> dict:
    await svc.stay(ident.device_id)
    return {"ok": True}


@router.post("/move/back", dependencies=[Depends(rate_limit("login", 10, 300))])
async def come_back(
    file: UploadFile = File(...),
    password: str = Form("", max_length=1024),
    turn: int = Form(0),
    ident: AppIdentity = Depends(require_app),
    svc: MoveService = Moves,
) -> dict:
    """turn is what the profile has told of the move: a copy that was called off meanwhile is not taken."""
    await svc.come_back(ident.user_id, password, await file.read(), turn)
    return {"ok": True}


@router.delete("/move/back")
async def not_back(ident: AppIdentity = Depends(require_app), svc: MoveService = Moves) -> dict:
    return {"rests": await svc.not_back(ident.user_id)}


def _copy(packed: bytes) -> Response:
    return Response(packed, media_type="application/octet-stream", headers=_PRIVATE)


@router.get("/direct-sites")
async def get_sites(
    _: Identity = Depends(require_user), svc: DirectSiteService = Depends(service(DirectSiteService))
) -> dict:
    return await svc.current()


@router.put("/direct-sites")
async def put_sites(
    body: SitesIn,
    ident: Identity = Depends(require_admin),
    svc: DirectSiteService = Depends(service(DirectSiteService)),
) -> dict:
    return await svc.replace(ident, body.items)


@router.get("/lists", dependencies=[Depends(require_admin)])
async def get_lists(svc: AppListService = Depends(service(AppListService))) -> dict:
    return await svc.current()


@router.put("/lists")
async def put_lists(
    body: ListsIn,
    ident: Identity = Depends(require_admin),
    svc: AppListService = Depends(service(AppListService)),
) -> dict:
    return await svc.switch(ident, body.on)


@links_router.get("/sub/{token}", include_in_schema=False, dependencies=[Depends(rate_limit("client-link", 60, 300))])
async def subscription(token: str, request: Request, svc: ClientAppService = Apps) -> PlainTextResponse:
    ident = await svc.resolve(token, KIND_LINK)
    # INCY says "INCY/<version>/<platform>" and does not read the Clash format; everyone else gets what they always did
    as_links = request.headers.get("user-agent", "").upper().startswith("INCY/")
    config, about = await svc.subscription(ident, as_links=as_links)
    return PlainTextResponse(
        config,
        media_type="text/plain" if as_links else "text/yaml",
        headers={
            **_PRIVATE,
            **about,
            "Content-Disposition": 'attachment; filename="VPN Hub"',
            "Profile-Update-Interval": "1",  # hours
        },
    )


@router.get("/notice")
async def get_notice(_: Identity = Depends(require_user), svc: NoticeService = Notices) -> dict:
    """The panel shows it too: a person with an iPhone may have no app of the hub."""
    return await svc.current()


@router.put("/notice")
async def put_notice(body: NoticeIn, ident: Identity = Depends(require_admin), svc: NoticeService = Notices) -> dict:
    return await svc.say(ident, body.text, body.hours)


@router.delete("/notice")
async def delete_notice(ident: Identity = Depends(require_admin), svc: NoticeService = Notices) -> dict:
    return await svc.take_back(ident)


@router.get("/addresses", dependencies=[Depends(require_admin)])
async def get_addresses(svc: HubAddressService = Addresses) -> dict:
    return await svc.current()


@router.put("/addresses", dependencies=[Depends(rate_limit("hub-addresses", 30, 300))])
async def put_addresses(
    body: AddressesIn, ident: Identity = Depends(require_admin), svc: HubAddressService = Addresses
) -> dict:
    return await svc.replace(ident, body.items)


@router.post("/addresses/check", dependencies=[Depends(require_admin), Depends(rate_limit("hub-addresses", 30, 300))])
async def check_address(body: AddressIn, svc: HubAddressService = Addresses) -> dict:
    return {"answer": await svc.check(body.url)}
