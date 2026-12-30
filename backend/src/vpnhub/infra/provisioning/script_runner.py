"""Оркестратор установки контейнера-протокола (порт InstallController::setupContainer).

Повторяет порядок шагов и диагностику ошибок официального клиента: предчек sudo →
ожидание разблокировки пакетного менеджера → установка docker → prepare host →
remove(старого) → build → run → configure(внутри контейнера) → firewall → startup.
Ошибки детектируются по подстрокам в объединённом выводе (Amnezia игнорирует коды возврата).
Идемпотентность — по `docker ps` (см. already_installed_containers).
"""

from __future__ import annotations

import asyncio
import re

from vpnhub.common.net import is_valid_host, is_valid_port
from vpnhub.infra.provisioning import errors, templates
from vpnhub.infra.provisioning.constants import PROTOCOLS, TELEGRAM_CONTAINER, ProtoSpec
from vpnhub.infra.provisioning.ssh import SshClient, SshError

# docker ps --format '{{.Names}} {{.Ports}}' → имя контейнера + опубликованный порт
_PS_RE = re.compile(r"(amnezia[-a-z0-9]*).*?:([0-9]+)->[0-9]+/(udp|tcp)")

# Переменные, которые подставляются в bundled-скрипты БЕЗ кавычек и подвержены влиянию
# пользователя (server.ip → $SERVER_IP_ADDRESS/$REMOTE_HOST, порты протоколов → $*_PORT).
_HOST_VAR_KEYS = ("$SERVER_IP_ADDRESS", "$REMOTE_HOST")


def _assert_safe_vars(script_vars: dict[str, str]) -> None:
    """Defense-in-depth перед подстановкой в shell.

    Граница (`ServerService`) уже валидирует `server.ip`, но провизионеры не должны на неё
    полагаться: host-переменные обязаны быть валидным IP/hostname, порты — числом 1..65535.
    Так закрывается shell-инъекция через `$SERVER_IP_ADDRESS`/`$*_PORT` в start.sh/run_container.sh.
    """
    for key in _HOST_VAR_KEYS:
        val = script_vars.get(key)
        if val and not is_valid_host(val):
            raise errors.make("internal", f"недопустимый {key}={val!r}")
    for key, val in script_vars.items():
        if key.endswith("_PORT") and val and not is_valid_port(val):
            raise errors.make("internal", f"недопустимый {key}={val!r}")


# все контейнеры, которыми управляет панель (amnezia-* + shadowbox + прокси Telegram); для сверки состояния
_KNOWN_CONTAINERS = frozenset({*(spec.container for spec in PROTOCOLS.values()), TELEGRAM_CONTAINER})

_DPKG_BUSY_ATTEMPTS = 30
_DPKG_BUSY_DELAY = 10.0  # сек


class DockerMissingError(SshError):
    """The server works, but there is no Docker on it: a new one before the first installation."""


async def already_installed_containers(ssh: SshClient) -> dict[str, str]:
    """{имя_контейнера: опубликованный_порт} для запущенных amnezia-* контейнеров."""
    res = await ssh.run("sudo docker ps --format '{{.Names}} {{.Ports}}'")
    out: dict[str, str] = {}
    for line in res.stdout.splitlines():
        m = _PS_RE.search(line)
        if m:
            out[m.group(1)] = m.group(2)
    return out


async def list_known_containers(ssh: SshClient) -> dict[str, bool]:
    """{имя_контейнера: running?} для ВСЕХ управляемых панелью контейнеров (amnezia-* + shadowbox),

    включая остановленные. Ключ по точному имени: shadowbox (Outline) не подходит под amnezia-* префикс.
    """
    res = await ssh.run("sudo docker ps -a --format '{{.Names}}|{{.State}}'")
    # Ошибка чтения не доказывает отсутствие контейнеров: sync мог бы отозвать все конфиги.
    if res.exit_status != 0:
        if re.search(r"docker: (command )?not found", res.stderr):
            raise DockerMissingError("На сервере нет Docker")
        raise SshError("Не удалось получить список контейнеров")
    out: dict[str, bool] = {}
    for raw in res.stdout.splitlines():
        line = raw.strip()
        if not line:
            continue
        name, _, state = line.partition("|")
        if not name or not state or "|" in state:
            raise SshError("Неизвестный формат списка контейнеров")
        if name in _KNOWN_CONTAINERS:
            out[name] = state.strip().lower() == "running"
    return out


