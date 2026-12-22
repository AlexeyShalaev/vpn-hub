"""Installers of the app that the hub passes on."""

from __future__ import annotations

import io
from email.message import Message
from urllib.error import URLError

import pytest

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
        file = await app_files.open_app_file("vpn-hub.apk")
        assert file.size == "600000"
        assert sum(map(len, file.chunks())) == 600_000
        file.close()  # the second time changes nothing
    assert opened == ["vpn-hub.apk"] * 10


async def test__other_names__refused(opened: list[str]) -> None:
    for name in ("", "app.json", "../../v0.18.0/x"):
        with pytest.raises(NotFound):
            await app_files.open_app_file(name)
    assert opened == []


async def test__too_many_at_once__asked_to_wait() -> None:
    files = [await app_files.open_app_file("vpn-hub.pkg") for _ in range(4)]
    with pytest.raises(TooManyRequests):
        await app_files.open_app_file("vpn-hub.pkg")
    for file in files:
        file.close()
    (await app_files.open_app_file("vpn-hub.pkg")).close()


async def test__github_is_silent__clear_answer_and_free_place(monkeypatch: pytest.MonkeyPatch) -> None:
    def silent(_: str) -> None:
        raise URLError("timed out")

    monkeypatch.setattr(app_files, "_open", silent)
    for _ in range(5):
        with pytest.raises(NotFound):
            await app_files.open_app_file("vpn-hub-setup.exe")
