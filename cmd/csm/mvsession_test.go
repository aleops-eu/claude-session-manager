package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/paths"
)

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func jsonString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *env) newFolder(t *testing.T) string {
	t.Helper()
	return e.f.ProjectRoot("gamma")
}

func (e *env) listedRoot(t *testing.T, id string) string {
	t.Helper()
	out, errb, code := e.run("list", "--json")
	if code != 0 {
		t.Fatalf("list: code %d %s", code, errb)
	}
	var v []struct{ ID, Root string }
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	for _, s := range v {
		if s.ID == id {
			return s.Root
		}
	}
	t.Fatalf("session %s not listed: %s", id, out)
	return ""
}

func (e *env) assertAt(t *testing.T, id, root string) {
	t.Helper()
	enc, err := paths.EncodeProjectDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.f.Config().ProjectsDir(), enc, id+".jsonl")); err != nil {
		t.Errorf("transcript not in the project folder of %s: %v", root, err)
	}
	if got := e.listedRoot(t, id); paths.SamePathKey(got) != paths.SamePathKey(root) {
		t.Errorf("listed root %q, want %q", got, root)
	}
}

func TestMvSession_DryRun(t *testing.T) {
	e := newEnv(t)
	dest := e.newFolder(t)
	e.f.WriteHistory(`{"display":"hi","project":` + jsonString(t, e.rootB) + `,"sessionId":"` + e.b + `"}`)
	file, history := e.sessionFile(e.b), e.f.Config().HistoryFile()
	before := map[string][]byte{file: readFile(t, file), history: readFile(t, history)}
	out, errb, code := e.run("mv-session", e.b, dest, "--dry-run")
	if code != 0 {
		t.Fatalf("code %d out %q err %q", code, out, errb)
	}
	for _, want := range []string{"Plan: move-session", "Beta work", tildePath(e.rootB), "-> " + tildePath(dest)} {
		if !strings.Contains(out, want) {
			t.Errorf("plan lacks %q: %q", want, out)
		}
	}
	for path, want := range before {
		if !bytes.Equal(readFile(t, path), want) {
			t.Errorf("%s changed on dry-run", path)
		}
	}
	if ms, err := backup.List(e.toolDir(t)); err != nil || len(ms) != 0 {
		t.Errorf("backups after dry-run: %v %v", ms, err)
	}
}

func TestMvSession_DifferentRootsShowFrom(t *testing.T) {
	e := newEnv(t)
	dest := e.newFolder(t)
	out, errb, code := e.run("mv-session", e.a, e.b, dest, "--dry-run")
	if code != 0 {
		t.Fatalf("code %d err %q", code, errb)
	}
	for _, root := range []string{e.rootA, e.rootB} {
		if want := tildePath(root) + "  -> " + tildePath(dest); !strings.Contains(out, want) {
			t.Errorf("plan lacks %q: %q", want, out)
		}
	}
}

func TestMvSession_ApplyAndRestore(t *testing.T) {
	e := newEnv(t)
	dest := e.newFolder(t)
	t.Chdir(filepath.Dir(dest))
	// uid prefixes, two sessions, a relative folder.
	out, errb, code := e.run("mv-session", e.a, e.b, filepath.Base(dest), "-y")
	if code != 0 {
		t.Fatalf("code %d out %q err %q", code, out, errb)
	}
	abs, err := filepath.Abs(filepath.Base(dest))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`Moved 2 session\(s\) to (.+)\. Backup: (\S+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no success line: %q", out)
	}
	if m[1] != tildePath(abs) {
		t.Errorf("folder %q, want %q", m[1], tildePath(abs))
	}
	e.assertAt(t, e.a, abs)
	e.assertAt(t, e.b, abs)

	out, errb, code = e.run("restore", m[2], "-y")
	if code != 0 {
		t.Fatalf("restore: code %d out %q err %q", code, out, errb)
	}
	e.assertAt(t, e.a, e.rootA)
	e.assertAt(t, e.b, e.rootB)
}

func TestMvSession_MissingFolder_Exit2(t *testing.T) {
	e := newEnv(t)
	dest := filepath.Join(t.TempDir(), "nope")
	out, errb, code := e.run("mv-session", e.b, dest, "-y")
	if code != exitBlocked || !strings.Contains(out, "destination folder does not exist") {
		t.Fatalf("code %d out %q err %q", code, out, errb)
	}
	e.assertAt(t, e.b, e.rootB)
	if _, err := os.Stat(dest); err == nil {
		t.Error("destination was created")
	}
}

func TestMvSession_NotTTY_Exit4(t *testing.T) {
	e := newEnv(t)
	_, errb, code := e.run("mv-session", e.b, e.newFolder(t))
	if code != exitNoTTY {
		t.Fatalf("code %d err %q", code, errb)
	}
	e.assertAt(t, e.b, e.rootB)
}

func TestMvSession_Declined(t *testing.T) {
	e := newEnv(t)
	e.tty, e.stdin = true, "n\n"
	out, _, code := e.run("mv-session", e.b, e.newFolder(t))
	if code != 0 || !strings.Contains(out, "Cancelled.") {
		t.Fatalf("code %d out %q", code, out)
	}
	e.assertAt(t, e.b, e.rootB)
}

func TestApplyError_MoveSessionRollbackNoRestoreHint(t *testing.T) {
	a := &app{toolDir: "/tool"}
	rb := &ops.RollbackError{Cause: errors.New("boom"), Left: []string{"x in y"}, BackupID: "bk1"}
	err := a.applyError(rb, &backup.Manifest{ID: "bk1", Op: "move-session"}, "move-session")
	var ee *exitErr
	if !errors.As(err, &ee) || ee.code != exitError {
		t.Fatalf("%v", err)
	}
	want := "Original Claude files are in " + filepath.Join("/tool", "backups", "bk1", "files") + "; see manifest.json there."
	if strings.Contains(ee.msg, "csm restore") || !strings.Contains(ee.msg, want) {
		t.Errorf("msg %q", ee.msg)
	}
}
