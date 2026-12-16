package uiapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/launch"
	"github.com/alexleyn/csm/core/testfix"
	"github.com/alexleyn/csm/core/toolconfig"
)

// deleteOne trashes session id and returns the resulting backup id.
func deleteOne(t *testing.T, h *harness, id string) string {
	t.Helper()
	h.svc.List()
	p, err := h.svc.PlanDelete([]string{id})
	if err != nil {
		t.Fatal(err)
	}
	r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Consented: []string{id}})
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	return r.BackupID
}

func TestBackups_ReportSize(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	deleteOne(t, h, id)
	bs, err := h.svc.Backups()
	if err != nil || len(bs) != 1 || bs[0].Size <= 0 {
		t.Fatalf("backups = %+v, %v", bs, err)
	}
}

func TestDeleteBackups_TrashesAndExpiresPlans(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	bid := deleteOne(t, h, id)
	var moved []string
	h.svc.moveBackup = func(p string) error { moved = append(moved, p); return nil }
	rp, err := h.svc.PlanRestore(bid)
	if err != nil {
		t.Fatal(err)
	}
	res, err := h.svc.DeleteBackups([]string{bid})
	if err != nil || res.Error != "" || len(res.Deleted) != 1 || res.Deleted[0] != bid {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if len(moved) != 1 || filepath.Base(moved[0]) != bid {
		t.Fatalf("moved = %v", moved)
	}
	if r := h.svc.Apply(ApplyRequest{PlanID: rp.ID}); !strings.Contains(r.Error, "plan expired") {
		t.Fatalf("apply = %+v", r)
	}
}

func TestDeleteBackups_NothingDeletedKeepsPlans(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	bid := deleteOne(t, h, id)
	rp, err := h.svc.PlanRestore(bid)
	if err != nil {
		t.Fatal(err)
	}
	h.svc.moveBackup = func(string) error { t.Fatal("must not move"); return nil }
	if res, _ := h.svc.DeleteBackups([]string{"../x"}); len(res.Deleted) != 0 {
		t.Fatalf("res = %+v", res)
	}
	if r := h.svc.Apply(ApplyRequest{PlanID: rp.ID}); strings.Contains(r.Error, "plan expired") {
		t.Fatalf("plan was cleared: %+v", r)
	}
}

func TestNew_CorruptSettingsSkipsPrune(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	bid := deleteOne(t, h, id)
	m, err := backup.Load(h.svc.toolDir, bid)
	if err != nil {
		t.Fatal(err)
	}
	m.Created = time.Now().Add(-400 * 24 * time.Hour)
	if err := m.Save(h.svc.toolDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.svc.toolDir, "settings.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(h.svc.toolDir, func(launch.Command) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if bs, _ := s.Backups(); len(bs) != 1 {
		t.Fatalf("corrupt settings pruned: %+v", bs)
	}
}

func TestDeleteBackups_RejectsBadID(t *testing.T) {
	h := newHarness(t, nil)
	h.svc.moveBackup = func(string) error { t.Fatal("must not move"); return nil }
	res, err := h.svc.DeleteBackups([]string{"../x"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error == "" || len(res.Deleted) != 0 {
		t.Fatalf("res = %+v", res)
	}
}

func TestSetToolConfig_RejectsNegativeBackupDays(t *testing.T) {
	h := newHarness(t, nil)
	good := 7
	if err := h.svc.SetToolConfig(toolconfig.Config{BackupDays: &good}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(h.svc.toolDir, "settings.json"))
	bad := -1
	if err := h.svc.SetToolConfig(toolconfig.Config{BackupDays: &bad}); err == nil {
		t.Fatal("expected error")
	}
	after, _ := os.ReadFile(filepath.Join(h.svc.toolDir, "settings.json"))
	if string(before) != string(after) || *h.svc.GetToolConfig().BackupDays != 7 {
		t.Fatalf("changed: %s -> %s", before, after)
	}
}

func TestNew_BackupDaysZeroKeepsOldBackups(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	bid := deleteOne(t, h, id)
	m, err := backup.Load(h.svc.toolDir, bid)
	if err != nil {
		t.Fatal(err)
	}
	m.Created = time.Now().Add(-400 * 24 * time.Hour)
	if err := m.Save(h.svc.toolDir); err != nil {
		t.Fatal(err)
	}
	run := func(launch.Command) error { return nil }
	zero := 0
	if err := toolconfig.Save(h.svc.toolDir, toolconfig.Config{BackupDays: &zero}); err != nil {
		t.Fatal(err)
	}
	s, err := New(h.svc.toolDir, run)
	if err != nil {
		t.Fatal(err)
	}
	if bs, _ := s.Backups(); len(bs) != 1 {
		t.Fatalf("0 days pruned: %+v", bs)
	}
}
