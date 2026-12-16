#!/usr/bin/env bash
# Writes the numeric part of a release version into gui/wails.json (info.productVersion),
# which feeds the macOS bundle version and the Windows installer/exe metadata.
# Usage: gui-set-version.sh <version>   e.g. 0.2.0-rc.1 -> 0.2.0
# In CI the checkout is throwaway; gui-macos.sh restores the file itself.
set -euo pipefail
version="${1:?usage: gui-set-version.sh <version>}"
numeric="${version#v}"
numeric="${numeric%%-*}"
case "$numeric" in
  [0-9]*.[0-9]*.[0-9]*) ;;
  *) echo "::error::cannot derive x.y.z from version '$version'" >&2; exit 1 ;;
esac
file="$(cd "$(dirname "$0")/.." && pwd)/gui/wails.json"
tmp="$(mktemp)"
sed "s/\"productVersion\": *\"[^\"]*\"/\"productVersion\": \"$numeric\"/" "$file" > "$tmp"
cat "$tmp" > "$file"
rm -f "$tmp"
