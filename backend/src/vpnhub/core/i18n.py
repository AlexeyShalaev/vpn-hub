"""Серверная локализация ответов — тот же дух, что и на фронте (frontend/src/lib/i18n.ts).

Зачем: пользователь выбирает язык в интерфейсе, и бэкенд должен возвращать
человекочитаемый текст (ошибки, заметки релизов) на этом языке. Инфраструктуры
gettext/babel сознательно избегаем — панель self-hosted, зависимости держим под
контролем. Достаточно словаря ключ→{ru,en} + интерполяции `{var}`.

Как это связано с ошибками: доменные ошибки (`core.errors.DomainError`) несут
`key` + `params` вместо готовой строки. Центральный обработчик в
`api/entrypoint.py` определяет язык запроса (`resolve_lang`) и рендерит
`translate(key, lang, **params)`. `ru` — источник истины, `en` обязан покрывать
ровно те же ключи (проверяется тестом test_i18n_parity).

Как добавить сообщение: допишите ключ в `MESSAGES` с обоими языками и используйте
`raise BadRequest(key="...", params={...})` (или соответствующий подкласс).
"""

from __future__ import annotations

import re
from contextvars import ContextVar
from typing import Literal

Lang = Literal["ru", "en"]
LANGS: tuple[Lang, ...] = ("ru", "en")
DEFAULT_LANG: Lang = "ru"

