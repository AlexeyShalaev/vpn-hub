#!/bin/sh
# VPN Hub: brings the packages of the server up to date. Runs as a systemd unit of its own, so a dropped
# connection or a restart of the hub cannot stop it half way. The hub reads the status file and restarts the server.
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH LC_ALL=C DEBIAN_FRONTEND=noninteractive APT_LISTCHANGES_FRONTEND=none UCF_FORCE_CONFFOLD=1
export NEEDRESTART_SUSPEND=1 NEEDRESTART_MODE=l
dir=/var/lib/vpnhub
say() { echo "$1" > $dir/update.tmp && mv $dir/update.tmp $dir/update.status; }
fail() { say "error $1"; exit 1; }
free_mb() { df -Pm "$1" | awk 'NR == 2 { print $4 }'; }
apt() { apt-get -q -y -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold "$@"; }

say lists
tries=0
while ! out=$(apt-get -q update 2>&1); do
  echo "$out"
  # another program holds the lists: wait up to 5 minutes; a broken repository is not worth waiting for
  case $out in *"Could not get lock"*) ;; *) break ;; esac
  tries=$((tries + 1)); [ $tries -lt 30 ] || fail busy
  sleep 10
done

say space
running=$(uname -r)
kernel_mb=$(du -cm /boot/vmlinuz-"$running" /boot/initrd.img-"$running" /boot/System.map-"$running" 2>/dev/null | awk 'END { print $1 + 0 }')
need=$((kernel_mb * 2 + 30))
if [ "$(free_mb /boot)" -lt $need ]; then
  # only kernels that apt itself calls unneeded: never the running one or the newest
  old=$(apt-get -s autoremove 2>/dev/null | awk '$1 == "Remv" && $2 ~ /^linux-(image|modules|headers)/ { print $2 }')
  # shellcheck disable=SC2086 # a list of packages
  [ -z "$old" ] || apt purge $old
  [ "$(free_mb /boot)" -ge $need ] || fail boot_space
fi
[ "$(free_mb /var)" -ge 1024 ] && [ "$(free_mb /usr)" -ge 1024 ] || fail disk_space

say packages
dpkg --configure -a --force-confdef --force-confold
apt --with-new-pkgs upgrade || { apt -f install && apt --with-new-pkgs upgrade; } || fail packages
[ -z "$(dpkg --audit)" ] || fail packages

newest=$(find /boot -name 'vmlinuz-*' | sed 's,^/boot/vmlinuz-,,' | sort -V | tail -n 1)
if [ -e "/boot/initrd.img-$running" ] && [ -n "$newest" ] && [ ! -s "/boot/initrd.img-$newest" ]; then fail kernel; fi
systemctl enable docker >/dev/null 2>&1
sync
say ready
