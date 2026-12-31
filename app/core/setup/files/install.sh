#!/usr/bin/env bash
#
# VPN Hub — установщик (Docker Compose).
#
#   Локально попробовать:   curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh | bash
#   VPS с доменом + HTTPS:  curl -fsSL .../install.sh | bash -s -- --domain vpn.example.com
#   VPS без домена + HTTPS: curl -fsSL .../install.sh | sudo bash -s -- --ip auto --install-docker
#   Безопаснее:  скачайте, прочитайте, запустите:
#                curl -fsSL .../install.sh -o install.sh && less install.sh && bash install.sh
#
# Что делает: проверяет Docker + Compose v2, кладёт compose-файлы в каталог установки,
# генерирует .env со случайными секретами, поднимает стек и ждёт готовности панели.
# Повторный запуск С ФЛАГАМИ меняет конфигурацию существующей установки (секреты не трогаются).
#
# Профили (взаимоисключающие; или переменные окружения):
#   --local             панель только на этой машине: 127.0.0.1:8000 (по умолчанию)
#   --lan               доступ по IP без HTTPS: 0.0.0.0:8000     (VPNHUB_LAN=1)
#   --domain DOMAIN     домен + автоматический HTTPS через Caddy (VPNHUB_DOMAIN)
#   --ip ADDR|auto      HTTPS без домена: https://IP:8443        (VPNHUB_IP)
# Модификаторы:
#   --https-port PORT   порт HTTPS: 443 для домена, 8443 для --ip (VPNHUB_HTTPS_PORT)
#   --install-docker    поставить Docker, если его нет (нужен root) (VPNHUB_INSTALL_DOCKER=1)
#   --self-update       кнопка обновления в панели (даёт ей доступ к Docker сервера)
#   --external-db DSN   не поднимать свой Postgres; postgresql+asyncpg://…  (DATABASE_URL)
#   --tag TAG           тег образа: latest / 1.2.3 / 1.2        (VPNHUB_TAG, по умолч. latest)
#   --master-key HEX    свой мастер-ключ (перенос/восстановление; только новая установка)
#   --admin-phone P --admin-password W   создать администратора при старте (строго парой)
#   --base-url URL      публичный адрес вручную                 (VPNHUB_BASE_URL)
#   --http-addr ADDR    куда публиковать порт хоста             (VPNHUB_HTTP_ADDR)
#   --dir PATH          каталог установки            (INSTALL_DIR, по умолч. $HOME/vpn-hub)
#   --ref REF           ветка/тег репозитория         (VPNHUB_REF, по умолч. master)
# Служебные:
#   --no-pull           не тянуть образы заранее (CI/air-gapped)  (VPNHUB_NO_PULL=1)
#   --dry-run           показать действия, ничего не выполняя     (VPNHUB_DRY_RUN=1)
#   --lang ru|en        язык сообщений, по умолчанию как у системы (VPNHUB_LANG)
#   -h | --help         эта справка
set -euo pipefail

# Язык сообщений: --lang ru|en или VPNHUB_LANG, иначе язык системы.
UI_LANG="${VPNHUB_LANG:-${LC_ALL:-${LC_MESSAGES:-${LANG:-en}}}}"
L() { case "$UI_LANG" in ru*) printf '%s' "$1" ;; *) printf '%s' "$2" ;; esac; }

REPO="AlexeyShalaev/vpn-hub"
INSTALL_DIR="${INSTALL_DIR:-$HOME/vpn-hub}"
VPNHUB_REF="${VPNHUB_REF:-master}"
VPNHUB_TAG="${VPNHUB_TAG:-latest}"
VPNHUB_BASE_URL="${VPNHUB_BASE_URL:-}"
VPNHUB_HTTP_ADDR="${VPNHUB_HTTP_ADDR:-}"
DOMAIN="${VPNHUB_DOMAIN:-}"
IP_ADDR="${VPNHUB_IP:-}"
HTTPS_PORT="${VPNHUB_HTTPS_PORT:-}"
INSTALL_DOCKER="${VPNHUB_INSTALL_DOCKER:-0}"
SELF_UPDATE=0
LAN="${VPNHUB_LAN:-0}"
EXTERNAL_DB="${DATABASE_URL:-}"
MASTER_KEY="${VPNHUB_MASTER_KEY:-}"
ADMIN_PHONE="${VPNHUB_ADMIN_PHONE:-}"
ADMIN_PASSWORD="${VPNHUB_ADMIN_PASSWORD:-}"
NO_PULL="${VPNHUB_NO_PULL:-0}"
DRY_RUN="${VPNHUB_DRY_RUN:-0}"

# Явно переданные CLI-флаги: на существующей установке конфигурацию меняют ТОЛЬКО они
# (env-переменные могли «прилипнуть» в профиле шелла — их учитываем лишь при новой установке).
CLI_PROFILE=""      # local | lan | domain | ip — если профиль задан флагом
CLI_TAG=0 CLI_BASE_URL=0 CLI_HTTP_ADDR=0 CLI_ADMIN=0 CLI_EXTERNAL_DB=0 CLI_MASTER_KEY=0 CLI_HTTPS_PORT=0

# ── вывод ─────────────────────────────────────────────────────────────────────
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  C_RED=$'\033[31m'; C_GRN=$'\033[32m'; C_YLW=$'\033[33m'; C_BLU=$'\033[34m'; C_DIM=$'\033[2m'; C_RST=$'\033[0m'
else
  C_RED=; C_GRN=; C_YLW=; C_BLU=; C_DIM=; C_RST=
fi
info()  { printf '%s[ .. ]%s %s\n' "$C_BLU" "$C_RST" "$*"; }
ok()    { printf '%s[ ok ]%s %s\n' "$C_GRN" "$C_RST" "$*"; }
warn()  { printf '%s[warn]%s %s\n' "$C_YLW" "$C_RST" "$*" >&2; }
fatal() { printf '%s[fail]%s %s\n' "$C_RED" "$C_RST" "$*" >&2; exit 1; }

command_exists() { command -v "$@" >/dev/null 2>&1; }

