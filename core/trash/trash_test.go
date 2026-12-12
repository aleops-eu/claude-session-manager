package trash

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestFreedesktop(t *testing.T) {
	base := t.TempDir()
	trashDir := filepath.Join(base, "Trash")
	now := time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC)
	for i, want := range []string{"my proj", "my proj.2"} {
		p := filepath.Join(base, "my proj")
		os.MkdirAll(p, 0o755)
		os.WriteFile(filepath.Join(p, "f"), []byte("x"), 0o644)
		if err := trashFreedesktop(p, trashDir, now); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("still exists")
		}
		if _, err := os.Stat(filepath.Join(trashDir, "files", want, "f")); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		info, err := os.ReadFile(filepath.Join(trashDir, "info", want+".trashinfo"))
		if err != nil {
			t.Fatal(err)
		}
		s := string(info)
		if !strings.HasPrefix(s, "[Trash Info]\nPath=") || !strings.Contains(s, "my%20proj\n") ||
			!strings.Contains(s, "DeletionDate=2026-12-13T15:04:05") {
			t.Fatalf("info: %q", s)
		}
	}
}

func TestMoveToTrashLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux only")
	}
	x := t.TempDir()
	t.Setenv("XDG_DATA_HOME", x)
	p := filepath.Join(x, "proj")
	os.MkdirAll(p, 0o755)
	if err := MoveToTrash(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(x, "Trash", "files", "proj")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(x, "Trash", "info", "proj.trashinfo")); err != nil {
		t.Fatal(err)
	}
}

func TestMoveToTrashReal(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("covered by Linux test")
	}
	if os.Getenv("CSM_TEST_REAL_TRASH") != "1" {
		t.Skip("set CSM_TEST_REAL_TRASH=1 to use the real trash")
	}
	p := filepath.Join(t.TempDir(), "csm-trash-test")
	os.MkdirAll(p, 0o755)
	if err := MoveToTrash(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("still exists")
	}
}
