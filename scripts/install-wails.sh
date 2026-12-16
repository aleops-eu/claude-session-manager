#!/usr/bin/env bash
# Builds the Wails v2.13.0 CLI with a newer golang.org/x/tools into bin/wails.
# The stock CLI cannot type-check against Go 1.27 ("package context without
# types"). Does not touch ~/go/bin/wails. Idempotent.
set -euo pipefail

WAILS_VERSION=v2.13.0
TOOLS_VERSION=v0.52.0

root="$(cd "$(dirname "$0")/.." && pwd)"
out="$root/bin/wails$(go env GOEXE)"
stamp="$out.version"
want="wails $WAILS_VERSION tools $TOOLS_VERSION"

if [ -x "$out" ] && [ "$(cat "$stamp" 2>/dev/null)" = "$want" ]; then
  echo "$out"
  exit 0
fi

tmp="$(mktemp -d)"
trap 'chmod -R u+w "$tmp" 2>/dev/null; rm -rf "$tmp"' EXIT

(cd "$tmp" && GOFLAGS=-mod=mod go mod download "github.com/wailsapp/wails/v2@$WAILS_VERSION" >/dev/null)
src="$(go env GOMODCACHE)/github.com/wailsapp/wails/v2@$WAILS_VERSION"
# On Windows (git-bash) go prints a C:\ path; convert it for the shell tools.
if command -v cygpath >/dev/null 2>&1; then src="$(cygpath -u "$src")"; fi
[ -d "$src" ] || { echo "cannot download wails $WAILS_VERSION" >&2; exit 1; }

cp -R "$src" "$tmp/wails"
chmod -R u+w "$tmp/wails"
cd "$tmp/wails"
go get "golang.org/x/tools@$TOOLS_VERSION"
go mod tidy
mkdir -p "$root/bin"
go build -o "$out" ./cmd/wails
echo "$want" > "$stamp"
echo "$out"
