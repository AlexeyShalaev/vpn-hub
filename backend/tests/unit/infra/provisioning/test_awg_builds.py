"""AmneziaWG build manifest, rendered Dockerfile, architecture preflight and rebuild. Fake SSH only."""

from __future__ import annotations

import random
import re

import pytest

from vpnhub.infra.provisioning import awg_builds, script_runner, templates
from vpnhub.infra.provisioning import constants as c
from vpnhub.infra.provisioning.awg_params import AwgParams, generate
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ServerMaterial
from vpnhub.infra.provisioning.ssh import SshResult

pytestmark = pytest.mark.unit

_DIGEST = re.compile(r"sha256:[0-9a-f]{64}")
_AWG = c.spec_by_id("awg")
_CONF = "/opt/amnezia/awg/awg0.conf"
_PUB = "/opt/amnezia/awg/wireguard_server_public_key.key"
_PEERS = (
    "[Interface]\nPrivateKey = server-private\nJc = 4\n\n[Peer]\nPublicKey = peer-a\n\n[Peer]\nPublicKey = peer-b\n"
)


def test_manifest_is_well_formed() -> None:
    ids = [b.id for b in awg_builds.BUILDS]
    assert len(ids) == len(set(ids))
    for build in awg_builds.BUILDS:
        assert build.proto in ("awg", "awg_legacy")
        assert build.profile == {"awg": "2.0", "awg_legacy": "legacy"}[build.proto]
        assert build.status in ("default", "verified", "unverified")
        assert _DIGEST.fullmatch(build.index_digest)
        assert build.platforms and all(_DIGEST.fullmatch(d) for _, d in build.platforms)
        assert all(p.startswith("linux/") for p in build.platform_names)
        assert set(build.missing) <= set(awg_builds.EVIDENCE_STEPS)
        # "verified" means the whole stand path has evidence; nothing may be missing
        assert (build.status == "verified") == (not build.missing)
        assert re.fullmatch(r"\d{4}-\d{2}-\d{2}", build.verified_at) and build.evidence
    for proto in ("awg", "awg_legacy"):
        assert [b.status for b in awg_builds.for_proto(proto)].count("default") == 1


@pytest.mark.parametrize("proto", ["awg", "awg_legacy"])
def test_dockerfile_from_is_rendered_from_manifest_default(proto: str) -> None:
    spec = c.spec_by_id(proto)
    prov = AwgProvisioner(spec, params=generate(spec.is_awg2, random.Random(1)))
    variables = prov.install_vars("192.0.2.1", spec.default_port, "linux/amd64")
    dockerfile = templates.replace_vars(templates.load_protocol(spec.script_folder, "Dockerfile"), variables)
    default = awg_builds.default(proto)
    assert dockerfile.splitlines()[0] == f"FROM {default.repo}@{default.index_digest}"
    assert f'{awg_builds.LABEL_BASE_DIGEST}="{default.index_digest}"' in dockerfile
    assert f'{awg_builds.LABEL_BUILD}="{default.id}"' in dockerfile
    assert "$AWG_" not in dockerfile
    build_sh = templates.replace_vars(templates.load_shared("build_container.sh"), variables)
    assert "--platform linux/amd64" in build_sh


def test_other_protocols_build_without_platform_flag() -> None:
    build_sh = templates.replace_vars(templates.load_shared("build_container.sh"), {"$DOCKER_PLATFORM_FLAG": ""})
    assert "$DOCKER_PLATFORM_FLAG" not in build_sh and "--platform" not in build_sh


def test_identify_and_same_build_by_index_or_platform_digest() -> None:
    default = awg_builds.default("awg")
    platform_digest = default.platforms[0][1]
    assert awg_builds.identify(f"{default.repo}@{platform_digest}") == default
    assert awg_builds.same_build(default.image, f"{default.repo}@{platform_digest}") is True
    other = next(b for b in awg_builds.for_proto("awg") if b != default)
    assert awg_builds.same_build(default.image, other.image) is False
    assert awg_builds.same_build(None, default.image) is None
    assert awg_builds.identify("amneziavpn/amneziawg-go:latest") is None


