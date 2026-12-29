"""Реестр подсказок-ремедиаций для ошибок provisioning.

Превращает машинный код ошибки (ProvisioningError.code, сохранённый в
ServerProtocol.error_code) в человекочитаемую подсказку: что случилось, почему и
как чинить. Часть кейсов чинится автоматически по SSH (kind="auto" + fix_id →
идемпотентный скрипт из scripts/), остальные — текстовая инструкция пользователю
(kind="manual") либо «неисправимо» (kind="none").

Модуль-лист: зависит только от errors (для распознавания префикса кода в легаси-строках),
поэтому его безопасно импортировать из common/serializers и из services.
"""

from __future__ import annotations

from dataclasses import dataclass

from vpnhub.core.i18n import request_lang
from vpnhub.infra.provisioning import errors


@dataclass(frozen=True)
class Remediation:
    """Одна запись реестра: как объяснить ошибку и (опционально) как её починить."""

    code: str  # совпадает с ServerProtocol.error_code / ProvisioningError.code
    kind: str  # "auto" | "manual" | "none"
    title: str  # короткая суть по-русски
    explanation: str  # почему так вышло
    detail_contains: str | None = None  # уточнение для перегруженных кодов (напр. "internal" + "fuser")
    fix_id: str | None = None  # для kind="auto": какой фикс запускать (см. FIXES / reinstall)
    fix_label: str | None = None  # подпись кнопки автофикса
    manual_steps: tuple[str, ...] = ()  # для kind="manual": шаги/команды для пользователя


@dataclass(frozen=True)
class FixScript:
    """Идемпотентный фикс-скрипт: имя файла в scripts/, маркер успеха, подсказка при провале."""

    script: str
    ok_marker: str
    fail_hint: str


# fix_id → скрипт. Специальный fix_id "reinstall" здесь НЕ значится: он означает
# «пред-скрипт не нужен, достаточно чистой переустановки контейнера» (см. ServerService.apply_fix).
FIXES: dict[str, FixScript] = {
    "install_psmisc": FixScript(
        script="fix_install_psmisc.sh",
        ok_marker="FIX_PSMISC_OK",
        fail_hint="Не удалось установить psmisc (fuser). Проверьте доступ в интернет и работу apt/dnf на сервере.",
    ),
    "start_docker": FixScript(
        script="fix_start_docker.sh",
        ok_marker="FIX_DOCKER_ACTIVE",
        fail_hint="Не удалось запустить службу Docker. Посмотрите `journalctl -u docker` на сервере.",
    ),
    # чинит сервер, а не протокол: переустановка не нужна (см. ServerSystemService.protect)
    "guard_ip_options": FixScript(
        script="guard_ip_options.sh",
        ok_marker="FIX_GUARD_OK",
        fail_hint="Не удалось включить правило. На сервере нужны systemd и nftables или iptables.",
    ),
}


