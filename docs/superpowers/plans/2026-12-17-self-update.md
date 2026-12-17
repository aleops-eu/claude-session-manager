# Self-update Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The GUI and CLI find a newer GitHub release and, on the user's request, download, verify and install it.

**Architecture:** One package, `core/update`, does four things:
- fetches the latest release;
- compares versions;
- verifies ed25519-signed checksum files and asset hashes;
- keeps the check state.

Each install path is its own file:
- CLI: replace the binary;
- macOS: swap the `.app`;
- Windows: run the NSIS installer silently;
- Linux: replace the AppImage.

The GUI binds a small `Updater` in `gui/` that calls `core/update` and quits the app after handing off. The release workflow signs both checksum files and uploads a macOS `.app` zip.

**Tech Stack:** Go 1.27 stdlib (`crypto/ed25519`, `net/http`, `archive/tar`, `archive/zip`), cobra, Wails v2, React 18 + TS + Vitest, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-17-self-update-design.md`

## Global Constraints

**Release source**
- Repo: `aleops-eu/claude-session-manager`. Endpoint: `GET {apiBase}/repos/aleops-eu/claude-session-manager/releases/latest`, where `var apiBase = "https://api.github.com"` and only tests change it. That endpoint already excludes drafts and prereleases.
- Downloads are HTTPS only. Every hop, redirects included, must be on one of these hosts: `api.github.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`. Tests use an injectable allow-func.
- Assets are capped at 200 MiB, and a download over the cap is an error.

**Versions**
- The version is the tag without `v`, compared as x.y.z.
- A current version with a prerelease suffix (`0.3.0-rc.1`) is older than `0.3.0`.
- `dev` or empty current → never check, never offer.

**Trust**
- A release is installable only if all three hold:
  - `checksums.txt.sig` (CLI) or `checksums-gui.txt.sig` (GUI) exists and verifies with the embedded public key;
  - the asset's sha256 equals its line in that file;
  - on the macOS GUI, `codesign --verify --deep --strict` passes and `codesign -dv` reports `TeamIdentifier=J33Z27T8GK`.
- A release that is not installable gets "update available" plus the release page link only.
- Signature file format: the raw 64-byte ed25519 signature, base64 (std) encoded, one line.
- Public key file `core/update/release_pubkey.txt`: base64 of the 32-byte key, embedded with `//go:embed`. It is empty until Task 5, and an empty key makes every release link-only.
- Private key format for the secret `UPDATE_SIGNING_KEY`: base64 of the 64-byte `ed25519.PrivateKey`.

**Asset names** (as published by v0.2.0 plus the new macOS zip)
- CLI: `csm_<v>_<goos>_<goarch>.tar.gz`; on Windows `.zip`. The binary inside is `csm` / `csm.exe`.
- GUI:
  - `csm-gui_<v>_macos_universal.zip` (new; contains `csm.app`);
  - `csm-gui_<v>_windows_<arch>_setup.exe`;
  - `csm-gui_<v>_linux_<arch>.AppImage`.

**Check state and settings**
- `<toolDir>/update.json` holds `{"lastCheck": RFC3339, "latest": "x.y.z", "skip": "x.y.z"}`.
- Automatic checks run at most once per 24 h. Background errors are silent.
- GUI setting: `toolconfig.Config.AutoUpdateCheck *bool \`json:"autoUpdateCheck,omitempty"\``; nil means on.

**CLI**
- `csm update [--check] [-y]`.
  - `--check` exits 0 when current and 10 when an update exists.
  - Without `-y` on a non-TTY it exits 4 (the existing convention).
- The passive notice:
  - goes to stderr, at most once per 24 h;
  - only when stderr is a TTY;
  - never with `--json`, never for `csm update` itself, never when `CSM_NO_UPDATE_CHECK=1`;
  - checks with a 1.5 s timeout.

