#!/bin/sh
# Puts a tested build on the page that people download from:
#   tool/publish.sh android vpn-hub.apk
#   tool/publish.sh linux-arm64-rpm vpn-hub-arm64.rpm
# The hub for a computer has the version of the hub, its files come from the workflow "Hub for a computer" of that tag:
#   tool/publish.sh computer-linux-amd64 vpn-hub-computer-linux-amd64.tar.zst 0.36.0
# The page is the prerelease `app-latest`. Its links never change, only the files behind them, and app.json
# tells the installed apps which version is there. Computers install it themselves when it has a signature: the
# key is outside the repository, in ../.signing or in $UPDATE_KEY. The hubs skip prereleases, so they do not take it for theirs.
set -eu
cd "$(dirname "$0")/.."
system=$1 file=$(realpath "$2")
case $system in
  android) name=vpn-hub.apk ;;
  windows) name=vpn-hub-setup.exe ;;
  macos) name=vpn-hub.pkg ;;
  linux) name=vpn-hub.deb ;; # the names stand in core/desktop/update.go too
  linux-arm64) name=vpn-hub-arm64.deb ;;
  linux-rpm) name=vpn-hub.rpm ;;
  linux-arm64-rpm) name=vpn-hub-arm64.rpm ;;
  computer-windows-amd64 | computer-darwin-arm64 | computer-darwin-amd64 | computer-linux-amd64 | computer-linux-arm64)
    name=vpn-hub-$system.tar.zst ;; # core/athome/install.go
  *) echo "no such system: $system" >&2; exit 1 ;;
esac
case $system in linux* | computer*) # these differ only in the name: a wrong one would get a good signature
  [ "$(basename "$file")" = "$name" ] || { echo "$system needs $name" >&2; exit 1; } ;;
esac
case $system in
  computer*) version=${3:?the version of the hub} ;;
  *) version=$(sed -n 's/^version: \([0-9.]*\).*/\1/p' pubspec.yaml) ;;
esac
repo=$(gh repo view --json nameWithOwner -q .nameWithOwner)
release=$(gh api "repos/$repo/releases/tags/app-latest" -q .id)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

asset() { gh api "repos/$repo/releases/$release/assets" -q ".[] | select(.name == \"$1\") | .id"; }

# the new file is uploaded completely before the old one goes away
replace() {
  cp "$1" "$dir/new-$2"
  gh release upload app-latest "$dir/new-$2" --clobber -R "$repo"
  old=$(asset "$2")
  [ -z "$old" ] || gh api -X DELETE "repos/$repo/releases/assets/$old"
  gh api -X PATCH "repos/$repo/releases/assets/$(asset "new-$2")" -f name="$2" -q .name
}

build=null
if [ "$system" = android ]; then # phones refuse an update with another key, and Gradle takes a debug one when ours is missing
  key=31cfddd59a848606669bc0d3caf1cd870b50fa8309d9dc3457d852ab71bd4ed9
  tools=$(ls -d "${ANDROID_HOME:?}"/build-tools/* | sort -V | tail -1)
  signer=$tools/apksigner
  [ -e "$signer" ] || signer=$signer.bat # on Windows
  "$signer" verify --print-certs "$file" | grep -q "SHA-256 digest: $key" ||
    { echo "$file has the wrong signature" >&2; exit 1; }
fi
if [ "$system" != android ]; then # Android checks the signature of the package itself
  key=${UPDATE_KEY:-$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")/../.signing/updates.key}
  build=$(cd core && go run -tags with_gvisor,no_easytier,no_tailscale,no_zerotier ./cmd/sign-update "$key" "$system" "$version" "$file")
fi

replace "$file" "$name"
old=$(asset app.json)
[ -z "$old" ] && echo '{}' >"$dir/old.json" ||
  gh api -H "Accept: application/octet-stream" "repos/$repo/releases/assets/$old" >"$dir/old.json"
jq --arg system "$system" --arg version "$version" --argjson build "$build" \
  'if $system | startswith("computer") then . else .[$system] = $version end
   | if $build then .builds[$system] = $build else . end' "$dir/old.json" >"$dir/app.json" # the hubs show the versions of the app
replace "$dir/app.json" app.json
cat "$dir/app.json"
shasum -a 256 "$file"