def test_observation_prefers_hub_labels() -> None:
    default = awg_builds.default("awg")
    out = f"label {default.repo}:{default.tag}|{default.index_digest}\nlayers sha256:a\n"
    assert awg_builds.parse_observation(out) == default.image


def test_observation_matches_unlabelled_container_by_base_layers() -> None:
    old, new = awg_builds.for_proto("awg")[:2]
    out = "\n".join(
        [
            "label |",
            "layers sha256:l1,sha256:l2,sha256:l3,sha256:hub",
            f"base {new.repo}@{new.index_digest} sha256:l1,sha256:x2",
            f"base {old.repo}@{old.index_digest} sha256:l1,sha256:l2,sha256:l3",
        ]
    )
    assert awg_builds.parse_observation(out) == old.image
    assert awg_builds.parse_observation("label |\nlayers sha256:z\n") is None


def test_observe_command_is_read_only() -> None:
    cmd = awg_builds.observe_command("amnezia-awg2", "awg")
    assert "amneziavpn/amneziawg-go" in cmd and "amnezia-wg " not in cmd
    for verb in ("rm", "rmi", "stop", "build", "run ", "pull", "cp"):
        assert f"docker {verb}" not in cmd


class ProtectedError(Exception):
    """Stands in for DomainError("SERVER_PROTECTED") raised by the guarded SSH session mid-rebuild."""

    code = "SERVER_PROTECTED"


class FakeHost:
    """In-memory docker host: one AWG container, its files and the image tag it was built from."""

    def __init__(
        self,
        machine: str = "x86_64",
        *,
        build_ok: bool = True,
        restore_ok: bool = True,
        platform_flag: bool = True,
        during_build=None,
        fail_run: Exception | None = None,
    ) -> None:
        self.machine, self.build_ok, self.restore_ok = machine, build_ok, restore_ok
        self.platform_flag, self.during_build, self.fail_run = platform_flag, during_build, fail_run
        self.images = {_AWG.container: "sha256:" + "1" * 64}
        files = {_CONF: _PEERS, _PUB: "PUB"}
        self.containers = {_AWG.container: {"image": self.images[_AWG.container], "files": files}}
        self.backup: dict[str, str] | None = None
        self.ops: list[str] = []
        self.dockerfile = ""

    async def run(self, cmd: str, **_: object) -> SshResult:
        out = ""
        name = _AWG.container
        if cmd == "uname -m":
            out = self.machine + "\n"
        elif "docker build --help" in cmd:
            out = "Options:\n      --platform string   Set platform\n" if self.platform_flag else "Options:\n  -t\n"
        elif "docker inspect -f '{{.Image}}'" in cmd:
            out = self.containers[name]["image"] if name in self.containers else ""
        elif "docker image inspect -f '{{.Id}}'" in cmd:
            out = self.images.get(name, "")
        elif "HUB_BACKUP_EXISTS" in cmd:
            out = "HUB_BACKUP_EXISTS" if self.backup is not None else ""
        elif "docker cp" in cmd and "HUB_BACKUP_OK" in cmd:
            if self.backup is None:
                self.backup = dict(self.containers[name]["files"])
                self.ops.append("backup")
                out = "HUB_BACKUP_OK"
        elif "docker build" in cmd:
            self.ops.append("build:" + cmd.strip())
            if self.during_build:
                self.during_build(self)
            if self.build_ok:
                self.images[name] = "sha256:" + "2" * 64
        elif cmd.startswith(f"sudo docker rm -f {name}"):
            self.containers.pop(name, None)
            self.ops.append("rm")
        elif "docker run" in cmd:
            if self.fail_run:
                raise self.fail_run
            self.containers[name] = {"image": self.images[name], "files": {}}
            self.ops.append("run")
        elif "docker cp" in cmd and "-hub-restore/." in cmd:
            if self.restore_ok and self.backup is not None:
                self.containers[name]["files"].update(self.backup)
            self.ops.append("restore")
        elif cmd.startswith("sudo rm -rf") and "-hub-restore" in cmd:
            self.backup = None
            self.ops.append("drop-backup")
        return SshResult(stdout=out, stderr="", exit_status=0)

    run_script = run

    async def upload_to_host(self, data: str, path: str) -> None:
        self.dockerfile = data

    async def upload_to_container(self, container: str, data: str, path: str, *, append: bool = False) -> SshResult:
        self.containers[container]["files"][path] = data
        return SshResult("", "", 0)

    async def container_exec(self, container: str, command: str, *, detach: bool = False) -> SshResult:
        return SshResult("", "", 0)

    async def read_container_text(self, container: str, path: str) -> str:
        return self.containers.get(container, {"files": {}})["files"].get(path, "")