**General**
- UI strings are added to en and ru, with formal Russian.
- The wailsjs bindings are committed. Regenerate them from `gui/` with `../bin/wails generate module`.
- Tests never touch the network, the real tool folder or real installs. Use `httptest`, `t.TempDir()`, and injectable runners and paths.
- Commit messages end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

- A redirect from github.com to a host outside the allowlist must be refused before any bytes are written.
- A truncated or oversized download, or a sums file without a line for the asset, must leave the installed binary or app untouched. Nothing is renamed before verification passes.
- The Windows CLI replace must work while `csm.exe` is running: rename to `csm.exe.old`, then write the new one. A leftover `.old` from a previous run is removed at the next start, and its absence is not an error.
- An install location that is not writable (e.g. `/usr/local/bin` owned by root, or `/Applications/csm.app` owned by another user) must give a clear error naming the path. The GUI then falls back to opening the release page, and the old install is kept.
- The `latest` release being older than or equal to the running version (e.g. running an rc of the next version) must never be offered.

---

### Task 1: core/update — release, versions, signatures, download, state; signsums tool

**Files:**
- Create: `core/update/release.go`, `core/update/version.go`, `core/update/verify.go`, `core/update/download.go`, `core/update/state.go`, `core/update/release_pubkey.txt` (empty), `core/update/*_test.go`, `internal/tools/signsums/main.go`, `internal/tools/signsums/main_test.go`
- Modify: `core/toolconfig/toolconfig.go` (add `AutoUpdateCheck *bool` and `func (c Config) UpdateCheckEnabled() bool`)

**Interfaces:**
- Produces:
  - Release types and fetch:
    - `type Asset struct{ Name, URL string; Size int64 }`
    - `type Release struct{ Version, PageURL string; Assets []Asset }`, with `func (r Release) Asset(name string) (Asset, bool)`
    - `func Latest(ctx context.Context, c *http.Client) (Release, error)`. It maps `tag_name` minus `v`, `html_url`, and `assets[].{name, browser_download_url, size}`.
  - Versions: `func Newer(latest, current string) bool`.
  - Signatures and sums:
    - `var PublicKey = mustKey(pubkeyTxt)`, an `ed25519.PublicKey`, nil when the file is empty;
    - `func VerifySums(sums, sigB64 []byte, key ed25519.PublicKey) error`, which fails when the key is nil;
    - `func SumFor(sums []byte, name string) (string, error)`, for lines like `<hex>  <name>`.
  - Download:
    - `func NewClient(allow func(host string) bool) *http.Client`: CheckRedirect enforces `allow` and HTTPS; timeout 10 min overall;
    - `func DefaultAllow(host string) bool`;
    - `func Fetch(ctx, c *http.Client, url string, max int64) ([]byte, error)`, for small files;
    - `func DownloadTo(ctx, c *http.Client, url, dst string, max int64, wantSHA string) error`. It writes `dst+".part"`, checks size and sha256, then renames to `dst`. On mismatch it removes the part file.
  - High-level check:
    - `func Prepare(ctx, c *http.Client, rel Release, assetName, sumsName string) (wantSHA string, err error)`: fetches sums + `.sig`, verifies, returns the sha;
    - `var ErrNotInstallable = errors.New(...)`, wrapped on a missing sig, a bad signature or an empty key.
  - State:
    - `type State struct{ LastCheck time.Time; Latest, Skip string }`
    - `func LoadState(toolDir string) State`: missing or corrupt → zero value;
    - `func SaveState(toolDir string, s State) error`: atomic, 0600;
    - `func (s State) Due(now time.Time) bool`: older than 24 h.
  - `signsums` CLI:
    - `go run ./internal/tools/signsums keygen <private-out-file>` writes the private key base64 at 0600 and prints only the public key base64;
    - `go run ./internal/tools/signsums sign <file>...` reads the key from `$UPDATE_SIGNING_KEY` and writes `<file>.sig` per file.

