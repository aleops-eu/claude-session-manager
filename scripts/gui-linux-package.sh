#!/usr/bin/env bash
# Builds the Linux GUI for the host architecture and packages an AppImage and a .deb.
# Usage: gui-linux-package.sh <version> <amd64|arm64> <outdir>
# Needs libgtk-3-dev and libwebkit2gtk-4.1-dev. The AppImage uses the system WebKitGTK.
set -euo pipefail

version="${1:?usage: gui-linux-package.sh <version> <amd64|arm64> <outdir>}"
arch="${2:?usage: gui-linux-package.sh <version> <amd64|arm64> <outdir>}"
outdir="$(mkdir -p "${3:?usage: gui-linux-package.sh <version> <amd64|arm64> <outdir>}" && cd "$3" && pwd)"
root="$(cd "$(dirname "$0")/.." && pwd)"

# Pinned build tools; the sha256 sums were computed from the release assets.
APPIMAGETOOL_VERSION=1.9.1
RUNTIME_VERSION=20251108
NFPM_VERSION=v2.49.2
case "$arch" in
  amd64)
    appimage_arch=x86_64
    appimagetool_sha=ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0
    runtime_sha=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d ;;
  arm64)
    appimage_arch=aarch64
    appimagetool_sha=f0837e7448a0c1e4e650a93bb3e85802546e60654ef287576f46c71c126a9158
    runtime_sha=00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444 ;;
  *) echo "unsupported arch: $arch" >&2; exit 1 ;;
esac

wails="$("$root/scripts/install-wails.sh" | tail -n1)"
work="$(mktemp -d)"
# Stamp the release version into wails.json for the build, then put the file back.
wails_json="$root/gui/wails.json"
cp "$wails_json" "$work/wails.json.orig"
trap 'cp "$work/wails.json.orig" "$wails_json"; rm -rf "$work"' EXIT
bash "$root/scripts/gui-set-version.sh" "$version"

(cd "$root/gui" && "$wails" build -clean -tags webkit2_41 -platform "linux/$arch" -ldflags "-X main.version=${version#v}")
# wails build -clean removes the tracked placeholder that keeps dist/ in git.
touch "$root/gui/frontend/dist/.gitkeep"
bin="$root/gui/build/bin/csm"

# AppImage
appdir="$work/csm.AppDir"
install -Dm755 "$bin" "$appdir/usr/bin/csm"
install -Dm644 "$root/gui/build/linux/csm.desktop" "$appdir/csm.desktop"
install -Dm644 "$root/gui/build/appicon.png" "$appdir/csm.png"
ln -s usr/bin/csm "$appdir/AppRun"
curl -fsSL "https://github.com/AppImage/appimagetool/releases/download/${APPIMAGETOOL_VERSION}/appimagetool-${appimage_arch}.AppImage" \
  -o "$work/appimagetool"
curl -fsSL "https://github.com/AppImage/type2-runtime/releases/download/${RUNTIME_VERSION}/runtime-${appimage_arch}" \
  -o "$work/runtime"
(cd "$work" && printf '%s  appimagetool\n%s  runtime\n' "$appimagetool_sha" "$runtime_sha" | sha256sum -c -)
chmod +x "$work/appimagetool"
# --appimage-extract-and-run: CI runners have no FUSE.
ARCH="$appimage_arch" "$work/appimagetool" --appimage-extract-and-run --runtime-file "$work/runtime" \
  "$appdir" "$outdir/csm-gui_${version}_linux_${arch}.AppImage"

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
(cd "$work" && go run github.com/goreleaser/nfpm/v2/cmd/nfpm@$NFPM_VERSION package --config nfpm.yaml \
  --packager deb --target "$outdir/csm-gui_${version}_linux_${arch}.deb")
ls -l "$outdir"
