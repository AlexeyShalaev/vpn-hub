"""AmneziaWG build manifest: the single source of truth for the base images Hub builds from.

Each entry pins an upstream image by its registry index digest and lists the per-platform
digests read from the public registry. ``status`` says what was actually checked:

* ``default`` is what a new install of the protocol uses unless the owner picks another build;
* ``verified`` has passed the whole stand path (install, client import, re-issue, restore);
* ``unverified`` is a registry digest only. The owner must confirm it explicitly.

``missing`` lists the stand steps that have no recorded evidence for the entry. Update steps are in
docs/owner/vpn.md (section "Сборки AmneziaWG"); tests/unit/infra/provisioning/test_awg_builds.py guards
the format and the rendered Dockerfile.
"""

from __future__ import annotations

import re
import shlex
from dataclasses import dataclass
from typing import Literal

Status = Literal["default", "verified", "unverified"]

# Stand steps a build needs before it can be called verified.
EVIDENCE_STEPS: tuple[str, ...] = ("install", "client_import", "reissue", "restore")

# `uname -m` → Docker platform. Unknown machines map to None and fail the preflight.
_MACHINE_PLATFORMS: dict[str, str] = {
    "x86_64": "linux/amd64",
    "amd64": "linux/amd64",
    "aarch64": "linux/arm64",
    "arm64": "linux/arm64",
    "armv7l": "linux/arm/v7",
    "armv6l": "linux/arm/v6",
    "i386": "linux/386",
    "i686": "linux/386",
    "ppc64le": "linux/ppc64le",
    "s390x": "linux/s390x",
    "riscv64": "linux/riscv64",
}

_DIGEST_RE = re.compile(r"sha256:[0-9a-f]{64}")

# Container labels written by the rendered Dockerfile (see scripts/awg*/Dockerfile).
LABEL_BASE_NAME = "org.opencontainers.image.base.name"
LABEL_BASE_DIGEST = "org.opencontainers.image.base.digest"
LABEL_BUILD = "io.vpnhub.awg.build"


@dataclass(frozen=True)
class AwgBuild:
    id: str
    proto: str  # awg | awg_legacy
    profile: str  # config profile written by Hub: "2.0" | "legacy"
    repo: str
    tag: str
    index_digest: str  # digest FROM pins; for single-platform images it equals the platform digest
    platforms: tuple[tuple[str, str], ...]  # (docker platform, image digest)
    status: Status
    verified_at: str  # ISO date the registry data was read
    evidence: str
    missing: tuple[str, ...] = EVIDENCE_STEPS

    @property
    def image(self) -> str:
        return f"{self.repo}@{self.index_digest}"

    @property
    def platform_names(self) -> tuple[str, ...]:
        return tuple(name for name, _ in self.platforms)

    def digests(self) -> set[str]:
        return {self.index_digest, *(digest for _, digest in self.platforms)}


BUILDS: tuple[AwgBuild, ...] = (
    AwgBuild(
        id="awg2-3.1.20261116",
        proto="awg",
        profile="2.0",
        repo="amneziavpn/amneziawg-go",
        tag="3.1.20261116",
        index_digest="sha256:e6ac67745f024e3e41a4897b8e72f090cd15c375e42c7e3e6f9c981e057edafd",
        platforms=(("linux/amd64", "sha256:90f2b73334ea4e5baa5e318f5797f06bfb1dd7e8627ef50ad50cdf06a381e9c9"),),
        status="default",
        verified_at="2026-12-21",
        evidence=(
            "Docker Hub index and platform list read on 2026-12-21; it was `latest` when Hub pinned it. "
            "The 2.0 profile runs on this 3.1.x-tagged amneziawg-go image. Stand run on 2026-12-28 (Ubuntu 24.04, "
            "amd64 emulated): install, three keys, traffic from the VPN Hub app core and awg-quick, a rebuild to "
            "another build and back with the same keys. AmneziaVPN was not a part of it. https://hub.docker.com/r/amneziavpn/amneziawg-go/tags"
        ),
    ),
    AwgBuild(
        id="awg2-3.1.20261221",
        proto="awg",
        profile="2.0",
        repo="amneziavpn/amneziawg-go",
        tag="3.1.20261221",
        index_digest="sha256:aaefcfbc0f730dfa06b38117034ed751a4ac8f0703fc840a2af7821729f5862d",
        platforms=(("linux/amd64", "sha256:ccc2ce87ff4593e50bb4292f6d02362ac8f72f0155401256279deb044398a67f"),),
        status="verified",
        verified_at="2026-12-28",
        evidence=(
            "Pushed 2026-12-21, also tagged `latest`, the same layout as the default. Stand run on 2026-12-28 "
            "(Ubuntu 24.04, amd64 emulated): a rebuild from the default and back with the same keys, a new key, "
            "a revoked and a paused one, a container restart, traffic from the VPN Hub app core and awg-quick at "
            "the speed of the default. AmneziaVPN was not a part of it."
        ),
        missing=(),
    ),
    AwgBuild(
        id="awg2-2.0.0",
        proto="awg",
        profile="2.0",
        repo="amneziavpn/amneziawg-go",
        tag="2.0.0",
        index_digest="sha256:7ee1070c9d0131a3825c9ebc134a7ec474ae6c8ec3efcc01428c2610fc1b69b7",
        platforms=(("linux/amd64", "sha256:4ada4adcf55142c55239f7ae4d683745f6f2d7ad707c758af8f250c5f1cd368e"),),
        status="unverified",
        verified_at="2026-12-21",
        evidence=(
            "Registry digest only: pushed 2025-12-01. Image history differs from the default: awg tools come from "
            "the amneziawg-tools 1.0.20250901 release binaries. Hub has not built or run it."
        ),
    ),
    AwgBuild(
        id="legacy-20231003",
        proto="awg_legacy",
        profile="legacy",
        repo="amneziavpn/amnezia-wg",
        tag="latest",
        index_digest="sha256:ea050861bd2012a6265817636ce7c0c15764ef955782d953cef42e05c1381250",
        platforms=(("linux/amd64", "sha256:ea050861bd2012a6265817636ce7c0c15764ef955782d953cef42e05c1381250"),),
        status="default",
        verified_at="2026-12-21",
        evidence=(
            "The only build of amnezia-wg (single-platform manifest pushed 2023-10-03), read on 2026-12-21. "
            "Covered by synthetic tests only. https://hub.docker.com/r/amneziavpn/amnezia-wg/tags"
        ),
    ),
)

