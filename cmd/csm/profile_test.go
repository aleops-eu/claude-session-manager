package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/testfix"
	"github.com/alexleyn/csm/internal/appname"
)

// fixture2 builds a second Claude folder holding one "Gamma work" session.
func fixture2(t *testing.T) string {
	t.Helper()
	f := testfix.New(t)
	root := f.ProjectRoot("gamma")
	now := time.Now().UTC()
	f.AddSession(root, testfix.SessionOpts{Title: "Gamma work", Start: now.Add(-time.Hour), End: now.Add(-30 * time.Minute)})
	return f.Config().ConfigDir
}

func unsetEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	os.Unsetenv("CLAUDE_CONFIG_DIR")
}

func TestProfile_AddUseList(t *testing.T) {
	e := newEnv(t)
	dir2 := fixture2(t)
	if _, se, code := e.run("profile", "add", "work", dir2); code != 0 {
		t.Fatalf("add: %d %s", code, se)
	}
	if _, se, code := e.run("profile", "use", "work"); code != 0 {
		t.Fatalf("use: %d %s", code, se)
	}
	unsetEnv(t)
	out, _, code := e.run("list")
	if code != 0 || !strings.Contains(out, "Gamma work") || strings.Contains(out, "Alpha work") {
		t.Fatalf("list: %d %q", code, out)
	}
	out, _, _ = e.run("profile", "list")
	if !strings.Contains(out, "* work\t"+dir2) {
		t.Errorf("list should mark active: %q", out)
	}
	if !strings.HasPrefix(out, "  default\t") {
		t.Errorf("default first: %q", out)
	}
	out, _, _ = e.run("profile", "list", "--json")
	if !strings.Contains(out, `"active": "work"`) || !strings.Contains(out, `"defaultDir"`) {
		t.Errorf("json: %q", out)
	}
}

