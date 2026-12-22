package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/transcript"
)

func write(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSet_PreservesOtherKeys(t *testing.T) {
	p := write(t, "{\n  \"model\": \"x\",\n  \"tui\": {\n    \"a\": 1\n  }\n}\n")
	if err := Set(p, "cleanupPeriodDays", 30, ScopeUser); err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"model\": \"x\",\n  \"tui\": {\n    \"a\": 1\n  },\n  \"cleanupPeriodDays\": 30\n}\n"
	if got := read(t, p); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if err := Set(p, "cleanupPeriodDays", 7, ScopeUser); err != nil {
		t.Fatal(err)
	}
	v, ok, err := Get(p, "cleanupPeriodDays")
	if err != nil || !ok || v != 7 {
		t.Fatalf("Get = %v %v %v", v, ok, err)
	}
	if !strings.Contains(read(t, p), "\"model\": \"x\"") {
		t.Fatal("model lost")
	}
}

func TestSet_Validation(t *testing.T) {
	p := write(t, "{}\n")
	cases := []struct {
		key   string
		val   any
		scope Scope
	}{
		{"cleanupPeriodDays", 0, ScopeUser},
		{"cleanupPeriodDays", "abc", ScopeUser},
		{"desktopSessionCleanupPeriodDays", 5, ScopeProject},
		{"desktopSessionCleanupPeriodDays", -1, ScopeUser},
		{"fileCheckpointingEnabled", 1, ScopeUser},
		{"unknown", 1, ScopeUser},
	}
	for _, c := range cases {
		if err := Set(p, c.key, c.val, c.scope); err == nil {
			t.Errorf("%v: expected error", c)
		}
	}
	if got := read(t, p); got != "{}\n" {
		t.Fatalf("file changed: %q", got)
	}
	if err := Set(p, "desktopSessionCleanupPeriodDays", 0, ScopeUser); err != nil {
		t.Fatal(err)
	}
	if err := Set(p, "fileCheckpointingEnabled", false, ScopeUser); err != nil {
		t.Fatal(err)
	}
}

func TestSet_CreatesFile(t *testing.T) {
	root := t.TempDir()
	p := File(paths.Config{ConfigDir: "/cfg"}, ScopeProject, root)
	if p != filepath.Join(root, ".claude", "settings.json") {
		t.Fatal(p)
	}
	if File(paths.Config{ConfigDir: "/cfg"}, ScopeUser, "") != filepath.Join("/cfg", "settings.json") {
		t.Fatal("user path")
	}
	if err := Set(p, "fileCheckpointingEnabled", true, ScopeProject); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); got != "{\n  \"fileCheckpointingEnabled\": true\n}\n" {
		t.Fatalf("got %q", got)
	}
}

func TestSet_NotObject(t *testing.T) {
	p := write(t, "[1,2]\n")
	if err := Set(p, "cleanupPeriodDays", 5, ScopeUser); err == nil {
		t.Fatal("expected error")
	}
	if read(t, p) != "[1,2]\n" {
		t.Fatal("file touched")
	}
}

func TestGet(t *testing.T) {
	p := write(t, `{"cleanupPeriodDays":30,"fileCheckpointingEnabled":false}`)
	v, ok, _ := Get(p, "cleanupPeriodDays")
	if !ok || v != 30 {
		t.Fatal(v, ok)
	}
	v, ok, _ = Get(p, "fileCheckpointingEnabled")
	if !ok || v != false {
		t.Fatal(v, ok)
	}
	if _, ok, err := Get(p, "desktopSessionCleanupPeriodDays"); ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, ok, err := Get(filepath.Join(t.TempDir(), "none.json"), "cleanupPeriodDays"); ok || err != nil {
		t.Fatal("missing file", ok, err)
	}
}

func TestParseValue(t *testing.T) {
	if v, err := ParseValue("cleanupPeriodDays", "14"); err != nil || v != 14 {
		t.Fatal(v, err)
	}
	if v, err := ParseValue("fileCheckpointingEnabled", "true"); err != nil || v != true {
		t.Fatal(v, err)
	}
	for _, c := range [][2]string{{"cleanupPeriodDays", "0"}, {"cleanupPeriodDays", "abc"}, {"cleanupPeriodDays", "1.5"}, {"desktopSessionCleanupPeriodDays", "-1"}, {"fileCheckpointingEnabled", "yes"}, {"zzz", "1"}} {
		if _, err := ParseValue(c[0], c[1]); err == nil {
			t.Errorf("%v: expected error", c)
		}
	}
}

func TestCleanupPreview(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	mk := func(d int, size int64) session.Session {
		return session.Session{Size: size, Meta: transcript.Meta{Modified: now.AddDate(0, 0, -d)}}
	}
	n, b := CleanupPreview([]session.Session{mk(10, 1), mk(40, 20), mk(100, 300)}, 30, now)
	if n != 2 || b != 320 {
		t.Fatal(n, b)
	}
}

func TestSet_DanglingSymlink(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	if err := os.Symlink(filepath.Join(dir, "missing", "real.json"), p); err != nil {
		t.Skip("no symlinks")
	}
	if err := Set(p, KeyCleanupPeriodDays, 5, ScopeUser); err == nil {
		t.Fatal("dangling symlink: want error, got success")
	}
}

func TestRemoteControlAtStartup(t *testing.T) {
	p := write(t, `{"cleanupPeriodDays":30}`)
	if err := Set(p, KeyRemoteControlAtStartup, true, ScopeUser); err != nil {
		t.Fatal(err)
	}
	if v, set, err := Get(p, KeyRemoteControlAtStartup); err != nil || !set || v != true {
		t.Fatalf("get = %v %v %v", v, set, err)
	}
	if err := Set(p, KeyRemoteControlAtStartup, true, ScopeProject); err == nil {
		t.Error("project scope must be refused")
	}
	if _, err := ParseValue(KeyRemoteControlAtStartup, "yes"); err == nil {
		t.Error("non-boolean accepted")
	}
	if v, err := ParseValue(KeyRemoteControlAtStartup, "false"); err != nil || v != false {
		t.Errorf("parse false = %v %v", v, err)
	}
}
