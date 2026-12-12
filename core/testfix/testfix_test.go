package testfix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddSession(t *testing.T) {
	f := New(t)
	root := f.ProjectRoot("app")
	id := f.AddSession(root, SessionOpts{Title: "x", AITitle: "y", WithSubagent: true, WithFileHistory: true, WithMemory: true})
	f.AddRunning(123, id, root)
	f.WriteHistory(`{"display":"a"}`)
	f.WriteGlobalJSON(`{}`)
	var found string
	filepath.Walk(f.Config().ProjectsDir(), func(p string, i os.FileInfo, _ error) error {
		if strings.HasSuffix(p, id+".jsonl") {
			found = p
		}
		return nil
	})
	if found == "" {
		t.Fatal("session file missing")
	}
	b, _ := os.ReadFile(found)
	for _, w := range []string{`"custom-title"`, `"ai-title"`, `"cwd":"` + root + `"`, `"model":"claude-opus-5"`} {
		if !strings.Contains(string(b), w) {
			t.Errorf("missing %s in %s", w, b)
		}
	}
	for _, p := range []string{f.Config().SessionsDir() + "/123.json", f.Config().HistoryFile(), f.Config().GlobalJSON} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
}
