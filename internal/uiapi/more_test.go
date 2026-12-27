package uiapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/launch"
	"github.com/alexleyn/csm/core/testfix"
	"github.com/alexleyn/csm/core/toolconfig"
)

func TestPlanMove_AndApply(t *testing.T) {
	var id, root string
	h := newHarness(t, func(f *testfix.Fix) {
		root = f.ProjectRoot("a")
		id = f.AddSession(root, testfix.SessionOpts{})
	})
	h.svc.List()
	dest := filepath.Join(t.TempDir(), "moved")
	p, err := h.svc.PlanMove(id, dest)
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	if r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Consented: []string{id}}); r.Error != "" || r.BackupID == "" {
		t.Fatalf("result = %+v", r)
	}
	rows := h.svc.List().Rows
	if len(rows) != 1 || rows[0].Root != dest {
		t.Fatalf("rows = %+v", rows)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("old root still there: %v", err)
	}
}

func TestPlanMoveInto_TwoRoots(t *testing.T) {
	var a, b string
	h := newHarness(t, func(f *testfix.Fix) {
		a = f.AddSession(f.ProjectRoot("one"), testfix.SessionOpts{})
		b = f.AddSession(f.ProjectRoot("two"), testfix.SessionOpts{})
	})
	h.svc.List()
	parent := t.TempDir()
	ps, err := h.svc.PlanMoveInto([]string{a, b}, parent)
	if err != nil || len(ps) != 2 {
		t.Fatalf("plans = %+v, %v", ps, err)
	}
	for _, p := range ps {
		if p.Op != "move" || !strings.HasPrefix(p.NewRoot, parent) || p.Affected == nil {
			t.Errorf("plan = %+v", p)
		}
		if r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Consented: []string{a, b}}); r.Error != "" {
			t.Fatal(r.Error)
		}
	}
	for _, r := range h.svc.List().Rows {
		if !strings.HasPrefix(r.Root, parent) {
			t.Errorf("root = %q", r.Root)
		}
	}
}

func TestClaudeSettings_RoundTripUserScope(t *testing.T) {
	h := newHarness(t, nil)
	cs, err := h.svc.GetClaudeSettings("user", "")
	if err != nil || cs.CleanupPeriodDays != nil || cs.FileCheckpointingEnabled != nil || cs.Path == "" {
		t.Fatalf("initial = %+v, %v", cs, err)
	}
	for k, v := range map[string]string{"cleanupPeriodDays": "14", "desktopSessionCleanupPeriodDays": "3", "fileCheckpointingEnabled": "false"} {
		if err := h.svc.SetClaudeSetting("user", "", k, v); err != nil {
			t.Fatal(k, err)
		}
	}
	cs, err = h.svc.GetClaudeSettings("user", "")
	if err != nil || cs.CleanupPeriodDays == nil || *cs.CleanupPeriodDays != 14 ||
		*cs.DesktopSessionCleanupPeriodDays != 3 || *cs.FileCheckpointingEnabled {
		t.Fatalf("got = %+v, %v", cs, err)
	}
	if err := h.svc.SetClaudeSetting("user", "", "cleanupPeriodDays", "0"); err == nil {
		t.Error("0 accepted")
	}
	if err := h.svc.SetClaudeSetting("bogus", "", "cleanupPeriodDays", "5"); err == nil {
		t.Error("bad scope accepted")
	}
}

func TestClaudeSettings_ProjectScopeRejectsDesktopKey(t *testing.T) {
	h := newHarness(t, nil)
	root := t.TempDir()
	err := h.svc.SetClaudeSetting("project", root, "desktopSessionCleanupPeriodDays", "3")
	if err == nil || !strings.Contains(err.Error(), "user settings") {
		t.Fatalf("err = %v", err)
	}
	if err := h.svc.SetClaudeSetting("project", "", "cleanupPeriodDays", "3"); err == nil {
		t.Error("empty project root accepted")
	}
	if err := h.svc.SetClaudeSetting("project", root, "cleanupPeriodDays", "9"); err != nil {
		t.Fatal(err)
	}
	cs, err := h.svc.GetClaudeSettings("project", root)
	if err != nil || cs.CleanupPeriodDays == nil || *cs.CleanupPeriodDays != 9 {
		t.Fatalf("got = %+v, %v", cs, err)
	}
}

