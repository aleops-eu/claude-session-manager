package toolconfig

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkdir(t *testing.T, p string) string {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAddProfile_Validation(t *testing.T) {
	tmp := t.TempDir()
	dir := mkdir(t, filepath.Join(tmp, "a"))
	cases := []struct {
		name string
		dir  string
		want error
	}{
		{"", dir, ErrInvalidProfileName},
		{"   ", dir, ErrInvalidProfileName},
		{strings.Repeat("я", 41), dir, ErrInvalidProfileName},
		{"Default", dir, ErrInvalidProfileName},
		{"ПО УМОЛЧАНИЮ", dir, ErrInvalidProfileName},
		{"x", filepath.Join(tmp, "missing"), ErrFolderMissing},
	}
	for _, c := range cases {
		var cfg Config
		if err := cfg.AddProfile(c.name, c.dir); !errors.Is(err, c.want) {
			t.Errorf("%q: got %v want %v", c.name, err, c.want)
		}
	}
	var cfg Config
	if err := cfg.AddProfile("x", "rel/dir"); err == nil {
		t.Error("relative dir accepted")
	}
	if err := cfg.AddProfile(strings.Repeat("я", 40), dir); err != nil {
		t.Errorf("40 runes: %v", err)
	}

	cfg = Config{}
	if err := cfg.AddProfile("work", dir); err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddProfile("WORK", mkdir(t, filepath.Join(tmp, "b"))); !errors.Is(err, ErrProfileExists) {
		t.Errorf("exists: %v", err)
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("symlink:", err)
	}
	if err := cfg.AddProfile("other", link); !errors.Is(err, ErrDuplicateFolder) {
		t.Errorf("dup: %v", err)
	}

	cfg = Config{}
	if err := cfg.AddProfile(" work ", dir); err != nil || cfg.Profiles[0].Name != "work" {
		t.Errorf("trim: %v %+v", err, cfg.Profiles)
	}
}

func TestRenameRemoveUse(t *testing.T) {
	tmp := t.TempDir()
	a := mkdir(t, filepath.Join(tmp, "a"))
	b := mkdir(t, filepath.Join(tmp, "b"))
	var cfg Config
	if err := cfg.AddProfile("one", a); err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddProfile("two", b); err != nil {
		t.Fatal(err)
	}
	if err := cfg.UseProfile("one"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.RenameProfile("one", "uno"); err != nil || cfg.ActiveProfile != "uno" {
		t.Fatalf("rename: %v %q", err, cfg.ActiveProfile)
	}
	if err := cfg.RenameProfile("uno", "TWO"); !errors.Is(err, ErrProfileExists) {
		t.Errorf("rename clash: %v", err)
	}
	if err := cfg.RenameProfile("nope", "z"); !errors.Is(err, ErrProfileNotFound) {
		t.Errorf("rename missing: %v", err)
	}
	if d := cfg.ActiveDir(); d != a {
		t.Errorf("ActiveDir %q", d)
	}
	if err := cfg.RemoveProfile("uno"); err != nil || cfg.ActiveProfile != "" {
		t.Fatalf("remove: %v %q", err, cfg.ActiveProfile)
	}
	if _, err := os.Stat(a); err != nil {
		t.Error("folder removed")
	}
	if err := cfg.RemoveProfile("uno"); !errors.Is(err, ErrProfileNotFound) {
		t.Errorf("remove missing: %v", err)
	}
	if err := cfg.UseProfile("nope"); !errors.Is(err, ErrProfileNotFound) {
		t.Errorf("use nope: %v", err)
	}
	if err := cfg.UseProfile(""); err != nil {
		t.Errorf("use default: %v", err)
	}
	if d, ok := cfg.ProfileDir("two"); !ok || d != b {
		t.Errorf("ProfileDir %q %v", d, ok)
	}
}

func TestActiveDir_UnknownActive(t *testing.T) {
	c := Config{ActiveProfile: "gone"}
	if c.ActiveDir() != "" {
		t.Error("expected empty")
	}
}

func TestLoad_MigratesClaudeDir(t *testing.T) {
	tmp := t.TempDir()
	for _, tc := range []struct{ base, want string }{{"work", "work"}, {"default", "Profile"}} {
		tool := t.TempDir()
		dir := filepath.Join(tmp, tc.base)
		raw, _ := json.Marshal(map[string]string{"claudeDir": dir})
		if err := os.WriteFile(filepath.Join(tool, "settings.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := Load(tool)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Profiles) != 1 || c.Profiles[0].Name != tc.want || c.Profiles[0].ClaudeDir != dir ||
			c.ActiveProfile != tc.want || c.ClaudeDir != "" {
			t.Fatalf("%s: %+v", tc.base, c)
		}
		if err := Save(tool, c); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(tool, "settings.json"))
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		if _, ok := m["claudeDir"]; ok {
			t.Error("top-level claudeDir still saved")
		}
		c2, err := Load(tool)
		if err != nil || len(c2.Profiles) != 1 || c2.Profiles[0].Name != tc.want {
			t.Fatalf("reload: %v %+v", err, c2)
		}
	}
}

func TestMigrate_RootFolderFallsBack(t *testing.T) {
	c := Config{ClaudeDir: string(filepath.Separator)}
	c.migrate()
	if len(c.Profiles) != 1 || c.Profiles[0].Name != "Profile" || c.ActiveProfile != "Profile" {
		t.Fatalf("%+v", c)
	}
}

func TestAddProfile_CleansDir(t *testing.T) {
	dir := mkdir(t, filepath.Join(t.TempDir(), "a"))
	var c Config
	if err := c.AddProfile("x", dir+string(filepath.Separator)); err != nil {
		t.Fatal(err)
	}
	if c.Profiles[0].ClaudeDir != dir {
		t.Fatalf("stored %q want %q", c.Profiles[0].ClaudeDir, dir)
	}
}