# Порядок важен: для одного code сначала ищется запись с detail_contains (специфичная),
# затем общая (detail_contains=None). См. resolve().
REMEDIATIONS: tuple[Remediation, ...] = (
    # ---- авто-исправимые по SSH (только безопасные идемпотентные) ----
    Remediation(
        code="internal",
        detail_contains="fuser",
        kind="auto",
        fix_id="install_psmisc",
        fix_label="Исправить и продолжить",
        title="Не хватает утилиты fuser для проверки блокировки пакетов",
        explanation=(
            "На сервере не установлен пакет psmisc (даёт fuser). Панель не может проверить, "
            "занят ли менеджер пакетов, и прерывает установку. Поставим psmisc и продолжим установку."
        ),
    ),
    Remediation(
        code="docker_service_not_running",
        kind="auto",
        fix_id="start_docker",
        fix_label="Запустить Docker",
        title="Служба Docker не запущена",
        explanation="Docker установлен, но демон не активен. Запустим его и продолжим установку.",
    ),
    Remediation(
        code="container_missing",
        kind="auto",
        fix_id="reinstall",
        fix_label="Переустановить",
        title="Контейнер не найден на сервере",
        explanation="Контейнер не создался или сразу упал. Поможет чистая переустановка протокола.",
    ),
    # ---- инструкция пользователю (kind="manual") ----
    Remediation(
        code="container_stopped",
        kind="manual",
        title="Протокол остановлен",
        explanation="Его контейнер есть на сервере, но не запущен, поэтому изменить настройки нельзя.",
        manual_steps=(
            "Нажмите «Запустить» у этого протокола.",
            "Если он не запускается, его порт, скорее всего, занят другой программой: переустановите протокол "
            "на другом порту или удалите его.",
        ),
    ),
    Remediation(
        code="server_busy",
        kind="manual",
        title="Менеджер пакетов сервера занят",
        explanation=(
            "Другой процесс (apt/dnf или автообновления) держит блокировку пакетного менеджера. "
            "Панель уже ждала около 5 минут."
        ),
        manual_steps=(
            "Дождитесь окончания текущих обновлений и повторите установку.",
            "Если висит надолго: sudo systemctl stop unattended-upgrades",
        ),
    ),
    Remediation(
        code="port_in_use",
        kind="manual",
        title="Порт уже занят на сервере",
        explanation="Порт протокола занят другим процессом или контейнером.",
        manual_steps=(
            "Посмотрите, кто держит порт: sudo ss -ltnup | grep <порт>",
            "Проверьте контейнеры: sudo docker ps --filter publish=<порт>",
            "Освободите порт или переустановите протокол на другом порту.",
        ),
    ),
    Remediation(
        code="sudo_package_missing",
        kind="manual",
        title="На сервере не установлен sudo",
        explanation="Установка требует sudo, но пакет отсутствует.",
        manual_steps=(
            "Зайдите на сервер под root.",
            "Установите sudo: apt-get install -y sudo (или dnf/yum/zypper/pacman).",
        ),
    ),
    Remediation(
        code="user_not_in_sudo",
        kind="manual",
        title="Пользователь не входит в группу sudo/wheel",
        explanation="У пользователя нет прав sudo, поэтому установка невозможна.",
        manual_steps=(
            "Под root: usermod -aG sudo <user> (Debian/Ubuntu) или usermod -aG wheel <user> (RHEL/Arch).",
            "Перезайдите по SSH, чтобы права применились.",
        ),
    ),
    Remediation(
        code="user_not_in_sudoers",
        kind="manual",
        title="Пользователю запрещён sudo (sudoers)",
        explanation="Панель использует только беспарольный sudo (sudo -n), а у пользователя его нет.",
        manual_steps=(
            "Под root добавьте правило NOPASSWD:",
            "echo '<user> ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/vpnhub && chmod 440 /etc/sudoers.d/vpnhub",
        ),
    ),
    Remediation(
        code="password_required",
        kind="manual",
        title="Нужен беспарольный sudo",
        explanation="Панель никогда не передаёт пароль sudo — требуется NOPASSWD-правило либо вход под root.",
        manual_steps=(
            "Под root настройте NOPASSWD sudo:",
            "echo '<user> ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/vpnhub && chmod 440 /etc/sudoers.d/vpnhub",
            "Либо укажите в карточке сервера пользователя root.",
        ),
    ),
    Remediation(
        code="permission_denied",
        kind="manual",
        title="Недостаточно прав на сервере",
        explanation="Обычно это отсутствующий или недоступный домашний каталог пользователя.",
        manual_steps=(
            "Проверьте домашний каталог пользователя.",
            "mkdir -p /home/<user> && chown <user>: /home/<user>",
        ),
    ),
    Remediation(
        code="docker_cgroups_v2",
        kind="manual",
        title="Docker несовместим с cgroups v2",
        explanation="Старая версия Docker на хосте с чистым cgroup v2.",
        manual_steps=(
            "Обновите Docker до версии с поддержкой cgroup v2 (docker-ce/docker.io).",
            "Либо переведите хост на cgroup v1: добавьте systemd.unified_cgroup_hierarchy=0 в GRUB_CMDLINE_LINUX,"
            " затем update-grub && reboot.",
        ),
    ),
    Remediation(
        code="docker_failed",
        kind="manual",
        title="Docker не смог собрать или запустить контейнер",
        explanation="Чаще всего серверу не удалось скачать образ. Точная причина указана в тексте ошибки.",
        manual_steps=(
            "Проверьте, что с сервера открывается Docker Hub: curl -I https://registry-1.docker.io/v2/",
            "Проверьте свободное место на диске: df -h",
            "Повторите установку этого протокола.",
        ),
    ),
    Remediation(
        code="docker_pull_rate_limit",
        kind="manual",
        title="Docker Hub: превышен лимит загрузок образа",
        explanation="Анонимный лимит Docker Hub исчерпан — образ не скачивается.",
        manual_steps=(
            "Авторизуйтесь на сервере: sudo docker login (аккаунт поднимает лимит).",
            "Либо подождите ~6 часов до сброса лимита и повторите.",
        ),
    ),
    Remediation(
        code="docker_runtime_not_supported",
        kind="manual",
        title="Среда контейнеров не поддерживается",
        explanation="На сервере обнаружен podman вместо Docker.",
        manual_steps=(
            "Установите настоящий Docker: dnf install -y docker-ce (или docker.io на Debian).",
            "При необходимости удалите podman-docker.",
        ),
    ),
    Remediation(
        code="docker_install_failed",
        kind="manual",
        title="Не удалось установить Docker",
        explanation=(
            "Пакет Docker не установился. Частая причина на Ubuntu/Debian — конфликт пакета docker.io "
            "с уже стоящим containerd.io (из официального репозитория Docker): вместе они не уживаются. "
            "Панель предпочитает docker-ce, но здесь установка не завершилась (нет доступа к "
            "download.docker.com, apt занят или репозиторий сломан)."
        ),
        manual_steps=(
            "Посмотрите, что установлено: dpkg -l | grep -E 'docker|containerd'",
            "Если стоит containerd.io — ставьте docker-ce, не docker.io: sudo apt-get install -y docker-ce",
            "Проверьте доступ в интернет и apt: sudo apt-get update",
            "После установки Docker переустановите протокол в панели.",
        ),
    ),
    Remediation(
        code="ssh",
        kind="manual",
        title="Не удалось подключиться к серверу по SSH",
        explanation="Транспортная ошибка: панель не смогла открыть SSH-канал к серверу.",
        manual_steps=(
            "Проверьте доступность host:port: nc -vz <host> <port>",
            "Проверьте логин, порт, ключ/пароль в карточке сервера.",
            "Проверьте firewall/security-group на SSH-порт.",
        ),
    ),
    Remediation(
        code="password_expired",
        kind="manual",
        title="Сервер требует сменить пароль",
        explanation=(
            "Так провайдеры выдают новые серверы: пароль из письма одноразовый. Пока его не сменили, "
            "сервер пускает панель, но не выполняет её команды."
        ),
        manual_steps=(
            "Нажмите «Задать новый пароль» вверху страницы сервера и повторите установку.",
            "Если Hub входит по ключу, смените пароль в терминале: ssh <логин>@<адрес сервера>",
        ),
    ),
    # ---- неисправимо / только диагностика (kind="none") ----
    Remediation(
        code="package_manager_not_found",
        kind="none",
        title="Неподдерживаемый дистрибутив",
        explanation=(
            "Панель поддерживает apt/dnf/yum/zypper/pacman, но на сервере ни один не найден. "
            "Используйте поддерживаемый Linux (Debian/Ubuntu, Fedora/RHEL, openSUSE, Arch)."
        ),
    ),
    Remediation(
        code="internal",
        kind="none",
        title="Внутренняя ошибка provisioning",
        explanation=(
            "Обычно это признак бага панели или нездорового контейнера — авто-исправление недоступно. "
            "Проверьте `docker logs` соответствующего контейнера на сервере."
        ),
    ),
)


