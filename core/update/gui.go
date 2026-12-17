package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// GUIKind says how the running GUI was installed, and so how to replace it.
type GUIKind int

const (
	// GUIManual cannot be replaced in place; the user downloads it.
	GUIManual GUIKind = iota
	// GUIMacApp is a csm.app bundle on macOS.
	GUIMacApp
	// GUIWindowsInstaller was installed by the NSIS setup.exe.
	GUIWindowsInstaller
	// GUIAppImage runs from a Linux AppImage file.
	GUIAppImage
)

// GUITarget is what an update replaces: the .app bundle, the install dir,
// or the AppImage file.
type GUITarget struct {
	Kind GUIKind
	Path string
}

// GUISums is the signed checksum file covering the GUI assets.
const GUISums = "checksums-gui.txt"

// macTeamID is the Developer ID team that signs csm.app.
const macTeamID = "J33Z27T8GK"

// ErrNotWritable means the install location cannot be written by this user.
var ErrNotWritable = errors.New("install location is not writable")

// DetectGUITarget works out how the GUI at exe was installed.
func DetectGUITarget(goos, exe string, getenv func(string) string, exists func(string) bool) GUITarget {
	switch goos {
	case "darwin":
		macos := filepath.Dir(exe)
		contents := filepath.Dir(macos)
		bundle := filepath.Dir(contents)
		if filepath.Base(macos) == "MacOS" && filepath.Base(contents) == "Contents" &&
			strings.HasSuffix(bundle, ".app") {
			return GUITarget{GUIMacApp, bundle}
		}
	case "windows":
		dir := filepath.Dir(exe)
		if exists(filepath.Join(dir, "uninstall.exe")) {
			return GUITarget{GUIWindowsInstaller, dir}
		}
	case "linux":
		if p := getenv("APPIMAGE"); p != "" {
			return GUITarget{GUIAppImage, p}
		}
	}
	return GUITarget{Kind: GUIManual}
}

// GUIAssetName is the release asset that updates t, or "" for GUIManual.
func GUIAssetName(v string, t GUITarget, goarch string) string {
	switch t.Kind {
	case GUIMacApp:
		return "csm-gui_" + v + "_macos_universal.zip"
	case GUIWindowsInstaller:
		return "csm-gui_" + v + "_windows_" + goarch + "_setup.exe"
	case GUIAppImage:
		return "csm-gui_" + v + "_linux_" + goarch + ".AppImage"
	}
	return ""
}

// codesignInfo returns the output of `codesign -dv --verbose=2 app` (which
// codesign prints on stderr). Tests replace it.
var codesignInfo = func(app string) (string, error) {
	var out bytes.Buffer
	cmd := exec.Command("codesign", "-dv", "--verbose=2", app)
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// startDetached starts a process that outlives this one. Set per OS; tests
// replace it.
var startDetached = startDetachedOS

// launchInstaller starts the Windows setup.exe. It needs administrator
// rights, so on Windows it goes through ShellExecute and shows the UAC
// prompt. Set per OS; tests replace it.
var launchInstaller = launchInstallerOS

// errorCancelled is Windows' ERROR_CANCELLED, returned when the user
// declines the UAC prompt.
const errorCancelled = syscall.Errno(1223)

var (
	// ErrInstallCancelled means the user declined to run the installer.
	ErrInstallCancelled = errors.New("the update was cancelled")
	// ErrInstallerFailed means the installer could not be started.
	ErrInstallerFailed = errors.New("the installer could not be started")
)

// startInstaller runs the downloaded installer silently, mapping a declined
// UAC prompt to ErrInstallCancelled and any other failure to
// ErrInstallerFailed.
func startInstaller(file string) error {
	err := launchInstaller(file, "/S")
	if err == nil {
		return nil
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && errno == errorCancelled {
		return ErrInstallCancelled
	}
	return fmt.Errorf("%w: %v", ErrInstallerFailed, err)
}

// teamID extracts TeamIdentifier= from codesign -dv output.
func teamID(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "TeamIdentifier="); ok {
			return v
		}
	}
	return ""
}

// InstallGUI verifies and downloads the release asset for t and puts it in
// place. It returns relaunch, which starts the new version; the caller then
// quits. run executes external tools (ditto, codesign, open) on macOS. It
// refuses a release that is not newer than current. A failure leaves the
// installed app as it was.
func InstallGUI(ctx context.Context, c *http.Client, rel Release, current string, t GUITarget, goarch string,
	run func(name string, args ...string) error) (relaunch func() error, err error) {
	if err := checkNewer(rel.Version, current); err != nil {
		return nil, err
	}
	name := GUIAssetName(rel.Version, t, goarch)
	if name == "" {
		return nil, fmt.Errorf("%w: no in-place update for this installation", ErrNotInstallable)
	}
	sha, err := Prepare(ctx, c, rel, name, GUISums)
	if err != nil {
		return nil, err
	}
	asset, _ := rel.Asset(name)

	dir := filepath.Dir(t.Path)
	if t.Kind == GUIWindowsInstaller {
		dir = os.TempDir()
	}
	tmp, err := os.MkdirTemp(dir, ".csm-update-*")
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrNotWritable, dir, err)
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(tmp)
		}
	}()
	file := filepath.Join(tmp, name)
	if err := DownloadTo(ctx, c, asset.URL, file, MaxAsset, sha); err != nil {
		return nil, err
	}

	switch t.Kind {
	case GUIMacApp:
		return installMacApp(t.Path, file, tmp, run)
	case GUIAppImage:
		if err := os.Chmod(file, 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(file, t.Path); err != nil {
			return nil, fmt.Errorf("%w: %s: %v", ErrNotWritable, t.Path, err)
		}
		p := t.Path
		return func() error { return startDetached(p) }, nil
	default: // GUIWindowsInstaller: the installer replaces and restarts the app.
		keep = true
		return func() error { return startInstaller(file) }, nil
	}
}

func installMacApp(bundle, zip, tmp string, run func(string, ...string) error) (func() error, error) {
	if err := run("ditto", "-x", "-k", zip, tmp); err != nil {
		return nil, fmt.Errorf("unpacking %s: %w", filepath.Base(zip), err)
	}
	newApp := filepath.Join(tmp, "csm.app")
	if fi, err := os.Stat(newApp); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("csm.app not found in %s", filepath.Base(zip))
	}
	if err := run("codesign", "--verify", "--deep", "--strict", newApp); err != nil {
		return nil, fmt.Errorf("code signature check failed: %w", err)
	}
	info, err := codesignInfo(newApp)
	if err != nil {
		return nil, fmt.Errorf("reading code signature: %w", err)
	}
	if team := teamID(info); team != macTeamID {
		return nil, fmt.Errorf("unexpected signing team %q", team)
	}
	old := bundle + ".old-" + strconv.FormatInt(time.Now().Unix(), 10)
	if err := os.Rename(bundle, old); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrNotWritable, filepath.Dir(bundle), err)
	}
	if err := os.Rename(newApp, bundle); err != nil {
		if rerr := os.Rename(old, bundle); rerr != nil {
			return nil, errors.Join(err, fmt.Errorf("restoring old app: %w", rerr))
		}
		return nil, err
	}
	_ = os.RemoveAll(old)
	return func() error { return run("open", "-n", bundle) }, nil
}
