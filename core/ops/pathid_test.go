package ops

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alexleyn/csm/core/testfix"
)

// symlinkTo creates a symlink to target in a fresh temp dir.
func symlinkTo(t *testing.T, target string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "lnk")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symlinks")
	}
	return link
}

// caseVariant returns p with its last component upper-cased, skipping the
// test where the file system is case-sensitive.
func caseVariant(t *testing.T, p string) string {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case-insensitive platforms only")
	}
	v := filepath.Join(filepath.Dir(p), strings.ToUpper(filepath.Base(p)))
	if _, err := os.Stat(v); err != nil {
		t.Skip("case-sensitive volume")
	}
	return v
}

func TestAffectedUnder_SymlinkedCwd(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	nested(t, root, "admin")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(filepath.Join(symlinkTo(t, root), "admin"), testfix.SessionOpts{})
	env := newEnv(t, f)
	got := map[string]bool{}
	for _, s := range AffectedUnder(env, root) {
		got[s.ID] = true
	}
	if !got[a] || !got[b] {
		t.Fatalf("AffectedUnder missed the symlinked session: %v", got)
	}
}

func TestAffectedUnder_CaseVariantCwd(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	nested(t, root, "admin")
	b := f.AddSession(filepath.Join(caseVariant(t, root), "admin"), testfix.SessionOpts{})
	env := newEnv(t, f)
	ss := AffectedUnder(env, root)
	if len(ss) != 1 || ss[0].ID != b {
		t.Fatalf("case-variant session not recognised as nested: %+v", ss)
	}
}

func TestDeleteData_RunningProcessInSymlinkedRootBlocks(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	env := newEnv(t, f)
	p, _ := PlanDeleteWithData(env, a)
	nested(t, root, "new")
	f.AddRunning(os.Getpid(), "99999999-0000-4000-8000-000000000000", filepath.Join(symlinkTo(t, root), "new"))
	calls := stubTrash(t, nil)
	if _, err := ApplyDeleteWithData(env, p, consentAll(p)); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	if len(*calls) != 0 {
		t.Error("trash must not be called")
	}
}

func TestMoveInto_SymlinkedNestedCollapsed(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	nested(t, root, "admin")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(filepath.Join(symlinkTo(t, root), "admin"), testfix.SessionOpts{})
	env := newEnv(t, f)
	plans, err := PlanMoveInto(env, []string{a, b}, destDir(t))
	if err != nil || len(plans) != 1 {
		t.Fatalf("err=%v plans=%d", err, len(plans))
	}
	if len(plans[0].Blockers) == 0 {
		t.Error("plan must be blocked: the nested session is recorded under another spelling of the root")
	}
}

func TestMoveInto_CaseVariantSameRootCollapsed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows folds case lexically, so a case variant is the same root and moves with it")
	}
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(caseVariant(t, root), testfix.SessionOpts{})
	env := newEnv(t, f)
	plans, err := PlanMoveInto(env, []string{a, b}, destDir(t))
	if err != nil || len(plans) != 1 {
		t.Fatalf("err=%v plans=%d", err, len(plans))
	}
	if len(plans[0].Blockers) == 0 {
		t.Error("plan must be blocked: the nested session is recorded under another spelling of the root")
	}
}

func blockersFor(t *testing.T, bs []Blocker, id string) []Blocker {
	t.Helper()
	var out []Blocker
	for _, b := range bs {
		if b.SessionID == id {
			out = append(out, b)
		}
	}
	return out
}

func TestMove_BlocksSymlinkVariantNested(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	nested(t, root, "admin")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(filepath.Join(symlinkTo(t, root), "admin"), testfix.SessionOpts{})
	env := newEnv(t, f)
	p, err := PlanMove(env, a, filepath.Join(destDir(t), "acme"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Blockers) != 1 {
		t.Fatalf("blockers = %+v", p.Blockers)
	}
	bs := blockersFor(t, p.Blockers, b)
	if len(bs) != 1 || !strings.Contains(bs[0].Reason, "records the folder as") {
		t.Fatalf("blockers = %+v", p.Blockers)
	}
}

func TestMove_BlocksCaseVariantNested(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("on Windows the lexical IsUnder folds case, so case variants are rewritten, not blocked")
	}
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	nested(t, root, "admin")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(filepath.Join(caseVariant(t, root), "admin"), testfix.SessionOpts{})
	env := newEnv(t, f)
	p, err := PlanMove(env, a, filepath.Join(destDir(t), "acme"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Blockers) != 1 {
		t.Fatalf("blockers = %+v", p.Blockers)
	}
	bs := blockersFor(t, p.Blockers, b)
	if len(bs) != 1 || !strings.Contains(bs[0].Reason, "records the folder as") {
		t.Fatalf("blockers = %+v", p.Blockers)
	}
}
