"""Settings for the mihomo core: exact output per protocol and the subscription file."""

from __future__ import annotations

import json

import pytest
import yaml

from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import core_config
from vpnhub.infra.provisioning.awg_params import AwgParams
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners import ClientMaterial, ServerMaterial
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.hysteria2 import HysteriaProvisioner
from vpnhub.infra.provisioning.provisioners.openvpn import OpenVpnProvisioner
from vpnhub.infra.provisioning.provisioners.outline import OutlineProvisioner
from vpnhub.infra.provisioning.provisioners.xray import XrayProvisioner

pytestmark = pytest.mark.unit

IP = "203.0.113.10"
WG_CLIENT = ClientMaterial(client_id="CPUB", client_private_key="CPRIV", client_public_key="CPUB", client_ip="10.8.1.7")


def _params(**extra: str) -> AwgParams:
    base = {"jc": "4", "jmin": "10", "jmax": "50", "s1": "20", "s2": "30", "s3": "40", "s4": "5"}
    return AwgParams(**{**base, "h1": "5-9", "h2": "10-20", "h3": "21-30", "h4": "31-40", "i1": "<r 2>", **extra})


def test__awg2__full_parameter_set():
    prov = AwgProvisioner(pc.AWG, material=ServerMaterial(server_public_key="SPUB", psk="PSK"), params=_params())
    assert prov.build_core(server_ip=IP, port="", client=WG_CLIENT) == {
        "type": "wireguard",
        "server": IP,
        "port": 55424,
        "ip": "10.8.1.7",
        "private-key": "CPRIV",
        "public-key": "SPUB",
        "pre-shared-key": "PSK",
        "allowed-ips": ["0.0.0.0/0"],
        "persistent-keepalive": 25,
        "mtu": 1280,
        "udp": True,
        "remote-dns-resolve": True,
        "dns": ["1.1.1.1", "1.0.0.1"],
        "amnezia-wg-option": {
            "version": 3,
            **{"jc": 4, "jmin": 10, "jmax": 50, "s1": 20, "s2": 30, "s3": 40, "s4": 5},
            **{"h1": "5-9", "h2": "10-20", "h3": "21-30", "h4": "31-40", "i1": "<r 2>"},
        },
    }


def test__awg_legacy__no_s3_s4_and_headers_stay_strings():
    prov = AwgProvisioner(
        pc.AWG_LEGACY,
        material=ServerMaterial(server_public_key="SPUB", psk="PSK"),
        params=_params(h1="1755269708", i1=""),
    )
    awg = prov.build_core(server_ip=IP, port="55425", client=WG_CLIENT)["amnezia-wg-option"]
    assert awg["h1"] == "1755269708"
    assert not {"s3", "s4", "i1"} & set(awg)


XRAY = ServerMaterial(xray_public_key="PBK", short_id="0123456789abcdef", site="www.bing.com", xhttp_path="/p4th")


def test__xray__reality_with_vision():
    core = XrayProvisioner(pc.XRAY, material=XRAY).build_core(
        server_ip=IP, port="443", client=ClientMaterial(client_id="uuid-1")
    )
    assert core == {
        "type": "vless",
        "server": IP,
        "port": 443,
        "uuid": "uuid-1",
        "udp": True,
        "tls": True,
        "servername": "www.bing.com",
        "client-fingerprint": "firefox",
        "reality-opts": {"public-key": "PBK", "short-id": "0123456789abcdef", "support-x25519mlkem768": True},
        "network": "tcp",
        "flow": "xtls-rprx-vision",
    }


def test__xray_xhttp__path_and_mode_without_flow():
    core = XrayProvisioner(pc.XRAY_XHTTP, material=XRAY).build_core(
        server_ip=IP, port="2087", client=ClientMaterial(client_id="uuid-1")
    )
    assert core["network"] == "xhttp"
    assert core["xhttp-opts"] == {
        "path": "/p4th",
        "mode": "auto",
        # one connection for all programs; mihomo wants texts here
        "reuse-settings": {
            "max-connections": "1",
            "h-max-request-times": "600-900",
            "h-max-reusable-secs": "1800-3000",
        },
    }
    assert "flow" not in core


def test__hysteria2__certificate_is_pinned_and_never_skipped():
    material = ServerMaterial(hysteria_obfs_password="OBFS", hysteria_cert_sha256="AA:BB", site="www.bing.com")
    core = HysteriaProvisioner(pc.HYSTERIA2, material=material).build_core(
        server_ip=IP, port="443", client=ClientMaterial(client_id="c", client_private_key="secret")
    )
    assert core == {
        "type": "hysteria2",
        "server": IP,
        "port": 443,
        "password": "secret",
        "sni": "www.bing.com",
        "fingerprint": "AA:BB",
        "obfs": "salamander",
        "obfs-password": "OBFS",
    }