def _prov(build: awg_builds.AwgBuild | None = None) -> AwgProvisioner:
    params = AwgParams.from_server_conf(_PEERS, True)
    return AwgProvisioner(_AWG, params=params, material=ServerMaterial(server_public_key="PUB"), build=build)


def _steps(host: FakeHost) -> list[str]:
    return [op.split(":", 1)[0] for op in host.ops]


async def test_install_fails_on_unsupported_arch_before_any_docker_command() -> None:
    host = FakeHost("aarch64")
    with pytest.raises(ProvisioningError) as error:
        await _prov().install(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert error.value.code == "awg_arch_unsupported"
    assert "aarch64" in error.value.message and "linux/amd64" in error.value.message
    assert host.ops == [] and host.dockerfile == ""


async def test_a_server_that_runs_no_commands_is_not_an_unknown_architecture() -> None:
    host = FakeHost("")
    with pytest.raises(ProvisioningError) as error:
        await _prov().install(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert error.value.code == "ssh" and "не выполняет команды" in error.value.message
    assert host.ops == []


async def test_rebuild_builds_first_then_backs_up_and_keeps_keys_and_peers() -> None:
    target = next(b for b in awg_builds.for_proto("awg") if b.status == "unverified")
    host = FakeHost()
    await _prov(target).rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert _steps(host) == ["build", "backup", "rm", "run", "restore", "drop-backup"]
    assert "--platform linux/amd64" in host.ops[0]
    assert host.dockerfile.splitlines()[0] == f"FROM {target.image}"
    files = host.containers[_AWG.container]["files"]
    assert files[_CONF] == _PEERS and files[_PUB] == "PUB"
    assert host.containers[_AWG.container]["image"] == "sha256:" + "2" * 64


async def test_peer_removed_during_the_build_is_not_restored() -> None:
    def revoke_peer_b(host: FakeHost) -> None:
        files = host.containers[_AWG.container]["files"]
        files[_CONF] = files[_CONF].replace("\n[Peer]\nPublicKey = peer-b\n", "")

    host = FakeHost(during_build=revoke_peer_b)
    await _prov().rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    restored = host.containers[_AWG.container]["files"][_CONF]
    assert "peer-a" in restored and "peer-b" not in restored


async def test_old_docker_without_platform_flag_builds_without_it() -> None:
    host = FakeHost(platform_flag=False)
    await _prov().rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert "--platform" not in host.ops[0] and "$DOCKER_PLATFORM_FLAG" not in host.ops[0]


async def test_failed_build_leaves_the_running_container_untouched() -> None:
    host = FakeHost(build_ok=False)
    with pytest.raises(script_runner.RebuildError) as error:
        await _prov().rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert error.value.intact is True
    assert _steps(host) == ["build"] and host.backup is None
    assert host.containers[_AWG.container]["files"][_CONF] == _PEERS


async def test_leftover_recovery_copy_is_never_overwritten() -> None:
    host = FakeHost()
    host.backup = {_CONF: "earlier state"}
    with pytest.raises(script_runner.RebuildError) as error:
        await _prov().rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert error.value.intact is True and error.value.code == "awg_backup_failed"
    assert "/opt/amnezia/amnezia-awg2-hub-restore" in error.value.message
    assert host.ops == [] and host.backup == {_CONF: "earlier state"}


async def test_any_failure_after_the_swap_is_not_intact() -> None:
    host = FakeHost(fail_run=ProtectedError("server protected"))
    with pytest.raises(script_runner.RebuildError) as error:
        await _prov().rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert error.value.intact is False and error.value.code == "SERVER_PROTECTED"
    assert _AWG.container not in host.containers and host.backup is not None


async def test_lost_state_after_swap_keeps_the_host_backup() -> None:
    host = FakeHost(restore_ok=False)
    with pytest.raises(script_runner.RebuildError) as error:
        await _prov().rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert error.value.intact is False and error.value.code == "awg_restore_mismatch"
    assert "drop-backup" not in host.ops and host.backup is not None


async def test_rebuild_repairs_a_glued_config_before_the_new_container_reads_it() -> None:
    """A section header glued to the previous line would keep the new container's interface down."""
    host = FakeHost()
    first, second = _PEERS.split("[Peer]\nPublicKey = peer-b", 1)
    glued = f"{first.rstrip()}[Peer]\nPublicKey = peer-b{second}"  # "PublicKey = peer-a[Peer]"
    assert re.search(r"\S\[Peer\]", glued)
    host.containers[_AWG.container]["files"][_CONF] = glued
    await _prov().rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    restored = host.containers[_AWG.container]["files"][_CONF]
    assert re.search(r"\S\[Peer\]", restored) is None and "peer-a" in restored and "peer-b" in restored


async def test_rebuild_refuses_3_1_config_before_touching_the_node() -> None:
    host = FakeHost()
    host.containers[_AWG.container]["files"][_CONF] = _PEERS + "HeaderProtectionKey = synthetic\n"
    with pytest.raises(ProvisioningError) as error:
        await _prov().rebuild(host, "192.0.2.1", "55424")  # type: ignore[arg-type]
    assert error.value.code == "awg_unsupported" and host.ops == []


async def test_observe_does_not_decide_3_1_from_an_unreadable_config() -> None:
    host = FakeHost()
    assert (await _prov().observe(host))[1] is False  # type: ignore[arg-type]
    host.containers[_AWG.container]["files"][_CONF] = _PEERS + "HeaderProtectionKey = synthetic\n"
    assert (await _prov().observe(host))[1] is True  # type: ignore[arg-type]
    host.containers[_AWG.container]["files"][_CONF] = ""  # failed docker exec reads as empty
    assert (await _prov().observe(host))[1] is None  # type: ignore[arg-type]


@pytest.mark.parametrize("proto", ["awg", "awg_legacy"])
def test_the_conf_file_has_no_fields_awg_quick_refuses(proto: str) -> None:
    spec = c.spec_by_id(proto)
    prov = AwgProvisioner(
        spec, generate(spec.is_awg2, random.Random(1)), ServerMaterial(server_public_key="PUB", psk="PSK")
    )
    client = ClientMaterial(client_id="C", client_private_key="PRIV", client_public_key="C", client_ip="10.8.1.1")
    conf = prov.build_artifact(server_ip="192.0.2.1", port="55424", server_name="s", client=client).conf_text
    fields = [line for line in conf.splitlines() if "=" in line]
    assert all(line.partition("=")[2].strip() for line in fields)
    names = [line.partition(" =")[0] for line in fields]
    assert {"PrivateKey", "Jc", "S1", "H4", "I1", "PublicKey", "PresharedKey", "Endpoint"} <= set(names)
    assert "I2" not in names
    assert "\n\n[Peer]\n" in conf
