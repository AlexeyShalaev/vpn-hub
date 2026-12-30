"""Installers of the app that the hub passes on."""

from __future__ import annotations

import asyncio
import io
from email.message import Message
from urllib.error import URLError

import pytest
from starlette.requests import Request

from vpnhub.api.routers import client
from vpnhub.core.errors import NotFound, TooManyRequests
from vpnhub.infra import app_files

pytestmark = pytest.mark.unit


class _Source(io.BytesIO):
    def __init__(self, body: bytes) -> None:
        super().__init__(body)
        self.headers = Message()
        self.headers["Content-Length"] = str(len(body))


@pytest.fixture(autouse=True)
def opened(monkeypatch: pytest.MonkeyPatch) -> list[str]:
    names: list[str] = []

    def fake(name: str) -> _Source:
        names.append(name)
        return _Source(b"x" * 600_000)

    monkeypatch.setattr(app_files, "_open", fake)
    return names


async def test__file__goes_through_whole_and_frees_the_place(opened: list[str]) -> None:
    for _ in range(10):  # more than there are places
        file = await app_files.open_app_file("vpn-hub.apk", "10.0.0.1")
        assert file.size == "600000"
        assert sum(map(len, file.chunks())) == 600_000
        file.close()  # the second time changes nothing
    assert opened == ["vpn-hub.apk"] * 10


async def test__every_package_for_linux__passed_on(opened: list[str]) -> None:
    # the names that the app asks for, see app/core/desktop/update.go
    names = ["vpn-hub.deb", "vpn-hub-arm64.deb", "vpn-hub.rpm", "vpn-hub-arm64.rpm"]
    for name in names:
        response = client.AppFileResponse(name, await app_files.open_app_file(name, "10.0.0.1"))
        assert response.headers["content-disposition"] == f'attachment; filename="{name}"'
        response.file.close()
    assert opened == names


async def test__other_names__refused(opened: list[str]) -> None:
    for name in ("", "other.json", "../../v0.18.0/x"):
        with pytest.raises(NotFound):
            await app_files.open_app_file(name, "10.0.0.1")
    assert opened == []


async def test__short_address_for_a_television__same_file(opened: list[str]) -> None:
    request = Request({"type": "http", "method": "GET", "path": "/tv", "headers": [], "client": ("10.0.0.1", 0)})
    response = await client.tv_file(request)
    assert response.headers["content-disposition"] == 'attachment; filename="vpn-hub.apk"'
    assert response.media_type == "application/vnd.android.package-archive"
    response.file.close()
    assert opened == ["vpn-hub.apk"]


async def test__too_many_at_once__asked_to_wait() -> None:
    files = [await app_files.open_app_file("vpn-hub.pkg", "10.0.0.1") for _ in range(2)]
    with pytest.raises(TooManyRequests):  # one address has only two places
        await app_files.open_app_file("vpn-hub.pkg", "10.0.0.1")
    files += [await app_files.open_app_file("vpn-hub.pkg", f"10.0.0.{n}") for n in (2, 3)]
    with pytest.raises(TooManyRequests):
        await app_files.open_app_file("vpn-hub.pkg", "10.0.0.4")
    for file in files:
        file.close()
    (await app_files.open_app_file("vpn-hub.pkg", "10.0.0.1")).close()
    assert not app_files._people


async def test__somebody_stops_reading__the_place_is_free_again(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(client, "_FILE_SECONDS", 0.05)
    response = client.AppFileResponse("vpn-hub.apk", await app_files.open_app_file("vpn-hub.apk", "10.0.0.1"))

    async def nothing(*_: object) -> None:
        await asyncio.Event().wait()

    await response({"type": "http", "asgi": {"spec_version": "2.4"}}, nothing, nothing)
    assert response.file._closed
    assert not app_files._people


async def test__github_is_silent__clear_answer_and_free_place(monkeypatch: pytest.MonkeyPatch) -> None:
    def silent(_: str) -> None:
        raise URLError("timed out")

    monkeypatch.setattr(app_files, "_open", silent)
    for _ in range(5):
        with pytest.raises(NotFound):
            await app_files.open_app_file("vpn-hub-setup.exe", "10.0.0.1")
