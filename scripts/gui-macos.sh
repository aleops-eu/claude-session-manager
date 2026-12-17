#!/usr/bin/env bash
# Builds the universal macOS GUI, signs + notarizes + staples the .app, packs it into a DMG,
# then signs + notarizes + staples the DMG. Also writes the .app as a zip (for self-update). Usage: gui-macos.sh <version> <outdir>
# Without MACOS_SIGN_IDENTITY the DMG is built unsigned; without NOTARY_PROFILE it is signed
# but not notarized.
set -euo pipefail

version="${1:?usage: gui-macos.sh <version> <outdir>}"
outdir="$(mkdir -p "${2:?usage: gui-macos.sh <version> <outdir>}" && cd "$2" && pwd)"
root="$(cd "$(dirname "$0")/.." && pwd)"
wails="$("$root/scripts/install-wails.sh" | tail -n1)"
app="$root/gui/build/bin/csm.app"
dmg="$outdir/csm-gui_${version}_macos_universal.dmg"
appzip="$outdir/csm-gui_${version}_macos_universal.zip"
keychain_args=()
[ -z "${MACOS_SIGN_KEYCHAIN:-}" ] || keychain_args=(--keychain "$MACOS_SIGN_KEYCHAIN")

notarize() { # notarize <file>: submit, wait, and print the Apple log when it is not accepted
  local out id status
  out="$(xcrun notarytool submit "$1" --keychain-profile "$NOTARY_PROFILE" --wait --timeout 30m \
    --output-format json)" || true
  echo "$out"
  id="$(printf '%s' "$out" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("id",""))' 2>/dev/null || true)"
  status="$(printf '%s' "$out" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("status",""))' 2>/dev/null || true)"
  if [ "$status" != "Accepted" ]; then
    echo "::error::notarization of $1 finished with status '${status:-unknown}'"
    [ -z "$id" ] || xcrun notarytool log "$id" --keychain-profile "$NOTARY_PROFILE" || true
    exit 1
  fi
}

# Stamp the release version into wails.json for the build, then put the file back.
wails_json="$root/gui/wails.json"
wails_json_backup="$(mktemp)"
cp "$wails_json" "$wails_json_backup"
trap 'cp "$wails_json_backup" "$wails_json"; rm -f "$wails_json_backup"' EXIT
bash "$root/scripts/gui-set-version.sh" "$version"

cd "$root/gui"
"$wails" build -clean -platform darwin/universal -ldflags "-X main.version=${version#v}"
# wails build -clean removes the tracked placeholder that keeps dist/ in git.
touch "$root/gui/frontend/dist/.gitkeep"

if [ -n "${MACOS_SIGN_IDENTITY:-}" ]; then
  codesign --deep --force --options runtime --timestamp -s "$MACOS_SIGN_IDENTITY" \
    ${keychain_args[@]+"${keychain_args[@]}"} "$app"
  codesign --verify --deep --strict --verbose=2 "$app"
  if [ -n "${NOTARY_PROFILE:-}" ]; then
    zip="$(mktemp -d)/csm.zip"
    ditto -c -k --keepParent "$app" "$zip"
    notarize "$zip"
    rm -f "$zip"
    xcrun stapler staple "$app"
  else
    echo "::warning::NOTARY_PROFILE not set, the app is signed but not notarized"
  fi
else
  echo "::warning::MACOS_SIGN_IDENTITY not set, building an unsigned DMG"
fi

# The app zip is what the in-app updater installs; it is made from the stapled app when signed.
rm -f "$appzip"
ditto -c -k --keepParent "$app" "$appzip"

stage="$(mktemp -d)"
cp -R "$app" "$stage/"
ln -s /Applications "$stage/Applications"
rm -f "$dmg"
hdiutil create -volname csm -srcfolder "$stage" -ov -format UDZO "$dmg"
rm -rf "$stage"

if [ -n "${MACOS_SIGN_IDENTITY:-}" ]; then
  codesign --force --timestamp -s "$MACOS_SIGN_IDENTITY" \
    ${keychain_args[@]+"${keychain_args[@]}"} "$dmg"
  if [ -n "${NOTARY_PROFILE:-}" ]; then
    notarize "$dmg"
    xcrun stapler staple "$dmg"
    xcrun stapler validate "$dmg"
  fi
fi
echo "$dmg"
