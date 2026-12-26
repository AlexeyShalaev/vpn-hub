#!/bin/bash
# Uses the widgets on the desktop like a person does.
#   widget.sh add NAME 1|2     opens the gallery, saves its picture and adds the small widget or the medium one
#   widget.sh press TEXT       clicks a button of a widget
#   widget.sh see TEXT         waits until a widget says it
#   widget.sh beside           clicks a widget where it has no button
#   widget.sh screen NAME      saves a picture of the screen
#   widget.sh dark yes|no      the look of the whole Mac
#   widget.sh dump             everything that the widgets consist of
set -eu
tool=${TMPDIR:-/tmp}/vpnhub-widget
[ -x "$tool" ] || swiftc widget.swift -o "$tool"
center=com.apple.notificationcenterui
ours=widget-local:io.github.alexeyshalaev.vpnhub
name=${2:-}
case $1 in
  add)
    "$tool" key 53
    "$tool" right 500 560 # the empty desktop
    sleep 2
    "$tool" type Edit # "Edit Widgets…" of the menu
    "$tool" key 36
    sleep 4
    "$tool" press $center Search
    sleep 1
    "$tool" type "VPN Hub"
    sleep 5
    screencapture -x "$SHOTS/$name.png"
    # the picture of the widget is above its name
    place=$("$tool" find $center "VPN Hub, " "$3") || { echo "$place"; exit 1; }
    read -r x y <<<"$place"
    "$tool" left "$x" $((y - 100))
    sleep 3
    "$tool" press $center Done
    sleep 3
    ;;
  press) "$tool" press $ours "$2" ;;
  see) "$tool" find $ours "$2" ;;
  beside)
    read -r x y <<<"$("$tool" find $center $ours)"
    "$tool" left $((x - 20)) $((y - 20))
    ;;
  screen) screencapture -x "$SHOTS/$name.png" ;;
  dark) osascript -e "tell application \"System Events\" to tell appearance preferences to set dark mode to $2" ;;
  dump) "$tool" dump $center ;;
esac