# ── словарь сообщений: ключ → перевод на каждый язык ─────────────────────────────
# `ru` — источник истины. `en` обязан содержать те же ключи (см. тест паритета).
# Значения могут содержать плейсхолдеры `{name}` — их подставляет `translate(...)`.
MESSAGES: dict[str, dict[Lang, str]] = {
    # базовые дефолты доменных ошибок (core/errors.py)
    "error.generic": {"ru": "Ошибка", "en": "Error"},
    "error.not_found": {"ru": "Не найдено", "en": "Not found"},
    "error.unauthorized": {"ru": "Требуется вход", "en": "Sign in required"},
    "error.forbidden": {"ru": "Недостаточно прав", "en": "Insufficient permissions"},
    "error.too_many_requests": {
        "ru": "Слишком много попыток, попробуйте позже",
        "en": "Too many attempts, try again later",
    },
    "error.csrf": {"ru": "Запрос отклонён (CSRF)", "en": "Request rejected (CSRF)"},
    # статусы самообновления (возвращаются не как ошибка, а как data-ответ)
    "update.already_running": {"ru": "Обновление уже запущено", "en": "An update is already running"},
    "update.k8s_no_rbac": {
        "ru": "Панель работает в Kubernetes, но у неё нет прав patch на свой Deployment. "
        "Примените RBAC: kubectl apply -k нужный оверлей из deploy/k8s "
        "(или kubectl apply -f deploy/k8s/base/rbac.yaml и задайте serviceAccountName: vpnhub у Deployment).",
        "en": "The panel runs in Kubernetes, but it may not patch its own Deployment. "
        "Apply the RBAC: kubectl apply -k the overlay you use from deploy/k8s "
        "(or kubectl apply -f deploy/k8s/base/rbac.yaml and set serviceAccountName: vpnhub in the Deployment).",
    },
    "update.not_configured": {
        "ru": "Автообновление не настроено. Обновите образ вручную.",
        "en": "Auto-update is not configured. Update the image manually.",
    },
    "update.by_app": {
        "ru": "Этот хаб живёт на вашем компьютере, новые версии ставит приложение VPN Hub.",
        "en": "This hub lives on your computer, and the VPN Hub app installs its new versions.",
    },
    "update.already_latest": {
        "ru": "Установлена последняя версия — обновлять нечего",
        "en": "You already have the latest version — nothing to update",
    },
    "update.check_disabled": {
        "ru": "Проверка обновлений отключена (VPNHUB_UPDATE_FEED_URL=off)",
        "en": "Update check is disabled (VPNHUB_UPDATE_FEED_URL=off)",
    },
    "update.feed_failed": {
        "ru": "Не удалось получить фид обновлений: {error}",
        "en": "Failed to fetch the update feed: {error}",
    },
    "update.image_not_ready": {
        "ru": (
            "Образ версии {version} ещё не опубликован. Обычно он появляется через 10–15 минут"
            " после релиза, попробуйте позже"
        ),
        "en": (
            "The image for version {version} is not published yet. It usually appears 10-15 minutes"
            " after the release, try again later"
        ),
    },
    # ── ключи модулей (пополняются миграцией i18n) ───────────────────────────────
    # AUTO-KEYS-START — не удалять этот маркер: между ним и AUTO-KEYS-END живут
    # сообщения, извлечённые из сервисов/роутеров при переводе бэкенда.
    "admin.device_limit_min": {
        "ru": "Лимит устройств должен быть не меньше 1",
        "en": "Device limit must be at least 1",
    },
    "admin.name_phone_required": {"ru": "Имя и телефон обязательны", "en": "Name and phone are required"},
    "admin.retention_days_negative": {
        "ru": "Дни хранения не могут быть отрицательными",
        "en": "Retention days cannot be negative",
    },
    "admin.size_cap_negative": {
        "ru": "Лимит размера не может быть отрицательным",
        "en": "Size limit cannot be negative",
    },
    "admin.user_not_found": {"ru": "Пользователь не найден", "en": "User not found"},
    "awg.already_on_build": {
        "ru": "Протокол уже работает на этой сборке AmneziaWG",
        "en": "The protocol already runs this AmneziaWG build",
    },
    "awg.build_not_selected": {
        "ru": "Сборка относится к протоколу, который не выбран для установки",
        "en": "The build belongs to a protocol that is not selected for install",
    },
    "awg.cross_profile": {
        "ru": "Смена профиля AmneziaWG доступна только как предпросмотр последствий",
        "en": "Changing the AmneziaWG profile is available only as a consequences preview",
    },
    "awg.experimental_confirmation_required": {
        "ru": "Сборка не проверена на стенде. Подтвердите экспериментальную сборку",
        "en": "The build is not verified on a stand. Confirm the experimental build",
    },
    "awg.no_params": {
        "ru": "Для протокола не сохранены параметры AmneziaWG — пересборка невозможна",
        "en": "No AmneziaWG parameters are saved for the protocol, so it cannot be rebuilt",
    },
    "awg.unknown_build": {"ru": "Неизвестная сборка AmneziaWG", "en": "Unknown AmneziaWG build"},
    "awg.unsupported_profile": {
        "ru": "На узле обнаружен профиль 3.1, который Hub не поддерживает",
        "en": "The node runs a 3.1 profile that Hub does not support",
    },
    "awg.update_confirm_required": {
        "ru": "Сначала откройте предпросмотр и подтвердите пересборку",
        "en": "Open the preview and confirm the rebuild first",
    },
    "awg.update_in_progress": {
        "ru": "Протокол уже пересобирается или устанавливается",
        "en": "The protocol is already being rebuilt or installed",
    },
    "auth.account_blocked": {
        "ru": "Аккаунт заблокирован. Обратитесь к администратору.",
        "en": "Account is blocked. Please contact the administrator.",
    },
    "auth.account_pending": {
        "ru": "Аккаунт ожидает подтверждения администратора.",
        "en": "Account is pending administrator approval.",
    },
    "auth.admin_already_created": {"ru": "Администратор уже создан", "en": "Administrator has already been created"},
    "auth.current_password_incorrect": {"ru": "Текущий пароль неверен", "en": "Current password is incorrect"},
    "auth.enter_phone_password": {"ru": "Введите телефон и пароль", "en": "Enter phone and password"},
    "auth.fill_name_phone_password": {
        "ru": "Заполните имя, телефон и пароль",
        "en": "Please fill in name, phone, and password",
    },
    "auth.entry_expired": {
        "ru": "Эта ссылка уже не действует. Откройте панель из приложения VPN Hub ещё раз.",
        "en": "This link no longer works. Open the panel from the VPN Hub app again.",
    },
    "auth.invalid_credentials": {"ru": "Неверный телефон или пароль", "en": "Invalid phone or password"},
    "auth.invalid_phone": {"ru": "Введите корректный номер телефона", "en": "Enter a valid phone number"},
    "auth.owner": {"ru": "Владелец", "en": "Owner"},
    "auth.passwords_mismatch": {"ru": "Пароли не совпадают", "en": "Passwords do not match"},
    "auth.phone_already_registered": {
        "ru": "Этот номер уже зарегистрирован",
        "en": "This phone number is already registered",
    },
    "auth.session_not_found": {"ru": "Сессия не найдена", "en": "Session not found"},
    "authApi.master_key_required": {"ru": "Задайте мастер-ключ восстановления", "en": "Set a recovery master key"},
    "authApi.master_key_too_short": {
        "ru": "Мастер-ключ — минимум 8 символов",
        "en": "Master key must be at least 8 characters",
    },
    "authApi.system_already_configured": {"ru": "Система уже настроена", "en": "The system is already set up"},
    "backup.corrupted_file": {"ru": "Повреждённый файл бэкапа", "en": "Corrupted backup file"},
    "backup.encryption_key_not_set": {
        "ru": "Не задан ключ шифрования бэкапов",
        "en": "Backup encryption key is not set",
    },
    "backup.enter_master_key": {"ru": "Введите мастер-ключ бэкапа", "en": "Enter the backup master key"},
    "backup.invalid_backup_name": {"ru": "Некорректное имя бэкапа", "en": "Invalid backup name"},
    "backup.invalid_frequency": {"ru": "Недопустимая частота бэкапа", "en": "Invalid backup frequency"},
    "backup.master_key_env_immutable": {
        "ru": "Мастер-ключ задан через переменную окружения и не меняется из интерфейса",
        "en": "The master key is set via an environment variable and cannot be changed from the interface",
    },
    "backup.master_key_too_short": {
        "ru": "Мастер-ключ — минимум 8 символов",
        "en": "Master key must be at least 8 characters",
    },
    "backup.master_key_too_simple": {"ru": "Слишком простой мастер-ключ", "en": "Master key is too simple"},
    "backup.not_a_backup_file": {"ru": "Файл не является бэкапом VPN Hub", "en": "This file is not a VPN Hub backup"},
    "backup.not_found": {"ru": "Бэкап не найден", "en": "Backup not found"},
    "backup.schema_version_mismatch": {
        "ru": "База хаба не той версии, что его программа ({current_rev} вместо {backup_rev}). Перезапустите хаб и повторите",  # noqa: E501
        "en": "The database of the hub is not of the version of its program ({current_rev} instead of {backup_rev}). Restart the hub and try again",  # noqa: E501
    },
    "backup.newer_version": {
        "ru": "Копия сделана более новой версией хаба. Обновите этот хаб и повторите",
        "en": "The copy was made by a later version of the hub. Update this hub and try again",
    },
    "moves.moved": {
        "ru": "Хаб переехал: {to}. Здесь можно только смотреть, меняйте всё там",
        "en": "The hub has moved: {to}. Here you can only look, change everything there",
    },
    "moves.moved_already": {"ru": "Этот хаб уже переехал", "en": "This hub has moved already"},
    "moves.not_moved": {"ru": "Этот хаб никуда не переезжал", "en": "This hub has not moved anywhere"},
    "moves.busy": {
        "ru": "На сервер сейчас ставится VPN. Дождитесь конца и повторите",
        "en": "A VPN is being installed on a server. Wait for the end and try again",
    },
    "moves.wrong_password": {"ru": "Неверный пароль от панели", "en": "Wrong password of the panel"},
    "moves.no_copies": {
        "ru": "Этому устройству не разрешено хранить копии хаба",
        "en": "This device may not keep copies of the hub",
    },
    "moves.another_device": {
        "ru": "Хаб увезло другое устройство. Вернуть его сюда можно в панели",
        "en": "Another device has taken the hub away. The panel can bring it back here",
    },
    "backup.wrong_key_or_corrupted": {
        "ru": "Неверный ключ или повреждённый файл бэкапа",
        "en": "Wrong key or corrupted backup file",
    },
    "config.create_failed": {
        "ru": "Не удалось создать конфиг на сервере: {error}",
        "en": "Failed to create config on the server: {error}",
    },
    "config.device_not_found": {"ru": "Устройство не найдено", "en": "Device not found"},
    "config.limit_reached": {
        "ru": "Достигнут лимит конфигов на «{proto}» этого сервера ({used}/{max}). Владелец может увеличить лимит.",
        "en": 'Reached the config limit for "{proto}" on this server ({used}/{max}). The owner can increase the limit.',
    },
    "config.on_pause": {
        "ru": "Владелец поставил доступ этого устройства к «{server}» на паузу",
        "en": 'The owner has paused the access of this device to "{server}"',
    },
    "config.no_vpn_access": {"ru": "Нет доступа к этому VPN", "en": "No access to this VPN"},
    "config.proto_not_installed": {
        "ru": "Протокол ещё не установлен на этом сервере",
        "en": "The protocol is not installed on this server yet",
    },
    "config.select_device": {"ru": "Выберите устройство", "en": "Select a device"},
    "config.server_archived": {
        "ru": "Сервер в архиве: новые конфиги на нём не выдаются",
        "en": "This server is archived, so no new configs are issued on it",
    },
    "config.server_not_found": {"ru": "Сервер не найден", "en": "Server not found"},
    "config.traffic_limit_reached": {
        "ru": "Достигнут лимит трафика на «{server}» за период ({used} / {limit}). Доступ восстановится после сброса периода.",  # noqa: E501
        "en": 'Reached the traffic limit on "{server}" for this period ({used} / {limit}). Access will be restored after the period resets.',  # noqa: E501
    },
    "config.unknown_vpn_type": {"ru": "Неизвестный тип VPN", "en": "Unknown VPN type"},
    "config.unknown_program": {"ru": "Хаб не знает такого приложения", "en": "The hub does not know this app"},
    "deps.admin_required": {"ru": "Требуются права администратора", "en": "Administrator privileges required"},
    "client.app_file_unavailable": {
        "ru": "Хаб не смог получить файл приложения. Попробуйте позже.",
        "en": "The hub could not get the file of the app. Try again later.",
    },
    "client.app_file_unknown": {"ru": "Такого файла нет", "en": "There is no such file"},
    "client.browser_code_invalid": {
        "ru": "Вход через браузер устарел. Начните его в приложении ещё раз.",
        "en": "This sign-in in the browser has expired. Start it in the app again.",
    },
    "client.challenge_invalid": {
        "ru": "Ссылка из приложения повреждена. Начните вход в приложении ещё раз.",
        "en": "The link from the app is damaged. Start signing in from the app again.",
    },
    "client.code_invalid": {
        "ru": "Код не подошёл: он уже использован или истёк. Создайте новый в панели.",
        "en": "This code does not work: it was already used or has expired. Create a new one in the panel.",
    },
    "client.device_disconnected": {
        "ru": "Устройство отключено от хаба. Подключите его заново.",
        "en": "This device is disconnected from the hub. Connect it again.",
    },
    "client.for_others_admin_only": {
        "ru": "Подключить устройство другому человеку может только администратор",
        "en": "Only an administrator can connect a device for another person",
    },
    "client.other_platform": {
        "ru": "Этот код для другого устройства: «{device}». Создайте код для нового устройства.",
        "en": "This code is for another device, “{device}”. Create a code for a new device.",
    },
    "client.platform_unknown": {"ru": "Неизвестная платформа", "en": "Unknown platform"},
    "client.user_unavailable": {
        "ru": "Этот пользователь не найден или ещё не активен",
        "en": "This user was not found or is not active yet",
    },
    "device.app_managed": {
        "ru": "Этими ключами управляет приложение: удалённый ключ появится снова. Поставьте ключ на паузу или отключите приложение на странице устройства.",  # noqa: E501
        "en": "The app manages these keys, so a deleted key would come back. Pause the key, or disconnect the app on the page of the device.",  # noqa: E501
    },
    "help.closed": {"ru": "Эта просьба о помощи уже закрыта", "en": "This request for help is already closed"},
    "help.empty": {
        "ru": "Напишите ответ или выберите, что предложить",
        "en": "Write an answer or choose what to offer",
    },
    "help.not_found": {"ru": "Такой просьбы о помощи нет", "en": "There is no such request for help"},
    "help.proposal_gone": {
        "ru": "Этого человеку предложить нельзя: доступ уже изменился. Выберите другое.",
        "en": "You cannot offer this any more: the access has changed. Choose something else.",
    },
    "directSites.invalid": {
        "ru": "Не похоже на сайт, адрес или подсеть: {value}",
        "en": "Not a site, an address or a subnet: {value}",
    },
    "outside.not_public": {
        "ru": "У сервера нет публичного адреса: из других сетей его не проверить",
        "en": "The server has no public address: other networks cannot check it",
    },
    "outside.limit": {
        "ru": "Проверки на этот час закончились. Попробуйте через {minutes} мин.",
        "en": "No checks are left for this hour. Try again in {minutes} min.",
    },
    "appLists.absent": {
        "ru": "Такого списка нет",
        "en": "There is no such list",
    },
    "notice.text": {
        "ru": "Напишите текст, не длиннее {max} знаков",
        "en": "Write a text of at most {max} characters",
    },
    "notice.hours": {
        "ru": "Показывать объявление можно от часа до месяца",
        "en": "An announcement can stay from an hour to a month",
    },
    "hubAddress.invalid": {
        "ru": "Это не адрес для хаба: {value}. Нужен домен с https, например https://hub.example.com",
        "en": "This cannot be an address of the hub: {value}. It has to be a domain with https, such as "
        "https://hub.example.com",
    },
    "hubAddress.too_many": {
        "ru": "Запасных адресов может быть не больше {max}",
        "en": "There can be at most {max} spare addresses",
    },
    "hubAddress.no_main": {
        "ru": "Сначала задайте основной адрес: VPNHUB_BASE_URL в настройках установки хаба, с https",
        "en": "Set the main address first: VPNHUB_BASE_URL in the deployment settings of the hub, with https",
    },
    "hubAddress.other": {
        "ru": "По адресу {value} отвечает не этот хаб. Приложения отдали бы туда свои ключи входа, поэтому список "
        "не сохранён",
        "en": "It is not this hub that answers at {value}. The apps would bring their sign-in keys there, so the "
        "list is not saved",
    },
    "directSites.too_many": {
        "ru": "В списке может быть не больше {max} строк",
        "en": "The list can hold at most {max} entries",
    },
    "device.limit_reached": {
        "ru": "Достигнут лимит устройств ({used}/{limit}). Обратитесь к владельцу, чтобы увеличить лимит.",
        "en": "Device limit reached ({used}/{limit}). Contact the owner to increase the limit.",
    },
    "device.name_required": {"ru": "Введите имя", "en": "Enter a name"},
    "device.not_found": {"ru": "Устройство не найдено", "en": "Device not found"},
    "finance.currency_invalid": {
        "ru": "Валюта — 3–8 латинских букв (напр. RUB, USD, EUR)",
        "en": "Currency must be 3–8 Latin letters (e.g. RUB, USD, EUR)",
    },
    "finance.server_archived": {
        "ru": "Сервер в архиве и расход по нему не начисляется. Верните его из архива, чтобы изменить цену",
        "en": "The server is archived and accrues no cost. Restore it to change the price",
    },
    "finance.period_invalid": {"ru": "Период — minute | day | month", "en": "Period must be minute | day | month"},
    "finance.price_not_finite": {"ru": "Цена должна быть конечным числом", "en": "Price must be a finite number"},
    "finance.price_too_large": {"ru": "Слишком большая цена", "en": "Price is too large"},
    "finance.report_period_invalid": {"ru": "Некорректный период отчёта", "en": "Invalid report period"},
    "finance.server_not_found": {"ru": "Сервер не найден", "en": "Server not found"},
    "group.invite_invalid": {
        "ru": "Приглашение недействительно или отозвано",
        "en": "Invite is invalid or has been revoked",
    },
    "group.member_name_required": {"ru": "Введите имя", "en": "Enter a name"},
    "group.member_already_added": {
        "ru": "Этот пользователь уже в группе",
        "en": "This user is already in the group",
    },
    "group.member_not_found": {"ru": "Участник не найден", "en": "Member not found"},
    "group.name_required": {"ru": "Введите название", "en": "Enter a name"},
    "group.not_found": {"ru": "Группа не найдена", "en": "Group not found"},
    "group.user_not_found": {"ru": "Пользователь не найден", "en": "User not found"},
    "hostmetrics.server_not_found": {"ru": "Сервер не найден", "en": "Server not found"},
    "multihop.server_archived": {
        "ru": "Сервер «{server}» в архиве: цепочку через него создать нельзя",
        "en": 'Server "{server}" is archived, so it cannot be part of a chain',
    },
    "multihop.both_servers_must_be_online": {
        "ru": "Оба сервера должны быть онлайн",
        "en": "Both servers must be online",
    },
    "multihop.chain_already_exists": {
        "ru": "У этого сервера уже есть цепочка — удалите её перед созданием новой",
        "en": "This server already has a chain — delete it before creating a new one",
    },
    "multihop.detach_first": {
        "ru": "Сначала снимите цепочку на входном сервере и подтвердите отзыв ключа на выходе.",
        "en": "Remove the chain on the entry server and confirm exit key revocation first.",
    },
    "multihop.entry_unconfirmed": {
        "ru": "Состояние входа неизвестно. Проверьте Xray и повторите снятие цепочки. Ключ выхода сохранён.",
        "en": "Entry state unknown. Check Xray and retry removing the chain. The exit key is retained.",
    },
    "multihop.exit_unconfirmed": {
        "ru": "Вход отключён от цепочки. Ключ выхода может работать. Проверьте Xray и повторите отзыв.",
        "en": "Entry detached. The exit key may still work. Check Xray and retry revocation.",
    },
    "multihop.chain_not_found": {"ru": "Цепочка не найдена", "en": "Chain not found"},
    "multihop.entry_chain_apply_failed": {
        "ru": "Не удалось применить цепочку на входном сервере",
        "en": "Failed to apply the chain on the entry server",
    },
    "multihop.entry_exit_must_differ": {
        "ru": "Входной и выходной серверы должны различаться",
        "en": "Entry and exit servers must be different",
    },
    "multihop.exit_client_create_failed": {
        "ru": "Не удалось завести клиента на выходном сервере",
        "en": "Failed to create client on the exit server",
    },
    "multihop.proto_not_chainable": {
        "ru": "Протокол «{proto}» не подходит для мультихопа — нужен Xray (xray или xray_xhttp)",
        "en": 'Protocol "{proto}" cannot be used for multi-hop — Xray required (xray or xray_xhttp)',
    },
    "multihop.server_not_found": {"ru": "Сервер не найден", "en": "Server not found"},
    "multihop.xray_no_material": {
        "ru": "У сервера «{server}» нет материала Xray — переустановите протокол",
        "en": 'Server "{server}" has no Xray material — reinstall the protocol',
    },
    "multihop.xray_not_running": {
        "ru": "На сервере «{server}» должен быть установлен и запущен Xray",
        "en": 'Xray must be installed and running on server "{server}"',
    },
    "passkey.already_registered": {
        "ru": "Этот ключ доступа уже добавлен",
        "en": "This passkey has already been added",
    },
    "passkey.challenge_expired": {
        "ru": "Запрос устарел, попробуйте ещё раз",
        "en": "The request has expired, please try again",
    },
    "passkey.limit_reached": {
        "ru": "Можно добавить не больше {max} ключей доступа",
        "en": "You can add at most {max} passkeys",
    },
    "passkey.name_required": {"ru": "Введите название ключа", "en": "Enter a passkey name"},
    "passkey.not_found": {"ru": "Ключ доступа не найден", "en": "Passkey not found"},
    "passkey.unavailable": {
        "ru": "Ключи доступа недоступны: панель должна открываться по https-домену из VPNHUB_BASE_URL",
        "en": "Passkeys are unavailable: the panel must be served over the https domain set in VPNHUB_BASE_URL",
    },
    "passkey.unknown_credential": {
        "ru": "Этот ключ доступа не привязан ни к одному аккаунту",
        "en": "This passkey is not linked to any account",
    },
    "passkey.verification_failed": {
        "ru": "Не удалось проверить ключ доступа",
        "en": "Could not verify the passkey",
    },
    "pool.name_required": {"ru": "Введите название", "en": "Enter a name"},
    "pool.not_found": {"ru": "Пул не найден", "en": "Pool not found"},
    "provider.name_required": {"ru": "Введите название провайдера", "en": "Enter the provider name"},
    "provider.not_found": {"ru": "Провайдер не найден", "en": "Provider not found"},
    "security.password_too_short": {
        "ru": "Пароль — минимум {min_len} символов",
        "en": "Password must be at least {min_len} characters",
    },
    "security.password_too_weak": {
        "ru": "Пароль слишком простой: добавьте цифры, заглавные буквы или спецсимволы",
        "en": "Password is too weak: add digits, uppercase letters, or special characters",
    },
    "server.apply_params_failed": {
        "ru": "Не удалось применить параметры на сервере: {error}",
        "en": "Failed to apply parameters on the server: {error}",
    },
    "server.apply_reality_failed": {
        "ru": "Не удалось применить параметры Reality на сервере: {error}",
        "en": "Failed to apply Reality parameters on the server: {error}",
    },
    "server.fix_failed": {"ru": "Не удалось выполнить исправление: {error}", "en": "Failed to apply the fix: {error}"},
    "server.password_rules": {
        "ru": "Пароль: от 12 до 64 знаков, латинские буквы, цифры и знаки без пробелов",
        "en": "The password: 12 to 64 characters, Latin letters, digits and signs without spaces",
    },
    "server.password_same": {
        "ru": "Новый пароль должен отличаться от прежнего",
        "en": "The new password must differ from the old one",
    },
    "server.password_by_key": {
        "ru": "Hub входит на этот сервер по ключу. Смените пароль в терминале",
        "en": "Hub logs in to this server with a key. Change the password in a terminal",
    },
    "server.password_not_expired": {
        "ru": "Сервер больше не просит сменить пароль",
        "en": "The server no longer asks for a new password",
    },
    "server.password_failed": {
        "ru": "Пароль не изменён: {error}",
        "en": "The password was not changed: {error}",
    },
    "server.password_refused": {
        "ru": "Сервер не принял этот пароль: {error}",
        "en": "The server did not accept this password: {error}",
    },
    "server.password_unclear": {
        "ru": "Не удалось понять, принял ли сервер новый пароль. Запишите его и повторите через минуту",
        "en": "It is not clear whether the server took the new password. Write it down and repeat in a minute",
    },
    "server.fix_not_automatic": {
        "ru": "Эту ошибку нельзя исправить автоматически",
        "en": "This error cannot be fixed automatically",
    },
    "server.invalid_host": {"ru": "Некорректный IP или хост сервера", "en": "Invalid server IP or hostname"},
    "server.location_required": {"ru": "Локация обязательна", "en": "Location is required"},
    "server.must_be_online": {"ru": "Сервер должен быть онлайн", "en": "Server must be online"},
    "server.protocol_busy": {
        "ru": "Протокол сейчас устанавливается или пересобирается. Повторите после завершения",
        "en": "The protocol is being installed or rebuilt. Try again when it finishes",
    },
    "server.new_ip_required": {"ru": "Укажите IP нового сервера", "en": "Specify the IP of the new server"},
    "server.no_current_obfuscation_params": {
        "ru": "Нет текущих параметров обфускации",
        "en": "No current obfuscation parameters",
    },
    "server.archive_in_chain": {
        "ru": "Сервер участвует в мультихоп-цепочке. Сначала удалите цепочку, затем отправьте сервер в архив",
        "en": "The server is part of a multi-hop chain. Remove the chain first, then archive the server",
    },
    "diagnostics.invalid": {
        "ru": "Проверьте формат отчёта, сервер, время и уникальность запуска.",
        "en": "Check the report format, server, timestamp and unique run ID.",
    },
    "diagnostics.unconfirmed": {
        "ru": "Утилита не получила разрешение от панели. Такой отчёт только для просмотра и не импортируется.",
        "en": "The tool never got a permission answer from the Hub. This report is view-only and cannot be imported.",
    },
    "server.protected": {
        "ru": "Сервер защищён. Ключи на VPS могут работать. Для отзыва обратитесь к владельцу.",
        "en": "Server protected. Keys may still work on the VPS. Ask the owner to revoke them.",
    },
    "server.policy_changed": {
        "ru": "Обновите карточку и подтвердите изменение защиты ещё раз.",
        "en": "Refresh the server and confirm the protection change again.",
    },
    "server.address_same": {
        "ru": "Это и есть нынешний адрес сервера. Введите новый",
        "en": "This is the address the server has now. Enter the new one",
    },
    "server.address_taken": {
        "ru": "По этому адресу у вас уже записан другой сервер: «{server}»",
        "en": "You already have another server at this address: “{server}”",
    },
    "server.address_silent": {
        "ru": "По новому адресу никто не отвечает. Адрес сервера не изменён",
        "en": "Nobody answers at the new address. The address of the server was not changed",
    },
    "server.address_other_server": {
        "ru": "По новому адресу отвечает другой компьютер, не ваш сервер. Адрес не изменён",
        "en": "Another computer answers at the new address, not your server. The address was not changed",
    },
    "server.address_confirm_key": {
        "ru": "Проверьте новый адрес ещё раз и подтвердите, что это ваш сервер",
        "en": "Check the new address again and confirm that it is your server",
    },
    "server.archived": {
        "ru": "Сервер в архиве. Верните его из архива, чтобы выполнить эту операцию",
        "en": "The server is archived. Restore it to run this operation",
    },
    "server.backup_invalid": {
        "ru": "Резервом можно выбрать только другой ваш сервер не из архива",
        "en": "Choose another of your servers that is not archived as the backup",
    },
    "server.no_error_to_fix": {"ru": "Нет ошибки для исправления", "en": "There is no error to fix"},
    "server.no_protocols_selected": {
        "ru": "Не выбрано ни одного протокола для установки",
        "en": "No protocols selected for installation",
    },
    "server.not_found": {"ru": "Сервер не найден", "en": "Server not found"},
    "server.obfuscation_amneziawg_only": {
        "ru": "Параметры обфускации доступны только для AmneziaWG",
        "en": "Obfuscation parameters are only available for AmneziaWG",
    },
    "server.operation_failed": {
        "ru": "Не удалось выполнить операцию на сервере: {error}",
        "en": "Failed to perform the operation on the server: {error}",
    },
    "server.port_held_by_telegram": {
        "ru": "Порт {port} занят прокси для Telegram. Переставьте прокси на другой порт и повторите",
        "en": "Port {port} is taken by the proxy for Telegram. Move the proxy to another port and try again",
    },
    "server.preset_or_values_required": {"ru": "Укажите preset или values", "en": "Specify preset or values"},
    "server.protocol_not_installed": {"ru": "Протокол не установлен", "en": "Protocol is not installed"},
    "server.protocol_not_installed_on_server": {
        "ru": "Протокол не установлен на сервере",
        "en": "Protocol is not installed on the server",
    },
    "server.protocol_not_installed_or_stopped": {
        "ru": "Протокол не установлен или остановлен",
        "en": "Protocol is not installed or is stopped",
    },
    "server.provider_metadata_invalid_json": {
        "ru": "Метаданные провайдера должны быть валидным JSON",
        "en": "Provider metadata must be valid JSON",
    },
    "server.provider_metadata_not_object": {
        "ru": "Метаданные провайдера должны быть JSON-объектом",
        "en": "Provider metadata must be a JSON object",
    },
    "server.provider_metadata_too_large": {
        "ru": "Метаданные провайдера слишком большие",
        "en": "Provider metadata is too large",
    },
    "server.reality_xray_only": {
        "ru": "Параметры Reality доступны только для Xray",
        "en": "Reality parameters are only available for Xray",
    },
    "server.required_fields_missing": {
        "ru": "Название, IP и локация обязательны",
        "en": "Name, IP and location are required",
    },
    "server.unknown_operation": {"ru": "Неизвестная операция", "en": "Unknown operation"},
    "server.unknown_protocol": {"ru": "Неизвестный протокол", "en": "Unknown protocol"},
    "server.unknown_vpn_type": {"ru": "Неизвестный тип VPN", "en": "Unknown VPN type"},
    "server.system_unreadable": {
        "ru": "Не удалось прочитать данные о системе сервера",
        "en": "Could not read the system of the server",
    },
    "server.system_updating": {
        "ru": "Система сервера обновляется. Подождите, пока он перезапустится",
        "en": "The system of the server is being updated. Wait until it has restarted",
    },
    "server.update_by_hand": {
        "ru": "Этот сервер панель сама не перезапускает: обновите его вручную",
        "en": "The panel does not restart this server by itself: update it by hand",
    },
    "server.update_confirm_required": {
        "ru": "Подтвердите обновление и перезапуск сервера",
        "en": "Confirm the update and restart of the server",
    },
    "server.update_not_available": {
        "ru": "Обновление недоступно: компонент уже актуальной версии",
        "en": "Update not available: the component is already up to date",
    },
    "serverAccess.config_not_found": {"ru": "Конфиг не найден", "en": "Config not found"},
    "serverAccess.name_required": {"ru": "Введите имя конфига", "en": "Enter a config name"},
    "serverAccess.pause_not_supported": {
        "ru": "Этот конфиг нельзя приостановить",
        "en": "This config cannot be paused",
    },
    "serverAccess.server_not_found": {"ru": "Сервер не найден", "en": "Server not found"},
    "serverAccess.server_offline": {
        "ru": "Сервер офлайн — внешних клиентов не прочитать",
        "en": "Server is offline — cannot read external clients",
    },
    "serverAccess.revoke_unconfirmed": {
        "ru": "Отзыв на сервере не подтверждён. Ключ может работать. Проверьте конфигурацию сервера.",
        "en": "Remote revocation unconfirmed. The key may still work. Check the server configuration.",
    },
    "serverAccess.server_unreachable": {
        "ru": "Смена состояния не подтверждена. Проверьте сервер и журнал операций.",
        "en": "State change unconfirmed. Check the server and operation log.",
    },
    "serverAccess.ssh_connect_failed": {
        "ru": "Не удалось подключиться к серверу: {error}",
        "en": "Failed to connect to the server: {error}",
    },
    "serverAccess.external_revoke_not_supported": {
        "ru": "Отозвать ключ вне панели можно только у установленного AmneziaWG",
        "en": "Only keys of an installed AmneziaWG can be revoked outside the panel",
    },
    "serverAccess.external_is_ours": {
        "ru": "Этот ключ выдан через панель. Отзовите его в списке конфигов",
        "en": "This key was issued by the panel. Revoke it in the config list",
    },
    "serverAccess.external_not_found": {
        "ru": "Этого ключа уже нет на сервере",
        "en": "This key is no longer on the server",
    },
    "telegram.busy": {
        "ru": "Прокси для Telegram сейчас устанавливается. Подождите, пока установка закончится",
        "en": "The proxy for Telegram is being installed. Wait until it is done",
    },
    "telegram.confirm_required": {
        "ru": "Подтвердите, что понимаете риск для адреса сервера",
        "en": "Confirm that you understand the risk for the address of the server",
    },
    "telegram.no_link": {"ru": "У этого человека нет ссылки", "en": "This person has no link"},
    "telegram.not_installed": {
        "ru": "На сервере нет прокси для Telegram",
        "en": "There is no proxy for Telegram on the server",
    },
    "telegram.not_ready": {
        "ru": "Прокси для Telegram сейчас не работает. Попробуйте позже",
        "en": "The proxy for Telegram does not work right now. Try again later",
    },
    "telegram.port_invalid": {"ru": "Порт: число от 1 до 65535", "en": "Port: a number from 1 to 65535"},
    "telegram.port_taken": {
        "ru": "Порт {port} уже занят: {name}. Выберите другой",
        "en": "Port {port} is already taken: {name}. Choose another one",
    },
    "telegram.remove_failed": {
        "ru": "Сервер не подтвердил удаление, прокси мог остаться. Проверьте связь с сервером и повторите",
        "en": "The server did not confirm the removal, the proxy may still be there. Check the connection and repeat",
    },
    "telegram.site_invalid": {
        "ru": "Сайт: только имя, например www.bing.com",
        "en": "Site: only its name, for example www.bing.com",
    },
    "traffic.server_not_found": {"ru": "Сервер не найден", "en": "Server not found"},
    # AUTO-KEYS-END
    # подписи в обычных ответах (см. say)
    "say.just_now": {"ru": "только что", "en": "just now"},
    "say.minutes_ago": {"ru": "{n} мин назад", "en": "{n} min ago"},
    "say.hours_ago": {"ru": "{n} ч назад", "en": "{n} hr ago"},
    "say.day_ago": {"ru": "1 дн назад", "en": "1 day ago"},
    "say.days_ago": {"ru": "{n} дн назад", "en": "{n} days ago"},
    "say.ms": {"ru": "{n} мс", "en": "{n} ms"},
    "say.minutes": {"ru": "{n} мин", "en": "{n} min"},
    "say.hours_minutes": {"ru": "{h} ч {m} мин", "en": "{h} hr {m} min"},
    "say.days_hours": {"ru": "{d} дн {h} ч", "en": "{d} d {h} hr"},
    "say.unknown_device": {"ru": "Неизвестное устройство", "en": "Unknown device"},
    "say.via_pool": {"ru": "пул {names}", "en": "pool {names}"},
    "say.via_direct": {"ru": "напрямую", "en": "directly"},
    "say.dir_backups": {"ru": "Резервные копии", "en": "Backups"},
    "say.dir_data": {"ru": "Данные (провайдеры и пр.)", "en": "Data (providers and so on)"},
    "say.dir_static": {"ru": "Статика фронтенда", "en": "Files of the panel"},
    "say.you": {"ru": "{name} (вы)", "en": "{name} (you)"},
    "say.backup_auto": {"ru": "авто", "en": "automatic"},
    "say.backup_manual": {"ru": "ручной", "en": "manual"},
    "say.size_b": {"ru": "{n} Б", "en": "{n} B"},
    "say.size_kb": {"ru": "{n} КБ", "en": "{n} KB"},
    "say.size_mb": {"ru": "{n} МБ", "en": "{n} MB"},
    "say.size_gb": {"ru": "{n} ГБ", "en": "{n} GB"},
    "say.size_tb": {"ru": "{n} ТБ", "en": "{n} TB"},
    "say.format_amnezia": {"ru": "для приложения AmneziaVPN", "en": "for the AmneziaVPN app"},
    "say.format_wireguard": {
        "ru": "нативный .conf — WG-приложение или роутер",
        "en": "native .conf: a WG app or a router",
    },
    "say.format_openvpn": {
        "ru": "файл .ovpn — OpenVPN Connect / роутер",
        "en": ".ovpn file: OpenVPN Connect / router",
    },
    "say.format_outline": {"ru": "ключ ss:// — приложение Outline", "en": "ss:// key: the Outline app"},
    "say.format_hysteria2": {
        "ru": "ссылка hysteria2:// — Hiddify / Karing / sing-box",
        "en": "hysteria2:// link: Hiddify / Karing / sing-box",
    },
    "say.app_light": {"ru": "облегчённый, только WireGuard", "en": "a light one, WireGuard only"},
    "say.app_other": {"ru": "альтернативный клиент", "en": "another client"},
    "say.app_firmware": {"ru": "настройка через прошивку", "en": "set up in the firmware"},
    "say.app_amnezia_keys": {"ru": "открывает ключи Amnezia", "en": "opens Amnezia keys"},
    "say.app_not_in_russia": {
        "ru": "в российском App Store его нет",
        "en": "not in the Russian App Store",
    },
    "say.format_bundle": {"ru": "все протоколы в одном сервере", "en": "all protocols in one server"},
    "say.deploy_docker": {"ru": "Docker / контейнер", "en": "Docker / container"},
    "say.deploy_host": {"ru": "Хост-процесс (без контейнера)", "en": "Host process (no container)"},
}


