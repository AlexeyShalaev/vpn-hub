"""Lists of advertising and of fraud sites for the VPN Hub app.

The hub loads public lists once a day, checks them and keeps two lists for the apps next to the catalog of providers.
A list is somebody else's data: a source that fails, shrinks or grows out of proportion leaves its last good copy in
use, and the names of `data/protected_sites.txt` and of the hub itself are never in the result.
"""

from __future__ import annotations

import gzip
import hashlib
import json
import re
import ssl
import time
import urllib.error
import urllib.request
from collections.abc import Callable, Iterable
from dataclasses import dataclass
from functools import cache
from http.client import HTTPException
from pathlib import Path
from typing import Any
from urllib.parse import urlsplit

import certifi

from vpnhub.api.config import Settings

ADS, FRAUD = "ads", "fraud"
LISTS = (ADS, FRAUD)
MAX_NAMES = 400_000  # an app refuses more, see app/core/guard.go

FRESH = 23 * 3600  # a source is not asked again so soon
_TRUST = 14 * 86400  # a copy this old is worse than a list that has changed a lot
_TIMEOUT = 60
_DEADLINE = 300
_USER_AGENT = "Mozilla/5.0 (compatible; blocklist-updater)"

_PROTECTED = Path(__file__).resolve().parent.parent / "data" / "protected_sites.txt"
_NAME = re.compile(r"(?=.{4,253}$)(?:[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{2,59})")


class BadListError(ValueError):
    """The source has answered with something that cannot be its list."""


def names_of_lines(text: str) -> set[str]:
    """One name in every line. Comments and addresses are left out."""
    return {name for line in text.splitlines() if _NAME.fullmatch(name := line.strip().lower())}


def names_of_cbr(text: str) -> set[str]:
    """The sites that the Bank of Russia takes for a financial pyramid.

    Its list also has companies without a Russian licence, and some of those are honest elsewhere. A site is a whole
    one: an entry like vk.com/club1 is about a page, and the app sees only names.
    """

    def site(entry: dict[str, Any]) -> Any:
        if "Sign" not in entry:
            return entry
        fraud = "пирамид" in (entry["Sign"] or "") and not entry.get("Closed")
        return entry.get("Site") if fraud else None

    names = set()
    for sites in json.loads(text, object_hook=site)["RC"]:
        for part in re.split(r"[\s,;]+", (sites or "").lower()):
            host, _, page = re.sub(r"^https?://", "", part).partition("/")
            try:
                host = host.removeprefix("www.").encode("idna").decode()
            except UnicodeError:
                continue
            if not page and _NAME.fullmatch(host):
                names.add(host)
    return names


@dataclass(frozen=True)
class Source:
    id: str
    list: str
    url: str
    about: str
    least: int
    most: int
    parse: Callable[[str], set[str]] = names_of_lines
    size: int = 8 << 20  # of the answer


_HAGEZI = "https://raw.githubusercontent.com/hagezi/dns-blocklists/main/wildcard/"
# How they were chosen, with numbers: app/core/lists/README.md.
SOURCES = (
    Source("hagezi-light", ADS, _HAGEZI + "light-onlydomains.txt", "HaGeZi Multi Light, GPL-3.0", 30_000, 250_000),
    Source("hagezi-tif", FRAUD, _HAGEZI + "tif.mini-onlydomains.txt", "HaGeZi TIF Mini, GPL-3.0", 30_000, 300_000),
    Source("hagezi-fake", FRAUD, _HAGEZI + "fake-onlydomains.txt", "HaGeZi Fake, GPL-3.0", 2_000, 60_000),
    Source(
        "cbr",
        FRAUD,
        "https://cbr.ru/inside/warning-list/black-list-json",
        "Bank of Russia, financial pyramids",
        5_000,
        120_000,
        parse=names_of_cbr,
        size=40 << 20,
    ),
)


class _OnlyHttps(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req: Any, fp: Any, code: int, msg: str, headers: Any, newurl: str) -> Any:
        if not newurl.startswith("https://"):
            raise urllib.error.URLError("a redirect away from https")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def https_opener() -> urllib.request.OpenerDirector:
    context = ssl.create_default_context(cafile=certifi.where())
    return urllib.request.build_opener(_OnlyHttps, urllib.request.HTTPSHandler(context=context))


def download(url: str, limit: int) -> str:
    if not url.startswith("https://"):
        raise urllib.error.URLError("not https")
    opener = https_opener()
    request = urllib.request.Request(url, headers={"User-Agent": _USER_AGENT})  # noqa: S310 — https only, see above
    until = time.monotonic() + _DEADLINE
    data = bytearray()
    with opener.open(request, timeout=_TIMEOUT) as answer:
        while part := answer.read(256 << 10):
            data += part
            if len(data) > limit:
                raise BadListError(f"more than {limit} bytes")
            if time.monotonic() > until:  # a slow source must not hold a thread for hours
                raise TimeoutError("the list takes too long")
    return data.decode("utf-8", "replace")


def zones(name: str) -> Iterable[str]:
    """The name and every zone around it: a.b.example, b.example."""
    while "." in name:
        yield name
        name = name.partition(".")[2]


