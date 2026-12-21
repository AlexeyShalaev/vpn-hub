"""Read-only AWG compatibility evidence for the owner. Never guess a running binary."""

from __future__ import annotations

from vpnhub.infra.provisioning import awg_builds
from vpnhub.infra.provisioning.constants import spec_by_id

# amnezia-client 5.1.1.10, AwgProtocolConfig::hasAwg3Params.
_NEW_FIELDS = frozenset(
    {
        "headerprotectionkey",
        "contentpaddingaddition",
        "rekeyaftertime",
        "rekeytimeout",
        "rejectaftertime",
        "keepalivetimeout",
        "maxhandshakeattempts",
    }
)


def has_new_fields(params: dict) -> bool:
    for key, value in params.items():
        name = str(key).lower()
        if not value or not str(value).strip():
            continue
        if name in _NEW_FIELDS or (
            name in ("randomtrailers", "disablecookies") and str(value).strip().lower() != "off"
        ):
            return True
    return False


def build_state(build_id: str | None, build_image: str | None, observed_image: str | None) -> dict:
    """Recorded (at install) vs observed (by sync) build. `match` is None when either side is unknown."""
    recorded = awg_builds.get(build_id)
    observed = awg_builds.identify(observed_image)
    return {
        "recordedId": build_id or None,
        "recorded": awg_builds.public(recorded) if recorded else None,
        "recordedImage": build_image or None,
        "observedImage": observed_image or None,
        "observedId": observed.id if observed else None,
        "match": awg_builds.same_build(build_image, observed_image),
    }


def compatibility(
    proto: str,
    params: dict | None,
    observed: str | None,
    *,
    build_id: str | None = None,
    build_image: str | None = None,
    observed_image: str | None = None,
    new_fields_detected: bool = False,
) -> dict | None:
    if proto not in ("awg", "awg_legacy"):
        return None
    profile = "unknown"
    if params and has_new_fields(params):
        profile = "unsupported"
    elif params and all(
        str(params.get(key) or "").strip() for key in ("jc", "jmin", "jmax", "s1", "s2", "h1", "h2", "h3", "h4")
    ):
        # Legacy generation stores S3/S4 too, but its template and native export omit them.
        modern = any("-" in str(params[key]) for key in ("h1", "h2", "h3", "h4")) or (
            proto == "awg" and any(str(params.get(k) or "").strip() for k in ("s3", "s4"))
        )
        if modern and proto == "awg" and params.get("protocol_version") in (None, "", "2"):
            profile = "2.0"
        elif not modern and proto == "awg_legacy" and not params.get("protocol_version"):
            profile = "legacy"
    default = awg_builds.default(proto)
    return {
        "savedProfile": profile,
        "exportFormat": ("2" if proto == "awg" else "legacy") if profile in ("2.0", "legacy") else None,
        "expectedBase": default.image,
        "observedBinary": observed or None,
        "platform": ", ".join(default.platform_names),
        "platforms": list(default.platform_names),
        # the live config on the node has 3.1 fields (a refused takeover or a change outside Hub)
        "newFieldsDetected": new_fields_detected or profile == "unsupported",
        "build": build_state(build_id, build_image, observed_image),
        "builds": [awg_builds.public(b) for b in awg_builds.for_proto(proto)],
    }


# Profile Hub writes for each protocol, and the documented minimum client app versions.
PROTO_PROFILE = {"awg": "2.0", "awg_legacy": "legacy"}
_MIGRATION_DOC = "https://docs.amnezia.org/ru/documentation/instructions/new-amneziawg-selfhosted/"
# AmneziaVPN 5.0.2.1+ is what the official 2.0 → 3.1 guide requires; no official minimum is published for 2.0.
_CLIENT_APP_MIN = {"3.1": "5.0.2.1", "2.0": None}


def update_preview(
    proto: str,
    params: dict | None,
    *,
    build_id: str | None,
    build_image: str | None,
    observed_image: str | None,
    new_fields_detected: bool,
    target_id: str | None,
    peers: int,
) -> dict:
    """What a same-profile build update would change. `blocked` is an i18n key when it is refused."""
    target = awg_builds.get(target_id)
    previous = awg_builds.get(build_id)
    info = compatibility(proto, params, None, new_fields_detected=new_fields_detected)
    blocked = None
    if target is None:
        blocked = "awg.unknown_build"
    elif target.proto != proto:
        blocked = "awg.cross_profile"
    elif info is None or info["newFieldsDetected"]:
        blocked = "awg.unsupported_profile"
    elif not params:
        blocked = "awg.no_params"
    elif target.id == build_id and awg_builds.same_build(build_image, observed_image) is not False:
        blocked = "awg.already_on_build"
    return {
        "proto": proto,
        "profile": PROTO_PROFILE.get(proto),
        "current": build_state(build_id, build_image, observed_image),
        "target": awg_builds.public(target) if target else None,
        "changes": {
            "imageFrom": build_image or observed_image or None,
            "imageTo": target.image if target else None,
            "containerRebuild": True,
            "shortDowntime": True,
            "keysKept": True,
            "peersKept": True,
            "paramsKept": True,
            "peers": peers,
        },
        # rollback = the same rebuild with the previous build; unknown for nodes without a record
        "rollback": {"possible": previous is not None, "buildId": previous.id if previous else None},
        "requiresExperimental": bool(target and target.status == "unverified"),
        "blocked": blocked,
    }


def migration_preview(
    proto: str,
    params: dict | None,
    *,
    new_fields_detected: bool,
    configs: int,
    users: int,
    external_clients: int,
    installed: set[str],
) -> dict | None:
    """Cross-profile change (Legacy → 2.0, 2.0 → 3.1): consequences only, Hub never performs it."""
    info = compatibility(proto, params, None, new_fields_detected=new_fields_detected)
    if info is None:
        return None
    awg2 = spec_by_id("awg").container
    targets = []
    for target in ("2.0", "3.1") if proto == "awg_legacy" else ("3.1",):
        # 2.0 and 3.1 share the amnezia-awg2 container; Legacy runs in its own container.
        shared = proto == "awg"
        targets.append(
            {
                "profile": target,
                "hubInstalls": target == "2.0",
                "container": awg2,
                "sharedContainer": shared,
                "containerBusy": shared or "awg" in installed,
                "accessLost": shared,
                "keysReissued": True,
                "configsToReissue": configs,
                "usersAffected": users,
                "externalClients": external_clients,
                "rollbackPossible": not shared,
                "clientAppMin": _CLIENT_APP_MIN[target],
                "source": _MIGRATION_DOC,
            }
        )
    return {
        "proto": proto,
        "profile": info["savedProfile"],
        "newFieldsDetected": info["newFieldsDetected"],
        # Hub stores only public server material, so the server private key is not in its backups
        "serverKeyInBackup": False,
        "targets": targets,
    }
