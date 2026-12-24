"""Facts about the system of a server and the verdict on its kernel (CVE-2026-98432)."""

from __future__ import annotations

import pytest

from vpnhub.infra.provisioning import hostsystem
from vpnhub.infra.provisioning.hostsystem import kernel_state, parse_packages, parse_system, system_to_dict


def _ubuntu(kernel: str, **over: object) -> dict:
    return {"os": "ubuntu", "kernel": kernel, "kernelBuild": "#1-Ubuntu SMP", **over}


def _debian(build: str) -> dict:
    return {"os": "debian", "kernel": "6.1.0-44-amd64", "kernelBuild": f"#1 SMP PREEMPT_DYNAMIC Debian {build} (x)"}


@pytest.mark.parametrize(
    ("info", "state"),
    [
        (_ubuntu("5.15.0-202-generic"), "vulnerable"),
        (_ubuntu("5.15.0-203-generic"), "fixed"),
        (_ubuntu("6.8.0-148-generic"), "vulnerable"),
        (_ubuntu("6.8.0-149-generic-64k"), "fixed"),
        (_ubuntu("7.0.0-43-generic"), "fixed"),
        # the numbers of a cloud kernel have nothing to do with those of the generic one
        (_ubuntu("6.8.0-1068-aws"), "vulnerable"),
        (_ubuntu("6.8.0-1069-aws"), "fixed"),
        (_ubuntu("5.15.0-1112-kvm"), "fixed"),
        (_ubuntu("6.17.0-22-generic"), "vulnerable"),  # dropped by Ubuntu before the fix
        (_ubuntu("6.8.0-1068-somecloud"), "unknown"),
        (_ubuntu("7.3.0-1004-oem"), "unknown"),
        (_ubuntu("6.6.87-hoster"), "unknown"),
        (_ubuntu("6.8.0-148-generic", livepatch=True), "unknown"),
        (_ubuntu("6.8.0-148-generic", container="lxc"), "unknown"),
        (_debian("6.1.176-1"), "vulnerable"),
        (_debian("6.1.190-1"), "fixed"),
        (_debian("6.12.112-1"), "vulnerable"),
        (_debian("6.12.113-1~deb12u1"), "fixed"),
        (_debian("6.6.13-1~bpo12+1"), "unknown"),
        ({"os": "debian", "kernel": "6.8.12-4-pve", "kernelBuild": "#1 SMP PREEMPT_DYNAMIC PMX 6.8.12-4"}, "unknown"),
        ({"os": "almalinux", "kernel": "5.14.0-611.el9.x86_64", "kernelBuild": "#1 SMP"}, "unknown"),
    ],
)
def test_kernel_state(info: dict, state: str) -> None:
    assert kernel_state(info) == state


_FACTS = """OS_ID=ubuntu
OS_VERSION=24.04
OS_NAME=Ubuntu 24.04.4 LTS
KERNEL=6.8.0-139-generic
KERNEL_BUILD=#139-Ubuntu SMP PREEMPT_DYNAMIC
KERNEL_PACKAGE=6.8.0-139.139
KERNEL_INSTALLED=6.8.0-149-generic
LIVEPATCH=
BOOT_ID=11111111-2222
CONTAINER=none
REBOOT_REQUIRED=1
APT=1
SYSTEMD=1
"""


def test_parse_system() -> None:
    info = parse_system(_FACTS)
    assert info["kernelInstalled"] == "6.8.0-149-generic"
    assert (info["rebootRequired"], info["apt"], info["guard"], info["container"]) == (True, True, False, None)
    assert parse_system(_FACTS.replace("-149-", "-139-"))["kernelInstalled"] is None
    assert parse_system("sudo: a password is required") == {}


def test_debian_rebuilds_a_kernel_under_the_same_name() -> None:
    facts = (
        "OS_ID=debian\nKERNEL=6.1.0-44-amd64\nKERNEL_INSTALLED=6.1.0-44-amd64\n"
        "KERNEL_BUILD=#1 SMP PREEMPT_DYNAMIC Debian 6.1.170-1 (2026-08-01)\nKERNEL_PACKAGE={}\n"
    )
    assert parse_system(facts.format("6.1.190-1"))["kernelInstalled"] == "6.1.190-1"
    assert parse_system(facts.format("6.1.170-1"))["kernelInstalled"] is None


def test_parse_packages() -> None:
    assert parse_packages("KERNEL_OFFERED=6.8.0-149-generic\nUPDATES=12\nSECURITY_UPDATES=7") == {
        "updates": 12,
        "securityUpdates": 7,
        "kernelOffered": "6.8.0-149-generic",
    }
    assert parse_packages("") == {}  # no apt, or apt has failed: nothing is claimed


def test_hub_does_not_restart_the_machine_it_runs_on(monkeypatch) -> None:
    info = parse_system(_FACTS)
    monkeypatch.setattr(hostsystem, "own_boot_id", lambda: "other")
    assert hostsystem.update_blocker(info) is None
    assert hostsystem.update_blocker({**info, "kubernetes": True}) == "kubernetes"
    assert hostsystem.update_blocker({**info, "apt": False}) == "unsupported"
    monkeypatch.setattr(hostsystem, "own_boot_id", lambda: info["bootId"])
    assert hostsystem.update_blocker(info) == "hub"


def test_unknown_server_has_no_verdict() -> None:
    assert system_to_dict(None, None) is None
    assert system_to_dict({}, None) is None
