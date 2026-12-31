"""Сборка всех роутеров API."""

from __future__ import annotations

from fastapi import APIRouter, Depends

from vpnhub.api.deps import still_here
from vpnhub.api.routers import admin, auth, client, diagnostics, events, health, help, member, owner, realtime

api_router = APIRouter(dependencies=[Depends(still_here)])
api_router.include_router(health.router)
api_router.include_router(auth.router)
api_router.include_router(owner.router)
api_router.include_router(diagnostics.router)
api_router.include_router(member.router)
api_router.include_router(client.router)
api_router.include_router(client.links_router)
api_router.include_router(help.router)
api_router.include_router(admin.router)
api_router.include_router(events.router)
api_router.include_router(realtime.router)
