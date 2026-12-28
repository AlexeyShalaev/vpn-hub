"""DI-контейнер: каждый сервис, который просит хоть один FastAPI-роут, должен резолвиться."""

from __future__ import annotations

from collections.abc import Iterator

from fastapi import APIRouter
from fastapi.dependencies.models import Dependant
from fastapi.routing import APIRoute

from vpnhub.api.config import get_settings
from vpnhub.api.routers import admin, auth, client, diagnostics, events, help, member, owner, realtime
from vpnhub.infra.di import build_container
from vpnhub.services.server_password import ServerPasswordService


def _asked(dependant: Dependant) -> Iterator[type]:
    call = dependant.call
    if getattr(call, "__qualname__", "").startswith("service.<locals>"):
        yield from (cell.cell_contents for cell in call.__closure__ or ())  # type: ignore[union-attr]
    for inner in dependant.dependencies:
        yield from _asked(inner)


async def test__container__provides_every_service_of_the_routes(monkeypatch) -> None:
    monkeypatch.setenv("DATABASE_URL", "postgresql+asyncpg://vpnhub:secret@localhost:5433/vpnhub")
    get_settings.cache_clear()
    modules = (admin, auth, client, diagnostics, events, help, member, owner, realtime)
    routers = [x for module in modules for x in vars(module).values() if isinstance(x, APIRouter)]
    routes = [route for router in routers for route in router.routes if isinstance(route, APIRoute)]
    asked = {cls for route in routes for cls in _asked(route.dependant)}
    assert ServerPasswordService in asked and len(asked) > 20
    container = build_container()
    try:
        for cls in asked:
            assert await container.get(cls) is not None, cls
    finally:
        await container.close()
        get_settings.cache_clear()
