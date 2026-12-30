"""The one link for all servers as a list of links, for programs that do not read the Clash format.

So far it is INCY: https://github.com/INCY-DEV/incy-docs (subscription-format, share-links, routing). One line is one
connection. Pure functions, no SSH and no database.
"""

from __future__ import annotations

import base64
import json
from collections.abc import Callable, Iterable
from urllib.parse import quote

from vpnhub.infra.provisioning.constants import ProtoSpec
from vpnhub.infra.provisioning.core_config import PRIVATE_NETWORKS, unique
from vpnhub.infra.provisioning.provisioners import ConfigArtifact

# makes the files and links of one connection under the name that the person will see
MakeArtifact = Callable[[str], ConfigArtifact]


def _link(spec: ProtoSpec, name: str, make: MakeArtifact) -> str:
    """Empty: there is no link for this protocol."""
    if spec.kind == "openvpn":
        return ""
    made = make(name)
    if spec.kind == "wireguard":
        # INCY on a computer has no AmneziaWG and passes over these lines
        conf = base64.urlsafe_b64encode(made.conf_text.encode()).rstrip(b"=").decode()
        return f"awg://{conf}#{quote(name, safe='')}"
    return made.vless_url or made.conf_text


def _routing(direct_sites: Iterable[str]) -> str:
    """The same rules as in the Clash config: sites of the hub's list and private networks go past the VPN."""
    sites = list(direct_sites)
    profile = {
        "Name": "VPN Hub",
        "GlobalProxy": "true",
        "DomainStrategy": "AsIs",
        "DirectSites": [f"domain:{site}" for site in sites if "/" not in site],
        "DirectIp": [*(site for site in sites if "/" in site), *PRIVATE_NETWORKS],
    }
    return f"incy://routing/onadd/{base64.b64encode(json.dumps(profile).encode()).decode()}"


def subscription(
    servers: Iterable[tuple[str, list[tuple[ProtoSpec, MakeArtifact]]]], direct_sites: Iterable[str]
) -> str:
    """Servers as (name, [(protocol, maker)]), in the order the app of the hub tries them."""
    taken: set[str] = set()
    links = []
    for title, connections in servers:
        for spec, make in connections:
            if link := _link(spec, unique(f"{title} · {spec.label}", taken), make):
                links.append(link)
    return "\n".join([*links, _routing(direct_sites), ""])
