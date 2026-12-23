#!/bin/sh
# Builds the VPN core for the iPhone and its simulator into build/Core.xcframework. Needs a Mac with Xcode and Go.
set -eu
cd "$(dirname "$0")/../core"
mkdir -p ../build
export PATH="$PATH:$(go env GOPATH)/bin"
command -v gomobile >/dev/null || go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
rm -rf ../build/Core.xcframework
# the same parts as in build_core.sh; "with_low_memory" makes the buffers smaller, because iOS ends a VPN at about 50 MB
gomobile bind -target="${TARGET:-ios/arm64,iossimulator/arm64}" -iosversion 15.0 -trimpath -ldflags="-s -w" \
  -tags "with_gvisor,no_easytier,no_tailscale,no_zerotier,with_low_memory" -o ../build/Core.xcframework ./iphone
