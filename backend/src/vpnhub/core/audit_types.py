"""Реестр стабильных кодов событий аудита и их подписей.

Коды-константы держим на бэке, чтобы фронт и запись не расходились. Подписи отдаём фронту
через сериализатор — фронт может использовать их как есть (i18n-библиотеки нет).
"""

from __future__ import annotations

from vpnhub.core.i18n import Lang, request_lang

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
SERVER_PASSWORD = "server.password"
DEVICE_CONNECT = "device.connect"
DEVICE_DISCONNECT = "device.disconnect"
DIRECT_SITES = "hub.direct_sites"
APP_LISTS = "hub.app_lists"
APP_NOTICE = "hub.app_notice"
HUB_ADDRESSES = "hub.addresses"
OUTSIDE_CHECK = "hub.outside_check"
COPIES_ON = "hub.copies_on"
HUB_MOVED = "hub.moved"
HUB_RETURNED = "hub.returned"
TELEGRAM_INSTALL = "telegram.install"
TELEGRAM_REMOVE = "telegram.remove"
TELEGRAM_LINK = "telegram.link"
TELEGRAM_RENEW = "telegram.renew"

# code -> человекочитаемая подпись
LABELS: dict[str, dict[Lang, str]] = {
    AUTH_LOGIN: {"ru": "Вход в систему", "en": "Sign in"},
    GROUP_JOIN: {"ru": "Вступление в группу", "en": "Group join"},
    CONFIG_DOWNLOAD: {"ru": "Выдача конфига", "en": "Config issued"},
    ACCESS_REVOKE: {"ru": "Отзыв доступа", "en": "Access revoked"},
    ACCESS_GRANT: {"ru": "Выдан новый доступ", "en": "New access issued"},
    GROUP_ACCESS: {"ru": "Изменён доступ группы к серверу", "en": "Access of a group to a server changed"},
    PASSKEY_ADD: {"ru": "Добавлен ключ доступа", "en": "Passkey added"},
    PASSKEY_REMOVE: {"ru": "Удалён ключ доступа", "en": "Passkey removed"},
    SERVER_PROTECTION: {"ru": "Изменение защиты сервера", "en": "Server protection changed"},
    SERVER_ARCHIVE: {"ru": "Сервер в архиве", "en": "Server archived"},
    SERVER_UNARCHIVE: {"ru": "Сервер возвращён из архива", "en": "Server restored"},
    SERVER_GUARD: {"ru": "Включён фильтр от взлома", "en": "Filter against break-ins turned on"},
    SERVER_UPDATE: {"ru": "Обновление системы сервера", "en": "Server system update"},
    SERVER_PASSWORD: {"ru": "Задан новый пароль сервера", "en": "New server password set"},
    SERVER_ADDRESS: {"ru": "Изменён адрес сервера", "en": "Server address changed"},
    DEVICE_CONNECT: {"ru": "Подключено приложение", "en": "App connected"},
    DEVICE_DISCONNECT: {"ru": "Отключено приложение", "en": "App disconnected"},
    DIRECT_SITES: {"ru": "Изменён список сайтов мимо VPN", "en": "List of sites without VPN changed"},
    APP_LISTS: {
        "ru": "Включены или выключены списки рекламы и мошенников",
        "en": "Lists of ads and fraud turned on or off",
    },
    APP_NOTICE: {"ru": "Объявление в приложениях", "en": "Announcement in the apps"},
    HUB_ADDRESSES: {"ru": "Изменены запасные адреса хаба", "en": "Spare addresses of the hub changed"},
    OUTSIDE_CHECK: {
        "ru": "Включена или выключена проверка серверов из других сетей",
        "en": "Checks of servers from other networks turned on or off",
    },
    COPIES_ON: {"ru": "Устройству разрешено хранить копии хаба", "en": "A device may keep copies of the hub"},
    HUB_MOVED: {"ru": "Хаб переехал", "en": "The hub has moved"},
    HUB_RETURNED: {"ru": "Хаб снова работает здесь", "en": "The hub works here again"},
    TELEGRAM_INSTALL: {"ru": "Установка прокси для Telegram", "en": "Telegram proxy installed"},
    TELEGRAM_REMOVE: {"ru": "Удалён прокси для Telegram", "en": "Telegram proxy removed"},
    TELEGRAM_LINK: {"ru": "Выдана ссылка для Telegram", "en": "Link for Telegram issued"},
    TELEGRAM_RENEW: {"ru": "Заменена ссылка для Telegram", "en": "Link for Telegram replaced"},
}


def label(code: str) -> str:
    """Подпись события на языке запроса; неизвестный код возвращается как есть (forward-совместимость)."""
    names = LABELS.get(code)
    return names[request_lang.get()] if names else code
