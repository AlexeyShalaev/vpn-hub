"""Ошибки provisioning с человекочитаемыми сообщениями (порт ErrorCode из amnezia-client)."""

from __future__ import annotations

from vpnhub.core.i18n import Lang


class ProvisioningError(Exception):
    """Бизнес-ошибка установки/настройки протокола на сервере."""

    def __init__(self, code: str, message: str) -> None:
        self.code = code
        self.message = message
        super().__init__(f"{code}: {message}")


# code -> сообщение (RU), аналог набора ErrorCode Amnezia
MESSAGES: dict[str, str] = {
    "sudo_package_missing": "На сервере не установлен пакет sudo",
    "user_not_in_sudo": "Пользователь не входит в группу sudo/wheel",
    "user_not_in_sudoers": "Пользователю запрещён sudo (sudoers)",
    "password_required": "Требуется беспарольный sudo (sudo -n)",
    "permission_denied": "Недостаточно прав на сервере",
    "server_busy": "Менеджер пакетов сервера занят (dpkg/yum lock)",
    "package_manager_not_found": "Не найден менеджер пакетов на сервере",
    "docker_cgroups_v2": "Docker несовместим с cgroups v2 на этом сервере",
    "docker_pull_rate_limit": "Docker Hub: превышен лимит загрузок образа",
    "docker_runtime_not_supported": "Среда контейнеров не поддерживается (например, podman)",
    "docker_service_not_running": "Служба Docker не запущена",
    "docker_install_failed": "Не удалось установить Docker (пакет не установился)",
    "docker_failed": "Ошибка Docker при сборке/запуске контейнера",
    "kernel_too_old": "Слишком старое ядро Linux для AmneziaWG",
    "port_in_use": "Порт уже занят на сервере",
    "container_missing": "Контейнер не найден на сервере",
    "container_stopped": "Контейнер не запущен",
    "openvpn_sign_failed": "Не удалось подписать клиентский сертификат OpenVPN на сервере",
    "ssh": "Ошибка SSH-подключения к серверу",
    "password_expired": "Сервер требует сменить пароль и до этого не выполняет команды",
    "invalid_params": "Некорректные параметры обфускации",
    "invalid_reality": "Некорректные параметры Reality (shortId/SNI)",
    "awg_unsupported": "Профиль AWG содержит неподдерживаемые параметры 3.1",
    "awg_arch_unsupported": "У выбранной сборки AmneziaWG нет образа для архитектуры сервера",
    "awg_backup_failed": "Не удалось сохранить состояние AmneziaWG перед пересборкой",
    "awg_clients_busy": "Операция с клиентом AmneziaWG не завершилась, пересборка не начата",
    "awg_restore_mismatch": "После пересборки AmneziaWG список пиров не совпал с сохранённым",
    "awg_apply_failed": "AmneziaWG не применил изменение к работающему интерфейсу",
    "rebuild_backup_failed": "Не удалось сохранить ключи людей перед обновлением протокола",
    "rebuild_clients_busy": "Операция с клиентом не завершилась, обновление протокола не начато",
    "rebuild_restore_mismatch": "После обновления протокола ключи людей не совпали с сохранёнными",
    "rebuild_not_started": "Новая версия протокола не запустилась с настройками сервера",
    "telegram_site": "Сервер не открывает сайт, под который маскируется прокси",
    "telegram_not_applied": "Прокси Telegram не принял настройки",
    "telegram_interrupted": "Установка прервалась",
    "internal": "Внутренняя ошибка provisioning",
}

