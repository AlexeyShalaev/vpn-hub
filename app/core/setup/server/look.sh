#!/bin/sh
# Looks at a server and changes nothing. Every answer is a line name=value.
# shellcheck disable=SC1091
export LC_ALL=C
say() { printf '%s=%s\n' "$1" "$(printf '%s' "$2" | tr '\r\n' '  ')"; }
has() { command -v "$1" >/dev/null 2>&1; }

[ -f /etc/os-release ] && . /etc/os-release
say system "${ID:-}"
say version "${VERSION_ID:-}"
say name "${PRETTY_NAME:-}"
say arch "$(uname -m)"
say memory "$(awk '/^MemTotal/ {print int($2 / 1024)}' /proc/meminfo)"
say swap "$(awk '/^SwapTotal/ {print int($2 / 1024)}' /proc/meminfo)"
say disk "$(df -Pm / | awk 'NR == 2 {print $4}')"
say box "$(systemd-detect-virt 2>/dev/null || { [ -e /proc/vz ] && [ ! -e /proc/bc ] && echo openvz; })"
for one in apt-get dnf yum; do has $one && say packages $one && break; done
for one in bash curl setsid ssh-keygen; do has $one && say "has_$one" 1; done

# who listens; without ss nothing is known, and Docker will tell later
if has ss; then
  say listens 1
  for port in 80 443 8443 9443 10443; do
    ss -Hltnp "sport = :$port" 2>/dev/null | grep -q . || continue
    say "port$port" "$(ss -Hltnp "sport = :$port" 2>/dev/null | sed -n 's/.*users:((\"\([^\"]*\)\".*/\1/p' | head -n 1 | grep . || echo '?')"
  done
fi

if has docker; then
  say docker "$(docker --version 2>/dev/null)"
  docker compose version >/dev/null 2>&1 && say compose 1
  say boxes "$(docker ps --format '{{.Names}}' 2>/dev/null)"
fi
# a hub that somebody has put into another folder has the same names for Docker, so it would be overwritten
folder=/root/vpn-hub
app="$(docker ps -aq --filter label=com.docker.compose.project=vpnhub --filter label=com.docker.compose.service=app 2>/dev/null | head -n 1)"
if [ -n "$app" ]; then
  there="$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' "$app" 2>/dev/null)"
  [ -n "$there" ] && ! [ "$there" -ef $folder ] && folder="$there" && say folder "$folder"
fi
if [ -f "$folder/.env" ]; then
  say hub "$(sed -n 's/^VPNHUB_BASE_URL=//p' "$folder/.env" | tail -n 1)"
  [ "$(docker inspect -f '{{.State.Running}}' "$app" 2>/dev/null)" = true ] && say works 1
elif docker volume inspect vpnhub_pgdata >/dev/null 2>&1; then
  say left 1
fi
if [ -f /var/lib/vpnhub-setup/steps ]; then
  say begun "$(tail -n 1 /var/lib/vpnhub-setup/steps)"
  [ -f /var/lib/vpnhub-setup/seen ] && say seen 1
  [ -f /var/lib/vpnhub-setup/moving ] && say sent "$(cat /var/lib/vpnhub-setup/moving)"
fi

# what opens from there: some countries and hosting companies close one of these. 401 is the usual answer of a registry
if has curl; then
  reach() { say "$1" "$(curl -4 -s -o /dev/null -m 10 -w '%{http_code}' "$2")"; }
  reach ghcr https://ghcr.io/v2/ &
  reach dockerhub https://registry-1.docker.io/v2/ &
  reach spare https://mirror.gcr.io/v2/ &
  reach certificates https://acme-v02.api.letsencrypt.org/directory &
  trace="$(curl -4 -s -m 10 https://www.cloudflare.com/cdn-cgi/trace)"
  wait
  say country "$(printf '%s\n' "$trace" | sed -n 's/^loc=//p')"
fi
say end 1