async def _check_user_in_sudo(ssh: SshClient) -> None:
    out = (await ssh.run_script(templates.load_shared("check_user_in_sudo.sh"))).output
    is_root = (ssh.creds.username or "root") == "root"
    if not is_root and "sudo:" in out and "uname:" not in out and "not found" in out:
        raise errors.make("sudo_package_missing")
    if not is_root and "sudo" not in out and "wheel" not in out:
        raise errors.make("user_not_in_sudo")
    if "can't cd to" in out or "Permission denied" in out or "No such file or directory" in out:
        raise errors.make("permission_denied")
    if re.search(r"\bsudoers\b", out) or "is not allowed to" in out or "can't do that" in out:
        raise errors.make("user_not_in_sudoers")
    if "password is required" in out or "authentication is required" in out:
        raise errors.make("password_required")


async def _wait_dpkg_free(ssh: SshClient) -> None:
    script = templates.load_shared("check_server_is_busy.sh")
    for _ in range(_DPKG_BUSY_ATTEMPTS):
        out = (await ssh.run_script(script)).output
        if "Packet manager not found" in out:
            raise errors.make("package_manager_not_found")
        if "fuser not installed" in out or "cat not installed" in out:
            raise errors.make("internal", "нет fuser/cat для проверки блокировки")
        if not out.strip():  # пусто → не занято
            return
        await asyncio.sleep(_DPKG_BUSY_DELAY)
    raise errors.make("server_busy")


async def _install_docker(ssh: SshClient) -> None:
    out = (await ssh.run_script(templates.load_shared("install_docker.sh"))).output
    if "doesn't work on cgroups v2" in out:
        raise errors.make("docker_cgroups_v2")
    if "have reached" in out and "pull rate limit" in out:
        raise errors.make("docker_pull_rate_limit")
    if "Container runtime is not supported" in out:
        raise errors.make("docker_runtime_not_supported")
    # Пакет Docker не установился (напр. docker.io конфликтует с containerd.io) — проверяем ДО
    # docker_service_not_running: при отсутствии пакета служба тоже «не активна», но причина иная.
    if "Docker package not installed" in out:
        raise errors.make("docker_install_failed")
    if "Container runtime service not running" in out:
        raise errors.make("docker_service_not_running")


async def ready_host(ssh: SshClient) -> None:
    """Права root, свободный менеджер пакетов, Docker."""
    await _check_user_in_sudo(ssh)
    await _wait_dpkg_free(ssh)
    await _install_docker(ssh)


def _check_docker_run_output(out: str) -> None:
    if any(
        text in out
        for text in ("address already in use", "is already in use by container", "port is already allocated")
    ):
        raise errors.make("port_in_use")
    if "invalid publish" in out:
        raise errors.make("docker_failed")
    if "have reached" in out and "pull rate limit" in out:
        raise errors.make("docker_pull_rate_limit")
    if "No such container" in out:
        raise errors.make("container_missing")


async def prepare_host(ssh: SshClient, script_vars: dict[str, str]) -> None:
    script = templates.replace_vars(templates.load_shared("prepare_host.sh"), script_vars)
    await ssh.run_script(script)


async def _remove_container(ssh: SshClient, script_vars: dict[str, str]) -> None:
    # результат намеренно игнорируется (как в setupContainer:136)
    script = templates.replace_vars(templates.load_shared("remove_container.sh"), script_vars)
    await ssh.run_script(script)


