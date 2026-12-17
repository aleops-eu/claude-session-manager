package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/alexleyn/csm/core/toolconfig"
	"github.com/alexleyn/csm/core/update"
)

// releasePagePrefix is the only place OpenPage will send the browser.
const releasePagePrefix = "https://github.com/aleops-eu/claude-session-manager/"

// UpdateInfo is the result of an update check for the frontend.
type UpdateInfo struct {
	Current     string `json:"current"`
	Latest      string `json:"latest"`
	PageURL     string `json:"pageUrl"`
	Available   bool   `json:"available"`
	Installable bool   `json:"installable"`
	Skipped     bool   `json:"skipped"`
	Error       string `json:"error"`
}

// Updater checks GitHub for a newer GUI release and installs it.
type Updater struct {
	ctx     context.Context
	toolDir string
	version string
	goarch  string
	// installing is set while an install runs and stays set after a
	// successful one (the app is about to quit).
	installing atomic.Bool

	// mu guards the not-due fetch below: when update.json (shared with the
	// CLI) already names a newer version, Check fetches that release once
	// per app start so the banner can show it between daily checks.
	mu           sync.Mutex
	knownFetched bool
	known        *update.Release

	now     func() time.Time
	latest  func(ctx context.Context) (update.Release, error)
	target  func() update.GUITarget
	install func(ctx context.Context, rel update.Release, t update.GUITarget) (func() error, error)
	quit    func()
	openURL func(url string)
}

func newUpdater(toolDir, version string) *Updater {
	u := &Updater{toolDir: toolDir, version: version, goarch: runtime.GOARCH, now: time.Now}
	u.latest = func(ctx context.Context) (update.Release, error) {
		return update.Latest(ctx, update.NewClient(update.DefaultAllow))
	}
	u.target = detectTarget
	u.install = func(ctx context.Context, rel update.Release, t update.GUITarget) (func() error, error) {
		return update.InstallGUI(ctx, update.NewClient(update.DefaultAllow), rel, u.version, t, u.goarch, runCommand)
	}
	u.quit = func() { wruntime.Quit(u.ctx) }
	u.openURL = func(url string) { wruntime.BrowserOpenURL(u.ctx, url) }
	return u
}

func detectTarget() update.GUITarget {
	exe, err := os.Executable()
	if err != nil {
		return update.GUITarget{Kind: update.GUIManual}
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	return update.DetectGUITarget(runtime.GOOS, exe, os.Getenv, exists)
}

func runCommand(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (u *Updater) context() context.Context {
	if u.ctx != nil {
		return u.ctx
	}
	return context.Background()
}

// Version returns the running GUI version ("dev" for local builds).
func (u *Updater) Version() string { return u.version }

// Check looks for a newer release. Without force it only goes to the network
// when automatic checks are on and the last check is a day old.
func (u *Updater) Check(force bool) UpdateInfo {
	info := UpdateInfo{Current: u.version}
	if !update.CanCheck(u.version) {
		return info
	}
	now := u.now()
	st := update.LoadState(u.toolDir)
	if !force {
		cfg, err := toolconfig.Load(u.toolDir)
		if err != nil || !cfg.UpdateCheckEnabled() {
			return info
		}
		if !st.Due(now) {
			rel, ok := u.knownNewer(st)
			if !ok {
				return info
			}
			return u.fill(info, rel, st)
		}
	}
	rel, err := u.fetch()
	st.LastCheck = now
	if err == nil {
		st.Latest = rel.Version
	}
	_ = update.SaveState(u.toolDir, st)
	if err != nil {
		if force {
			info.Error = err.Error()
		}
		return info
	}
	u.mu.Lock()
	u.known = &rel
	u.mu.Unlock()
	return u.fill(info, rel, st)
}

func (u *Updater) fetch() (update.Release, error) {
	ctx, cancel := context.WithTimeout(u.context(), 30*time.Second)
	defer cancel()
	return u.latest(ctx)
}

// knownNewer returns the release for a newer, unskipped version recorded in
// st by an earlier check, fetching it at most once per app start. It leaves
// update.json alone, so the daily check schedule is unchanged.
func (u *Updater) knownNewer(st update.State) (update.Release, bool) {
	if !update.Newer(st.Latest, u.version) || st.Skip == st.Latest {
		return update.Release{}, false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.known == nil && !u.knownFetched {
		u.knownFetched = true
		if rel, err := u.fetch(); err == nil {
			u.known = &rel
		}
	}
	if u.known == nil {
		return update.Release{}, false
	}
	return *u.known, true
}

func (u *Updater) fill(info UpdateInfo, rel update.Release, st update.State) UpdateInfo {
	info.Latest, info.PageURL = rel.Version, rel.PageURL
	info.Available = update.Newer(rel.Version, u.version)
	info.Skipped = st.Skip != "" && st.Skip == rel.Version
	info.Installable = u.installable(rel)
	return info
}

// installable reports whether rel carries a signed GUI asset for this
// installation; the signature itself is verified at install time.
func (u *Updater) installable(rel update.Release) bool {
	if len(update.PublicKey) == 0 {
		return false
	}
	name := update.GUIAssetName(rel.Version, u.target(), u.goarch)
	if name == "" {
		return false
	}
	for _, n := range []string{name, update.GUISums, update.GUISums + ".sig"} {
		if _, ok := rel.Asset(n); !ok {
			return false
		}
	}
	return true
}

// Skip stops offering version v.
func (u *Updater) Skip(v string) error {
	st := update.LoadState(u.toolDir)
	st.Skip = v
	return update.SaveState(u.toolDir, st)
}

// Install downloads and installs the latest release, starts it and quits.
// An error starting with "manual:" means the user should download it from
// the release page instead; one starting with "cancelled:" means the user
// declined the Windows UAC prompt.
func (u *Updater) Install() (err error) {
	if !u.installing.CompareAndSwap(false, true) {
		return errors.New("an update is already being installed")
	}
	defer func() {
		if err != nil {
			u.installing.Store(false)
		}
	}()
	ctx, cancel := context.WithTimeout(u.context(), 15*time.Minute)
	defer cancel()
	rel, err := u.latest(ctx)
	if err != nil {
		return err
	}
	relaunch, err := u.install(ctx, rel, u.target())
	if err != nil {
		if errors.Is(err, update.ErrNotInstallable) || errors.Is(err, update.ErrNotWritable) {
			return fmt.Errorf("manual: %w", err)
		}
		return err
	}
	if err := relaunch(); err != nil {
		switch {
		case errors.Is(err, update.ErrInstallCancelled):
			// The user declined the Windows UAC prompt; nothing changed.
			return fmt.Errorf("cancelled: %w", err)
		case errors.Is(err, update.ErrInstallerFailed):
			// The Windows installer never ran; nothing changed.
			return err
		}
		return fmt.Errorf("the update is installed but could not be started; please restart csm: %w", err)
	}
	u.quit()
	return nil
}

// OpenPage opens a release page of this project in the browser.
func (u *Updater) OpenPage(url string) error {
	if !strings.HasPrefix(url, releasePagePrefix) {
		return fmt.Errorf("refusing to open %q", url)
	}
	u.openURL(url)
	return nil
}
