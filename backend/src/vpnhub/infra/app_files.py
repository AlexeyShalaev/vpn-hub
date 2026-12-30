"""Installers of the VPN Hub app, passed on from the releases of the project.

GitHub is slow or closed in some networks, and before the VPN works there is no way around that. Nothing is kept
here: the file goes straight to the person who asked.
"""

from __future__ import annotations

import asyncio
import threading
import urllib.request
from collections import Counter
from collections.abc import Iterator
from http.client import HTTPResponse

from vpnhub.core.errors import NotFound, TooManyRequests

FILES_URL = "https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/"
APP_FILES = {
    "vpn-hub.apk": "application/vnd.android.package-archive",
    "vpn-hub-setup.exe": "application/vnd.microsoft.portable-executable",
    "vpn-hub.pkg": "application/octet-stream",
    "vpn-hub.deb": "application/vnd.debian.binary-package",
    "vpn-hub-arm64.deb": "application/vnd.debian.binary-package",
    "vpn-hub.rpm": "application/x-rpm",
    "vpn-hub-arm64.rpm": "application/x-rpm",
    "app.json": "application/json",  # the latest versions, an installed app asks for them
}
_CHUNK = 256 * 1024
_places = threading.BoundedSemaphore(4)  # the hub also serves the panel and the profiles
_PER_PERSON = 2  # one slow network must not take all the places
_people: Counter[str] = Counter()


def _open(name: str) -> HTTPResponse:
    request = urllib.request.Request(FILES_URL + name, headers={"User-Agent": "vpnhub-app-files"})  # noqa: S310
    response: HTTPResponse = urllib.request.urlopen(request, timeout=20)  # noqa: S310 — a constant https address
    return response


class AppFile:
    """An opened file. `close` must be called also when nobody reads it to the end."""

    def __init__(self, source: HTTPResponse, person: str) -> None:
        self._source = source
        self._person = person
        self.size = source.headers.get("Content-Length")
        self._closed = False

    def chunks(self) -> Iterator[bytes]:
        try:
            while chunk := self._source.read(_CHUNK):
                yield chunk
        finally:
            self.close()

    def close(self) -> None:
        if not self._closed:
            self._closed = True
            self._source.close()
            _leave(self._person)

    __del__ = close  # the person left before the first byte


def _enter(person: str) -> bool:
    if _people[person] >= _PER_PERSON or not _places.acquire(blocking=False):
        return False
    _people[person] += 1
    return True


def _leave(person: str) -> None:
    _people[person] -= 1
    if _people[person] <= 0:
        del _people[person]
    _places.release()


async def open_app_file(name: str, person: str) -> AppFile:
    if name not in APP_FILES:
        raise NotFound(key="client.app_file_unknown")
    if not _enter(person):
        raise TooManyRequests(retry_after=60)
    try:
        return AppFile(await asyncio.to_thread(_open, name), person)
    except OSError as e:  # urllib errors are OSError too
        _leave(person)
        raise NotFound(key="client.app_file_unavailable") from e
    except BaseException:
        _leave(person)
        raise