usage() {
  if [ "$(L ru en)" = en ]; then
    cat <<'EOF'
VPN Hub installer (Docker Compose).

  Try it locally:       curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh | bash
  A server with HTTPS:  curl -fsSL .../install.sh | bash -s -- --domain vpn.example.com
  Without a domain:     curl -fsSL .../install.sh | sudo bash -s -- --ip auto --install-docker

It checks Docker and Compose v2, puts the compose files into a folder, creates .env with random secrets, starts
everything and waits for the panel. Run again WITH FLAGS to change the settings; the secrets stay.

Profiles (one of them):
  --local             only this machine: 127.0.0.1:8000 (default)
  --lan               by IP without HTTPS: 0.0.0.0:8000        (VPNHUB_LAN=1)
  --domain DOMAIN     a domain with automatic HTTPS by Caddy   (VPNHUB_DOMAIN)
  --ip ADDR|auto      HTTPS without a domain: https://IP:8443  (VPNHUB_IP)
More:
  --https-port PORT   the port of HTTPS: 443 for a domain, 8443 for --ip  (VPNHUB_HTTPS_PORT)
  --install-docker    install Docker when it is missing, as root  (VPNHUB_INSTALL_DOCKER=1)
  --self-update       the update button of the panel, which gives it access to Docker
  --external-db DSN   use your own Postgres: postgresql+asyncpg://…  (DATABASE_URL)
  --tag TAG           the tag of the image: latest / 1.2.3 / 1.2     (VPNHUB_TAG)
  --master-key HEX    your own master key, for a new installation only
  --admin-phone P --admin-password W   create the administrator at the start (both or none)
  --base-url URL      the public address                       (VPNHUB_BASE_URL)
  --http-addr ADDR    where the host listens                   (VPNHUB_HTTP_ADDR)
  --dir PATH          the folder                               (INSTALL_DIR, default $HOME/vpn-hub)
  --ref REF           the branch or tag of the repository      (VPNHUB_REF, default master)
  --no-pull           do not pull the images                   (VPNHUB_NO_PULL=1)
  --dry-run           show the steps, do nothing               (VPNHUB_DRY_RUN=1)
  --lang ru|en        the language, that of the system by default  (VPNHUB_LANG)
  -h | --help         this text
EOF
  # при `curl … | bash -s -- --help` $0 — это «bash», текст шапки оттуда не достать
  elif [ -f "$0" ] && grep -q 'VPN Hub' <<<"$(head -n 3 "$0" 2>/dev/null)"; then
    sed -n '2,/^set -euo/p' "$0" | sed 's/^# \{0,1\}//; s/^#//' | sed '$d'
  else
    printf 'VPN Hub — установщик. Профили: --local (по умолч.) | --lan | --domain D | --ip ADDR|auto.\n'
    printf 'Прочее: --https-port, --install-docker, --self-update,\n'
    printf '        --external-db DSN, --tag, --master-key, --admin-phone/--admin-password,\n'
    printf '        --base-url, --http-addr, --dir, --ref, --no-pull, --dry-run, --lang ru|en.\n'
    printf 'Полная справка: https://alexeyshalaev.github.io/vpn-hub/deploy/scripts/\n'
  fi
}

# ── разбор аргументов и валидация ввода (ДО каких-либо изменений на диске) ────
one_profile() {
  [ -z "$CLI_PROFILE" ] || fatal "$(L "профили --local/--lan/--domain/--ip взаимоисключающие" "--local, --lan, --domain and --ip exclude each other")"
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --dir)            INSTALL_DIR="$2"; shift 2 ;;
      --ref)            VPNHUB_REF="$2"; shift 2 ;;
      --tag)            VPNHUB_TAG="$2"; CLI_TAG=1; shift 2 ;;
      --local)          one_profile; CLI_PROFILE="local"; shift ;;
      --lan)            one_profile; CLI_PROFILE="lan"; LAN=1; shift ;;
      --domain)         one_profile; CLI_PROFILE="domain"; DOMAIN="$2"; shift 2 ;;
      --ip)             one_profile; CLI_PROFILE="ip"; IP_ADDR="$2"; shift 2 ;;
      --https-port)     HTTPS_PORT="$2"; CLI_HTTPS_PORT=1; shift 2 ;;
      --install-docker) INSTALL_DOCKER=1; shift ;;
      --self-update)    SELF_UPDATE=1; shift ;;
      --external-db)    EXTERNAL_DB="$2"; CLI_EXTERNAL_DB=1; shift 2 ;;
      --master-key)     MASTER_KEY="$2"; CLI_MASTER_KEY=1; shift 2 ;;
      --admin-phone)    ADMIN_PHONE="$2"; CLI_ADMIN=1; shift 2 ;;
      --admin-password) ADMIN_PASSWORD="$2"; CLI_ADMIN=1; shift 2 ;;
      --base-url)       VPNHUB_BASE_URL="$2"; CLI_BASE_URL=1; shift 2 ;;
      --http-addr)      VPNHUB_HTTP_ADDR="$2"; CLI_HTTP_ADDR=1; shift 2 ;;
      --no-pull)        NO_PULL=1; shift ;;
      --dry-run)        DRY_RUN=1; shift ;;
      --lang)           UI_LANG="$2"; shift 2 ;;
      -h|--help)        usage; exit 0 ;;
      *) fatal "$(L "неизвестная опция: $1 (см. --help)" "unknown option: $1 (see --help)")" ;;
    esac
  done

  # env-заданный профиль (для новой установки / cloud-init): домен приоритетнее LAN.
  # На существующей установке plan_config пересчитает профиль из .env — env там не считается.
  if [ -z "$CLI_PROFILE" ]; then
    if [ -n "$DOMAIN" ]; then PROFILE="domain"
    elif [ -n "$IP_ADDR" ]; then PROFILE="ip"
    elif [ "$LAN" = 1 ];  then PROFILE="lan"
    else PROFILE="local"; fi
  else
    PROFILE="$CLI_PROFILE"
  fi
}

