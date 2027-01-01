"""Programs that open what the Hub gives to a device. One device may have several, each with keys of its own.

The panel has the same list with systems and downloads: frontend/src/lib/programs.ts.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Literal

Kind = Literal["app", "link", "key"]


@dataclass(frozen=True)
class Program:
    label: str
    kind: Kind  # app: a code, the app takes the rest itself; link: one link for all servers; key: a key per server


OWN = "vpnhub"
SOME_LINK = "link"  # a link from before the Hub asked which program it is for
EARLIER = ""  # keys from before that time: nobody knows where they are

PROGRAMS: dict[str, Program] = {
    OWN: Program("VPN Hub", "app"),
    SOME_LINK: Program("Link", "link"),
    "incy": Program("INCY", "link"),
    "clashmi": Program("Clash Mi", "link"),
    "flclash": Program("FlClash", "link"),
    "verge": Program("Clash Verge Rev", "link"),
    EARLIER: Program("", "key"),
    "amnezia": Program("AmneziaVPN", "key"),
    "defaultvpn": Program("DefaultVPN", "key"),
    "amneziawg": Program("AmneziaWG", "key"),
    "karing": Program("Karing", "key"),
    "hiddify": Program("Hiddify", "key"),
    "streisand": Program("Streisand", "key"),
    "outline": Program("Outline", "key"),
    "openvpn": Program("OpenVPN", "key"),
    "other": Program("Other", "key"),
}


def is_kind(program: str, kind: Kind) -> bool:
    return program in PROGRAMS and PROGRAMS[program].kind == kind
