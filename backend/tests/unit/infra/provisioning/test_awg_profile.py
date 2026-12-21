"""Golden native AWG exports and adoption boundaries. No network.

fixtures/awg/* are synthetic: server configs in the shape Hub's templates write (and a 3.1-shaped one
with the fields amnezia-client 5.1.1.10 treats as AWG 3.1), plus the vpn:// exports Hub produced for
them. They lock Hub's own format; they are not captured from real Amnezia clients.
"""

import json
import random
from pathlib import Path

import pytest

from vpnhub.infra.provisioning import awg_builds, vpn_uri
from vpnhub.infra.provisioning import constants as c
from vpnhub.infra.provisioning.awg_params import AwgParams, generate
from vpnhub.infra.provisioning.awg_profile import compatibility, migration_preview, update_preview
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ServerMaterial

pytestmark = pytest.mark.unit

FIXTURES = Path(__file__).parent / "fixtures" / "awg"
_SERVER_PUB = "Zml4dHVyZS1zZXJ2ZXItcHVibGljMDAwMDAwMDAwMDA="
_PSK = "Zml4dHVyZS1wc2swMDAwMDAwMDAwMDAwMDAwMDAwMDA="
_PEER = "Zml4dHVyZS1wZWVyLW9uZTAwMDAwMDAwMDAwMDAwMDA="
_CLIENT_PRIV = "Zml4dHVyZS1jbGllbnQtcHJpdmF0ZTAwMDAwMDAwMDA="


def _fixture(name: str) -> str:
    return (FIXTURES / name).read_text(encoding="utf-8")


@pytest.mark.parametrize("proto", ["awg", "awg_legacy"])
def test_awg_export_round_trip(proto: str) -> None:
    modern = proto == "awg"
    profile = "2.0" if modern else "legacy"
    params = generate(modern, random.Random(45))
    saved = params.as_dict()
    info = compatibility(proto, saved, None)
    assert info and info["savedProfile"] == profile and info["observedBinary"] is None
    assert info["expectedBase"] == awg_builds.default(proto).image
    assert info["platforms"] == ["linux/amd64"] and info["build"]["match"] is None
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


def test_legacy_server_conf_is_read_without_2_0_fields() -> None:
    params = AwgParams.from_server_conf(_fixture("legacy_wg0.conf"), False)
    assert (params.jc, params.jmin, params.jmax, params.s1, params.s2) == ("4", "10", "50", "72", "56")
    assert (params.h1, params.h4) == ("1029384756", "3044556677")
    assert params.s3 == params.s4 == params.protocol_version == ""
    assert (params.subnet_address, params.subnet_cidr) == ("10.8.1.0", "24")
    assert compatibility("awg_legacy", params.as_dict(), None)["savedProfile"] == "legacy"


def test_2_0_server_conf_is_read_with_ranges_and_s3_s4() -> None:
    params = AwgParams.from_server_conf(_fixture("awg2_awg0.conf"), True)
    assert (params.s3, params.s4, params.protocol_version) == ("32", "16", "2")
    assert params.h1 == "100000000-199999999" and params.i1.startswith("<r 2>")
    assert compatibility("awg", params.as_dict(), None)["savedProfile"] == "2.0"


def test_3_1_server_conf_is_refused_without_leaking_values() -> None:
    with pytest.raises(ProvisioningError) as error:
        AwgParams.from_server_conf(_fixture("awg31_awg0.conf"), True)
    assert error.value.code == "awg_unsupported"
    assert "synthetic-header-protection-key" not in str(error.value)


@pytest.mark.parametrize(("proto", "name"), [("awg", "awg2"), ("awg_legacy", "legacy")])
def test_export_matches_golden_fixture(proto: str, name: str) -> None:
    spec = c.spec_by_id(proto)
    conf = _fixture("awg2_awg0.conf" if proto == "awg" else "legacy_wg0.conf")
    prov = AwgProvisioner(
        spec,
        params=AwgParams.from_server_conf(conf, spec.is_awg2),
        material=ServerMaterial(server_public_key=_SERVER_PUB, psk=_PSK),
    )
    client = ClientMaterial(
        client_id=_PEER, client_private_key=_CLIENT_PRIV, client_public_key=_PEER, client_ip="10.8.1.1"
    )
    art = prov.build_artifact(server_ip="192.0.2.10", port=spec.default_port, server_name="Fixture", client=client)
    golden = _fixture(f"{name}_export.json")
    exported = vpn_uri.decode_vpn_url(art.vpn_url)
    # the JSON payload is compared byte for byte; the zlib stream may differ between zlib builds
    assert json.dumps(exported, ensure_ascii=False, indent=4) + "\n" == golden
    assert vpn_uri.decode_vpn_url(_fixture(f"{name}_export.vpn").strip()) == json.loads(golden)
    awg = exported["containers"][0]["awg"]
    assert awg.get("protocol_version") == ("2" if proto == "awg" else None)