func TestCleanupPreview(t *testing.T) {
	h := newHarness(t, func(f *testfix.Fix) {
		old := time.Now().AddDate(0, 0, -60)
		f.AddSession(f.ProjectRoot("old"), testfix.SessionOpts{Start: old, End: old})
		f.AddSession(f.ProjectRoot("new"), testfix.SessionOpts{})
	})
	h.svc.List()
	p := h.svc.CleanupPreview(30)
	if p.Count != 1 || p.Bytes <= 0 {
		t.Errorf("preview = %+v", p)
	}
	if p := h.svc.CleanupPreview(90); p.Count != 0 {
		t.Errorf("90 days = %+v", p)
	}
}

func TestBackups_RestoreDelete(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	h.svc.List()
	p, err := h.svc.PlanDelete([]string{id})
	if err != nil {
		t.Fatal(err)
	}
	r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Consented: []string{id}})
	if r.Error != "" || len(h.svc.List().Rows) != 0 {
		t.Fatalf("delete = %+v", r)
	}
	bs, err := h.svc.Backups()
	if err != nil || len(bs) != 1 || bs[0].ID != r.BackupID || bs[0].Op != "delete" || bs[0].Sessions != 1 || bs[0].Restored {
		t.Fatalf("backups = %+v, %v", bs, err)
	}
	rp, err := h.svc.PlanRestore(bs[0].ID)
	if err != nil || rp.Op != "restore-delete" || len(rp.Blockers) != 0 {
		t.Fatalf("plan = %+v, %v", rp, err)
	}
	if rr := h.svc.Apply(ApplyRequest{PlanID: rp.ID}); rr.Error != "" {
		t.Fatal(rr.Error)
	}
	if rows := h.svc.List().Rows; len(rows) != 1 || rows[0].ID != id {
		t.Fatalf("rows = %+v", rows)
	}
	if bs, _ := h.svc.Backups(); len(bs) != 1 || !bs[0].Restored {
		t.Fatalf("backups = %+v", bs)
	}
	if rp, _ := h.svc.PlanRestore(bs[0].ID); len(rp.Blockers) == 0 {
		t.Error("second restore not blocked")
	}
}

func TestBackups_RestoreMoveAndCount(t *testing.T) {
	var id, root string
	h := newHarness(t, func(f *testfix.Fix) {
		root = f.ProjectRoot("a")
		id = f.AddSession(root, testfix.SessionOpts{})
	})
	h.svc.List()
	p, _ := h.svc.PlanMove(id, filepath.Join(t.TempDir(), "m"))
	if r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Consented: []string{id}}); r.Error != "" {
		t.Fatal(r.Error)
	}
	bs, _ := h.svc.Backups()
	if len(bs) != 1 || bs[0].Op != "move" || bs[0].Sessions != 1 {
		t.Fatalf("backups = %+v", bs)
	}
	rp, err := h.svc.PlanRestore(bs[0].ID)
	if err != nil || rp.Op != "restore-move" || len(rp.Blockers) != 0 {
		t.Fatalf("plan = %+v, %v", rp, err)
	}
	if rr := h.svc.Apply(ApplyRequest{PlanID: rp.ID, Consented: []string{id}}); rr.Error != "" {
		t.Fatal(rr.Error)
	}
	if rows := h.svc.List().Rows; len(rows) != 1 || rows[0].Root != root {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestClaudeSettings_ReadsHandWrittenNumbers(t *testing.T) {
	h := newHarness(t, nil)
	path := filepath.Join(h.f.Config().ConfigDir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"cleanupPeriodDays": 7, "desktopSessionCleanupPeriodDays": 2.0}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cs, err := h.svc.GetClaudeSettings("user", "")
	if err != nil || cs.CleanupPeriodDays == nil || *cs.CleanupPeriodDays != 7 ||
		cs.DesktopSessionCleanupPeriodDays == nil || *cs.DesktopSessionCleanupPeriodDays != 2 {
		t.Fatalf("got = %+v, %v", cs, err)
	}
}

func TestPlanDeleteWithData_BlockedPlanSkipsFolderWalk(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) {
		root := f.ProjectRoot("busy")
		id = f.AddSession(root, testfix.SessionOpts{})
		f.AddRunning(os.Getpid(), id, root)
	})
	var walked []string
	h.svc.sizeOf = func(root string) (int64, bool) { walked = append(walked, root); return 99, false }
	h.svc.List()
	plans, err := h.svc.PlanDeleteWithData([]string{id})
	if err != nil || len(plans) != 1 {
		t.Fatal(plans, err)
	}
	if len(plans[0].Blockers) == 0 {
		t.Fatal("expected a blocker")
	}
	if len(walked) != 0 || plans[0].FolderSize != 0 {
		t.Errorf("blocked plan walked %v, size %d", walked, plans[0].FolderSize)
	}
}

