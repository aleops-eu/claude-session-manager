package uiapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/launch"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/testfix"
)

type harness struct {
	f   *testfix.Fix
	svc *Service
	ran []launch.Command
}

func newHarness(t *testing.T, setup func(f *testfix.Fix)) *harness {
	t.Helper()
	f := testfix.New(t)
	if setup != nil {
		setup(f)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	t.Setenv("CLAUDE_CONFIG_DIR", f.Config().ConfigDir)
	h := &harness{f: f}
	svc, err := New(t.TempDir(), func(c launch.Command) error { h.ran = append(h.ran, c); return nil })
	if err != nil {
		t.Fatal(err)
	}
	h.svc = svc
	return h
}

func TestList_RowsAndCounts(t *testing.T) {
	var runID string
	h := newHarness(t, func(f *testfix.Fix) {
		f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{Title: "alpha"})
		gone := f.ProjectRoot("gone")
		f.AddSession(gone, testfix.SessionOpts{})
		if err := os.RemoveAll(gone); err != nil {
			t.Fatal(err)
		}
		root := f.ProjectRoot("run")
		runID = f.AddSession(root, testfix.SessionOpts{})
		f.AddRunning(os.Getpid(), runID, root)
	})
	res := h.svc.List()
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	if res.Total != 3 || res.Missing != 1 || res.Running != 1 || len(res.Rows) != 3 {
		t.Fatalf("counts = %+v", res)
	}
	var sum int64
	for _, r := range res.Rows {
		sum += r.Size
		if len(r.Short) != 8 || r.Created == "" || r.Modified == "" {
			t.Errorf("row = %+v", r)
		}
	}
	if res.TotalSize != sum || sum == 0 {
		t.Errorf("TotalSize = %d, sum = %d", res.TotalSize, sum)
	}
	if res.ConfigDir != h.f.Config().ConfigDir {
		t.Errorf("ConfigDir = %q", res.ConfigDir)
	}
	if home, _ := os.UserHomeDir(); res.Home == "" || res.Home != home {
		t.Errorf("Home = %q, want %q", res.Home, home)
	}
	d, err := h.svc.Details(runID)
	if err != nil || !d.Running || d.ProjectDir == "" || len(d.Cwds) == 0 {
		t.Errorf("details = %+v, %v", d, err)
	}
}

func applyRename(t *testing.T, h *harness, id, name string) ApplyResult {
	t.Helper()
	p, err := h.svc.PlanRename(id, name)
	if err != nil {
		t.Fatal(err)
	}
	return h.svc.Apply(ApplyRequest{PlanID: p.ID, Name: name})
}

func TestApply_RenameThenListShowsName(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	h.svc.List()
	if r := applyRename(t, h, id, "shiny"); r.Error != "" || r.Blocked {
		t.Fatalf("result = %+v", r)
	}
	if rows := h.svc.List().Rows; len(rows) != 1 || rows[0].Name != "shiny" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestApply_PlanUsedOnce(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	h.svc.List()
	p, err := h.svc.PlanRename(id, "one")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.ID) != 16 {
		t.Errorf("plan id = %q", p.ID)
	}
	if r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Name: "one"}); r.Error != "" {
		t.Fatal(r.Error)
	}
	file := h.svc.List().Rows[0]
	_ = file
	before := transcriptBytes(t, h)
	r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Name: "two"})
	if !strings.Contains(r.Error, "plan expired") {
		t.Fatalf("second apply = %+v", r)
	}
	if after := transcriptBytes(t, h); after != before {
		t.Error("transcript changed by the second Apply")
	}
	if h.svc.List().Rows[0].Name != "one" {
		t.Error("name changed")
	}
}