func TestProfile_FlagOverridesEnv(t *testing.T) {
	e := newEnv(t)
	dir2 := fixture2(t)
	e.run("profile", "add", "work", dir2)
	out, _, code := e.run("--profile", "work", "list")
	if code != 0 || !strings.Contains(out, "Gamma work") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestProfile_EnvOverridesActive(t *testing.T) {
	e := newEnv(t)
	dir2 := fixture2(t)
	e.run("profile", "add", "work", dir2)
	e.run("profile", "use", "work")
	out, _, code := e.run("list")
	if code != 0 || !strings.Contains(out, "Alpha work") || strings.Contains(out, "Gamma work") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestProfile_Unknown_Exit2(t *testing.T) {
	e := newEnv(t)
	_, se, code := e.run("--profile", "nope", "list")
	if code != 2 || !strings.Contains(se, "unknown profile: nope") {
		t.Fatalf("%d %q", code, se)
	}
	if _, _, code := e.run("profile", "use", "nope"); code != 2 {
		t.Errorf("use unknown: %d", code)
	}
	if _, _, code := e.run("profile", "add", "default", t.TempDir()); code != 2 {
		t.Errorf("add reserved: %d", code)
	}
}

func TestProfile_CorruptToolConfig(t *testing.T) {
	e := newEnv(t)
	td, _ := appname.ToolDir()
	os.MkdirAll(td, 0o700)
	os.WriteFile(filepath.Join(td, "settings.json"), []byte("{bad"), 0o600)
	if _, se, code := e.run("list"); code != 0 {
		t.Fatalf("list without flag: %d %s", code, se)
	}
	_, se, code := e.run("--profile", "x", "list")
	if code == 0 || se == "" {
		t.Fatalf("want error: %d %q", code, se)
	}
}

func TestProfile_RmKeepsFolder(t *testing.T) {
	e := newEnv(t)
	dir2 := fixture2(t)
	e.run("profile", "add", "work", dir2)
	out, _, code := e.run("profile", "rm", "work")
	if code != 0 || !strings.Contains(out, "kept") {
		t.Fatalf("%d %q", code, out)
	}
	if _, err := os.Stat(dir2); err != nil {
		t.Fatal("folder removed")
	}
	if out, _, _ := e.run("profile", "list"); strings.Contains(out, "work") {
		t.Errorf("still listed: %q", out)
	}
}

func TestProfile_Rename(t *testing.T) {
	e := newEnv(t)
	e.run("profile", "add", "work", fixture2(t))
	if _, _, code := e.run("profile", "rename", "work", "job"); code != 0 {
		t.Fatal(code)
	}
	if out, _, _ := e.run("profile", "list"); !strings.Contains(out, "job") {
		t.Errorf("%q", out)
	}
}

func TestProfile_DefaultAliasCaseInsensitive(t *testing.T) {
	e := newEnv(t)
	dir2 := fixture2(t)
	e.run("profile", "add", "work", dir2)
	e.run("profile", "use", "work")
	for _, alias := range []string{"Default", "DEFAULT"} {
		if out, se, code := e.run("--profile", alias, "list"); code != 0 || !strings.Contains(out, "Alpha work") {
			t.Fatalf("--profile %s: %d %q %q", alias, code, out, se)
		}
	}
	unsetEnv(t)
	out, se, code := e.run("profile", "use", "DEFAULT")
	if code != 0 || !strings.Contains(out, "Active profile: default") {
		t.Fatalf("use DEFAULT: %d %q %q", code, out, se)
	}
	out, _, code = e.run("profile", "use", "WORK")
	if code != 0 || !strings.Contains(out, "Active profile: work\n") {
		t.Fatalf("use WORK should print the stored name: %d %q", code, out)
	}
}

func TestProfile_ListNotesEnvOverride(t *testing.T) {
	e := newEnv(t)
	env := e.f.Config().ConfigDir
	out, _, _ := e.run("profile", "list")
	if !strings.Contains(out, "(CLAUDE_CONFIG_DIR is set: "+env+" is used in this shell)") {
		t.Errorf("text: %q", out)
	}
	out, _, _ = e.run("profile", "list", "--json")
	envJSON, _ := json.Marshal(env)
	if !strings.Contains(out, `"envOverride": `+string(envJSON)) {
		t.Errorf("json: %q", out)
	}
	unsetEnv(t)
	out, _, _ = e.run("profile", "list")
	if strings.Contains(out, "CLAUDE_CONFIG_DIR") {
		t.Errorf("no env: %q", out)
	}
	if out, _, _ = e.run("profile", "list", "--json"); strings.Contains(out, "envOverride") {
		t.Errorf("no env json: %q", out)
	}
	// --profile wins over the env var: no note.
	t.Setenv("CLAUDE_CONFIG_DIR", env)
	if out, _, _ = e.run("--profile", "default", "profile", "list"); strings.Contains(out, "CLAUDE_CONFIG_DIR is set") {
		t.Errorf("--profile: %q", out)
	}
}

func TestRestore_ForeignFolder(t *testing.T) {
	e := newEnv(t)
	dir2 := fixture2(t)
	e.run("profile", "add", "work", dir2)
	td := e.toolDir(t)
	mk := func(id, cfgDir string) {
		m := &backup.Manifest{ID: id, Op: "delete", Created: time.Now(), ConfigDir: cfgDir}
		if err := os.MkdirAll(filepath.Join(td, "backups", id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := m.Save(td); err != nil {
			t.Fatal(err)
		}
	}
	mk("20261217-000000-aaaa", dir2)
	other := t.TempDir()
	mk("20261217-000000-bbbb", other)

	_, se, code := e.run("restore", "20261217-000000-aaaa", "-y")
	want := `backup 20261217-000000-aaaa belongs to ` + dir2 + ` (profile "work"); rerun with --profile work`
	if code != 2 || !strings.Contains(se, want) {
		t.Fatalf("profile: %d %q", code, se)
	}
	_, se, code = e.run("restore", "20261217-000000-bbbb", "-y")
	if code != 2 || !strings.Contains(se, "backup 20261217-000000-bbbb belongs to "+other+"\n") {
		t.Fatalf("no profile: %d %q", code, se)
	}
	out, _, _ := e.run("restore", "--list")
	if !strings.Contains(out, "FOLDER") || !strings.Contains(out, "work") || !strings.Contains(out, other) {
		t.Fatalf("list: %q", out)
	}
	// From the right profile the check passes (the plan itself may then fail
	// for this hand-made backup, but not with the folder message).
	_, se, _ = e.run("--profile", "work", "restore", "20261217-000000-aaaa", "-y")
	if strings.Contains(se, "belongs to") {
		t.Fatalf("matching folder rejected: %q", se)
	}
}