# английские тексты: (title, explanation, fix_label, manual_steps); ключ — detail_contains, если он есть, иначе code
_EN: dict[str, tuple[str, str, str | None, tuple[str, ...]]] = {
    "fuser": (
        "The fuser tool, needed to check the package lock, is missing",
        "The psmisc package (it has fuser) is not installed on the server. The panel cannot check whether "
        "the package manager is busy and stops the installation. We will install psmisc and continue.",
        "Fix and continue",
        (),
    ),
    "docker_service_not_running": (
        "The Docker service is not running",
        "Docker is installed, but its daemon is not active. We will start it and continue the installation.",
        "Start Docker",
        (),
    ),
    "container_missing": (
        "The container was not found on the server",
        "The container was not created or stopped at once. A clean reinstall of the protocol will help.",
        "Reinstall",
        (),
    ),
    "container_stopped": (
        "The protocol is stopped",
        "Its container is on the server, but it does not run, so the settings cannot be changed.",
        None,
        (
            "Press Start next to this protocol.",
            "If it does not start, its port is most likely taken by another program: reinstall the protocol "
            "on another port or remove it.",
        ),
    ),
    "server_busy": (
        "The package manager of the server is busy",
        "Another process (apt/dnf or automatic updates) holds the lock of the package manager. "
        "The panel has already waited for about 5 minutes.",
        None,
        (
            "Wait until the current updates finish and repeat the installation.",
            "If it hangs for a long time: sudo systemctl stop unattended-upgrades",
        ),
    ),
    "port_in_use": (
        "The port is already in use on the server",
        "Another process or container uses the port of the protocol.",
        None,
        (
            "See what holds the port: sudo ss -ltnup | grep <port>",
            "Check the containers: sudo docker ps --filter publish=<port>",
            "Free the port or reinstall the protocol on another port.",
        ),
    ),
    "sudo_package_missing": (
        "sudo is not installed on the server",
        "The installation needs sudo, but the package is missing.",
        None,
        (
            "Log in to the server as root.",
            "Install sudo: apt-get install -y sudo (or dnf/yum/zypper/pacman).",
        ),
    ),
    "user_not_in_sudo": (
        "The user is not in the sudo/wheel group",
        "The user has no sudo rights, so the installation is not possible.",
        None,
        (
            "As root: usermod -aG sudo <user> (Debian/Ubuntu) or usermod -aG wheel <user> (RHEL/Arch).",
            "Log in over SSH again for the rights to take effect.",
        ),
    ),
    "user_not_in_sudoers": (
        "The user is not allowed to use sudo (sudoers)",
        "The panel uses only passwordless sudo (sudo -n), and the user does not have it.",
        None,
        (
            "As root, add a NOPASSWD rule:",
            "echo '<user> ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/vpnhub && chmod 440 /etc/sudoers.d/vpnhub",
        ),
    ),
    "password_required": (
        "Passwordless sudo is needed",
        "The panel never sends a sudo password: it needs a NOPASSWD rule or a login as root.",
        None,
        (
            "As root, set up NOPASSWD sudo:",
            "echo '<user> ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/vpnhub && chmod 440 /etc/sudoers.d/vpnhub",
            "Or set the user to root in the server settings.",
        ),
    ),
    "permission_denied": (
        "Not enough rights on the server",
        "Usually the home folder of the user is missing or cannot be opened.",
        None,
        (
            "Check the home folder of the user.",
            "mkdir -p /home/<user> && chown <user>: /home/<user>",
        ),
    ),
    "docker_cgroups_v2": (
        "Docker does not work with cgroups v2",
        "An old version of Docker on a host with cgroup v2 only.",
        None,
        (
            "Update Docker to a version that supports cgroup v2 (docker-ce/docker.io).",
            "Or switch the host to cgroup v1: add systemd.unified_cgroup_hierarchy=0 to GRUB_CMDLINE_LINUX,"
            " then update-grub && reboot.",
        ),
    ),
    "docker_failed": (
        "Docker could not build or start the container",
        "Most often the server could not download the image. The error text has the exact reason.",
        None,
        (
            "Check that the server can open Docker Hub: curl -I https://registry-1.docker.io/v2/",
            "Check the free disk space: df -h",
            "Repeat the installation of this protocol.",
        ),
    ),
    "docker_pull_rate_limit": (
        "Docker Hub: the image download limit is exceeded",
        "The anonymous limit of Docker Hub is used up, so the image cannot be downloaded.",
        None,
        (
            "Log in on the server: sudo docker login (an account raises the limit).",
            "Or wait about 6 hours until the limit resets and try again.",
        ),
    ),
    "docker_runtime_not_supported": (
        "The container runtime is not supported",
        "The server has podman instead of Docker.",
        None,
        (
            "Install the real Docker: dnf install -y docker-ce (or docker.io on Debian).",
            "Remove podman-docker if needed.",
        ),
    ),
    "docker_install_failed": (
        "Could not install Docker",
        "The Docker package was not installed. A common reason on Ubuntu/Debian is a conflict of the docker.io "
        "package with containerd.io that is already there (from the official Docker repository): they cannot "
        "live together. The panel prefers docker-ce, but here the installation did not finish (no access to "
        "download.docker.com, apt is busy or the repository is broken).",
        None,
        (
            "See what is installed: dpkg -l | grep -E 'docker|containerd'",
            "If containerd.io is there, install docker-ce, not docker.io: sudo apt-get install -y docker-ce",
            "Check the internet access and apt: sudo apt-get update",
            "When Docker is installed, reinstall the protocol in the panel.",
        ),
    ),
    "ssh": (
        "Could not connect to the server over SSH",
        "A transport error: the panel could not open an SSH channel to the server.",
        None,
        (
            "Check that host:port is reachable: nc -vz <host> <port>",
            "Check the login, the port and the key or password in the server settings.",
            "Check the firewall/security group for the SSH port.",
        ),
    ),
    "password_expired": (
        "The server wants a new password",
        "Providers hand out new servers like this: the password from the letter works once. Until it is changed, "
        "the server lets the panel in, but does not run its commands.",
        None,
        (
            "Press Set a new password at the top of the server page and repeat the installation.",
            "If Hub logs in with a key, change the password in a terminal: ssh <login>@<server address>",
        ),
    ),
    "package_manager_not_found": (
        "The distribution is not supported",
        "The panel supports apt/dnf/yum/zypper/pacman, but none of them was found on the server. "
        "Use a supported Linux (Debian/Ubuntu, Fedora/RHEL, openSUSE, Arch).",
        None,
        (),
    ),
    "internal": (
        "Internal provisioning error",
        "Usually this is a bug of the panel or an unhealthy container, an automatic fix is not available. "
        "Check `docker logs` of the container on the server.",
        None,
        (),
    ),
}


