"""Golden native AWG exports and adoption boundaries. No network."""

import json
import random

import pytest

from vpnhub.infra.provisioning import vpn_uri
from vpnhub.infra.provisioning.awg_params import AwgParams, generate
from vpnhub.infra.provisioning.awg_profile import compatibility
from vpnhub.infra.provisioning.errors import ProvisioningError

pytestmark = pytest.mark.unit


@pytest.mark.parametrize(
    ("proto", "profile", "digest"),
    [
        ("awg", "2.0", "e6ac67745f024e3e41a4897b8e72f090cd15c375e42c7e3e6f9c981e057edafd"),
        ("awg_legacy", "legacy", "ea050861bd2012a6265817636ce7c0c15764ef955782d953cef42e05c1381250"),
    ],
)
def test_awg_export_round_trip(proto: str, profile: str, digest: str) -> None:
    modern = proto == "awg"
    params = generate(modern, random.Random(45))
    saved = params.as_dict()
    info = compatibility(proto, saved, None)
    assert info and info["savedProfile"] == profile and info["observedBinary"] is None
    assert info["expectedBase"].endswith("@sha256:" + digest)
    config = vpn_uri.build_awg_native_config(
        container="amnezia-awg2" if modern else "amnezia-awg",
        is_awg2=modern,
        server_ip="192.0.2.1",
        server_name="Demo",
        port="12345",
        params=AwgParams.from_dict(saved),
        conf_text="[Interface]",
        client_ip="10.0.0.2",
        client_priv_key="fake",
        client_pub_key="demo",
        server_pub_key="fixture",
        psk="example",
    )
    restored = vpn_uri.decode_vpn_url(vpn_uri.encode_vpn_url(config))
    assert restored == config
    awg = restored["containers"][0]["awg"]
    assert awg.get("protocol_version") == ("2" if modern else None)
    assert ("S4" in json.loads(awg["last_config"])) is modern
    assert params.as_dict() == saved


def test_new_fields_never_silently_adopted_as_v2() -> None:
    params = {"protocol_version": "2"}
    assert compatibility("awg", params, None)["savedProfile"] == "unknown"
    params["HeaderProtectionKey"] = "synthetic-sensitive-value"
    info = compatibility("awg", params, None)
    assert info["savedProfile"] == "unsupported"
    with pytest.raises(ProvisioningError) as error:
        AwgParams.from_server_conf("[Interface]\nHeaderProtectionKey = synthetic-sensitive-value", True)
    assert "synthetic-sensitive-value" not in str(error.value)
    assert "synthetic-sensitive-value" not in str(info)
