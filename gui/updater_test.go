package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/toolconfig"
	"github.com/alexleyn/csm/core/update"
)

type fakeLatest struct {
	calls int
	rel   update.Release
	err   error
}

func (f *fakeLatest) get(context.Context) (update.Release, error) {
	f.calls++
	return f.rel, f.err
}

var testNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func newTestUpdater(t *testing.T, ver string) (*Updater, *fakeLatest, string) {
	t.Helper()
	dir := t.TempDir()
	f := &fakeLatest{rel: update.Release{Version: "0.3.1", PageURL: "https://github.com/aleops-eu/claude-session-manager/releases/tag/v0.3.1"}}
	u := newUpdater(dir, ver)
	u.latest = f.get
	u.now = func() time.Time { return testNow }
	u.target = func() update.GUITarget { return update.GUITarget{Kind: update.GUIManual} }
	return u, f, dir
}

func TestCheckSettingOffNoRequest(t *testing.T) {
	u, f, dir := newTestUpdater(t, "0.3.0")
	off := false
	if err := toolconfig.Save(dir, toolconfig.Config{AutoUpdateCheck: &off}); err != nil {
		t.Fatal(err)
	}
	info := u.Check(false)
	if f.calls != 0 || info.Available {
		t.Fatalf("calls=%d info=%+v", f.calls, info)
	}
}

func TestCheckNotDueNoRequest(t *testing.T) {
	for _, st := range []update.State{
		{LastCheck: testNow.Add(-time.Hour), Latest: "0.3.0"},
		{LastCheck: testNow.Add(-time.Hour)},
		{LastCheck: testNow.Add(-time.Hour), Latest: "0.3.1", Skip: "0.3.1"},
	} {
		u, f, dir := newTestUpdater(t, "0.3.0")
		update.SaveState(dir, st)
		info := u.Check(false)
		if f.calls != 0 || info.Available {
			t.Fatalf("state %+v: calls=%d info=%+v", st, f.calls, info)
		}
	}
}

// A check made recently (perhaps by the CLI) that found a newer version
// still shows the banner, fetching the release at most once per app start.
func TestCheckNotDueKnownNewer(t *testing.T) {
	u, f, dir := newTestUpdater(t, "0.3.0")
	update.SaveState(dir, update.State{LastCheck: testNow.Add(-time.Hour), Latest: "0.3.1"})
	info := u.Check(false)
	if f.calls != 1 || !info.Available || info.Latest != "0.3.1" || info.PageURL == "" || info.Skipped {
		t.Fatalf("calls=%d info=%+v", f.calls, info)
	}
	info = u.Check(false)
	if f.calls != 1 || !info.Available {
		t.Fatalf("second check: calls=%d info=%+v", f.calls, info)
	}
	if st := update.LoadState(dir); !st.LastCheck.Equal(testNow.Add(-time.Hour)) {
		t.Fatalf("not-due fetch moved LastCheck: %+v", st)
	}
}

func TestCheckNotDueKnownNewerFetchFails(t *testing.T) {
	u, f, dir := newTestUpdater(t, "0.3.0")
	f.err = errors.New("offline")
	update.SaveState(dir, update.State{LastCheck: testNow.Add(-time.Hour), Latest: "0.3.1"})
	if info := u.Check(false); info.Available || info.Error != "" {
		t.Fatalf("info = %+v", info)
	}
	u.Check(false)
	if f.calls != 1 {
		t.Fatalf("calls = %d, want 1", f.calls)
	}
}

func TestCheckDueRequests(t *testing.T) {
	u, f, _ := newTestUpdater(t, "0.3.0")
	info := u.Check(false)
	if f.calls != 1 || !info.Available {
		t.Fatalf("calls=%d info=%+v", f.calls, info)
	}
}

func TestCheckForce(t *testing.T) {
	u, f, dir := newTestUpdater(t, "0.3.0")
	update.SaveState(dir, update.State{LastCheck: testNow.Add(-time.Hour)})
	info := u.Check(true)
	if f.calls != 1 {
		t.Fatalf("calls = %d, want 1", f.calls)
	}
	if !info.Available || info.Latest != "0.3.1" || info.Current != "0.3.0" || info.Skipped || info.Installable {
		t.Fatalf("info = %+v", info)
	}
	if !strings.HasPrefix(info.PageURL, "https://github.com/") {
		t.Fatalf("page = %q", info.PageURL)
	}
	st := update.LoadState(dir)
	if !st.LastCheck.Equal(testNow) || st.Latest != "0.3.1" {
		t.Fatalf("state = %+v", st)
	}
}

func TestCheckUpToDate(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.1")
	if info := u.Check(true); info.Available {
		t.Fatalf("info = %+v", info)
	}
}

func TestCheckSkipped(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.0")
	if err := u.Skip("0.3.1"); err != nil {
		t.Fatal(err)
	}
	info := u.Check(true)
	if !info.Available || !info.Skipped {
		t.Fatalf("info = %+v", info)
	}
}

func TestCheckDevVersion(t *testing.T) {
	u, f, _ := newTestUpdater(t, "dev")
	if info := u.Check(true); info.Available || f.calls != 0 {
		t.Fatalf("calls=%d info=%+v", f.calls, info)
	}
}

func TestCheckError(t *testing.T) {
	u, f, _ := newTestUpdater(t, "0.3.0")
	f.err = errors.New("offline")
	info := u.Check(true)
	if info.Available || info.Error == "" {
		t.Fatalf("info = %+v", info)
	}
}

