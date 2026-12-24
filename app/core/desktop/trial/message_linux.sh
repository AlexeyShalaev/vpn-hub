#!/bin/bash
# The messages of a desktop, which the machines of GitHub do not have.
#   message_linux.sh around COMMAND    runs the command with a place for icons and messages
#   message_linux.sh button NAME TEXT  saves a picture of the screen and clicks the button of the message
set -eu
if [ "$1" = around ]; then
  python3 panel.py &
  panel=$!
  daemon=$(dpkg -L notification-daemon | grep -E '/notification-daemon$' | while read -r file; do [ ! -x "$file" ] || [ -d "$file" ] || echo "$file"; done)
  "$daemon" &
  trap 'kill $panel $!' EXIT
  sleep 1
  "${@:2}"
  exit
fi
window=
for _ in $(seq 60); do
  window=$(xdotool search --onlyvisible --class notification 2>/dev/null | tail -1 || true)
  [ -z "$window" ] || break
  sleep 0.5
done
sleep 1
import -window root "$SHOTS/$2.png"
eval "$(xdotool getwindowgeometry --shell "$window")"
echo "$X,$Y $WIDTH x $HEIGHT"
# the buttons stand in the lower right corner
right=90
[ "$3" != "Сменить город" ] || right=195
xdotool mousemove $((X + WIDTH - right)) $((Y + HEIGHT - 38)) sleep 0.3 click 1
