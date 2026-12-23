"""Отдача собранной React-статики тем же FastAPI + SPA-fallback."""

from __future__ import annotations

from pathlib import Path

from fastapi import FastAPI
from fastapi.responses import FileResponse, HTMLResponse
from fastapi.staticfiles import StaticFiles

STATIC_DIR = Path(__file__).resolve().parent.parent / "static"
# Без этого браузер сам решает, сколько хранить страницу, и после обновления хаба показывает прежнюю панель.
# Файлам в /assets это не нужно: у новой сборки другие имена.
_ASK_AGAIN = {"Cache-Control": "no-cache"}


def add_static(app: FastAPI) -> None:
    index = STATIC_DIR / "index.html"
    if not index.exists():

        @app.get("/", include_in_schema=False)
        async def _placeholder() -> HTMLResponse:
            return HTMLResponse("<h1>VPN Hub</h1><p>Фронтенд ещё не собран. API доступен на <code>/api/v1</code>.</p>")

        return

    assets = STATIC_DIR / "assets"
    if assets.exists():
        app.mount("/assets", StaticFiles(directory=assets), name="assets")

    # Ищем в готовом списке, а не строим путь из адреса: так адрес вроде "../secret" ничего не откроет.
    files = {path.relative_to(STATIC_DIR).as_posix(): path for path in STATIC_DIR.rglob("*") if path.is_file()}

    @app.get("/{full_path:path}", include_in_schema=False)
    async def spa(full_path: str) -> FileResponse:
        return FileResponse(files.get(full_path, index), headers=_ASK_AGAIN)