sanitize_domain() {
  local d="$1" orig="$1"
  d="${d#http://}"; d="${d#https://}"; d="${d%%/*}"
  d="$(printf '%s' "$d" | tr '[:upper:]' '[:lower:]')"
  [ "$d" != "$orig" ] && warn "$(L "домен нормализован: «${orig}» → «${d}»" "the domain was cleaned up: ${orig} → ${d}")"
  [ "$d" = "vpn.example.com" ] && fatal "$(L "vpn.example.com — пример из документации; укажите ВАШ домен: --domain vpn.мойдомен.ру" "vpn.example.com is the example from the documentation; give YOUR domain: --domain vpn.mydomain.com")"
  grep -Eq '^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$' <<<"$d" \
    || fatal "$(L "«${d}» не похоже на домен (ожидается вид vpn.mydomain.com, без схемы и пути; кириллический домен укажите в punycode: xn--…)" "${d} does not look like a domain (expected: vpn.mydomain.com, without https:// and a path; write other alphabets in punycode: xn--…)")"
  DOMAIN="$d"
}

# Адрес, на который Let's Encrypt выдаст сертификат: публичный IPv4 этой машины.
sanitize_ip() {
  if [ "$IP_ADDR" = auto ]; then
    if [ "$DRY_RUN" = 1 ]; then IP_ADDR="203.0.113.1" # пример из документации: в dry-run сети может не быть
    else
      detect_public_ip || fatal "$(L "не удалось узнать публичный IP этого сервера — укажите его: --ip 203.0.113.7" "the public IP of this server could not be found; give it: --ip 203.0.113.7")"
      IP_ADDR="$PUBLIC_IP"
    fi
  fi
  local part rest="$IP_ADDR" n=0
  [[ "$IP_ADDR" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || fatal "$(L "«${IP_ADDR}» не похоже на IPv4-адрес (ожидается вид 203.0.113.7 или auto)" "${IP_ADDR} does not look like an IPv4 address (expected: 203.0.113.7 or auto)")"
  while [ "$n" -lt 4 ]; do
    part="${rest%%.*}"; rest="${rest#*.}"; n=$((n + 1))
    [ "$part" -le 255 ] || fatal "$(L "«${IP_ADDR}» — не IPv4-адрес" "${IP_ADDR} is not an IPv4 address")"
  done
  case "$IP_ADDR" in
    10.*|127.*|0.*|169.254.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*|100.6[4-9].*|100.[7-9][0-9].*|100.1[01][0-9].*|100.12[0-7].*)
      [ "${VPNHUB_ANY_IP:-0}" = 1 ] || fatal "$(L "${IP_ADDR} — адрес внутренней сети, на него сертификат не выдают. Нужен публичный адрес сервера" "${IP_ADDR} is an address of an inner network, there are no certificates for it. The public address of the server is needed")" ;;
  esac
}

sanitize_https_port() {
  [[ "$HTTPS_PORT" =~ ^[1-9][0-9]{0,4}$ ]] && [ "$HTTPS_PORT" -le 65535 ] && [ "$HTTPS_PORT" != 80 ] \
    || fatal "$(L "--https-port: номер порта от 1 до 65535, кроме 80 (он нужен для сертификата)" "--https-port: a port from 1 to 65535 except 80, which the certificate needs")"
}

normalize_dsn() {
  case "$EXTERNAL_DB" in
    postgresql+asyncpg://*) : ;;
    postgres://*)
      EXTERNAL_DB="postgresql+asyncpg://${EXTERNAL_DB#postgres://}"
      warn "$(L "драйвер DSN переписан: postgres:// → postgresql+asyncpg:// (обязателен для панели)" "the driver of the DSN was changed: postgres:// → postgresql+asyncpg:// (the panel needs it)")" ;;
    postgresql://*)
      EXTERNAL_DB="postgresql+asyncpg://${EXTERNAL_DB#postgresql://}"
      warn "$(L "драйвер DSN переписан: postgresql:// → postgresql+asyncpg:// (обязателен для панели)" "the driver of the DSN was changed: postgresql:// → postgresql+asyncpg:// (the panel needs it)")" ;;
    *) fatal "$(L "DSN внешней БД должен начинаться с postgresql+asyncpg:// (формат: postgresql+asyncpg://user:pass@host:5432/db)" "the DSN of an external database must start with postgresql+asyncpg:// (like postgresql+asyncpg://user:pass@host:5432/db)")" ;;
  esac
  case "$EXTERNAL_DB" in
    *ssl=*) : ;;
    *@localhost*|*@127.0.0.1*|*@host.docker.internal*) : ;;
    *) warn "$(L "в DSN нет ssl= — managed-БД (RDS/Cloud SQL/Neon) обычно требуют ?ssl=require" "the DSN has no ssl=, and managed databases (RDS/Cloud SQL/Neon) usually need ?ssl=require")" ;;
  esac
  case "$EXTERNAL_DB" in
    *" "*) fatal "$(L "DSN содержит пробел — спецсимволы пароля URL-кодируйте (@→%40, :→%3A, /→%2F, пробел→%20)" "the DSN contains a space; encode special characters of the password (@→%40, :→%3A, /→%2F, space→%20)")" ;;
  esac
}

validate_pairs() {
  if [ -n "$ADMIN_PHONE$ADMIN_PASSWORD" ]; then
    { [ -n "$ADMIN_PHONE" ] && [ -n "$ADMIN_PASSWORD" ]; } \
      || fatal "$(L "--admin-phone и --admin-password работают только ПАРОЙ (одиночный телефон скрывает setup-экран, но админа не создаёт)" "--admin-phone and --admin-password work only TOGETHER (a phone alone hides the setup screen but creates no administrator)")"
    case "$ADMIN_PHONE$ADMIN_PASSWORD" in *[\ \"\']*) fatal "$(L "телефон/пароль админа не должны содержать пробелов и кавычек (сложный пароль задайте на setup-экране)" "the phone and the password of the administrator must not contain spaces or quotes (set a complex password on the setup screen)")" ;; esac
    [ "${#ADMIN_PASSWORD}" -ge 8 ] || fatal "$(L "пароль администратора: минимум 8 символов" "the password of the administrator needs at least 8 characters")"
  fi
  if [ -n "$MASTER_KEY" ]; then
    case "$MASTER_KEY" in *[\ \"\'\$]*) fatal "$(L "мастер-ключ не должен содержать пробелов, кавычек и \$" "the master key must not contain spaces, quotes or \$")" ;; esac
    [ "${#MASTER_KEY}" -ge 8 ] || fatal "$(L "мастер-ключ: минимум 8 символов (рекомендуется openssl rand -hex 32)" "the master key needs at least 8 characters (openssl rand -hex 32 is recommended)")"
    [ "${#MASTER_KEY}" -lt 32 ] && warn "$(L "мастер-ключ короче 32 символов — для нового ключа лучше openssl rand -hex 32" "the master key is shorter than 32 characters; for a new one openssl rand -hex 32 is better")"
  fi
  if [ -n "$VPNHUB_HTTP_ADDR" ]; then
    case "$VPNHUB_HTTP_ADDR" in
      *:[0-9]*) : ;;
      *) fatal "$(L "--http-addr ожидает вид host:port, например 127.0.0.1:8000 или 0.0.0.0:9000" "--http-addr expects host:port, for example 127.0.0.1:8000 or 0.0.0.0:9000")" ;;
    esac
  fi
}

# ── платформа и Docker ────────────────────────────────────────────────────────
detect_platform() {
  local arch; arch="$(uname -m)"
  case "$arch" in
    x86_64|amd64|arm64|aarch64) : ;;
    *) warn "$(L "архитектура $arch: образ собран под amd64/arm64, возможна эмуляция" "architecture $arch: the image is built for amd64/arm64, it may be emulated")" ;;
  esac
  case "$(uname -s)" in
    Linux)  : ;;
    Darwin) warn "$(L "macOS — годится для локального теста; прод разворачивайте на Linux" "macOS is fine for a local try; use Linux for a real installation")" ;;
    *)      fatal "$(L "неподдерживаемая ОС. На Windows используйте install.ps1 (или WSL2)" "this system is not supported. On Windows use install.ps1 (or WSL2)")" ;;
  esac
}

