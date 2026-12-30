"""Connection settings in the format of the mihomo core, used by the VPN Hub app and Clash-compatible clients.

Field names follow adapter/outbound/*.go of mihomo v1.19.35. Each builder returns one element of
`proxies` without `name`: the caller names it. Pure functions, no SSH and no database.
"""

from __future__ import annotations

from collections.abc import Iterable
from typing import Any

import yaml

from vpnhub.core.i18n import DEFAULT_LANG, Lang
from vpnhub.infra.provisioning import constants as c
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.vpn_uri import check_transport

# The smallest MTU Amnezia itself uses (mobile clients). Works on every network we saw.
TUNNEL_MTU = 1280
TUNNEL_DNS = [c.CLIENT_PRIMARY_DNS, c.CLIENT_SECONDARY_DNS]

# What Xray looks like to the network. Filters in Russia count the connections of a Chrome 133 (the "chrome" of mihomo),
# not those of a Firefox. Every living browser has ML-KEM in its greeting, and Xray 26.9.8 and newer refuse one without
# it; 25.8.3 takes both. Measured in app/core/quiet_test.go (BENCH=browser). Older apps drop the flag.
CORE_FINGERPRINT = "firefox"
CORE_MLKEM = True
# All programs over one connection to the server: without this mihomo opens one for each of them. The numbers that end
# it in time are the defaults of Xray.
XHTTP_REUSE = {"max-connections": "1", "h-max-request-times": "600-900", "h-max-reusable-secs": "1800-3000"}

CHECK_URL = "https://www.gstatic.com/generate_204"
CHECK_INTERVAL = 120
# When a protocol gets blocked, the core leaves it only after a health check. By default an early check needs
# five failures within five seconds, but one blocked attempt alone takes five: people would wait for the
# periodic check. Two failures within CHECK_TIMEOUT (also the limit of the check itself) are enough here.
CHECK_TIMEOUT_MS = 6000
CHECK_MAX_FAILED = 2
GROUP_ALL = "VPN"  # no spaces: the name also goes into the DNS server addresses
GROUP_AUTO = {"ru": "Авто", "en": "Automatic"}
_PRIVATE_NETWORKS = (
    "10.0.0.0/8",
    "100.64.0.0/10",
    "127.0.0.0/8",
    "169.254.0.0/16",
    "172.16.0.0/12",
    "192.168.0.0/16",
    "224.0.0.0/4",
)


def _required(**values: str) -> None:
    missing = [name for name, value in values.items() if not value]
    if missing:
        raise ProvisioningError("internal", f"Не хватает данных для подключения: {', '.join(missing)}")


def _port(value: str) -> int:
    try:
        port = int(value)
    except ValueError:
        port = 0
    if not 0 < port < 65536:
        raise ProvisioningError("internal", f"Неверный порт: {value}")
    return port


def wireguard(
    *, server: str, port: str, client_ip: str, private_key: str, public_key: str, psk: str, params: dict[str, str]
) -> dict[str, Any]:
    _required(client_ip=client_ip, private_key=private_key, public_key=public_key)
    # H1-H4 stay strings: AmneziaWG 2 uses "first-second" ranges there
    # 3 — это не версия протокола, а новая реализация в ядре mihomo: она говорит с серверами всех версий, а старая
    # теряет пакеты с данными, равные по длине служебным (см. awg_params.data_looks_like_greeting)
    awg: dict[str, Any] = {"version": 3}
    for key, value in params.items():
        if value:
            awg[key.lower()] = value if key[0] in "HI" else int(value)
    out: dict[str, Any] = {
        "type": "wireguard",
        "server": server,
        "port": _port(port),
        "ip": client_ip.split("/", maxsplit=1)[0],
        "private-key": private_key,
        "public-key": public_key,
        "allowed-ips": ["0.0.0.0/0"],
        "persistent-keepalive": int(c.PERSISTENT_KEEPALIVE),
        "mtu": TUNNEL_MTU,
        "udp": True,
        "remote-dns-resolve": True,
        "dns": list(TUNNEL_DNS),
        "amnezia-wg-option": awg,
    }
    if psk:
        out["pre-shared-key"] = psk
    return out


def vless(
    *,
    server: str,
    port: str,
    uuid: str,
    public_key: str,
    short_id: str,
    sni: str,
    flow: str,
    network: str,
    path: str,
    mode: str,
) -> dict[str, Any]:
    _required(uuid=uuid, public_key=public_key)
    check_transport(network, flow, path)
    out: dict[str, Any] = {
        "type": "vless",
        "server": server,
        "port": _port(port),
        "uuid": uuid,
        "udp": True,
        "tls": True,
        "servername": sni,
        "client-fingerprint": CORE_FINGERPRINT,
        "reality-opts": {"public-key": public_key, "short-id": short_id, "support-x25519mlkem768": CORE_MLKEM},
        "network": network,
    }
    if flow:
        out["flow"] = flow
    if network == "xhttp":
        out["xhttp-opts"] = {"path": path, "mode": mode or "auto", "reuse-settings": dict(XHTTP_REUSE)}
    return out


