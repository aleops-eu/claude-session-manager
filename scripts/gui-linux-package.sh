#!/usr/bin/env bash
# Builds the Linux GUI for the host architecture and packages an AppImage and a .deb.
# Usage: gui-linux-package.sh <version> <amd64|arm64> <outdir>
# Needs libgtk-3-dev and libwebkit2gtk-4.1-dev. The AppImage uses the system WebKitGTK.
set -euo pipefail

version="${1:?usage: gui-linux-package.sh <version> <amd64|arm64> <outdir>}"
arch="${2:?usage: gui-linux-package.sh <version> <amd64|arm64> <outdir>}"
outdir="$(mkdir -p "${3:?usage: gui-linux-package.sh <version> <amd64|arm64> <outdir>}" && cd "$3" && pwd)"
root="$(cd "$(dirname "$0")/.." && pwd)"

case "$arch" in
  amd64) appimage_arch=x86_64 ;;
  arm64) appimage_arch=aarch64 ;;
  *) echo "unsupported arch: $arch" >&2; exit 1 ;;
esac

wails="$("$root/scripts/install-wails.sh" | tail -n1)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

(cd "$root/gui" && "$wails" build -clean -tags webkit2_41 -platform "linux/$arch")
# wails build -clean removes the tracked placeholder that keeps dist/ in git.
touch "$root/gui/frontend/dist/.gitkeep"
bin="$root/gui/build/bin/csm"

# AppImage
appdir="$work/csm.AppDir"
install -Dm755 "$bin" "$appdir/usr/bin/csm"
install -Dm644 "$root/gui/build/linux/csm.desktop" "$appdir/csm.desktop"
install -Dm644 "$root/gui/build/appicon.png" "$appdir/csm.png"
ln -s usr/bin/csm "$appdir/AppRun"
curl -fsSL "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-${appimage_arch}.AppImage" \
  -o "$work/appimagetool"
chmod +x "$work/appimagetool"
# --appimage-extract-and-run: CI runners have no FUSE.
ARCH="$appimage_arch" "$work/appimagetool" --appimage-extract-and-run "$appdir" \
  "$outdir/csm-gui_${version}_linux_${arch}.AppImage"

# .deb: the binary is csm-gui so it does not clash with the CLI package
sed 's/^Exec=csm$/Exec=csm-gui/' "$root/gui/build/linux/csm.desktop" > "$work/csm.desktop"
cat > "$work/nfpm.yaml" <<YAML
name: csm-gui
arch: $arch
platform: linux
version: ${version#v}
section: utils
maintainer: ALeOps
description: Session manager for Claude Code (GUI)
license: MIT
depends:
  - libwebkit2gtk-4.1-0
  - libgtk-3-0
contents:
  - src: $bin
    dst: /usr/bin/csm-gui
    file_info: {mode: 0755}
  - src: $work/csm.desktop
    dst: /usr/share/applications/csm.desktop
  - src: $root/gui/build/appicon.png
    dst: /usr/share/pixmaps/csm.png
YAML
(cd "$work" && go run github.com/goreleaser/nfpm/v2/cmd/nfpm@latest package --config nfpm.yaml \
  --packager deb --target "$outdir/csm-gui_${version}_linux_${arch}.deb")
ls -l "$outdir"