@cache
def _protected() -> tuple[frozenset[str], frozenset[str]]:
    lines = _PROTECTED.read_text(encoding="utf-8").splitlines()
    words = [word for line in lines if not line.startswith("#") for word in line.split()]
    whole = frozenset(word[2:] for word in words if word.startswith("+."))
    names = whole | frozenset(word for word in words if not word.startswith("+."))
    return frozenset(zone for name in names for zone in zones(name)), whole


def clean(names: set[str], own_host: str, *, fraud: bool) -> list[str]:
    """Without what must stay open and without what a zone in the list closes anyway, zone by zone."""
    never, whole = _protected()
    never |= frozenset(zones(own_host))
    kept = {name for name in names if name not in never and not (fraud and any(zone in whole for zone in zones(name)))}
    kept = {name for name in kept if not any(zone in kept for zone in list(zones(name))[1:])}
    return sorted(kept, key=lambda name: name.split(".")[::-1])


def _pack(lines: Iterable[str]) -> bytes:
    return gzip.compress("\n".join([*lines, ""]).encode(), 9, mtime=0)


class BlocklistStore:
    """Files: `meta.json`, the last good copy of every source, and the finished lists, named by their digest."""

    def __init__(self, settings: Settings) -> None:
        self.dir = Path(settings.providers_file).parent / "blocklists"
        self.own_host = (urlsplit(settings.base_url).hostname or "").lower()

    def _meta(self) -> dict[str, Any]:
        try:
            meta = json.loads((self.dir / "meta.json").read_text(encoding="utf-8"))
        except (OSError, ValueError):
            meta = {}
        return meta if isinstance(meta, dict) else {}

    def _write(self, name: str, data: bytes) -> None:
        self.dir.mkdir(parents=True, exist_ok=True)
        part = self.dir / f"{name}.part"
        part.write_bytes(data)
        part.replace(self.dir / name)

    def lists(self) -> dict[str, dict[str, Any]]:
        """What the apps can get: list → digest, count and when it was loaded."""
        lists: dict[str, dict[str, Any]] = self._meta().get("lists", {})
        return lists

    def packed(self, name: str) -> tuple[bytes, str] | None:
        """The compressed list and its digest."""
        digest = self.lists().get(name, {}).get("digest")
        if name not in LISTS or not digest:
            return None
        try:
            return (self.dir / f"{name}-{digest}.gz").read_bytes(), digest
        except OSError:
            return None

    def refresh(self, now: float | None = None) -> dict[str, str]:
        """Loads what is a day old and makes the lists anew. Returns the errors by source."""
        now = time.time() if now is None else now
        sources = self._meta().get("sources", {})
        fresh: set[str] = set()
        errors: dict[str, str] = {}
        for source in SOURCES:
            known = sources.get(source.id, {})
            if now - known.get("at", 0) < FRESH and self._copy(source).exists():
                continue
            try:
                names = source.parse(download(source.url, source.size))
                self._check(source, len(names), known, now)
                self._write(self._copy(source).name, _pack(sorted(names)))
            except (OSError, HTTPException, ValueError, KeyError, TypeError, AttributeError, RecursionError) as e:
                errors[source.id] = str(e) or type(e).__name__
                continue
            sources[source.id] = {"at": now, "count": len(names)}
            fresh.add(source.list)
        lists = self.lists()
        for name in LISTS:
            if name in fresh or name not in lists or self.packed(name) is None:
                self._make(name, lists, sources)
        self._write("meta.json", json.dumps({"sources": sources, "lists": lists}).encode())
        used = {f"{name}-{one['digest']}.gz" for name, one in lists.items()}
        for file in self.dir.glob("*-*.gz"):
            if not file.name.startswith("source-") and file.name not in used:
                file.unlink(missing_ok=True)
        return errors

    def _copy(self, source: Source) -> Path:
        return self.dir / f"source-{source.id}.gz"

    @staticmethod
    def _check(source: Source, count: int, known: dict[str, Any], now: float) -> None:
        if not source.least <= count <= source.most:
            raise BadListError(f"{count} names")
        before = known.get("count", 0)
        if before and now - known.get("at", 0) < _TRUST and not before / 2 <= count <= before * 2:
            raise BadListError(f"{count} names, and there were {before}")

    def _make(self, name: str, lists: dict[str, dict[str, Any]], sources: dict[str, Any]) -> None:
        names: set[str] = set()
        used = []
        for source in SOURCES:
            if source.list != name:
                continue
            try:
                names |= names_of_lines(gzip.decompress(self._copy(source).read_bytes()).decode())
            except (OSError, EOFError, ValueError):
                continue
            used.append(source)
        kept = clean(names, self.own_host, fraud=name == FRAUD)
        if not kept or len(kept) > MAX_NAMES:
            return
        data = _pack([*(f"# {source.about}, {source.url}" for source in used), *kept])
        digest = hashlib.sha256(data).hexdigest()[:32]
        self._write(f"{name}-{digest}.gz", data)
        at = max(sources.get(source.id, {}).get("at", 0) for source in used)
        lists[name] = {"digest": digest, "count": len(kept), "at": int(at)}