_BY_ID = {build.id: build for build in BUILDS}


def get(build_id: str | None) -> AwgBuild | None:
    return _BY_ID.get(build_id or "")


def for_proto(proto: str) -> tuple[AwgBuild, ...]:
    return tuple(build for build in BUILDS if build.proto == proto)


def default(proto: str) -> AwgBuild:
    return next(build for build in BUILDS if build.proto == proto and build.status == "default")


def platform_for(machine: str) -> str | None:
    return _MACHINE_PLATFORMS.get(machine.strip().lower())


def split_ref(ref: str | None) -> tuple[str, str] | None:
    """`repo@sha256:…` → (repo, digest); anything else → None."""
    repo, sep, digest = (ref or "").strip().partition("@")
    if not sep or not repo or not _DIGEST_RE.fullmatch(digest):
        return None
    return repo, digest


def identify(ref: str | None) -> AwgBuild | None:
    """Manifest entry whose index or platform digest matches a `repo@sha256:…` reference."""
    parts = split_ref(ref)
    if parts is None:
        return None
    repo, digest = parts
    return next((b for b in BUILDS if b.repo == repo and digest in b.digests()), None)


def same_build(a: str | None, b: str | None) -> bool | None:
    """True/False when both references are known; None when one side is unknown."""
    if not split_ref(a) or not split_ref(b):
        return None
    known_a, known_b = identify(a), identify(b)
    if known_a is not None or known_b is not None:
        return known_a == known_b
    return a == b


def public(build: AwgBuild) -> dict:
    return {
        "id": build.id,
        "proto": build.proto,
        "profile": build.profile,
        "repo": build.repo,
        "tag": build.tag,
        "image": build.image,
        "platforms": list(build.platform_names),
        "digests": dict(build.platforms),
        "status": build.status,
        "verifiedAt": build.verified_at,
        "evidence": build.evidence,
        "missingEvidence": list(build.missing),
        "requiresConfirmation": build.status == "unverified",
    }


def observe_command(container: str, proto: str) -> str:
    """One read-only shell command that prints what the running container was built from.

    Output lines: `label <base name>|<base digest>` (Hub labels), `layers <ids>` (running image)
    and `base <repo digests> <ids>` for every local image of the manifest repositories.
    """
    label = '{{index .Config.Labels "%s"}}'
    labels = shlex.quote(f"label {label % LABEL_BASE_NAME}|{label % LABEL_BASE_DIGEST}")
    image = shlex.quote("{{.Image}}")
    layers = shlex.quote('layers {{join .RootFS.Layers ","}}')
    base = shlex.quote('base {{join .RepoDigests ","}} {{join .RootFS.Layers ","}}')
    repos = " ".join(sorted({shlex.quote(b.repo) for b in for_proto(proto)}))
    name = shlex.quote(container)
    return (
        f"sudo docker inspect -f {labels} {name} 2>/dev/null; "
        f"img=$(sudo docker inspect -f {image} {name} 2>/dev/null); "
        f'[ -n "$img" ] && sudo docker image inspect -f {layers} "$img"; '
        f'for r in {repos}; do for b in $(sudo docker images --no-trunc -q "$r" | sort -u); do '
        f'sudo docker image inspect -f {base} "$b"; done; done; true'
    )


def parse_observation(output: str) -> str | None:
    """Pick the base image reference (`repo@sha256:…`) from observe_command output.

    The labels written by Hub win. Containers built before the labels existed are matched by
    layers: the base image's layers are a prefix of the built image's layers. Anything else is
    unknown (None) rather than a guess.
    """
    layers: list[str] = []
    bases: list[tuple[list[str], list[str]]] = []
    for raw in output.splitlines():
        kind, _, rest = raw.strip().partition(" ")
        if kind == "label":
            name, _, digest = rest.partition("|")
            repo = name.strip().rsplit(":", 1)[0] if "/" in name else ""
            ref = f"{repo}@{digest.strip()}"
            if split_ref(ref):
                return ref
        elif kind == "layers":
            layers = [x for x in rest.strip().split(",") if x]
        elif kind == "base":
            refs_raw, _, ids_raw = rest.strip().partition(" ")
            bases.append(([x for x in refs_raw.split(",") if x], [x for x in ids_raw.split(",") if x]))
    best: tuple[int, str] | None = None
    for refs_all, base_ids in bases:
        if not base_ids or layers[: len(base_ids)] != base_ids:
            continue
        refs = [r for r in refs_all if split_ref(r)]
        if refs and (best is None or len(base_ids) > best[0]):
            best = (len(base_ids), next((r for r in refs if identify(r)), refs[0]))
    return best[1] if best else None
