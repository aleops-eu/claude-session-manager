package transcript

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/testfix"
)

func sessionPath(f *testfix.Fix, root, id string) string {
	enc, _ := paths.EncodeProjectDir(root)
	return filepath.Join(f.Config().ProjectsDir(), enc, id+".jsonl")
}

func TestReadMeta_Basic(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	start := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	id := f.AddSession(root, testfix.SessionOpts{
		Title: "translador", AITitle: "x",
		Models: []string{"claude-opus-5", "<synthetic>", "claude-opus-5-5"},
		Cwds:   []string{"/a", "/b", "/c"}, Start: start, End: end,
	})
	m, err := ReadMeta(sessionPath(f, root, id))
	if err != nil {
		t.Fatal(err)
	}
	if m.CustomTitle != "translador" || m.AITitle != "x" || m.SessionID != id {
		t.Fatalf("%+v", m)
	}
	if strings.Join(m.Models, ",") != "claude-opus-5,claude-opus-5-5" || m.LastModel != "claude-opus-5-5" {
		t.Fatalf("models %+v", m.Models)
	}
	if strings.Join(m.Cwds, ",") != "/a,/b,/c" {
		t.Fatalf("cwds %v", m.Cwds)
	}
	if !m.Created.Equal(start) || !m.Modified.Equal(end) {
		t.Fatalf("times %v %v", m.Created, m.Modified)
	}
	if m.Messages != 6 || m.FirstPrompt != "hi" || m.GitBranch != "main" || m.Version == "" || !m.Recognized {
		t.Fatalf("%+v", m)
	}
}

