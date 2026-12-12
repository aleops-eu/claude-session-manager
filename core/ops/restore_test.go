package ops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/testfix"
)

func rescan(t *testing.T, env Env, f *testfix.Fix) Env {
	t.Helper()
	ss, err := session.Scan(f.Config(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env.Sessions = ss
	return env
}

func TestRestore_Delete(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{WithSubagent: true, Title: "keep me"})
	f.WriteHistory(fmt.Sprintf(`{"display":"a","project":%q,"sessionId":%q}`, root, a))
	env := newEnv(t, f)
	before := snapshot(t, f.Config().ConfigDir)
	orig := scanByID(t, f)[a]
	p, err := PlanDelete(env, []string{a})
	if err != nil {
		t.Fatal(err)
	}
	m, err := ApplyDelete(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	gone(t, orig.File)

	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) != 0 || rp.Op != "restore-delete" {
		t.Fatal(err, rp.Blockers, rp.Op)
	}
	if err := ApplyRestore(env, rp, consentAll(rp)); err != nil {
		t.Fatal(err)
	}
	got := scanByID(t, f)[a]
	if got.ID != a || got.Name != orig.Name || got.Root != orig.Root {
		t.Errorf("restored %+v want %+v", got, orig)
	}
	if h := mustRead(t, f.Config().HistoryFile()); !strings.Contains(h, a) {
		t.Errorf("history = %q", h)
	}
	sameSnapshot(t, "after restore", before, snapshot(t, f.Config().ConfigDir))
	ld, _ := backup.Load(env.ToolDir, m.ID)
	if ld.RestoredAt == nil {
		t.Error("manifest not marked restored")
	}
	rp2, err := PlanRestore(env, m.ID)
	if err != nil || len(rp2.Blockers) == 0 {
		t.Errorf("second restore must be blocked: %v %v", err, rp2.Blockers)
	}
	if err := ApplyRestore(env, rp2, consentAll(rp2)); err == nil {
		t.Error("apply of blocked plan succeeded")
	}
}

func TestRestore_DeleteMissingHistoryCreated(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	f.WriteHistory(fmt.Sprintf(`{"display":"a","project":%q,"sessionId":%q}`, root, a))
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{a})
	m, err := ApplyDelete(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(f.Config().HistoryFile())
	rp, _ := PlanRestore(env, m.ID)
	if err := ApplyRestore(env, rp, consentAll(rp)); err != nil {
		t.Fatal(err)
	}
	if h := mustRead(t, f.Config().HistoryFile()); !strings.Contains(h, a) {
		t.Errorf("history = %q", h)
	}
}

func TestRestore_DeleteData_FolderStillTrashed(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	stubTrash(t, nil)
	p, err := PlanDeleteWithData(env, a)
	if err != nil {
		t.Fatal(err)
	}
	m, err := ApplyDeleteWithData(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	// the stub trash left the folder in place; simulate a real trash
	os.RemoveAll(root)
	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) != 0 || rp.Op != "restore-delete-data" {
		t.Fatal(err, rp.Blockers, rp.Op)
	}
	if !hasWarning(rp.Warnings, "Move the folder "+root+" back out of the Trash first; otherwise the restored sessions will show 'folder missing'") {
		t.Errorf("warnings = %v", rp.Warnings)
	}
	if err := ApplyRestore(env, rp, consentAll(rp)); err != nil {
		t.Fatal(err)
	}
	if s := scanByID(t, f)[a]; !s.RootMissing {
		t.Error("expected folder-missing flag")
	}
}

func TestRestore_Move(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	sub := nested(t, root, "admin")
	os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o640)
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(sub, testfix.SessionOpts{})
	f.WriteHistory(fmt.Sprintf(`{"display":"a","project":%q,"sessionId":%q}`, root, a))
	f.WriteGlobalJSON(fmt.Sprintf("{\n  \"projects\": {\n    %q: {}\n  }\n}\n", root))
	env := newEnv(t, f)
	newRoot := filepath.Join(destDir(t), "acme")
	stubGit(t, nil)
	p, err := PlanMove(env, a, newRoot)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	m, err := ApplyMove(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	env = rescan(t, env, f)
	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) != 0 || rp.Op != "restore-move" {
		t.Fatal(err, rp.Blockers, rp.Op)
	}
	if err := ApplyRestore(env, rp, consentAll(rp)); err != nil {
		t.Fatal(err)
	}
	present(t, filepath.Join(root, "main.go"))
	gone(t, newRoot)
	ss := scanByID(t, f)
	if ss[a].Root != root || ss[b].Root != sub {
		t.Errorf("roots %q %q", ss[a].Root, ss[b].Root)
	}
	ld, _ := backup.Load(env.ToolDir, m.ID)
	if ld.RestoredAt == nil {
		t.Error("manifest not marked restored")
	}
}

