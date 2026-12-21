"""Read-only AWG compatibility evidence for the owner. Never guess a running binary."""

from __future__ import annotations

from functools import lru_cache

from vpnhub.infra.provisioning.templates import load_protocol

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


@lru_cache(maxsize=2)
def _base_image(proto: str) -> str:
    return load_protocol(proto, "Dockerfile").splitlines()[0].removeprefix("FROM ")


def compatibility(proto: str, params: dict | None, observed: str | None) -> dict | None:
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
    return {
        "savedProfile": profile,
        "exportFormat": ("2" if proto == "awg" else "legacy") if profile in ("2.0", "legacy") else None,
        "expectedBase": _base_image(proto),
        "observedBinary": observed or None,
        "platform": "linux/amd64",
    }
