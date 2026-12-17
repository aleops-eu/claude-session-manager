package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestDetectGUITarget(t *testing.T) {
	none := func(string) string { return "" }
	never := func(string) bool { return false }
	tests := []struct {
		name   string
		goos   string
		exe    string
		getenv func(string) string
		exists func(string) bool
		want   GUITarget
	}{
		{"mac app", "darwin", "/Applications/csm.app/Contents/MacOS/csm", none, never,
			GUITarget{GUIMacApp, filepath.FromSlash("/Applications/csm.app")}},
		{"mac bare binary", "darwin", "/usr/local/bin/csm-gui", none, never,
			GUITarget{Kind: GUIManual}},
		{"windows installer", "windows", "/Program Files/csm/csm.exe", none,
			func(p string) bool {
				return p == filepath.Join(filepath.FromSlash("/Program Files/csm"), "uninstall.exe")
			},
			GUITarget{GUIWindowsInstaller, filepath.FromSlash("/Program Files/csm")}},
		{"windows portable", "windows", "/Users/me/csm-gui.exe", none, never,
			GUITarget{Kind: GUIManual}},
		{"appimage", "linux", "/tmp/.mount_csm/usr/bin/csm",
			func(k string) string {
				if k == "APPIMAGE" {
					return "/home/me/csm.AppImage"
				}
				return ""
			}, never,
			GUITarget{GUIAppImage, "/home/me/csm.AppImage"}},
		{"linux deb", "linux", "/usr/bin/csm", none, never, GUITarget{Kind: GUIManual}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectGUITarget(tt.goos, tt.exe, tt.getenv, tt.exists)
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestGUIAssetName(t *testing.T) {
	tests := []struct {
		kind GUIKind
		arch string
		want string
	}{
		{GUIMacApp, "arm64", "csm-gui_0.3.1_macos_universal.zip"},
		{GUIMacApp, "amd64", "csm-gui_0.3.1_macos_universal.zip"},
		{GUIWindowsInstaller, "amd64", "csm-gui_0.3.1_windows_amd64_setup.exe"},
		{GUIWindowsInstaller, "arm64", "csm-gui_0.3.1_windows_arm64_setup.exe"},
		{GUIAppImage, "amd64", "csm-gui_0.3.1_linux_amd64.AppImage"},
		{GUIAppImage, "arm64", "csm-gui_0.3.1_linux_arm64.AppImage"},
		{GUIManual, "amd64", ""},
	}
	for _, tt := range tests {
		if got := GUIAssetName("0.3.1", GUITarget{Kind: tt.kind}, tt.arch); got != tt.want {
			t.Errorf("%v/%s: got %q, want %q", tt.kind, tt.arch, got, tt.want)
		}
	}
}

// fakeGUIRelease serves one GUI asset with checksums-gui.txt signed by a
// test key.
func fakeGUIRelease(t *testing.T, name string, payload []byte) (Release, *http.Client) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	old := PublicKey
	PublicKey = pub
	t.Cleanup(func() { PublicKey = old })
	sum := sha256.Sum256(payload)
	sums := []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), name))
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)))
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, _ *http.Request) { w.Write(payload) })
	mux.HandleFunc("/s", func(w http.ResponseWriter, _ *http.Request) { w.Write(sums) })
	mux.HandleFunc("/g", func(w http.ResponseWriter, _ *http.Request) { w.Write(sig) })
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	rel := Release{Version: "0.3.1", PageURL: "https://example/r", Assets: []Asset{
		{Name: name, URL: srv.URL + "/a"},
		{Name: "checksums-gui.txt", URL: srv.URL + "/s"},
		{Name: "checksums-gui.txt.sig", URL: srv.URL + "/g"},
	}}
	return rel, newClient(allowAll, srv.Client().Transport)
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, info.Mode())
	})
}

