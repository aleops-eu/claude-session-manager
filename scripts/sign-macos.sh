#!/usr/bin/env bash
# Codesign (Developer ID, hardened runtime) and notarize one macOS binary.
# Called by GoReleaser as a post-build hook: sign-macos.sh <binary> <goos>.
# Skips silently for non-darwin builds or when signing is not configured.
set -euo pipefail

bin="$1"
goos="$2"

[ "$goos" = "darwin" ] || exit 0
if [ -z "${MACOS_SIGN_IDENTITY:-}" ]; then
  echo "sign-macos: MACOS_SIGN_IDENTITY not set, leaving $bin unsigned"
  exit 0
fi
if [ "$(uname -s)" != "Darwin" ]; then
  echo "sign-macos: signing requires a macOS runner" >&2
  exit 1
fi

codesign --force --options runtime --timestamp -s "$MACOS_SIGN_IDENTITY" \
  ${MACOS_SIGN_KEYCHAIN:+--keychain "$MACOS_SIGN_KEYCHAIN"} "$bin"
codesign --verify --strict --verbose=2 "$bin"

# NOTARY_PROFILE is a notarytool keychain profile (in CI: made from the App Store Connect .p8 key).
if [ -n "${NOTARY_PROFILE:-}" ]; then
  zip="$(mktemp -d)/csm.zip"
  ditto -c -k --keepParent "$bin" "$zip"
  # A bare binary can't be stapled; Gatekeeper checks the notarization ticket online.
  xcrun notarytool submit "$zip" --keychain-profile "$NOTARY_PROFILE" --wait --timeout 30m
  rm -f "$zip"
else
  echo "sign-macos: NOTARY_PROFILE not set, $bin is signed but not notarized"
fi
