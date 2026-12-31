#!/usr/bin/env bash
#
# VPN Hub — обновление (Docker Compose). Тянет новый образ и пересоздаёт контейнеры.
# .env и тома (БД, бэкапы) НЕ трогаются.
#
#   curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/update.sh | bash
#
# Опции:
#   --dir PATH   каталог установки   (INSTALL_DIR, по умолч. $HOME/vpn-hub)
#   --tag TAG    переключить тег образа (запишет VPNHUB_TAG в .env)
#   --no-pull    не тянуть образы (CI/air-gapped) — только пересоздать контейнеры
#   --lang ru|en язык сообщений, по умолчанию как у системы
#   -h|--help
set -euo pipefail

# Язык сообщений: --lang ru|en или VPNHUB_LANG, иначе язык системы.
UI_LANG="${VPNHUB_LANG:-${LC_ALL:-${LC_MESSAGES:-${LANG:-en}}}}"
L() { case "$UI_LANG" in ru*) printf '%s' "$1" ;; *) printf '%s' "$2" ;; esac; }

INSTALL_DIR="${INSTALL_DIR:-$HOME/vpn-hub}"
NEW_TAG=""
NO_PULL="${VPNHUB_NO_PULL:-0}"

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  C_GRN=$'\033[32m'; C_YLW=$'\033[33m'; C_BLU=$'\033[34m'; C_RED=$'\033[31m'; C_RST=$'\033[0m'
else C_GRN=; C_YLW=; C_BLU=; C_RED=; C_RST=; fi
info()  { printf '%s[ .. ]%s %s\n' "$C_BLU" "$C_RST" "$*"; }
ok()    { printf '%s[ ok ]%s %s\n' "$C_GRN" "$C_RST" "$*"; }
fatal() { printf '%s[fail]%s %s\n' "$C_RED" "$C_RST" "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --dir) INSTALL_DIR="$2"; shift 2 ;;
    --tag) NEW_TAG="$2"; shift 2 ;;
    --no-pull) NO_PULL=1; shift ;;
    --lang) UI_LANG="$2"; shift 2 ;;
    -h|--help) if [ "$(L ru en)" = en ]; then
                 printf 'VPN Hub: update. It pulls the new image and recreates the containers; .env and the data stay.\nFlags: --dir PATH, --tag TAG, --no-pull, --lang ru|en.\n'
               elif [ -f "$0" ] && grep -q 'VPN Hub' <<<"$(head -n3 "$0" 2>/dev/null)"; then
                 sed -n '2,/^set -euo/p' "$0" | sed 's/^# \{0,1\}//; s/^#//' | sed '$d'
               else
                 printf 'VPN Hub — обновление. Флаги: --dir PATH, --tag TAG, --no-pull.\n'
               fi; exit 0 ;;
    *) fatal "$(L "неизвестная опция: $1" "unknown option: $1")" ;;
  esac
done

main() {
  command -v docker >/dev/null 2>&1 || fatal "$(L "Docker не найден" "Docker was not found")"
  docker compose version >/dev/null 2>&1 || fatal "$(L "нет Docker Compose v2" "Docker Compose v2 is missing")"
  [ -f "$INSTALL_DIR/.env" ] || fatal "$(L "нет $INSTALL_DIR/.env (установлено ли сюда? задайте --dir)" "there is no $INSTALL_DIR/.env (is it installed there? give --dir)")"

  # Набор compose-файлов задаёт COMPOSE_FILE в .env (пишется install.sh); её отсутствие —
  # legacy-раскладка с одним compose.yaml.
  local compose_file
  compose_file="$(grep -E '^COMPOSE_FILE=' "$INSTALL_DIR/.env" | tail -n1 | cut -d= -f2- || true)"
  local first_file="${compose_file%%:*}"; [ -n "$first_file" ] || first_file="compose.yaml"
  [ -f "$INSTALL_DIR/$first_file" ] || fatal "$(L "нет $INSTALL_DIR/$first_file (установлено ли сюда? задайте --dir)" "there is no $INSTALL_DIR/$first_file (is it installed there? give --dir)")"

  if [ -z "$compose_file" ] && [ -f "$INSTALL_DIR/caddy.compose.yaml" ]; then
    printf '%s[warn]%s %s\n' "$C_YLW" "$C_RST" \
      "$(L "найден Caddy-оверлей, но COMPOSE_FILE в .env не задан — это обновление пересоздаст app БЕЗ Caddy-настроек." "there is a Caddy overlay, but no COMPOSE_FILE in .env: this update will recreate the app WITHOUT the Caddy settings.")" >&2
    printf '%s[warn]%s %s  COMPOSE_FILE=compose.yaml:caddy.compose.yaml\n' "$C_YLW" "$C_RST" \
      "$(L "закрепите оверлей одной строкой в $INSTALL_DIR/.env:" "keep the overlay with one line in $INSTALL_DIR/.env:")" >&2
  fi

  local DC="docker compose"

  if [ -n "$NEW_TAG" ]; then
    info "$(L "Переключаю тег образа на ${NEW_TAG}…" "Changing the tag of the image to ${NEW_TAG}…")"
    # без sed: разделители в значении (|, /) не должны ломать запись
    tmp="$(mktemp)"
    grep -vE '^VPNHUB_TAG=' "$INSTALL_DIR/.env" > "$tmp" || true
    printf 'VPNHUB_TAG=%s\n' "$NEW_TAG" >> "$tmp"
    cat "$tmp" > "$INSTALL_DIR/.env"; rm -f "$tmp"
  fi

  info "$(L "⚠ Рекомендуется сделать бэкап БД перед обновлением (админка → Резервные копии)." "⚠ Better make a backup before an update (the panel → Backups).")"
  if [ "$NO_PULL" != 1 ]; then
    info "$(L "Тяну новые образы…" "Pulling the new images…")"
    ( cd "$INSTALL_DIR" && $DC --env-file .env pull )
  fi
  info "$(L "Пересоздаю изменившиеся контейнеры (миграции накатятся на старте под advisory-lock)…" "Recreating the containers that have changed (the database is updated at the start)…")"
  ( cd "$INSTALL_DIR" && $DC --env-file .env up -d )
  docker image prune -f >/dev/null 2>&1 || true
  ok "$(L "Обновление завершено. Статус:" "Updated. The state:")"
  ( cd "$INSTALL_DIR" && $DC ps )
}

main "$@"
