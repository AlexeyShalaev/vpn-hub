"""What Hub knows about the operating system of a server, and what follows from it.

The scripts print KEY=VALUE lines; `parse_system` and `parse_packages` turn them into the facts stored in
`servers.system_info`. Conclusions are drawn on reading (`assess`), so a newer Hub judges old facts anew.
"""

from __future__ import annotations

import re
from pathlib import Path
from typing import Any, Literal

from vpnhub.core.i18n import request_lang
from vpnhub.infra.hostmetrics import to_kv
from vpnhub.infra.provisioning import templates
from vpnhub.infra.provisioning.errors import localize
from vpnhub.infra.provisioning.ssh import SshClient

KernelState = Literal["fixed", "vulnerable", "unknown"]

# CVE-2026-98432: use after free with IPv4 options in TCP, remote code execution. First fixed kernels.
# https://ubuntu.com/security/CVE-2026-98432 (checked 2026-12-24)
# Ubuntu: `uname -r` is <version>-<abi>-<flavour>; the abi of the fix is the same in every release that
# ships the series (6.8.0-149 is "linux" of 24.04 and "linux-hwe-6.8" of 22.04).
_UBUNTU_FIXED: dict[str, dict[str, int]] = {
    "generic": {"5.4.0": 247, "5.15.0": 203, "6.8.0": 149, "7.0.0": 43},
    "lowlatency": {"5.15.0": 198, "6.8.0": 149},
    "kvm": {"5.4.0": 1156, "5.15.0": 1112},
    "aws": {"5.4.0": 1169, "5.15.0": 1120, "6.8.0": 1069, "7.0.0": 1017},
    "azure": {"5.4.0": 1174, "5.15.0": 1126, "6.8.0": 1073, "7.0.0": 1020},
    "azure-fde": {"5.15.0": 1125, "6.8.0": 1071, "7.0.0": 1019},
    "gcp": {"5.4.0": 1172, "5.15.0": 1121, "6.8.0": 1073, "7.0.0": 1017},
    "gke": {"5.15.0": 1116, "6.8.0": 1068, "7.0.0": 1010},
    "ibm": {"5.4.0": 1115, "5.15.0": 1114, "6.8.0": 1069, "7.0.0": 1018},
    "oracle": {"5.4.0": 1167, "5.15.0": 1117, "6.8.0": 1067, "7.0.0": 1016},
    "raspi": {"5.4.0": 1151, "5.15.0": 1113, "6.8.0": 1068, "7.0.0": 1023},
}
# Series Ubuntu dropped before the fix ("ignored": end of life or superseded): no fixed kernel will come.
_UBUNTU_ABANDONED = frozenset({"5.19.0", "6.2.0", "6.5.0", "6.11.0", "6.14.0", "6.17.0"})
# Debian: DLA-4841-1 (12), DLA-4850-1 (6.12 for 12), DSA-6568-1 (13). The version is only in `uname -v`.
_DEBIAN_FIXED: dict[tuple[int, int], int] = {(6, 1): 190, (6, 12): 113}

_UBUNTU_RELEASE = re.compile(r"(\d+\.\d+\.\d+)-(\d+)-([a-z][a-z0-9-]*)")
_DEBIAN_BUILD = re.compile(r"\bDebian (\d+)\.(\d+)\.(\d+)-(\S+)")


async def read_system(ssh: SshClient) -> dict[str, Any]:
    """Cheap: one command, nothing leaves the server."""
    return parse_system((await ssh.run_script(templates.load_shared("inspect_system.sh"))).stdout)


async def read_packages(ssh: SshClient) -> dict[str, Any]:
    """Refreshes the package lists, so not more often than once a day."""
    return parse_packages((await ssh.run_script(templates.load_shared("inspect_packages.sh"))).stdout)


