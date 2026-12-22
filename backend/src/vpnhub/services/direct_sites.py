"""List of sites the Hub administrator suggests opening without the VPN (same for everyone)."""

from __future__ import annotations

import ipaddress
import re
from urllib.parse import urlsplit

from sqlalchemy import delete, select

from vpnhub.api.config import Settings
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.audit import AuditService
from vpnhub.services.auth import Identity

MAX_SITES = 500
_LABEL = re.compile(r"(?!-)[a-z0-9_-]{1,63}(?<!-)")


def normalize(raw: str) -> str:
    """One entry as it is stored: a domain with its subdomains, or a subnet. Raises BadRequest.

    Accepts what people paste: "https://Bank.ru/login", "*.bank.ru", "203.0.113.7", "203.0.113.0/24".
    """
    text = raw.strip().lower()
    error = BadRequest(key="directSites.invalid", params={"value": raw.strip()[:80]})
    try:
        net = ipaddress.ip_network(text, strict=False)
    except ValueError:
        pass
    else:
        # a wide subnet would quietly send most of the traffic past the VPN
        if net.prefixlen < (8 if net.version == 4 else 16):
            raise error
        return str(net)
    try:
        host = urlsplit(text if "://" in text else f"//{text}").hostname or ""
        host = host.removeprefix("*.").strip(".").encode("idna").decode()
    except (ValueError, UnicodeError) as e:
        raise error from e
    labels = host.split(".")
    if len(host) > 253 or not all(_LABEL.fullmatch(label) for label in labels) or labels[-1].isdigit():
        raise error
    if len(labels) < 2 and not labels[-1].startswith("xn--"):
        # "ru" is almost always a typo; a national zone written in full, such as "рф", is allowed
        raise error
    return host


async def direct_sites(tx: UowTransaction) -> list[str]:
    return list((await tx.session.scalars(select(m.DirectSite.value).order_by(m.DirectSite.position))).all())


class DirectSiteService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow

    async def current(self) -> dict:
        async with self.uow.query() as tx:
            return {"items": await direct_sites(tx), "max": MAX_SITES}

    async def replace(self, actor: Identity, raw: list[str]) -> dict:
        items = list(dict.fromkeys(normalize(value) for value in raw if value.strip()))
        if len(items) > MAX_SITES:
            raise BadRequest(key="directSites.too_many", params={"max": MAX_SITES})
        async with self.uow.transaction() as tx:
            before = set(await direct_sites(tx))
            await tx.session.execute(delete(m.DirectSite))
            tx.session.add_all(m.DirectSite(value=value, position=i) for i, value in enumerate(items))
            added, removed = sorted(set(items) - before), sorted(before - set(items))
            if added or removed:
                AuditService.record_tx(
                    tx, actor=actor, type=audit_types.DIRECT_SITES, meta={"added": added[:20], "removed": removed[:20]}
                )
        return {"items": items, "max": MAX_SITES}
