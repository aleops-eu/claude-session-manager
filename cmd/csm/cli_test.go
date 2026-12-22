package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/testfix"
	"github.com/alexleyn/csm/core/toolconfig"
	"github.com/alexleyn/csm/internal/appname"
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
	claudeEnv  []string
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
	t.Setenv("AppData", filepath.Join(e.home, "appdata")) // os.UserConfigDir on Windows
	return e
}

func (e *env) run(args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	a := &app{in: strings.NewReader(e.stdin), out: &out, err: &errb, isTTY: func() bool { return e.tty },
		runClaude: func(dir string, args, env []string) error {
			e.claudeArgs = append([]string{dir}, args...)
			e.claudeEnv = env
			return nil
		}}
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

func TestOpen_RemoteControl(t *testing.T) {
	e := newEnv(t)
	_, _, code := e.run("open", e.b, "--remote-control")
	if code != 0 || len(e.claudeArgs) != 4 || e.claudeArgs[3] != "--remote-control" {
		t.Fatalf("code %d args %v", code, e.claudeArgs)
	}
}

func TestRename_DryRunAndBlocked(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("rename", e.b, "Zed", "--dry-run")
	if code != 0 || !strings.Contains(out, "Rename 00000000: 'Beta work' -> 'Zed'") {
		t.Fatalf("code %d out %q", code, out)
	}
	if o, _, _ := e.run("show", e.b); strings.Contains(o, "Zed") {
		t.Error("renamed on dry-run")
	}
	e.f.AddRunning(os.Getpid(), e.b, e.rootB)
	out, _, code = e.run("rename", e.b, "Zed")
	if code != 2 || !strings.Contains(out, "BLOCKED") || !strings.Contains(out, "running") {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestApplyError_RollbackError(t *testing.T) {
	rb := &ops.RollbackError{Cause: errors.New("boom"), Left: []string{"x in y"}, BackupID: "bk1"}
	err := (&app{}).applyError(rb, &backup.Manifest{ID: "bk1"}, "delete-data")
	var ee *exitErr
	if !errors.As(err, &ee) || ee.code != 1 {
		t.Fatalf("%v", err)
	}
	if strings.Contains(ee.msg, "rolled back where possible") || !strings.Contains(ee.msg, rb.Error()) ||
		!strings.Contains(ee.msg, "To recover run: csm restore bk1") {
		t.Errorf("msg %q", ee.msg)
	}
}

func TestGate_ExplicitlyNamedOthersAreConsented(t *testing.T) {
	e := newEnv(t)
	cfg, _ := paths.Detect()
	ss, err := session.Scan(cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	oenv := ops.Env{Cfg: cfg, ToolDir: t.TempDir(), Sessions: ss}
	p, err := ops.PlanDeleteWithData(oenv, e.a)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{out: &bytes.Buffer{}, err: &bytes.Buffer{}}
	if err := a.gate([]ops.Plan{p}, mutOpts{}, map[string]bool{e.a: true}); err == nil {
		t.Fatal("nested session not named: want exit 3")
	}
	if err := a.gate([]ops.Plan{p}, mutOpts{}, map[string]bool{e.a: true, e.c: true}); err != nil {
		t.Fatalf("named nested session should be consented: %v", err)
	}
	// CLI level: the nested plan is de-duplicated and the dry-run succeeds.
	out, _, code := e.run("rm", e.a, e.c, "--with-data", "--dry-run")
	if code != 0 || strings.Count(out, "Plan: delete-data") != 1 {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestMvInto_OneBlocked_Exit2(t *testing.T) {
	e := newEnv(t)
	e.f.AddRunning(os.Getpid(), e.b, e.rootB)
	dest := filepath.Join(e.home, "dest")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, code := e.run("mv", e.b, e.c, "--into", dest, "-y")
	if code != 2 {
		t.Fatalf("code %d", code)
	}
	if _, err := os.Stat(e.rootB); err != nil {
		t.Error("beta moved")
	}
	if _, err := os.Stat(filepath.Join(e.rootA, "sub")); err != nil {
		t.Error("sub moved although another plan was blocked")
	}
}

func TestRestore_NoTTY_Exit4_DryRun(t *testing.T) {
	e := newEnv(t)
	if _, _, code := e.run("rm", e.b, "-y"); code != 0 {
		t.Fatal("rm")
	}
	out, _, _ := e.run("restore", "--list")
	id := strings.Fields(strings.Split(strings.TrimSpace(out), "\n")[1])[0]
	if _, _, code := e.run("restore", id); code != 4 {
		t.Fatalf("want 4, got %d", code)
	}
	if _, _, code := e.run("restore", id, "--dry-run"); code != 0 {
		t.Fatalf("dry-run code %d", code)
	}
	if _, err := os.Stat(e.sessionFile(e.b)); err == nil {
		t.Error("restored without confirmation")
	}
}

func TestPlanWithData_SymlinkedNestedCollapsed(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "lnk")
	if err := os.Symlink(root, link); err != nil {
		t.Skip("no symlinks")
	}
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(filepath.Join(link, "sub"), testfix.SessionOpts{})
	ss, err := session.Scan(f.Config(), "")
	if err != nil {
		t.Fatal(err)
	}
	plans, err := ops.PlanDeleteWithDataMany(ops.Env{Cfg: f.Config(), ToolDir: t.TempDir(), Sessions: ss}, []string{b, a})
	if err != nil || len(plans) != 1 || plans[0].Target.ID != a {
		t.Fatalf("err=%v plans=%d", err, len(plans))
	}
}

func TestApplyError_NonRollbackWithManifest(t *testing.T) {
	a := &app{toolDir: "/tool"}
	err := a.applyError(errors.New("remove failed"), &backup.Manifest{ID: "bk2", Op: "delete-data"}, "delete-data")
	var ee *exitErr
	if !errors.As(err, &ee) || ee.code != 1 {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(ee.msg, "remove failed") || !strings.Contains(ee.msg, "Backup: bk2. To recover run: csm restore bk2") {
		t.Errorf("msg %q", ee.msg)
	}
	// blocked/consent errors keep their exit codes but still name the backup
	err = a.applyError(fmt.Errorf("%w: x", ops.ErrBlocked), &backup.Manifest{ID: "bk3"}, "delete-data")
	if !errors.As(err, &ee) || ee.code != 2 || !strings.Contains(ee.msg, "csm restore bk3") {
		t.Errorf("blocked: %v", err)
	}
}

func TestApplyError_MoveRollbackNoRestoreHint(t *testing.T) {
	a := &app{toolDir: "/tool"}
	rb := &ops.RollbackError{Cause: errors.New("boom"), Left: []string{"x in y"}, BackupID: "bk1"}
	err := a.applyError(rb, &backup.Manifest{ID: "bk1", Op: "move"}, "move")
	var ee *exitErr
	if !errors.As(err, &ee) || ee.code != 1 {
		t.Fatalf("%v", err)
	}
	want := "Original Claude files are in " + filepath.Join("/tool", "backups", "bk1", "files") + "; see manifest.json there."
	if strings.Contains(ee.msg, "csm restore") || !strings.Contains(ee.msg, want) {
		t.Errorf("msg %q", ee.msg)
	}
}

func TestRestoreMove_NewSessionNeedsYesAll(t *testing.T) {
	e := newEnv(t)
	dest := filepath.Join(e.home, "dest")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, errs, code := e.run("mv", e.b, "--into", dest, "-y"); code != 0 {
		t.Fatalf("mv: %d %s", code, errs)
	}
	out, _, _ := e.run("restore", "--list")
	id := strings.Fields(strings.Split(strings.TrimSpace(out), "\n")[1])[0]
	late := filepath.Join(dest, "beta", "late")
	if err := os.MkdirAll(late, 0o755); err != nil {
		t.Fatal(err)
	}
	e.f.AddSession(late, testfix.SessionOpts{})
	if _, _, code := e.run("restore", id, "-y"); code != 3 {
		t.Fatalf("want 3, got %d", code)
	}
	if _, err := os.Stat(e.rootB); err == nil {
		t.Fatal("restored without --yes-all-sessions")
	}
	if _, errs, code := e.run("restore", id, "-y", "--yes-all-sessions"); code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
	if _, err := os.Stat(e.rootB); err != nil {
		t.Fatal("not restored")
	}
}

func TestPrintPlan_LegendOnlyWithPlusRows(t *testing.T) {
	var buf bytes.Buffer
	a := &app{out: &buf}
	s := session.Session{ID: "11111111-0000"}
	a.printPlan(ops.Plan{Op: "delete", Affected: []ops.Affected{{Session: s, Locked: true}}})
	if strings.Contains(buf.String(), "+ = also affected") {
		t.Errorf("legend without + rows: %q", buf.String())
	}
	buf.Reset()
	a.printPlan(ops.Plan{Op: "delete", Affected: []ops.Affected{{Session: s, Locked: true}, {Session: s}}})
	if !strings.Contains(buf.String(), "+ = also affected") {
		t.Errorf("legend missing: %q", buf.String())
	}
}

func (e *env) toolDir(t *testing.T) string {
	t.Helper()
	td, err := appname.ToolDir()
	if err != nil {
		t.Fatal(err)
	}
	return td
}

func (e *env) mkBackup(t *testing.T, id string, age time.Duration) {
	t.Helper()
	td := e.toolDir(t)
	m := &backup.Manifest{ID: id, Op: "delete", Created: time.Now().Add(-age)}
	if err := os.MkdirAll(filepath.Join(td, "backups", id), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(td); err != nil {
		t.Fatal(err)
	}
}

func (e *env) runTrash(moved *[]string, args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	a := &app{in: strings.NewReader(e.stdin), out: &out, err: &errb, isTTY: func() bool { return e.tty },
		trash: func(p string) error { *moved = append(*moved, p); return nil }}
	code := a.execute(args)
	return out.String(), errb.String(), code
}

func TestPrune_SkippedWhenBackupDaysZero(t *testing.T) {
	e := newEnv(t)
	e.mkBackup(t, "ancient", 400*24*time.Hour)
	zero := 0
	if err := toolconfig.Save(e.toolDir(t), toolconfig.Config{BackupDays: &zero}); err != nil {
		t.Fatal(err)
	}
	if _, errb, code := e.run("restore", "--list"); code != 0 {
		t.Fatalf("%d %s", code, errb)
	}
	if _, err := os.Stat(filepath.Join(e.toolDir(t), "backups", "ancient")); err != nil {
		t.Fatalf("backup should survive: %v", err)
	}
	if err := toolconfig.Save(e.toolDir(t), toolconfig.Config{}); err != nil {
		t.Fatal(err)
	}
	e.run("restore", "--list")
	if _, err := os.Stat(filepath.Join(e.toolDir(t), "backups", "ancient")); err == nil {
		t.Fatal("default retention should prune it")
	}
}

func TestBackupsRm_AllYes(t *testing.T) {
	e := newEnv(t)
	e.mkBackup(t, "b1", time.Hour)
	e.mkBackup(t, "b2", 2*time.Hour)
	var moved []string
	bd := filepath.Join(e.toolDir(t), "backups")
	os.MkdirAll(filepath.Join(bd, "corrupt"), 0o755)
	os.WriteFile(filepath.Join(bd, "corrupt", "manifest.json"), []byte("{"), 0o644)
	os.WriteFile(filepath.Join(bd, "stray.txt"), []byte("x"), 0o644)
	out, errb, code := e.runTrash(&moved, "backups", "rm", "--all", "-y")
	if code != 0 || len(moved) != 2 {
		t.Fatalf("code %d moved %v err %s", code, moved, errb)
	}
	if moved[0] != filepath.Join(bd, "b1") || moved[1] != filepath.Join(bd, "b2") {
		t.Fatalf("moved %v", moved)
	}
	if !strings.Contains(out, "Skipped 1 invalid") {
		t.Fatalf("out %q", out)
	}
}

func TestBackupsRm_NoYesDeletesNothing(t *testing.T) {
	e := newEnv(t)
	e.mkBackup(t, "b1", time.Hour)
	var moved []string
	out, _, code := e.runTrash(&moved, "backups", "rm", "b1")
	if code != exitNoTTY || len(moved) != 0 || !strings.Contains(out, "1 backup") {
		t.Fatalf("code %d moved %v out %q", code, moved, out)
	}
	out, _, code = e.runTrash(&moved, "backups", "rm", "--all")
	if code != exitNoTTY || len(moved) != 0 {
		t.Fatalf("all: code %d moved %v out %q", code, moved, out)
	}
}

func TestBackupsRm_IdsAndErrors(t *testing.T) {
	e := newEnv(t)
	e.mkBackup(t, "b1", time.Hour)
	e.mkBackup(t, "b2", time.Hour)
	var moved []string
	if _, errb, code := e.runTrash(&moved, "backups", "rm", "b1", "-y"); code != 0 || len(moved) != 1 {
		t.Fatalf("code %d moved %v %s", code, moved, errb)
	}
	if _, _, code := e.runTrash(&moved, "backups", "rm", "../x", "-y"); code != exitError {
		t.Fatalf("bad id code %d", code)
	}
	if _, _, code := e.runTrash(&moved, "backups", "rm", "-y"); code != exitError {
		t.Fatalf("no args code %d", code)
	}
	if _, _, code := e.runTrash(&moved, "backups", "rm", "--all", "b2", "-y"); code != exitError {
		t.Fatalf("all+id code %d", code)
	}
}

func TestBackupsRm_PartialFailureExitsNonZero(t *testing.T) {
	e := newEnv(t)
	e.mkBackup(t, "b1", time.Hour)
	e.mkBackup(t, "b2", time.Hour)
	var moved []string
	var out, errb bytes.Buffer
	a := &app{in: strings.NewReader(""), out: &out, err: &errb, isTTY: func() bool { return false },
		trash: func(p string) error {
			if filepath.Base(p) == "b1" {
				return errors.New("boom")
			}
			moved = append(moved, p)
			return nil
		}}
	if code := a.execute([]string{"backups", "rm", "b1", "b2", "-y"}); code == 0 || len(moved) != 1 || !strings.Contains(errb.String(), "b1") {
		t.Fatalf("code %d moved %v err %s", code, moved, errb.String())
	}
}

func TestBackupsRm_DedupesIds(t *testing.T) {
	e := newEnv(t)
	e.mkBackup(t, "b1", time.Hour)
	var moved []string
	out, errb, code := e.runTrash(&moved, "backups", "rm", "b1", "b1", "-y")
	if code != 0 || len(moved) != 1 || !strings.Contains(out, "Would move 1 backup") {
		t.Fatalf("code %d moved %v out %q err %s", code, moved, out, errb)
	}
}

func TestOpen_PassesConfigDir(t *testing.T) {
	e := newEnv(t)
	if _, _, code := e.run("open", e.b); code != 0 {
		t.Fatalf("code %d", code)
	}
	want := "CLAUDE_CONFIG_DIR=" + os.Getenv("CLAUDE_CONFIG_DIR")
	if len(e.claudeEnv) != 1 || e.claudeEnv[0] != want {
		t.Fatalf("env %v, want [%s]", e.claudeEnv, want)
	}
}
