#!/bin/sh
# Builds two packages into build/linux-setup, for the processor of this computer (x64 or ARM64): the .deb for Debian, Ubuntu
# and their relatives, the .rpm for Fedora and openSUSE. Needs Debian or Ubuntu with Flutter, Go and: clang cmake ninja-build
# pkg-config libgtk-3-dev libayatana-appindicator3-dev rpm.
# A package built on an old system also works on newer ones, not the other way round.
set -eu
cd "$(dirname "$0")/.."
version=$(sed -n 's/^version: \([0-9.]*\).*/\1/p' pubspec.yaml)
arch=$(dpkg --print-architecture)
case $arch in
  amd64) name=vpn-hub ;;
  arm64) name=vpn-hub-arm64 ;; # the names stand in core/desktop/update.go too
  *) echo "no package for $arch" >&2; exit 1 ;;
esac
id=io.github.alexeyshalaev.vpnhub
root=build/linux-setup/root
rm -rf build/linux-setup
mkdir -p "$root/opt" "$root/etc/xdg/autostart" "$root/usr/bin" "$root/usr/lib/systemd/system" \
  "$root/usr/share/applications" "$root/usr/share/doc/vpn-hub"

flutter build linux --release
cp -r build/linux/*/release/bundle "$root/opt/vpn-hub"
(cd core && CGO_ENABLED=0 go build -trimpath -tags with_gvisor,no_easytier,no_tailscale,no_zerotier \
  -ldflags "-s -w -X main.version=$version" -o "../$root/opt/vpn-hub/vpnhub-service" ./cmd/vpnhub-service)

# vpn-hub opens the window, vpnhub is the command for the terminal
ln -s /opt/vpn-hub/vpnhub "$root/usr/bin/vpn-hub"
(cd core && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "../$root/usr/bin/vpnhub" ./cmd/vpnhub)
for place in bash:bash-completion/completions/vpnhub zsh:zsh/vendor-completions/_vpnhub fish:fish/vendor_completions.d/vpnhub.fish; do
  mkdir -p "$(dirname "$root/usr/share/${place#*:}")"
  "$root/usr/bin/vpnhub" completion "${place%%:*}" >"$root/usr/share/${place#*:}"
done
cp linux/setup/vpn-hub.service linux/setup/vpn-hub-lock.service "$root/usr/lib/systemd/system/"
cp "linux/setup/$id.desktop" "$root/usr/share/applications/"
cp linux/setup/autostart.desktop "$root/etc/xdg/autostart/$id.desktop"
cp LICENSE "$root/usr/share/doc/vpn-hub/copyright"
for size in 32 64 128 256 512; do
  mkdir -p "$root/usr/share/icons/hicolor/${size}x$size/apps"
  cp "macos/Runner/Assets.xcassets/AppIcon.appiconset/app_icon_$size.png" "$root/usr/share/icons/hicolor/${size}x$size/apps/$id.png"
done

# the service must know which package brings its next version, see core/desktop/update.go
echo rpm >"$root/opt/vpn-hub/package"
find "$root" -type d -exec chmod 755 {} +
find "$root" -type f -exec chmod u=rwX,go=rX {} +
chmod 755 "$root/opt/vpn-hub/vpnhub" "$root/opt/vpn-hub/vpnhub-service" "$root/usr/bin/vpnhub"
tool/pack_rpm.sh "$root" "$version" "build/linux-setup/$name.rpm"

echo deb >"$root/opt/vpn-hub/package"
mkdir "$root/DEBIAN"
cp linux/setup/postinst linux/setup/prerm linux/setup/postrm "$root/DEBIAN/"
chmod 755 "$root/DEBIAN" "$root/DEBIAN/"*
# libegl1 and libgles2 are opened by Flutter when the window starts, so ldd does not name them
cat >"$root/DEBIAN/control" <<END
Package: vpn-hub
Version: $version
Architecture: $arch
Section: net
Priority: optional
Maintainer: AlexeyShalaev <75322386+AlexeyShalaev@users.noreply.github.com>
Homepage: https://github.com/AlexeyShalaev/vpn-hub
Installed-Size: $(du -sk "$root" | cut -f1)
Depends: libc6 (>= 2.34), libgtk-3-0, libegl1, libgles2, libstdc++6, libayatana-appindicator3-1, procps, systemd, xdg-utils
Recommends: nftables, pkexec | policykit-1
Description: VPN with one switch for all servers of your VPN Hub
 Enter the address of your hub, sign in, and servers and keys appear by themselves.
END
chmod 644 "$root/DEBIAN/control"
dpkg-deb --root-owner-group --build "$root" "build/linux-setup/$name.deb"
ls -l build/linux-setup/*.deb build/linux-setup/*.rpm
