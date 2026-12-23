#!/bin/bash
# Clicks in the window of the app ("x,y" from its top left corner, "wheel:n") and saves its picture. The name "none" is for clicks alone.
set -eu
name=$1; shift
window=$(xdotool search --onlyvisible --name '^VPN Hub$' | tail -1)
xdotool windowactivate --sync "$window"
for step in "$@"; do
  case $step in
    wheel:*) xdotool mousemove --window "$window" 170 400 click --repeat 20 --delay 40 5 ;;
    *) xdotool mousemove --window "$window" "${step%,*}" "${step#*,}" sleep 0.1 click 1 ;;
  esac
  sleep 1.5
done
[ "$name" != none ] || exit 0
sleep 1.5
timeout 20 import -window "$window" "$SHOTS/$name.png"