- [ ] **Step 1: Write failing tests**
  - `TestNewer`:
    - `("0.3.0","0.2.0")` true;
    - `("0.2.0","0.2.0")` false;
    - `("0.2.0","0.3.0-rc.1")` false;
    - `("0.3.0","0.3.0-rc.1")` true;
    - `("0.10.0","0.9.9")` true;
    - `("0.3.0","dev")` false;
    - `("garbage","0.1.0")` false.
  - `TestLatest`: `httptest` serves a fixture JSON, and the fields map as listed above.
  - `TestVerifySums`:
    - a key generated in the test passes;
    - flipping one byte of the sums → error;
    - nil key → `ErrNotInstallable`.
  - `TestSumFor`: finds the name; a missing name is an error; a name that is a suffix of another line does not match.
  - `TestDownloadTo`:
    - ok;
    - sha mismatch → error and neither `dst` nor `.part` exists;
    - body over `max` → error;
    - redirect to a disallowed host → error with no file written;
    - a plain `http://` redirect → error.
  - `TestState`: round-trip; a corrupt file gives the zero value; `Due` at 23 h is false and at 25 h is true.
  - signsums `TestKeygenSignVerify`: keygen to a temp file (mode 0600, and stdout holds only the public key), then sign; `update.VerifySums` with that public key passes.
  - `TestUpdateCheckEnabled`: nil → true; false → false.
- [ ] **Step 2: Run** `go test ./core/update ./internal/tools/signsums ./core/toolconfig`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(update): release lookup, signed checksums, verified downloads`

### Task 2: CLI self-update

**Files:**
- Create: `core/update/cli.go`, `core/update/cli_test.go`, `cmd/csm/cmd_update.go`, `cmd/csm/update_test.go`
- Modify: `cmd/csm/main.go` (add the `update` subcommand; a post-run notice hook; a `.old` cleanup at start; the app fields below)

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - `func CLIAssetName(v, goos, goarch string) string`
  - `func InstallCLI(ctx, c *http.Client, rel Release, exe, goos, goarch string) error`. It:
    1. calls `Prepare` with `checksums.txt`;
    2. downloads the archive into `os.MkdirTemp(filepath.Dir(exe), ".csm-update-*")`;
    3. extracts only the `csm` / `csm.exe` entry, capped at 200 MiB;
    4. chmods it 0755;
    5. on windows, renames `exe` to `exe+".old"`, then renames the new file to `exe`;
    6. elsewhere, renames the new file over `exe`.
  - A failure before step 5 leaves `exe` untouched. A failure after the `.old` rename restores it.
  - `func CleanupOld(exe string)` removes `exe+".old"` and ignores errors.
  - App fields: `app.httpClient *http.Client` and `app.exePath func() (string, error)`. They default to `update.NewClient(update.DefaultAllow)` and `os.Executable` plus `filepath.EvalSymlinks`. Tests inject an `httptest` TLS client with an allow-all func and a temp exe.
  - `app.now func() time.Time` drives the notice's 24 h logic.
  - `csm update` output, en only (the CLI is English):
    - `csm is up to date (0.3.0)`
    - `Update available: 0.3.0 → 0.3.1`
    - `Installed 0.3.1` (on success)
    - `0.3.1 is available but cannot be installed automatically: <reason>. Download it from <PageURL>`
    - notice: `A new version of csm is available: 0.3.1 (run "csm update")`

- [ ] **Step 1: Write failing tests**
  - `TestInstallCLI_ReplacesBinary`: a fake release built by `httptest.NewTLSServer` serves a tar.gz with `csm` content `new`, a sums file and a signature made with a test key (override `update.PublicKey` in the test). Afterwards `exe` reads `new`.
  - `TestInstallCLI_BadSHA_KeepsOld`: `exe` still reads `old`, and no temp dir remains next to it.
  - `TestInstallCLI_WindowsRename` with `goos="windows"` and a `.zip` asset: `exe` is new and `exe.old` exists. Then `CleanupOld` removes it.
  - `TestInstallCLI_NotWritable` (skip on Windows and for root): dir chmod 0555 → error containing the dir path.
  - cmd tests:
    - `update --check` → exit 10 and the "Update available" line;
    - when current → exit 0;
    - `version=dev` → prints `development build; updates are disabled`, exit 0;
    - non-TTY without `-y` → exit 4;
    - `-y` installs;
    - the notice prints once, and a second run within 24 h prints nothing;
    - `CSM_NO_UPDATE_CHECK=1` → no notice;
    - `--json` → no notice.
- [ ] **Step 2: Run** `go test ./core/update ./cmd/csm`. Expected: FAIL.
- [ ] **Step 3: Implement.** `version` in `main.go` is already the source of the current version, so tests set it via a package var. GoReleaser stamps it without `v`.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(cli): csm update and a daily update notice`

