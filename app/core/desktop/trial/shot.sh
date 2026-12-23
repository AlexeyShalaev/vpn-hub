#!/bin/bash
# Clicks in the window of the app ("x,y" from its top left corner, "wheel:n") and saves its picture. The name "none" is for clicks alone.
set -eu
name=$1; shift
frame=$(osascript -e 'tell application "System Events" to tell process "VPN Hub"
  set frontmost to true
  set {x, y} to position of window 1
  set {w, h} to size of window 1
  return (x as text) & " " & y & " " & w & " " & h
end tell')
read -r x y w h <<<"$frame"
for step in "$@"; do
  swift mouse.swift "$x" "$y" "$step" "$w" "$h"
  sleep 1.5
done
[ "$name" != none ] || exit 0
sleep 1.5
screencapture -x -R "$x,$y,$w,$h" "$SHOTS/$name.png"