# Docker с Compose v2, если чего-то из них нет. Сначала официальный скрипт, а где он не помог — пакеты системы.
install_docker() {
  if command_exists docker && docker compose version >/dev/null 2>&1; then return 0; fi
  [ "$(uname -s)" = Linux ] || fatal "$(L "--install-docker работает только на Linux" "--install-docker works on Linux only")"
  [ "$(id -u)" = 0 ] || fatal "$(L "чтобы поставить Docker, запустите скрипт от root (sudo bash …)" "run the script as root to install Docker (sudo bash …)")"
  if command_exists docker && grep -qi podman <<<"$(docker --version 2>/dev/null)"; then
    fatal "$(L "вместо Docker здесь Podman. Удалите пакет podman-docker и запустите ещё раз" "Podman stands in for Docker here. Remove the package podman-docker and run this again")"
  fi
  info "$(L "Ставлю Docker…" "Installing Docker…")"
  local script; script="$(mktemp)"
  if ! command_exists docker; then
    if { command_exists curl && curl -fsSL --max-time 60 https://get.docker.com -o "$script"; } \
       || { command_exists wget && wget -qO "$script" --timeout=60 https://get.docker.com; }; then
      sh "$script" >&2 || warn "$(L "официальный скрипт не справился, пробую пакеты системы" "the official script has failed, trying the packages of the system")"
    else
      warn "$(L "get.docker.com не открывается, пробую пакеты системы" "get.docker.com does not open, trying the packages of the system")"
    fi
  fi
  rm -f "$script"
  if ! command_exists docker || ! docker compose version >/dev/null 2>&1; then
    if command_exists apt-get; then
      export DEBIAN_FRONTEND=noninteractive
      apt-get -yq update >&2 || true
      command_exists docker || apt-get -yq install docker.io >&2 || true
      # в Ubuntu пакет зовётся docker-compose-v2, у Docker docker-compose-plugin, в Debian 13 docker-compose
      docker compose version >/dev/null 2>&1 || apt-get -yq install docker-compose-plugin >&2 \
        || apt-get -yq install docker-compose-v2 >&2 || apt-get -yq install docker-compose >&2 || true
    elif command_exists dnf; then
      command_exists docker || dnf -yq install moby-engine >&2 || true
      docker compose version >/dev/null 2>&1 || dnf -yq install docker-compose-plugin >&2 || dnf -yq install docker-compose >&2 || true
    fi
  fi
  if command_exists systemctl; then systemctl enable --now docker >&2 || true; fi
  local left=15
  while [ "$left" -gt 0 ] && ! docker info >/dev/null 2>&1; do sleep 1; left=$((left - 1)); done
}

require_docker() {
  # В dry-run живой демон не нужен — показываем шаги без запуска (так CI гоняет скрипт на любой ОС).
  if [ "$DRY_RUN" = 1 ]; then
    command_exists docker || warn "$(L "Docker не найден — dry-run продолжает без него" "Docker was not found; the dry run goes on without it")"
    ok "$(L "dry-run: проверки Docker пропущены" "dry run: the checks of Docker are skipped")"
    return 0
  fi
  [ "$INSTALL_DOCKER" = 1 ] && install_docker
  command_exists docker || fatal "$(L "Docker не найден. Поставьте его флагом --install-docker или сами: https://docs.docker.com/engine/install/" "Docker was not found. Install it with --install-docker or yourself: https://docs.docker.com/engine/install/")"
  docker info >/dev/null 2>&1 || fatal "$(L "демон Docker недоступен (запущен? нужен sudo / группа docker?)" "the Docker daemon does not answer (is it running? is sudo or the docker group needed?)")"
  docker compose version >/dev/null 2>&1 \
    || fatal "$(L "нет плагина Docker Compose v2. Установите: https://docs.docker.com/compose/install/" "the Docker Compose v2 plugin is missing. Install it: https://docs.docker.com/compose/install/")"
  ok "$(L "Docker и Compose на месте (docker compose)" "Docker and Compose are here (docker compose)")"
}

# ── помощники: секреты, сеть, http ────────────────────────────────────────────
gen_secret() {
  if command_exists openssl; then openssl rand -hex 32
  elif [ -r /dev/urandom ]; then LC_ALL=C tr -dc 'a-f0-9' < /dev/urandom | head -c 64; echo
  else fatal "$(L "нет openssl и /dev/urandom — не могу сгенерировать секрет" "neither openssl nor /dev/urandom is here, a secret cannot be generated")"; fi
}

http_get() { # http_get URL  → stdout (пусто/код!=0 при неудаче)
  if command_exists curl; then curl -fsS --max-time 5 "$1" 2>/dev/null
  elif command_exists wget; then wget -qO- --timeout=5 "$1" 2>/dev/null
  else return 1; fi
}

download() { # download URL DEST
  if [ "$DRY_RUN" = 1 ]; then info "$(L "скачал бы $1 → $2" "would download $1 → $2")"; return 0; fi
  if command_exists curl; then
    curl -fsSL "$1" -o "$2" || fatal "$(L "не удалось скачать $1 (нет сети? опечатка в --ref?)" "could not download $1 (no network? a typo in --ref?)")"
  elif command_exists wget; then
    wget -qO "$2" "$1" || { rm -f "$2"; fatal "$(L "не удалось скачать $1 (нет сети? опечатка в --ref?)" "could not download $1 (no network? a typo in --ref?)")"; }
  else fatal "$(L "нужен curl или wget" "curl or wget is needed")"; fi
}

PUBLIC_IP=""
detect_public_ip() {
  [ -n "$PUBLIC_IP" ] && return 0
  local svc ip
  for svc in "https://icanhazip.com" "https://api.ipify.org" "https://checkip.amazonaws.com"; do
    ip="$(http_get "$svc" | tr -d '[:space:]')" || ip=""
    case "$ip" in
      "") continue ;;
      *[!0-9.]*) continue ;;
      *) PUBLIC_IP="$ip"; return 0 ;;
    esac
  done
  return 1
}

port_busy() { # port_busy PORT — 0, если кто-то уже слушает на 127.0.0.1:PORT
  (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null
}

resolve_domain() { # resolve_domain DOMAIN → первый A-адрес или пусто
  if command_exists getent; then getent hosts "$1" 2>/dev/null | awk '{print $1; exit}'
  elif command_exists dig; then dig +short A "$1" 2>/dev/null | awk '/^[0-9.]+$/{print; exit}'
  elif command_exists host; then host -t A "$1" 2>/dev/null | awk '/has address/{print $NF; exit}'
  fi
}

# ── работа с .env: чтение и точечный upsert (без sed — значения с любыми символами) ──
ENV_FILE=""   # задаётся в main
env_get() { # env_get KEY → значение (последнее вхождение) или пусто
  [ -f "$ENV_FILE" ] || return 0
  grep -E "^$1=" "$ENV_FILE" 2>/dev/null | tail -n1 | cut -d= -f2- || true
}

env_upsert() { # env_upsert KEY VALUE — записывает с печатью диффа «старое → новое»
  local key="$1" val="$2" old tmp shown_old shown_new
  old="$(env_get "$key")"
  [ "$old" = "$val" ] && return 0
  # значения секретов не печатаем (пароли/DSN попали бы в stdout и логи CI)
  case "$key" in
    *PASSWORD*|*_KEY*|*TOKEN*|DATABASE_URL) shown_old="${old:+$(L "(скрыто)" "(hidden)")}"; shown_new="$(L "(обновлено)" "(updated)")" ;;
    *) shown_old="$old"; shown_new="$val" ;;
  esac
  if [ "$DRY_RUN" = 1 ]; then
    info "$(L "записал бы в .env: $key=$shown_new${shown_old:+  (было: $shown_old)}" "would write to .env: $key=$shown_new${shown_old:+  (was: $shown_old)}")"
    return 0
  fi
  tmp="$(mktemp)"
  grep -vE "^${key}=" "$ENV_FILE" > "$tmp" || true
  printf '%s=%s\n' "$key" "$val" >> "$tmp"
  cat "$tmp" > "$ENV_FILE"; rm -f "$tmp"
  if [ -n "$old" ]; then ok "$key: $shown_old → $shown_new"; else ok "$key = $shown_new"; fi
}

escape_env_value() { # $ → $$ (иначе docker compose интерполирует значение при чтении .env)
  printf '%s' "$1" | sed 's/\$/$$/g'
}

# ── compose из каталога установки (.env оттуда же ⇒ COMPOSE_FILE учитывается) ──
compose() {
  if [ "$DRY_RUN" = 1 ]; then
    printf '%s+ (cd %s && docker compose %s)%s\n' "$C_DIM" "$INSTALL_DIR" "$*" "$C_RST"
    return 0
  fi
  ( cd "$INSTALL_DIR" && docker compose --env-file .env "$@" )
}

