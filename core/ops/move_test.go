package ops

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/testfix"
)

func init() { verifyDelay = 0 }

// stubGit replaces runGit and records the calls.
func stubGit(t *testing.T, err error) *[]string {
	t.Helper()
	var calls []string
	old := runGit
	runGit = func(dir string, args ...string) error {
		calls = append(calls, dir+" "+strings.Join(args, " "))
		return err
	}
	t.Cleanup(func() { runGit = old })
	return &calls
}

// destDir returns a fresh, symlink-resolved directory for move targets.
func destDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if r, err := filepath.EvalSymlinks(d); err == nil {
		d = r
	}
	return d
}

func encDir(t *testing.T, f *testfix.Fix, root string) string {
	t.Helper()
	enc, err := paths.EncodeProjectDir(root)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(f.Config().ProjectsDir(), enc)
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// snapshot records every file (relative path → content) and dir under root.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if info.IsDir() {
			out[rel+"/"] = info.Mode().String()
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[rel] = info.Mode().String() + "|" + string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameSnapshot(t *testing.T, what string, a, b map[string]string) {
	t.Helper()
	var diffs []string
	for k, v := range a {
		if b[k] != v {
			diffs = append(diffs, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			diffs = append(diffs, "+"+k)
		}
	}
	sort.Strings(diffs)
	if len(diffs) > 0 {
		t.Errorf("%s differs: %v", what, diffs)
	}
}

func hasWarning(p []string, w string) bool {
	for _, x := range p {
		if x == w {
			return true
		}
	}
	return false
}

func scanByID(t *testing.T, f *testfix.Fix) map[string]session.Session {
	t.Helper()
	ss, err := session.Scan(f.Config(), "")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]session.Session{}
	for _, s := range ss {
		m[s.ID] = s
	}
	return m
}

func TestMove_Full(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	sub := nested(t, root, "admin")
	os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o640)
	msg := fmt.Sprintf(`{"type":"user","uuid":"x1","sessionId":"s","cwd":%q,"message":{"role":"user","content":"look at %s/main.go"}}`, root, root)
	a := f.AddSession(root, testfix.SessionOpts{WithSubagent: true, WithMemory: true, ExtraLines: []string{msg}})
	b := f.AddSession(sub, testfix.SessionOpts{})
	x := f.AddSession(f.ProjectRoot("acmeX"), testfix.SessionOpts{})
	f.WriteHistory(
		fmt.Sprintf(`{"display":"a","project":%q,"sessionId":%q}`, root, a),
		fmt.Sprintf(`{"display":"b","project":%q,"sessionId":%q}`, sub, b),
		fmt.Sprintf(`{"display":"x","project":%q,"sessionId":%q}`, root+"X", x))
	f.WriteGlobalJSON(fmt.Sprintf("{\n  \"projects\": {\n    %q: {\n      \"t\": 1\n    },\n    %q: {},\n    %q: {}\n  }\n}\n", root, sub, root+"X"))
	env := newEnv(t, f)
	newRoot := filepath.Join(destDir(t), "acme")

	p, err := PlanMove(env, a, newRoot)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if p.Root != root || p.NewRoot != newRoot || len(p.Affected) != 2 || p.Affected[0].Session.ID != a || !p.Affected[0].Locked {
		t.Fatalf("plan = %+v", p)
	}
	if p.Affected[1].NewRoot != filepath.Join(newRoot, "admin") {
		t.Errorf("nested NewRoot = %q", p.Affected[1].NewRoot)
	}
	if !hasWarning(p.Warnings, warnRewind) || hasWarning(p.Warnings, warnWorktree) {
		t.Errorf("warnings = %v", p.Warnings)
	}
	git := stubGit(t, nil)
	m, err := ApplyMove(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	if len(*git) != 0 {
		t.Errorf("git called: %v", *git)
	}
	if m.Op != "move" || m.Move == nil || m.Move.OldRoot != root || m.Move.NewRoot != newRoot ||
		len(m.Move.SessionIDs) != 2 || m.Move.SessionIDs[0] != a {
		t.Fatalf("manifest = %+v", m)
	}
	if ld, err := backup.Load(env.ToolDir, m.ID); err != nil || ld.Move == nil {
		t.Fatalf("saved manifest: %+v %v", ld, err)
	}
	gone(t, root)
	if mustRead(t, filepath.Join(newRoot, "main.go")) != "package main\n" {
		t.Error("content lost")
	}
	ss := scanByID(t, f)
	if ss[a].Root != newRoot || ss[b].Root != filepath.Join(newRoot, "admin") || ss[x].Root != root+"X" {
		t.Errorf("roots: a=%q b=%q x=%q", ss[a].Root, ss[b].Root, ss[x].Root)
	}
	if ss[a].RootMissing || ss[b].RootMissing {
		t.Error("root missing after move")
	}
	gone(t, encDir(t, f, root))
	gone(t, encDir(t, f, sub))
	present(t, filepath.Join(encDir(t, f, newRoot), "memory", "MEMORY.md"))
	present(t, filepath.Join(encDir(t, f, newRoot), a+".jsonl"))
	present(t, filepath.Join(encDir(t, f, filepath.Join(newRoot, "admin")), b+".jsonl"))
	subagent := mustRead(t, filepath.Join(encDir(t, f, newRoot), a, "subagents", "agent-a1.jsonl"))
	if !strings.Contains(subagent, jsonStr(newRoot)) || strings.Contains(subagent, jsonStr(root)) {
		t.Errorf("subagent not rewritten: %s", subagent)
	}
	tr := mustRead(t, filepath.Join(encDir(t, f, newRoot), a+".jsonl"))
	if !strings.Contains(tr, fmt.Sprintf("look at %s/main.go", root)) {
		t.Errorf("message text must stay unchanged: %s", tr)
	}
	h := mustRead(t, f.Config().HistoryFile())
	if !strings.Contains(h, jsonStr(newRoot)) || !strings.Contains(h, jsonStr(filepath.Join(newRoot, "admin"))) ||
		!strings.Contains(h, jsonStr(root+"X")) || strings.Contains(h, jsonStr(root)) {
		t.Errorf("history = %s", h)
	}
	g := mustRead(t, f.Config().GlobalJSON)
	var gj struct{ Projects map[string]json.RawMessage }
	if err := json.Unmarshal([]byte(g), &gj); err != nil {
		t.Fatal(err)
	}
	if _, ok := gj.Projects[newRoot]; !ok {
		t.Errorf(".claude.json = %s", g)
	}
	if _, ok := gj.Projects[filepath.Join(newRoot, "admin")]; !ok {
		t.Errorf(".claude.json = %s", g)
	}
	if _, ok := gj.Projects[root]; ok {
		t.Errorf("old key remains: %s", g)
	}
	if hasWarning(m.Warnings, warnGlobalJSON) {
		t.Errorf("warnings = %v", m.Warnings)
	}
	// The backup holds the original transcripts, subagents, history and global JSON.
	orig := map[string]bool{}
	for _, e := range m.Entries {
		orig[e.Orig] = true
	}
	for _, w := range []string{
		filepath.Join(encDir(t, f, root), a+".jsonl"),
		filepath.Join(encDir(t, f, root), a, "subagents", "agent-a1.jsonl"),
		filepath.Join(encDir(t, f, sub), b+".jsonl"),
		f.Config().HistoryFile(), f.Config().GlobalJSON,
	} {
		if !orig[w] {
			t.Errorf("backup lacks %s", w)
		}
	}
}

func jsonStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestMove_DestExists(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	dest := destDir(t)
	p, err := PlanMove(env, a, dest)
	if err != nil || len(p.Blockers) == 0 || !strings.Contains(p.Blockers[0].Reason, "already exists") {
		t.Fatalf("err=%v blockers=%v", err, p.Blockers)
	}
	if _, err := ApplyMove(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
	present(t, root)
	noBackups(t, env)
}

func TestMove_DestCreatedAfterPlan(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	newRoot := filepath.Join(destDir(t), "acme")
	p, _ := PlanMove(env, a, newRoot)
	if len(p.Blockers) != 0 {
		t.Fatal(p.Blockers)
	}
	os.Mkdir(newRoot, 0o755)
	before := mustRead(t, p.Target.File)
	if _, err := ApplyMove(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	present(t, root)
	if mustRead(t, p.Target.File) != before {
		t.Error("transcript changed")
	}
	noBackups(t, env)
}

func TestMove_RunningProcessInRootBlocksAtApply(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanMove(env, a, filepath.Join(destDir(t), "acme"))
	f.AddRunning(os.Getpid(), "99999999-0000-4000-8000-000000000000", nested(t, root, "new"))
	if _, err := ApplyMove(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	present(t, root)
	noBackups(t, env)
}

func TestMove_NestedRunningBlocks(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	sub := nested(t, root, "admin")
	b := f.AddSession(sub, testfix.SessionOpts{})
	f.AddRunning(os.Getpid(), b, sub)
	env := newEnv(t, f)
	p, _ := PlanMove(env, a, filepath.Join(destDir(t), "acme"))
	found := false
	for _, bl := range p.Blockers {
		if strings.Contains(bl.Reason, "running") {
			found = true
		}
	}
	if !found {
		t.Fatalf("blockers = %v", p.Blockers)
	}
}

func TestMove_IntoItself(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	for _, dest := range []string{filepath.Join(root, "inner"), root} {
		p, err := PlanMove(env, a, dest)
		if err != nil || len(p.Blockers) == 0 {
			t.Fatalf("dest %s: err=%v blockers=%v", dest, err, p.Blockers)
		}
		if _, err := ApplyMove(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
			t.Errorf("err = %v", err)
		}
	}
	p, _ := PlanMove(env, a, filepath.Join(root, "inner"))
	if !strings.Contains(p.Blockers[0].Reason, "inside") {
		t.Errorf("reason = %q", p.Blockers[0].Reason)
	}
	present(t, root)
}

func TestMove_SymlinkIntoItself(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	inner := nested(t, root, "inner")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	link := filepath.Join(destDir(t), "link")
	if err := os.Symlink(inner, link); err != nil {
		t.Skip("symlinks unsupported:", err)
	}
	p, err := PlanMove(env, a, filepath.Join(link, "moved"))
	if err != nil || len(p.Blockers) == 0 || !strings.Contains(p.Blockers[0].Reason, "inside") {
		t.Fatalf("err=%v blockers=%v", err, p.Blockers)
	}
	if _, err := ApplyMove(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
	present(t, root)
}

func TestMove_RootUnknownAndMissing(t *testing.T) {
	f := testfix.New(t)
	a := f.AddSession(f.ProjectRoot("nocwd"), testfix.SessionOpts{NoCwd: true})
	root := f.ProjectRoot("gone")
	b := f.AddSession(root, testfix.SessionOpts{})
	os.RemoveAll(root)
	env := newEnv(t, f)
	for _, id := range []string{a, b} {
		p, err := PlanMove(env, id, filepath.Join(destDir(t), "x"))
		if err != nil || len(p.Blockers) == 0 {
			t.Fatalf("%s: err=%v blockers=%v", id, err, p.Blockers)
		}
		if _, err := ApplyMove(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
			t.Errorf("err = %v", err)
		}
	}
}

func TestMove_Protected(t *testing.T) {
	f := testfix.New(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	docs := filepath.Join(home, "Documents")
	os.MkdirAll(docs, 0o755)
	if r, err := filepath.EvalSymlinks(docs); err == nil {
		docs = r
	}
	a := f.AddSession(docs, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanMove(env, a, filepath.Join(destDir(t), "Documents"))
	if len(p.Blockers) == 0 {
		t.Fatal("want blocker")
	}
	if _, err := ApplyMove(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
	present(t, docs)
}

func TestMove_PathTooLong(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	long := filepath.Join(destDir(t), strings.Repeat("a", 210))
	p, _ := PlanMove(env, a, long)
	found := false
	for _, b := range p.Blockers {
		if strings.Contains(b.Reason, "too long") {
			found = true
		}
	}
	if !found {
		t.Fatalf("blockers = %v", p.Blockers)
	}
}

func TestMove_ConsentMissing(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(nested(t, root, "admin"), testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanMove(env, a, filepath.Join(destDir(t), "acme"))
	_, err := ApplyMove(env, p, Consent{Sessions: map[string]bool{a: true}})
	var cm *ConsentMissingError
	if !errors.Is(err, ErrConsentMissing) || !errors.As(err, &cm) || len(cm.Missing) != 1 || cm.Missing[0] != b {
		t.Fatalf("err = %v", err)
	}
	present(t, root)
	gone(t, p.NewRoot)
	noBackups(t, env)
}

// conflictFixture prepares a move whose project-dir merge will fail on a
// file name clash, and returns snapshots of everything that must survive.
type conflictFixture struct {
	f                      *testfix.Fix
	env                    Env
	p                      Plan
	root                   string
	rootSnap, claudeSnap   map[string]string
	history, global, clash string
}

func newConflictFixture(t *testing.T) *conflictFixture {
	t.Helper()
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o640)
	a := f.AddSession(root, testfix.SessionOpts{WithSubagent: true, WithMemory: true})
	b := f.AddSession(nested(t, root, "admin"), testfix.SessionOpts{})
	f.WriteHistory(fmt.Sprintf(`{"display":"a","project":%q,"sessionId":%q}`, root, a))
	f.WriteGlobalJSON(fmt.Sprintf("{\n  \"projects\": {\n    %q: {}\n  }\n}\n", root))
	env := newEnv(t, f)
	newRoot := filepath.Join(destDir(t), "acme")
	p, err := PlanMove(env, a, newRoot)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	// Claude already has a project dir for the destination with a clashing file.
	clash := filepath.Join(encDir(t, f, newRoot), "memory", "MEMORY.md")
	os.MkdirAll(filepath.Dir(clash), 0o755)
	os.WriteFile(clash, []byte("other memory\n"), 0o644)
	_ = b
	return &conflictFixture{
		f: f, env: env, p: p, root: root,
		rootSnap:   snapshot(t, root),
		claudeSnap: snapshot(t, f.Config().ProjectsDir()),
		history:    mustRead(t, f.Config().HistoryFile()),
		global:     mustRead(t, f.Config().GlobalJSON),
		clash:      clash,
	}
}

func (c *conflictFixture) assertRestored(t *testing.T) {
	t.Helper()
	sameSnapshot(t, "project folder", c.rootSnap, snapshot(t, c.root))
	sameSnapshot(t, "claude projects", c.claudeSnap, snapshot(t, c.f.Config().ProjectsDir()))
	if mustRead(t, c.f.Config().HistoryFile()) != c.history {
		t.Error("history changed")
	}
	if mustRead(t, c.f.Config().GlobalJSON) != c.global {
		t.Error(".claude.json changed")
	}
	gone(t, c.p.NewRoot)
}

func TestMove_RollbackOnProjectsConflict(t *testing.T) {
	c := newConflictFixture(t)
	m, err := ApplyMove(c.env, c.p, consentAll(c.p))
	if err == nil {
		t.Fatal("want error")
	}
	if errors.Is(err, ErrBlocked) || !strings.Contains(err.Error(), "rolled back") {
		t.Errorf("err = %v", err)
	}
	if m != nil {
		t.Errorf("manifest = %+v", m)
	}
	c.assertRestored(t)
	if mustRead(t, c.clash) != "other memory\n" {
		t.Error("pre-existing file touched")
	}
	noBackups(t, c.env)
}

func TestMove_RollbackFailureIsReported(t *testing.T) {
	c := newConflictFixture(t)
	n := 0
	old := renameRoot
	renameRoot = func(from, to string) error {
		n++
		if n == 1 {
			return os.Rename(from, to)
		}
		return fmt.Errorf("disk says no")
	}
	t.Cleanup(func() { renameRoot = old })
	m, err := ApplyMove(c.env, c.p, consentAll(c.p))
	var rb *RollbackError
	if !errors.As(err, &rb) || m == nil {
		t.Fatalf("m=%v err=%v", m, err)
	}
	msg := err.Error()
	for _, want := range []string{c.p.NewRoot, c.root, m.ID, "disk says no"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error lacks %q: %s", want, msg)
		}
	}
	// Claude-side files were still restored; the folder is left at the new place.
	sameSnapshot(t, "claude projects", c.claudeSnap, snapshot(t, c.f.Config().ProjectsDir()))
	sameSnapshot(t, "project folder at new place", c.rootSnap, snapshot(t, c.p.NewRoot))
	if _, err := backup.Load(c.env.ToolDir, m.ID); err != nil {
		t.Errorf("backup must be kept: %v", err)
	}
}

func stubCrossDevice(t *testing.T) {
	t.Helper()
	old := renameRoot
	n := 0
	renameRoot = func(from, to string) error {
		n++
		if n == 1 {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
		}
		return os.Rename(from, to)
	}
	t.Cleanup(func() { renameRoot = old })
}

func TestMove_CrossDevice(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	os.WriteFile(filepath.Join(root, "run.sh"), []byte("#!/bin/sh\n"), 0o750)
	os.MkdirAll(filepath.Join(root, "pkg", "deep"), 0o700)
	os.WriteFile(filepath.Join(root, "pkg", "deep", "x.txt"), []byte("xyz"), 0o600)
	os.Symlink("pkg/deep/x.txt", filepath.Join(root, "link"))
	mt := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(filepath.Join(root, "run.sh"), mt, mt)
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	snap := snapshot(t, root)
	newRoot := filepath.Join(destDir(t), "acme")
	p, _ := PlanMove(env, a, newRoot)
	stubCrossDevice(t)
	var trashed []string
	oldTrash := moveToTrash
	moveToTrash = func(p string) error { trashed = append(trashed, p); return os.RemoveAll(p) }
	t.Cleanup(func() { moveToTrash = oldTrash })
	if _, err := ApplyMove(env, p, consentAll(p)); err != nil {
		t.Fatal(err)
	}
	if len(trashed) != 1 || trashed[0] != root {
		t.Errorf("trashed = %v", trashed)
	}
	sameSnapshot(t, "copied folder", snap, snapshot(t, newRoot))
	if st, err := os.Stat(filepath.Join(newRoot, "run.sh")); err != nil || !st.ModTime().Equal(mt) {
		t.Errorf("mtime not preserved: %v %v", st, err)
	}
	if l, err := os.Readlink(filepath.Join(newRoot, "link")); err != nil || filepath.ToSlash(l) != "pkg/deep/x.txt" {
		t.Errorf("symlink = %q %v", l, err)
	}
	if scanByID(t, f)[a].Root != newRoot {
		t.Error("root not updated")
	}
}

func TestMove_CrossDeviceRollback(t *testing.T) {
	c := newConflictFixture(t)
	stubCrossDevice(t)
	calls := stubTrash(t, nil)
	if _, err := ApplyMove(c.env, c.p, consentAll(c.p)); err == nil {
		t.Fatal("want error")
	}
	if len(*calls) != 0 {
		t.Errorf("source trashed: %v", *calls)
	}
	c.assertRestored(t)
}

func TestMove_CrossDeviceTrashFailsRollsBack(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	f.WriteGlobalJSON(fmt.Sprintf("{\n  \"projects\": {\n    %q: {}\n  }\n}\n", root))
	env := newEnv(t, f)
	global := mustRead(t, f.Config().GlobalJSON)
	claude := snapshot(t, f.Config().ProjectsDir())
	p, _ := PlanMove(env, a, filepath.Join(destDir(t), "acme"))
	stubCrossDevice(t)
	stubTrash(t, fmt.Errorf("no trash"))
	if _, err := ApplyMove(env, p, consentAll(p)); err == nil || !strings.Contains(err.Error(), "no trash") {
		t.Fatalf("err = %v", err)
	}
	present(t, root)
	gone(t, p.NewRoot)
	sameSnapshot(t, "claude projects", claude, snapshot(t, f.Config().ProjectsDir()))
	if mustRead(t, f.Config().GlobalJSON) != global {
		t.Error(".claude.json not restored")
	}
}

func TestMove_WorktreeWarning(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /somewhere/.git/worktrees/acme\n"), 0o644)
	a := f.AddSession(root, testfix.SessionOpts{})
	other := f.ProjectRoot("main")
	os.MkdirAll(filepath.Join(other, ".git", "worktrees"), 0o755)
	b := f.AddSession(other, testfix.SessionOpts{})
	env := newEnv(t, f)
	newRoot := filepath.Join(destDir(t), "acme")
	p, _ := PlanMove(env, a, newRoot)
	if !hasWarning(p.Warnings, warnWorktree) || !hasWarning(p.Warnings, warnRewind) {
		t.Fatalf("warnings = %v", p.Warnings)
	}
	git := stubGit(t, nil)
	if _, err := ApplyMove(env, p, consentAll(p)); err != nil {
		t.Fatal(err)
	}
	if len(*git) != 1 || (*git)[0] != newRoot+" worktree repair" {
		t.Errorf("git calls = %v", *git)
	}

	p2, _ := PlanMove(env, b, filepath.Join(destDir(t), "main"))
	if !hasWarning(p2.Warnings, warnWorktree) {
		t.Fatalf("warnings = %v", p2.Warnings)
	}
	stubGit(t, fmt.Errorf("git broke"))
	m, err := ApplyMove(env, p2, consentAll(p2))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range m.Warnings {
		if strings.Contains(w, "git broke") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %v", m.Warnings)
	}
}

func TestMove_GlobalJSONNotVerified(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	f.WriteGlobalJSON(fmt.Sprintf("{\n  \"projects\": {\n    %q: {}\n  }\n}\n", root))
	env := newEnv(t, f)
	p, _ := PlanMove(env, a, filepath.Join(destDir(t), "acme"))
	calls := 0
	old := verifyProjectKeys
	verifyProjectKeys = func(string, []string) (bool, error) { calls++; return false, nil }
	t.Cleanup(func() { verifyProjectKeys = old })
	m, err := ApplyMove(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || !hasWarning(m.Warnings, warnGlobalJSON) {
		t.Errorf("calls=%d warnings=%v", calls, m.Warnings)
	}
	present(t, p.NewRoot)
}

func TestMoveInto_NestedRootsCollapsed(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(nested(t, root, "admin"), testfix.SessionOpts{})
	c := f.AddSession(f.ProjectRoot("other"), testfix.SessionOpts{})
	env := newEnv(t, f)
	parent := destDir(t)
	plans, err := PlanMoveInto(env, []string{b, a, c}, parent)
	if err != nil || len(plans) != 2 {
		t.Fatalf("err=%v plans=%d", err, len(plans))
	}
	p := plans[0]
	if p.Root != root || p.NewRoot != filepath.Join(parent, "acme") || len(p.Affected) != 2 || len(p.Blockers) != 0 {
		t.Fatalf("plan = %+v", p)
	}
	for _, af := range p.Affected {
		if !af.Locked {
			t.Errorf("%s should be locked (selected)", af.Session.ID)
		}
	}
	if plans[1].Target.ID != c || plans[1].NewRoot != filepath.Join(parent, "other") {
		t.Errorf("second plan = %+v", plans[1])
	}
	for _, p := range plans {
		if _, err := ApplyMove(env, p, consentAll(p)); err != nil {
			t.Fatal(err)
		}
	}
	ss := scanByID(t, f)
	if ss[a].Root != filepath.Join(parent, "acme") || ss[b].Root != filepath.Join(parent, "acme", "admin") ||
		ss[c].Root != filepath.Join(parent, "other") {
		t.Errorf("roots = %q %q %q", ss[a].Root, ss[b].Root, ss[c].Root)
	}
}

func TestMoveInto_Conflicts(t *testing.T) {
	f := testfix.New(t)
	a := f.AddSession(f.ProjectRoot("x/app"), testfix.SessionOpts{})
	b := f.AddSession(f.ProjectRoot("y/app"), testfix.SessionOpts{})
	c := f.AddSession(f.ProjectRoot("taken"), testfix.SessionOpts{})
	env := newEnv(t, f)
	parent := destDir(t)
	os.Mkdir(filepath.Join(parent, "taken"), 0o755)
	plans, err := PlanMoveInto(env, []string{a, b, c}, parent)
	if err != nil || len(plans) != 3 {
		t.Fatalf("err=%v plans=%d", err, len(plans))
	}
	for _, p := range plans {
		if len(p.Blockers) == 0 {
			t.Errorf("plan for %s has no blocker", p.Root)
		}
	}
}

func TestMove_PathWithSpacesAndUnicode(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("мой проект")
	a := f.AddSession(root, testfix.SessionOpts{WithMemory: true})
	f.WriteHistory(fmt.Sprintf(`{"display":"a","project":%q,"sessionId":%q}`, root, a))
	env := newEnv(t, f)
	newRoot := filepath.Join(destDir(t), "q", "мой проект")
	os.MkdirAll(filepath.Dir(newRoot), 0o755)
	p, err := PlanMove(env, a, newRoot)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	m, err := ApplyMove(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	if hasWarning(m.Warnings, warnGlobalJSON) {
		t.Errorf("missing .claude.json must not warn: %v", m.Warnings)
	}
	gone(t, root)
	present(t, newRoot)
	if s := scanByID(t, f)[a]; s.Root != newRoot || s.RootMissing {
		t.Errorf("root = %q", s.Root)
	}
	present(t, filepath.Join(encDir(t, f, newRoot), "memory", "MEMORY.md"))
	gone(t, encDir(t, f, root))
	if h := mustRead(t, f.Config().HistoryFile()); !strings.Contains(h, jsonStr(newRoot)) {
		t.Errorf("history = %s", h)
	}
}

// Shared files are undone by reverse transforms, so what other Claude Code
// sessions wrote during the move survives a rollback.
func TestMove_RollbackKeepsConcurrentSharedWrites(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	sub := nested(t, root, "admin")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(sub, testfix.SessionOpts{})
	f.WriteHistory(
		fmt.Sprintf(`{"display":"a","project":%q,"sessionId":%q}`, root, a),
		fmt.Sprintf(`{"display":"b","project":%q,"sessionId":%q}`, sub, b))
	f.WriteGlobalJSON(fmt.Sprintf("{\n  \"numStartups\": 3,\n  \"projects\": {\n    %q: {\n      \"t\": 1\n    },\n    %q: {}\n  }\n}\n", root, sub))
	env := newEnv(t, f)
	p, _ := PlanMove(env, a, filepath.Join(destDir(t), "acme"))
	stubCrossDevice(t)
	foreign := `{"display":"other","project":"/elsewhere","sessionId":"ffffffff-0000-4000-8000-000000000000"}` + "\n"
	old := moveToTrash
	moveToTrash = func(string) error {
		// Another Claude Code session writes while the move is in flight.
		hf, err := os.OpenFile(f.Config().HistoryFile(), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		hf.WriteString(foreign)
		hf.Close()
		g := mustRead(t, f.Config().GlobalJSON)
		os.WriteFile(f.Config().GlobalJSON, []byte(strings.Replace(g, `"numStartups": 3`, `"numStartups": 4`, 1)), 0o644)
		return fmt.Errorf("no trash")
	}
	t.Cleanup(func() { moveToTrash = old })
	if _, err := ApplyMove(env, p, consentAll(p)); err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("err = %v", err)
	}
	present(t, root)
	gone(t, p.NewRoot)
	h := mustRead(t, f.Config().HistoryFile())
	if !strings.HasSuffix(h, foreign) {
		t.Errorf("foreign history line lost: %s", h)
	}
	if !strings.Contains(h, `"project":`+jsonStr(root)+`,"sessionId":"`+a) ||
		!strings.Contains(h, `"project":`+jsonStr(sub)+`,"sessionId":"`+b) || strings.Contains(h, jsonStr(p.NewRoot)) {
		t.Errorf("history not back on the old path: %s", h)
	}
	g := mustRead(t, f.Config().GlobalJSON)
	want := fmt.Sprintf("{\n  \"numStartups\": 4,\n  \"projects\": {\n    %q: {\n      \"t\": 1\n    },\n    %q: {}\n  }\n}\n", root, sub)
	if g != want {
		t.Errorf(".claude.json = %s\nwant %s", g, want)
	}
}

func TestMoveInto_UnknownRootHasNoNewRoot(t *testing.T) {
	f := testfix.New(t)
	a := f.AddSession(f.ProjectRoot("nocwd"), testfix.SessionOpts{NoCwd: true})
	env := newEnv(t, f)
	plans, err := PlanMoveInto(env, []string{a}, destDir(t))
	if err != nil || len(plans) != 1 || plans[0].NewRoot != "" || len(plans[0].Blockers) == 0 {
		t.Fatalf("err=%v plans=%+v", err, plans)
	}
}