def test_update_preview_lists_consequences_and_rollback() -> None:
    default = awg_builds.default("awg")
    newer = next(b for b in awg_builds.for_proto("awg") if b.status == "unverified")
    params = AwgParams.from_server_conf(_fixture("awg2_awg0.conf"), True).as_dict()
    preview = update_preview(
        "awg",
        params,
        build_id=default.id,
        build_image=default.image,
        observed_image=default.image,
        new_fields_detected=False,
        target_id=newer.id,
        peers=3,
    )
    assert preview["blocked"] is None and preview["requiresExperimental"] is True
    assert preview["changes"]["imageFrom"] == default.image and preview["changes"]["imageTo"] == newer.image
    assert preview["changes"]["keysKept"] and preview["changes"]["peersKept"] and preview["changes"]["peers"] == 3
    assert preview["rollback"] == {"possible": True, "buildId": default.id}
    assert preview["target"]["missingEvidence"] == list(awg_builds.EVIDENCE_STEPS)


@pytest.mark.parametrize(
    ("target", "kwargs", "blocked"),
    [
        ("legacy-20231003", {}, "awg.cross_profile"),
        ("nope", {}, "awg.unknown_build"),
        ("awg2-3.1.20261116", {"build_id": "awg2-3.1.20261116"}, "awg.already_on_build"),
        ("awg2-3.1.20261221", {"new_fields_detected": True}, "awg.unsupported_profile"),
        ("awg2-3.1.20261221", {"params": None}, "awg.no_params"),
    ],
)
def test_update_preview_refusals(target: str, kwargs: dict, blocked: str) -> None:
    params = kwargs.pop("params", {"jc": "4"})
    base = {"build_id": None, "build_image": None, "observed_image": None, "new_fields_detected": False} | kwargs
    preview = update_preview("awg", params, target_id=target, peers=0, **base)
    assert preview["blocked"] == blocked


def test_update_preview_unknown_record_has_no_rollback_target() -> None:
    preview = update_preview(
        "awg",
        {"jc": "4"},
        build_id=None,
        build_image=None,
        observed_image=None,
        new_fields_detected=False,
        target_id="awg2-3.1.20261116",
        peers=0,
    )
    assert preview["blocked"] is None and preview["rollback"] == {"possible": False, "buildId": None}
    assert preview["current"]["recorded"] is None and preview["current"]["match"] is None


def test_migration_preview_2_0_to_3_1_shares_the_container_and_has_no_rollback() -> None:
    preview = migration_preview(
        "awg", {"jc": "4"}, new_fields_detected=False, configs=5, users=2, external_clients=1, installed={"awg"}
    )
    assert preview is not None and preview["serverKeyInBackup"] is False
    (target,) = preview["targets"]
    assert target["profile"] == "3.1" and target["hubInstalls"] is False
    assert target["sharedContainer"] and target["accessLost"] and target["keysReissued"]
    assert target["rollbackPossible"] is False and target["clientAppMin"] == "5.0.2.1"
    assert (target["configsToReissue"], target["usersAffected"], target["externalClients"]) == (5, 2, 1)


def test_migration_preview_legacy_keeps_the_old_container() -> None:
    preview = migration_preview(
        "awg_legacy", None, new_fields_detected=False, configs=1, users=1, external_clients=0, installed={"awg"}
    )
    assert preview is not None
    two, three = preview["targets"]
    assert two["profile"] == "2.0" and two["hubInstalls"] and two["rollbackPossible"] and not two["accessLost"]
    assert two["containerBusy"] is True and two["clientAppMin"] is None
    assert three["profile"] == "3.1" and three["hubInstalls"] is False