# ── конфигурация: профиль → файлы и переменные ────────────────────────────────
MAIN_COMPOSE="compose.yaml"
COMPOSE_FILES=""
FRESH=1

plan_config() {
  ENV_FILE="$INSTALL_DIR/.env"
  [ -f "$ENV_FILE" ] && FRESH=0

  if [ "$FRESH" = 0 ]; then
    # Существующая установка: env-переменные «явными» не считаем — сбрасываем всё, что пришло
    # не из CLI-флагов («прилипший» в профиле шелла VPNHUB_DOMAIN не должен молча переключать профиль).
    [ "$CLI_MASTER_KEY" = 1 ]  || MASTER_KEY=""
    [ "$CLI_EXTERNAL_DB" = 1 ] || EXTERNAL_DB=""
    [ "$CLI_ADMIN" = 1 ]       || { ADMIN_PHONE=""; ADMIN_PASSWORD=""; }
    [ "$CLI_BASE_URL" = 1 ]    || VPNHUB_BASE_URL=""
    [ "$CLI_HTTP_ADDR" = 1 ]   || VPNHUB_HTTP_ADDR=""
    if [ -z "$CLI_PROFILE" ]; then
      # профиль существующей установки — строго из .env
      case "$(env_get COMPOSE_FILE)" in
        *caddy*)
          DOMAIN="$(env_get VPNHUB_DOMAIN)"
          if [ "$(env_get VPNHUB_CADDYFILE)" = Caddyfile.ip ]; then PROFILE="ip"; IP_ADDR="$DOMAIN"; else PROFILE="domain"; fi ;;
        *)
          DOMAIN=""
          case "$(env_get VPNHUB_HTTP_ADDR)" in 0.0.0.0:*) PROFILE="lan" ;; *) PROFILE="local" ;; esac
          ;;
      esac
    fi
    # Неизменяемые параметры: громкий отказ вместо молчаливого игнора
    [ "$CLI_MASTER_KEY" = 1 ] && [ "$MASTER_KEY" != "$(env_get VPNHUB_MASTER_KEY)" ] \
      && fatal "$(L "мастер-ключ существующей установки не меняется (это сломает расшифровку секретов). Для переноса на НОВУЮ машину используйте --master-key при чистой установке." "the master key of an existing installation cannot be changed (the secrets could no longer be decrypted). To move to a NEW machine, use --master-key with a clean installation.")"
    if [ "$CLI_EXTERNAL_DB" = 1 ] && [ -z "$(env_get DATABASE_URL)" ]; then
      fatal "$(L "смена БД у существующей установки не поддерживается: данные не переносятся. Снимите .vhb-бэкап, разверните чистую установку с --external-db и восстановитесь из бэкапа." "the database of an existing installation cannot be changed: the data would not move. Make a .vhb backup, make a clean installation with --external-db and restore the backup.")"
    fi
    # Текущее состояние из .env
    [ -n "$(env_get DATABASE_URL)" ] && MAIN_COMPOSE="compose.external-db.yaml"
    # Наследуем legacy-раскладку: старый install.sh сохранял external-файл под именем compose.yaml
    if [ "$MAIN_COMPOSE" = "compose.external-db.yaml" ] && [ ! -f "$INSTALL_DIR/compose.external-db.yaml" ] \
       && [ -z "$(env_get COMPOSE_FILE)" ] && [ -f "$INSTALL_DIR/compose.yaml" ]; then
      info "$(L "существующая установка с внешней БД: обновляю раскладку файлов (compose.external-db.yaml)" "an existing installation with an external database: updating the names of files (compose.external-db.yaml)")"
    fi
  else
    [ -n "$EXTERNAL_DB" ] && MAIN_COMPOSE="compose.external-db.yaml"
  fi

  # Валидации ввода — после сброса «прилипших» env, до каких-либо изменений на диске.
  # Домен из .env существующей установки уже был провалидирован при записи — не трогаем.
  if [ "$FRESH" = 1 ] || [ -n "$CLI_PROFILE" ]; then
    case "$PROFILE" in
      domain) sanitize_domain "$DOMAIN" ;;
      ip)     sanitize_ip; DOMAIN="$IP_ADDR" ;; # дальше отличается только файл Caddy
    esac
  fi
  if [ "$FRESH" = 0 ] && [ "$CLI_HTTPS_PORT" != 1 ]; then
    HTTPS_PORT=""
    [ -n "$CLI_PROFILE" ] || HTTPS_PORT="$(env_get VPNHUB_HTTPS_PORT)" # новый профиль начинает со своего порта
  fi
  if [ -z "$HTTPS_PORT" ]; then
    if [ "$PROFILE" = ip ]; then HTTPS_PORT=8443; else HTTPS_PORT=443; fi # 443 оставляем VPN этого же сервера
  fi
  sanitize_https_port
  [ -n "$EXTERNAL_DB" ] && normalize_dsn
  validate_pairs

  COMPOSE_FILES="$MAIN_COMPOSE"
  # включённое однажды остаётся: повторный запуск не должен отнимать кнопку обновления
  if [ "$FRESH" = 0 ]; then case "$(env_get COMPOSE_FILE)" in *selfupdate*) SELF_UPDATE=1 ;; esac; fi
  [ "$SELF_UPDATE" = 1 ] && COMPOSE_FILES="$COMPOSE_FILES:selfupdate.compose.yaml"
  over_https && COMPOSE_FILES="$COMPOSE_FILES:caddy.compose.yaml"

  # Адреса по профилю (явные --base-url/--http-addr сильнее)
  case "$PROFILE" in
    domain|ip)
      [ -n "$DOMAIN" ] || fatal "$(L "профиль domain без домена (--domain vpn.мойдомен.ру)" "the domain profile has no domain (--domain vpn.mydomain.com)")"
      if [ "$CLI_BASE_URL" != 1 ]; then
        VPNHUB_BASE_URL="https://$DOMAIN"
        [ "$HTTPS_PORT" = 443 ] || VPNHUB_BASE_URL="$VPNHUB_BASE_URL:$HTTPS_PORT"
      fi
      [ "$CLI_HTTP_ADDR" = 1 ] || VPNHUB_HTTP_ADDR="127.0.0.1:8000"
      ;;
    lan)
      [ "$CLI_HTTP_ADDR" = 1 ] || VPNHUB_HTTP_ADDR="0.0.0.0:8000"
      if [ "$CLI_BASE_URL" != 1 ]; then
        if [ "$DRY_RUN" != 1 ] && detect_public_ip; then
          VPNHUB_BASE_URL="http://$PUBLIC_IP:${VPNHUB_HTTP_ADDR##*:}"
        else
          VPNHUB_BASE_URL="http://localhost:${VPNHUB_HTTP_ADDR##*:}"
          [ "$DRY_RUN" = 1 ] || warn "$(L "не удалось определить публичный IP — VPNHUB_BASE_URL укажет на localhost, поправьте при необходимости (--base-url)" "the public IP could not be found; VPNHUB_BASE_URL will point to localhost, change it if needed (--base-url)")"
        fi
      fi
      ;;
    local)
      if [ "$FRESH" = 1 ]; then
        [ "$CLI_HTTP_ADDR" = 1 ] || { [ -n "$VPNHUB_HTTP_ADDR" ] || VPNHUB_HTTP_ADDR="127.0.0.1:8000"; }
        [ "$CLI_BASE_URL" = 1 ]  || { [ -n "$VPNHUB_BASE_URL" ]  || VPNHUB_BASE_URL="http://localhost:${VPNHUB_HTTP_ADDR##*:}"; }
      else
        # переключение на local — только явным флагом
        if [ "$CLI_PROFILE" = "local" ]; then
          [ "$CLI_HTTP_ADDR" = 1 ] || VPNHUB_HTTP_ADDR="127.0.0.1:8000"
          [ "$CLI_BASE_URL" = 1 ]  || VPNHUB_BASE_URL="http://localhost:${VPNHUB_HTTP_ADDR##*:}"
        fi
      fi
      ;;
  esac
}

