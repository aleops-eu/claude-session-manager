package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/testfix"
)

type env struct {
	f          *testfix.Fix
	a, b, c    string // session ids: a newest, c nested under a's root
	rootA      string
	rootB      string
	home       string
	stdin      string
	tty        bool
	claudeArgs []string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	f := testfix.New(t)
	e := &env{f: f, home: t.TempDir()}
	e.rootA = f.ProjectRoot("alpha")
	e.rootB = f.ProjectRoot("beta")
	sub := filepath.Join(e.rootA, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	e.a = f.AddSession(e.rootA, testfix.SessionOpts{Title: "Alpha work", Start: now.Add(-time.Hour), End: now.Add(-30 * time.Minute)})
	e.b = f.AddSession(e.rootB, testfix.SessionOpts{Title: "Beta work", Start: now.Add(-48 * time.Hour), End: now.Add(-47 * time.Hour)})
	e.c = f.AddSession(sub, testfix.SessionOpts{Start: now.Add(-24 * time.Hour), End: now.Add(-23 * time.Hour)})
	t.Setenv("CLAUDE_CONFIG_DIR", f.Config().ConfigDir)
	t.Setenv("HOME", e.home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(e.home, "xdg"))
	return e
}

func (e *env) run(args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	a := &app{in: strings.NewReader(e.stdin), out: &out, err: &errb, isTTY: func() bool { return e.tty },
		runClaude: func(dir string, args []string) error { e.claudeArgs = append([]string{dir}, args...); return nil }}
	code := a.execute(args)
	return out.String(), errb.String(), code
}

func TestList_DefaultSort(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("list")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 4 {
		t.Fatalf("want header+3 rows, got %q", out)
	}
	if !strings.Contains(lines[1], "Alpha work") {
		t.Errorf("first row should be newest session %s: %q", e.a, lines[1])
	}
	if !strings.Contains(lines[3], "Beta work") {
		t.Errorf("last row should be oldest: %q", lines[3])
	}
	if !strings.Contains(lines[0], "UID") || !strings.Contains(lines[0], "MSGS") {
		t.Errorf("header: %q", lines[0])
	}
	if !strings.Contains(out, `"hi"`) {
		t.Errorf("unnamed session should show quoted first prompt: %q", out)
	}
}

func TestList_Filter(t *testing.T) {
	e := newEnv(t)
	e.f.AddRunning(os.Getpid(), e.b, e.rootB)
	out, _, code := e.run("list", "--filter", "running")
	if code != 0 || !strings.Contains(out, "Beta work") || strings.Contains(out, "Alpha work") {
		t.Errorf("code %d out %q", code, out)
	}
	if !strings.Contains(out, "●") {
		t.Errorf("running marker missing: %q", out)
	}
}

func TestList_JSON(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("list", "--json", "--sort", "name", "--asc")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var v []map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if len(v) != 3 {
		t.Fatalf("want 3, got %d", len(v))
	}
	if v[0]["id"] == nil || v[0]["meta"] == nil {
		t.Errorf("fields: %v", v[0])
	}
}

func TestShow(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("show", e.a)
	if code != 0 || !strings.Contains(out, e.a) || !strings.Contains(out, "Alpha work") {
		t.Errorf("code %d out %q", code, out)
	}
	_, _, code = e.run("show", "zzzz")
	if code != 1 {
		t.Errorf("unknown uid: code %d", code)
	}
}

func TestRename(t *testing.T) {
	e := newEnv(t)
	_, _, code := e.run("rename", e.b, "New name")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	out, _, _ := e.run("show", e.b)
	if !strings.Contains(out, "New name") {
		t.Errorf("not renamed: %q", out)
	}
}

func TestRm_OthersWithoutFlag_Exit3(t *testing.T) {
	e := newEnv(t)
	e.tty = true
	e.stdin = "y\n"
	out, errb, code := e.run("rm", e.a, "--with-data")
	if code != 3 {
		t.Fatalf("code %d out %q err %q", code, out, errb)
	}
	if !strings.Contains(out+errb, "hi") {
		t.Errorf("nested session must be listed: %q %q", out, errb)
	}
	if _, err := os.Stat(e.rootA); err != nil {
		t.Errorf("folder must remain: %v", err)
	}
}

func TestRm_DryRun_NoChanges(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("rm", e.b, "--dry-run")
	if code != 0 || !strings.Contains(out, "Beta work") {
		t.Fatalf("code %d out %q", code, out)
	}
	if _, err := os.Stat(e.sessionFile(e.b)); err != nil {
		t.Errorf("transcript removed on dry-run: %v", err)
	}
}

func (e *env) sessionFile(id string) string {
	m, _ := filepath.Glob(filepath.Join(e.f.Config().ProjectsDir(), "*", id+".jsonl"))
	if len(m) == 0 {
		return "/nonexistent"
	}
	return m[0]
}

func TestRm_NotTTY_Exit4(t *testing.T) {
	e := newEnv(t)
	_, _, code := e.run("rm", e.b)
	if code != 4 {
		t.Fatalf("code %d", code)
	}
	if _, err := os.Stat(e.sessionFile(e.b)); err != nil {
		t.Errorf("removed: %v", err)
	}
}

func TestRm_PromptDeclineAndAccept(t *testing.T) {
	e := newEnv(t)
	e.tty = true
	e.stdin = "n\n"
	out, _, code := e.run("rm", e.b)
	if code != 0 || !strings.Contains(out, "Cancelled.") {
		t.Fatalf("code %d out %q", code, out)
	}
	if _, err := os.Stat(e.sessionFile(e.b)); err != nil {
		t.Fatal("removed after decline")
	}
	e.stdin = "y\n"
	_, errb, code := e.run("rm", e.b)
	if code != 0 {
		t.Fatalf("code %d %s", code, errb)
	}
	if _, err := os.Stat(e.sessionFile(e.b)); err == nil {
		t.Error("transcript still present")
	}
}

func TestRm_YesFlag(t *testing.T) {
	e := newEnv(t)
	_, errb, code := e.run("rm", e.b, "-y")
	if code != 0 {
		t.Fatalf("code %d %s", code, errb)
	}
	if _, err := os.Stat(e.sessionFile(e.b)); err == nil {
		t.Error("transcript still present")
	}
}

func TestMv_Blocked_Exit2(t *testing.T) {
	e := newEnv(t)
	e.f.AddRunning(os.Getpid(), e.b, e.rootB)
	out, errb, code := e.run("mv", e.b, filepath.Join(e.home, "dest"), "-y")
	if code != 2 {
		t.Fatalf("code %d out %q err %q", code, out, errb)
	}
	if !strings.Contains(out+errb, "running") {
		t.Errorf("reason missing: %q %q", out, errb)
	}
}

func TestMv_DryRun(t *testing.T) {
	e := newEnv(t)
	dest := filepath.Join(e.home, "dest")
	out, _, code := e.run("mv", e.b, dest, "--dry-run")
	if code != 0 || !strings.Contains(out, "dest") {
		t.Fatalf("code %d out %q", code, out)
	}
	if _, err := os.Stat(e.rootB); err != nil {
		t.Errorf("moved on dry-run")
	}
}

func TestMv_OthersExit3(t *testing.T) {
	e := newEnv(t)
	_, _, code := e.run("mv", e.a, filepath.Join(e.home, "dest"), "-y")
	if code != 3 {
		t.Fatalf("code %d", code)
	}
}

func TestConfigSet_Invalid(t *testing.T) {
	e := newEnv(t)
	_, errb, code := e.run("config", "set", "cleanupPeriodDays", "0")
	if code != 1 || errb == "" {
		t.Fatalf("code %d err %q", code, errb)
	}
	_, _, code = e.run("config", "set", "bogus", "1")
	if code != 1 {
		t.Fatalf("unknown key code %d", code)
	}
}

func TestConfigSetGet(t *testing.T) {
	e := newEnv(t)
	if _, errb, code := e.run("config", "set", "cleanupPeriodDays", "14"); code != 0 {
		t.Fatalf("code %d %s", code, errb)
	}
	out, _, code := e.run("config", "get", "cleanupPeriodDays")
	if code != 0 || strings.TrimSpace(out) != "14" {
		t.Fatalf("code %d out %q", code, out)
	}
	out, _, _ = e.run("config", "preview", "1")
	if !strings.Contains(out, "1 session(s)") {
		t.Errorf("preview: %q", out)
	}
}

func TestRestoreList(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("restore", "--list")
	if code != 0 || !strings.Contains(out, "No backups") {
		t.Fatalf("empty: code %d out %q", code, out)
	}
	if _, errb, code := e.run("rm", e.b, "-y"); code != 0 {
		t.Fatalf("rm: %d %s", code, errb)
	}
	out, _, code = e.run("restore", "--list")
	if code != 0 || !strings.Contains(out, "delete") {
		t.Fatalf("code %d out %q", code, out)
	}
	id := strings.Fields(strings.Split(strings.TrimSpace(out), "\n")[1])[0]
	if _, errb, code := e.run("restore", id, "-y"); code != 0 {
		t.Fatalf("restore: %d %s", code, errb)
	}
	if _, err := os.Stat(e.sessionFile(e.b)); err != nil {
		t.Errorf("not restored: %v", err)
	}
}

func TestOpen(t *testing.T) {
	e := newEnv(t)
	_, _, code := e.run("open", e.b)
	if code != 0 || len(e.claudeArgs) != 3 || e.claudeArgs[0] != e.rootB || e.claudeArgs[1] != "--resume" || e.claudeArgs[2] != e.b {
		t.Fatalf("code %d args %v", code, e.claudeArgs)
	}
	os.RemoveAll(e.rootB)
	_, _, code = e.run("open", e.b)
	if code != 1 {
		t.Errorf("missing root: code %d", code)
	}
}
