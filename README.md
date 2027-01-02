# VPN Hub

**Свой VPN для семьи и друзей.** Вы арендуете сервер, панель сама ставит на него VPN, а близкие включают его одной кнопкой в приложении.

[Сайт и документация](https://alexeyshalaev.github.io/vpn-hub/) · [Поставить панель](#поставить-панель) · [Скачать приложение](#приложение) · [Что нового](https://alexeyshalaev.github.io/vpn-hub/changelog/) · [In English](https://alexeyshalaev.github.io/vpn-hub/en/)

[![CI](https://github.com/AlexeyShalaev/vpn-hub/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/AlexeyShalaev/vpn-hub/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AlexeyShalaev/vpn-hub?label=%D0%BF%D0%B0%D0%BD%D0%B5%D0%BB%D1%8C)](https://github.com/AlexeyShalaev/vpn-hub/releases/latest)
[![Image](https://img.shields.io/badge/ghcr.io-vpn--hub-blue?logo=docker)](https://github.com/AlexeyShalaev/vpn-hub/pkgs/container/vpn-hub)
[![License](https://img.shields.io/github/license/AlexeyShalaev/vpn-hub)](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/hero-dark.png">
  <img src="docs/assets/readme/hero-light.png" alt="Панель VPN Hub: что требует внимания, серверы и люди в сети. Рядом приложение с включённым VPN">
</picture>

## Что умеет

**Для владельца**

- **Ставит VPN сама.** Вставьте письмо от хостера с адресом и паролем, выберите VPN и нажмите «Установить».
- **Шесть способов подключения:** AmneziaWG, Xray Reality, Xray XHTTP, Hysteria2, OpenVPN и Outline.
- **Приглашения по ссылке и QR-коду.** Группы, доступ к серверам, лимиты устройств и трафика. Убрали человека из группы, и его ключи перестали работать.
- **Показывает, что сломалось,** и часть проблем исправляет по кнопке.
- **Считает расходы:** сколько стоят серверы и во что обходится одно устройство.
- **Каталог из 700+ хостеров** с отбором по стране, цене и способу оплаты.

**Для близких**

- **Одна кнопка.** Приложение само выбирает сервер и способ подключения. Если сервер перестал отвечать, переходит на другой.
- **Российское напрямую.** Банки, Госуслуги, магазины, Яндекс и VK открываются без VPN. Туда же можно добавить любые сайты и программы.
- **Ничего не нужно обновлять руками.** Новые серверы и ключи появляются сами, новая версия приложения тоже.

Можно и без приложения: панель выдаёт файл, ссылку или QR-код для AmneziaVPN, OpenVPN Connect, Outline и других.

## Поставить панель

Нужна машина с Docker 20.10+ и Compose v2, 512 МБ памяти и 1 ядро. Скрипт создаст секреты и запустит панель вместе с PostgreSQL:

```sh
curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh | bash
```

Откройте `http://localhost:8000` и создайте администратора.

На сервере с доменом HTTPS настроится сам:

```sh
curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh \
  | bash -s -- --domain vpn.example.com
```

Домена нет? С `--ip auto --install-docker` вместо `--domain` панель откроется на `https://IP:8443` с настоящим сертификатом: [подробнее](https://alexeyshalaev.github.io/vpn-hub/deploy/scripts/#ip).

> [!IMPORTANT]
> Сохраните `VPNHUB_MASTER_KEY` из файла `~/vpn-hub/.env`. Им зашифрованы доступы к серверам и резервные копии, без него их не восстановить.

Другие способы: [Docker Compose](https://alexeyshalaev.github.io/vpn-hub/deploy/compose/), [Docker без Compose](https://alexeyshalaev.github.io/vpn-hub/deploy/docker/), [Kubernetes](https://alexeyshalaev.github.io/vpn-hub/deploy/kubernetes/), [своя база данных](https://alexeyshalaev.github.io/vpn-hub/deploy/external-db/). Что делать дальше: [быстрый старт](https://alexeyshalaev.github.io/vpn-hub/guide/quickstart/).

## Приложение

| Система | Скачать |
|---|---|
| Android 8 и новее, ARM | [vpn-hub.apk](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.apk) |
| Windows 10 и 11, x64; Windows 11 на ARM | [vpn-hub-setup.exe](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub-setup.exe) |
| macOS 12 и новее, Apple и Intel | [vpn-hub.pkg](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.pkg) |
| Ubuntu 22.04, Debian 12 и новее | [vpn-hub.deb](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.deb), ARM64: [vpn-hub-arm64.deb](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub-arm64.deb) |
| Fedora, openSUSE Tumbleweed | [vpn-hub.rpm](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.rpm), ARM64: [vpn-hub-arm64.rpm](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub-arm64.rpm) |

Те же файлы раздаёт сама панель на странице `/app`.

Это пробная версия без подписи Microsoft и Apple, поэтому система предупредит, что не знает разработчика. [Что нажать и как подключиться](https://alexeyshalaev.github.io/vpn-hub/member/app/). На Mac можно [установить одной командой](https://alexeyshalaev.github.io/vpn-hub/member/app/#mac-command), тогда предупреждения не будет. [Чем подписаны файлы (code signing policy)](https://alexeyshalaev.github.io/vpn-hub/help/signing/) и [что уходит с устройства](https://alexeyshalaev.github.io/vpn-hub/help/privacy/). Приложения для iPhone пока нет, там подойдёт [одна ссылка на все серверы](https://alexeyshalaev.github.io/vpn-hub/member/devices/#link) в другом приложении.

![Приложение: VPN включён, порядок городов, что идёт напрямую](docs/assets/screenshots/app.png)

## Для разработчиков

```sh
make install        # зависимости backend и frontend
make db-up          # PostgreSQL в Docker на порту 5433
make front-build    # собрать интерфейс
make run            # панель на http://localhost:8000
make check test     # проверки и тесты backend
```

| Папка | Что внутри |
|---|---|
| [backend/](backend/) | Панель: Python 3.15, FastAPI, SQLAlchemy 2, Alembic. Ставит VPN на серверы по SSH |
| [frontend/](frontend/) | Интерфейс панели: React 19, TypeScript, Vite |
| [app/](app/) | Приложение: Flutter, ядро на Go вокруг mihomo, службы для каждой системы |
| [deploy/](deploy/) | Docker Compose, скрипты установки, Kubernetes |
| [docs/](docs/) | Документация и исследования |

Как внести изменение: [CONTRIBUTING.md](CONTRIBUTING.md). Нашли уязвимость: [SECURITY.md](SECURITY.md). Нашли ошибку: [создайте issue](https://github.com/AlexeyShalaev/vpn-hub/issues).

## Лицензия

Панель под [Apache 2.0](LICENSE), приложение в папке [app/](app/) под [GPL 3.0](app/LICENSE).