over_https() { [ "$PROFILE" = domain ] || [ "$PROFILE" = ip ]; }

# ── preflight (только предупреждения; строго ДО записи на диск) ───────────────
preflight() {
  [ "$DRY_RUN" = 1 ] && return 0
  if over_https; then
    detect_public_ip || true
    local resolved=""; [ "$PROFILE" = ip ] || resolved="$(resolve_domain "$DOMAIN")"
    if [ "$PROFILE" = ip ]; then
      if [ -n "$PUBLIC_IP" ] && [ "$PUBLIC_IP" != "$DOMAIN" ]; then
        warn "$(L "в интернете этот сервер виден как $PUBLIC_IP, а не $DOMAIN: сертификат может не прийти" "the internet sees this server as $PUBLIC_IP, not $DOMAIN: the certificate may not come")"
      fi
    elif [ -z "$resolved" ]; then
      warn "$(L "домен $DOMAIN пока не резолвится — Caddy не выпустит сертификат, пока не появится A-запись${PUBLIC_IP:+ → $PUBLIC_IP}" "the domain $DOMAIN does not resolve yet; Caddy gets no certificate until there is an A record${PUBLIC_IP:+ → $PUBLIC_IP}")"
    elif [ -n "$PUBLIC_IP" ] && [ "$resolved" != "$PUBLIC_IP" ]; then
      warn "$(L "домен $DOMAIN резолвится в $resolved, а публичный IP этой машины — $PUBLIC_IP (если домен за Cloudflare-прокси — это нормально)" "the domain $DOMAIN resolves to $resolved, and the public IP of this machine is $PUBLIC_IP (that is fine behind the Cloudflare proxy)")"
    else
      ok "DNS: $DOMAIN → $resolved"
    fi
    # порты Caddy — если наш стек с Caddy уже поднят, они заняты нами, это не ошибка
    local caddy_ours=0
    if [ "$FRESH" = 0 ]; then
      case "$(env_get COMPOSE_FILE)" in *caddy*) caddy_ours=1 ;; esac
    fi
    if [ "$caddy_ours" = 0 ]; then
      local p
      for p in 80 "$HTTPS_PORT"; do
        port_busy "$p" && warn "$(L "порт $p уже занят — Caddy не сможет привязаться. Если там ваш nginx/Traefik, используйте его как прокси (docs → HTTPS и домен), а не --domain" "port $p is already in use, Caddy cannot take it. If it is your nginx or Traefik, use it as the proxy (docs → HTTPS and a domain) instead of --domain")"
      done
    fi
    info "$(L "не забудьте открыть 80 и $HTTPS_PORT на файрволе (пример: ufw allow 80,$HTTPS_PORT/tcp)" "remember to open 80 and $HTTPS_PORT in the firewall (for example: ufw allow 80,$HTTPS_PORT/tcp)")"
  elif [ "$FRESH" = 1 ]; then
    local port="${VPNHUB_HTTP_ADDR##*:}"
    port_busy "$port" && warn "$(L "порт $port уже занят — up может упасть; смените порт: --http-addr 127.0.0.1:9000" "port $port is already in use and the start may fail; take another one: --http-addr 127.0.0.1:9000")"
  fi
  return 0
}

# ── файлы стека ───────────────────────────────────────────────────────────────
caddyfile() { if [ "$PROFILE" = ip ]; then echo Caddyfile.ip; else echo Caddyfile; fi; }

fetch_compose() {
  # VPNHUB_RAW_BASE — переопределение источника файлов (CI/локальная проверка): поддерживает file://
  local raw="${VPNHUB_RAW_BASE:-https://raw.githubusercontent.com/$REPO/$VPNHUB_REF/deploy/compose}"
  if [ "$DRY_RUN" != 1 ]; then mkdir -p "$INSTALL_DIR"; fi
  info "$(L "Скачиваю $MAIN_COMPOSE ($VPNHUB_REF)…" "Downloading $MAIN_COMPOSE ($VPNHUB_REF)…")"
  download "$raw/$MAIN_COMPOSE" "$INSTALL_DIR/$MAIN_COMPOSE"
  if over_https; then
    info "$(L "Скачиваю Caddy-оверлей (автоматический HTTPS)…" "Downloading the Caddy overlay (automatic HTTPS)…")"
    download "$raw/caddy.compose.yaml" "$INSTALL_DIR/caddy.compose.yaml"
    download "$raw/$(caddyfile)"       "$INSTALL_DIR/$(caddyfile)"
  fi
  if [ "$SELF_UPDATE" = 1 ]; then download "$raw/selfupdate.compose.yaml" "$INSTALL_DIR/selfupdate.compose.yaml"; fi
  ok "$(L "файлы стека: $INSTALL_DIR" "the files are in $INSTALL_DIR")"
}

write_env_fresh() {
  if [ "$DRY_RUN" = 1 ]; then
    info "$(L "сгенерировал бы $ENV_FILE с новыми секретами (0600): COMPOSE_FILE=$COMPOSE_FILES, профиль $PROFILE" "would create $ENV_FILE with new secrets (0600): COMPOSE_FILE=$COMPOSE_FILES, profile $PROFILE")"
    return 0
  fi
  ( umask 177; : > "$ENV_FILE" )   # 0600 до записи секретов
  {
    printf '%s\n' "$(L "# Сгенерировано install.sh $(date -u +%FT%TZ). Секретно — держите 0600." "# Created by install.sh $(date -u +%FT%TZ). Secret, keep it 0600.")"
    printf '%s\n' "$(L "# Изменить конфигурацию: повторный запуск install.sh с флагами (--domain/--lan/--local/--tag …)." "# To change the settings, run install.sh again with flags (--domain/--lan/--local/--tag …).")"
    echo "COMPOSE_FILE=$COMPOSE_FILES"
    echo "VPNHUB_MASTER_KEY=${MASTER_KEY:-$(gen_secret)}"
    if [ -n "$EXTERNAL_DB" ]; then
      echo "DATABASE_URL=$(escape_env_value "$EXTERNAL_DB")"
    else
      echo "POSTGRES_PASSWORD=$(gen_secret)"
    fi
    echo "VPNHUB_BASE_URL=$VPNHUB_BASE_URL"
    echo "VPNHUB_HTTP_ADDR=$VPNHUB_HTTP_ADDR"
    echo "VPNHUB_TAG=$VPNHUB_TAG"
    printf '%s\n' "$(L "# Токен доступа к /metrics (Prometheus): Authorization: Bearer <токен>." "# Token for /metrics (Prometheus): Authorization: Bearer <token>.")"
    echo "VPNHUB_METRICS_TOKEN=$(gen_secret)"
    if over_https; then
      echo "VPNHUB_DOMAIN=$DOMAIN"
      echo "VPNHUB_CADDYFILE=$(caddyfile)"
      echo "VPNHUB_HTTPS_PORT=$HTTPS_PORT"
    fi
    if [ "$SELF_UPDATE" = 1 ]; then echo "VPNHUB_UPDATE_TOKEN=$(gen_secret)"; fi
    if [ -n "$ADMIN_PHONE" ]; then
      echo "VPNHUB_ADMIN_PHONE=$ADMIN_PHONE"
      echo "VPNHUB_ADMIN_PASSWORD=$(escape_env_value "$ADMIN_PASSWORD")"
    fi
  } >> "$ENV_FILE"
  chmod 600 "$ENV_FILE"
  ok "$(L "Записал $ENV_FILE (0600) со свежими секретами" "Wrote $ENV_FILE (0600) with fresh secrets")"
}