### Task 3: GUI install backends and Updater binding

**Files:**
- Create: `core/update/gui.go` (target detection + asset names), `core/update/gui_darwin.go`, `core/update/gui_windows.go`, `core/update/gui_linux.go` (installers; files use build tags, and the pure logic stays testable on any OS), `core/update/gui_test.go`, `gui/updater.go`, `gui/updater_test.go`
- Modify: `gui/main.go` (`var version = "dev"`; bind `&Updater{...}`; save ctx), `gui/build/windows/installer/project.nsi`, `scripts/gui-macos.sh`, `scripts/gui-linux-package.sh`, `.github/workflows/release.yml` (the Windows build line passes `-ldflags "-X main.version=$version"`; the same flag goes to the mac and linux `wails build` calls)

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - `type GUIKind int` with the constants `GUIManual`, `GUIMacApp`, `GUIWindowsInstaller`, `GUIAppImage`.
  - `type GUITarget struct{ Kind GUIKind; Path string }`. Path is the `.app` bundle, the install dir, or the AppImage file.
  - `func DetectGUITarget(goos, exe string, getenv func(string) string, exists func(string) bool) GUITarget`:
    - darwin: `exe` matches `…/X.app/Contents/MacOS/*` → MacApp with the bundle path;
    - windows: `uninstall.exe` exists in `filepath.Dir(exe)` → WindowsInstaller;
    - linux: `getenv("APPIMAGE") != ""` → AppImage with that path;
    - otherwise Manual.
  - `func GUIAssetName(v string, t GUITarget, goarch string) string`, which is `""` for Manual.
  - `func InstallGUI(ctx, c *http.Client, rel Release, t GUITarget, goarch string, run func(name string, args ...string) error) (relaunch func() error, err error)`:
    - It always calls `Prepare` with `checksums-gui.txt` and downloads the asset to a temp dir. For MacApp and AppImage the temp dir is on the target's volume (`filepath.Dir(t.Path)`); for the Windows installer it is `os.TempDir()`.
    - MacApp, in order:
      1. `run("ditto", "-x", "-k", zip, tmp)`;
      2. `run("codesign", "--verify", "--deep", "--strict", newApp)`;
      3. a Team-ID check through an injectable `codesignInfo func(app string) (string, error)` that parses `TeamIdentifier=` from `codesign -dv --verbose=2` stderr;
      4. rename the old bundle to `<path>.old-<unix>`, rename the new one in, remove the old;
      5. relaunch = `open -n <path>`.
    - WindowsInstaller: relaunch = start `<setup.exe> /S` detached (the installer restarts the app).
    - AppImage: write the new file next to the old one, chmod 0755, rename it over; relaunch = start `<path>` detached.
    - Manual → `ErrNotInstallable`.
    - A not-writable target dir → `ErrNotWritable` wrapping the path.
  - Bound in `gui/updater.go` (namespace `main`):
    - `type UpdateInfo struct{ Current, Latest, PageURL string; Available, Installable, Skipped bool; Error string }` (json camelCase);
    - `func (u *Updater) Version() string`;
    - `func (u *Updater) Check(force bool) UpdateInfo`. When `!force`, it returns `Available=false` unless the toolconfig setting is enabled and `State.Due`; it saves the state after a network check. `Installable` means a signed sums file exists and the GUI target is not Manual. `Skipped` means `State.Skip == Latest`.
    - `func (u *Updater) Skip(v string) error`;
    - `func (u *Updater) Install() error`: re-fetches the latest release, calls `InstallGUI`, then `relaunch()`, then `runtime.Quit(ctx)`. On `ErrNotWritable` / `ErrNotInstallable` it returns an error whose message starts with `manual:` so the frontend opens the page;
    - `func (u *Updater) OpenPage(url string) error`: `runtime.BrowserOpenURL`, only for `https://github.com/aleops-eu/claude-session-manager/` URLs.
  - NSIS:
    - in `.onInit`: `IfSilent 0 +2` then `Sleep 1500`, which lets the old app exit;
    - at the end of the main Section: `IfSilent 0 +2` then `Exec '"$INSTDIR\${PRODUCT_EXECUTABLE}"'`.