def hysteria2(
    *, server: str, port: str, password: str, sni: str, obfs_password: str, cert_sha256: str, hop_ports: str = ""
) -> dict[str, Any]:
    # the certificate is self-signed: without its fingerprint the client could only skip the check
    _required(password=password, cert_sha256=cert_sha256)
    out: dict[str, Any] = {
        "type": "hysteria2",
        "server": server,
        "port": _port(port),
        "password": password,
        "sni": sni,
        "fingerprint": cert_sha256,
    }
    if obfs_password:
        out |= {"obfs": "salamander", "obfs-password": obfs_password}
    if hop_ports:  # a program that knows them does not use `port`; one that does not know them uses only it
        out |= {"ports": hop_ports, "hop-interval": c.HYSTERIA2_HOP_SECONDS}
    return out


def shadowsocks(*, server: str, port: str, method: str, password: str) -> dict[str, Any]:
    _required(method=method, password=password)
    return {
        "type": "ss",
        "server": server,
        "port": _port(port),
        "cipher": method,
        "password": password,
        "udp": True,
    }


def openvpn(*, server: str, port: str, transport: str, ca: str, cert: str, key: str, tls_auth: str) -> dict[str, Any]:
    _required(ca=ca, cert=cert, key=key)
    out: dict[str, Any] = {
        "type": "openvpn",
        "server": server,
        "port": _port(port),
        "proto": transport,
        "cipher": c.OPENVPN_DEFAULT_CIPHER,
        "auth": c.OPENVPN_DEFAULT_HASH,
        "ca": ca,
        "cert": cert,
        "key": key,
        "mtu": TUNNEL_MTU,
        "udp": True,
        "remote-dns-resolve": True,
        "dns": list(TUNNEL_DNS),
    }
    if tls_auth:
        out |= {"tls-auth": tls_auth, "key-direction": "1"}
    return out


def _unique(name: str, taken: set[str]) -> str:
    out, n = name, 2
    while out in taken:
        out, n = f"{name} ({n})", n + 1
    taken.add(out)
    return out


def direct_rule(site: str) -> str:
    """Rule for one entry of the direct list (see services/direct_sites.normalize)."""
    if "/" in site:
        return f"{'IP-CIDR6' if ':' in site else 'IP-CIDR'},{site},DIRECT,no-resolve"
    return f"DOMAIN-SUFFIX,{site},DIRECT"


def subscription(
    servers: Iterable[tuple[str, list[tuple[str, dict[str, Any]]]]],
    direct_sites: Iterable[str],
    lang: Lang = DEFAULT_LANG,
) -> str:
    """Complete config for a Clash-compatible client: servers as (name, [(protocol label, core)]).

    Each server is a `fallback` group over its protocols, "Авто" is the same over the servers. With no
    servers the traffic is rejected rather than sent around the VPN.
    """
    auto = GROUP_AUTO[lang]
    taken = {GROUP_ALL, auto, "DIRECT", "REJECT"}
    proxies: list[dict[str, Any]] = []
    groups: list[dict[str, Any]] = []
    check = {
        "type": "fallback",
        "url": CHECK_URL,
        "interval": CHECK_INTERVAL,
        "timeout": CHECK_TIMEOUT_MS,
        "max-failed-times": CHECK_MAX_FAILED,
    }
    for title, connections in servers:
        if not connections:
            continue
        group = _unique(title, taken)
        names = []
        for label, core in connections:
            name = _unique(f"{group} · {label}", taken)
            proxies.append({"name": name, **core})
            names.append(name)
        groups.append({"name": group, **check, "proxies": names})
    names = [g["name"] for g in groups]
    top: list[dict[str, Any]] = [
        {"name": GROUP_ALL, "type": "select", "proxies": [auto, *names] if names else ["REJECT"]}
    ]
    if names:
        top.append({"name": auto, **check, "proxies": names})
    config = {
        "mode": "rule",
        "ipv6": False,
        "dns": {
            "enable": True,
            "ipv6": False,
            "enhanced-mode": "fake-ip",
            "fake-ip-range": "198.18.0.1/16",
            "default-nameserver": list(TUNNEL_DNS),
            "nameserver": [f"https://{ip}/dns-query#{GROUP_ALL}" for ip in TUNNEL_DNS],
            "direct-nameserver": ["system"],
        },
        "proxies": proxies,
        "proxy-groups": [*top, *groups],
        "rules": [
            *(direct_rule(site) for site in direct_sites),
            *(f"IP-CIDR,{net},DIRECT,no-resolve" for net in _PRIVATE_NETWORKS),
            f"MATCH,{GROUP_ALL}",
        ],
    }
    text: str = yaml.safe_dump(config, allow_unicode=True, sort_keys=False, width=4096)
    return text