reconfigure_env() {
  local changed=0
  # Миграция legacy-установок: закрепляем набор файлов в COMPOSE_FILE (update.sh перестанет
  # «разбирать» оверлей). Рукописный Caddy-оверлей без флага --domain усыновляем как есть.
  if [ -z "$(env_get COMPOSE_FILE)" ] && [ "$CLI_PROFILE" = "" ] \
     && [ -f "$INSTALL_DIR/caddy.compose.yaml" ]; then
    COMPOSE_FILES="$MAIN_COMPOSE:caddy.compose.yaml"
    info "$(L "найден Caddy-оверлей без COMPOSE_FILE — закрепляю его в .env (обновления перестанут его терять)" "found a Caddy overlay without COMPOSE_FILE; saving it to .env, so that updates no longer lose it")"
  fi
  env_upsert COMPOSE_FILE "$COMPOSE_FILES"
  if [ "$SELF_UPDATE" = 1 ] && [ -z "$(env_get VPNHUB_UPDATE_TOKEN)" ]; then
    env_upsert VPNHUB_UPDATE_TOKEN "$(gen_secret)"; changed=1
  fi

  if [ -n "$CLI_PROFILE" ]; then
    env_upsert VPNHUB_BASE_URL  "$VPNHUB_BASE_URL"
    env_upsert VPNHUB_HTTP_ADDR "$VPNHUB_HTTP_ADDR"
    changed=1
  elif over_https && [ "$CLI_HTTPS_PORT" = 1 ] && [ "$CLI_BASE_URL" != 1 ]; then
    env_upsert VPNHUB_BASE_URL "$VPNHUB_BASE_URL"; changed=1
  fi
  if over_https && { [ -n "$CLI_PROFILE" ] || [ "$CLI_HTTPS_PORT" = 1 ]; }; then
    env_upsert VPNHUB_DOMAIN "$DOMAIN"
    env_upsert VPNHUB_CADDYFILE "$(caddyfile)"
    env_upsert VPNHUB_HTTPS_PORT "$HTTPS_PORT"
  fi
  [ "$CLI_BASE_URL" = 1 ]  && { env_upsert VPNHUB_BASE_URL  "$VPNHUB_BASE_URL";  changed=1; }
  [ "$CLI_HTTP_ADDR" = 1 ] && { env_upsert VPNHUB_HTTP_ADDR "$VPNHUB_HTTP_ADDR"; changed=1; }
  [ "$CLI_TAG" = 1 ]       && { env_upsert VPNHUB_TAG "$VPNHUB_TAG"; changed=1; }
  # Ротация реквизитов той же внешней БД (смена типа БД отсечена fatal'ом в plan_config)
  [ "$CLI_EXTERNAL_DB" = 1 ] && { env_upsert DATABASE_URL "$(escape_env_value "$EXTERNAL_DB")"; changed=1; }
  if [ "$CLI_ADMIN" = 1 ]; then
    env_upsert VPNHUB_ADMIN_PHONE "$ADMIN_PHONE"
    env_upsert VPNHUB_ADMIN_PASSWORD "$(escape_env_value "$ADMIN_PASSWORD")"
    changed=1
  fi
  if [ "$changed" = 0 ]; then
    ok "$(L ".env уже существует — секреты и настройки сохранены (изменить: повторный запуск с флагами)" ".env already exists, the secrets and settings are kept (to change them, run again with flags)")"
  fi
}

# ── запуск и проверка ─────────────────────────────────────────────────────────
start_stack() {
  if [ "$NO_PULL" != 1 ]; then
    info "$(L "Тяну образы…" "Pulling the images…")"
    compose pull
  fi
  info "$(L "Поднимаю стек…" "Starting…")"
  compose up -d --remove-orphans
  ok "$(L "Контейнеры запущены" "The containers are running")"
}

wait_healthy() {
  local timeout="${VPNHUB_HEALTH_TIMEOUT:-120}"
  [ "$DRY_RUN" = 1 ] && return 0
  [ "$timeout" = 0 ] && return 0
  if ! command_exists curl && ! command_exists wget; then
    info "$(L "нет curl/wget — пропускаю проверку готовности (посмотрите docker compose logs -f app)" "there is no curl or wget, so the panel is not checked (see docker compose logs -f app)")"
    return 0
  fi
  local addr waited=0
  addr="$(env_get VPNHUB_HTTP_ADDR)"
  [ -n "$addr" ] || addr="$VPNHUB_HTTP_ADDR"
  [ -n "$addr" ] || addr="127.0.0.1:8000"
  local port="${addr##*:}" host="${addr%:*}"
  case "$host" in ""|0.0.0.0|"[::]") host="127.0.0.1" ;; esac
  info "$(L "Жду готовности панели (миграции на первом старте занимают до минуты)…" "Waiting for the panel (the first start takes up to a minute)…")"
  while [ "$waited" -lt "$timeout" ]; do
    if http_get "http://$host:$port/healthz" >/dev/null; then
      ok "$(L "Панель отвечает (${waited}s)" "The panel answers (${waited}s)")"
      return 0
    fi
    sleep 3; waited=$((waited + 3))
  done
  warn "$(L "панель не ответила за ${timeout}s — контейнеры оставлены для диагностики" "the panel did not answer within ${timeout}s; the containers are left running so that you can look")"
  warn "$(L "логи:  cd $INSTALL_DIR && docker compose logs -f app" "logs:  cd $INSTALL_DIR && docker compose logs -f app")"
  exit 1
}