- [ ] **Step 1: Write failing tests**
  - `TestDetectGUITarget`, table-driven, for the four cases plus a darwin exe outside a `.app` → Manual.
  - `TestGUIAssetName` for each kind and arch.
  - `TestInstallGUI_MacSwap`: a fake `run` copies a prepared `csm.app` fixture dir for `ditto` and returns nil for `codesign`; `codesignInfo` returns `TeamIdentifier=J33Z27T8GK`. Afterwards the bundle has the new content and no `.old-*` remains.
  - `TestInstallGUI_MacWrongTeam`: Team `XXXX` → error, and the old bundle is unchanged.
  - `TestInstallGUI_AppImage`: the file is replaced, mode 0755.
  - `TestInstallGUI_Manual` → `ErrNotInstallable`.
  - `gui/updater_test.go`:
    - `Check(false)` with the setting off → no HTTP request;
    - `Check(false)` not due → no request;
    - `Check(true)` → a request, state saved, `Available` true;
    - a skipped version → `Skipped` true;
    - `version = "dev"` → `Available` false.
- [ ] **Step 2: Run** `go test ./core/update && (cd gui && go test ./...)`. Expected: FAIL.
- [ ] **Step 3: Implement.** Regenerate the bindings: `(cd gui && ../bin/wails generate module)`.
- [ ] **Step 4: Run** `go test ./...`, then `(cd gui && go vet ./... && go test ./...)`, then `GOOS=windows go vet ./core/update`, then `GOOS=linux go vet ./core/update`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(gui): self-update backends and Updater binding`

### Task 4: GUI update banner and settings

**Files:**
- Create: `gui/frontend/src/update/UpdateBanner.tsx`, `gui/frontend/src/update/update.test.tsx`
- Modify: `gui/frontend/src/App.tsx`, `gui/frontend/src/settings/AppTab.tsx`, `gui/frontend/src/api.ts`, `gui/frontend/src/style.css` (or a new `update.css` with dark overrides), `gui/frontend/src/i18n/en.json`, `gui/frontend/src/i18n/ru.json`, the affected test mocks

**Interfaces:**
- Consumes: the `Updater` bindings from Task 3 (wailsjs `go/main/Updater`).

Behaviour:
- On mount, App calls `Check(false)`. The banner shows when `available && !skipped`. It has three buttons:
  - **Update** shows "Downloading…" and disables the buttons, then calls `Install()`. An error starting with `manual:` opens `PageURL` via `OpenPage`; other errors show inline with a Retry.
  - **Release notes** calls `OpenPage(pageURL)`.
  - **Later** calls `Skip(latest)` and hides the banner.
- When `!installable`, the banner shows "Download" instead of "Update", which calls `OpenPage`.
- Settings → App gets an "Updates" section:
  - the current version (`Version()`);
  - the checkbox "Check for updates automatically", bound to `autoUpdateCheck` through the existing `SetToolConfig` save path;
  - a "Check now" button that calls `Check(true)` and shows "Up to date", "Version X is available" with an Update button reusing the banner's handler, or the error.

i18n keys (en / ru):

| Key | en | ru |
|---|---|---|
| `update.available` | Version {version} is available | Доступна версия {version} |
| `update.install` | Update | Обновить |
| `update.download` | Download | Скачать |
| `update.notes` | Release notes | Что нового |
| `update.later` | Later | Позже |
| `update.installing` | Downloading… | Загрузка… |
| `update.failed` | Update failed: {message} | Не удалось обновить: {message} |
| `update.section` | Updates | Обновления |
| `update.current` | Current version: {version} | Текущая версия: {version} |
| `update.auto` | Check for updates automatically | Проверять обновления автоматически |
| `update.checkNow` | Check now | Проверить сейчас |
| `update.upToDate` | You have the latest version | У вас последняя версия |

- [ ] **Step 1: Write failing tests**
  - The banner is hidden when `available` is false or `skipped` is true.
  - Update calls `Install`; a `manual:` error calls `OpenPage(pageURL)`; another error shows the `update.failed` text.
  - Later calls `Skip('0.3.1')` and hides the banner.
  - Not installable → a Download button that calls `OpenPage`.
  - Settings: toggling the checkbox saves `autoUpdateCheck: false`; Check now shows "You have the latest version".
- [ ] **Step 2: Run** `(cd gui/frontend && npx vitest run)`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `(cd gui/frontend && npx vitest run && npx tsc --noEmit && npm run build)`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(gui): update banner and update settings`

