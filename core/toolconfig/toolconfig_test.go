package toolconfig

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestToolconfig_RoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "csm")
	want := Config{Profiles: []Profile{{Name: "x", ClaudeDir: "/x/.claude"}}, ActiveProfile: "x", Language: "ru", Terminal: "term {dir} {cmd}"}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(filepath.Join(dir, "settings.json"))
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v, %v", st.Mode(), err)
		}
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Errorf("leftover files: %v", ents)
	}
}

func TestToolconfig_MissingFile(t *testing.T) {
	got, err := Load(t.TempDir())
	if err != nil || !reflect.DeepEqual(got, Config{}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestBackupDays(t *testing.T) {
	dir := t.TempDir()
	if c, _ := Load(dir); c.BackupDays != nil || c.EffectiveBackupDays() != 30 {
		t.Fatalf("default: %+v", c)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if len(b) != 0 {
		t.Fatalf("unexpected file: %s", b)
	}
	if err := Save(dir, Config{}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(dir, "settings.json"))
	if strings.Contains(string(b), "backupDays") {
		t.Errorf("nil BackupDays must be omitted: %s", b)
	}
	for _, n := range []int{0, 7} {
		n := n
		if err := Save(dir, Config{BackupDays: &n}); err != nil {
			t.Fatal(err)
		}
		got, err := Load(dir)
		if err != nil || got.BackupDays == nil || *got.BackupDays != n || got.EffectiveBackupDays() != n {
			t.Fatalf("n=%d got %+v, %v", n, got, err)
		}
	}
}

func TestValidateBackupDays(t *testing.T) {
	if ValidateBackupDays(-1) == nil {
		t.Error("-1 must be rejected")
	}
	if ValidateBackupDays(0) != nil || ValidateBackupDays(30) != nil {
		t.Error("0 and 30 are valid")
	}
}

func TestEffectiveBackupDays_NegativeClamped(t *testing.T) {
	n := -5
	if got := (Config{BackupDays: &n}).EffectiveBackupDays(); got != 30 {
		t.Fatalf("got %d", got)
	}
}

func TestBackupDays_UpperBound(t *testing.T) {
	if ValidateBackupDays(36501) == nil || !strings.Contains(ValidateBackupDays(36501).Error(), "0-36500") && !strings.Contains(ValidateBackupDays(36501).Error(), "0–36500") {
		t.Error("36501 must be rejected mentioning 0-36500")
	}
	if ValidateBackupDays(36500) != nil {
		t.Error("36500 is valid")
	}
	n := 999999
	if got := (Config{BackupDays: &n}).EffectiveBackupDays(); got != 0 {
		t.Fatalf("got %d", got)
	}
}

func TestUpdateCheckEnabled(t *testing.T) {
	if !(Config{}).UpdateCheckEnabled() {
		t.Fatal("nil should be on")
	}
	f := false
	if (Config{AutoUpdateCheck: &f}).UpdateCheckEnabled() {
		t.Fatal("false should be off")
	}
}
