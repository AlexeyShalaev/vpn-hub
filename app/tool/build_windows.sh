#!/bin/sh
# Builds the installer for Windows into build/windows-setup. Runs on Windows in Git Bash and needs Flutter
# with Visual Studio, Go and Inno Setup 6.
set -eu
cd "$(dirname "$0")/.."
version=$(sed -n 's/^version: \([0-9.]*\).*/\1/p' pubspec.yaml)

flutter build windows --release
build=build/windows/x64/runner/Release
(cd core && CGO_ENABLED=0 go build -trimpath -tags with_gvisor,no_easytier,no_tailscale,no_zerotier \
  -ldflags "-s -w -H windowsgui -X main.version=$version" -o "../$build/vpnhub-service.exe" ./cmd/vpnhub-service)
# not from memory, see core/third_party/sing-tun
cp core/third_party/sing-tun/internal/wintun/amd64/wintun.dll "$build/"
# the command for the terminal has a folder of its own, because the window has the same name
(cd core && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "../$build/cli/vpnhub.exe" ./cmd/vpnhub)

# the C++ library of Microsoft, which a fresh Windows does not have
runtime=$(ls -d "/c/Program Files/Microsoft Visual Studio/"*/*/VC/Redist/MSVC/*/x64/Microsoft.VC*.CRT | tail -1)
cp "$runtime/msvcp140.dll" "$runtime/vcruntime140.dll" "$runtime/vcruntime140_1.dll" "$build/"

MSYS2_ARG_CONV_EXCL='*' "/c/Program Files (x86)/Inno Setup 6/ISCC.exe" /Qp "/DVersion=$version" \
  "/DBuild=$(cygpath -w "$PWD/$build")" 'windows\setup.iss'
ls -l build/windows-setup
