"""Реестр стабильных кодов событий аудита и их русских подписей.

Коды-константы держим на бэке, чтобы фронт и запись не расходились. Подписи отдаём фронту
через сериализатор — фронт может использовать их как есть (i18n-библиотеки нет).
"""

from __future__ import annotations

# --- стабильные коды событий ---
AUTH_LOGIN = "auth.login"
GROUP_JOIN = "group.join"
CONFIG_DOWNLOAD = "config.download"
ACCESS_REVOKE = "access.revoke"
ACCESS_GRANT = "access.grant"
GROUP_ACCESS = "group.server_access"
PASSKEY_ADD = "passkey.add"
PASSKEY_REMOVE = "passkey.remove"
SERVER_PROTECTION = "server.protection"
SERVER_ARCHIVE = "server.archive"
SERVER_UNARCHIVE = "server.unarchive"
SERVER_GUARD = "server.guard"
SERVER_UPDATE = "server.update"
SERVER_ADDRESS = "server.address"
DEVICE_CONNECT = "device.connect"
DEVICE_DISCONNECT = "device.disconnect"
DIRECT_SITES = "hub.direct_sites"
APP_LISTS = "hub.app_lists"
TELEGRAM_INSTALL = "telegram.install"
TELEGRAM_REMOVE = "telegram.remove"
TELEGRAM_LINK = "telegram.link"
TELEGRAM_RENEW = "telegram.renew"

# code -> человекочитаемая русская подпись
LABELS: dict[str, str] = {
    AUTH_LOGIN: "Вход в систему",
    GROUP_JOIN: "Вступление в группу",
    CONFIG_DOWNLOAD: "Выдача конфига",
    ACCESS_REVOKE: "Отзыв доступа",
    ACCESS_GRANT: "Выдан новый доступ",
    GROUP_ACCESS: "Изменён доступ группы к серверу",
    PASSKEY_ADD: "Добавлен ключ доступа",
    PASSKEY_REMOVE: "Удалён ключ доступа",
    SERVER_PROTECTION: "Изменение защиты сервера",
    SERVER_ARCHIVE: "Сервер в архиве",
    SERVER_UNARCHIVE: "Сервер возвращён из архива",
    SERVER_GUARD: "Включён фильтр от взлома",
    SERVER_UPDATE: "Обновление системы сервера",
    SERVER_ADDRESS: "Изменён адрес сервера",
    DEVICE_CONNECT: "Подключено приложение",
    DEVICE_DISCONNECT: "Отключено приложение",
    DIRECT_SITES: "Изменён список сайтов мимо VPN",
    APP_LISTS: "Включены или выключены списки рекламы и мошенников",
    TELEGRAM_INSTALL: "Установка прокси для Telegram",
    TELEGRAM_REMOVE: "Удалён прокси для Telegram",
    TELEGRAM_LINK: "Выдана ссылка для Telegram",
    TELEGRAM_RENEW: "Заменена ссылка для Telegram",
}


def label(code: str) -> str:
    """Русская подпись события; неизвестный код возвращается как есть (forward-совместимость)."""
    return LABELS.get(code, code)