def _interpolate(text: str, params: dict[str, object]) -> str:
    """Подставляет `{name}` из params; неизвестные плейсхолдеры оставляет как есть."""
    if not params:
        return text
    return re.sub(r"\{(\w+)\}", lambda m: str(params[m.group(1)]) if m.group(1) in params else m.group(0), text)


def translate(key: str, lang: Lang = DEFAULT_LANG, /, **params: object) -> str:
    """Возвращает локализованный текст ключа. Фолбэк: язык по умолчанию → сам ключ."""
    entry = MESSAGES.get(key)
    if entry is None:
        # ключа нет в словаре — это баг, но ответ не должен падать: возвращаем ключ.
        return key
    text = entry.get(lang) or entry.get(DEFAULT_LANG) or key
    return _interpolate(text, params)


# Язык текущего запроса: ставит middleware в api/entrypoint.py, вне запроса язык по умолчанию.
request_lang: ContextVar[Lang] = ContextVar("request_lang", default=DEFAULT_LANG)


def say(key: str, /, **params: object) -> str:
    """Текст ключа на языке текущего запроса. Только для ответов: в БД такой текст не сохранять."""
    return translate(key, request_lang.get(), **params)


def resolve_lang(accept_language: str | None, pref: str | None = None) -> Lang:
    """Определяет язык ответа: явное предпочтение → заголовок Accept-Language → дефолт.

    Фронт кладёт выбранный язык в `Accept-Language` (просто "ru" или "en"); тут
    хватает разбора первого тега. `pref` — задел под будущее per-user хранение.
    """
    if pref in LANGS:
        return pref  # type: ignore[return-value]  # сужено проверкой членства выше
    if accept_language:
        head = accept_language.split(",", 1)[0].strip().lower()
        for lang in LANGS:
            if head.startswith(lang):
                return lang
    return DEFAULT_LANG