func TestCheckInstallable(t *testing.T) {
	u, f, _ := newTestUpdater(t, "0.3.0")
	old := update.PublicKey
	update.PublicKey = make([]byte, 32)
	t.Cleanup(func() { update.PublicKey = old })
	target := update.GUITarget{Kind: update.GUIAppImage, Path: "/x/csm.AppImage"}
	u.target = func() update.GUITarget { return target }
	u.goarch = "amd64"
	f.rel.Assets = []update.Asset{
		{Name: update.GUIAssetName("0.3.1", target, "amd64")},
		{Name: "checksums-gui.txt"},
		{Name: "checksums-gui.txt.sig"},
	}
	if info := u.Check(true); !info.Installable {
		t.Fatalf("info = %+v", info)
	}
	f.rel.Assets = f.rel.Assets[:2]
	if info := u.Check(true); info.Installable {
		t.Fatalf("unsigned release is installable: %+v", info)
	}
}

func TestInstallManualError(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.0")
	quit := false
	u.quit = func() { quit = true }
	u.install = func(context.Context, update.Release, update.GUITarget) (func() error, error) {
		return nil, update.ErrNotInstallable
	}
	err := u.Install()
	if err == nil || !strings.HasPrefix(err.Error(), "manual:") || quit {
		t.Fatalf("err=%v quit=%v", err, quit)
	}
	u.install = func(context.Context, update.Release, update.GUITarget) (func() error, error) {
		return nil, update.ErrNotWritable
	}
	if err := u.Install(); err == nil || !strings.HasPrefix(err.Error(), "manual:") {
		t.Fatalf("err=%v", err)
	}
}

// The production installer refuses a release that is not newer, and that is
// not a "download it yourself" error. The guard runs before any download.
func TestInstallRefusesNotNewer(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.1")
	quit := false
	u.quit = func() { quit = true }
	err := u.Install()
	if !errors.Is(err, update.ErrNotNewer) || strings.HasPrefix(err.Error(), "manual:") || quit {
		t.Fatalf("err=%v quit=%v", err, quit)
	}
}

func TestInstallWindowsInstallerMessages(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		prefix   string
		contains string
	}{
		{"cancelled", fmt.Errorf("%w", update.ErrInstallCancelled), "cancelled:", "cancelled"},
		{"failed", fmt.Errorf("%w: access denied", update.ErrInstallerFailed), "", "installer could not be started"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, _, _ := newTestUpdater(t, "0.3.0")
			quit := false
			u.quit = func() { quit = true }
			calls := 0
			u.install = func(context.Context, update.Release, update.GUITarget) (func() error, error) {
				calls++
				return func() error { return tt.err }, nil
			}
			err := u.Install()
			if err == nil || quit {
				t.Fatalf("err=%v quit=%v", err, quit)
			}
			msg := err.Error()
			if !strings.HasPrefix(msg, tt.prefix) || !strings.Contains(msg, tt.contains) ||
				strings.Contains(msg, "installed") || strings.HasPrefix(msg, "manual:") {
				t.Fatalf("err = %q", msg)
			}
			// The app stays open and the user can try again.
			u.Install()
			if calls != 2 {
				t.Fatalf("install calls = %d, want 2", calls)
			}
		})
	}
}

func TestInstallRelaunchesAndQuits(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.0")
	var order []string
	u.quit = func() { order = append(order, "quit") }
	u.install = func(_ context.Context, rel update.Release, _ update.GUITarget) (func() error, error) {
		order = append(order, "install "+rel.Version)
		return func() error { order = append(order, "relaunch"); return nil }, nil
	}
	if err := u.Install(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "install 0.3.1,relaunch,quit" {
		t.Fatalf("order = %v", order)
	}
}

func TestOpenPageRejectsForeignURL(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.0")
	var opened []string
	u.openURL = func(s string) { opened = append(opened, s) }
	for _, bad := range []string{"https://evil.example/", "http://github.com/aleops-eu/claude-session-manager/x", "https://github.com/aleops-eu/claude-session-manager.evil/x"} {
		if err := u.OpenPage(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	good := "https://github.com/aleops-eu/claude-session-manager/releases/tag/v0.3.1"
	if err := u.OpenPage(good); err != nil || len(opened) != 1 || opened[0] != good {
		t.Fatalf("err=%v opened=%v", err, opened)
	}
}

func TestVersion(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.0")
	if u.Version() != "0.3.0" {
		t.Fatal(u.Version())
	}
}

func TestInstallRejectsConcurrentCall(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.0")
	u.quit = func() {}
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	u.install = func(context.Context, update.Release, update.GUITarget) (func() error, error) {
		calls.Add(1)
		close(entered)
		<-release
		return func() error { return nil }, nil
	}
	done := make(chan error, 1)
	go func() { done <- u.Install() }()
	<-entered
	if err := u.Install(); err == nil {
		t.Fatal("second concurrent Install succeeded")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := u.Install(); err == nil {
		t.Fatal("Install after a successful install (quit pending) succeeded")
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("installer called %d times, want 1", n)
	}
}

func TestInstallRetryAfterFailure(t *testing.T) {
	u, _, _ := newTestUpdater(t, "0.3.0")
	u.quit = func() {}
	calls := 0
	u.install = func(context.Context, update.Release, update.GUITarget) (func() error, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("network down")
		}
		return func() error { return nil }, nil
	}
	if err := u.Install(); err == nil {
		t.Fatal("first install should fail")
	}
	if err := u.Install(); err != nil {
		t.Fatalf("retry rejected: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d", calls)
	}
}