# Те же тексты и подробности к ним по-английски. В БД ошибка лежит по-русски, переводит её `localize`
# на выходе. Ключ может быть куском фразы: остальное (числа, имена, вывод команд) остаётся как есть.
_EN: dict[str, str] = {
    MESSAGES["sudo_package_missing"]: "The sudo package is not installed on the server",
    MESSAGES["user_not_in_sudo"]: "The user is not in the sudo/wheel group",
    MESSAGES["user_not_in_sudoers"]: "The user is not allowed to use sudo (sudoers)",
    MESSAGES["password_required"]: "Passwordless sudo is required (sudo -n)",
    MESSAGES["permission_denied"]: "Not enough rights on the server",
    MESSAGES["server_busy"]: "The package manager of the server is busy (dpkg/yum lock)",
    MESSAGES["package_manager_not_found"]: "No package manager was found on the server",
    MESSAGES["docker_cgroups_v2"]: "Docker does not work with cgroups v2 on this server",
    MESSAGES["docker_pull_rate_limit"]: "Docker Hub: the image download limit is exceeded",
    MESSAGES["docker_runtime_not_supported"]: "The container runtime is not supported (for example, podman)",
    MESSAGES["docker_service_not_running"]: "The Docker service is not running",
    MESSAGES["docker_install_failed"]: "Could not install Docker (the package was not installed)",
    MESSAGES["docker_failed"]: "Docker error while building or starting the container",
    MESSAGES["kernel_too_old"]: "The Linux kernel is too old for AmneziaWG",
    MESSAGES["port_in_use"]: "The port is already in use on the server",
    MESSAGES["container_missing"]: "The container was not found on the server",
    MESSAGES["container_stopped"]: "The container is not running",
    MESSAGES["openvpn_sign_failed"]: "Could not sign the OpenVPN client certificate on the server",
    MESSAGES["ssh"]: "SSH connection to the server failed",
    MESSAGES["password_expired"]: "The server wants a new password and runs no commands until it is set",
    MESSAGES["invalid_params"]: "Wrong obfuscation parameters",
    MESSAGES["invalid_reality"]: "Wrong Reality parameters (shortId/SNI)",
    MESSAGES["awg_unsupported"]: "The AWG profile has 3.1 parameters that are not supported",
    MESSAGES["awg_arch_unsupported"]: "The chosen AmneziaWG build has no image for the architecture of the server",
    MESSAGES["awg_backup_failed"]: "Could not save the state of AmneziaWG before the rebuild",
    MESSAGES["awg_clients_busy"]: "An operation with an AmneziaWG client did not finish, the rebuild was not started",
    MESSAGES["awg_restore_mismatch"]: "After the rebuild the AmneziaWG peers do not match the saved list",
    MESSAGES["awg_apply_failed"]: "AmneziaWG did not apply the change to the running interface",
    MESSAGES["rebuild_backup_failed"]: "Could not save people's keys before the update of the protocol",
    MESSAGES["rebuild_clients_busy"]: "An operation with a client did not finish, the update was not started",
    MESSAGES["rebuild_restore_mismatch"]: "After the update of the protocol people's keys do not match the saved ones",
    MESSAGES["rebuild_not_started"]: "The new version of the protocol did not start with the settings of the server",
    MESSAGES["telegram_site"]: "The server cannot open the site that the proxy pretends to be",
    MESSAGES["telegram_not_applied"]: "The Telegram proxy did not accept the settings",
    MESSAGES["telegram_interrupted"]: "The installation was interrupted",
    MESSAGES["internal"]: "Internal provisioning error",
    # параметры AmneziaWG и Reality
    "ожидается целое число, получено": "a whole number is expected, got",
    ": диапазон '": ": the range '",
    "должен быть возрастающим (a≤b)": "must go up (a≤b)",
    "значение заголовка должно быть > 4": "the header value must be > 4",
    "должно быть в диапазоне": "must be in the range",
    "должно быть меньше": "must be less than",
    "S1 и S2 дают": "S1 and S2 give",
    "S1 и S3 дают": "S1 and S3 give",
    "S2 и S3 дают": "S2 and S3 give",
    "одинаковый размер пакета — запрещено": "the same packet size, this is not allowed",
    "Значения S1..S4 должны быть уникальными": "The values S1..S4 must all be different",
    "Заголовки H1..H4 должны быть попарно различны": "The headers H1..H4 must all be different",
    "должен быть hex чётной длины 2..16, получено": "must be hex with an even length of 2..16, got",
    "SNI должен быть доменным именем (FQDN), получено": "SNI must be a domain name (FQDN), got",
    "SNI содержит недопустимые символы": "SNI has characters that are not allowed",
    "SNI должен оканчиваться доменной зоной, а не числом": "SNI must end with a domain zone, not with a number",
    # SSH, контейнеры и файлы на сервере
    "Некорректный SSH-ключ": "Wrong SSH key",  # of earlier versions, it is still in the history
    "SSH-ключ не читается. Вставьте закрытый ключ целиком, вместе со строками BEGIN и END": (
        "The SSH key cannot be read. Paste the whole private key, with the lines BEGIN and END"
    ),
    "Это открытый ключ, а нужен закрытый: файл без окончания .pub": (
        "This is the public key, and the private one is needed: the file without .pub"
    ),
    "SSH-ключ закрыт паролем. Снимите с него пароль командой ssh-keygen -p и вставьте ключ заново": (
        "The SSH key has a password. Take it off with ssh-keygen -p and paste the key again"
    ),
    "Это ключ PuTTY. Откройте его в PuTTYgen и сохраните: Conversions → Export OpenSSH key": (
        "This is a key of PuTTY. Open it in PuTTYgen and save it: Conversions → Export OpenSSH key"
    ),
    "Не удалось подключиться к": "Could not connect to",
    "SSH-соединение не установлено": "There is no SSH connection",
    "Ошибка выполнения команды": "The command failed",
    "сервер не выполняет команды": "the server does not run commands",
    "SFTP upload не удался": "SFTP upload failed",
    "Не удалось получить список контейнеров": "Could not get the list of containers",
    "На сервере нет Docker": "There is no Docker on the server",
    "Неизвестный формат списка контейнеров": "The list of containers has an unknown format",
    "нет fuser/cat для проверки блокировки": "there is no fuser/cat to check the lock",
    "Не хватает данных для подключения": "Some connection data is missing",
    "Неверный порт": "Wrong port",
    "Outline: недопустимый адрес": "Outline: wrong address",
    "Outline: смена адреса не удалась": "Outline: the address change failed",
    "Outline: неразобранный ответ": "Outline: cannot read the answer to",
    "Outline: в ответе нет accessKeys": "Outline: the answer has no accessKeys",
    "install_server.sh не вернул apiUrl": "install_server.sh did not return apiUrl",
    "из access.txt": "from access.txt",
    "недопустимый": "wrong",
    "не удалось прочитать": "could not read",
    "не удался (rc=": "failed (rc=",
    "вызван для не-AWG протокола": "was called for a protocol that is not AWG",
    "вызван для не-Xray протокола": "was called for a protocol that is not Xray",
    "Соединение оборвалось, пока сервер выполнял команду": "The connection broke while the server ran a command",
    # Xray
    "Контейнер недоступен или занят. Проверьте каталог .hub-edit": (
        "The container is unavailable or busy. Check the .hub-edit folder"
    ),
    "Xray отклонил конфигурацию. Рабочий файл не изменён": (
        "Xray rejected the configuration. The working file was not changed"
    ),
    "Конфигурация изменилась во время операции. Обновите данные": (
        "The configuration changed during the operation. Refresh the data"
    ),
    "Не удалось подготовить конфигурацию Xray": "Could not prepare the Xray configuration",
    "Изменения отменены, предыдущая конфигурация восстановлена": (
        "The changes were undone, the previous configuration is back"
    ),
    "Состояние Xray неизвестно. Проверьте процесс и каталог .hub-edit": (
        "The state of Xray is unknown. Check the process and the .hub-edit folder"
    ),
    "Не удалось прочитать конфигурацию Xray": "Could not read the Xray configuration",
    "Повреждён JSON конфигурации Xray": "The JSON of the Xray configuration is damaged",
    "Ожидался объект server.json": "server.json must be an object",
    "Повреждена таблица клиентов Xray": "The Xray client table is damaged",
    "Файл конфигурации Xray превышает 4 МиБ": "The Xray configuration file is larger than 4 MiB",
    "API статистики Xray должен слушать только 127.0.0.1": "The Xray stats API must listen only on 127.0.0.1",
    "Транспорт VLESS/REALITY не совпадает с профилем": "The VLESS/REALITY transport does not match the profile",
    "Проверьте путь и режим XHTTP в настройках сервера": "Check the XHTTP path and mode in the server settings",
    "Проверьте транспорт, flow и путь XHTTP в настройках Xray": (
        "Check the transport, flow and XHTTP path in the Xray settings"
    ),
    # провал автофикса (remediation.FIXES)
    "Не удалось установить psmisc (fuser). Проверьте доступ в интернет и работу apt/dnf на сервере.": (
        "Could not install psmisc (fuser). Check the internet access and apt/dnf on the server."
    ),
    "Не удалось запустить службу Docker. Посмотрите `journalctl -u docker` на сервере.": (
        "Could not start the Docker service. See `journalctl -u docker` on the server."
    ),
    "Не удалось включить правило. На сервере нужны systemd и nftables или iptables.": (
        "Could not turn on the rule. The server needs systemd and nftables or iptables."
    ),
    # сбор трафика (ServerProtocol.traffic_error)
    "контейнер не запущен": "the container is not running",
    "сервер недоступен по SSH": "the server is not reachable over SSH",
    "точная статистика включается автоматически, данные со следующего сбора": (
        "exact statistics are being turned on, the data comes with the next collection"
    ),
    "OpenVPN status-лог не найден в контейнере": "the OpenVPN status log was not found in the container",
    "нет материала Outline (apiUrl)": "there is no Outline data (apiUrl)",
    "Outline Management API недоступен": "the Outline Management API is unavailable",
    "Xray Stats API не включён": "the Xray Stats API is not turned on",
    "Hysteria2 trafficStats не включён": "Hysteria2 trafficStats is not turned on",
    "Hysteria2 trafficStats API недоступен": "the Hysteria2 trafficStats API is unavailable",
    "wg dump недоступен": "wg dump is unavailable",
    "неизвестный kind": "unknown kind",
}
# длинные фразы раньше: короткая может быть их частью
_EN_ORDER = sorted(_EN, key=len, reverse=True)


def make(code: str, detail: str = "") -> ProvisioningError:
    msg = MESSAGES.get(code, code)
    if detail:
        msg = f"{msg}: {detail}"
    return ProvisioningError(code, msg)


def from_ssh(e: Exception) -> ProvisioningError:
    """A transport error as a provisioning one; a cause that has its own code keeps it."""
    code = getattr(e, "code", "ssh")
    return make("ssh", str(e)) if code == "ssh" else ProvisioningError(code, str(e))


def localize(text: str | None, lang: Lang) -> str | None:
    """Сохранённый русский текст ошибки на языке ответа; незнакомые слова остаются как есть."""
    if text and lang == "en":
        for ru in _EN_ORDER:
            text = text.replace(ru, _EN[ru])
    return text
