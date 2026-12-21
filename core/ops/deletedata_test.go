package ops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/testfix"
)

// stubTrash replaces moveToTrash for a test and records the calls.
func stubTrash(t *testing.T, err error) *[]string {
	t.Helper()
	var calls []string
	old := moveToTrash
	moveToTrash = func(p string) error { calls = append(calls, p); return err }
	t.Cleanup(func() { moveToTrash = old })
	return &calls
}

func nested(t *testing.T, root, name string) string {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func consentAll(p Plan) Consent {
	c := Consent{Sessions: map[string]bool{}}
	for _, a := range p.Affected {
		c.Sessions[a.Session.Key()] = true
	}
	return c
}

func TestDeleteData_IncludesNested(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(nested(t, root, "admin"), testfix.SessionOpts{})
	x := f.AddSession(f.ProjectRoot("acmeX"), testfix.SessionOpts{})
	env := newEnv(t, f)
	if got := AffectedUnder(env, root); len(got) != 2 {
		t.Fatalf("AffectedUnder = %d", len(got))
	}
	p, err := PlanDeleteWithData(env, a)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if p.Root != root || len(p.Affected) != 2 || p.Affected[0].Session.ID != a || !p.Affected[0].Locked {
		t.Fatalf("plan = %+v", p)
	}
	ids := map[string]bool{}
	for _, af := range p.Affected {
		ids[af.Session.ID] = true
	}
	if !ids[b] || ids[x] {
		t.Errorf("ids = %v", ids)
	}
	calls := stubTrash(t, nil)
	m, err := ApplyDeleteWithData(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0] != root || m.TrashedRoot != root || m.Op != "delete-data" {
		t.Errorf("calls=%v manifest=%+v", *calls, m)
	}
	for _, af := range p.Affected {
		gone(t, af.Session.File)
	}
	for _, s := range env.Sessions {
		if s.ID == x {
			present(t, s.File)
		}
	}
}

func TestDeleteData_ConsentMissing(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(nested(t, root, "admin"), testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDeleteWithData(env, a)
	calls := stubTrash(t, nil)
	_, err := ApplyDeleteWithData(env, p, Consent{Sessions: map[string]bool{a: true}})
	var cm *ConsentMissingError
	if !errors.Is(err, ErrConsentMissing) || !errors.As(err, &cm) || len(cm.Missing) != 1 || cm.Missing[0] != b {
		t.Fatalf("err = %v", err)
	}
	if len(*calls) != 0 {
		t.Error("trash must not be called")
	}
	for _, af := range p.Affected {
		present(t, af.Session.File)
	}
}

func TestDeleteData_TrashFails(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDeleteWithData(env, a)
	stubTrash(t, fmt.Errorf("no trash"))
	m, err := ApplyDeleteWithData(env, p, consentAll(p))
	if err == nil || !strings.Contains(err.Error(), "no trash") {
		t.Fatalf("err = %v", err)
	}
	present(t, p.Target.File)
	if _, err := os.Stat(filepath.Join(env.ToolDir, "backups")); err == nil {
		ents, _ := os.ReadDir(filepath.Join(env.ToolDir, "backups"))
		if len(ents) != 0 {
			t.Errorf("backup remains: %v", ents)
		}
	}
	if m != nil {
		t.Error("manifest must be nil")
	}
}

func TestDeleteData_Protected(t *testing.T) {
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
	p, err := PlanDeleteWithData(env, a)
	if err != nil || len(p.Blockers) == 0 {
		t.Fatal(err, p.Blockers)
	}
	calls := stubTrash(t, nil)
	if _, err := ApplyDeleteWithData(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
	if len(*calls) != 0 {
		t.Error("trash must not be called")
	}
}

func TestDeleteData_RootMissing(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	os.RemoveAll(root)
	env := newEnv(t, f)
	p, err := PlanDeleteWithData(env, a)
	if err != nil || len(p.Blockers) == 0 || !strings.Contains(p.Blockers[0].Reason, "missing") {
		t.Fatalf("err=%v blockers=%v", err, p.Blockers)
	}
	calls := stubTrash(t, nil)
	if _, err := ApplyDeleteWithData(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v", err)
	}
	if len(*calls) != 0 {
		t.Error("trash must not be called")
	}
}

func TestDeleteData_NestedRunning(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	sub := nested(t, root, "admin")
	b := f.AddSession(sub, testfix.SessionOpts{})
	f.AddRunning(os.Getpid(), b, sub)
	env := newEnv(t, f)
	p, _ := PlanDeleteWithData(env, a)
	if len(p.Blockers) == 0 || !strings.Contains(p.Blockers[0].Reason, "nested session "+b[:8]+" is running") {
		t.Fatalf("blockers = %v", p.Blockers)
	}
}

func TestDeleteData_RechecksRunningAfterPlan(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	sub := nested(t, root, "admin")
	b := f.AddSession(sub, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDeleteWithData(env, a)
	f.AddRunning(os.Getpid(), b, sub)
	calls := stubTrash(t, nil)
	if _, err := ApplyDeleteWithData(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	if len(*calls) != 0 {
		t.Error("trash must not be called")
	}
	present(t, p.Target.File)
}

func noBackups(t *testing.T, env Env) {
	t.Helper()
	ents, _ := os.ReadDir(filepath.Join(env.ToolDir, "backups"))
	if len(ents) != 0 {
		t.Errorf("backup remains: %v", ents)
	}
}

func TestDeleteData_RunningProcessInRootBlocks(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDeleteWithData(env, a)
	// A new session (not in the plan) starts inside the folder.
	f.AddRunning(os.Getpid(), "99999999-0000-4000-8000-000000000000", nested(t, root, "new"))
	calls := stubTrash(t, nil)
	if _, err := ApplyDeleteWithData(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	if len(*calls) != 0 {
		t.Error("trash must not be called")
	}
	present(t, p.Target.File)
	noBackups(t, env)
}

func TestDeleteData_ManifestSavedAfterTrashEvenIfRemovalFails(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDeleteWithData(env, a)
	stubTrash(t, nil)
	old := removeAll
	removeAll = func(string) error { return fmt.Errorf("boom") }
	t.Cleanup(func() { removeAll = old })
	m, err := ApplyDeleteWithData(env, p, consentAll(p))
	if err == nil || m == nil {
		t.Fatalf("m=%v err=%v", m, err)
	}
	ld, lerr := backup.Load(env.ToolDir, m.ID)
	if lerr != nil || ld.TrashedRoot != root {
		t.Fatalf("loaded=%+v err=%v", ld, lerr)
	}
}
