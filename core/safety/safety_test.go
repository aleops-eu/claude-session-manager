package safety

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/alexleyn/csm/core/paths"
)

func mk(t *testing.T, p string) string {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func setup(t *testing.T) (home string, cfg paths.Config) {
	t.Helper()
	tmp := t.TempDir()
	home = mk(t, filepath.Join(tmp, "home"))
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	cfgDir := mk(t, filepath.Join(tmp, "a", "b", ".claude"))
	return home, paths.Config{ConfigDir: cfgDir, GlobalJSON: filepath.Join(tmp, "a", "b", ".claude.json")}
}

func TestProtected(t *testing.T) {
	home, cfg := setup(t)
	docs := mk(t, filepath.Join(home, "Documents"))
	proj := mk(t, filepath.Join(docs, "proj"))
	cloud := mk(t, filepath.Join(home, "Library", "CloudStorage", "Dropbox"))
	dbx := mk(t, filepath.Join(home, "Dropbox"))
	link := filepath.Join(home, "link")
	if err := os.Symlink(docs, link); err != nil {
		t.Skip("no symlinks")
	}
	cases := []struct {
		name, path string
		protected  bool
	}{
		{"home", home, true},
		{"documents", docs, true},
		{"project in documents", proj, false},
		{"cloud root", cloud, true},
		{"dropbox", dbx, true},
		{"config parent", filepath.Dir(cfg.ConfigDir), true},
		{"config dir itself", cfg.ConfigDir, true},
		{"symlink to documents", link, true},
		{"nonexistent project", filepath.Join(home, "newproj", "x"), false},
		{"root", string(filepath.Separator), true},
	}
	for _, c := range cases {
		got := ProtectedReason(c.path, cfg)
		if (got != "") != c.protected {
			t.Errorf("%s: ProtectedReason(%q) = %q, protected want %v", c.name, c.path, got, c.protected)
		}
	}
}

func TestSystemDirs(t *testing.T) {
	_, cfg := setup(t)
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	if ProtectedReason("/usr/local/x", cfg) == "" {
		t.Error("/usr/local/x should be protected")
	}
	if ProtectedReason("/usr", cfg) == "" {
		t.Error("/usr should be protected")
	}
}

func TestTempNotProtected(t *testing.T) {
	_, cfg := setup(t)
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	p := filepath.Join(t.TempDir(), "proj")
	if r := ProtectedReason(p, cfg); r != "" {
		t.Errorf("temp project protected: %q", r)
	}
	if runtime.GOOS == "darwin" {
		if r := ProtectedReason("/private/var/folders/x/T/proj", cfg); r != "" {
			t.Errorf("got %q", r)
		}
		if ProtectedReason("/private/var/folders", cfg) == "" || ProtectedReason("/tmp", cfg) == "" {
			t.Error("temp roots must be protected")
		}
	}
}

func TestXDG(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip()
	}
	home, cfg := setup(t)
	xdg := mk(t, filepath.Join(home, ".config"))
	os.WriteFile(filepath.Join(xdg, "user-dirs.dirs"), []byte("XDG_DOCUMENTS_DIR=\"$HOME/Dokumente\"\n"), 0o644)
	d := mk(t, filepath.Join(home, "Dokumente"))
	if ProtectedReason(d, cfg) == "" {
		t.Error("Dokumente should be protected")
	}
}

func TestDarwinCaseAndSystem(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip()
	}
	home, cfg := setup(t)
	mk(t, filepath.Join(home, "Documents"))
	mk(t, filepath.Join(home, "Dropbox"))
	for _, p := range []string{
		filepath.Join(home, "documents"), filepath.Join(home, "DROPBOX"), "/users",
		"/System/x", "/Library/x", "/etc/x", "/Applications/Foo.app", "/tmp", "/Volumes/Disk",
	} {
		if ProtectedReason(p, cfg) == "" {
			t.Errorf("%s should be protected", p)
		}
	}
	for _, p := range []string{"/tmp/proj", "/Volumes/Disk/proj"} {
		if r := ProtectedReason(p, cfg); r != "" {
			t.Errorf("%s should be allowed: %s", p, r)
		}
	}
}

func TestTMPDIRNotExempt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	_, cfg := setup(t)
	t.Setenv("TMPDIR", "/usr/local")
	if ProtectedReason("/usr/local/x", cfg) == "" {
		t.Error("/usr/local/x must stay protected")
	}
}
