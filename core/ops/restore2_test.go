package ops

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexleyn/csm/core/testfix"
)

// A half-done delete leaves some originals in place, byte-identical to the
// backup: restore skips them instead of blocking.
func TestRestore_DeleteSkipsIdenticalLeftovers(t *testing.T) {
	f := testfix.New(t)
	a := f.AddSession(f.ProjectRoot("acme"), testfix.SessionOpts{WithSubagent: true})
	env := newEnv(t, f)
	s := scanByID(t, f)[a]
	content, err := os.ReadFile(s.File)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := PlanDelete(env, []string{a})
	m, err := ApplyDelete(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	// simulate: the transcript was never removed
	if err := os.WriteFile(s.File, content, 0o600); err != nil {
		t.Fatal(err)
	}
	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) != 0 {
		t.Fatalf("identical leftover must not block: %v %v", err, rp.Blockers)
	}
	if err := ApplyRestore(env, rp, Consent{}); err != nil {
		t.Fatal(err)
	}
	for _, tp := range s.TailPaths {
		present(t, tp)
	}
	if got := mustRead(t, s.File); got != string(content) {
		t.Error("transcript changed")
	}
}

func TestRestore_MoveBlockedWhenSessionMovedAgain(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	stubGit(t, nil)
	newRoot := filepath.Join(destDir(t), "acme")
	p, _ := PlanMove(env, a, newRoot)
	m, err := ApplyMove(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	env = rescan(t, env, f)
	third := filepath.Join(destDir(t), "acme")
	p2, _ := PlanMove(env, a, third)
	if _, err := ApplyMove(env, p2, consentAll(p2)); err != nil {
		t.Fatal(err)
	}
	env = rescan(t, env, f)
	rp, err := PlanRestore(env, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range rp.Blockers {
		if strings.Contains(b.Reason, "no longer at "+newRoot) {
			found = true
		}
	}
	if !found {
		t.Fatalf("blockers = %v", rp.Blockers)
	}
	if err := ApplyRestore(env, rp, consentAll(rp)); err == nil {
		t.Fatal("apply must fail")
	}
	present(t, third)
}

func TestRestore_MoveNewSessionNeedsConsent(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	stubGit(t, nil)
	newRoot := filepath.Join(destDir(t), "acme")
	p, _ := PlanMove(env, a, newRoot)
	m, err := ApplyMove(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	// A new session starts in the moved folder after the move.
	n := f.AddSession(nested(t, newRoot, "late"), testfix.SessionOpts{})
	env = rescan(t, env, f)
	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) != 0 {
		t.Fatal(err, rp.Blockers)
	}
	locked := map[string]bool{}
	for _, x := range rp.Affected {
		locked[x.Session.ID] = x.Locked
	}
	if !locked[a] || locked[n] {
		t.Fatalf("locked = %v (want %s locked, %s not)", locked, a, n)
	}
	c := Consent{Sessions: map[string]bool{a: true}}
	if err := ApplyRestore(env, rp, c); !errors.Is(err, ErrConsentMissing) {
		t.Fatalf("err = %v, want ErrConsentMissing", err)
	}
	present(t, newRoot)
	if err := ApplyRestore(env, rp, consentAll(rp)); err != nil {
		t.Fatal(err)
	}
	present(t, root)
}

func TestRestore_MoveAffectedSetChangedAfterPlan(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	stubGit(t, nil)
	newRoot := filepath.Join(destDir(t), "acme")
	p, _ := PlanMove(env, a, newRoot)
	m, err := ApplyMove(env, p, consentAll(p))
	if err != nil {
		t.Fatal(err)
	}
	env = rescan(t, env, f)
	rp, err := PlanRestore(env, m.ID)
	if err != nil || len(rp.Blockers) != 0 {
		t.Fatal(err, rp.Blockers)
	}
	f.AddSession(nested(t, newRoot, "late"), testfix.SessionOpts{})
	env = rescan(t, env, f)
	if err := ApplyRestore(env, rp, consentAll(rp)); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v, want ErrBlocked", err)
	}
	present(t, newRoot)
}
