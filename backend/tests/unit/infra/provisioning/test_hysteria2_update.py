"""Hysteria2: the update that keeps people's keys, and the spare UDP ports. SSH is always a fake."""

from __future__ import annotations

import re
import shutil
import subprocess
from pathlib import Path

import pytest

from vpnhub.infra import hysteria_probe
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import script_runner, templates
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ServerMaterial
from vpnhub.infra.provisioning.provisioners.hysteria2 import HysteriaProvisioner
from vpnhub.infra.provisioning.ssh import SshError, SshResult

pytestmark = pytest.mark.unit

SPEC = pc.HYSTERIA2
IP = "203.0.113.10"
CLIENT = ClientMaterial(client_id="c", client_private_key="secret")
STATE = {
    SPEC.hysteria_config_path: "listen: :443\nauth:\n  type: command\ntrafficStats:\n  secret: abc",
    SPEC.hysteria_users_path: "anna key1\nboris key2",
    SPEC.hysteria_obfs_file: "OBFS",
    SPEC.hysteria_cert_sha_file: "AA:BB",
}
OLD, NEW = "sha256:" + "1" * 64, "sha256:" + "2" * 64


class Host:
    """A Docker host in memory with one Hysteria2 container."""

    def __init__(self, *, starts: tuple[str, ...] = (OLD, NEW), builds: bool = True, lose: bool = False) -> None:
        self.starts, self.builds, self.lose = starts, builds, lose
        self.tag, self.image, self.files = OLD, OLD, dict(STATE)
        self.up = True
        self.backup: dict[str, str] | None = None
        self.images = {OLD}
        self.ops: list[str] = []

    async def run(self, cmd: str, **_: object) -> SshResult:
        out = ""
        if "docker inspect -f '{{.Image}}'" in cmd:
            out = self.image if self.up else ""
        elif "docker image inspect" in cmd:
            out = self.tag
        elif "HUB_BACKUP_EXISTS" in cmd:
            out = "HUB_BACKUP_EXISTS" if self.backup is not None else ""
        elif "HUB_BACKUP_OK" in cmd:
            self.backup, out = dict(self.files), "HUB_BACKUP_OK"
        elif "docker build --no-cache" in cmd:
            self.ops.append("build")
            if self.builds:
                self.tag = NEW
                self.images.add(NEW)
        elif f"docker tag {OLD}" in cmd:
            self.tag = OLD
        elif cmd.startswith(f"sudo docker rm -f {SPEC.container}"):
            self.up, self.files = False, {}
            self.ops.append("rm")
        elif "sudo docker run -d" in cmd:
            assert f"--ip {pc.HYSTERIA2_ADDRESS}" in cmd
            self.up, self.image, self.files = True, self.tag, {}
            self.ops.append(f"run {'old' if self.tag == OLD else 'new'}")
        elif "-hub-restore/." in cmd:
            assert self.backup is not None
            self.files = dict(self.backup)
            if self.lose and self.image == NEW:
                self.files[SPEC.hysteria_users_path] = ""
        elif cmd.startswith("sudo rm -rf"):
            self.backup = None
        elif "docker rmi" in cmd:
            self.images.discard(cmd.split()[3])
        return SshResult(stdout=out, stderr="", exit_status=0)

    run_script = run

    async def upload_to_host(self, data: str, path: str) -> None: ...

    async def upload_to_container(self, container: str, data: str, path: str, *, append: bool = False) -> SshResult:
        return SshResult("", "", 0)

    async def container_exec(self, container: str, command: str, *, detach: bool = False) -> SshResult:
        alive = "HUB_ALIVE" in command and self.image in self.starts
        return SshResult("HUB_ALIVE\n" if alive else "", "", 0)

    async def read_container_text(self, container: str, path: str) -> str:
        return self.files.get(path, "")


def _hysteria(**material: str) -> HysteriaProvisioner:
    base = {"hysteria_obfs_password": "OBFS", "hysteria_cert_sha256": "AA:BB", "site": "www.bing.com"}
    return HysteriaProvisioner(SPEC, material=ServerMaterial(**base | material))


async def _failure(host: Host) -> script_runner.RebuildError:
    with pytest.raises(script_runner.RebuildError) as error:
        await _hysteria().rebuild(host, IP, "443")  # type: ignore[arg-type]
    return error.value


# ---- update ----


