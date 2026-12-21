package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/testfix"
	"github.com/alexleyn/csm/core/transcript"
)

func byID(t *testing.T, ss []Session, id string) Session {
	t.Helper()
	for _, s := range ss {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("session %s not found", id)
	return Session{}
}

func TestScan_Columns(t *testing.T) {
	f := testfix.New(t)
	gitRoot := f.ProjectRoot("withgit")
	if err := os.Mkdir(filepath.Join(gitRoot, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	idGit := f.AddSession(gitRoot, testfix.SessionOpts{})
	goneRoot := f.ProjectRoot("gone")
	idGone := f.AddSession(goneRoot, testfix.SessionOpts{})
	if err := os.RemoveAll(goneRoot); err != nil {
		t.Fatal(err)
	}
	tailRoot := f.ProjectRoot("tails")
	idTail := f.AddSession(tailRoot, testfix.SessionOpts{WithSubagent: true, WithFileHistory: true, Title: "named"})

	ss, err := Scan(f.Config(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 3 {
		t.Fatalf("got %d sessions", len(ss))
	}
	g := byID(t, ss, idGit)
	if !g.HasGit || g.RootMissing || g.Root != gitRoot || len(g.TailPaths) != 0 {
		t.Errorf("git session: %+v", g)
	}
	gone := byID(t, ss, idGone)
	if gone.HasGit || !gone.RootMissing {
		t.Errorf("gone session: %+v", gone)
	}
	tl := byID(t, ss, idTail)
	if tl.Name != "named" || len(tl.TailPaths) != 2 {
		t.Errorf("tail session: %+v", tl)
	}
	fi, _ := os.Stat(tl.File)
	want := fi.Size()
	for _, p := range tl.TailPaths {
		filepath.Walk(p, func(_ string, i os.FileInfo, err error) error {
			if err == nil && !i.IsDir() {
				want += i.Size()
			}
			return nil
		})
	}
	if tl.Size != want || tl.Size <= fi.Size() {
		t.Errorf("size %d want %d", tl.Size, want)
	}
}

func TestScan_RootWhenCwdChanges(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, testfix.SessionOpts{Cwds: []string{root, filepath.Join(root, "android", "src")}})
	ss, _ := Scan(f.Config(), t.TempDir())
	if got := byID(t, ss, id).Root; got != root {
		t.Errorf("Root=%q", got)
	}
}

func TestScan_RootMismatchFallsBackToFirstCwd(t *testing.T) {
	f := testfix.New(t)
	a := f.ProjectRoot("HealthScore")
	other := f.ProjectRoot("HealthSxore")
	id := f.AddSession(a, testfix.SessionOpts{Cwds: []string{other}})
	ss, _ := Scan(f.Config(), t.TempDir())
	if got := byID(t, ss, id).Root; got != other {
		t.Errorf("Root=%q want %q", got, other)
	}
}

func TestScan_NoCwd(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("x"), testfix.SessionOpts{NoCwd: true})
	ss, err := Scan(f.Config(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := byID(t, ss, id)
	if s.Root != "" || s.RootMissing || s.HasGit {
		t.Errorf("%+v", s)
	}
}

func TestScan_IgnoresNonSessions(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("m")
	id := f.AddSession(root, testfix.SessionOpts{WithMemory: true, WithSubagent: true})
	ss, _ := Scan(f.Config(), t.TempDir())
	if len(ss) != 1 || ss[0].ID != id {
		t.Errorf("got %+v", ss)
	}
}

func TestScan_CacheCorruptIgnoredAndReused(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("c"), testfix.SessionOpts{Title: "t"})
	cache := t.TempDir()
	if err := os.WriteFile(filepath.Join(cache, "scan.json"), []byte("{garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	ss, err := Scan(f.Config(), cache)
	if err != nil || byID(t, ss, id).Name != "t" {
		t.Fatalf("err=%v ss=%+v", err, ss)
	}
	b, err := os.ReadFile(filepath.Join(cache, "scan.json"))
	if err != nil || !strings.Contains(string(b), id) {
		t.Fatalf("cache not rewritten: %v %s", err, b)
	}
	ss, err = Scan(f.Config(), cache)
	if err != nil || len(ss) != 1 {
		t.Fatal(err)
	}
}

func TestRunningSessions(t *testing.T) {
	f := testfix.New(t)
	f.AddRunning(os.Getpid(), "live-id", "/x")
	f.AddRunning(999999, "dead-id", "/x")
	m, err := RunningSessions(f.Config())
	if err != nil {
		t.Fatal(err)
	}
	if m["live-id"] != os.Getpid() {
		t.Errorf("live missing: %v", m)
	}
	if _, ok := m["dead-id"]; ok {
		t.Errorf("dead present: %v", m)
	}
}

func TestRunningSessions_NoDir(t *testing.T) {
	m, err := RunningSessions(paths.Config{ConfigDir: t.TempDir()})
	if err != nil || len(m) != 0 {
		t.Errorf("%v %v", m, err)
	}
}

func TestScan_MarksRunning(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("r")
	id := f.AddSession(root, testfix.SessionOpts{})
	f.AddRunning(os.Getpid(), id, root)
	ss, _ := Scan(f.Config(), t.TempDir())
	if s := byID(t, ss, id); !s.Running || s.PID != os.Getpid() {
		t.Errorf("%+v", s)
	}
}

func TestSortBy_DefaultModifiedDesc(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("s")
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a := f.AddSession(root, testfix.SessionOpts{Start: t0, End: t0.Add(time.Hour)})
	b := f.AddSession(root, testfix.SessionOpts{Start: t0, End: t0.Add(3 * time.Hour)})
	c := f.AddSession(root, testfix.SessionOpts{Start: t0, End: t0.Add(2 * time.Hour)})
	ss, _ := Scan(f.Config(), t.TempDir())
	got := []string{ss[0].ID, ss[1].ID, ss[2].ID}
	want := []string{b, c, a}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("scan order %v want %v", got, want)
		}
	}
	SortBy(ss, ColModified, false)
	if ss[0].ID != a {
		t.Errorf("asc first=%s", ss[0].ID)
	}
}

func mkMeta(prompt string) transcript.Meta { return transcript.Meta{FirstPrompt: prompt} }

func TestSortBy_Name(t *testing.T) {
	ss := []Session{
		{ID: "1", Name: "beta"},
		{ID: "2", Name: "Alpha"},
		{ID: "3", Meta: mkMeta("gamma prompt")},
	}
	SortBy(ss, ColName, false)
	if ss[0].ID != "2" || ss[1].ID != "1" || ss[2].ID != "3" {
		t.Errorf("%v", ss)
	}
	SortBy(ss, ColName, true)
	if ss[0].ID != "3" {
		t.Errorf("desc %v", ss)
	}
}

func TestFindByPrefix_Ambiguous(t *testing.T) {
	ss := []Session{{ID: "abc123"}, {ID: "abd456"}, {ID: "xyz"}}
	if _, err := FindByPrefix(ss, "ab"); err == nil {
		t.Error("expected ambiguity error")
	}
	if _, err := FindByPrefix(ss, "q"); err == nil {
		t.Error("expected not found error")
	}
	s, err := FindByPrefix(ss, "abc")
	if err != nil || s.ID != "abc123" {
		t.Errorf("%v %v", s, err)
	}
}

func BenchmarkScan1000(b *testing.B) {
	f := testfix.New(b)
	root := f.ProjectRoot("bench")
	for i := 0; i < 1000; i++ {
		f.AddSession(root, testfix.SessionOpts{ExtraLines: manyLines(196)})
	}
	cache := b.TempDir()
	if _, err := Scan(f.Config(), cache); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ss, err := Scan(f.Config(), cache)
		if err != nil || len(ss) != 1000 {
			b.Fatal(err, len(ss))
		}
	}
}

func manyLines(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = `{"type":"progress","data":"filler"}`
	}
	return out
}

func TestScan_FailedReadNotCached(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("p"), testfix.SessionOpts{Title: "t"})
	var file string
	ss, _ := Scan(f.Config(), "")
	file = byID(t, ss, id).File
	cache := t.TempDir()
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(f.Config(), cache); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	ss, err := Scan(f.Config(), cache)
	if err != nil {
		t.Fatal(err)
	}
	if got := byID(t, ss, id).Name; got != "t" {
		t.Fatalf("failed read was cached: name %q", got)
	}
}

func TestScan_SkipsBareJSONL(t *testing.T) {
	f := testfix.New(t)
	id := f.AddSession(f.ProjectRoot("p"), testfix.SessionOpts{})
	ss, _ := Scan(f.Config(), "")
	dir := byID(t, ss, id).ProjectDir
	os.WriteFile(filepath.Join(dir, ".jsonl"), []byte("{}\n"), 0o600)
	ss, _ = Scan(f.Config(), "")
	for _, s := range ss {
		if s.ID == "" {
			t.Fatalf("empty-ID session listed: %+v", s)
		}
	}
	if len(ss) != 1 {
		t.Fatalf("got %d sessions", len(ss))
	}
}

func TestFolderCacheDir(t *testing.T) {
	base := t.TempDir()
	a := filepath.Join(t.TempDir(), "a")
	b := filepath.Join(t.TempDir(), "b")
	da := FolderCacheDir(base, paths.Config{ConfigDir: a})
	db := FolderCacheDir(base, paths.Config{ConfigDir: b})
	if da == db {
		t.Fatal("folders share a cache dir")
	}
	if filepath.Dir(da) != base {
		t.Fatalf("not under base: %s", da)
	}
	if FolderCacheDir(base, paths.Config{ConfigDir: a + string(filepath.Separator)}) != da {
		t.Fatal("same folder must give the same cache dir")
	}
	if FolderCacheDir("", paths.Config{ConfigDir: a}) != "" {
		t.Fatal("empty base must disable the cache")
	}
}

func TestFindByPrefix_CopiesInSeveralProjects(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	ss := []Session{
		{ID: "abc123", ProjectDir: "/p/-x-a", Root: a},
		{ID: "abc123", ProjectDir: "/p/-x-b", Root: filepath.Join(dir, "b")},
	}
	if err := os.MkdirAll(a, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := FindByPrefix(ss, "abc")
	if err == nil || !strings.Contains(err.Error(), "several projects") {
		t.Fatalf("err = %v", err)
	}
	s, err := FindByPrefix(ss, filepath.Join(a, "abc"))
	if err != nil || s.ProjectDir != "/p/-x-a" {
		t.Fatalf("by root: %v %v", s, err)
	}
	s, err = FindByPrefix(ss, "-x-b/abc")
	if err != nil || s.ProjectDir != "/p/-x-b" {
		t.Fatalf("by project dir: %v %v", s, err)
	}
	if s, err := Find(ss, ss[1].Key()); err != nil || s.Root != ss[1].Root {
		t.Fatalf("Find by key: %v %v", s, err)
	}
	if _, err := Find(ss, "abc123"); err == nil {
		t.Fatal("Find by bare id must be ambiguous")
	}
}