func writeLines(t *testing.T, s string) string {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadMeta_LastTitleWins(t *testing.T) {
	p := writeLines(t, `{"type":"custom-title","customTitle":"one","sessionId":"s"}
{"type":"custom-title","customTitle":"two","sessionId":"s"}
`)
	m, err := ReadMeta(p)
	if err != nil || m.CustomTitle != "two" {
		t.Fatalf("%v %+v", err, m)
	}
}

func TestReadMeta_TruncatedLastLine(t *testing.T) {
	p := writeLines(t, `{"type":"user","sessionId":"s","message":{"role":"user","content":"hello"}}
{"type":"user","cw`)
	m, err := ReadMeta(p)
	if err != nil || m.Messages != 1 {
		t.Fatalf("%v %+v", err, m)
	}
}

func TestReadMeta_LongLine(t *testing.T) {
	big := strings.Repeat("x", 5<<20)
	p := writeLines(t, `{"type":"user","sessionId":"s","message":{"role":"user","content":"`+big+`"}}`+"\n")
	m, err := ReadMeta(p)
	if err != nil || m.Messages != 1 || len([]rune(m.FirstPrompt)) != 120 {
		t.Fatalf("%v %d %d", err, m.Messages, len(m.FirstPrompt))
	}
}

func TestReadMeta_MetaAndUnrecognized(t *testing.T) {
	p := writeLines(t, `{"type":"user","isMeta":true,"message":{"role":"user","content":"meta"}}
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"real"}]}}
`)
	m, _ := ReadMeta(p)
	if m.Messages != 1 || m.FirstPrompt != "real" || m.Recognized {
		t.Fatalf("%+v", m)
	}
}

const rewriteSrc = `{"type":"user","cwd":"/p/acme","z":1,"a":"<b>&"}
{"type":"user","cwd":"/p/acme/admin","sessionId":"s"}
{"type":"user","cwd":"/p/acmeX","k":1 }
{"type":"user","cw
{"type":"summary","note":"nocwd"}
`

func TestRewriteCwdPrefix_ByteExact(t *testing.T) {
	p := writeLines(t, rewriteSrc)
	os.Chmod(p, 0o600)
	n, err := RewriteCwdPrefix(p, "/p/acme", "/q/acme")
	if err != nil || n != 2 {
		t.Fatalf("%v %d", err, n)
	}
	got, _ := os.ReadFile(p)
	want := `{"type":"user","cwd":"/q/acme","z":1,"a":"<b>&"}` + "\n" +
		`{"type":"user","cwd":"/q/acme/admin","sessionId":"s"}` + "\n" +
		`{"type":"user","cwd":"/p/acmeX","k":1 }` + "\n" +
		`{"type":"user","cw` + "\n" +
		`{"type":"summary","note":"nocwd"}` + "\n"
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	st, _ := os.Stat(p)
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
}

func TestRewriteCwdPrefix_NoChangeNoWrite(t *testing.T) {
	p := writeLines(t, rewriteSrc)
	before, _ := os.Stat(p)
	n, err := RewriteCwdPrefix(p, "/nope", "/q")
	if err != nil || n != 0 {
		t.Fatal(err, n)
	}
	after, _ := os.Stat(p)
	if !os.SameFile(before, after) {
		t.Fatal("file replaced")
	}
}

func TestRewriteCwdPrefix_NoTrailingNewline(t *testing.T) {
	p := writeLines(t, `{"cwd":"/p/acme"}`)
	n, _ := RewriteCwdPrefix(p, "/p/acme", "/q")
	got, _ := os.ReadFile(p)
	if n != 1 || string(got) != `{"cwd":"/q"}` {
		t.Fatalf("%d %q", n, got)
	}
}

func TestAppendCustomTitle(t *testing.T) {
	f := testfix.New(t)
	root := f.ProjectRoot("acme")
	id := f.AddSession(root, testfix.SessionOpts{Title: "old"})
	p := sessionPath(f, root, id)
	orig, _ := os.ReadFile(p)
	if err := AppendCustomTitle(p, id, "новое"); err != nil {
		t.Fatal(err)
	}
	now, _ := os.ReadFile(p)
	if !bytes.HasPrefix(now, orig) {
		t.Fatal("original not a prefix")
	}
	m, _ := ReadMeta(p)
	if m.CustomTitle != "новое" {
		t.Fatalf("%q", m.CustomTitle)
	}
}

func TestReadMeta_FirstPromptSkipsWrappers(t *testing.T) {
	p := writeLines(t, `{"type":"user","sessionId":"s","message":{"role":"user","content":[{"type":"tool_result","content":"x"}]}}
{"type":"user","message":{"role":"user","content":"<command-name>/clear</command-name>"}}
{"type":"user","message":{"role":"user","content":"<local-command-stdout>ok</local-command-stdout>"}}
{"type":"user","message":{"role":"user","content":"<system-reminder>r</system-reminder>"}}
{"type":"user","message":{"role":"user","content":"<user-prompt-submit-hook>h"}}
{"type":"user","message":{"role":"user","content":"Caveat: foo"}}
{"type":"user","message":{"role":"user","content":"   "}}
{"type":"user","isSidechain":true,"message":{"role":"user","content":"sub prompt"}}
{"type":"user","message":{"role":"user","content":"  the real prompt "}}
`)
	m, _ := ReadMeta(p)
	if m.FirstPrompt != "the real prompt" {
		t.Fatalf("%q", m.FirstPrompt)
	}
	if m.Messages != 8 { // sidechain excluded
		t.Fatalf("messages %d", m.Messages)
	}
}

func TestRewriteCwdPrefix_LongLine(t *testing.T) {
	long := `{"type":"user","pad":"` + strings.Repeat("y", 100<<10) + `"}`
	longCwd := `{"cwd":"/p/acme/x","pad":"` + strings.Repeat("z", 100<<10) + `"}`
	p := writeLines(t, long+"\n"+longCwd+"\n")
	n, err := RewriteCwdPrefix(p, "/p/acme", "/q")
	got, _ := os.ReadFile(p)
	want := long + "\n" + strings.Replace(longCwd, "/p/acme/x", "/q/x", 1) + "\n"
	if err != nil || n != 1 || string(got) != want {
		t.Fatal(err, n, len(got), len(want))
	}
}

func TestRewriteCwdPrefix_BrokenLastLineNoNewline(t *testing.T) {
	src := `{"cwd":"/p/acme"}` + "\n" + `{"type":"user","cw`
	p := writeLines(t, src)
	n, _ := RewriteCwdPrefix(p, "/p/acme", "/q")
	got, _ := os.ReadFile(p)
	if n != 1 || string(got) != `{"cwd":"/q"}`+"\n"+`{"type":"user","cw` {
		t.Fatalf("%d %q", n, got)
	}
}

func TestRewriteCwdPrefix_RootNewRoot(t *testing.T) {
	p := writeLines(t, `{"cwd":"/p/acme"}`+"\n"+`{"cwd":"/p/acme/a"}`+"\n")
	n, _ := RewriteCwdPrefix(p, "/p/acme", "/")
	got, _ := os.ReadFile(p)
	if n != 2 || string(got) != `{"cwd":"/"}`+"\n"+`{"cwd":"/a"}`+"\n" {
		t.Fatalf("%d %q", n, got)
	}
}

func TestAppendCustomTitle_NoTrailingNewline(t *testing.T) {
	p := writeLines(t, `{"type":"user","sessionId":"s"}`)
	if err := AppendCustomTitle(p, "s", "t<&>"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	want := `{"type":"user","sessionId":"s"}` + "\n" + `{"type":"custom-title","customTitle":"t<&>","sessionId":"s"}` + "\n"
	if string(got) != want {
		t.Fatalf("%q", got)
	}
}

func TestRewriteCwdPrefix_Windows(t *testing.T) {
	src := `{"cwd":"C:\\Users\\a\\old"}` + "\n" +
		`{"cwd":"C:/Users/a/old/sub"}` + "\n" +
		`{"cwd":"C:\\Users\\a\\oldX"}` + "\n"
	p := writeLines(t, src)
	n, err := RewriteCwdPrefix(p, `C:\Users\a\old`, `D:\work\new`)
	if err != nil || n != 2 {
		t.Fatalf("%v %d", err, n)
	}
	want := `{"cwd":"D:\\work\\new"}` + "\n" +
		`{"cwd":"D:/work/new/sub"}` + "\n" +
		`{"cwd":"C:\\Users\\a\\oldX"}` + "\n"
	got, _ := os.ReadFile(p)
	if string(got) != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestReadMeta_RemoteControl(t *testing.T) {
	p := writeLines(t, `{"type":"user","sessionId":"s","message":{"role":"user","content":"hi"}}
{"type":"bridge-session","sessionId":"s","bridgeSessionId":"cse_016bQeAbc","lastSequenceNum":0}
{"type":"system","subtype":"bridge_status","sessionId":"s","url":"https://claude.ai/code/session_016bQeAbc","content":"/remote-control is active"}
{"type":"bridge-session","sessionId":"s","bridgeSessionId":"cse_016bQeAbc","lastSequenceNum":12}
`)
	m, err := ReadMeta(p)
	if err != nil {
		t.Fatal(err)
	}
	if m.RemoteSession != "cse_016bQeAbc" || m.RemoteURL != "https://claude.ai/code/session_016bQeAbc" {
		t.Errorf("remote = %q %q", m.RemoteSession, m.RemoteURL)
	}

	p = writeLines(t, `{"type":"bridge-session","sessionId":"s","bridgeSessionId":"cse_X9"}
`)
	if m, _ := ReadMeta(p); m.RemoteURL != "https://claude.ai/code/session_X9" {
		t.Errorf("derived url = %q", m.RemoteURL)
	}
	p = writeLines(t, `{"type":"bridge-session","sessionId":"s","bridgeSessionId":"cse_../evil"}
{"type":"system","subtype":"bridge_status","sessionId":"s","url":"https://evil.example/x"}
`)
	if m, _ := ReadMeta(p); m.RemoteURL != "" || m.RemoteSession == "" {
		t.Errorf("untrusted url accepted: %q %q", m.RemoteSession, m.RemoteURL)
	}
	p = writeLines(t, `{"type":"user","sessionId":"s","message":{"role":"user","content":"hi"}}
`)
	if m, _ := ReadMeta(p); m.RemoteSession != "" || m.RemoteURL != "" {
		t.Errorf("no remote control expected: %+v", m)
	}
}

func TestRewriteCwdExact(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "acme")
	sub := filepath.Join(root, "sub")
	other := filepath.Join(base, "other")
	newRoot := filepath.Join(base, "dest")
	q := func(s string) string { return string(encStr(s)) }
	src := `{"type":"user","cwd":` + q(root) + `,"z":1,"a":"<b>&"}` + "\n" +
		`{"type":"user","cwd":` + q(sub) + `,"sessionId":"s"}` + "\n" +
		`{"type":"user","cwd":` + q(other) + `,"k":1 }` + "\n" +
		`{"type":"summary","note":"nocwd"}` + "\n" +
		`{"type":"user","cw` + "\n"
	p := writeLines(t, src)
	n, err := RewriteCwdExact(p, root, newRoot)
	if err != nil || n != 1 {
		t.Fatalf("%v %d", err, n)
	}
	lines := strings.SplitAfter(src, "\n")
	want := `{"type":"user","cwd":` + q(newRoot) + `,"z":1,"a":"<b>&"}` + "\n" + strings.Join(lines[1:], "")
	if got, _ := os.ReadFile(p); string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRewriteCwdExact_NoChangeNoWrite(t *testing.T) {
	p := writeLines(t, `{"cwd":"/p/acme/sub"}`+"\n")
	before, _ := os.Stat(p)
	n, err := RewriteCwdExact(p, "/p/acme", "/q")
	if err != nil || n != 0 {
		t.Fatal(err, n)
	}
	after, _ := os.Stat(p)
	if !os.SameFile(before, after) {
		t.Fatal("file replaced")
	}
}
