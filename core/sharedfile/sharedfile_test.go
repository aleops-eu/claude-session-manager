package sharedfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func write(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func appendTo(t *testing.T, p, s string) {
	t.Helper()
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(s)
	f.Close()
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGuardedRewrite_MissingFile(t *testing.T) {
	called := false
	err := GuardedRewrite(filepath.Join(t.TempDir(), "nope"), func(b []byte) ([]byte, error) {
		called = true
		return b, nil
	})
	if err != nil || called {
		t.Fatalf("err=%v called=%v", err, called)
	}
}

func TestGuardedRewrite_Retry(t *testing.T) {
	p := write(t, "a\n", 0o600)
	calls := 0
	err := GuardedRewrite(p, func(old []byte) ([]byte, error) {
		calls++
		if calls == 1 {
			appendTo(t, p, "side\n")
		}
		return append(bytes.ToUpper(old), []byte("done\n")...), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls=%d", calls)
	}
	if got := read(t, p); got != "A\nSIDE\ndone\n" {
		t.Fatalf("got %q", got)
	}
	if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
}

func TestGuardedRewrite_GivesUp(t *testing.T) {
	p := write(t, "a\n", 0o644)
	calls := 0
	err := GuardedRewrite(p, func(old []byte) ([]byte, error) {
		calls++
		appendTo(t, p, "x\n")
		return []byte("CLOBBER"), nil
	})
	if !errors.Is(err, ErrConcurrentWrite) {
		t.Fatalf("err=%v", err)
	}
	if calls != 5 {
		t.Fatalf("calls=%d", calls)
	}
	if got := read(t, p); got != "a\nx\nx\nx\nx\nx\n" {
		t.Fatalf("got %q", got)
	}
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("leftover temp files: %v", ents)
	}
}

const histLines = `{"display":"one","pastedContents":{},"timestamp":1,"project":"/p/acme","sessionId":"A"}` + "\n" +
	`{"display":"two","pastedContents":{},"timestamp":2,"project":"/p/acme/admin","sessionId":"B"}` + "\n" +
	`not json at all` + "\n" +
	`{"display":"<x>","pastedContents":{},"timestamp":3,"project":"/p/acmeX","sessionId":"A"}` + "\n" +
	`{"display":"four","pastedContents":{},"timestamp":4,"project":"/p/acme/admin","sessionId":"A"}` + "\n"

func TestRemoveHistorySessions(t *testing.T) {
	p := write(t, histLines, 0o644)
	lines := bytes.SplitAfter([]byte(histLines), []byte("\n"))
	removed, err := RemoveHistorySessions(p, map[string]bool{"A": true})
	if err != nil {
		t.Fatal(err)
	}
	wantRemoved := string(lines[0]) + string(lines[3]) + string(lines[4])
	if string(removed) != wantRemoved {
		t.Fatalf("removed %q", removed)
	}
	if got, want := read(t, p), string(lines[1])+string(lines[2]); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestRewriteHistoryProject(t *testing.T) {
	p := write(t, histLines, 0o644)
	if err := RewriteHistoryProject(p, map[string]bool{"A": true}, "/p/acme", "/q/acme"); err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter([]byte(histLines), []byte("\n"))
	want := `{"display":"one","pastedContents":{},"timestamp":1,"project":"/q/acme","sessionId":"A"}` + "\n" +
		string(lines[1]) + string(lines[2]) + string(lines[3]) +
		`{"display":"four","pastedContents":{},"timestamp":4,"project":"/q/acme/admin","sessionId":"A"}` + "\n"
	if got := read(t, p); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

const globalJSON = "{\n  \"numStartups\": 3,\n  \"projects\": {\n    \"/p/acme\": {\n      \"x\": 1\n    },\n    \"/p/acme/admin\": {},\n    \"/p/acmeX\": {}\n  },\n  \"zzz\": true\n}\n"

func TestRenameProjectKeys(t *testing.T) {
	p := write(t, globalJSON, 0o600)
	renamed, err := RenameProjectKeys(p, "/p/acme", "/q/acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(renamed) != 2 || renamed[0] != "/q/acme" || renamed[1] != "/q/acme/admin" {
		t.Fatalf("renamed %v", renamed)
	}
	want := "{\n  \"numStartups\": 3,\n  \"projects\": {\n    \"/q/acme\": {\n      \"x\": 1\n    },\n    \"/q/acme/admin\": {},\n    \"/p/acmeX\": {}\n  },\n  \"zzz\": true\n}\n"
	if got := read(t, p); got != want {
		t.Fatalf("got %q", got)
	}
	if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	ok, err := VerifyProjectKeys(p, []string{"/q/acme", "/q/acme/admin"})
	if err != nil || !ok {
		t.Fatalf("verify %v %v", ok, err)
	}
	ok, _ = VerifyProjectKeys(p, []string{"/p/acme"})
	if ok {
		t.Fatal("old key should be gone")
	}
}

func TestRenameProjectKeys_Conflict(t *testing.T) {
	src := "{\n  \"projects\": {\n    \"/p/acme\": {},\n    \"/q/acme\": {}\n  }\n}\n"
	p := write(t, src, 0o600)
	_, err := RenameProjectKeys(p, "/p/acme", "/q/acme")
	if !errors.Is(err, ErrKeyExists) {
		t.Fatalf("err=%v", err)
	}
	if read(t, p) != src {
		t.Fatal("file changed")
	}
}

func TestRenameProjectKeys_Symlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "link.json")
	if err := os.WriteFile(target, []byte(globalJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := RenameProjectKeys(link, "/p/acme", "/q/acme"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Lstat(link)
	if err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link replaced: %v %v", st, err)
	}
	if got := read(t, target); !bytes.Contains([]byte(got), []byte(`"/q/acme"`)) {
		t.Fatalf("target not updated: %q", got)
	}
}

func TestRewriteHistoryProjectWindows(t *testing.T) {
	src := `{"project":"C:\\Users\\a\\old","sessionId":"A"}` + "\n" +
		`{"project":"C:/Users/a/old/sub","sessionId":"A"}` + "\n" +
		`{"project":"C:\\Users\\a\\oldX","sessionId":"A"}` + "\n"
	p := write(t, src, 0o644)
	if err := RewriteHistoryProject(p, map[string]bool{"A": true}, `C:\Users\a\old`, `D:\work\new`); err != nil {
		t.Fatal(err)
	}
	want := `{"project":"D:\\work\\new","sessionId":"A"}` + "\n" +
		`{"project":"D:/work/new/sub","sessionId":"A"}` + "\n" +
		`{"project":"C:\\Users\\a\\oldX","sessionId":"A"}` + "\n"
	if got := read(t, p); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestRenameProjectKeysWindows(t *testing.T) {
	src := "{\n  \"projects\": {\n    \"C:/Users/a/old\": {},\n    \"C:/Users/a/old/sub\": {},\n    \"C:\\\\Users\\\\a\\\\old\\\\bs\": {}\n  }\n}\n"
	p := write(t, src, 0o600)
	renamed, err := RenameProjectKeys(p, `C:\Users\a\old`, `D:\work\new`)
	if err != nil {
		t.Fatal(err)
	}
	if len(renamed) != 3 || renamed[0] != "D:/work/new" || renamed[1] != "D:/work/new/sub" || renamed[2] != `D:\work\new\bs` {
		t.Fatalf("renamed %q", renamed)
	}
	want := "{\n  \"projects\": {\n    \"D:/work/new\": {},\n    \"D:/work/new/sub\": {},\n    \"D:\\\\work\\\\new\\\\bs\": {}\n  }\n}\n"
	if got := read(t, p); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestRenameProjectKeysWindowsConflict(t *testing.T) {
	for _, existing := range []string{`d:/WORK/new`, `D:\\work\\new`} {
		src := "{\n  \"projects\": {\n    \"C:/Users/a/old\": {},\n    \"" + existing + "\": {}\n  }\n}\n"
		p := write(t, src, 0o600)
		if _, err := RenameProjectKeys(p, `C:\Users\a\old`, `D:\work\new`); !errors.Is(err, ErrKeyExists) {
			t.Errorf("%s: err=%v, want ErrKeyExists", existing, err)
		}
		if read(t, p) != src {
			t.Errorf("%s: file changed", existing)
		}
	}
}

func TestGuardedRewrite_RenameRetried(t *testing.T) {
	p := write(t, "a", 0o644)
	fails := 2
	orig := rename
	t.Cleanup(func() { rename = orig })
	rename = func(from, to string) error {
		if fails > 0 {
			fails--
			return errors.New("sharing violation")
		}
		return orig(from, to)
	}
	if err := GuardedRewrite(p, func(old []byte) ([]byte, error) { return []byte("b"), nil }); err != nil {
		t.Fatalf("transient rename failure not retried: %v", err)
	}
	if read(t, p) != "b" {
		t.Fatal("not written")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".csm-*.tmp"))
	if len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestGuardedRewrite_RenameGivesUp(t *testing.T) {
	p := write(t, "a", 0o644)
	orig := rename
	t.Cleanup(func() { rename = orig })
	boom := errors.New("sharing violation")
	rename = func(string, string) error { return boom }
	if err := GuardedRewrite(p, func(old []byte) ([]byte, error) { return []byte("b"), nil }); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if read(t, p) != "a" {
		t.Fatal("file changed")
	}
}

func TestRewriteHistoryProjectExact(t *testing.T) {
	p := write(t, histLines, 0o644)
	if err := RewriteHistoryProjectExact(p, map[string]bool{"A": true}, "/p/acme", "/q/x"); err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter([]byte(histLines), []byte("\n"))
	want := `{"display":"one","pastedContents":{},"timestamp":1,"project":"/q/x","sessionId":"A"}` + "\n" +
		string(lines[1]) + string(lines[2]) + string(lines[3]) + string(lines[4])
	if got := read(t, p); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}