async def _build_container(ssh: SshClient, spec: ProtoSpec, script_vars: dict[str, str]) -> None:
    folder = script_vars["$DOCKERFILE_FOLDER"]
    dockerfile = templates.replace_vars(templates.load_protocol(spec.script_folder, "Dockerfile"), script_vars)
    await ssh.run(f"sudo rm -f {folder}/Dockerfile")
    await ssh.upload_to_host(dockerfile, f"{folder}/Dockerfile")
    # --platform is set only for images with a pinned per-platform digest (AmneziaWG manifest), and only
    # when this Docker accepts it (old engines without BuildKit reject the flag).
    flag = script_vars.get("$DOCKER_PLATFORM_FLAG", "")
    if flag and "--platform" not in (await ssh.run("sudo docker build --help 2>&1")).output:
        flag = ""
    build_vars = {**script_vars, "$DOCKER_PLATFORM_FLAG": flag}
    build_sh = templates.replace_vars(templates.load_shared("build_container.sh"), build_vars)
    res = await ssh.run_script(build_sh)
    _check_docker_run_output(res.output)
    # Without this the next step reports the missing image as "container not found" and the cause is lost.
    if res.exit_status != 0:
        raise errors.make("docker_failed", _last_line(res.output))


def _last_line(out: str) -> str:
    lines = [line.strip() for line in out.splitlines() if line.strip()]
    return lines[-1][:300] if lines else ""


async def _run_container(ssh: SshClient, spec: ProtoSpec, script_vars: dict[str, str]) -> None:
    script = templates.replace_vars(templates.load_protocol(spec.script_folder, "run_container.sh"), script_vars)
    out = (await ssh.run_script(script)).output
    _check_docker_run_output(out)


async def _configure_container(ssh: SshClient, spec: ProtoSpec, script_vars: dict[str, str]) -> None:
    script = templates.replace_vars(templates.load_protocol(spec.script_folder, "configure_container.sh"), script_vars)
    res = await ssh.run_container_script(spec.container, script)
    _check_docker_run_output(res.output)


async def _setup_firewall(ssh: SshClient, script_vars: dict[str, str]) -> None:
    # результат намеренно игнорируется (как в setupContainer:155)
    script = templates.replace_vars(templates.load_shared("setup_host_firewall.sh"), script_vars)
    await ssh.run_script(script)
    await guard_ip_options(ssh)


async def guard_ip_options(ssh: SshClient) -> None:
    """Drop IPv4 TCP packets with IP options (CVE-2026-98432). Best effort: an installation goes on without it."""
    await ssh.run_script(templates.load_shared("guard_ip_options.sh"))


async def _startup_container(ssh: SshClient, spec: ProtoSpec, script_vars: dict[str, str]) -> None:
    start_sh = templates.replace_vars(templates.load_protocol(spec.script_folder, "start.sh"), script_vars)
    await ssh.upload_to_container(spec.container, start_sh, "/opt/amnezia/start.sh", append=False)
    await ssh.container_exec(
        spec.container,
        'sh -c "chmod a+x /opt/amnezia/start.sh && /opt/amnezia/start.sh"',
        detach=True,
    )


async def setup_container(
    ssh: SshClient, spec: ProtoSpec, script_vars: dict[str, str], *, is_update: bool = False
) -> None:
    """Полная установка контейнера-протокола на сервер (11 шагов setupContainer)."""
    _assert_safe_vars(script_vars)
    try:
        await ready_host(ssh)
        await prepare_host(ssh, script_vars)
        await _remove_container(ssh, script_vars)
        await _build_container(ssh, spec, script_vars)
        await _run_container(ssh, spec, script_vars)
        await _configure_container(ssh, spec, script_vars)
        await _setup_firewall(ssh, script_vars)
        await _startup_container(ssh, spec, script_vars)
    except SshError as e:
        raise errors.from_ssh(e) from e


class RebuildError(errors.ProvisioningError):
    """Rebuild failure; `intact` is True while the old container was still untouched."""

    def __init__(self, error: errors.ProvisioningError, *, intact: bool) -> None:
        super().__init__(error.code, error.message)
        self.intact = intact


def rebuild_error(e: Exception, *, intact: bool) -> RebuildError:
    """Any failure during a rebuild as RebuildError (SSH, protection checks and bugs included)."""
    if isinstance(e, RebuildError):
        return e
    if isinstance(e, errors.ProvisioningError):
        return RebuildError(e, intact=intact)
    if isinstance(e, SshError):
        return RebuildError(errors.from_ssh(e), intact=intact)
    code = getattr(e, "code", None)
    error = errors.ProvisioningError(code if isinstance(code, str) and code else "internal", str(e) or type(e).__name__)
    return RebuildError(error, intact=intact)


