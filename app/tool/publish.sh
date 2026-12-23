#!/bin/sh
# Puts a tested build on the page that people download from:
#   tool/publish.sh android vpn-hub.apk
# The page is the prerelease `app-latest`. Its links never change, only the files behind them, and app.json
# tells the installed apps which version is there. The hubs skip prereleases, so they do not take it for theirs.
set -eu
cd "$(dirname "$0")/.."
system=$1 file=$2
case $system in
  android) name=vpn-hub.apk ;;
  windows) name=vpn-hub-setup.exe ;;
  macos) name=vpn-hub.pkg ;;
  linux) name=vpn-hub.deb ;;
  *) echo "no such system: $system" >&2; exit 1 ;;
esac
version=$(sed -n 's/^version: \([0-9.]*\).*/\1/p' pubspec.yaml)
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

replace "$file" "$name"
old=$(asset app.json)
[ -z "$old" ] && echo '{}' >"$dir/old.json" ||
  gh api -H "Accept: application/octet-stream" "repos/$repo/releases/assets/$old" >"$dir/old.json"
jq --arg system "$system" --arg version "$version" '.[$system] = $version' "$dir/old.json" >"$dir/app.json"
replace "$dir/app.json" app.json
cat "$dir/app.json"
shasum -a 256 "$file"