func TestPlanDeleteWithData_SizeIsComputedOutsideLock(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("p"), testfix.SessionOpts{}) })
	h.svc.sizeOf = func(string) (int64, bool) {
		if !h.svc.mu.TryLock() {
			t.Error("size walk ran while s.mu was held")
			return 0, false
		}
		h.svc.mu.Unlock()
		return 7, true
	}
	h.svc.List()
	plans, err := h.svc.PlanDeleteWithData([]string{id})
	if err != nil || plans[0].FolderSize != 7 || !plans[0].FolderSizePartial {
		t.Fatalf("plans = %+v, %v", plans, err)
	}
}

func TestDirSizeCapped_ReportsLowerBound(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 20; i++ {
		if err := os.WriteFile(filepath.Join(dir, string(rune('a'+i))), []byte("xx"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if n, partial := dirSizeCapped(dir, 1000, time.Minute); n != 40 || partial {
		t.Errorf("full walk = %d, %v", n, partial)
	}
	if n, partial := dirSizeCapped(dir, 5, time.Minute); !partial || n >= 40 {
		t.Errorf("capped walk = %d, %v", n, partial)
	}
	if _, partial := dirSizeCapped(dir, 1000, -time.Second); !partial {
		t.Error("expired deadline should be partial")
	}
}

func TestNew_CorruptToolConfigFallsBackAndSettingsRepairs(t *testing.T) {
	h := newHarness(t, nil)
	toolDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(toolDir, "settings.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := New(toolDir, func(launch.Command) error { return nil })
	if err != nil {
		t.Fatalf("New must not fail on a corrupt settings file: %v", err)
	}
	_ = h
	if res := svc.List(); res.ToolConfigError == "" {
		t.Error("List should report the tool config error")
	}
	if err := svc.SetToolConfig(toolconfig.Config{Language: "ru"}); err != nil {
		t.Fatal(err)
	}
	if res := svc.List(); res.ToolConfigError != "" {
		t.Errorf("error should clear after saving, got %q", res.ToolConfigError)
	}
	if c, err := toolconfig.Load(toolDir); err != nil || c.Language != "ru" {
		t.Errorf("file not repaired: %+v, %v", c, err)
	}
}

func TestPlanMoveSession_Apply(t *testing.T) {
	var id, root string
	h := newHarness(t, func(f *testfix.Fix) {
		root = f.ProjectRoot("a")
		id = f.AddSession(root, testfix.SessionOpts{})
	})
	h.svc.List()
	dest := t.TempDir() // a symlink spelling on macOS (/var -> /private/var)
	real, err := filepath.EvalSymlinks(dest)
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.svc.PlanMoveSession([]string{id}, dest)
	if err != nil || p.Op != "move-session" || len(p.Blockers) != 0 || len(p.Affected) != 1 {
		t.Fatalf("plan = %+v, %v", p, err)
	}
	if r := h.svc.Apply(ApplyRequest{PlanID: p.ID}); r.Error != "" || r.BackupID == "" {
		t.Fatalf("result = %+v", r)
	}
	if rows := h.svc.List().Rows; len(rows) != 1 || rows[0].Root != real {
		t.Fatalf("rows = %+v", rows)
	}
	if _, err := os.Stat(root); err != nil {
		t.Errorf("old project folder must stay: %v", err)
	}
	bs, _ := h.svc.Backups()
	if len(bs) != 1 || bs[0].Op != "move-session" || bs[0].Sessions != 1 {
		t.Fatalf("backups = %+v", bs)
	}
	rp, err := h.svc.PlanRestore(bs[0].ID)
	if err != nil || rp.Op != "restore-move-session" || len(rp.Blockers) != 0 {
		t.Fatalf("restore plan = %+v, %v", rp, err)
	}
	if rr := h.svc.Apply(ApplyRequest{PlanID: rp.ID}); rr.Error != "" {
		t.Fatal(rr.Error)
	}
	if rows := h.svc.List().Rows; len(rows) != 1 || rows[0].Root != root {
		t.Fatalf("rows after restore = %+v", rows)
	}
}

func TestPlanMoveSession_MissingDestBlocked(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) {
		id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{})
	})
	h.svc.List()
	p, err := h.svc.PlanMoveSession([]string{id}, filepath.Join(t.TempDir(), "nope"))
	if err != nil || len(p.Blockers) == 0 {
		t.Fatalf("plan = %+v, %v", p, err)
	}
}
