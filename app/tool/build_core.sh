#!/bin/sh
# Builds the VPN core for Android into build/core.aar. Needs Go, the Android SDK with an NDK, and JDK 17.
set -eu
cd "$(dirname "$0")/../core"
mkdir -p ../build
export PATH="$PATH:$(go env GOPATH)/bin"
command -v gomobile >/dev/null || go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
# "cmfa" switches on the Android parts of mihomo, "with_gvisor" the network stack used by core.go. The others
# leave out networks that no hub offers (see core/connection.go).
gomobile bind -target="${TARGET:-android/arm64,android/arm}" -androidapi 26 -tags "cmfa,with_gvisor,no_easytier,no_tailscale,no_zerotier" -trimpath \
  -ldflags="-s -w" -o ../build/core.aar .
