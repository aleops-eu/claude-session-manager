package backup

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestCreateAndLoad(t *testing.T) {
	tool := t.TempDir()
	src := t.TempDir()
	f := filepath.Join(src, "a.jsonl")
	os.WriteFile(f, []byte("hello"), 0o640)
	mt := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(f, mt, mt)
	d := filepath.Join(src, "dir")
	os.MkdirAll(filepath.Join(d, "sub"), 0o755)
	os.WriteFile(filepath.Join(d, "sub", "b.txt"), []byte("bee"), 0o644)
	os.Symlink("b.txt", filepath.Join(d, "sub", "link"))

	m, err := Create(tool, "delete", []string{f, d, filepath.Join(src, "missing")})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Entries) != 2 {
		t.Fatalf("entries: %+v", m.Entries)
	}
	bdir := filepath.Join(tool, "backups", m.ID)
	st, err := os.Stat(filepath.Join(bdir, m.Entries[0].Stored))
	if err != nil {
		t.Fatal(err)
	}
	if (runtime.GOOS != "windows" && st.Mode().Perm() != 0o640) || !st.ModTime().Equal(mt) {
		t.Fatalf("mode/mtime not preserved: %v %v", st.Mode(), st.ModTime())
	}
	if !m.Entries[1].IsDir {
		t.Fatal("dir entry")
	}
	b, err := os.ReadFile(filepath.Join(bdir, m.Entries[1].Stored, "sub", "b.txt"))
	if err != nil || string(b) != "bee" {
		t.Fatalf("dir copy: %v %q", err, b)
	}
	tgt, err := os.Readlink(filepath.Join(bdir, m.Entries[1].Stored, "sub", "link"))
	if err != nil || tgt != "b.txt" {
		t.Fatalf("symlink: %v %q", err, tgt)
	}
	m.TrashedRoot = "/x"
	m.Move = &MoveInfo{OldRoot: "a", NewRoot: "b", SessionIDs: []string{"s"}}
	m.HistoryLines = []byte("l1\nl2")
	if err := m.Save(tool); err != nil {
		t.Fatal(err)
	}
	got, err := Load(tool, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != m.ID || got.Op != "delete" || got.TrashedRoot != "/x" || got.Move.NewRoot != "b" ||
		string(got.HistoryLines) != "l1\nl2" || len(got.Entries) != 2 || !got.Created.Equal(m.Created) {
		t.Fatalf("mismatch: %+v", got)
	}
	l, err := List(tool)
	if err != nil || len(l) != 1 {
		t.Fatalf("list: %v %v", l, err)
	}
}

func TestCreateErrorRemovesPartial(t *testing.T) {
	tool := t.TempDir()
	src := t.TempDir()
	f := filepath.Join(src, "a")
	os.WriteFile(f, []byte("x"), 0o000)
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("needs unix permissions (non-root)")
	}
	if _, err := Create(tool, "delete", []string{f}); err == nil {
		t.Fatal("expected error")
	}
	ents, _ := os.ReadDir(filepath.Join(tool, "backups"))
	if len(ents) != 0 {
		t.Fatalf("partial left: %v", ents)
	}
}

func TestPrune(t *testing.T) {
	tool := t.TempDir()
	mk := func(id string, age time.Duration) {
		m := &Manifest{ID: id, Op: "delete", Created: time.Now().Add(-age)}
		os.MkdirAll(filepath.Join(tool, "backups", id), 0o755)
		if err := m.Save(tool); err != nil {
			t.Fatal(err)
		}
	}
	mk("old", 31*24*time.Hour)
	mk("new", 29*24*time.Hour)
	os.MkdirAll(filepath.Join(tool, "backups", "nomanifest"), 0o755)
	os.MkdirAll(filepath.Join(tool, "backups", "corrupt"), 0o755)
	os.WriteFile(filepath.Join(tool, "backups", "corrupt", "manifest.json"), []byte("{"), 0o644)
	if err := Prune(tool, 30*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	exists := func(id string) bool { _, err := os.Stat(filepath.Join(tool, "backups", id)); return err == nil }
	if exists("old") || !exists("new") || !exists("nomanifest") || !exists("corrupt") {
		t.Fatal("prune result wrong")
	}
	l, err := List(tool)
	if err != nil || len(l) != 1 {
		t.Fatalf("list should skip bad: %v %v", l, err)
	}
}

func TestCreateIDCollision(t *testing.T) {
	tool := t.TempDir()
	first, err := Create(tool, "delete", nil)
	if err != nil {
		t.Fatal(err)
	}
	orig := newID
	defer func() { newID = orig }()
	calls := 0
	newID = func(now time.Time) (string, error) {
		calls++
		if calls == 1 {
			return first.ID, nil
		}
		return orig(now)
	}
	src := filepath.Join(t.TempDir(), "f")
	os.WriteFile(src, []byte("x"), 0o644)
	m, err := Create(tool, "delete", []string{src})
	if err != nil {
		t.Fatal(err)
	}
	if m.ID == first.ID {
		t.Fatal("same ID reused")
	}
	if _, err := Load(tool, first.ID); err != nil {
		t.Fatalf("pre-existing backup lost: %v", err)
	}
}

func TestCreateTopLevelSymlinkCopiesContent(t *testing.T) {
	tool := t.TempDir()
	src := t.TempDir()
	real := filepath.Join(src, "real.json")
	os.WriteFile(real, []byte(`{"a":1}`), 0o600)
	link := filepath.Join(src, ".claude.json")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks")
	}
	m, err := Create(tool, "move", []string{link})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Entries) != 1 || m.Entries[0].Orig != link {
		t.Fatalf("entries: %+v", m.Entries)
	}
	stored := filepath.Join(tool, "backups", m.ID, m.Entries[0].Stored)
	st, err := os.Lstat(stored)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		t.Fatal("top-level symlink stored as a link")
	}
	b, _ := os.ReadFile(stored)
	if string(b) != `{"a":1}` {
		t.Fatalf("content %q", b)
	}
}
