package toolconfig

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestToolconfig_RoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "csm")
	want := Config{ClaudeDir: "/x/.claude", Language: "ru", Terminal: "term {dir} {cmd}"}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || got != want {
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
	if err != nil || got != (Config{}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}
