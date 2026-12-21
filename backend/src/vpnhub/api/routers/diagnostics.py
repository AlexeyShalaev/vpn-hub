"""Bounded local response only. No user-specified destinations or redirects."""

from __future__ import annotations

import hashlib
from uuid import UUID

from fastapi import APIRouter, Depends, Request, Response
from fastapi.responses import JSONResponse
from pydantic import ValidationError

from vpnhub.api.deps import client_meta, rate_limit, require_user, service
from vpnhub.core.errors import BadRequest
from vpnhub.services.auth import Identity
from vpnhub.services.diagnostics import SIZES, ClientReport, DiagnosticService

router = APIRouter(prefix="/api/v1/servers/{sid}/diagnostics", tags=["owner"])
_NO_STORE = {"Cache-Control": "no-store"}
_LIMIT = Depends(rate_limit("diagnostic-control", 60, 60))


@router.post("/grant", dependencies=[Depends(rate_limit("diagnostic-grant", 10, 60))])
async def grant(
    sid: str, ident: Identity = Depends(require_user), svc: DiagnosticService = Depends(service(DiagnosticService))
) -> Response:
    return JSONResponse({"token": await svc.issue(ident.id, sid)}, headers=_NO_STORE)


@router.get("/permission", dependencies=[_LIMIT])
async def permission(
    sid: str,
    nonce: UUID,
    request: Request,
    svc: DiagnosticService = Depends(service(DiagnosticService)),
) -> Response:
    await svc.authorize(sid, request.headers.get("x-diagnostic-token", ""))
    return JSONResponse({"allowed": True}, headers=_NO_STORE)


@router.get("/payload/{size}", dependencies=[_LIMIT])
async def payload(
    sid: str,
    size: int,
    nonce: UUID,
    request: Request,
    svc: DiagnosticService = Depends(service(DiagnosticService)),
) -> Response:
    if size not in SIZES:
        raise BadRequest(key="diagnostics.invalid")
    peer, _ = client_meta(request)
    route = await svc.authorize(sid, request.headers.get("x-diagnostic-token", ""), size, peer)
    body = hashlib.shake_256(str(nonce).encode("ascii")).digest(size)
    return Response(
        body,
        media_type="application/octet-stream",
        headers={
            **_NO_STORE,
            "X-Diagnostic-Nonce": str(nonce),
            "X-Diagnostic-Route": route,
        },
    )


@router.get("/reports")
async def reports(
    sid: str, ident: Identity = Depends(require_user), svc: DiagnosticService = Depends(service(DiagnosticService))
) -> list[dict]:
    return await svc.recent(ident.id, sid)


def _report_schema() -> dict:
    schema = ClientReport.model_json_schema()
    schema["properties"]["measurements"]["items"] = schema.pop("$defs")["Measurement"]
    return schema


@router.post(
    "/reports",
    dependencies=[Depends(rate_limit("diagnostic-import", 20, 60))],
    openapi_extra={"requestBody": {"required": True, "content": {"application/json": {"schema": _report_schema()}}}},
)
async def ingest(
    sid: str,
    request: Request,
    ident: Identity = Depends(require_user),
    svc: DiagnosticService = Depends(service(DiagnosticService)),
) -> dict:
    raw = bytearray()
    async for chunk in request.stream():
        if len(raw) + len(chunk) > 8192:
            raise BadRequest(key="diagnostics.invalid")
        raw.extend(chunk)
    try:
        report = ClientReport.model_validate_json(raw)
    except ValidationError:
        raise BadRequest(key="diagnostics.invalid") from None
    return await svc.ingest(ident.id, sid, report)
