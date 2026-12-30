"""Asks probes in other people's networks whether an address answers: Globalping, https://globalping.io, no key needed.

Only the address and the port leave the hub. Every result is public for whoever knows its number, so nothing else may
ever be added to a request, and the name of a server or of the hub least of all.
"""

from __future__ import annotations

import asyncio
import ipaddress
import json
import re
import socket
import urllib.request
from collections import Counter
from collections.abc import Collection, Mapping
from dataclasses import dataclass
from http.client import HTTPException
from typing import Any
from urllib.error import HTTPError

from vpnhub.infra.blocklists import https_opener

_API = "https://api.globalping.io/v1/measurements"
_USER_AGENT = "server-reachability-check"
_REQUEST = 15  # seconds for one request
_DEADLINE = 40  # and for one measurement: silence alone takes a probe 14 of them
_POLL = 1.0  # they ask not to come more often than twice a second
_SIZE = 1 << 20
_HOUR = 3600

HOME, DATACENTER = "eyeball-network", "datacenter-network"
RUSSIA = "RU"
# Eleven probes are eleven tests of the 250 that one address has for an hour. Networks of homes come first: that is
# where the family is.
PLACES: tuple[dict[str, Any], ...] = (
    {"country": RUSSIA, "tags": [HOME], "limit": 6},
    {"country": RUSSIA, "tags": [DATACENTER], "limit": 3},
    {"country": "DE", "limit": 1},
    {"country": "NL", "limit": 1},
)
# A refused connection comes back with the same numbers as silence, all is lost. Only the text tells how long the three
# attempts took: about a second when somebody answers "no", 14 seconds when nobody answers at all.
_TOOK = re.compile(r"packet loss, time (\d+) ms")
_REFUSED_MS = 4000

ERRORS = (OSError, HTTPException, ValueError, KeyError, TypeError, AttributeError)


class LimitError(OSError):
    """The hub has used up its tests of this hour."""

    def __init__(self, wait: int) -> None:
        super().__init__(f"no tests left for {wait} s")
        self.wait = wait


@dataclass(frozen=True, slots=True)
class Word:
    """What one probe says."""

    country: str
    city: str
    asn: int
    network: str
    home: bool
    ok: bool | None  # None: the probe itself has failed, that is no sign against the server
    ms: int | None = None
    refused: bool = False  # not silence: the connection was turned down at once

    @property
    def place(self) -> tuple[str, str, int, bool]:
        return self.country, self.city, self.asn, self.home


def again(words: Collection[Word]) -> list[dict[str, Any]]:
    """The same networks once more. Another probe may answer from there: it is the network that is asked."""
    return [
        {"country": country, "city": city, "asn": asn, "tags": [HOME if home else DATACENTER], "limit": n}
        for (country, city, asn, home), n in Counter(word.place for word in words).items()
    ]


async def public_address(host: str) -> str | None:
    """The address to ask about, None when there is no public one. A name stays at home: only its address is sent."""
    try:
        found = [ipaddress.ip_address(host)]
    except ValueError:
        try:
            rows = await asyncio.get_running_loop().getaddrinfo(host, None, type=socket.SOCK_STREAM)
        except (OSError, UnicodeError):
            return None
        found = [ipaddress.ip_address(row[4][0]) for row in rows]
    public = [ip for ip in found if ip.is_global and not ip.is_multicast]
    return str(min(public, key=lambda ip: ip.version)) if public else None


async def measure(address: str, port: int, places: Collection[Mapping[str, Any]]) -> list[Word]:
    """One round of TCP connections. Raises one of ERRORS; a probe that was too slow has not said anything."""
    body = {
        "type": "ping",
        "target": address,
        "measurementOptions": {"protocol": "TCP", "port": port, "packets": 3},
        "locations": list(places),
    }
    number = (await asyncio.to_thread(_call, _API, body))["id"]
    clock = asyncio.get_running_loop().time
    until, pause, found = clock() + _DEADLINE, _POLL, None
    while clock() < until:
        await asyncio.sleep(pause)
        try:
            found = await asyncio.to_thread(_call, f"{_API}/{number}")
        except OSError as e:  # the tests are spent already: look once more
            pause = e.wait if isinstance(e, LimitError) else _POLL
            continue
        pause = _POLL
        if found["status"] != "in-progress":
            break
    if found is None:
        raise TimeoutError("the measurement has no results")
    return [_word(row["probe"], row["result"]) for row in found["results"]]


def _word(probe: dict[str, Any], result: dict[str, Any]) -> Word:
    ok, ms, refused = None, None, False
    if result["status"] == "finished":
        stats = result["stats"]
        ok = stats["rcv"] > 0
        if ok:
            ms = max(1, round(stats["avg"]))
        else:
            took = _TOOK.search(result.get("rawOutput") or "")
            refused = took is not None and int(took[1]) < _REFUSED_MS
    return Word(
        country=str(probe["country"]),
        city=str(probe["city"])[:80],
        asn=int(probe["asn"]),
        network=str(probe["network"])[:120],
        home=HOME in probe["tags"],
        ok=ok,
        ms=ms,
        refused=refused,
    )


def _call(url: str, body: dict[str, Any] | None = None) -> Any:
    headers = {"User-Agent": _USER_AGENT, "Accept": "application/json"}
    if body is not None:
        headers["Content-Type"] = "application/json"
    data = json.dumps(body).encode() if body is not None else None
    request = urllib.request.Request(url, data=data, headers=headers)  # noqa: S310 — https only, see above
    try:
        with https_opener().open(request, timeout=_REQUEST) as answer:
            raw = answer.read(_SIZE + 1)
    except HTTPError as e:
        if e.code == 429:
            raise LimitError(_wait(e.headers)) from None
        raise
    if len(raw) > _SIZE:
        raise ValueError("the answer is too long")
    return json.loads(raw)


def _wait(headers: Any) -> int:
    """How long to wait: a refused new check says it in one header, a refused look at the results in the other."""
    for name in ("Retry-After", "X-RateLimit-Reset"):
        value = str(headers.get(name) or "")
        if value.isdigit():
            return min(max(int(value), 1), _HOUR)
    return _HOUR
