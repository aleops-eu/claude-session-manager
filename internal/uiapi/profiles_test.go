package uiapi

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/alexleyn/csm/core/testfix"
	"github.com/alexleyn/csm/core/toolconfig"
)

func TestProfiles_AddSwitchList(t *testing.T) {
	h := newHarness(t, func(f *testfix.Fix) { f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	if len(h.svc.List().Rows) != 1 {
		t.Fatal("first dir")
	}
	f2 := testfix.New(t)
	f2.AddSession(f2.ProjectRoot("b1"), testfix.SessionOpts{})
	f2.AddSession(f2.ProjectRoot("b2"), testfix.SessionOpts{})
	d2 := f2.Config().ConfigDir
	if p := h.svc.Profiles(); p.Profiles == nil || len(p.Profiles) != 0 || p.DefaultDir != h.f.Config().ConfigDir {
		t.Fatalf("initial = %+v", p)
	}
	if err := h.svc.AddProfile("work", d2); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.SwitchProfile("work"); err != nil {
		t.Fatal(err)
	}
	res := h.svc.List()
	if res.Total != 2 || res.ConfigDir != d2 {
		t.Fatalf("list = %+v", res)
	}
	p := h.svc.Profiles()
	if p.Active != "work" || len(p.Profiles) != 1 || p.Profiles[0].ClaudeDir != d2 {
		t.Fatalf("profiles = %+v", p)
	}
	saved, err := toolconfig.Load(h.svc.toolDir)
	if err != nil || saved.ActiveDir() != d2 {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	if err := h.svc.RenameProfile("work", "job"); err != nil || h.svc.Profiles().Active != "job" {
		t.Fatalf("rename: %v %+v", err, h.svc.Profiles())
	}
	if err := h.svc.SwitchProfile(""); err != nil {
		t.Fatal(err)
	}
	if res := h.svc.List(); res.Total != 1 || res.ConfigDir != h.f.Config().ConfigDir {
		t.Fatalf("back = %+v", res)
	}
	if err := h.svc.SwitchProfile("nope"); err == nil {
		t.Error("unknown profile should fail")
	}
}

func TestProfiles_SwitchClearsPlans(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	h.svc.List()
	p, err := h.svc.PlanDelete([]string{id})
	if err != nil {
		t.Fatal(err)
	}
	f2 := testfix.New(t)
	if err := h.svc.AddProfile("other", f2.Config().ConfigDir); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.SwitchProfile("other"); err != nil {
		t.Fatal(err)
	}
	r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Consented: []string{id}})
	if !strings.Contains(r.Error, "plan expired") {
		t.Fatalf("result = %+v", r)
	}
	if err := h.svc.SwitchProfile(""); err != nil {
		t.Fatal(err)
	}
	if rows := h.svc.List().Rows; len(rows) != 1 || rows[0].ID != id {
		t.Fatalf("original session touched: %+v", rows)
	}
}

func TestProfiles_RemoveActiveFallsBack(t *testing.T) {
	h := newHarness(t, nil)
	f2 := testfix.New(t)
	if err := h.svc.AddProfile("w", f2.Config().ConfigDir); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.SwitchProfile("w"); err != nil {
		t.Fatal(err)
	}
	if h.svc.List().ConfigDir != f2.Config().ConfigDir {
		t.Fatal("not switched")
	}
	if err := h.svc.RemoveProfile("w"); err != nil {
		t.Fatal(err)
	}
	if got := h.svc.List().ConfigDir; got != h.f.Config().ConfigDir {
		t.Fatalf("ConfigDir = %q", got)
	}
	if p := h.svc.Profiles(); p.Active != "" || len(p.Profiles) != 0 {
		t.Fatalf("profiles = %+v", p)
	}
	if _, err := os.Stat(f2.Config().ConfigDir); err != nil {
		t.Errorf("folder touched: %v", err)
	}
}

func TestSetToolConfig_KeepsProfiles(t *testing.T) {
	h := newHarness(t, nil)
	f2 := testfix.New(t)
	if err := h.svc.AddProfile("w", f2.Config().ConfigDir); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.SetToolConfig(toolconfig.Config{Language: "ru", ClaudeDir: "/ignored"}); err != nil {
		t.Fatal(err)
	}
	if p := h.svc.Profiles(); len(p.Profiles) != 1 {
		t.Fatalf("memory = %+v", p)
	}
	saved, err := toolconfig.Load(h.svc.toolDir)
	if err != nil || len(saved.Profiles) != 1 || saved.Language != "ru" || saved.ClaudeDir != "" {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	if h.svc.List().ConfigDir != h.f.Config().ConfigDir {
		t.Error("SetToolConfig changed the folder")
	}
}

func TestProfiles_MissingFolderSwitch(t *testing.T) {
	h := newHarness(t, func(f *testfix.Fix) { f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	f2 := testfix.New(t)
	d := f2.Config().ConfigDir
	if err := h.svc.AddProfile("gone", d); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(d); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.SwitchProfile("gone"); err != nil {
		t.Fatal(err)
	}
	res := h.svc.List()
	if len(res.Rows) != 0 || res.ConfigDir != d {
		t.Fatalf("missing folder: res = %+v", res)
	}
	if err := h.svc.SwitchProfile(""); err != nil {
		t.Fatalf("switch back: %v", err)
	}
	res = h.svc.List()
	if len(res.Rows) != 1 || res.Error != "" || res.ConfigDir != h.f.Config().ConfigDir {
		t.Fatalf("default: res = %+v", res)
	}
}

func TestProfiles_SeesChangesOnDisk(t *testing.T) {
	h := newHarness(t, func(f *testfix.Fix) { f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	h.svc.List()
	f2 := testfix.New(t)
	f2.AddSession(f2.ProjectRoot("b1"), testfix.SessionOpts{})
	f2.AddSession(f2.ProjectRoot("b2"), testfix.SessionOpts{})
	d2 := f2.Config().ConfigDir

	// A terminal `csm profile add` behind the service's back.
	disk, err := toolconfig.Load(h.svc.toolDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := disk.AddProfile("cli", d2); err != nil {
		t.Fatal(err)
	}
	if err := toolconfig.Save(h.svc.toolDir, disk); err != nil {
		t.Fatal(err)
	}
	if p := h.svc.Profiles(); len(p.Profiles) != 1 || p.Profiles[0].Name != "cli" {
		t.Fatalf("Profiles() = %+v", p)
	}
	if err := h.svc.SetToolConfig(toolconfig.Config{Language: "ru"}); err != nil {
		t.Fatal(err)
	}
	saved, err := toolconfig.Load(h.svc.toolDir)
	if err != nil || len(saved.Profiles) != 1 || saved.Language != "ru" {
		t.Fatalf("SetToolConfig dropped the CLI profile: %+v, %v", saved, err)
	}

	// A terminal `csm profile use cli`.
	saved.ActiveProfile = "cli"
	if err := toolconfig.Save(h.svc.toolDir, saved); err != nil {
		t.Fatal(err)
	}
	if res := h.svc.List(); res.ConfigDir != d2 || res.Total != 2 {
		t.Fatalf("List after CLI switch = %+v", res)
	}
	if got := h.svc.GetToolConfig(); got.ActiveProfile != "cli" || got.Language != "ru" {
		t.Fatalf("tool = %+v", got)
	}

	// Another profile added on disk survives a GUI profile edit.
	saved.Profiles = append(saved.Profiles, toolconfig.Profile{Name: "x", ClaudeDir: h.f.Config().ConfigDir})
	if err := toolconfig.Save(h.svc.toolDir, saved); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.RenameProfile("cli", "work"); err != nil {
		t.Fatal(err)
	}
	if p := h.svc.Profiles(); len(p.Profiles) != 2 || p.Active != "work" {
		t.Fatalf("after rename = %+v", p)
	}
}

func TestBackups_ConfigDir(t *testing.T) {
	var id string
	h := newHarness(t, func(f *testfix.Fix) { id = f.AddSession(f.ProjectRoot("a"), testfix.SessionOpts{}) })
	h.svc.List()
	p, err := h.svc.PlanDelete([]string{id})
	if err != nil {
		t.Fatal(err)
	}
	if r := h.svc.Apply(ApplyRequest{PlanID: p.ID, Consented: []string{id}}); r.Error != "" {
		t.Fatal(r.Error)
	}
	bs, err := h.svc.Backups()
	if err != nil || len(bs) != 1 || bs[0].ConfigDir != h.f.Config().ConfigDir {
		t.Fatalf("backups = %+v, %v", bs, err)
	}
	if bs[0].Foreign || bs[0].ProfileName != "" {
		t.Fatalf("own backup: %+v", bs[0])
	}
	// Save the current folder as a profile, switch away: the backup is foreign
	// and names its profile.
	if err := h.svc.AddProfile("home", h.f.Config().ConfigDir+string(os.PathSeparator)); err != nil {
		t.Fatal(err)
	}
	f2 := testfix.New(t)
	if err := h.svc.AddProfile("other", f2.Config().ConfigDir); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.SwitchProfile("other"); err != nil {
		t.Fatal(err)
	}
	bs, _ = h.svc.Backups()
	if !bs[0].Foreign || bs[0].ProfileName != "home" {
		t.Fatalf("foreign backup: %+v", bs[0])
	}
	if err := h.svc.SwitchProfile("home"); err != nil {
		t.Fatal(err)
	}
	if bs, _ = h.svc.Backups(); bs[0].Foreign || bs[0].ProfileName != "home" {
		t.Fatalf("back home: %+v", bs[0])
	}
}

func TestOpen_PassesConfigDirFromProfile(t *testing.T) {
	h := newHarness(t, nil)
	h.svc.goos = "darwin"
	if runtime.GOOS == "windows" {
		// darwin quoting would AppleScript-escape a Windows path's backslashes.
		h.svc.goos = "windows"
	}
	f2 := testfix.New(t)
	d2 := f2.Config().ConfigDir
	id2 := f2.AddSession(f2.ProjectRoot("b"), testfix.SessionOpts{})
	if err := h.svc.AddProfile("w", d2); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.SwitchProfile("w"); err != nil {
		t.Fatal(err)
	}
	h.svc.List()
	if err := h.svc.Open(id2); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(append(h.ran[0].Env, h.ran[0].Args...), "\n"), "CLAUDE_CONFIG_DIR="+d2) {
		t.Fatalf("env = %v", h.ran[0].Env)
	}
	// Non-explicit config: no env.
	h.svc.cfg.Explicit = false
	if err := h.svc.Open(id2); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(append(h.ran[1].Env, h.ran[1].Args...), "\n"), "CLAUDE_CONFIG_DIR") {
		t.Fatalf("ran = %+v", h.ran[1])
	}
}
