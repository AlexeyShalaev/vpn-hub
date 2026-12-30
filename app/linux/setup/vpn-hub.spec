# The package for Fedora and openSUSE, see tool/pack_rpm.sh. The .deb has the same files and does the same in postinst, prerm
# and postrm.
%global debug_package %{nil}
%global __os_install_post %{nil}
%global _build_id_links none
%global _binary_payload w19.zstdio
# closes the window, but not the command for the terminal: that one may run another one or wait
%define quit for pid in $(pgrep -x 'vpnhub|vpn-hub'); do [ "$(readlink "/proc/$pid/exe")" = /usr/bin/vpnhub ] || kill "$pid" || true; done

Name: vpn-hub
Version: %{app_version}
Release: 1
Summary: VPN with one switch for all servers of your VPN Hub
License: GPL-3.0-only
Group: Productivity/Networking/Security
URL: https://github.com/AlexeyShalaev/vpn-hub
Packager: AlexeyShalaev <75322386+AlexeyShalaev@users.noreply.github.com>
# Fedora and openSUSE call the packages differently, the libraries and programs have the same names in both. Flutter opens
# EGL and GLES when the window starts.
AutoReqProv: no
Requires: libc.so.6(GLIBC_2.34)(64bit)
Requires: libstdc++.so.6()(64bit)
Requires: libgtk-3.so.0()(64bit)
Requires: libEGL.so.1()(64bit)
Requires: libGLESv2.so.2()(64bit)
Requires: libayatana-appindicator3.so.1()(64bit)
Requires: /usr/bin/pgrep
Requires: /usr/bin/xdg-open
Requires: systemd
Recommends: nftables
Recommends: /usr/bin/pkexec

%description
Enter the address of your hub, sign in, and servers and keys appear by themselves.

%install
cp -a %{root}/. %{buildroot}/
mkdir -p %{buildroot}/usr/share/zsh/site-functions %{buildroot}/usr/share/licenses/vpn-hub
mv %{buildroot}/usr/share/zsh/vendor-completions/_vpnhub %{buildroot}/usr/share/zsh/site-functions/
rmdir %{buildroot}/usr/share/zsh/vendor-completions
mv %{buildroot}/usr/share/doc/vpn-hub/copyright %{buildroot}/usr/share/licenses/vpn-hub/LICENSE
rmdir %{buildroot}/usr/share/doc/vpn-hub

%files
%defattr(-,root,root,-)
/opt/vpn-hub
/usr/bin/vpn-hub
/usr/bin/vpnhub
/usr/lib/systemd/system/vpn-hub.service
/usr/lib/systemd/system/vpn-hub-lock.service
/usr/share/applications/io.github.alexeyshalaev.vpnhub.desktop
/usr/share/bash-completion/completions/vpnhub
/usr/share/fish/vendor_completions.d/vpnhub.fish
/usr/share/icons/hicolor/*/apps/io.github.alexeyshalaev.vpnhub.png
%license /usr/share/licenses/vpn-hub
/usr/share/zsh/site-functions/_vpnhub
%config(noreplace) /etc/xdg/autostart/io.github.alexeyshalaev.vpnhub.desktop

# In all of these $1 is how many versions are there afterwards. An update puts the new files next to the old ones first,
# so the VPN goes on until the service starts again in the end, also when the update fails half-way.

%pre
[ "$1" = 1 ] || { %{quit}; }
exit 0

%post
if [ -d /run/systemd/system ]; then
  systemctl daemon-reload
  systemctl enable vpn-hub.service vpn-hub-lock.service
  systemctl restart vpn-hub.service
fi
exit 0

%preun
[ "$1" = 0 ] || exit 0
%{quit}
if [ -d /run/systemd/system ]; then
  systemctl stop vpn-hub.service
  systemctl disable vpn-hub.service vpn-hub-lock.service
fi
exit 0

%postun
[ "$1" = 0 ] || exit 0
# the keys of the VPN do not stay on a computer without the app
rm -rf /var/lib/vpnhub
nft delete table inet vpnhub 2>/dev/null
[ ! -d /run/systemd/system ] || systemctl daemon-reload
exit 0
