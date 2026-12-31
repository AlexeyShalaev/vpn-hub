#!/bin/bash
# Sets up the hub on this server. It works on its own: the app that has started it may be closed. What has been done is in
# the file steps, everything that was said is in the file log. Running it again goes on from the same place.
# shellcheck disable=SC1091,SC2154 # the names come from the file wish
set -uo pipefail
umask 077
export HOME=/root LC_ALL=C DEBIAN_FRONTEND=noninteractive
here=/var/lib/vpnhub-setup hub=/root/vpn-hub
cd "$here" || exit 1
. ./wish # what the app wants
echo $$ >pid

step() { printf '%s\n' "$*" >>steps; }
stop() { step "$1 fail"; exit 1; }
has() { command -v "$1" >/dev/null 2>&1; }

again=0; grep -qs '^https fail' steps && again=1
: >steps

# ── the server itself ──
step server run

# a new server installs its own updates first
printf 'DPkg::Lock::Timeout "600";\n' >apt.conf
export APT_CONFIG=$here/apt.conf
busy() {
  local file inode
  for file in /var/lib/dpkg/lock-frontend /var/lib/dpkg/lock /var/lib/apt/lists/lock; do
    inode=$(stat -c %i "$file" 2>/dev/null) && grep -q ":$inode " /proc/locks && return 0
  done
  return 1
}
left=120
while busy && [ $left -gt 0 ]; do
  [ $left = 120 ] && step server wait
  sleep 5; left=$((left - 1))
done
step server run
if has dpkg; then dpkg --configure -a --force-confdef --force-confold; fi # an installation that was cut off

amount() { awk -v name="$1:" '$1 == name {print int($2 / 1024)}' /proc/meminfo; }
if [ "$(amount MemTotal)" -lt 1500 ] && [ "$(amount SwapTotal)" -lt 512 ] && [ ! -e /swapfile ]; then
  # some kinds of servers have no right to this
  if { fallocate -l 1G /swapfile || dd if=/dev/zero of=/swapfile bs=1M count=1024; } && mkswap /swapfile && swapon /swapfile; then
    echo '/swapfile none swap sw 0 0' >>/etc/fstab
  else
    rm -f /swapfile
  fi
fi

for one in curl openssl; do
  has $one && continue
  if has apt-get; then apt-get -yq update; apt-get -yq install $one ca-certificates
  elif has dnf; then dnf -yq install $one
  else yum -yq install $one; fi
done
has curl || stop server

# the person has agreed to this
for one in ${free:-}; do systemctl disable --now "$one"; done

# the hub comes in with a key of its own, so a new password does not stop it
[ -f key.pub ] || ssh-keygen -q -t ed25519 -N '' -C vpn-hub -f key || stop server
allow() { # allow USER: the key opens the server for this user
  local home folder
  home=$(getent passwd "$1" | cut -d: -f6); folder=$home/.ssh
  [ -d "$folder" ] || install -d -m 700 -o "$1" -g "$(id -gn "$1")" "$folder" || return 1
  [ -s "$folder/authorized_keys" ] && [ -n "$(tail -c 1 "$folder/authorized_keys")" ] && echo >>"$folder/authorized_keys"
  grep -qsF "$(cut -d' ' -f2 key.pub)" "$folder/authorized_keys" || cat key.pub >>"$folder/authorized_keys"
  chown "$1:" "$folder/authorized_keys"; chmod 600 "$folder/authorized_keys"
  has restorecon && restorecon -R "$folder"
  return 0
}
user=root
rules=$(sshd -T 2>/dev/null || /usr/sbin/sshd -T 2>/dev/null)
if [ "$login" != root ] && grep -qiE '^(permitrootlogin (no|forced-commands-only)|allowusers |allowgroups |denyusers |denygroups )' <<<"$rules"; then
  # root may not come in here, so the hub comes in as the same user and needs the rights without a password
  user=$login
  sudo -u "$user" sudo -n true 2>/dev/null || { echo "$user ALL=(ALL) NOPASSWD:ALL" >/etc/sudoers.d/vpnhub; chmod 440 /etc/sudoers.d/vpnhub; }
fi
allow "$user" || stop server
step server ok

# ── Docker and the hub ──
step docker run
if [ -n "${mirror:-}" ] && [ ! -e /etc/docker/daemon.json ]; then
  mkdir -p /etc/docker; printf '{"registry-mirrors": ["%s"]}\n' "$mirror" >/etc/docker/daemon.json
  chmod 644 /etc/docker/daemon.json
  if has docker; then systemctl restart docker; fi
fi
# not finished the last time: the administrator may have been typed anew
if [ -f $hub/.env ] && grep -q '^VPNHUB_ADMIN_PASSWORD=' $hub/.env; then
  sed -i '/^VPNHUB_ADMIN_PHONE=/d; /^VPNHUB_ADMIN_PASSWORD=/d' $hub/.env
  printf 'VPNHUB_ADMIN_PHONE=%s\nVPNHUB_ADMIN_PASSWORD=%s\n' "$phone" "${password//\$/\$\$}" >>$hub/.env
fi
at=docker; rm -f code
while IFS= read -r said; do
  printf '%s\n' "$said"
  case "$said" in
    *'Docker and Compose are here'*) step docker ok; at=hub; step hub run ;;
  esac
done < <(
  VPNHUB_RAW_BASE="file://$here" VPNHUB_HTTPS_TIMEOUT=0 VPNHUB_HEALTH_TIMEOUT=300 NO_COLOR=1 \
    VPNHUB_ADMIN_PHONE=$phone VPNHUB_ADMIN_PASSWORD=$password \
    bash install.sh --lang en --dir $hub --install-docker --self-update "${place[@]}" --https-port "$port" 2>&1
  echo $? >code
)
[ "$(cat code 2>/dev/null)" = 0 ] || stop $at
step hub ok

inside() { docker exec -i "$(cd $hub && docker compose ps -q app)" "$@"; }
env_of() { sed -n "s/^$1=//p" $hub/.env | tail -n 1; }

# the firewall of the system closes the server from its own containers too
if has ufw && grep -q '^Status: active' <<<"$(ufw status)"; then
  for net in $(docker network inspect vpnhub_default -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}'); do
    case "$net" in *.*) ufw allow from "$net" to any port "$ssh" proto tcp ;; esac
  done
fi

# ── the certificate ──
step https run
where=$(env_of VPNHUB_DOMAIN)
secure() { curl -fsS -m 5 --connect-to "::127.0.0.1:$port" "https://$where:$port/healthz" >/dev/null; }
certificate() { # certificate SECONDS
  local left=$(($1 / 3))
  until secure; do [ $left -gt 0 ] || return 1; sleep 3; left=$((left - 1)); done
}
# after a failure it waits longer and longer, and a new start asks at once
if [ $again = 1 ] && ! secure; then (cd $hub && docker compose restart caddy); fi
if certificate 90; then step https ok; else step https fail; fi

# ── VPN on the same server ──
# finish.py writes the steps "enter", "xray", "awg" and so on
# a hub that has its server already does not need the key, which is gone by then
{ cat plan; echo; cat key 2>/dev/null; :; } | inside env SSH_USER="$user" python -c "$(cat finish.py)" >>steps || exit 1
# from here on the password is only in the head of the person, and the key only in the hub
sed -i '/^VPNHUB_ADMIN_PHONE=/d; /^VPNHUB_ADMIN_PASSWORD=/d' $hub/.env
rm -f wish plan key

grep -q '^https ok' steps || { certificate 9 && step https ok; } || stop end
step end ok
