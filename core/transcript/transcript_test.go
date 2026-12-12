package transcript

import (
	"bytes"
	"os"
	"path/filepath"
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
	if st.Mode().Perm() != 0o600 {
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