def parse_system(text: str) -> dict[str, Any]:
    kv = to_kv(text)
    if not kv.get("KERNEL"):
        return {}
    build, package = kv.get("KERNEL_BUILD", ""), kv.get("KERNEL_PACKAGE", "")
    installed = kv.get("KERNEL_INSTALLED") or None
    debian = _DEBIAN_BUILD.search(build)
    if debian and package and package != build[debian.start() :].split()[1]:
        installed = package  # Debian rebuilds a kernel under the same name: only the package version changes
    elif installed == kv["KERNEL"]:
        installed = None
    container = kv.get("CONTAINER", "")
    return {
        "os": kv.get("OS_ID", ""),
        "osVersion": kv.get("OS_VERSION", ""),
        "osName": kv.get("OS_NAME", ""),
        "kernel": kv["KERNEL"],
        "kernelBuild": build,
        "kernelInstalled": installed,  # waits for a restart; None — the newest installed kernel is running
        "rebootRequired": kv.get("REBOOT_REQUIRED") == "1",
        "livepatch": bool(kv.get("LIVEPATCH")),
        "bootId": kv.get("BOOT_ID", ""),
        "container": container if container not in ("", "none") else None,
        "apt": kv.get("APT") == "1" and kv.get("SYSTEMD") == "1",
        "kubernetes": kv.get("KUBERNETES") == "1",
        "guard": kv.get("GUARD") == "1",
    }


def parse_packages(text: str) -> dict[str, Any]:
    kv = to_kv(text)
    if not kv.get("UPDATES", "").isdigit():
        return {}
    return {
        "updates": int(kv["UPDATES"]),
        "securityUpdates": int(kv.get("SECURITY_UPDATES") or 0),
        "kernelOffered": kv.get("KERNEL_OFFERED") or None,
    }


def kernel_state(info: dict[str, Any]) -> KernelState:
    """Is the running kernel fixed against CVE-2026-98432? "unknown" for kernels of hosters and other systems."""
    if info.get("container") or info.get("livepatch"):
        return "unknown"
    if info.get("os") == "ubuntu":
        match = _UBUNTU_RELEASE.fullmatch(info.get("kernel") or "")
        if match is None:
            return "unknown"
        series, abi, flavour = match[1], int(match[2]), match[3].removesuffix("-64k")
        if flavour not in _UBUNTU_FIXED:
            return "unknown"
        if series in _UBUNTU_ABANDONED:
            return "vulnerable"
        fixed = _UBUNTU_FIXED[flavour].get(series)
        return "unknown" if fixed is None else "fixed" if abi >= fixed else "vulnerable"
    if info.get("os") == "debian":
        build = _DEBIAN_BUILD.search(info.get("kernelBuild") or "")
        fixed = _DEBIAN_FIXED.get((int(build[1]), int(build[2]))) if build else None
        return "unknown" if build is None or fixed is None else "fixed" if int(build[3]) >= fixed else "vulnerable"
    return "unknown"


def own_boot_id() -> str | None:
    """Boot id of the machine Hub runs on. A container sees the one of its host."""
    try:
        return Path("/proc/sys/kernel/random/boot_id").read_text(encoding="ascii").strip() or None
    except OSError:
        return None


def update_blocker(info: dict[str, Any]) -> str | None:
    """Why Hub must not update and restart this server by itself; None — it may."""
    if info.get("bootId") and info["bootId"] == own_boot_id():
        return "hub"
    if info.get("kubernetes"):
        return "kubernetes"
    if info.get("container"):
        return "container"
    return None if info.get("apt") else "unsupported"


def system_to_dict(info: dict[str, Any] | None, job: dict[str, Any] | None) -> dict[str, Any] | None:
    """Facts and conclusions for the owner. None — the server has not been looked at yet."""
    if not info or not info.get("kernel"):
        return None
    state = kernel_state(info)
    return {
        "osName": info.get("osName"),
        "kernel": info["kernel"],
        "kernelState": state,
        "guard": bool(info.get("guard")),
        "kernelInstalled": info.get("kernelInstalled"),
        "kernelOffered": info.get("kernelOffered"),
        "rebootPending": bool(info.get("rebootRequired") or info.get("kernelInstalled")),
        "pendingSince": info.get("pendingSince"),
        "updates": info.get("updates"),
        "securityUpdates": info.get("securityUpdates"),
        "checkedAt": info.get("checkedAt"),
        "packagesAt": info.get("packagesAt"),
        "updateBlocker": update_blocker(info),
        "update": {key: job.get(key) for key in ("phase", "code", "startedAt", "finishedAt")}
        | {"detail": localize(job.get("detail"), request_lang.get())}
        if job
        else None,
    }