### Task 5: Release pipeline — signed checksums, macOS app zip, public key

**Files:**
- Modify: `scripts/gui-macos.sh` (after stapling the `.app`, `ditto -c -k --keepParent "$app" "$out/csm-gui_${version}_macos_universal.zip"`), `.github/workflows/release.yml`, `core/update/release_pubkey.txt`, `README.md` (a short "Updates" note)

**Interfaces:**
- Consumes: `internal/tools/signsums` (Task 1).

Workflow:
- gui-macos uploads `"$RUNNER_TEMP"/out/*.dmg` and `*.zip`.
- The publish job, after `checksums-gui.txt`:
  - installs Go (setup-go with `go-version-file: go.mod`), with the checkout using `persist-credentials: false`;
  - downloads `checksums.txt`;
  - when `secrets.UPDATE_SIGNING_KEY` is set, runs `go run ./internal/tools/signsums sign checksums.txt checksums-gui.txt` with the key in env;
  - uploads both `.sig` files with `--clobber`;
  - with no key, emits a `::warning::` that the release will be link-only.
- The key never appears in logs: it is env only, and no `set -x`.

Controller steps (not the implementer):
1. Run `go run ./internal/tools/signsums keygen ~/.config/csm-release/update_signing_key` (creating the dir with mode 0700). The command prints only the public key. Never print or read the private file.
2. Write the printed public key into `core/update/release_pubkey.txt`.
3. Ask the user to add the secret `UPDATE_SIGNING_KEY` from that file. Suggested command for them: `! gh secret set UPDATE_SIGNING_KEY < ~/.config/csm-release/update_signing_key`.

- [ ] **Step 1: Write a failing test** `TestEmbeddedPublicKey` in `core/update`: `PublicKey` is 32 bytes. It fails while the file is empty.
- [ ] **Step 2: Controller runs keygen** (above) and commits the public key. The test now passes.
- [ ] **Step 3: Update the workflow and the scripts.** Validate with `actionlint` if available, else `python3 -c 'import yaml,sys; yaml.safe_load(open(".github/workflows/release.yml"))'`.
- [ ] **Step 4: Run** `go test ./...` and `bash -n scripts/gui-macos.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `ci: sign checksums, ship the macOS app zip; embed the update public key`