func TestRestore_MoveSessionGone(t *testing.T) {
	m := &backup.Manifest{ID: "x1", Op: "move", Move: &backup.MoveInfo{OldRoot: "/a", NewRoot: "/b", SessionIDs: []string{"abcdef12-0000"}}}
	env := Env{ToolDir: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(env.ToolDir, "backups", "x1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(env.ToolDir); err != nil {
		t.Fatal(err)
	}
	rp, err := PlanRestore(env, "x1")
	if err != nil || len(rp.Blockers) != 1 || !strings.Contains(rp.Blockers[0].Reason, "session abcdef12 no longer exists") {
		t.Errorf("%v %v", err, rp.Blockers)
	}
}

func TestRestore_Conflict(t *testing.T) {
	f := testfix.New(t)
	a := f.AddSession(f.ProjectRoot("acme"), testfix.SessionOpts{})
	env := newEnv(t, f)
	file := scanByID(t, f)[a].File
	p, _ := PlanDelete(env, []string{a})
	m, err := ApplyDelete(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(file, []byte("new\n"), 0o600)
	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) == 0 || !strings.Contains(rp.Blockers[0].Reason, file) {
		t.Fatalf("%v %v", err, rp.Blockers)
	}
	if err := ApplyRestore(env, rp, consentAll(rp)); err == nil {
		t.Error("apply must fail")
	}
	// conflict appearing after planning is caught at apply
	os.Remove(file)
	rp, _ = PlanRestore(env, m.ID)
	os.WriteFile(file, []byte("new\n"), 0o600)
	if err := ApplyRestore(env, rp, consentAll(rp)); err == nil || mustRead(t, file) != "new\n" {
		t.Errorf("recheck failed: %v", err)
	}
}

func TestRestore_Rename(t *testing.T) {
	env := Env{ToolDir: t.TempDir()}
	os.MkdirAll(filepath.Join(env.ToolDir, "backups", "r1"), 0o755)
	(&backup.Manifest{ID: "r1", Op: "rename"}).Save(env.ToolDir)
	rp, err := PlanRestore(env, "r1")
	if err != nil || len(rp.Blockers) != 1 || !strings.Contains(rp.Blockers[0].Reason, "rename again") {
		t.Errorf("%v %v", err, rp.Blockers)
	}
}

func TestRestore_RefusesOutsideConfig(t *testing.T) {
	f := testfix.New(t)
	env := newEnv(t, f)
	os.MkdirAll(filepath.Join(env.ToolDir, "backups", "o1", "files"), 0o755)
	os.WriteFile(filepath.Join(env.ToolDir, "backups", "o1", "files", "x"), []byte("x"), 0o600)
	out := filepath.Join(t.TempDir(), "x")
	(&backup.Manifest{ID: "o1", Op: "delete", Entries: []backup.Entry{{Orig: out, Stored: "files/x"}}}).Save(env.ToolDir)
	rp, err := PlanRestore(env, "o1")
	if err != nil || len(rp.Blockers) == 0 {
		t.Fatalf("plan must block: %v %v", err, rp.Blockers)
	}
	rp.Blockers = nil // even a tampered plan must be refused at apply
	if err := ApplyRestore(env, rp, consentAll(rp)); err == nil {
		t.Error("expected refusal")
	}
	gone(t, out)
}

func TestRestore_RunningSessionBlocksWithFreshEnv(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{a})
	m, err := ApplyDelete(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	env = rescan(t, env, f) // the deleted session is absent from the fresh scan
	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) != 0 {
		t.Fatal(err, rp.Blockers)
	}
	f.AddRunning(os.Getpid(), a, root)
	err = ApplyRestore(env, rp, consentAll(rp))
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	present(t, filepath.Join(env.ToolDir, "backups", m.ID, "manifest.json"))
}

func TestRestore_PartialFailureRollsBack(t *testing.T) {
	f := testfix.New(t)
	env := newEnv(t, f)
	cfg := f.Config()
	bdir := filepath.Join(env.ToolDir, "backups", "p1", "files")
	os.MkdirAll(bdir, 0o755)
	os.WriteFile(filepath.Join(bdir, "one"), []byte("1"), 0o600)
	o1 := filepath.Join(cfg.ConfigDir, "newdir", "sub", "one")
	o2 := filepath.Join(cfg.ConfigDir, "newdir", "two")
	m := &backup.Manifest{ID: "p1", Op: "delete", Entries: []backup.Entry{
		{Orig: o1, Stored: "files/one"}, {Orig: o2, Stored: "files/missing"}}}
	m.Save(env.ToolDir)
	rp, err := PlanRestore(env, "p1")
	if err != nil || len(rp.Blockers) != 0 {
		t.Fatal(err, rp.Blockers)
	}
	if err := ApplyRestore(env, rp, consentAll(rp)); err == nil {
		t.Fatal("expected error")
	}
	gone(t, o1)
	gone(t, filepath.Join(cfg.ConfigDir, "newdir"))
	ld, err := backup.Load(env.ToolDir, "p1")
	if err != nil || ld.RestoredAt != nil {
		t.Errorf("manifest: %+v %v", ld, err)
	}
	present(t, filepath.Join(bdir, "one"))
}