def _parse_code_prefix(text: str | None) -> str | None:
    """Достать код из легаси-строки вида 'code: message' (для строк без error_code)."""
    if not text:
        return None
    head = text.split(":", 1)[0].strip()
    return head if head in errors.MESSAGES else None


def resolve(code: str | None, error_text: str | None) -> Remediation | None:
    """Подобрать подсказку по коду ошибки (или по префиксу легаси-строки).

    Для перегруженных кодов (напр. "internal") сначала выбирается запись с detail_contains,
    подходящая под текст ошибки, затем — общая запись без detail_contains.
    """
    eff = code or _parse_code_prefix(error_text)
    if not eff:
        return None
    text = error_text or ""
    candidates = [r for r in REMEDIATIONS if r.code == eff]
    for r in candidates:
        if r.detail_contains and r.detail_contains in text:
            return r
    for r in candidates:
        if not r.detail_contains:
            return r
    return None


def to_dict(rem: Remediation) -> dict:
    """Сериализация подсказки в DTO для фронта (camelCase)."""
    title, explanation, fix_label, steps = rem.title, rem.explanation, rem.fix_label, rem.manual_steps
    if request_lang.get() == "en":
        title, explanation, fix_label, steps = _EN[rem.detail_contains or rem.code]
    return {
        "kind": rem.kind,
        "title": title,
        "explanation": explanation,
        "canAutoFix": rem.kind == "auto",
        "fixLabel": fix_label,
        "manualSteps": list(steps),
    }