def _backup_failed(spec: ProtoSpec) -> str:
    return "awg_backup_failed" if spec.kind == "wireguard" else "rebuild_backup_failed"


async def build_replacement(ssh: SshClient, spec: ProtoSpec, script_vars: dict[str, str], backup_dir: str) -> str:
    """Build the new image while the old container keeps serving; return the old image id.

    The image tag moves only when the build succeeds, and the running container keeps its own image,
    so every failure here leaves the node as it was (intact). A leftover state copy from an earlier
    failed rebuild is the only recovery copy: refuse instead of overwriting it.
    """
    image_fmt, id_fmt = "'{{.Image}}'", "'{{.Id}}'"
    try:
        _assert_safe_vars(script_vars)
        old_image = (await ssh.run(f"sudo docker inspect -f {image_fmt} {spec.container}")).stdout.strip()
        leftover = (await ssh.run(f"sudo test -e {backup_dir} && echo HUB_BACKUP_EXISTS")).stdout
    except Exception as e:
        raise rebuild_error(e, intact=True) from e
    if not old_image.startswith("sha256:"):
        raise RebuildError(errors.make("container_missing"), intact=True)
    if "HUB_BACKUP_EXISTS" in leftover:
        raise RebuildError(errors.make(_backup_failed(spec), f"{backup_dir} already exists"), intact=True)
    try:
        await _build_container(ssh, spec, script_vars)
        new_image = (await ssh.run(f"sudo docker image inspect -f {id_fmt} {spec.container}")).stdout.strip()
    except Exception as e:
        raise rebuild_error(e, intact=True) from e
    if not new_image.startswith("sha256:") or new_image == old_image:
        raise RebuildError(errors.make("docker_failed", "image was not rebuilt"), intact=True)
    return old_image


async def backup_state(ssh: SshClient, spec: ProtoSpec, state_dir: str, backup_dir: str) -> None:
    """Copy the container's state directory to the host (root-only) right before the swap."""
    try:
        out = (
            await ssh.run(
                f"sudo test ! -e {backup_dir} && sudo docker cp {spec.container}:{state_dir} {backup_dir}"
                f" && sudo chmod -R go-rwx {backup_dir} && echo HUB_BACKUP_OK"
            )
        ).output
    except Exception as e:
        raise rebuild_error(e, intact=True) from e
    if "HUB_BACKUP_OK" not in out:
        raise RebuildError(errors.make(_backup_failed(spec), backup_dir), intact=True)


async def swap_container(
    ssh: SshClient, spec: ProtoSpec, script_vars: dict[str, str], state_dir: str, backup_dir: str
) -> None:
    """Replace the container with one from the new image and copy the backed-up state into it.

    From the removal on the old container is gone, so every failure is reported as not intact; the
    host copy stays for recovery (the caller drops it after verifying the restored state).
    """
    try:
        await ssh.run(f"sudo docker rm -f {spec.container}")
        await _run_container(ssh, spec, script_vars)
        await ssh.run(f"sudo docker cp {backup_dir}/. {spec.container}:{state_dir}/")
        await _setup_firewall(ssh, script_vars)
        await _startup_container(ssh, spec, script_vars)
    except Exception as e:
        raise rebuild_error(e, intact=False) from e


async def tag_image(ssh: SshClient, spec: ProtoSpec, image: str) -> None:
    """The next container starts from this image."""
    await ssh.run(f"sudo docker tag {image} {spec.container}")


async def drop_image(ssh: SshClient, image: str) -> None:
    await ssh.run(f"sudo docker rmi {image} 2>/dev/null; true")


async def drop_backup(ssh: SshClient, backup_dir: str) -> None:
    await ssh.run(f"sudo rm -rf {backup_dir}")


async def remove_container(ssh: SshClient, script_vars: dict[str, str]) -> None:
    """Публичный remove (для vpn_op remove)."""
    try:
        await _remove_container(ssh, script_vars)
    except SshError as e:
        raise errors.from_ssh(e) from e
