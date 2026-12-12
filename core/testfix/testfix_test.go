package testfix

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/paths"
)

func readSession(t *testing.T, f *Fix, root, id string) string {
	t.Helper()
	var found string
	err := filepath.Walk(f.Config().ProjectsDir(), func(p string, i os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(p, id+".jsonl") {
			found = p
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found == "" {
		t.Fatal("session file missing")
	}
	b, err := os.ReadFile(found)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func exists(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Stat(p); err != nil {
		t.Error(err)
	}
}

func TestAddSession(t *testing.T) {
	f := New(t)
	root := f.ProjectRoot("app")
	start := time.Date(2026, 1, 2, 3, 4, 5, 6e6, time.UTC)
	end := start.Add(time.Hour)
	extra := `{"type":"x","custom":true}`
	id := f.AddSession(root, SessionOpts{
		Title: "x", AITitle: "y", WithSubagent: true, WithFileHistory: true, WithMemory: true,
		Models: []string{"m-one", "m-two"}, Cwds: []string{root, root + "/sub"},
		Start: start, End: end, ExtraLines: []string{extra},
	})
	f.AddRunning(123, id, root)
	f.WriteHistory(`{"display":"a"}`)
	f.WriteGlobalJSON(`{}`)
	s := readSession(t, f, root, id)
	for _, w := range []string{
		`"custom-title"`, `"ai-title"`, `"sessionId":"` + id + `"`,
		`"cwd":` + quoted(root), `"cwd":` + quoted(root+"/sub"),
		`"model":"m-one"`, `"model":"m-two"`,
		`"timestamp":"2026-01-02T03:04:05.006Z"`, `"timestamp":"2026-01-02T04:04:05.006Z"`,
	} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %s in %s", w, s)
		}
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if lines[len(lines)-1] != extra {
		t.Errorf("ExtraLines not appended verbatim: %q", lines[len(lines)-1])
	}
	cfg := f.Config()
	enc, err := paths.EncodeProjectDir(root)
	if err != nil {
		t.Fatal(err)
	}
	exists(t, filepath.Join(cfg.ProjectsDir(), enc, id, "subagents", "agent-a1.jsonl"))
	exists(t, filepath.Join(cfg.ProjectsDir(), enc, "memory", "MEMORY.md"))
	exists(t, filepath.Join(cfg.FileHistoryDir(), id))
	exists(t, filepath.Join(cfg.SessionsDir(), "123.json"))
	exists(t, cfg.HistoryFile())
	exists(t, cfg.GlobalJSON)
}

func TestAddSessionMinimal(t *testing.T) {
	f := New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, SessionOpts{NoCwd: true})
	s := readSession(t, f, root, id)
	if strings.Contains(s, `"cwd"`) {
		t.Errorf("NoCwd must omit cwd: %s", s)
	}
	if strings.Contains(s, "custom-title") || strings.Contains(s, "ai-title") {
		t.Errorf("unexpected titles: %s", s)
	}
	if _, err := os.Stat(f.Config().FileHistoryDir()); err == nil {
		t.Error("file-history must not exist without WithFileHistory")
	}
}