# Сертификат приходит через несколько секунд после старта, если снаружи открыт порт 80. Установку он не задерживает
# и не ломает: Caddy попросит его снова сам.
HTTPS_WORKS=false
wait_https() {
  local timeout="${VPNHUB_HTTPS_TIMEOUT:-60}" waited=0
  [ "$DRY_RUN" != 1 ] && over_https && [ "$timeout" != 0 ] || return 0
  # адрес сервера может быть закрыт от него самого, поэтому идём на свой порт, а имя проверяем настоящее
  command_exists curl || return 0
  info "$(L "Жду сертификат HTTPS…" "Waiting for the HTTPS certificate…")"
  while [ "$waited" -lt "$timeout" ]; do
    if curl -fsS --max-time 5 --connect-to "::127.0.0.1:$HTTPS_PORT" "https://$DOMAIN:$HTTPS_PORT/healthz" >/dev/null 2>&1; then
      HTTPS_WORKS=true
      ok "$(L "Сертификат получен, https://$DOMAIN работает" "The certificate is here, https://$DOMAIN works")"
      return 0
    fi
    sleep 3; waited=$((waited + 3))
  done
  warn "$(L "сертификата пока нет. Чаще всего снаружи закрыт порт 80: откройте его на файрволе и у хостера. Подробности: cd $INSTALL_DIR && docker compose logs caddy" "there is no certificate yet. Most often port 80 is closed from outside: open it in the firewall and at the hosting company. More: cd $INSTALL_DIR && docker compose logs caddy")"
}

# ── финальный вывод ───────────────────────────────────────────────────────────
json_escape() { printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'; }

print_next_steps() {
  local url="$VPNHUB_BASE_URL"
  [ "$FRESH" = 0 ] && { url="$(env_get VPNHUB_BASE_URL)"; [ -n "$url" ] || url="$VPNHUB_BASE_URL"; }
  cat <<EOF

${C_GRN}$(L "VPN Hub установлен (профиль: $PROFILE)." "VPN Hub is installed (profile: $PROFILE).")${C_RST}

  $(L "Каталог:" "Folder: ")   $INSTALL_DIR
  $(L "Секреты:" "Secrets:")   $ENV_FILE
  $(L "Адрес:  " "Address:")   $url
EOF
  printf '\n%s⚠ %s%s %s\n  %s\n' "$C_YLW" "$(L "Мастер-ключ:" "The master key:")" "$C_RST" \
    "$(L "скопируйте VPNHUB_MASTER_KEY из .env в менеджер паролей ПРЯМО СЕЙЧАС —" "copy VPNHUB_MASTER_KEY from .env to a password manager RIGHT NOW.")" \
    "$(L "им зашифрованы SSH-доступы и бэкапы, потеря необратима." "It encrypts the SSH access and the backups, and nothing replaces a lost one.")"

  case "$PROFILE" in
    domain)
      cat <<EOF

$(L "Дальше:
  1. DNS: A-запись $DOMAIN → ${PUBLIC_IP:-IP этого сервера} (если ещё нет).
  2. Файрвол: откройте 80 и $HTTPS_PORT (пример: ufw allow 80,$HTTPS_PORT/tcp).
  3. Откройте $url и создайте администратора.
     Сертификат выпускается автоматически после появления DNS-записи." "Next:
  1. DNS: an A record $DOMAIN → ${PUBLIC_IP:-the IP of this server} (if there is none yet).
  2. Firewall: open 80 and $HTTPS_PORT (for example: ufw allow 80,$HTTPS_PORT/tcp).
  3. Open $url and create the administrator.
     The certificate comes by itself as soon as the DNS record is there.")
EOF
      ;;
    ip)
      cat <<EOF

$(L "Дальше:
  1. Файрвол и настройки у хостера: порты 80 и $HTTPS_PORT открыты. 80 нужен для сертификата, он обновляется каждые
     несколько дней сам.
  2. Откройте $url и создайте администратора, если не задали его флагами." "Next:
  1. The firewall and the settings at the hosting company: ports 80 and $HTTPS_PORT are open. The certificate needs 80,
     and it is renewed by itself every few days.
  2. Open $url and create the administrator, unless the flags have done it.")
EOF
      ;;
    lan)
      cat <<EOF

$(L "${C_YLW}⚠ Панель открыта по HTTP без шифрования (0.0.0.0).${C_RST} Это нормально для теста/LAN,
  но не для интернета: для публичного доступа используйте --domain (HTTPS автоматически).

Дальше: откройте $url — первичная настройка (создание администратора)." "${C_YLW}⚠ The panel is open over HTTP without encryption (0.0.0.0).${C_RST} That is fine for a try or a LAN,
  but not for the internet: use --domain there (HTTPS by itself).

Next: open $url and create the administrator.")
EOF
      ;;
    *)
      cat <<EOF

$(L "Дальше: откройте $url — первичная настройка (создание администратора)." "Next: open $url and create the administrator.")
EOF
      if [ -n "${SSH_CONNECTION:-}" ]; then
        local ssh_host; ssh_host="$(printf '%s' "$SSH_CONNECTION" | awk '{print $3}')"
        cat <<EOF

$(L "${C_YLW}⚠ Вы установили панель по SSH: порт слушает только 127.0.0.1 —
  с вашего компьютера адрес не откроется.${C_RST} Варианты:
    - SSH-туннель:      ssh -L 8000:127.0.0.1:8000 ${USER:-root}@${ssh_host:-<сервер>}   # затем http://localhost:8000
    - Домен и HTTPS:    bash install.sh --domain vpn.мойдомен.ру
    - По IP без HTTPS:  bash install.sh --lan   (только для теста)" "${C_YLW}⚠ You have installed the panel over SSH: the port listens on 127.0.0.1 only,
  so the address does not open on your computer.${C_RST} What you can do:
    - An SSH tunnel:         ssh -L 8000:127.0.0.1:8000 ${USER:-root}@${ssh_host:-<server>}   # then http://localhost:8000
    - A domain with HTTPS:   bash install.sh --domain vpn.mydomain.com
    - By IP without HTTPS:   bash install.sh --lan   (only to try)")
EOF
      fi
      ;;
  esac

  cat <<EOF

$(L "Управление (из $INSTALL_DIR):" "To manage it (in $INSTALL_DIR):")
  docker compose ps / logs -f app / down
  $(L "Обновление:" "Update:    ")   curl -fsSL https://raw.githubusercontent.com/$REPO/master/deploy/scripts/update.sh | bash
  $(L "Удаление:  " "Uninstall: ")   curl -fsSL https://raw.githubusercontent.com/$REPO/master/deploy/scripts/uninstall.sh | bash
  $(L "Настройка: " "Settings:  ")   $(L "повторный запуск install.sh с флагами" "run install.sh again with flags") (--domain / --lan / --local / --tag …)
EOF
  # машиночитаемый итог — всегда последней строкой (для оркестрации/marketplace)
  local tag; tag="$(env_get VPNHUB_TAG)"; [ -n "$tag" ] || tag="$VPNHUB_TAG"
  printf '{"url":"%s","dir":"%s","profile":"%s","composeFiles":"%s","tag":"%s","https":%s}\n' \
    "$(json_escape "$url")" "$(json_escape "$INSTALL_DIR")" "$PROFILE" \
    "$(json_escape "$COMPOSE_FILES")" "$(json_escape "$tag")" "$HTTPS_WORKS"
}

main() {
  parse_args "$@"
  detect_platform
  require_docker
  plan_config
  preflight
  fetch_compose
  if [ "$FRESH" = 1 ]; then write_env_fresh; else reconfigure_env; fi
  start_stack
  wait_healthy
  wait_https
  print_next_steps
}

main "$@"
