"""Курируемый двуязычный changelog — единственный источник заметок релизов.

Раньше ноты тянулись из GitHub Releases (авто-генерация release-please из коммитов,
только англ.). Теперь пишем их вручную и двуязычно: панель отдаёт `notes` на языке
запроса (см. services/admin.check_updates/system), а человекочитаемый CHANGELOG.md для
GitHub генерится ОТСЮДА скриптом `scripts/gen_changelog.py` (`make changelog`).

release-please по-прежнему бампит версию и ставит тег — но заметки ведём здесь.

Новый релиз: добавьте запись СВЕРХУ (первая = самая свежая), с `ru` и `en` в каждом
пункте, затем `make changelog`. Версию в записи держите равной версии релиза.
"""

from __future__ import annotations

from typing import TypedDict

from vpnhub.core.i18n import DEFAULT_LANG, Lang


class Release(TypedDict):
    v: str
    date: str  # YYYY-MM-DD
    notes: list[dict[str, str]]  # каждый пункт: {"ru": …, "en": …}


# Самая свежая версия — первая. Пункты: пользовательские формулировки (не commit-стиль).
RELEASES: list[Release] = [
    {
        "v": "0.38.0",
        "date": "2027-01-01",
        "notes": [
            {
                "ru": "Получать VPN стало проще: выбираете устройство, потом приложение, а хаб даёт ровно то, что этому приложению нужно. Для VPN Hub это код, для INCY и Clash одна ссылка на все серверы, для AmneziaVPN сервер и ключ сразу со всеми протоколами",  # noqa: E501
                "en": "Getting the VPN is simpler: you choose a device, then an app, and the hub gives exactly what this app needs. For VPN Hub it is a code, for INCY and Clash one link for all servers, for AmneziaVPN a server and a key with all its protocols at once",  # noqa: E501
            },
            {
                "ru": "На одном устройстве может быть несколько приложений, например INCY и AmneziaVPN. У каждого свои ключи, поэтому они не мешают друг другу, и отключить можно любое отдельно. В лимите по-прежнему считаются устройства",  # noqa: E501
                "en": "One device can have several apps, such as INCY and AmneziaVPN. Each has keys of its own, so they do not get in each other's way, and you can disconnect any of them alone. The limit still counts devices",  # noqa: E501
            },
            {
                "ru": "Потерялась ссылка? Новую можно взять на странице устройства, удалять его больше не нужно. Ключи и ссылки, взятые раньше, продолжают работать",  # noqa: E501
                "en": "Lost the link? Get a new one on the page of the device, there is no need to delete it any more. Keys and links taken earlier go on working",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.37.0",
        "date": "2027-01-01",
        "notes": [
            {
                "ru": "Исправлено: SSH-ключ, вставленный в форму сервера, терял переносы строк, и хаб не мог с ним войти. Поле стало большим и принимает ключ целиком, а ключи, которые уже сохранились испорченными, снова работают: вводить их заново не нужно",  # noqa: E501
                "en": "Fixed: an SSH key pasted into the form of a server lost its line breaks, and the hub could not come in with it. The field is bigger now and takes the whole key, and the keys that were saved damaged work again: there is no need to enter them once more",  # noqa: E501
            },
            {
                "ru": "Если ключ не подходит, хаб говорит почему и что сделать: вставлен открытый ключ вместо закрытого, ключ закрыт паролем или сохранён в виде PuTTY",  # noqa: E501
                "en": "When a key does not suit, the hub says why and what to do: it is the public key and not the private one, the key has a password, or it is in the form of PuTTY",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.36.0",
        "date": "2026-12-31",
        "notes": [
            {
                "ru": "Приложение на компьютере администратора может раз в день сохранять у себя копию хаба, последние 14. Кто это делает, видно в «Системе», в блоке резервных копий: там же это можно запретить. Нужно приложение 0.29 или новее",  # noqa: E501
                "en": 'The app on the computer of an administrator can keep a copy of the hub, one a day, the last 14. "System", the block of backups, shows who does it, and you can forbid it there. It needs the app 0.29 or newer',  # noqa: E501
            },
            {
                "ru": "Хаб можно перенести с сервера на свой компьютер и обратно вместе с людьми, серверами и ключами. Ключи у людей продолжают работать, а оставленный хаб отдыхает: он всё показывает, но ничего не меняет. Компьютер потерялся? Кнопка в панели снова включит хаб на сервере",  # noqa: E501
                "en": "The hub can move from a server to your computer and back, with its people, servers and keys. The keys that people have go on working, and the hub that was left rests: it shows everything and changes nothing. The computer is lost? A button in the panel turns the hub on the server on again",  # noqa: E501
            },
            {
                "ru": "Копия, сделанная прошлой версией хаба, теперь восстанавливается",
                "en": "A copy made by an earlier version of the hub can be restored now",
            },
            {
                "ru": "Исправлено: после восстановления копии с другим мастер-ключом хаб не мог войти на серверы",
                "en": "Fixed: after restoring a copy with another master key the hub could not come in to the servers",
            },
        ],
    },
    {
        "v": "0.35.0",
        "date": "2026-12-31",
        "notes": [
            {
                "ru": "«Одна ссылка на все серверы» подходит и для INCY. Хаб сам узнаёт эту программу и отдаёт ей серверы в понятном ей виде вместе с сайтами, которым разрешено идти мимо VPN. Ссылка прежняя, создавать новую не нужно",  # noqa: E501
                "en": '"One link for all servers" works in INCY too. The hub recognises the program and gives it the servers in a form it understands, together with the sites that are allowed past the VPN. The link is the same, there is no need to make a new one',  # noqa: E501
            },
            {
                "ru": "В окне со ссылкой две кнопки: «Открыть в Clash» и «Открыть в INCY». В INCY город выбираете сами: на другой сервер она не переходит",  # noqa: E501
                "en": 'The window with the link has two buttons: "Open in Clash" and "Open in INCY". In INCY you choose the city yourself: it does not move to another server',  # noqa: E501
            },
            {
                "ru": "Панель открывается по https и без домена, с настоящим сертификатом: скрипт установки с флагом --ip auto даёт адрес вида https://203.0.113.7:8443. А приложение 0.27 и новее поставит хаб на ваш сервер само",  # noqa: E501
                "en": "The panel opens over https without a domain too, with a real certificate: the install script with the flag --ip auto gives an address like https://203.0.113.7:8443. And the app 0.27 or newer puts a hub on your server by itself",  # noqa: E501
            },
            {
                "ru": "Хаб умеет работать и на обычном компьютере с Windows, macOS или Linux: без Docker и без панели в интернете. Запускает его приложение 0.28 или новее",  # noqa: E501
                "en": "The hub can work on an ordinary computer with Windows, macOS or Linux: without Docker and without a panel on the internet. The app 0.28 or newer runs it",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.34.0",
        "date": "2026-12-30",
        "notes": [
            {
                "ru": "Кнопка «Проверить из России и Европы» на странице сервера, вкладка «Основное». Она подскажет, лежит ли сервер, закрыт ли он в России или не достаёт до него только хаб. Адрес и порт сервера при этом уходят открытому сервису Globalping. Автоматическую проверку включает администратор в «Системе», с самого начала она выключена",  # noqa: E501
                "en": 'The button "Check from Russia and Europe" on the page of a server, the "Overview" tab. It tells whether the server is down, closed in Russia, or only out of reach of the hub. The address and the port of the server go to the public service Globalping. The administrator can turn on automatic checks in "System", they are off by default',  # noqa: E501
            },
            {
                "ru": "Запасные адреса хаба. Если основной перестал открываться, приложения сами перейдут на запасной, и входить заново не нужно. Так же хаб переезжает на новый домен. «Система» → «Адреса хаба», нужно приложение 0.26.0 или новее",  # noqa: E501
                "en": 'Spare addresses of the hub. When the main one stops opening, the apps move to a spare one by themselves, without signing in again. A hub moves to a new domain the same way. "System" → "Addresses of the hub", needs the app 0.26.0 or newer',  # noqa: E501
            },
            {
                "ru": "Объявление для всех: «Система» → «Написать всем». Текст появится в приложениях и в «Моём VPN» и сам исчезнет в выбранный срок",  # noqa: E501
                "en": 'An announcement for everybody: "System" → "Write to everybody". The text appears in the apps and in "My VPN" and goes away by itself at the time you choose',  # noqa: E501
            },
            {
                "ru": "Hysteria2 обновляется кнопкой без потери ключей и получает запасные порты: если провайдер режет один порт, программа переходит на другой",  # noqa: E501
                "en": "Hysteria2 is updated by a button without losing keys and gets spare ports: when a provider cuts one port, the program moves to another",  # noqa: E501
            },
            {
                "ru": "Приложение для Linux: пакеты для ARM64, Fedora и openSUSE",
                "en": "The app for Linux: packages for ARM64, Fedora and openSUSE",
            },
            {
                "ru": "Одна ссылка на все серверы показывает в других приложениях расход трафика и адрес панели. Для iPhone советуем приложения, которые есть в российском App Store",  # noqa: E501
                "en": "The one link for all servers shows the traffic and the address of the panel in other apps. For iPhone we suggest apps that the Russian App Store has",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.33.0",
        "date": "2026-12-29",
        "notes": [
            {
                "ru": "Один выбор на всех устройствах: какие сервисы идут через VPN, а какие напрямую. Выбрали в приложении на ноутбуке, и на телефоне будет так же. Нужно приложение 0.23.0 или новее",  # noqa: E501
                "en": "One choice on all devices: which services go through the VPN and which go direct. Choose it in the app on a laptop, and the phone does the same. It needs the app 0.23.0 or newer",  # noqa: E501
            },
            {
                "ru": "Хаб хранит только сам выбор, в зашифрованном виде, и в панели его не показывает. Сколько и что человек скачал, хаб не узнаёт. Общий выбор можно выключить в приложении, тогда хаб его забудет",  # noqa: E501
                "en": "The hub keeps only the choice itself, encrypted, and the panel does not show it. The hub does not learn what a person loads or how much. The common choice can be switched off in the app, and then the hub forgets it",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.32.1",
        "date": "2026-12-28",
        "notes": [
            {
                "ru": "Если связь с сервером рвётся посреди команды, панель больше не принимает кусок ответа за полный. Это важно для серверов, до которых она достаёт через раз",  # noqa: E501
                "en": "When the connection to a server breaks in the middle of a command, the panel no longer takes a part of the answer for the whole. This matters for servers that it reaches only now and then",  # noqa: E501
            },
            {
                "ru": "Файл .conf для AmneziaWG подходит программе awg-quick. Раньше она отвергала его из-за пустых строк: скачайте файл ещё раз",  # noqa: E501
                "en": "The .conf file for AmneziaWG suits the awg-quick program. It used to refuse the file because of empty lines: download it again",  # noqa: E501
            },
            {
                "ru": "Если протокол на сервере остановлен, панель так и пишет и подсказывает, что делать",
                "en": "If a protocol is stopped on the server, the panel says so and tells what to do",
            },
        ],
    },
    {
        "v": "0.32.0",
        "date": "2026-12-28",
        "notes": [
            {
                "ru": "Одноразовый пароль нового сервера меняется кнопкой «Задать новый пароль» прямо в панели. Она придумает стойкий пароль, задаст его на сервере и запомнит",  # noqa: E501
                "en": "The one-time password of a new server is changed by the button Set a new password right in the panel. It makes up a strong password, sets it on the server and remembers it",  # noqa: E501
            },
            {
                "ru": "Новый сервер, на котором ещё ничего не установлено, больше не считается неисправным: его система и нагрузка видны сразу",  # noqa: E501
                "en": "A new server with nothing installed yet is no longer shown as failed: its system and load are visible at once",  # noqa: E501
            },
            {
                "ru": "Пароли, которые панель придумывает для людей, стали более стойкими",
                "en": "The passwords that the panel makes up for people are stronger",
            },
        ],
    },
    {
        "v": "0.31.1",
        "date": "2026-12-28",
        "notes": [
            {
                "ru": "Если провайдер требует сменить одноразовый пароль, панель так и говорит и показывает шаги. Раньше она писала, что для сервера нет образа AmneziaWG",  # noqa: E501
                "en": "If the provider wants the one-time password changed, the panel says so and shows the steps. It used to say that there is no AmneziaWG image for the server",  # noqa: E501
            },
            {
                "ru": "Ссылки на AmneziaWG, инструкцию для OpenWrt и Clash Mi снова открывают нужные страницы, а из английской панели ведут на английские",  # noqa: E501
                "en": "The links to AmneziaWG, the OpenWrt guide and Clash Mi open the right pages again, and the English panel leads to the English ones",  # noqa: E501
            },
            {
                "ru": "Обновление панели кнопкой в Docker Compose снова работает на новых установках: программа Watchtower переехала на другой адрес",  # noqa: E501
                "en": "Updating the panel by the button in Docker Compose works again on new installations: the Watchtower program has moved to another address",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.31.0",
        "date": "2026-12-27",
        "notes": [
            {
                "ru": "На странице сервера видно, что помогло пройти блокировку: какой протокол, с какими настройками, в какой сети и у скольких устройств",  # noqa: E501
                "en": "The page of a server shows what helped to get past a block: which protocol, with which settings, in which network and on how many devices",  # noqa: E501
            },
            {
                "ru": "Скрипты установки, обновления и удаления говорят на языке системы, по-русски или по-английски. Выбрать язык самому: --lang ru или --lang en",  # noqa: E501
                "en": "The scripts that install, update and remove the hub speak the language of the system, Russian or English. To choose it yourself: --lang ru or --lang en",  # noqa: E501
            },
            {
                "ru": "Подсказка о правах в Kubernetes и группа «Авто» в ссылке-подписке переведены на английский",
                "en": "The hint about rights in Kubernetes and the Automatic group of a subscription link are in English too",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.30.0",
        "date": "2026-12-27",
        "notes": [
            {
                "ru": "Сервер, до которого хаб достаёт через раз, так и подписан: «Отвечает через раз». На его странице видно, сколько проверок прошло без потерь и что делать",  # noqa: E501
                "en": "A server that the hub reaches only now and then says so: Answers now and then. Its page shows how many checks passed without losses and what to do",  # noqa: E501
            },
            {
                "ru": "Такой сервер больше не прыгает между «доступен» и «не отвечает», и участники не видят его выключенным зря",  # noqa: E501
                "en": "Such a server no longer jumps between available and unavailable, and members do not see it as dead for nothing",  # noqa: E501
            },
            {
                "ru": "Тема, язык и валюта «Финансов» хранятся в аккаунте: выбрали на одном устройстве, и так же на остальных",  # noqa: E501
                "en": "The theme, the language and the currency of Finance are kept in the account: choose them on one device and the others follow",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.29.0",
        "date": "2026-12-27",
        "notes": [
            {
                "ru": "Режим участника: в меню снова всё нужное. «Мой VPN», «Серверы» с кнопкой «Получить ключ», «Приложения» для каждой системы и «Помощь» с ответами по шагам",  # noqa: E501
                "en": "Member mode: everything you need is back in the menu. My VPN, Servers with a Get a key button, Apps for each system, and Help with step-by-step answers",  # noqa: E501
            },
            {
                "ru": "Кнопка «Telegram без VPN» переехала с «Моего VPN» в «Приложения»",
                "en": "The Telegram without the VPN button has moved from My VPN to Apps",
            },
            {
                "ru": "Профиль стал короче: главное сразу на виду, входы и ключи доступа раскрываются по нажатию",
                "en": "The profile is shorter: the main things are in sight, sign-ins and passkeys open with a click",
            },
            {
                "ru": "Переключатель режима в меню теперь настройка аккаунта: включили один раз, и он есть на всех ваших устройствах",  # noqa: E501
                "en": "The mode switch in the menu is now a setting of the account: turn it on once and it is there on all your devices",  # noqa: E501
            },
            {
                "ru": "Сервер, до которого связь доходит через раз, реже считается выключенным: хаб пробует соединиться несколько раз",  # noqa: E501
                "en": "A server that answers only now and then is less often taken for a dead one: the hub tries to connect several times",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.28.0",
        "date": "2026-12-26",
        "notes": [
            {
                "ru": "«Мой VPN» показывает, через какой ваш сервер открыта эта страница: сразу видно, что VPN на этом устройстве работает",  # noqa: E501
                "en": "Your own page tells which of your servers it is open through, so you see at once that the VPN on this device works",  # noqa: E501
            },
            {
                "ru": "Панель можно поставить на экран «Домой» телефона: она открывается как приложение, без адресной строки. Как это сделать: на странице «Мой VPN и устройства» документации",  # noqa: E501
                "en": "You can put the panel on the Home Screen of a phone: it opens like an app, without the address bar. The My VPN and devices page of the documentation tells how",  # noqa: E501
            },
            {
                "ru": "Настройки, с которыми одно устройство пробилось через блокировку, хаб подсказывает остальным своим устройствам: они пробуют их первыми. Нужно приложение 0.20.0",  # noqa: E501
                "en": "When some settings get one device through a block, the hub tells its other devices, and they try those settings first. It needs the app 0.20.0",  # noqa: E501
            },
            {
                "ru": "На английском теперь вся панель: ошибки серверов, подсказки, события, размеры и числа",
                "en": "The whole panel is in English now: errors of the servers, hints, events, sizes and numbers",
            },
            {
                "ru": "Документация есть на русском и английском, язык выбирается кнопкой в шапке сайта",
                "en": "The documentation is in Russian and English, a button at the top of the site switches the language",  # noqa: E501
            },
            {
                "ru": "Приложение 0.19.0: спокойный главный экран, виджет для рабочего стола Mac и подбор настроек там, где обычные не проходят. Приложение 0.20.0: замечает другие VPN на устройстве и предлагает, что с ними сделать",  # noqa: E501
                "en": "App 0.19.0: a calmer main screen, a widget for the Mac desktop, and other settings tried where the usual ones do not get through. App 0.20.0: it notices other VPNs on the device and offers what to do about them",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.27.0",
        "date": "2026-12-26",
        "notes": [
            {
                "ru": "Приложение VPN Hub есть и для телевизоров на Android TV. Телевизор покажет код, а войти можно с телефона: сканируете код, сверяете число и разрешаете. Нужно приложение 0.18.0, как поставить: на странице «Приложение»",  # noqa: E501
                "en": "The VPN Hub app now runs on Android TV. The television shows a code and you sign in with your phone: scan it, compare the number and allow it. It needs the app 0.18.0, the App page tells how to install it",  # noqa: E501
            },
            {
                "ru": "Хаб сам ставит на сервер прокси для Telegram: с ним Telegram открывается без VPN. Карточка «Прокси для Telegram» внизу вкладки «Протоколы» у сервера, а у человека кнопка на странице «Мой VPN». Ссылка у каждого своя и перестаёт работать вместе с доступом. Звонки через прокси не идут",  # noqa: E501
                "en": "The hub can put a proxy for Telegram on a server, so Telegram opens without the VPN. The card is at the bottom of the Protocols tab of a server, and people get a button on their own page. Everybody has their own link, and it stops together with the access. Calls do not go through the proxy",  # noqa: E501
            },
            {
                "ru": "Для AmneziaVPN и других программ хаб выдаёт конфиги Xray с видом браузера Firefox: вид Chrome некоторые провайдеры не пропускают. Если Xray у вас там не подключался, получите конфиг заново: выданные раньше сами не изменятся",  # noqa: E501
                "en": "Xray configs for AmneziaVPN and other apps now look like the Firefox browser: some providers do not let the look of Chrome through. If Xray did not connect there, get the config again: the ones given out before do not change by themselves",  # noqa: E501
            },
            {
                "ru": "На странице «Приложение» есть команда, которая ставит приложение на Windows без предупреждения о неизвестной программе",  # noqa: E501
                "en": "The App page has a command that installs the app on Windows without the warning about an unknown program",  # noqa: E501
            },
            {
                "ru": "Приложение 0.18.0: протокол текущего сервера выбирается прямо на главном экране, а для каждого сервера можно задать порядок протоколов и выключить лишние",  # noqa: E501
                "en": "App 0.18.0: choose the protocol of the current server right on the main screen, set the order of protocols for each server and turn off the ones you do not need",  # noqa: E501
            },
            {
                "ru": "Остановленный контейнер больше не мешает включать точную статистику у остальных протоколов того же сервера",  # noqa: E501
                "en": "A stopped container no longer keeps the other protocols of its server without exact statistics",
            },
        ],
    },
    {
        "v": "0.26.0",
        "date": "2026-12-25",
        "notes": [
            {
                "ru": "На «Обзоре» видно, кто просит помощи: с какого устройства, что человек написал и в чём, похоже, дело. Рядом кнопка туда, где это исправить. Просьбу отправляют кнопкой «Помогите мне» в приложении 0.17.0 и новее",  # noqa: E501
                "en": 'The Overview shows who asks for help: from which device, what they wrote and what the reason seems to be, with a button to where it is repaired. People send it with "Help me" in the app 0.17.0 and newer',  # noqa: E501
            },
            {
                "ru": "Ответить можно прямо из панели, и ответ появится в приложении. К нему можно добавить кнопку: взять другой город, подключаться иначе, обновить приложение. Пока человек её не нажмёт, ничего не изменится",  # noqa: E501
                "en": "You can answer right in the panel, and the answer appears in the app. You may add a button to it: another city, another way of connecting, an update. Nothing changes until the person presses it",  # noqa: E501
            },
            {
                "ru": "Просьбу видят владельцы групп этого человека, и только о своих серверах. В ней нет сайтов, адресов и ключей, а через 30 дней после закрытия хаб её удаляет",  # noqa: E501
                "en": "A request is seen by the owners of the groups of that person, with their own servers only. It has no sites, addresses or keys, and the hub deletes it 30 days after it is closed",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.25.0",
        "date": "2026-12-25",
        "notes": [
            {
                "ru": "«Обзор» и страница сервера говорят, что сервер, похоже, заблокирован: хаб его видит, а устройства семьи нет. Видно, с какого времени, у скольких устройств и только ли на мобильном интернете. Об этом сообщают приложения версии 0.16.0 и новее",  # noqa: E501
                "en": "The Overview and the page of a server say that it seems blocked: the hub sees it, the devices of the family do not. They show since when, for how many devices and whether only on mobile internet. Apps 0.16.0 and newer report it",  # noqa: E501
            },
            {
                "ru": "Приложение сообщает только о серверах этого хаба: какой, каким способом и как быстро отвечает, как давно и мобильный ли интернет. Сайты, оператор и место не сообщаются, и это можно выключить в приложении",  # noqa: E501
                "en": "The app reports only the servers of this hub: which one answers, which way, how fast, how long ago, and whether the internet is mobile. Never sites, the operator or the place, and the app has a switch for it",  # noqa: E501
            },
            {
                "ru": "«Сменить адрес» переводит сервер на новый адрес. Хаб сверяет ключ сервера, чтобы не войти на чужой компьютер, и исправляет адрес в Outline и в мультихоп-цепочках. Можно вернуть прежний",  # noqa: E501
                "en": "“Change the address” moves a server to a new address. The hub compares the key of the server, so it never logs in to somebody else's computer, and corrects the address in Outline and in multihop chains. You can go back to the previous one",  # noqa: E501
            },
            {
                "ru": "Приложения и ссылки-подписки берут новый адрес сами. Кому нужно выдать файлы заново, хаб покажет списком, а человек увидит это на своей странице",  # noqa: E501
                "en": "Apps and subscription links take the new address by themselves. The hub lists the people whose files have to be given out again, and they see it on their own page",  # noqa: E501
            },
            {
                "ru": "Заблокированный сервер приложения в режиме «Авто» берут последним, и только в той сети, где он закрыт",  # noqa: E501
                "en": "In automatic mode the apps try a blocked server last, and only on the kind of network where it is blocked",  # noqa: E501
            },
            {
                "ru": "Приложение 0.16.0 для Windows: загрузки, которые программа замедляет или ставит на паузу, больше не обрываются",  # noqa: E501
                "en": "App 0.16.0 for Windows: downloads that a program slows down or holds back no longer break off",
            },
        ],
    },
    {
        "v": "0.24.0",
        "date": "2026-12-25",
        "notes": [
            {
                "ru": "Хаб раз в день загружает открытые списки рекламы и сайтов мошенников и отдаёт их приложению VPN Hub. Приложение не открывает известные поддельные магазины и банки, финансовые пирамиды и сайты с вирусами. Нужно приложение 0.15.0",  # noqa: E501
                "en": "Once a day the hub loads public lists of ads and fraud sites and gives them to the VPN Hub app. The app does not open known fake shops and banks, pyramid schemes and sites with viruses. It needs app 0.15.0",  # noqa: E501
            },
            {
                "ru": "Какие сайты открывают люди, хаб не узнаёт: имена сверяются на их устройствах. Выключить списки можно на странице «Система»",  # noqa: E501
                "en": "The hub does not learn what people open: names are compared on their devices. The lists can be turned off on the System page",  # noqa: E501
            },
            {
                "ru": "Приложение 0.15.0 умеет ставить VPN на паузу: на 15 минут или на час, потом он включится сам",
                "en": "App 0.15.0 can pause the VPN for 15 minutes or an hour, then it comes back by itself",
            },
            {
                "ru": "Приложение 0.14.0: отдельные сайты и программы могут идти через свой город, остальное как обычно. В 0.13.0 появились путь через другой сервер и свои файлы WireGuard",  # noqa: E501
                "en": "App 0.14.0: single sites and programs can go through a city of their own while the rest goes as usual. 0.13.0 brought the way through another server and your own WireGuard files",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.23.0",
        "date": "2026-12-24",
        "notes": [
            {
                "ru": "Приложение VPN Hub меньше заметно в сети: подключения Xray похожи на Firefox, а XHTTP ведёт все программы через одно подключение к серверу. Некоторые провайдеры тормозят VPN именно по числу подключений. На серверах ничего менять не нужно",  # noqa: E501
                "en": "The VPN Hub app stands out less in the network: Xray connections look like Firefox, and XHTTP takes all programs through one connection to the server. Some providers slow a VPN down by the number of its connections. Nothing has to be changed on the servers",  # noqa: E501
            },
            {
                "ru": "Вышло приложение 0.12.0: российские сайты открываются без VPN с первого запуска, на компьютерах появились переключатель «Без VPN интернета нет» и команда vpnhub для терминала",  # noqa: E501
                "en": "App 0.12.0 is out: Russian sites open without the VPN from the first start, and computers get the switch No internet without the VPN and the command vpnhub for the terminal",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.22.0",
        "date": "2026-12-24",
        "notes": [
            {
                "ru": "Хаб следит за системой серверов: какое ядро работает, есть ли обновления и нет ли опасной дыры CVE-2026-98432. Если нужно что-то сделать, об этом скажет «Обзор»",  # noqa: E501
                "en": "The hub watches the systems of your servers: the running kernel, waiting updates and the dangerous hole CVE-2026-98432. The Overview says when something needs to be done",  # noqa: E501
            },
            {
                "ru": "Фильтр от взлома через эту дыру включается одной кнопкой на странице сервера, VPN не прерывается. На новых серверах он включается сам",  # noqa: E501
                "en": "One button on the page of a server turns on a filter against break-ins through this hole, and the VPN keeps working. New servers get it by themselves",  # noqa: E501
            },
            {
                "ru": "Кнопка «Обновить и перезапустить» обновляет систему сервера: заранее говорит, кто останется без VPN, а потом проверяет, что всё снова работает",  # noqa: E501
                "en": "Update and restart updates the system of a server: it says beforehand who will be without VPN and then checks that everything works again",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.21.0",
        "date": "2026-12-23",
        "notes": [
            {
                "ru": "Новый вид панели во всех разделах, в светлой и тёмной теме",
                "en": "A new look of the panel in every section, light and dark",
            },
            {
                "ru": "«Мой VPN»: один экран, на котором видно свои устройства, через какой сервер идёт каждое и работает ли оно. Нажмите на устройство, чтобы увидеть подробности. Настройка роутера и других приложений открывается по ссылке «Настроить вручную»",  # noqa: E501
                "en": "My VPN: one screen with your devices, the server each one goes through and whether it works. Tap a device for details. A router and other apps are set up through the link Set it up by hand",  # noqa: E501
            },
            {
                "ru": "«Обзор» владельца начинается с того, что требует внимания: сервер не отвечает, протокол не работает, нет резервных копий. Ниже серверы и люди, которые сейчас в сети",  # noqa: E501
                "en": "The Overview of the owner starts with what needs attention: a server does not answer, a protocol does not work, there are no backups. Below are the servers and the people who are online",  # noqa: E501
            },
            {
                "ru": "Группы, доступы и пользователи собраны в разделе «Люди»",
                "en": "Groups, access and users are together in the section People",
            },
            {
                "ru": "Поиск по панели: ⌘K или Ctrl+K открывает любой раздел, сервер, человека или группу",
                "en": "Search in the panel: ⌘K or Ctrl+K opens any section, server, person or group",
            },
            {
                "ru": "Переключатель «Владелец / Участник» теперь в профиле. Если он нужен часто, включите там же «Показывать переключатель в меню»",  # noqa: E501
                "en": "The Owner / Member switch is now in the profile. If you need it often, turn on Show the switch in the menu there",  # noqa: E501
            },
            {
                "ru": "Вход в приложение VPN Hub через браузер: по лицу или отпечатку с ключом доступа либо с паролем. Нужна версия приложения 0.9.0 или новее",  # noqa: E501
                "en": "Sign in to the VPN Hub app through the browser: with your face or fingerprint and a passkey, or with the password. It needs version 0.9.0 of the app or newer",  # noqa: E501
            },
            {
                "ru": "Исправлено: устройство могло значиться «в сети», когда хаб давно не получал о нём новых данных",
                "en": "Fixed: a device could be shown as online long after the hub had received the last data about it",
            },
            {
                "ru": "Исправлено: по прямому адресу панели владелец попадал в режим участника",
                "en": "Fixed: the plain address of the panel took an owner to the member mode",
            },
        ],
    },
    {
        "v": "0.20.0",
        "date": "2026-12-23",
        "notes": [
            {
                "ru": "Приложение VPN Hub или ссылку можно подключить к уже добавленному устройству: кнопка «Подключить приложение» на его карточке. Имя, ключи и место в лимите остаются прежними. После переустановки приложения или смены телефона там же есть «Подключить заново»",  # noqa: E501
                "en": "The VPN Hub app or a link can be connected to a device that is already added: Connect the app on its card. The name, the keys and the place in the limit stay. After the app was installed again or the phone was replaced, use Connect again there",  # noqa: E501
            },
            {
                "ru": "Исправлено: после обновления хаба браузер мог ещё несколько часов показывать прежнюю панель",
                "en": "Fixed: after an update of the hub a browser could keep showing the previous panel for hours",
            },
        ],
    },
    {
        "v": "0.19.0",
        "date": "2026-12-23",
        "notes": [
            {
                "ru": "Своё приложение VPN Hub для Android, Windows, macOS и Linux (пробная версия). Серверы и ключи в нём всегда актуальны. Скачать его можно в самой панели: кнопка «Скачать приложение» на экране входа и в «Устройствах», или адрес хаба с /app на конце. Приложению нужен хаб с https",  # noqa: E501
                "en": "VPN Hub now has its own app for Android, Windows, macOS and Linux (a trial version). Its servers and keys are always up to date. Download it from the panel: Download the app on the sign-in screen and in Devices, or the address of the hub with /app at the end. The app needs a hub with https",  # noqa: E501
            },
            {
                "ru": "Приложение подключается по QR-коду, по коду из «Устройства» → «Добавить устройство» или входом с телефоном и паролем от панели. Код действует 30 минут и срабатывает один раз",  # noqa: E501
                "en": "The app connects with a QR code, with a code from New device, or by signing in with the phone and password of the panel. A code works once, for 30 minutes",  # noqa: E501
            },
            {
                "ru": "Если GitHub в вашей сети не открывается, файл приложения можно взять через сам хаб",
                "en": "Where GitHub does not open, the file of the app can be downloaded through the hub itself",
            },
            {
                "ru": "Исправлено: на некоторых серверах AmneziaWG страницы зависали на полпути в приложениях на основе mihomo, подключённых по ссылке. Обновите подписку в приложении. Новые серверы больше не получают таких настроек",  # noqa: E501
                "en": "Fixed: on some AmneziaWG servers pages froze halfway in the mihomo-based apps connected with a link. Refresh the subscription in the app. New servers no longer get such settings",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.18.0",
        "date": "2026-12-22",
        "notes": [
            {
                "ru": "Одна ссылка на все серверы: её можно создать в «Новом устройстве». Она работает в Clash Mi, FlClash и Clash Verge Rev. Новые серверы и ключи появляются в приложении сами, а если протокол заблокирован, трафик переходит на следующий. Администратор может создать такую ссылку для другого человека",  # noqa: E501
                "en": "One link for all servers: create it in New device. It works in Clash Mi, FlClash and Clash Verge Rev. New servers and keys appear in the app by themselves, and when a protocol is blocked, traffic moves to the next one. An administrator can create the link for another person",  # noqa: E501
            },
            {
                "ru": "В «Системе» появился общий список «Сайты мимо VPN»: они открываются без VPN. Он действует на устройства, подключённые по ссылке",  # noqa: E501
                "en": "System has a shared list of sites that open without the VPN. It applies to devices connected with the link",  # noqa: E501
            },
            {
                "ru": "Исправлено: кнопка «Исправить» переустанавливала все протоколы Amnezia или другого VPN на сервере, и у рабочих протоколов переставали действовать выданные ключи. Теперь переустанавливается только сломанный протокол",  # noqa: E501
                "en": "Fixed: the Fix button reinstalled every protocol of that VPN on the server, so keys already issued for the working protocols stopped working. Now only the broken protocol is reinstalled",  # noqa: E501
            },
            {
                "ru": "Исправлено: на большой базе панели не хватало памяти для автоматической резервной копии. Копия не создавалась, а панель перезапускалась каждый час. После обновления проверьте дату последней копии в «Системе». Копии прежних версий по-прежнему восстанавливаются, если совпадает версия схемы базы",  # noqa: E501
                "en": "Fixed: with a large database the panel ran out of memory while making an automatic backup. No copy was made and the panel restarted every hour. After updating, check the date of the latest copy in System. Copies made by earlier versions can still be restored if the database schema version matches",  # noqa: E501
            },
            {
                "ru": "Панель удобнее на телефоне: таблицы финансов, мониторинга и клиентов стали карточками, текст не обрезается и лучше читается. Переключатели доступа срабатывают сразу, а при ошибке возвращаются назад. Остановка VPN теперь просит подтверждения",  # noqa: E501
                "en": "The panel is easier to use on a phone: finance, monitoring and client tables became cards, text is no longer cut off and is easier to read. Access switches respond at once and flip back on an error. Stopping a VPN now asks for confirmation",  # noqa: E501
            },
            {
                "ru": "Если убрать сервер из пула или удалить пул, конфиги участников, у которых больше нет доступа к серверу, отзываются. Перед этим панель показывает, сколько конфигов будет отозвано на каждом сервере",  # noqa: E501
                "en": "Removing a server from a pool or deleting the pool now revokes the configs of members who no longer have access to that server. The panel first shows how many configs will be revoked on each server",  # noqa: E501
            },
            {
                "ru": "Обновление сборки AmneziaWG дожидается выдачи, отзыва и паузы ключей, которые уже выполняются, и не теряет их",  # noqa: E501
                "en": "Updating the AmneziaWG build waits for keys that are being issued, revoked or paused and no longer loses those changes",  # noqa: E501
            },
            {
                "ru": "Если контейнер протокола не собрался, панель показывает настоящую причину вместо «контейнер не найден»",  # noqa: E501
                "en": "When the container of a protocol fails to build, the panel shows the real cause instead of “container not found”",  # noqa: E501
            },
            {
                "ru": "Цены netcup и Aeza обновляются сами. Отчёт диагностики показывает, сколько занял поиск адреса панели в DNS",  # noqa: E501
                "en": "netcup and Aeza prices refresh automatically. The diagnostic report shows how long the DNS lookup of the panel address took",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.17.0",
        "date": "2026-12-22",
        "notes": [
            {
                "ru": "Пункты бокового меню, нижней панели и плитки на «Главной» стали обычными ссылками: раздел можно открыть в новой вкладке через правый клик, Ctrl/Cmd+клик или среднюю кнопку мыши, а адрес — скопировать",  # noqa: E501
                "en": "Sidebar, bottom bar and Home tile items are now regular links: open a section in a new tab with right-click, Ctrl/Cmd+click or the middle mouse button, or copy its address",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.16.1",
        "date": "2026-12-21",
        "notes": [
            {
                "ru": "Исправлено: после отзыва ключа AmneziaWG файл конфигурации сервера мог записаться со склеенной строкой, и дальше ни одно изменение не доходило до работающего интерфейса. Отозванные ключи продолжали работать, а новые не подключались. Файл теперь всегда пишется целиком, а уже склеенный чинится при следующем изменении",  # noqa: E501
                "en": "Fixed: after an AmneziaWG key was revoked, the server config file could be written with two lines glued together, and no later change reached the running interface. Revoked keys kept working and new ones never connected. The file is now always written whole, and an already glued file is repaired on the next change",  # noqa: E501
            },
            {
                "ru": "Выдача и отзыв ключа AmneziaWG считаются выполненными, только когда ключ появился или пропал и в файле, и на работающем интерфейсе. Иначе панель показывает ошибку с ответом сервера, а не молча удаляет конфиг. Изменения на одном сервере выполняются по очереди",  # noqa: E501
                "en": "Issuing or revoking an AmneziaWG key counts as done only once the key is added to or removed from both the config file and the running interface. Otherwise the panel shows an error with the server's response instead of silently deleting the config. Changes on one server run one at a time",  # noqa: E501
            },
            {
                "ru": "Ключи на сервере без конфига в панели больше не показываются в «Мониторинге» безымянными строками: они помечены «вне панели». В «Показать внешних» видны все такие ключи, включая те, что работают, но отсутствуют в файле, и каждый можно отозвать. Перед первым изменением после обновления проверьте этот список: ключи, которых нет в файле, отключатся",  # noqa: E501
                "en": 'Keys on a server with no config in the panel no longer appear in Monitoring as nameless rows: they are marked "outside panel". "Show external" lists all such keys, including ones that are live but missing from the config file, and each can be revoked. Check this list before the first change after updating: keys missing from the file will be disconnected',  # noqa: E501
            },
            {
                "ru": "Исправлено: удаление пользователя не отзывало ключи его устройств, а сбой при выдаче комплекта на несколько протоколов оставлял на сервере ключи, о которых панель не знала",  # noqa: E501
                "en": "Fixed: deleting a user did not revoke the keys of their devices, and a failure while issuing a multi-protocol bundle left keys on the server that the panel did not know about",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.16.0",
        "date": "2026-12-21",
        "notes": [
            {
                "ru": "Карта диагностики учитывает отчёты с устройств: передача и маршрут через VPN показаны отдельно для домашней и мобильной сети. Карточка перечисляет факты, не больше одной гипотезы с пометкой «Гипотеза» и один следующий безопасный шаг. Запуски без VPN служат только фоном и не засчитываются как работа туннеля",  # noqa: E501
                "en": 'The diagnostic map now uses device reports: transfer and the route through the VPN are shown separately for home and mobile networks. The card lists facts, at most one hypothesis labelled "Hypothesis" and one next safe step. Runs without VPN are context only and never count as a working tunnel',  # noqa: E501
            },
            {
                "ru": "Видно, сколько ключей ещё может работать на защищённом сервере, и что сделать дальше. Удаление группы, удаление участника и изменение доступа сначала показывают последствия для каждого сервера: какие конфиги и участники потеряют доступ и будет ли перезапуск Xray. Приглашение в группу с защищённым сервером больше не мешает регистрации",  # noqa: E501
                "en": "Each protected server shows how many keys may still work on it and what to do next. Deleting a group, removing a member and changing access first preview the impact on every server: which configs and members lose access and whether Xray restarts. An invite to a group with a protected server no longer blocks registration",  # noqa: E501
            },
            {
                "ru": "Каталог провайдеров: цены хранятся и сравниваются точно, без ошибок округления. Если провайдер публикует цену продления, минимальный срок, плату за установку, НДС или IPv4, они показываются, а неопубликованные условия помечены как неизвестные. Последние проверенные цены сохраняются после перезапуска панели. Сломанный или частичный ответ источника отмечается явно, у карточек есть ссылка на источник и дата проверки",  # noqa: E501
                "en": "Provider catalog: prices are stored and compared exactly, with no rounding errors. Renewal price, minimum term, setup fee, VAT and IPv4 are shown when the provider publishes them; unpublished terms are marked unknown. The last verified prices survive a panel restart. A broken or partial source response is labelled, and cards link to their source with a check date",  # noqa: E501
            },
            {
                "ru": "История наблюдений хранится до 90 дней в виде почасовых итогов. Сбой засчитывается только после двух неудач подряд или совпадения с другой сетью, одиночная ошибка проверки оповещения не вызывает. Окна обслуживания — от 15 минут до 7 дней. Резервный сервер можно выбрать из всех своих серверов с оценкой и причинами, а подтверждённые сбои за сутки видны на экране «Серверы». Ничего не переключается автоматически",  # noqa: E501
                "en": "Observation history is kept for up to 90 days as hourly totals. A failure counts only after two misses in a row or a matching miss in another network; a single failed check raises no alert. Maintenance windows run from 15 minutes to 7 days. A backup can be chosen from all your servers with a verdict and reasons, and confirmed failures of the last day appear on the Servers screen. Nothing switches over automatically",  # noqa: E501
            },
            {
                "ru": "AmneziaWG: при установке можно выбрать сборку из списка, непроверенные сборки требуют явного согласия. Сервер можно обновить на другую сборку того же профиля: ключи и клиенты сохраняются, при сбое остаётся прежний контейнер. Смена профиля (Legacy → 2.0, 2.0 → 3.1) показывается только как предпросмотр с последствиями. Серверы arm64 отклоняются до установки, а обнаруженный AWG 3.1 помечается как неподдерживаемый",  # noqa: E501
                "en": "AmneziaWG: a build can be chosen at install time; unverified builds need explicit consent. A server can be updated to another build of the same profile: keys and clients are kept, and the old container stays if the update fails. A profile change (Legacy → 2.0, 2.0 → 3.1) is a preview of the consequences only. arm64 servers are refused before install, and a detected AWG 3.1 is marked unsupported",  # noqa: E501
            },
            {
                "ru": "Исправлено: после перезапуска контейнера AmneziaWG или хоста клиенты, приостановленные за превышение лимита трафика, снова получали доступ. Теперь приостановка восстанавливается при каждой синхронизации",  # noqa: E501
                "en": "Fixed: after an AmneziaWG container or host restart, clients suspended for exceeding their traffic limit got access back. The suspension is now restored on every sync",  # noqa: E501
            },
            {
                "ru": "Панель работает на Python 3.15",
                "en": "The panel runs on Python 3.15",
            },
        ],
    },
    {
        "v": "0.15.0",
        "date": "2026-12-21",
        "notes": [
            {
                "ru": "Защита сервера: для каждого сервера можно выбрать «Без защиты», «Только TCP к SSH» или «Полная изоляция». Защищённый сервер панель не трогает: не подключается по SSH, не синхронизирует, не меняет доступы и не выдаёт конфиги. При полной изоляции отключаются и TCP-проверки. Уже выданные ключи продолжают работать, отложенные отзывы выполнятся после снятия защиты",  # noqa: E501
                "en": 'Server protection: each server can be set to "No protection", "TCP to SSH only" or "Full isolation". The panel leaves a protected server alone: no SSH, no sync, no access changes and no new configs. Full isolation also turns off TCP checks. Keys already issued keep working; pending revocations run once protection is lifted',  # noqa: E501
            },
            {
                "ru": "Карта диагностики на вкладке «Мониторинг»: TCP к порту SSH, баннер SSH, контейнер и сессии VPN показаны отдельно, у каждой стадии указаны источник и время. «Нет данных» больше не выглядит как сбой, а открытый порт — как работающий VPN",  # noqa: E501
                "en": 'Diagnostic map on the Monitoring tab: TCP to the SSH port, the SSH banner, the container and VPN sessions are shown separately, each with its source and time. "No data" no longer looks like a failure, and an open port no longer looks like a working VPN',  # noqa: E501
            },
            {
                "ru": "История и резерв: доля успешных попыток, часы с данными, задержка, совместные сбои и тарифы двух серверов рядом, с фильтром по сети. Удобно выбирать резервный сервер",  # noqa: E501
                "en": "History and backup: success rate, hours with data, latency, overlapping failures and prices of two servers side by side, filtered by network. Handy for picking a backup server",  # noqa: E501
            },
            {
                "ru": "Проверка передачи с устройства: утилита tools/diagnostics/check.py скачивает с панели небольшие файлы без VPN и через VPN и сохраняет отчёт. Его можно просмотреть и импортировать на карточке сервера. Утилита не меняет настройки VPN, DNS и маршрутов и работает только по одноразовому коду на 3 минуты",  # noqa: E501
                "en": "Transfer check from a device: tools/diagnostics/check.py downloads small files from the panel without and through the VPN and saves a report you can review and import on the server card. It does not change VPN, DNS or route settings and only runs with a one-time 3-minute code",  # noqa: E501
            },
            {
                "ru": "Переключатель «Владелец / Участник» теперь в основной навигации: в боковой панели и отдельной кнопкой в нижнем меню на телефоне. Заходить ради этого в профиль больше не нужно",  # noqa: E501
                "en": "The Owner / Member switch is now in the main navigation: in the sidebar, and as its own button in the bottom bar on phones. No need to open the profile for it",  # noqa: E501
            },
            {
                "ru": "Изменения Xray проверяются до перезапуска: панель валидирует новый конфиг установленным Xray, не перезапускает контейнер без изменений и возвращает прежний конфиг, если Xray не поднялся. Пауза, возобновление и отзыв доступа группы применяются одним изменением на контейнер",  # noqa: E501
                "en": "Xray changes are checked before restart: the panel validates the new config with the installed Xray, skips restarts when nothing changed and restores the previous config if Xray does not come back. Pausing, resuming and revoking a group's access are applied as one change per container",  # noqa: E501
            },
            {
                "ru": "Мультихоп: связка удаляется, только когда оба сервера подтвердили очистку. Если сервер выхода недоступен, связка остаётся с ошибкой и её можно повторить, вместо того чтобы оставить ключ на сервере. Пока связка существует, её серверы нельзя удалить, архивировать или сменить им IP",  # noqa: E501
                "en": "Multihop: a link is removed only after both servers confirm the cleanup. If the exit server is unreachable, the link stays with an error and can be retried instead of leaving a key behind. While a link exists, its servers cannot be deleted, archived or moved to another IP",  # noqa: E501
            },
            {
                "ru": "Каталог провайдеров: добавлены Aeza и LandVPS и помесячные тарифы MVPS в Нидерландах, у живых тарифов видно время получения. Если источник вернул пустой или сильно урезанный список, панель его не принимает и показывает последние проверенные цены",  # noqa: E501
                "en": "Provider catalog: Aeza and LandVPS are in, along with monthly MVPS plans in the Netherlands, and live plans show when they were fetched. If a source returns an empty or sharply cut list, the panel rejects it and shows the last verified prices",  # noqa: E501
            },
            {
                "ru": "Новые установки AmneziaWG собираются из закреплённых версий образов. В расширенных сведениях о протоколе видны профиль AWG, формат экспорта и совместимость. Незнакомые параметры AWG 3.1 панель не перенимает, чтобы не выдать их под видом 2.0",  # noqa: E501
                "en": "New AmneziaWG installs are built from pinned image versions. The protocol's advanced details show the AWG profile, export format and compatibility. Unknown AWG 3.1 parameters are refused instead of being exported as 2.0",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.14.1",
        "date": "2026-11-13",
        "notes": [
            {
                "ru": "Исправлено: панель могла предложить обновление раньше, чем образ новой версии опубликован, и в Kubernetes после нажатия «Обновить» переставала открываться. Теперь, пока образ собирается, в разделе «Система» видна метка «готовится версия …», а обновление становится доступно, когда образ уже в реестре",  # noqa: E501
                "en": 'Fixed: the panel could offer an update before the new version\'s image was published, and in Kubernetes it stopped opening after clicking Update. While the image is being built, System now shows a "version … is on its way" badge, and the update becomes available once the image is in the registry',  # noqa: E501
            },
        ],
    },
    {
        "v": "0.14.0",
        "date": "2026-11-12",
        "notes": [
            {
                "ru": "Вход по ключу доступа (passkey): отпечаток, лицо или PIN устройства вместо телефона и пароля. Ключи добавляются, переименовываются и удаляются в профиле, а на экране входа браузер сам предложит сохранённый ключ. Работает, когда панель открыта по https-адресу из VPNHUB_BASE_URL",  # noqa: E501
                "en": "Sign in with a passkey: your device's fingerprint, face or PIN instead of phone and password. Add, rename and remove passkeys in your profile; on the sign-in screen the browser offers a saved passkey on its own. Works when the panel is opened at the https address from VPNHUB_BASE_URL",  # noqa: E501
            },
            {
                "ru": "Участника группы теперь можно выбрать из уже зарегистрированных пользователей, а не только пригласить по телефону. Администратор панели видит всех, владелец группы — тех, с кем уже состоит в общих группах, и с замаскированными телефонами",  # noqa: E501
                "en": "A group member can now be picked from users who are already registered, not only invited by phone. The panel admin sees everyone; a group owner sees people they already share a group with, with masked phone numbers",  # noqa: E501
            },
            {
                "ru": "Повторно добавить в группу того, кто уже в ней состоит, больше нельзя: раньше появлялась вторая запись. Ошибки при добавлении теперь видны на экране",  # noqa: E501
                "en": "Adding someone who is already in the group is refused instead of creating a second entry, and errors while adding a member now show up on screen",  # noqa: E501
            },
            {
                "ru": "Архив серверов: выключенный сервер можно убрать в архив, не теряя историю трафика, метрик и расходов. Панель не ходит на него по SSH, не опрашивает и не синхронизирует, участникам он не виден, расход по нему не начисляется. Вернуть из архива можно в любой момент",  # noqa: E501
                "en": "Server archive: a server you switched off can be archived without losing its traffic, metrics and cost history. The panel stops connecting to it over SSH, polling and syncing it, members no longer see it, and it stops accruing cost. You can restore it at any time",  # noqa: E501
            },
            {
                "ru": "Конфиги на архивном сервере сохраняются и помечены «Сервер в архиве»; после возврата сервера они снова работают",  # noqa: E501
                "en": 'Configs on an archived server are kept and marked "Server archived"; they work again once the server is restored',  # noqa: E501
            },
            {
                "ru": "Исправлено: панель не запускалась, если в пароле базы данных были спецсимволы (например, % ( | } ?)",  # noqa: E501
                "en": "Fixed: the panel failed to start when the database password contained special characters such as % ( | } ?",  # noqa: E501
            },
            {
                "ru": "Исправлено: сессии с iPhone и iPad подписывались как macOS",
                "en": "Fixed: sessions from iPhone and iPad were labelled as macOS",
            },
            {
                "ru": "Образ панели получил исправления безопасности (zlib, certifi), обновлены зависимости",
                "en": "The panel image picks up security fixes (zlib, certifi), and dependencies are updated",
            },
        ],
    },
    {
        "v": "0.13.0",
        "date": "2026-10-08",
        "notes": [
            {
                "ru": "Каталог провайдеров — 762 VPS-хостинга в 115 странах: добавлены местные хостеры Филиппин, Шри-Ланки, Непала, Камбоджи, Монголии, Ганы, Грузии, Азербайджана и Киргизии, а способы оплаты для клиентов из России сверены с сайтами провайдеров",  # noqa: E501
                "en": "The provider catalog now lists 762 VPS hosts in 115 countries: local hosts from the Philippines, Sri Lanka, Nepal, Cambodia, Mongolia, Ghana, Georgia, Azerbaijan and Kyrgyzstan are in, and payment methods for customers from Russia were checked against the providers' sites",  # noqa: E501
            },
            {
                "ru": "Провайдеры, которые не принимают клиентов из России (AWS, Hetzner, OVH, Oracle, Azure и другие), помечены тегом «Не принимает клиентов из РФ»; хостеры, чьи правила запрещают VPN или прокси, из каталога убраны",  # noqa: E501
                "en": 'Providers that refuse customers from Russia (AWS, Hetzner, OVH, Oracle, Azure and others) carry a "Refuses customers from Russia" tag; hosts whose terms ban VPN or proxy use are gone from the catalog',  # noqa: E501
            },
            {
                "ru": "На уже работающей панели новые провайдеры добавятся в каталог сами, а записи, которые в нём уже есть, остаются как были",  # noqa: E501
                "en": "On a running panel the new providers are added to the catalog automatically; entries already in it stay as they are",  # noqa: E501
            },
            {
                "ru": "Живые тарифы теперь у 80 провайдеров вместо 51: GreenCloud, AdminVPS, ITLDC, Rusonyx, SmokyHosts, WORLDBUS, iON Cloud by Krypt, Mynymbox и другие",  # noqa: E501
                "en": "Live plans now come from 80 providers instead of 51: GreenCloud, AdminVPS, ITLDC, Rusonyx, SmokyHosts, WORLDBUS, iON Cloud by Krypt, Mynymbox and more",  # noqa: E501
            },
            {
                "ru": "Если провайдер продаёт в одной линейке тарифы из разных дата-центров (GreenCloud, SmokyHosts, ITLDC), у каждого тарифа указан его город",  # noqa: E501
                "en": "When a provider sells plans from several datacenters in one line (GreenCloud, SmokyHosts, ITLDC), each plan shows its own city",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.12.0",
        "date": "2026-10-08",
        "notes": [
            {
                "ru": "Каталог провайдеров вырос с 7 до 600 с лишним VPS-хостингов в России и по всему миру: у каждого — локации, способы оплаты (карта РФ, СБП, крипта…), страна компании и описание на двух языках",  # noqa: E501
                "en": "The provider catalog grows from 7 to 600+ VPS hosts in Russia and worldwide, each with locations, payment methods (Russian card, SBP, crypto…), company country and a bilingual description",  # noqa: E501
            },
            {
                "ru": "Поиск и фильтры в каталоге: по названию и странам, локациям, способам оплаты, стране компании и наличию живых тарифов; на карточках — флаги локаций и способы оплаты",  # noqa: E501
                "en": "Catalog search and filters: by name and country, locations, payment methods, company country and live plans; cards show location flags and payment methods",  # noqa: E501
            },
            {
                "ru": "Живые тарифы теперь у 51 провайдера вместо 7: Timeweb Cloud, Beget, Hetzner, Vultr, Akamai (Linode), 4VPS, FirstVDS, ProfitServer, EDIS, FlokiNET и другие",  # noqa: E501
                "en": "Live plans now come from 51 providers instead of 7: Timeweb Cloud, Beget, Hetzner, Vultr, Akamai (Linode), 4VPS, FirstVDS, ProfitServer, EDIS, FlokiNET and more",  # noqa: E501
            },
            {
                "ru": "Подбор тарифа: поиск по тарифу, городу и провайдеру, фильтры по vCPU, диску, типу диска, порту и безлимитному трафику, сортировка по цене за 1 ГБ RAM и прогресс загрузки по провайдерам",  # noqa: E501
                "en": "Plan finder: search by plan, city and provider, filters for vCPU, disk, disk type, port speed and unmetered traffic, sorting by price per GB of RAM, and per-provider load progress",  # noqa: E501
            },
            {
                "ru": "В форме сервера провайдера можно найти поиском по всему каталогу",
                "en": "The server form can search the whole catalog for a provider",
            },
            {
                "ru": "Если провайдер не публикует квоту трафика, тариф помечен «трафик не указан», а не «безлимит»",
                "en": 'Plans whose provider doesn\'t publish a traffic quota now say "traffic not specified" instead of "unlimited"',  # noqa: E501
            },
            {
                "ru": "Каталог и тарифы грузятся быстрее и расходуют меньше памяти, ответы каталога сжимаются",
                "en": "The catalog and plans load faster and use less memory, and catalog responses are compressed",
            },
            {
                "ru": "Безопасность: обновлены anyio и cryptography с исправлениями уязвимостей (в т.ч. критической), из образа убран ненужный pip",  # noqa: E501
                "en": "Security: anyio and cryptography updated with vulnerability fixes (including a critical one); the unneeded pip is removed from the image",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.11.0",
        "date": "2026-07-12",
        "notes": [
            {
                "ru": "Иконка сайта (favicon) во вкладке браузера — раньше её не было",
                "en": "Site favicon in the browser tab — previously missing",
            },
            {
                "ru": "Документация дополнена скриншотами всех экранов и обзорным видео продукта",
                "en": "Documentation now includes screenshots of every screen and a product overview video",
            },
        ],
    },
    {
        "v": "0.10.1",
        "date": "2026-07-12",
        "notes": [
            {
                "ru": "Полировка интерфейса: доработаны вёрстка и стили экранов «Система», «Профиль» и «Серверы»",
                "en": "UI polish: refined layout and styling on the System, Profile and Servers screens",
            },
        ],
    },
    {
        "v": "0.10.0",
        "date": "2026-07-12",
        "notes": [
            {
                "ru": "Новые провайдеры UltaHost и 62YUN в каталоге; новые дефолтные провайдеры теперь доезжают до существующих пользователей после обновления, а их правки и удаления сохраняются",  # noqa: E501
                "en": "New providers UltaHost and 62YUN in the catalog; new default providers now reach existing users after an update, while their edits and deletions are kept",  # noqa: E501
            },
            {
                "ru": "Раздел «Финансы» переделан: единая валюта для всех серверов (конвертация по курсу ЦБ), графики трендов расходов и трафика, разбивка «кто использует» с приписанной себестоимостью и калькулятор цены продажи (за ГБ и за устройство в месяц)",  # noqa: E501
                "en": "Reworked Finance section: a single display currency for all servers (CBR conversion), spend and traffic trend charts, a who-uses-it breakdown with imputed cost, and a sale-price calculator (per GB and per device/month)",  # noqa: E501
            },
            {
                "ru": "Мультихоп Xray теперь работает и с Xray XHTTP — и на входе, и на выходе, в любой комбинации с обычным Xray; карточка мультихопа показывается всегда, с подсказкой поставить Xray",  # noqa: E501
                "en": "Xray multi-hop now supports Xray XHTTP too — as entry and as exit, in any combination with plain Xray; the multi-hop card is always shown, with a hint to install Xray",  # noqa: E501
            },
            {
                "ru": "При выдаче одного протокола Amnezia имя конфига содержит протокол (например «Сервер · Xray XHTTP») — конфиги одного сервера больше не путаются",  # noqa: E501
                "en": "When issuing a single Amnezia protocol, the config name now includes the protocol (e.g. Server · Xray XHTTP), so a server's configs are no longer easy to mix up",  # noqa: E501
            },
            {
                "ru": "Надёжная установка Docker на Ubuntu: ставим docker-ce при наличии containerd.io (раньше конфликтующий docker.io молча не устанавливался), с внятной ошибкой при неудаче",  # noqa: E501
                "en": "Reliable Docker install on Ubuntu: docker-ce is used when containerd.io is present (previously the conflicting docker.io failed silently), with a clear error on failure",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.9.0",
        "date": "2026-07-12",
        "notes": [
            {
                "ru": "Полная двуязычность: весь интерфейс и ответы сервера переключаются между русским и английским",
                "en": "Full bilingual support: the entire UI and server responses switch between Russian and English",
            },
            {
                "ru": "Мониторинг: дашборды трафика, ресурсы серверов по SSH (CPU/RAM/диск/аптайм) и честный онлайн по протоколам",  # noqa: E501
                "en": "Monitoring: traffic dashboards, server resources over SSH (CPU/RAM/disk/uptime) and accurate per-protocol online counts",  # noqa: E501
            },
            {
                "ru": "Помесячный мониторинг клиентов и ярусное хранение метрик с ретеншеном и лимитом по диску",
                "en": "Per-client monitoring and tiered metrics storage with retention and a disk-usage cap",
            },
            {
                "ru": "Финансы: учёт стоимости серверов, сводка расходов и подбор тарифов провайдеров с приведением валют к одной по курсу ЦБ",  # noqa: E501
                "en": "Finance: server cost accounting, a spend overview, and a provider tariff finder with single-currency conversion at CBR rates",  # noqa: E501
            },
            {
                "ru": "Лимиты: на устройства, на конфиги по каждому протоколу и на трафик за период — с реальной приостановкой доступа при превышении",  # noqa: E501
                "en": "Limits: on devices, on configs per protocol, and on traffic per period — with a real access cutoff when exceeded",  # noqa: E501
            },
            {
                "ru": "Протоколы: добавлены Hysteria2 и Xray XHTTP, мультихоп-цепочки через Xray, установка и выдача протоколов Amnezia по одному, настройка обфускации/Reality в UI",  # noqa: E501
                "en": "Protocols: added Hysteria2 and Xray XHTTP, multi-hop chains via Xray, per-protocol Amnezia install and single-protocol issuance, and obfuscation/Reality settings in the UI",  # noqa: E501
            },
            {
                "ru": "Обновления из панели во всех режимах развёртывания (compose/scripts/k8s) с подсказками и автоисправлением ошибок установки",  # noqa: E501
                "en": "In-panel updates across all deploy modes (compose/scripts/k8s), with hints and auto-fix for provisioning errors",  # noqa: E501
            },
            {
                "ru": "Аудит-лог действий, обновления в реальном времени (SSE), чеклист онбординга, «Главная» как супер-апп и гид по настройке устройств",  # noqa: E501
                "en": "An action audit log, real-time updates (SSE), an onboarding checklist, a super-app home screen, and a device setup guide",  # noqa: E501
            },
            {
                "ru": "Двуязычный курируемый список изменений в панели и выбор темы: системная, тёмная или светлая",
                "en": "A curated bilingual changelog in the panel and a theme selector: system, dark, or light",
            },
            {
                "ru": "Администрирование: раздел «Система» с методом развёртывания и использованием диска, а также резервные копии",  # noqa: E501
                "en": "Administration: a System section showing the deployment method and disk usage, plus backups",
            },
            {
                "ru": "Инфраструктура: тестирование миграций, arm64-образ, упрочнение безопасности (сессии, rate-limit, CSRF/CSP, шифрование секретов мастер-ключом) и переход фронтенда на TypeScript 6 и Vite 8",  # noqa: E501
                "en": "Infrastructure: migration testing, an arm64 image, security hardening (sessions, rate limiting, CSRF/CSP, master-key secret encryption), and moving the frontend to TypeScript 6 and Vite 8",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.8.0",
        "date": "2026-07-05",
        "notes": [
            {
                "ru": "Выданные конфиги устройства сгруппированы по серверам",
                "en": "A device's issued configs are grouped by server",
            },
            {
                "ru": "Исправлено: в ссылках-приглашениях больше не появляются %5B/%5D из имён серверов",
                "en": "Fixed: server names no longer show %5B/%5D in share links",
            },
        ],
    },
    {
        "v": "0.7.0",
        "date": "2026-07-05",
        "notes": [
            {
                "ru": "Кнопка обновления в Kubernetes показывается только при наличии прав на patch (пре-чек RBAC)",
                "en": "The Kubernetes update button appears only when patch permission is granted (RBAC pre-check)",
            },
            {
                "ru": "Конфиги Xray XHTTP помечаются «XHTTP» в имени сервера",
                "en": 'Xray XHTTP configs are tagged "XHTTP" in the server name',
            },
        ],
    },
    {
        "v": "0.6.0",
        "date": "2026-07-05",
        "notes": [
            {
                "ru": "Совместимые протоколы Amnezia выдаются одним выбором",
                "en": "Bundlable Amnezia protocols are issued as a single choice",
            },
            {
                "ru": "Исправлено: при выборе Xray XHTTP бандл больше не идёт первым",
                "en": "Fixed: the bundle no longer leads when Xray XHTTP is chosen",
            },
            {
                "ru": "Исправлено: каждый выданный конфиг — в одну строку",
                "en": "Fixed: each issued config stays on one line",
            },
            {
                "ru": "Официальные иконки платформ Android, Linux и Windows",
                "en": "Official Android, Linux and Windows platform icons",
            },
        ],
    },
    {
        "v": "0.5.0",
        "date": "2026-07-05",
        "notes": [
            {
                "ru": "Обновление из панели во всех режимах развёртывания",
                "en": "Apply updates from the panel across all deploy modes",
            },
            {
                "ru": "Своя иконка для каждой платформы устройства",
                "en": "A distinct icon per device platform",
            },
            {
                "ru": "Официальные логотипы вендоров на карточках VPN-софта",
                "en": "Official vendor logos on VPN software cards",
            },
            {
                "ru": "Исправлено: бейдж пула больше не перекрывает имя сервера на мобильном",
                "en": "Fixed: the pool badge no longer overlaps the server name on mobile",
            },
            {
                "ru": "Управление протоколами сервера — в аккуратной вертикальной карточке",
                "en": "Server protocol management redesigned into a clean vertical card",
            },
            {
                "ru": "Исправлено: акцентная точка Hysteria2 в карточках протоколов",
                "en": "Fixed: the Hysteria2 accent dot in protocol cards",
            },
        ],
    },
    {
        "v": "0.4.0",
        "date": "2026-07-04",
        "notes": [
            {
                "ru": "Участники могут отзывать свои выданные конфиги",
                "en": "Members can revoke their own issued configs",
            },
            {
                "ru": "Протоколы Amnezia сервера объединяются в один vpn://",
                "en": "A server's Amnezia protocols bundle into one vpn://",
            },
            {
                "ru": "Протоколы Amnezia ставятся по одному, с добавлением и удалением",
                "en": "Install Amnezia protocols individually, with add/remove",
            },
            {
                "ru": "Запуск и остановка отдельных протоколов Amnezia",
                "en": "Start/stop individual Amnezia protocols",
            },
            {
                "ru": "Исправлено: перед выдачей конфига нужно явно выбрать устройство и протокол",
                "en": "Fixed: require an explicit device and protocol before issuing a config",
            },
        ],
    },
    {
        "v": "0.3.0",
        "date": "2026-07-04",
        "notes": [
            {
                "ru": "Проверка обновлений по официальным GitHub Releases из коробки (без настройки)",
                "en": "Check official GitHub Releases for updates by default (zero-config)",
            },
        ],
    },
    {
        "v": "0.2.0",
        "date": "2026-07-04",
        "notes": [
            {
                "ru": "Добавлены протоколы Hysteria2 и Xray XHTTP",
                "en": "Added the Hysteria2 and Xray XHTTP protocols",
            },
            {
                "ru": "Автоисправление неудачных установок VPN",
                "en": "Auto-fix for failed VPN installs",
            },
            {
                "ru": "Обязательная локация с выбором из списка и автоименование серверов",
                "en": "Required location with a picker, plus auto-named servers",
            },
        ],
    },
    {
        "v": "0.1.1",
        "date": "2026-07-04",
        "notes": [
            {
                "ru": "Исправлен внешний Postgres за PgBouncer: миграции в transaction-mode и кодирование учётных данных в DSN",  # noqa: E501
                "en": "Fixed external Postgres behind PgBouncer: transaction-mode migrations and DSN credential encoding",  # noqa: E501
            },
        ],
    },
    {
        "v": "0.1.0",
        "date": "2026-07-03",
        "notes": [
            {"ru": "Первый публичный релиз", "en": "Initial public release"},
            {
                "ru": "Исправлен crashloop в Kubernetes из-за внедряемого VPNHUB_PORT; укреплён stdin в install-smoke",
                "en": "Fixed the Kubernetes crashloop from an injected VPNHUB_PORT; hardened install-smoke stdin",
            },
        ],
    },
]


def local_releases(lang: Lang = DEFAULT_LANG) -> list[dict]:
    """Свести к формату панели: {v, date, notes:[str на языке lang]}."""
    return [{"v": r["v"], "date": r["date"], "notes": [n[lang] for n in r["notes"]]} for r in RELEASES]
