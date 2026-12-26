#!/bin/sh
# Builds the installer for the Mac into build/macos-setup. Needs a Mac with Flutter, Xcode and Go.
set -eu
cd "$(dirname "$0")/.."
version=$(sed -n 's/^version: \([0-9.]*\).*/\1/p' pubspec.yaml)
id=io.github.alexeyshalaev.vpnhub
root=build/macos-setup/root
rm -rf build/macos-setup
mkdir -p "$root/Applications" "$root/Library/LaunchDaemons" "$root/Library/LaunchAgents" "$root/Library/PrivilegedHelperTools"

flutter build macos --release
app="$root/Applications/VPN Hub.app"
ditto "build/macos/Build/Products/Release/VPN Hub.app" "$app"

# the widget, for macOS 14 and newer
xcodebuild -quiet -project macos/Widget/Widget.xcodeproj -target VPNHubWidget -configuration Release \
  SYMROOT="$PWD/build/macos-setup/widget" OBJROOT="$PWD/build/macos-setup/widget/parts" \
  MARKETING_VERSION="$version" CURRENT_PROJECT_VERSION="$(sed -n 's/^version: .*+//p' pubspec.yaml)" build
mkdir -p "$app/Contents/PlugIns"
ditto build/macos-setup/widget/Release/VPNHubWidget.appex "$app/Contents/PlugIns/VPNHubWidget.appex"

# macOS 27.2 kills every program whose file name ends with .service before it starts
service="$root/Library/PrivilegedHelperTools/vpn-hub-service"
for arch in arm64 amd64; do
  (cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath \
    -tags with_gvisor,no_easytier,no_tailscale,no_zerotier \
    -ldflags "-s -w -X main.version=$version" -o "../build/macos-setup/$arch" ./cmd/vpnhub-service)
  (cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "../build/macos-setup/cli-$arch" ./cmd/vpnhub)
done
lipo -create build/macos-setup/arm64 build/macos-setup/amd64 -output "$service"
codesign --force --sign - --identifier "$id.service" "$service"
cp "$service" "$app/Contents/MacOS/vpnhub-service" # the helper between the window and the service
codesign --force --sign - --identifier "$id.bridge" "$app/Contents/MacOS/vpnhub-service"
# the command for the terminal, macos/setup/scripts/postinstall puts it into the PATH
lipo -create build/macos-setup/cli-arm64 build/macos-setup/cli-amd64 -output "$app/Contents/MacOS/vpnhub"
codesign --force --sign - --identifier "$id.cli" "$app/Contents/MacOS/vpnhub"
codesign --force --sign - --preserve-metadata=entitlements "$app"
codesign --verify --deep --strict "$app"

cp "macos/setup/$id.service.plist" "$root/Library/LaunchDaemons/"
cp "macos/setup/$id.tray.plist" "$root/Library/LaunchAgents/"
if find "$root" -type f -name '*.service' -perm +111 | grep .; then
  echo "macOS does not run a program with such a name" >&2
  exit 1
fi
mkdir build/macos-setup/parts
pkgbuild --root "$root" --component-plist macos/setup/components.plist --scripts macos/setup/scripts \
  --identifier "$id" --version "$version" --ownership recommended build/macos-setup/parts/vpn-hub.pkg
productbuild --distribution macos/setup/distribution.xml --package-path build/macos-setup/parts \
  build/macos-setup/vpn-hub.pkg
ls -l build/macos-setup/*.pkg