async def test__rebuild__keeps_keys_certificate_and_statistics() -> None:
    host = Host()
    await _hysteria().rebuild(host, IP, "443")  # type: ignore[arg-type]
    assert host.files == STATE
    assert host.ops == ["build", "rm", "run new"]  # the old one serves while the new image is made
    assert (host.image, host.backup, host.images) == (NEW, None, {NEW})


async def test__rebuild__image_not_built__the_old_one_is_not_touched() -> None:
    host = Host(builds=False)
    error = await _failure(host)
    assert (error.code, error.intact) == ("docker_failed", True)
    assert host.ops == ["build"]
    assert host.files == STATE


@pytest.mark.parametrize(
    ("host", "code"),
    [(Host(starts=(OLD,)), "rebuild_not_started"), (Host(lose=True), "rebuild_restore_mismatch")],
)
async def test__rebuild__new_version_does_not_work__the_old_one_is_back(host: Host, code: str) -> None:
    error = await _failure(host)
    assert (error.code, error.intact) == (code, True)
    assert host.ops == ["build", "rm", "run new", "rm", "run old"]
    assert (host.files, host.image, host.tag) == (STATE, OLD, OLD)
    assert host.backup is None  # nothing stands in the way of the next attempt


async def test__rebuild__neither_works__the_copy_of_the_keys_stays() -> None:
    host = Host(starts=())
    error = await _failure(host)
    assert (error.code, error.intact) == ("rebuild_not_started", False)
    assert host.backup == STATE


async def test__rebuild__copy_of_an_earlier_failure__is_not_overwritten() -> None:
    host = Host()
    host.backup = {"users": "the only copy"}
    error = await _failure(host)
    assert (error.code, error.intact) == ("rebuild_backup_failed", True)
    assert host.backup == {"users": "the only copy"}
    assert not host.ops


async def test__rebuild__state_is_not_readable__nothing_is_done() -> None:
    host = Host()
    host.files[SPEC.hysteria_config_path] = ""
    error = await _failure(host)
    assert (error.code, error.intact) == ("rebuild_backup_failed", True)
    assert not host.ops


# ---- spare ports: what is given out ----


def test__issue__no_open_range__exactly_as_before() -> None:
    before = _hysteria()
    core = before.build_core(server_ip=IP, port="443", client=CLIENT)
    url = before.build_artifact(server_ip=IP, port="443", server_name="S", client=CLIENT).conf_text
    assert core.keys() == {
        "type", "server", "port", "password", "sni", "fingerprint", "obfs", "obfs-password",
    }  # fmt: skip
    assert url == (
        "hysteria2://secret@203.0.113.10:443/?sni=www.bing.com&obfs=salamander&obfs-password=OBFS&pinSHA256=AA:BB#S"
    )
    # there is a range, but nobody has seen it open, or it was seen at another address
    for host in ("", "203.0.113.99"):
        closed = _hysteria(hop_ports="20000-20999", hop_host=host)
        assert closed.build_core(server_ip=IP, port="443", client=CLIENT) == core
        assert closed.build_artifact(server_ip=IP, port="443", server_name="S", client=CLIENT).conf_text == url


def test__issue__open_range__port_stays_for_older_programs() -> None:
    hysteria = _hysteria(hop_ports="20000-20999", hop_host=IP)
    core = hysteria.build_core(server_ip=IP, port="443", client=CLIENT)
    assert (core["port"], core["ports"], core["hop-interval"]) == (443, "20000-20999", 30)
    url = hysteria.build_artifact(server_ip=IP, port="443", server_name="S", client=CLIENT).conf_text
    assert url.startswith("hysteria2://secret@203.0.113.10:443/?")
    assert url.endswith("&pinSHA256=AA:BB&mport=20000-20999#S")


def test__material__written_by_an_older_hub__is_read() -> None:
    old = {"hysteria_obfs_password": "OBFS", "hysteria_cert_sha256": "AA:BB"}
    assert (ServerMaterial.from_dict(old).hop_ports, ServerMaterial.from_dict(old).hop_host) == ("", "")


# ---- spare ports: what is remembered ----


