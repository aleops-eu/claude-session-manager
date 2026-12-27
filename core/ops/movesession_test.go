package ops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/testfix"
)

func hasBlocker(bs []Blocker, part string) bool {
	for _, b := range bs {
		if strings.Contains(b.Reason, part) {
			return true
		}
	}
	return false
}

func histLine(display, project, id string) string {
	return fmt.Sprintf(`{"display":%q,"project":%s,"sessionId":%q}`, display, jsonStr(project), id)
}

func TestMoveSession_Basic(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootB := f.ProjectRoot("webos")
	os.WriteFile(filepath.Join(rootA, "a.txt"), []byte("A"), 0o644)
	os.WriteFile(filepath.Join(rootB, "b.txt"), []byte("B"), 0o644)
	a := f.AddSession(rootA, testfix.SessionOpts{WithSubagent: true, WithMemory: true})
	other := f.AddSession(rootA, testfix.SessionOpts{})
	f.WriteHistory(histLine("a", rootA, a), histLine("o", rootA, other))
	env := newEnv(t, f)
	beforeA, beforeB := snapshot(t, rootA), snapshot(t, rootB)
	otherBytes := mustRead(t, filepath.Join(encDir(t, f, rootA), other+".jsonl"))

	p, err := PlanMoveSession(env, []string{a}, rootB)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if p.Op != "move-session" || p.NewRoot != rootB || len(p.Affected) != 1 || p.Affected[0].Session.ID != a || !p.Affected[0].Locked {
		t.Fatalf("plan = %+v", p)
	}
	m, err := ApplyMoveSession(env, p)
	if err != nil {
		t.Fatal(err)
	}
	if m.Op != "move-session" || m.MoveSession == nil || m.MoveSession.Dest != rootB ||
		len(m.MoveSession.Sessions) != 1 || m.MoveSession.Sessions[0].OldRoot != rootA {
		t.Fatalf("manifest = %+v", m)
	}
	if ld, err := backup.Load(env.ToolDir, m.ID); err != nil || ld.MoveSession == nil || ld.MoveSession.Sessions[0].Files[0].Size == 0 {
		t.Fatalf("saved manifest: %+v %v", ld, err)
	}
	gone(t, filepath.Join(encDir(t, f, rootA), a+".jsonl"))
	gone(t, filepath.Join(encDir(t, f, rootA), a))
	present(t, filepath.Join(encDir(t, f, rootB), a+".jsonl"))
	present(t, filepath.Join(encDir(t, f, rootB), a, "subagents", "agent-a1.jsonl"))
	present(t, filepath.Join(encDir(t, f, rootA), "memory", "MEMORY.md"))
	gone(t, filepath.Join(encDir(t, f, rootB), "memory"))
	if got := mustRead(t, filepath.Join(encDir(t, f, rootA), other+".jsonl")); got != otherBytes {
		t.Error("the other session changed")
	}
	ss := scanByID(t, f)
	if ss[a].Root != rootB || ss[other].Root != rootA {
		t.Errorf("roots: a=%q other=%q", ss[a].Root, ss[other].Root)
	}
	h := mustRead(t, f.Config().HistoryFile())
	if !strings.Contains(h, histLine("a", rootB, a)) || !strings.Contains(h, histLine("o", rootA, other)) {
		t.Errorf("history = %s", h)
	}
	sameSnapshot(t, "rootA", beforeA, snapshot(t, rootA))
	sameSnapshot(t, "rootB", beforeB, snapshot(t, rootB))
}

func TestMoveSession_NestedCwdKept(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	sub := nested(t, rootA, "sub")
	rootB := f.ProjectRoot("webos")
	a := f.AddSession(rootA, testfix.SessionOpts{Cwds: []string{rootA, sub}})
	f.WriteHistory(histLine("a", rootA, a), histLine("s", sub, a))
	env := newEnv(t, f)
	p, err := PlanMoveSession(env, []string{a}, rootB)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if _, err := ApplyMoveSession(env, p); err != nil {
		t.Fatal(err)
	}
	tr := mustRead(t, filepath.Join(encDir(t, f, rootB), a+".jsonl"))
	if !strings.Contains(tr, `"cwd":`+jsonStr(sub)) || !strings.Contains(tr, `"cwd":`+jsonStr(rootB)) ||
		strings.Contains(tr, `"cwd":`+jsonStr(rootA)+",") {
		t.Errorf("transcript = %s", tr)
	}
	h := mustRead(t, f.Config().HistoryFile())
	if !strings.Contains(h, histLine("a", rootB, a)) || !strings.Contains(h, histLine("s", sub, a)) {
		t.Errorf("history = %s", h)
	}
	if got := scanByID(t, f)[a].Root; got != rootB {
		t.Errorf("root = %q", got)
	}
}

