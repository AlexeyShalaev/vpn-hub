"""Requests for help from the app: what their owner reads and answers in the panel."""

from __future__ import annotations

from typing import Literal

from fastapi import APIRouter, Depends
from pydantic import BaseModel, Field

from vpnhub.api.deps import require_user, service
from vpnhub.services.auth import Identity
from vpnhub.services.help import TEXT, HelpService

router = APIRouter(prefix="/api/v1/help", tags=["help"])
Help = Depends(service(HelpService))


class ProposalIn(BaseModel):
    do: Literal["auto", "city", "way", "update"]
    server: str | None = None
    proto: str | None = None


class AnswerIn(BaseModel):
    text: str = Field("", max_length=TEXT)
    do: ProposalIn | None = None


@router.get("")
async def requests(ident: Identity = Depends(require_user), svc: HelpService = Help) -> list[dict]:
    return await svc.list_for(ident)


@router.post("/{device_id}/answer")
async def answer(
    device_id: str, body: AnswerIn, ident: Identity = Depends(require_user), svc: HelpService = Help
) -> dict:
    await svc.answer(ident, device_id, body.text, body.do.model_dump(exclude_none=True) if body.do else None)
    return {"ok": True}


@router.post("/{device_id}/close")
async def close(device_id: str, ident: Identity = Depends(require_user), svc: HelpService = Help) -> dict:
    await svc.close(ident, device_id)
    return {"ok": True}
