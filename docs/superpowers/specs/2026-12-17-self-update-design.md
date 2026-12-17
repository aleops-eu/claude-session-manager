# Self-update — design

## Why
csm is meant for other people. Today they must notice new releases on GitHub
and reinstall by hand, so most will run stale versions. The app (and CLI)
should find a new release and install it on request.

## Goals
- GUI: check GitHub on start (at most once per 24 h, in the background). If a
  newer release exists, show a banner "Version X is available — Update /
  Release notes / Later". Update downloads, verifies, replaces the app and
  restarts it. A setting "Check for updates automatically" (default on) and a
  "Check now" button in Settings → App, which also shows the current version.
- CLI: `csm update` (check, confirm, install; `--check` only reports, exit 0
  if current / 10 if an update exists; `-y` skips the prompt). Other commands
  print a one-line stderr notice at most once per 24 h when a newer version is
  known, only on a TTY, never with `--json`; `CSM_NO_UPDATE_CHECK=1` disables
  the check and the notice.
- Nothing is installed that fails verification (below).

## Non-goals
- Silent background installs (user picked "offer, then one click").
- Updating `.deb` installs (shows a notice + link; package manager's job).
- Pre-release channels: only the latest non-draft, non-prerelease release.
- Downgrades.

## Approaches (decided)
1. **Own `core/update` package shared by CLI and GUI** — chosen. One code path:
   GitHub API → pick asset → download → verify → per-platform install.
2. `go-selfupdate` library — covers single binaries only (CLI); GUI bundles,
   NSIS and AppImage would still need custom code → two mechanisms. Rejected.

## Trust
- Releases gain `checksums.txt.sig` and `checksums-gui.txt.sig`: ed25519
  signatures of the checksum files, made in the release workflow with a
  private key from the secret `UPDATE_SIGNING_KEY`. The public key is compiled
  into csm. An update is installed only if: the signature verifies, the
  asset's sha256 matches its line in the signed file, and (macOS GUI) the new
  `.app` passes `codesign --verify --deep --strict` with Team ID `J33Z27T8GK`.
- If a release has no `.sig` (older releases), it is treated as not
  installable automatically: show "update available" with a link only.
- Downloads only from `api.github.com` / `github.com` /
  `objects.githubusercontent.com` over HTTPS; size cap 200 MB per asset.
- Repo is fixed at build time: `aleops-eu/claude-session-manager`.
- `dev` builds (no version stamped) never check.

## Per-platform install

| Target | Asset | How |
|---|---|---|
| CLI (all OS) | `csm_<v>_<os>_<arch>.tar.gz` / `.zip` | extract `csm`, write next to the running binary, atomic rename over it; Windows: rename running `csm.exe` → `csm.exe.old` first, delete leftovers on next start. If the dir is not writable → error explaining where the binary is and to rerun with permissions. |
| GUI macOS | new `csm-gui_<v>_macos_universal.zip` (`.app`, signed+notarized+stapled; added to release) | extract to a temp dir on the same volume, codesign check, swap the bundle (rename old aside, rename new in, delete old), relaunch via `open -n`, quit. Not writable (e.g. app in `/Applications` owned by another user) → fall back to opening the release page. |
| GUI Windows | `csm-gui_<v>_windows_<arch>_setup.exe` | download to temp, verify, run with `/S`, quit; installer replaces and the app is relaunched by the installer (NSIS script gets a relaunch-after-silent-install step). A portable zip install (exe not under Program Files' installed path) → open release page instead. |
| GUI Linux AppImage | `csm-gui_<v>_linux_<arch>.AppImage` | replace the file at `$APPIMAGE`, chmod +x, exec the new one, quit. |
| GUI Linux .deb | — | notice + release page link. |

Version comparison: semver on the tag without `v`; the GUI gets its version
via `-ldflags -X` like the CLI (today it only has `productVersion`).

## State
`<toolDir>/update.json`: last check time, latest seen version, "skip this
version" for the banner's Later (until a newer one appears). Network errors
are silent in the background check, shown on "Check now" / `csm update`.

## Release workflow changes
- Sign both checksum files (a small Go tool `scripts/signsums` or
  `go run ./internal/tools/signsums`) and upload the `.sig` files.
- gui-macos also uploads the `.app` zip (made with `ditto -c -k --keepParent`
  after stapling) and it is listed in `checksums-gui.txt`.
- The key pair is generated once locally; the user adds the private key as a
  repo secret; the public key is committed.

## Decided after review (my calls)
- Key pair: the plan includes a step where the controller generates it
  locally (private key written to a 0600 file outside the repo, never
  printed); the user adds it as the `UPDATE_SIGNING_KEY` secret before the
  first release with this feature; the public key is committed.
- Rollout: the release that ships the updater (v0.3.0) is installed by hand
  once; it is also the first one with `.sig` files, so v0.3.1+ installs
  automatically. Older releases stay link-only.
- Existing assets keep their names (setup.exe, AppImage, deb already exist);
  the only new asset is the macOS `.app` zip.
- Windows relaunch: the Wails NSIS template gets an
  `IfSilent` → `Exec` of the installed exe on success.
- Test seam: the GitHub API base URL is a package variable overridden only in
  tests (no env override in release builds). Manual tests stamp a version via
  `-ldflags`.

## Left to the builder
HTTP client details, temp-file layout, progress reporting in the banner
(determinate when Content-Length is known), test seams (fake GitHub server,
fake install steps).
