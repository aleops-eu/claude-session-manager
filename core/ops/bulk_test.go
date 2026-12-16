package ops

import (
	"testing"

	"github.com/alexleyn/csm/core/testfix"
)

func TestPlanDeleteWithDataMany_CollapsesNested(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	a := f.AddSession(root, testfix.SessionOpts{})
	b := f.AddSession(nested(t, root, "admin"), testfix.SessionOpts{})
	env := newEnv(t, f)
	plans, err := PlanDeleteWithDataMany(env, []string{b, a})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || plans[0].Root != root || len(plans[0].Affected) != 2 {
		t.Fatalf("plans = %+v", plans)
	}
	for _, af := range plans[0].Affected {
		if !af.Locked {
			t.Errorf("%s not locked", af.Session.ID)
		}
	}
}

func TestPlanDeleteWithDataMany_SeparateRoots(t *testing.T) {
	f := testfix.New(t)
	a := f.AddSession(f.ProjectRoot("one"), testfix.SessionOpts{})
	b := f.AddSession(f.ProjectRoot("two"), testfix.SessionOpts{})
	env := newEnv(t, f)
	plans, err := PlanDeleteWithDataMany(env, []string{a, b})
	if err != nil || len(plans) != 2 {
		t.Fatalf("plans = %d, %v", len(plans), err)
	}
}