func transcriptBytes(t *testing.T, h *harness) string {
	t.Helper()
	h.svc.mu.Lock()
	defer h.svc.mu.Unlock()
	b, err := os.ReadFile(h.svc.sessions[0].File)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestApply_StalePlanBlocked(t *testing.T) {
	var id, root string
	h := newHarness(t, func(f *testfix.Fix) {
		root = f.ProjectRoot("a")
		id = f.AddSession(root, testfix.SessionOpts{})
	})
	h.svc.List()
	p, err := h.svc.PlanDelete([]string{id})
	if err != nil || len(p.Blockers) != 0 {
		t.Fatal(err, p.Blockers)
	}
	h.f.AddRunning(os.Getpid(), id, root) // became running after planning
	r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Consented: []string{id}})
	if !r.Blocked || r.Error == "" {
		t.Fatalf("result = %+v", r)
	}
	if _, err := os.Stat(h.svc.sessions[0].File); err != nil {
		t.Errorf("transcript gone: %v", err)
	}
}

func TestApply_DeleteWithDataRequiresAllConsents(t *testing.T) {
	var a, b, root string
	h := newHarness(t, func(f *testfix.Fix) {
		root = f.ProjectRoot("acme")
		a = f.AddSession(root, testfix.SessionOpts{})
		sub := filepath.Join(root, "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
		b = f.AddSession(sub, testfix.SessionOpts{})
	})
	var trashed []string
	restore := ops.SetTrashForTest(func(p string) error { trashed = append(trashed, p); return nil })
	t.Cleanup(restore)
	h.svc.List()
	plans, err := h.svc.PlanDeleteWithData([]string{a})
	if err != nil || len(plans) != 1 || len(plans[0].Affected) != 2 {
		t.Fatalf("plans = %+v, %v", plans, err)
	}
	if plans[0].FolderSize < 5 {
		t.Errorf("FolderSize = %d", plans[0].FolderSize)
	}
	r := h.svc.Apply(ApplyRequest{PlanID: plans[0].ID, Consented: []string{a}})
	if !strings.Contains(r.Error, "consent") || r.BackupID != "" || len(trashed) != 0 {
		t.Fatalf("result = %+v trashed=%v", r, trashed)
	}
	if len(h.svc.List().Rows) != 2 {
		t.Fatal("sessions were deleted without consent")
	}
	plans, _ = h.svc.PlanDeleteWithData([]string{a})
	r = h.svc.Apply(ApplyRequest{PlanID: plans[0].ID, Consented: []string{a, b}})
	if r.Error != "" || r.BackupID == "" || len(trashed) != 1 || trashed[0] != root {
		t.Fatalf("result = %+v trashed=%v", r, trashed)
	}
	if n := len(h.svc.List().Rows); n != 0 {
		t.Errorf("rows left = %d", n)
	}
}

func TestOpen_UsesTerminalCommand(t *testing.T) {
	var id, root string
	h := newHarness(t, func(f *testfix.Fix) {
		root = f.ProjectRoot("a")
		id = f.AddSession(root, testfix.SessionOpts{})
	})
	h.svc.goos = "darwin"
	h.svc.List()
	if err := h.svc.Open(id); err != nil {
		t.Fatal(err)
	}
	if len(h.ran) != 1 || h.ran[0].Name != "osascript" || !strings.Contains(strings.Join(h.ran[0].Args, " "), id) {
		t.Fatalf("ran = %+v", h.ran)
	}
	h.svc.tool.Terminal = "myterm --dir {dir} {cmd}"
	if err := h.svc.Open(id); err != nil {
		t.Fatal(err)
	}
	if c := h.ran[1]; c.Name != "myterm" || c.Dir != root {
		t.Fatalf("custom = %+v", c)
	}
	if err := h.svc.Reveal(id); err != nil || h.ran[2].Name != "open" {
		t.Fatalf("reveal: %v %+v", err, h.ran)
	}
}

func TestReveal_MissingFolder(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) {
		root := f.ProjectRoot("gone")
		id = f.AddSession(root, testfix.SessionOpts{})
		os.RemoveAll(root)
	})
	h.svc.List()
	if err := h.svc.Reveal(id); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("err = %v", err)
	}
	if err := h.svc.Open(id); err == nil {
		t.Error("Open should fail too")
	}
	if len(h.ran) != 0 {
		t.Errorf("ran = %+v", h.ran)
	}
}