@pytest.mark.parametrize(
    ("ports", "seen", "remembered", "expected"),
    [
        ("20000-20999", True, ("", ""), ("20000-20999", IP)),
        ("20000-20999", False, ("20000-20999", IP), ("20000-20999", "")),
        ("20000-20999", None, ("", ""), ("20000-20999", "")),  # not proven
        ("20000-20999", None, ("20000-20999", IP), ("20000-20999", IP)),  # proven before
        ("21000-21999", None, ("20000-20999", IP), ("21000-21999", "")),  # another range is another question
        ("20000-20999", None, ("20000-20999", "203.0.113.99"), ("20000-20999", "")),  # and another address
        ("", True, ("20000-20999", IP), ("", "")),
        (None, True, ("20000-20999", IP), ("20000-20999", IP)),  # the server did not say
        ("", True, ("", ""), ("", "")),
    ],
)
async def test__check_ports__remembers_only_what_was_seen(ports, seen, remembered, expected, monkeypatch) -> None:
    async def look(host: str, port: int, spare: str, password: str) -> bool | None:
        assert (host, port, spare, password) == (IP, 443, ports, "OBFS")
        return seen

    monkeypatch.setattr(hysteria_probe, "spare_ports_open", look)
    hysteria = _hysteria(hop_ports=remembered[0], hop_host=remembered[1])
    assert await hysteria.check_ports(IP, "443", ports) is (expected != remembered)
    assert (hysteria.material.hop_ports, hysteria.material.hop_host) == expected


class _Says:
    def __init__(self, stdout: str) -> None:
        self.stdout, self.script = stdout, ""

    async def run(self, script: str) -> SshResult:
        self.script = script
        return SshResult(self.stdout, "", 0)


@pytest.mark.parametrize(
    ("said", "ports"),
    [
        ("HUB_PORTS=20000-20999\n", "20000-20999"),
        ("noise\nHUB_PORTS=none\n", ""),
        ("", None),
        ("sudo: a password is required\n", None),
        ("HUB_PORTS=1; rm -rf /\n", None),
    ],
)
async def test__ports__only_a_clear_answer_counts(said: str, ports: str | None) -> None:
    ssh = _Says(said)
    assert await _hysteria().read_ports(ssh, IP, "443") == ports  # type: ignore[arg-type]
    assert await _hysteria().open_ports(ssh, IP, "443") == ports  # type: ignore[arg-type]
    assert not re.search(r"\$(HYSTERIA_|CONTAINER_NAME)", ssh.script)  # everything is filled in
    assert f"{pc.HYSTERIA2_ADDRESS}" in ssh.script


async def test__ports__lost_connection__is_not_an_answer() -> None:
    class Lost(_Says):
        async def run(self, script: str) -> SshResult:
            raise SshError("lost")

    with pytest.raises(SshError):
        await _hysteria().read_ports(Lost(""), IP, "443")  # type: ignore[arg-type]


# ---- scripts ----


@pytest.mark.skipif(shutil.which("bash") is None, reason="no shell here")
@pytest.mark.parametrize("name", ["run_container.sh", "open_ports.sh", "check_ports.sh", "close_ports.sh"])
def test__scripts__are_valid_shell(name: str, tmp_path: Path) -> None:
    text = templates.replace_vars(
        templates.load_protocol(SPEC.script_folder, name), _hysteria().install_vars(IP, "443")
    )
    parts = {"outer": text}
    if inner := re.search(r"<<'VPNHUB_PORTS'\n(.*)\nVPNHUB_PORTS", text, re.DOTALL):
        parts["inner"] = inner[1]
        if program := re.search(r"cat <<'SCRIPT'; \} > \$run\n(.*?)\nSCRIPT", inner[1], re.DOTALL):
            parts["program"] = program[1]
    assert len(parts) == {"run_container.sh": 1, "open_ports.sh": 3}.get(name, 2)
    for part, body in parts.items():
        (tmp_path / part).write_text(body + "\n", encoding="utf-8", newline="\n")
        done = subprocess.run(  # noqa: S603
            [str(shutil.which("bash")), "--posix", "-n", part],
            cwd=tmp_path,
            capture_output=True,
            text=True,
            check=False,
        )
        assert done.returncode == 0, done.stderr


def test__scripts__spare_ports_do_not_meet_the_ports_of_other_protocols() -> None:
    script = templates.load_protocol(SPEC.script_folder, "open_ports.sh")
    first, last = (int(n) for n in re.findall(r"a = (\d+); a < (\d+)", script)[0])
    for spec in pc.PROTOCOLS.values():
        assert not first <= int(spec.default_port) < last, spec.id
