#!/bin/bash
# Uses what is in the menu bar like a person does.
#   menu.sh pick NAME LINE     opens the menu of the icon, saves a picture of the screen and clicks the line
#   menu.sh button NAME TEXT   saves a picture of the screen and clicks the button of a message
#   menu.sh press              Control+Option+V
#   menu.sh hold               is another program that has these keys
#   menu.sh screen NAME        saves a picture of the screen
#   menu.sh loud               lets messages appear: the machines of GitHub are told to show none
#   menu.sh quiet              stops that: other messages would lie over the window in the big trial
#   menu.sh allow              answers macOS, which asks at the first message of the app
set -eu
tool=${TMPDIR:-/tmp}/vpnhub-menu
[ -x "$tool" ] || swiftc menu.swift -o "$tool"
name=${2:-}
messages=/System/Library/LaunchAgents/com.apple.notificationcenterui.plist
case $1 in
  press) "$tool" press ;;
  loud) launchctl load -w "$messages" && sleep 3 ;;
  quiet) launchctl unload -w "$messages" ;;
  allow) exec bash menu.sh button m-0-allow Allow ;;
  hold) exec "$tool" hold ;;
  screen) screencapture -x "$SHOTS/$name.png" ;;
  pick)
    read -r x y <<<"$(osascript -e 'tell application "System Events" to tell process "VPN Hub"
      set {x, y} to position of menu bar item 1 of last menu bar
      set {w, h} to size of menu bar item 1 of last menu bar
      return (x + w div 2 as text) & " " & (y + h div 2)
    end tell')"
    echo "the icon: $x,$y"
    "$tool" right "$x" "$y"
    sleep 1
    read -r x y <<<"$(osascript - "$3" <<'END'
on run {wanted}
  set seen to ""
  tell application "System Events" to tell process "VPN Hub"
    repeat with one in menu items of menu 1 of menu bar item 1 of last menu bar
      set caption to name of one
      if caption is not missing value and caption is not "" then
        set mark to value of attribute "AXMenuItemMarkChar" of one
        if mark is missing value then set mark to " "
        set seen to seen & mark & caption & linefeed
        if caption is wanted or caption starts with (wanted & tab) then
          set {x, y} to position of one
          set {w, h} to size of one
          set found to (x + w div 2 as text) & " " & (y + h div 2)
        end if
      end if
    end repeat
  end tell
  log seen
  return found
end run
END
)"
    "$tool" move "$x" "$y"
    sleep 0.5
    screencapture -x "$SHOTS/$name.png"
    "$tool" left "$x" "$y"
    ;;
  button) "$tool" button "$3" "$SHOTS/$name.png" ;;
esac