func TestRegistry_CapAndExpiry(t *testing.T) {
	r := newRegistry()
	first := r.put(ops.Plan{})
	for i := 0; i < maxPlans; i++ {
		r.put(ops.Plan{})
	}
	if len(r.plans) > maxPlans {
		t.Errorf("plans = %d", len(r.plans))
	}
	if _, ok := r.take(first); ok {
		t.Error("oldest plan should have been evicted")
	}
	id := r.put(ops.Plan{})
	r.now = func() time.Time { return time.Now().Add(planTTL + 1) }
	if _, ok := r.take(id); ok {
		t.Error("expired plan returned")
	}
}

func TestSameIDInTwoProjects_RowsAndActionsUseKey(t *testing.T) {
	var id, rootA, rootB string
	h := newHarness(t, func(f *testfix.Fix) {
		rootA, rootB = f.ProjectRoot("a"), f.ProjectRoot("b")
		id = f.AddSession(rootA, testfix.SessionOpts{})
		f.AddSession(rootB, testfix.SessionOpts{ID: id})
	})
	h.svc.goos = "darwin"
	res := h.svc.List()
	if len(res.Rows) != 2 || res.Rows[0].Key == res.Rows[1].Key {
		t.Fatalf("rows = %+v", res.Rows)
	}
	var keyB string
	for _, r := range res.Rows {
		if r.ID != id {
			t.Fatalf("id = %s", r.ID)
		}
		if r.Root == rootB {
			keyB = r.Key
		}
	}
	h.svc.tool.Terminal = "myterm --dir {dir} {cmd}"
	if err := h.svc.Open(keyB); err != nil {
		t.Fatal(err)
	}
	if c := h.ran[0]; c.Dir != rootB || !strings.Contains(strings.Join(c.Args, " "), id) {
		t.Fatalf("open = %+v", c)
	}
	if d, err := h.svc.Details(keyB); err != nil || d.Root != rootB {
		t.Fatalf("details = %+v %v", d, err)
	}
	if _, err := h.svc.Details(id); err == nil {
		t.Fatal("bare id of a duplicated session must be rejected")
	}
}

func TestRemoteControl_FlagOpenAndLink(t *testing.T) {
	var rc, plain, root string
	h := newHarness(t, func(f *testfix.Fix) {
		root = f.ProjectRoot("a")
		rc = f.AddSession(root, testfix.SessionOpts{ExtraLines: []string{
			`{"type":"bridge-session","sessionId":"x","bridgeSessionId":"cse_01Abc"}`,
		}})
		plain = f.AddSession(root, testfix.SessionOpts{})
	})
	h.svc.goos = "darwin"
	res := h.svc.List()
	flags := map[string]bool{}
	for _, r := range res.Rows {
		flags[r.ID] = r.RemoteControl
	}
	if !flags[rc] || flags[plain] {
		t.Fatalf("flags = %v", flags)
	}
	if err := h.svc.OpenRemote(plain); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(h.ran[0].Args, " "), "--remote-control") {
		t.Fatalf("open remote = %+v", h.ran[0])
	}
	var opened []string
	SetURLOpener(h.svc, func(u string) { opened = append(opened, u) })
	if err := h.svc.OpenRemoteLink(rc); err != nil || len(opened) != 1 || opened[0] != "https://claude.ai/code/session_01Abc" {
		t.Fatalf("link: %v %v", err, opened)
	}
	if err := h.svc.OpenRemoteLink(plain); err == nil {
		t.Fatal("a session without Remote Control has no link")
	}
	if d, _ := h.svc.Details(rc); d.RemoteURL != "https://claude.ai/code/session_01Abc" {
		t.Fatalf("details url = %q", d.RemoteURL)
	}
}
