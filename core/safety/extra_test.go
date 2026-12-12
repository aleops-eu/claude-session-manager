package safety

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alexleyn/csm/internal/appname"
)

func TestToolDirAndClaudeDataProtected(t *testing.T) {
	_, cfg := setup(t)
	tool, err := appname.ToolDir()
	if err != nil {
		t.Fatal(err)
	}
	mk(t, tool)
	for _, p := range []string{
		tool, filepath.Dir(tool),
		filepath.Join(cfg.ConfigDir, "projects"),
		filepath.Join(cfg.ConfigDir, "projects", "-a-b"),
		filepath.Join(cfg.ConfigDir, "file-history", "x"),
		filepath.Join(cfg.ConfigDir, "session-env"),
		filepath.Join(cfg.ConfigDir, "sessions", "1.json"),
	} {
		if ProtectedReason(p, cfg) == "" {
			t.Errorf("%s should be protected", p)
		}
	}
}

func TestNoHomeFailsClosed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix HOME semantics")
	}
	_, cfg := setup(t)
	p := filepath.Join(t.TempDir(), "proj")
	t.Setenv("HOME", "")
	if r := ProtectedReason(p, cfg); !strings.Contains(r, "home folder") {
		t.Errorf("must refuse when the home folder is unknown, got %q", r)
	}
}

func linuxReason(p string) string {
	for _, s := range systemDirs() {
		if r := sysDirReason(p, s, false); r != "" {
			return r
		}
	}
	return ""
}

func TestChildrenOnlySysDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix paths")
	}
	mnt := sysDir{"/mnt", protectChildren}
	cases := map[string]bool{
		"/mnt":                true,
		"/mnt/c":              true,
		"/mnt/c/Users/x/proj": false,
		"/mnt/c/Users":        false,
		"/other":              false,
	}
	for p, want := range cases {
		if got := sysDirReason(p, mnt, false) != ""; got != want {
			t.Errorf("%s: protected=%v want %v", p, got, want)
		}
	}
	if runtime.GOOS == "linux" {
		for _, p := range []string{"/srv", "/opt", "/mnt", "/media", "/mnt/c", "/media/user"} {
			if linuxReason(p) == "" {
				t.Errorf("%s should be protected", p)
			}
		}
		for _, p := range []string{"/srv/app", "/opt/proj", "/mnt/c/Users/x/proj", "/media/user/disk/proj"} {
			if r := linuxReason(p); r != "" {
				t.Errorf("%s should be allowed: %s", p, r)
			}
		}
	}
	usr := sysDir{"/usr", protectSubtree}
	if sysDirReason("/usr/local/x", usr, false) == "" {
		t.Error("subtree must be protected")
	}
	if sysDirReason("/usr/local/x", usr, true) != "" {
		t.Error("temp exemption")
	}
	users := sysDir{"/Users", protectExact}
	if sysDirReason("/Users/x", users, false) != "" || sysDirReason("/Users", users, false) == "" {
		t.Error("exact")
	}
}
