#!/bin/bash
# Runs TestRPM on Fedora or openSUSE as a person who may use sudo. Next to this file lie trial.test, the two packages and
# trial.key, see app-linux.yml.
set -eu
cd "$(dirname "$0")"
if command -v dnf >/dev/null; then
  sudo dnf install -yq xorg-x11-server-Xvfb openbox xdotool wmctrl ImageMagick dbus-daemon bind-utils nftables procps-ng iproute
else
  sudo zypper --non-interactive --quiet install xorg-x11-server-Xvfb openbox xdotool wmctrl ImageMagick dbus-1-daemon bind-utils \
    nftables procps iproute2 curl desktop-file-utils shared-mime-info
fi
export DISPLAY=:9 LANG=C.UTF-8 SHOTS=$PWD/shots OLD=$PWD/old.rpm SETUP=$PWD/new.rpm TRIAL_KEY=$PWD/trial.key
mkdir -p "$SHOTS"
Xvfb :9 -screen 0 1280x1000x24 >/dev/null 2>&1 &
sleep 2
openbox >/dev/null 2>&1 &
code=0
dbus-run-session -- ./trial.test -test.v -test.timeout=15m '-test.run=^TestRPM$' || code=$?
sudo journalctl --no-pager -b _TRANSPORT=audit 2>/dev/null | grep -i 'denied.*vpn' || true # what SELinux has refused
exit $code