// macSetup prepares an installed bundle, a "new" csm.app fixture, and a fake
// runner that extracts the fixture for ditto and accepts codesign.
func macSetup(t *testing.T, team string) (GUITarget, *[]string, func(string, ...string) error) {
	t.Helper()
	apps := t.TempDir()
	target := GUITarget{GUIMacApp, filepath.Join(apps, "csm.app")}
	writeTree(t, target.Path, map[string]string{"Contents/MacOS/csm": "old"})
	fixture := filepath.Join(t.TempDir(), "csm.app")
	writeTree(t, fixture, map[string]string{"Contents/MacOS/csm": "new"})

	oldInfo := codesignInfo
	codesignInfo = func(app string) (string, error) {
		return "Executable=" + app + "\nTeamIdentifier=" + team + "\n", nil
	}
	t.Cleanup(func() { codesignInfo = oldInfo })

	var calls []string
	run := func(name string, args ...string) error {
		calls = append(calls, name+" "+strings.Join(args, " "))
		switch name {
		case "ditto":
			return copyTree(fixture, filepath.Join(args[len(args)-1], "csm.app"))
		case "codesign", "open":
			return nil
		}
		return fmt.Errorf("unexpected command %s", name)
	}
	return target, &calls, run
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallGUI_MacSwap(t *testing.T) {
	target, calls, run := macSetup(t, "J33Z27T8GK")
	rel, c := fakeGUIRelease(t, GUIAssetName("0.3.1", target, "arm64"), []byte("zipbytes"))
	relaunch, err := InstallGUI(context.Background(), c, rel, "0.3.0", target, "arm64", run)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(target.Path, "Contents/MacOS/csm")); got != "new" {
		t.Fatalf("bundle content = %q, want new", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(target.Path))
	for _, e := range entries {
		if e.Name() != "csm.app" {
			t.Errorf("leftover %s", e.Name())
		}
	}
	if len(*calls) < 2 || !strings.HasPrefix((*calls)[0], "ditto -x -k ") ||
		!strings.HasPrefix((*calls)[1], "codesign --verify --deep --strict ") {
		t.Fatalf("calls = %q", *calls)
	}
	if relaunch == nil {
		t.Fatal("nil relaunch")
	}
	if err := relaunch(); err != nil {
		t.Fatal(err)
	}
	if last := (*calls)[len(*calls)-1]; last != "open -n "+target.Path {
		t.Fatalf("relaunch ran %q", last)
	}
}

func TestInstallGUI_MacWrongTeam(t *testing.T) {
	target, _, run := macSetup(t, "XXXX")
	rel, c := fakeGUIRelease(t, GUIAssetName("0.3.1", target, "arm64"), []byte("zipbytes"))
	if _, err := InstallGUI(context.Background(), c, rel, "0.3.0", target, "arm64", run); err == nil {
		t.Fatal("expected a team mismatch error")
	}
	if got := readFile(t, filepath.Join(target.Path, "Contents/MacOS/csm")); got != "old" {
		t.Fatalf("bundle content = %q, want old", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(target.Path))
	if len(entries) != 1 {
		t.Fatalf("leftovers next to the bundle: %v", entries)
	}
}

func TestInstallGUI_MacCodesignFails(t *testing.T) {
	target, _, run := macSetup(t, "J33Z27T8GK")
	failing := func(name string, args ...string) error {
		if name == "codesign" {
			return errors.New("invalid signature")
		}
		return run(name, args...)
	}
	rel, c := fakeGUIRelease(t, GUIAssetName("0.3.1", target, "arm64"), []byte("zipbytes"))
	if _, err := InstallGUI(context.Background(), c, rel, "0.3.0", target, "arm64", failing); err == nil {
		t.Fatal("expected a codesign error")
	}
	if got := readFile(t, filepath.Join(target.Path, "Contents/MacOS/csm")); got != "old" {
		t.Fatalf("bundle content = %q, want old", got)
	}
}

func TestInstallGUI_AppImage(t *testing.T) {
	dir := t.TempDir()
	target := GUITarget{GUIAppImage, filepath.Join(dir, "csm.AppImage")}
	os.WriteFile(target.Path, []byte("old"), 0o755)
	rel, c := fakeGUIRelease(t, GUIAssetName("0.3.1", target, "amd64"), []byte("new image"))
	relaunch, err := InstallGUI(context.Background(), c, rel, "0.3.0", target, "amd64", nil)
	if err != nil {
		t.Fatal(err)
	}
	if relaunch == nil {
		t.Fatal("nil relaunch")
	}
	if got := readFile(t, target.Path); got != "new image" {
		t.Fatalf("content = %q", got)
	}
	fi, _ := os.Stat(target.Path)
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, want 0755", fi.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestInstallGUI_AppImageNotWritable(t *testing.T) {
	dir := t.TempDir()
	target := GUITarget{GUIAppImage, filepath.Join(dir, "csm.AppImage")}
	os.WriteFile(target.Path, []byte("old"), 0o755)
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if f, err := os.Create(filepath.Join(dir, "probe")); err == nil {
		f.Close()
		t.Skip("directory is writable anyway (running as root?)")
	}
	rel, c := fakeGUIRelease(t, GUIAssetName("0.3.1", target, "amd64"), []byte("new image"))
	_, err := InstallGUI(context.Background(), c, rel, "0.3.0", target, "amd64", nil)
	if !errors.Is(err, ErrNotWritable) || !strings.Contains(err.Error(), dir) {
		t.Fatalf("err = %v, want ErrNotWritable naming %s", err, dir)
	}
}

func TestInstallGUI_Manual(t *testing.T) {
	_, err := InstallGUI(context.Background(), http.DefaultClient, Release{Version: "0.3.1"}, "0.3.0", GUITarget{Kind: GUIManual}, "amd64", nil)
	if !errors.Is(err, ErrNotInstallable) {
		t.Fatalf("err = %v, want ErrNotInstallable", err)
	}
}

func TestTeamID(t *testing.T) {
	out := "Executable=/x\nIdentifier=eu.aleops.csm\nTeamIdentifier=J33Z27T8GK\nSealed Resources version=2\n"
	if got := teamID(out); got != "J33Z27T8GK" {
		t.Fatalf("teamID = %q", got)
	}
	if got := teamID("TeamIdentifier=not set\n"); got != "not set" {
		t.Fatalf("teamID = %q", got)
	}
	if got := teamID(""); got != "" {
		t.Fatalf("teamID = %q", got)
	}
}

func TestInstallGUI_WindowsInstaller(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	var started []string
	old := launchInstaller
	launchInstaller = func(name string, args ...string) error {
		started = append([]string{name}, args...)
		return nil
	}
	t.Cleanup(func() { launchInstaller = old })
	oldDetached := startDetached
	startDetached = func(string, ...string) error {
		t.Fatal("the Windows installer must go through launchInstaller (UAC), not startDetached")
		return nil
	}
	t.Cleanup(func() { startDetached = oldDetached })

	target := GUITarget{GUIWindowsInstaller, t.TempDir()}
	rel, c := fakeGUIRelease(t, GUIAssetName("0.3.1", target, "amd64"), []byte("setup"))
	relaunch, err := InstallGUI(context.Background(), c, rel, "0.3.0", target, "amd64", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := relaunch(); err != nil {
		t.Fatal(err)
	}
	if len(started) != 2 || started[1] != "/S" || filepath.Base(started[0]) != "csm-gui_0.3.1_windows_amd64_setup.exe" {
		t.Fatalf("started %q", started)
	}
	if !strings.HasPrefix(started[0], tmp) {
		t.Fatalf("installer %s not under the temp dir %s", started[0], tmp)
	}
	if got := readFile(t, started[0]); got != "setup" {
		t.Fatalf("installer content = %q", got)
	}
}

func TestInstallGUI_RefusesNotNewer(t *testing.T) {
	for _, current := range []string{"0.3.1", "0.4.0"} {
		t.Run(current, func(t *testing.T) {
			dir := t.TempDir()
			target := GUITarget{GUIAppImage, filepath.Join(dir, "csm.AppImage")}
			os.WriteFile(target.Path, []byte("old"), 0o755)
			var hits int
			rel, c := fakeGUIRelease(t, GUIAssetName("0.3.1", target, "amd64"), []byte("new image"))
			c.Transport = countingRT{c.Transport, &hits}
			_, err := InstallGUI(context.Background(), c, rel, current, target, "amd64", nil)
			if !errors.Is(err, ErrNotNewer) || errors.Is(err, ErrNotInstallable) || errors.Is(err, ErrNotWritable) {
				t.Fatalf("err = %v, want ErrNotNewer only", err)
			}
			if got := readFile(t, target.Path); got != "old" {
				t.Fatalf("content = %q", got)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Fatalf("leftovers: %v", entries)
			}
			if hits != 0 {
				t.Fatalf("%d requests made", hits)
			}
		})
	}
}

type countingRT struct {
	rt http.RoundTripper
	n  *int
}

func (c countingRT) RoundTrip(r *http.Request) (*http.Response, error) {
	*c.n++
	return c.rt.RoundTrip(r)
}

func TestStartInstallerErrors(t *testing.T) {
	old := launchInstaller
	t.Cleanup(func() { launchInstaller = old })
	tests := []struct {
		name      string
		err       error
		cancelled bool
		failed    bool
	}{
		{"ok", nil, false, false},
		{"uac cancelled", syscall.Errno(1223), true, false},
		{"wrapped cancel", fmt.Errorf("shell: %w", syscall.Errno(1223)), true, false},
		{"access denied", syscall.Errno(5), false, true},
		{"other", errors.New("boom"), false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			launchInstaller = func(name string, args ...string) error {
				got = append([]string{name}, args...)
				return tt.err
			}
			err := startInstaller(`C:\tmp\setup.exe`)
			if strings.Join(got, " ") != `C:\tmp\setup.exe /S` {
				t.Fatalf("launched %q", got)
			}
			if errors.Is(err, ErrInstallCancelled) != tt.cancelled || errors.Is(err, ErrInstallerFailed) != tt.failed {
				t.Fatalf("err = %v", err)
			}
			if tt.err == nil && err != nil {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