def test__hysteria2__no_fingerprint__refused():
    prov = HysteriaProvisioner(pc.HYSTERIA2, material=ServerMaterial(hysteria_obfs_password="OBFS"))
    with pytest.raises(ProvisioningError):
        prov.build_core(server_ip=IP, port="443", client=ClientMaterial(client_id="c", client_private_key="secret"))


def test__outline__port_comes_from_the_key():
    blob = json.dumps({"method": "chacha20-ietf-poly1305", "password": "pw", "port": "9443", "access_url": ""})
    core = OutlineProvisioner(pc.OUTLINE, material=ServerMaterial()).build_core(
        server_ip=IP, port="8443", client=ClientMaterial(client_id="1", client_private_key=blob)
    )
    assert core == {
        "type": "ss",
        "server": IP,
        "port": 9443,
        "cipher": "chacha20-ietf-poly1305",
        "password": "pw",
        "udp": True,
    }


def test__openvpn__tls_auth_without_comments():
    material = ServerMaterial(ca_cert="CA", ta_key="# comment\n-----BEGIN-----\nkey", transport="tcp")
    core = OpenVpnProvisioner(pc.OPENVPN, material=material).build_core(
        server_ip=IP, port="1194", client=ClientMaterial(client_id="1", client_private_key='{"priv": "K", "cert": "C"}')
    )
    assert (core["proto"], core["cipher"], core["auth"]) == ("tcp", "AES-256-GCM", "SHA512")
    assert (core["ca"], core["cert"], core["key"]) == ("CA", "C", "K")
    assert (core["tls-auth"], core["key-direction"]) == ("-----BEGIN-----\nkey\n", "1")


@pytest.mark.parametrize("port", ["", "abc", "0", "70000"])
def test__bad_port__refused(port):
    with pytest.raises(ProvisioningError):
        core_config.shadowsocks(server=IP, port=port, method="m", password="p")


# ---- subscription ------------------------------------------------------------


def test__subscription__server_groups_and_direct_sites():
    ss = core_config.shadowsocks(server=IP, port="1", method="m", password="p")
    text = core_config.subscription(
        [("Амстердам", [("Xray", ss), ("AmneziaWG", ss)]), ("Амстердам", [("Xray", ss)]), ("Пустой", [])],
        ["bank.ru", "203.0.113.0/24", "2001:db8::/32"],
    )
    config = yaml.safe_load(text)
    groups = {g["name"]: g for g in config["proxy-groups"]}
    assert groups["VPN"]["proxies"] == ["Авто", "Амстердам", "Амстердам (2)"]
    assert groups["Авто"]["proxies"] == ["Амстердам", "Амстердам (2)"]
    assert groups["Амстердам"]["proxies"] == ["Амстердам · Xray", "Амстердам · AmneziaWG"]
    names = [p["name"] for p in config["proxies"]]
    assert len(names) == len(set(names)) == 3
    assert config["rules"][:3] == [
        "DOMAIN-SUFFIX,bank.ru,DIRECT",
        "IP-CIDR,203.0.113.0/24,DIRECT,no-resolve",
        "IP-CIDR6,2001:db8::/32,DIRECT,no-resolve",
    ]
    assert config["rules"][-1] == "MATCH,VPN"
    # names are looked up through the VPN; only direct sites use the DNS of the local network
    assert all(server.endswith("#VPN") for server in config["dns"]["nameserver"])
    assert config["dns"]["direct-nameserver"] == ["system"]


def test__subscription__blocked_protocol_is_left_quickly():
    ss = {"type": "ss", "server": "192.0.2.1", "port": 1}
    config = yaml.safe_load(core_config.subscription([("Server", [("Xray", ss), ("Hysteria2", ss)])], []))
    groups = [g for g in config["proxy-groups"] if g["type"] == "fallback"]
    assert len(groups) == 2
    for group in groups:
        # one attempt through a silent server takes the core five seconds, so the second failure
        # must still fall into this window; otherwise people wait for the periodic check
        assert group["timeout"] > 5500
        assert group["max-failed-times"] == 2


def test__subscription__no_servers__traffic_is_rejected_not_leaked():
    config = yaml.safe_load(core_config.subscription([], []))
    assert config["proxy-groups"] == [{"name": "VPN", "type": "select", "proxies": ["REJECT"]}]
    assert config["rules"][-1] == "MATCH,VPN"


def test__subscription__server_named_like_a_builtin__does_not_collide():
    ss = core_config.shadowsocks(server=IP, port="1", method="m", password="p")
    config = yaml.safe_load(core_config.subscription([("DIRECT", [("Xray", ss)]), ("VPN", [("Xray", ss)])], []))
    names = [g["name"] for g in config["proxy-groups"]]
    assert names == ["VPN", "Авто", "DIRECT (2)", "VPN (2)"]
