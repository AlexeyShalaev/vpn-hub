#!/bin/sh
# Packs the files that build_linux.sh has laid out:
#   tool/pack_rpm.sh <folder> <version> <file.rpm>
set -eu
root=$(realpath "$1") version=$2 file=$(realpath -m "$3")
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
rpmbuild -bb --quiet --define "_topdir $work" --define "_rpmdir $(dirname "$file")" --define "_rpmfilename $(basename "$file")" \
  --define "root $root" --define "app_version $version" linux/setup/vpn-hub.spec
