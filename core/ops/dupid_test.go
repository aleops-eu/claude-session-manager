package ops

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/testfix"
)

// dupFix holds one session id present in two Claude project folders, as left
// by a copy or an interrupted move.
type dupFix struct {
	f            *testfix.Fix
	id           string
	rootA, rootB string
}

func newDupFix(t *testing.T) dupFix {
	t.Helper()
	f := testfix.New(t)
	a, b := f.ProjectRoot("a"), f.ProjectRoot("b")
	id := f.AddSession(a, testfix.SessionOpts{Title: "copy a", WithFileHistory: true})
	f.AddSession(b, testfix.SessionOpts{Title: "copy b", ID: id})
	return dupFix{f, id, a, b}
}

func (d dupFix) pick(t *testing.T, env Env, root string) session.Session {
	t.Helper()
	for _, s := range env.Sessions {
		if s.ID == d.id && s.Root == root {
			return s
		}
	}
	t.Fatalf("no copy of %s at %s", d.id, root)
	return session.Session{}
}

func TestDupID_KeysDiffer(t *testing.T) {
	d := newDupFix(t)
	env := newEnv(t, d.f)
	a, b := d.pick(t, env, d.rootA), d.pick(t, env, d.rootB)
	if a.Key() == b.Key() {
		t.Fatalf("keys collide: %s", a.Key())
	}
	if !strings.HasSuffix(a.Key(), "/"+d.id) {
		t.Errorf("key = %s", a.Key())
	}
}

func TestDupID_BareIDIsAmbiguous(t *testing.T) {
	d := newDupFix(t)
	env := newEnv(t, d.f)
	_, err := PlanRename(env, d.id, "x")
	if err == nil || !strings.Contains(err.Error(), "several") {
		t.Fatalf("err = %v", err)
	}
}

func TestDupID_RenameByKeyTouchesOnlyThatCopy(t *testing.T) {
	d := newDupFix(t)
	env := newEnv(t, d.f)
	b := d.pick(t, env, d.rootB)
	p, err := PlanRename(env, b.Key(), "renamed")
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if p.Target.File != b.File {
		t.Fatalf("target = %s, want %s", p.Target.File, b.File)
	}
	if err := ApplyRename(env, p, "renamed"); err != nil {
		t.Fatal(err)
	}
	env = newEnv(t, d.f)
	if n := d.pick(t, env, d.rootA).Name; n != "copy a" {
		t.Errorf("copy a renamed to %q", n)
	}
	if n := d.pick(t, env, d.rootB).Name; n != "renamed" {
		t.Errorf("copy b name = %q", n)
	}
}

func TestDupID_DeleteOneCopyKeepsSharedData(t *testing.T) {
	d := newDupFix(t)
	d.f.WriteHistory(`{"display":"hi","sessionId":"` + d.id + `","project":"` + d.rootA + `"}`)
	env := newEnv(t, d.f)
	a, b := d.pick(t, env, d.rootA), d.pick(t, env, d.rootB)
	fh := filepath.Join(env.Cfg.FileHistoryDir(), d.id)
	p, err := PlanDelete(env, []string{a.Key()})
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	for _, r := range p.Remove {
		if r == fh {
			t.Fatalf("plan removes shared %s", fh)
		}
	}
	if _, err := ApplyDelete(env, p, consentAll(p)); err != nil {
		t.Fatal(err)
	}
	gone(t, a.File)
	present(t, b.File)
	present(t, fh)
	h, _ := os.ReadFile(env.Cfg.HistoryFile())
	if !strings.Contains(string(h), d.id) {
		t.Error("history lines of the surviving copy were removed")
	}
}

func TestDupID_DeleteBothCopiesRemovesSharedData(t *testing.T) {
	d := newDupFix(t)
	env := newEnv(t, d.f)
	a, b := d.pick(t, env, d.rootA), d.pick(t, env, d.rootB)
	p, err := PlanDelete(env, []string{a.Key(), b.Key()})
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if len(p.Affected) != 2 {
		t.Fatalf("affected = %d", len(p.Affected))
	}
	if _, err := ApplyDelete(env, p, consentAll(p)); err != nil {
		t.Fatal(err)
	}
	gone(t, a.File)
	gone(t, b.File)
	gone(t, filepath.Join(env.Cfg.FileHistoryDir(), d.id))
}

func TestDupID_ConsentIsPerCopy(t *testing.T) {
	d := newDupFix(t)
	env := newEnv(t, d.f)
	a, b := d.pick(t, env, d.rootA), d.pick(t, env, d.rootB)
	p, err := PlanDelete(env, []string{a.Key(), b.Key()})
	if err != nil {
		t.Fatal(err)
	}
	c := Consent{Sessions: map[string]bool{a.Key(): true}}
	if _, err := ApplyDelete(env, p, c); !errors.Is(err, ErrConsentMissing) {
		t.Fatalf("err = %v", err)
	}
	present(t, a.File)
	present(t, b.File)
}

func TestDupID_RunningOnlyWhereItRuns(t *testing.T) {
	d := newDupFix(t)
	d.f.AddRunning(os.Getpid(), d.id, d.rootB)
	env := newEnv(t, d.f)
	if d.pick(t, env, d.rootA).Running {
		t.Error("copy a marked running")
	}
	if !d.pick(t, env, d.rootB).Running {
		t.Error("copy b not marked running")
	}
}

func TestDupID_MoveByKey(t *testing.T) {
	d := newDupFix(t)
	env := newEnv(t, d.f)
	a := d.pick(t, env, d.rootA)
	dest := filepath.Join(destDir(t), "a2")
	p, err := PlanMove(env, a.Key(), dest)
	if err != nil {
		t.Fatal(err)
	}
	if p.Target.File != a.File || len(p.Affected) != 1 {
		t.Fatalf("target = %s, affected = %d", p.Target.File, len(p.Affected))
	}
}