func TestMoveSession_Blockers(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootB := f.ProjectRoot("webos")
	a := f.AddSession(rootA, testfix.SessionOpts{})
	run := f.AddSession(rootA, testfix.SessionOpts{})
	dup := f.AddSession(rootA, testfix.SessionOpts{})
	f.AddSession(rootB, testfix.SessionOpts{ID: dup})
	f.AddRunning(os.Getpid(), run, rootA)
	file := filepath.Join(rootB, "file.txt")
	os.WriteFile(file, []byte("x"), 0o644)
	env := newEnv(t, f)

	cases := []struct {
		name, ref, dest, want string
	}{
		{"missing dest", a, filepath.Join(rootB, "nope"), "does not exist"},
		{"dest is a file", a, file, "not a folder"},
		{"dest is current root", a, rootA, "already in"},
		{"running", run, rootB, "running"},
		{"id in dest project dir", filepath.Base(encDir(t, f, rootA)) + "/" + dup, rootB, "already has"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := PlanMoveSession(env, []string{c.ref}, c.dest)
			if err != nil {
				t.Fatal(err)
			}
			if !hasBlocker(p.Blockers, c.want) {
				t.Fatalf("blockers = %v, want %q", p.Blockers, c.want)
			}
			if _, err := ApplyMoveSession(env, p); !errors.Is(err, ErrBlocked) {
				t.Fatalf("apply err = %v", err)
			}
		})
	}
	if _, err := PlanMoveSession(env, nil, rootB); err == nil {
		t.Error("no sessions: want error")
	}
	if _, err := PlanMoveSession(env, []string{a}, " "); err == nil {
		t.Error("empty dest: want error")
	}
}

func TestMoveSession_RechecksDestAtApply(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootB := f.ProjectRoot("webos")
	a := f.AddSession(rootA, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanMoveSession(env, []string{a}, rootB)
	f.AddSession(rootB, testfix.SessionOpts{ID: a}) // appears after planning
	if _, err := ApplyMoveSession(env, p); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	present(t, filepath.Join(encDir(t, f, rootA), a+".jsonl"))
}

func TestMoveSession_TwoRoots(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootB := f.ProjectRoot("webos")
	rootC := f.ProjectRoot("desktop")
	a := f.AddSession(rootA, testfix.SessionOpts{})
	c := f.AddSession(rootC, testfix.SessionOpts{})
	f.WriteHistory(histLine("a", rootA, a), histLine("c", rootC, c))
	env := newEnv(t, f)
	p, err := PlanMoveSession(env, []string{a, c}, rootB)
	if err != nil || len(p.Blockers) != 0 || len(p.Affected) != 2 {
		t.Fatal(err, p.Blockers, p.Affected)
	}
	m, err := ApplyMoveSession(env, p)
	if err != nil {
		t.Fatal(err)
	}
	ss := scanByID(t, f)
	if ss[a].Root != rootB || ss[c].Root != rootB {
		t.Errorf("roots: a=%q c=%q", ss[a].Root, ss[c].Root)
	}
	h := mustRead(t, f.Config().HistoryFile())
	if !strings.Contains(h, histLine("a", rootB, a)) || !strings.Contains(h, histLine("c", rootB, c)) {
		t.Errorf("history = %s", h)
	}
	if len(m.MoveSession.Sessions) != 2 || m.MoveSession.Sessions[1].OldRoot != rootC {
		t.Errorf("manifest = %+v", m.MoveSession)
	}
}

func TestMoveSession_DuplicateSelection(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootC := f.ProjectRoot("desktop")
	rootB := f.ProjectRoot("webos")
	a := f.AddSession(rootA, testfix.SessionOpts{})
	f.AddSession(rootC, testfix.SessionOpts{ID: a})
	env := newEnv(t, f)
	ka := filepath.Base(encDir(t, f, rootA)) + "/" + a
	kc := filepath.Base(encDir(t, f, rootC)) + "/" + a
	p, err := PlanMoveSession(env, []string{ka, kc}, rootB)
	if err != nil {
		t.Fatal(err)
	}
	if !hasBlocker(p.Blockers, "selected twice") {
		t.Fatalf("blockers = %v", p.Blockers)
	}
}

func TestMoveSession_RollbackOnFailure(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootB := f.ProjectRoot("webos")
	a := f.AddSession(rootA, testfix.SessionOpts{WithSubagent: true})
	f.WriteHistory(histLine("a", rootA, a))
	env := newEnv(t, f)
	before := snapshot(t, f.Config().ConfigDir)
	p, _ := PlanMoveSession(env, []string{a}, rootB)
	old := rewriteHistoryExact
	rewriteHistoryExact = func(string, map[string]bool, string, string) error { return fmt.Errorf("disk says no") }
	t.Cleanup(func() { rewriteHistoryExact = old })
	m, err := ApplyMoveSession(env, p)
	if err == nil || m != nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("m=%v err=%v", m, err)
	}
	sameSnapshot(t, "config dir", before, snapshot(t, f.Config().ConfigDir))
	gone(t, encDir(t, f, rootB))
	if ents, _ := os.ReadDir(filepath.Join(env.ToolDir, "backups")); len(ents) != 0 {
		t.Errorf("backup left: %v", ents)
	}
}

