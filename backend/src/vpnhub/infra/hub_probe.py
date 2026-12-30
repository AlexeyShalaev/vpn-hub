"""Asks an address which hub answers there."""

from __future__ import annotations

import hashlib
import hmac
import json
import ssl
import urllib.error
import urllib.request
from http.client import HTTPException
from typing import Any, Literal

import certifi

from vpnhub.api.config import Settings

Answer = Literal["ok", "other", "silent"]
_TIMEOUT = 8
_LIMIT = 64 << 10


def hub_id(settings: Settings) -> str:
    """Tells this hub from another one. It is no secret, and says nothing about the key that it is made of."""
    return hmac.new(settings.secret_key.encode(), b"vpnhub: which hub is this", hashlib.sha256).hexdigest()[:32]


class _Stay(urllib.request.HTTPRedirectHandler):
    """The apps follow no redirects, because their token is meant for one address only."""

    def redirect_request(self, *_: Any) -> None:
        return None


def who_answers(address: str, own: str) -> Answer:
    """`other` is a site that is not this hub, `silent` one that cannot be opened from here."""
    context = ssl.create_default_context(cafile=certifi.where())
    opener = urllib.request.build_opener(_Stay, urllib.request.HTTPSHandler(context=context))
    request = urllib.request.Request(  # noqa: S310 - https only, see services/hub_addresses.py
        f"{address}/api/v1/client/info", headers={"Accept": "application/json", "User-Agent": "vpn-hub"}
    )
    try:
        with opener.open(request, timeout=_TIMEOUT) as answer:
            found = json.loads(answer.read(_LIMIT))
    except (ValueError, urllib.error.HTTPError):
        return "other"
    except (OSError, HTTPException):
        return "silent"
    return "ok" if isinstance(found, dict) and found.get("hub") == own else "other"
