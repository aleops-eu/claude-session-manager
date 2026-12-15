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

func newEnv(t *testing.T, f *testfix.Fix) Env {
	t.Helper()
	cfg := f.Config()
	ss, err := session.Scan(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return Env{Cfg: cfg, ToolDir: t.TempDir(), Sessions: ss}
}

func gone(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Lstat(p); !os.IsNotExist(err) {
		t.Errorf("%s should be gone (err=%v)", p, err)
	}
}

func present(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Lstat(p); err != nil {
		t.Errorf("%s should exist: %v", p, err)
	}
}

func TestRename(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("app"), testfix.SessionOpts{})
	env := newEnv(t, f)
	p, err := PlanRename(env, id, "  new name ")
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if err := ApplyRename(env, p, "  new name "); err != nil {
		t.Fatal(err)
	}
	for _, s := range newEnv(t, f).Sessions {
		if s.ID == id && s.Name != "new name" {
			t.Errorf("name = %q", s.Name)
		}
	}
}

func TestRename_Empty(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("app"), testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanRename(env, id, "   ")
	if len(p.Blockers) == 0 {
		t.Fatal("want blocker")
	}
	if err := ApplyRename(env, p, "   "); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
}

func TestRename_Running(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, testfix.SessionOpts{})
	f.AddRunning(os.Getpid(), id, root)
	env := newEnv(t, f)
	p, _ := PlanRename(env, id, "x")
	if len(p.Blockers) == 0 || !strings.Contains(p.Blockers[0].Reason, "running") {
		t.Fatalf("blockers = %v", p.Blockers)
	}
	if err := ApplyRename(env, p, "x"); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
}

func TestApply_RechecksRunning(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{id})
	if len(p.Blockers) != 0 {
		t.Fatal(p.Blockers)
	}
	f.AddRunning(os.Getpid(), id, root) // became running after planning
	_, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{id: true}})
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	present(t, p.Target.File)
	noBackups(t, env)
}

func TestDelete_RemovesTails(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, testfix.SessionOpts{WithSubagent: true, WithFileHistory: true})
	other := f.AddSession(root, testfix.SessionOpts{})
	f.WriteHistory(
		fmt.Sprintf(`{"display":"a","project":%s,"sessionId":%q}`, jsonStr(root), id),
		fmt.Sprintf(`{"display":"b","project":%s,"sessionId":%q}`, jsonStr(root), other))
	env := newEnv(t, f)
	p, err := PlanDelete(env, []string{id})
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if p.MemoryDeletable {
		t.Error("not last session")
	}
	m, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{id: true}})
	if err != nil {
		t.Fatal(err)
	}
	s := p.Target
	gone(t, s.File)
	for _, tp := range s.TailPaths {
		gone(t, tp)
	}
	if len(s.TailPaths) != 2 {
		t.Errorf("tails = %v", s.TailPaths)
	}
	present(t, root)
	present(t, filepath.Join(s.ProjectDir, other+".jsonl"))
	h, _ := os.ReadFile(f.Config().HistoryFile())
	if strings.Contains(string(h), id) || !strings.Contains(string(h), other) {
		t.Errorf("history = %s", h)
	}
	if !strings.Contains(string(m.HistoryLines), id) {
		t.Errorf("manifest history = %s", m.HistoryLines)
	}
	got := map[string]bool{}
	for _, e := range m.Entries {
		got[e.Orig] = true
	}
	for _, w := range append([]string{s.File}, s.TailPaths...) {
		if !got[w] {
			t.Errorf("backup lacks %s", w)
		}
	}
	ld, err := backup.Load(env.ToolDir, m.ID)
	if err != nil || !strings.Contains(string(ld.HistoryLines), id) {
		t.Errorf("saved manifest lacks history lines: %v", err)
	}
}

func TestDelete_LastSessionKeepsMemoryByDefault(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("app"), testfix.SessionOpts{WithMemory: true})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{id})
	if !p.MemoryDeletable {
		t.Fatal("want MemoryDeletable")
	}
	if _, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{id: true}}); err != nil {
		t.Fatal(err)
	}
	present(t, filepath.Join(p.Target.ProjectDir, "memory", "MEMORY.md"))
}

func TestDelete_LastSessionWithMemory(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("app"), testfix.SessionOpts{WithMemory: true, WithSubagent: true})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{id})
	m, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{id: true}, IncludeMemory: true})
	if err != nil {
		t.Fatal(err)
	}
	gone(t, p.Target.ProjectDir)
	found := false
	for _, e := range m.Entries {
		if strings.HasSuffix(e.Orig, "memory") {
			found = true
		}
	}
	if !found {
		t.Error("memory not backed up")
	}
}

func TestDelete_NotLastSession_MemoryNotDeletable(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	a := f.AddSession(root, testfix.SessionOpts{WithMemory: true})
	f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{a})
	if p.MemoryDeletable {
		t.Fatal("must not be deletable")
	}
	_, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{a: true}, IncludeMemory: true})
	if err == nil {
		t.Fatal("IncludeMemory must be refused")
	}
	present(t, p.Target.File)
}

func TestDelete_NoCwdAllowed(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("app"), testfix.SessionOpts{NoCwd: true})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{id})
	if p.Target.Root != "" || len(p.Blockers) != 0 {
		t.Fatalf("root=%q blockers=%v", p.Target.Root, p.Blockers)
	}
	if _, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{id: true}}); err != nil {
		t.Fatal(err)
	}
	gone(t, p.Target.File)
}

func TestDelete_ConsentMissing(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{a, b})
	_, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{a: true}})
	var cm *ConsentMissingError
	if !errors.Is(err, ErrConsentMissing) || !errors.As(err, &cm) || len(cm.Missing) != 1 || cm.Missing[0] != b {
		t.Fatalf("err = %v", err)
	}
	present(t, p.Affected[0].Session.File)
}

func TestDelete_RefusesPathOutsideConfig(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("app"), testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{id})
	victim := filepath.Join(t.TempDir(), "precious")
	os.WriteFile(victim, []byte("x"), 0o644)
	p.Remove = append(p.Remove, victim)
	if _, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{id: true}}); err == nil {
		t.Fatal("want error")
	}
	present(t, victim)
	present(t, p.Target.File)
}

func TestDelete_BlockersBlockApply(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, testfix.SessionOpts{})
	f.AddRunning(os.Getpid(), id, root)
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{id})
	if len(p.Blockers) == 0 {
		t.Fatal("want blockers")
	}
	if _, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{id: true}}); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
}

func TestRename_RechecksRunning(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanRename(env, id, "x")
	f.AddRunning(os.Getpid(), id, root)
	if err := ApplyRename(env, p, "x"); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
}

func TestDelete_MemoryRecheckedAtApply(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, testfix.SessionOpts{WithMemory: true})
	env := newEnv(t, f)
	p, _ := PlanDelete(env, []string{id})
	if !p.MemoryDeletable {
		t.Fatal("want MemoryDeletable at plan time")
	}
	// A new session appears in the same project after planning.
	late := p.Target.ProjectDir + "/late.jsonl"
	os.WriteFile(late, []byte("{}\n"), 0o644)
	_, err := ApplyDelete(env, p, Consent{Sessions: map[string]bool{id: true}, IncludeMemory: true})
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	present(t, p.Target.File)
	present(t, filepath.Join(p.Target.ProjectDir, "memory", "MEMORY.md"))
}