func TestRestoreMoveSession(t *testing.T) {
	setup := func(t *testing.T) (*testfix.Fix, Env, string, string, string, *backup.Manifest, map[string]string) {
		f := testfix.New(t)
		rootA := f.ProjectRoot("downloads")
		rootB := f.ProjectRoot("webos")
		a := f.AddSession(rootA, testfix.SessionOpts{WithSubagent: true})
		f.AddSession(rootA, testfix.SessionOpts{})
		f.WriteHistory(histLine("a", rootA, a))
		env := newEnv(t, f)
		before := snapshot(t, f.Config().ConfigDir)
		p, _ := PlanMoveSession(env, []string{a}, rootB)
		m, err := ApplyMoveSession(env, p)
		if err != nil {
			t.Fatal(err)
		}
		return f, rescan(t, env, f), rootA, rootB, a, m, before
	}

	t.Run("ok", func(t *testing.T) {
		f, env, rootA, _, a, m, before := setup(t)
		rp, err := PlanRestore(env, m.ID)
		if err != nil || len(rp.Blockers) != 0 || rp.Op != "restore-move-session" {
			t.Fatal(err, rp.Blockers, rp.Op)
		}
		if err := ApplyRestore(env, rp, Consent{}); err != nil {
			t.Fatal(err)
		}
		sameSnapshot(t, "after restore", before, snapshot(t, f.Config().ConfigDir))
		if got := scanByID(t, f)[a].Root; got != rootA {
			t.Errorf("root = %q", got)
		}
		if ld, _ := backup.Load(env.ToolDir, m.ID); ld.RestoredAt == nil {
			t.Error("manifest not marked restored")
		}
	})

	t.Run("transcript changed", func(t *testing.T) {
		f, env, _, rootB, a, m, _ := setup(t)
		appendLine(t, filepath.Join(encDir(t, f, rootB), a+".jsonl"), `{"type":"summary"}`)
		rp, err := PlanRestore(env, m.ID)
		if err != nil || !hasBlocker(rp.Blockers, "changed since the move") {
			t.Fatal(err, rp.Blockers)
		}
		rp.Blockers = nil
		if err := ApplyRestore(env, rp, Consent{}); !errors.Is(err, ErrBlocked) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("old path occupied", func(t *testing.T) {
		f, env, rootA, _, a, m, _ := setup(t)
		occupied := filepath.Join(encDir(t, f, rootA), a+".jsonl")
		os.WriteFile(occupied, []byte("{}\n"), 0o644)
		rp, err := PlanRestore(env, m.ID)
		if err != nil || !hasBlocker(rp.Blockers, "already exists") {
			t.Fatal(err, rp.Blockers)
		}
		rp.Blockers = nil
		if err := ApplyRestore(env, rp, Consent{}); !errors.Is(err, ErrBlocked) {
			t.Fatalf("err = %v", err)
		}
		if mustRead(t, occupied) != "{}\n" {
			t.Error("occupied file touched")
		}
	})
}

func appendLine(t *testing.T, p, line string) {
	t.Helper()
	fh, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	if _, err := fh.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

func TestMoveSession_LastSessionOfFolder(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootB := f.ProjectRoot("webos")
	a := f.AddSession(rootA, testfix.SessionOpts{})
	env := newEnv(t, f)
	before := snapshot(t, f.Config().ConfigDir)
	p, _ := PlanMoveSession(env, []string{a}, rootB)
	m, err := ApplyMoveSession(env, p)
	if err != nil {
		t.Fatal(err)
	}
	gone(t, encDir(t, f, rootA))
	env = rescan(t, env, f)
	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) != 0 {
		t.Fatal(err, rp.Blockers)
	}
	if err := ApplyRestore(env, rp, Consent{}); err != nil {
		t.Fatal(err)
	}
	gone(t, encDir(t, f, rootB))
	after := snapshot(t, f.Config().ConfigDir)
	// The recreated Claude project folder may differ in mode only.
	delete(before, filepath.Join("projects", filepath.Base(encDir(t, f, rootA)))+"/")
	delete(after, filepath.Join("projects", filepath.Base(encDir(t, f, rootA)))+"/")
	sameSnapshot(t, "after restore", before, after)
}

func TestMoveSession_SymlinkedDest(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootB := f.ProjectRoot("webos")
	link := filepath.Join(t.TempDir(), "webos-link")
	if err := os.Symlink(rootB, link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	a := f.AddSession(rootA, testfix.SessionOpts{})
	f.WriteHistory(histLine("a", rootA, a))
	env := newEnv(t, f)

	p, err := PlanMoveSession(env, []string{a}, link)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if p.NewRoot != rootB {
		t.Fatalf("NewRoot = %q, want %q", p.NewRoot, rootB)
	}
	if _, err := ApplyMoveSession(env, p); err != nil {
		t.Fatal(err)
	}
	present(t, filepath.Join(encDir(t, f, rootB), a+".jsonl"))
	if got := scanByID(t, f)[a].Root; got != rootB {
		t.Errorf("root = %q, want %q", got, rootB)
	}
	if h := mustRead(t, f.Config().HistoryFile()); !strings.Contains(h, histLine("a", rootB, a)) {
		t.Errorf("history = %s", h)
	}
}

func TestMoveSession_SymlinkToCurrentRootBlocked(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	link := filepath.Join(t.TempDir(), "downloads-link")
	if err := os.Symlink(rootA, link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	a := f.AddSession(rootA, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, err := PlanMoveSession(env, []string{a}, link)
	if err != nil || !hasBlocker(p.Blockers, "already in") {
		t.Fatal(err, p.Blockers)
	}
}

func TestRestoreMoveSession_IncompleteMove(t *testing.T) {
	f := testfix.New(t)
	rootA := f.ProjectRoot("downloads")
	rootB := f.ProjectRoot("webos")
	a := f.AddSession(rootA, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanMoveSession(env, []string{a}, rootB)
	m, err := ApplyMoveSession(env, p)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a manifest saved before the move finished.
	m.MoveSession.Sessions[0].Files[0].Size = 0
	m.MoveSession.Sessions[0].Files[0].ModTime = time.Time{}
	if err := m.Save(env.ToolDir); err != nil {
		t.Fatal(err)
	}
	rp, err := PlanRestore(rescan(t, env, f), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasBlocker(rp.Blockers, "did not finish") || !hasBlocker(rp.Blockers, m.ID) || hasBlocker(rp.Blockers, "changed since the move") {
		t.Fatalf("blockers = %v", rp.Blockers)
	}
}
