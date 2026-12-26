#!/bin/bash
# What macOS knows about the widget and what happened around the last click: widget_why.sh NAME
exec > "$SHOTS/$1.txt" 2>&1
id=io.github.alexeyshalaev.vpnhub
pluginkit -m -v -A -D -i $id.widget
sudo tail -30 "/Library/Application Support/VPN Hub/service.log"
sudo log show --last 3m --info --style compact --predicate '
  process == "linkd" OR process == "VPNHubWidget" OR subsystem BEGINSWITH "com.apple.appintents"
  OR subsystem BEGINSWITH "com.apple.chrono"' | tail -6000
