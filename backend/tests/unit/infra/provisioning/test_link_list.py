"""The one link as a list of links: what INCY gets instead of the Clash config."""

from __future__ import annotations

import base64
import json
from urllib.parse import parse_qs, unquote, urlsplit

import pytest

from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import link_list
from vpnhub.infra.provisioning.awg_params import AwgParams
from vpnhub.infra.provisioning.provisioners import ClientMaterial, ConfigArtifact, ServerMaterial
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.hysteria2 import HysteriaProvisioner
from vpnhub.infra.provisioning.provisioners.outline import OutlineProvisioner
from vpnhub.infra.provisioning.provisioners.xray import XrayProvisioner

pytestmark = pytest.mark.unit

IP = "203.0.113.10"
XRAY = ServerMaterial(xray_public_key="PBK", short_id="0123456789abcdef", site="www.bing.com", xhttp_path="/p4th")
PARAMS = {"jc": "4", "jmin": "10", "jmax": "50", "s1": "20", "s2": "30", "s3": "40", "s4": "5"}
PARAMS |= {"h1": "5-9", "h2": "10-20", "h3": "21-30", "h4": "31-40"}


def _maker(prov, client: ClientMaterial, port: str = "443") -> link_list.MakeArtifact:
    return lambda name: prov.build_artifact(server_ip=IP, port=port, server_name=name, client=client)


def _unpack(text: str) -> tuple[list[str], dict]:
    *links, routing = text.splitlines()
    prefix = "incy://routing/onadd/"
    assert routing.startswith(prefix)
    return links, json.loads(base64.b64decode(routing.removeprefix(prefix)))


def test__every_protocol__one_line_with_a_name_a_person_understands():
    xray_client = ClientMaterial(client_id="uuid-1")
    hysteria = ServerMaterial(hysteria_obfs_password="0bfs", hysteria_cert_sha256="AA:BB", site="a.example")
    outline_key = '{"method": "chacha20-ietf-poly1305", "password": "pw"}'
    awg = AwgProvisioner(
        pc.AWG, material=ServerMaterial(server_public_key="SPUB", psk="PSK"), params=AwgParams(**PARAMS)
    )
    awg_client = ClientMaterial("CPUB", "CPRIV", "CPUB", "10.8.1.7")
    text = link_list.subscription(
        [
            (
                "Амстердам",
                [
                    (pc.XRAY, _maker(XrayProvisioner(pc.XRAY, material=XRAY), xray_client)),
                    (pc.XRAY_XHTTP, _maker(XrayProvisioner(pc.XRAY_XHTTP, material=XRAY), xray_client, "8443")),
                    (
                        pc.HYSTERIA2,
                        _maker(HysteriaProvisioner(pc.HYSTERIA2, material=hysteria), ClientMaterial("x", "p@ss")),
                    ),
                    (pc.AWG, _maker(awg, awg_client, "55424")),
                    (pc.OUTLINE, _maker(OutlineProvisioner(pc.OUTLINE), ClientMaterial("x", outline_key))),
                ],
            )
        ],
        [],
    )
    links, _ = _unpack(text)
    assert [unquote(urlsplit(link).fragment) for link in links] == [
        f"Амстердам · {spec.label}" for spec in (pc.XRAY, pc.XRAY_XHTTP, pc.HYSTERIA2, pc.AWG, pc.OUTLINE)
    ]
    reality, xhttp, hy2, wg, ss = (urlsplit(link) for link in links)
    assert (reality.scheme, reality.netloc) == ("vless", f"uuid-1@{IP}:443")
    assert parse_qs(reality.query)["flow"] == ["xtls-rprx-vision"]
    assert parse_qs(xhttp.query)["type"] == ["xhttp"]
    assert parse_qs(xhttp.query)["path"] == ["/p4th"]
    assert (hy2.scheme, hy2.username, hy2.port) == ("hysteria2", "p%40ss", 443)
    assert ss.scheme == "ss"
    assert wg.scheme == "awg"
    conf = base64.urlsafe_b64decode(wg.netloc + "=" * (-len(wg.netloc) % 4)).decode()
    assert conf.startswith("[Interface]")
    assert "PrivateKey = CPRIV" in conf
    assert f"Endpoint = {IP}:55424" in conf


def test__openvpn__has_no_link_and_is_left_out():
    def never(_name: str) -> ConfigArtifact:
        raise AssertionError("nobody needs its file here")

    assert _unpack(link_list.subscription([("A", [(pc.OPENVPN, never)])], []))[0] == []


def test__same_names__stay_apart():
    make = _maker(XrayProvisioner(pc.XRAY, material=XRAY), ClientMaterial(client_id="u"))
    links, _ = _unpack(link_list.subscription([("A", [(pc.XRAY, make)]), ("A", [(pc.XRAY, make)])], []))
    assert [unquote(urlsplit(link).fragment) for link in links] == ["A · Xray", "A · Xray (2)"]


def test__sites_past_the_vpn__go_with_the_servers():
    _, routing = _unpack(link_list.subscription([], ["bank.ru", "203.0.113.0/24", "2001:db8::/32"]))
    assert routing["DirectSites"] == ["domain:bank.ru"]
    assert routing["DirectIp"][:2] == ["203.0.113.0/24", "2001:db8::/32"]
    assert "192.168.0.0/16" in routing["DirectIp"]
    assert routing["GlobalProxy"] == "true"
