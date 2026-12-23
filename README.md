# VPN Hub

Self-hosted панель управления VPN-инфраструктурой: серверы (Amnezia / OpenVPN / Outline), группы,
выдача доступов близким, получение конфигов. Один Docker-образ, единственная внешняя зависимость —
PostgreSQL. И [приложение](#приложение) для телефона и компьютера, в котором серверы и ключи появляются сами.

[![License](https://img.shields.io/github/license/AlexeyShalaev/vpn-hub)](LICENSE)
[![CI](https://github.com/AlexeyShalaev/vpn-hub/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/AlexeyShalaev/vpn-hub/actions/workflows/ci.yml)
[![Image](https://img.shields.io/badge/ghcr.io-vpn--hub-blue?logo=docker)](https://github.com/AlexeyShalaev/vpn-hub/pkgs/container/vpn-hub)
[![Docs](https://img.shields.io/badge/docs-online-blue)](https://AlexeyShalaev.github.io/vpn-hub/)

![Обзор VPN Hub](docs/assets/reel/reel.gif)

## Приложение

Подключается к вашей панели один раз: по QR-коду, коду или с телефоном и паролем. Дальше один выключатель,
автоматический выбор сервера, сайты и приложения мимо VPN, обновление в один клик.

| Система | Скачать |
|---|---|
| Android 8 и новее (ARM64) | [vpn-hub.apk](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.apk) |
| Windows 10 и 11 (x64) | [vpn-hub-setup.exe](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub-setup.exe) |
| macOS 12 и новее | [vpn-hub.pkg](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.pkg) |
| Ubuntu 22.04, Debian 12 и новее (x64) | [vpn-hub.deb](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.deb) |

Те же файлы раздаёт сама панель: `https://адрес-вашей-панели/app`. Это пробная версия без подписи Microsoft и Apple,
поэтому системы предупредят при установке. На Mac можно обойтись без предупреждения:
[установка одной командой](https://AlexeyShalaev.github.io/vpn-hub/member/app/#mac-command). [Как установить и подключить](https://AlexeyShalaev.github.io/vpn-hub/member/app/).

![Приложение VPN Hub: VPN включён, порядок городов, что идёт напрямую](docs/assets/screenshots/app.png)

## Требования

- **Docker** 20.10+ и **Docker Compose** v2 — либо кластер **Kubernetes** 1.27+.
- **PostgreSQL** — встроенный (Compose/overlay) или внешний.
- ~512 МБ RAM и 1 vCPU на инстанс; приложение держат в **одной реплике** (фоновый планировщик
  без лидер-элекшена — см. [deploy/](deploy/)).

## Установка

Готовый образ — `ghcr.io/alexeyshalaev/vpn-hub` (linux/amd64 + arm64). Быстрее всего — скрипт:
он проверит Docker, сам сгенерирует секреты и поднимет панель со встроенным PostgreSQL:

```sh
curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh | bash
# открыть http://localhost:8000

# VPS с доменом — сразу HTTPS (Caddy + Let's Encrypt; подставьте свой домен):
curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh \
  | bash -s -- --domain vpn.example.com
```

То же вручную через Docker Compose:

```sh
cd deploy/compose
cp .env.example .env
# задайте VPNHUB_MASTER_KEY и POSTGRES_PASSWORD:  openssl rand -hex 32
docker compose up -d
```

Все способы (Compose, Kubernetes, `docker run`, флаги скрипта, HTTPS, внешняя БД) — в
[папке `deploy/`](deploy/) и в
[документации по установке](https://AlexeyShalaev.github.io/vpn-hub/deploy/).

Первый вход: на пустой БД без env-админа открывается setup-экран (создание администратора и
мастер-ключа восстановления). Либо задайте `VPNHUB_ADMIN_PHONE` / `VPNHUB_ADMIN_PASSWORD` —
админ создастся при старте.

> **Мастер-ключ.** `VPNHUB_MASTER_KEY` шифрует SSH-доступы и бэкапы; потеря = потеря секретов.
> На `https` панель не стартует с дефолтным ключом. Подробности — в
> [документации](https://AlexeyShalaev.github.io/vpn-hub/deploy/).

## Запуск (dev)

```sh
make db-up          # Postgres в docker на :5433
make install        # uv sync (backend) + npm install (frontend)
make front-build    # собрать React → статика backend
make run            # backend на :8000 (миграции на старте)
# либо отдельно фронт:  make front-dev   (Vite :3000, proxy /api → :8000)
```

## Разработка

```sh
make check          # ruff lint + format check + mypy (backend)
make test           # pytest (in-memory SQLite, без внешней инфры)
make front-lint     # tsc --noEmit (frontend)
```

## Стек

Python 3.15 · FastAPI (Onion: `api`/`core`/`services`/`infra`) · Dishka · SQLAlchemy 2.0 async +
Alembic · `sqlalchemy-foundation-kit` · React 19 + Vite + TS (отдаётся тем же FastAPI). Реальный
provisioning по SSH (Amnezia/AmneziaWG, OpenVPN, Outline, Xray).

## Структура

| Путь | Что |
|---|---|
| [backend/](backend/) | FastAPI-приложение (`src/vpnhub/`), Alembic-миграции, тесты |
| [frontend/](frontend/) | React + Vite UI (собирается в статику backend) |
| [app/](app/) | приложение: Flutter, ядро на Go вокруг mihomo, службы Android, Windows, macOS и Linux |
| [deploy/](deploy/) | Docker Compose, скрипты установки, Kubernetes-манифесты |
| [docs/](docs/) | сайт документации + research-заметки по provisioning |

## Лицензия

Панель — Apache 2.0, см. [LICENSE](LICENSE). Приложение в папке [app/](app/) — GPL-3.0, см. [app/LICENSE](app/LICENSE).
