// Package testfix builds realistic fake Claude Code data in a temp dir.
package testfix

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexleyn/csm/core/paths"
)

// Fix is a fake CONFIG_DIR plus a scratch area for project roots.
type Fix struct {
	t        testing.TB
	cfg      paths.Config
	projects string
	n        int
}

// SessionOpts describes a session to create.
type SessionOpts struct {
	Title, AITitle  string
	Models          []string
	Cwds            []string
	Start, End      time.Time
	WithSubagent    bool
	WithFileHistory bool
	WithMemory      bool
	NoCwd           bool
	ExtraLines      []string
	// ID reuses an existing session id, as when the same session ends up in
	// two Claude project folders. Empty means a fresh id.
	ID string
}

const version = "2.1.346"

// New creates an isolated fake CONFIG_DIR under t.TempDir().
func New(t testing.TB) *Fix {
	t.Helper()
	base := t.TempDir()
	f := &Fix{t: t, projects: filepath.Join(base, "work")}
	f.cfg = paths.Config{
		ConfigDir:  filepath.Join(base, "claude"),
		GlobalJSON: filepath.Join(base, "claude", ".claude.json"),
	}
	f.mkdir(f.cfg.ConfigDir)
	f.mkdir(f.projects)
	return f
}

func (f *Fix) Config() paths.Config { return f.cfg }

func (f *Fix) mkdir(p string) {
	f.t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *Fix) write(p, s string) {
	f.t.Helper()
	f.mkdir(filepath.Dir(p))
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// ProjectRoot creates a real project directory and returns its absolute path.
func (f *Fix) ProjectRoot(name string) string {
	f.t.Helper()
	p := filepath.Join(f.projects, name)
	f.mkdir(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

func uuid(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func js(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// AddSession writes a session transcript (and optional side dirs) for the
// project root and returns the new session id.
func (f *Fix) AddSession(root string, o SessionOpts) string {
	f.t.Helper()
	f.n++
	id := uuid(f.n)
	if o.ID != "" {
		id = o.ID
	}
	enc, err := paths.EncodeProjectDir(root)
	if err != nil {
		f.t.Fatal(err)
	}
	projDir := filepath.Join(f.cfg.ProjectsDir(), enc)
	start, end := o.Start, o.End
	if start.IsZero() {
		start = time.Date(2026, 12, 12, 21, 33, 1, 123e6, time.UTC)
	}
	if end.IsZero() {
		end = start.Add(time.Minute)
	}
	cwds := o.Cwds
	if len(cwds) == 0 {
		cwds = []string{root}
	}
	models := o.Models
	if len(models) == 0 {
		models = []string{"claude-opus-5"}
	}

	var lines []string
	if o.Title != "" {
		lines = append(lines, js(map[string]any{"type": "custom-title", "customTitle": o.Title, "sessionId": id}))
	}
	if o.AITitle != "" {
		lines = append(lines, js(map[string]any{"type": "ai-title", "aiTitle": o.AITitle, "sessionId": id}))
	}
	n := len(cwds)
	if len(models) > n {
		n = len(models)
	}
	total := 2 * n
	parent := any(nil)
	for i := 0; i < total; i++ {
		at := start
		if total > 1 {
			at = start.Add(end.Sub(start) * time.Duration(i) / time.Duration(total-1))
		}
		uid := fmt.Sprintf("%s-%04d", id[:23], i+1)
		m := map[string]any{
			"parentUuid": parent, "isSidechain": false,
			"uuid": uid, "timestamp": ts(at),
			"sessionId": id, "version": version, "gitBranch": "main",
		}
		if !o.NoCwd {
			m["cwd"] = cwds[(i/2)%len(cwds)]
		}
		if i%2 == 0 {
			m["type"] = "user"
			m["message"] = map[string]any{"role": "user", "content": "hi"}
		} else {
			m["type"] = "assistant"
			m["message"] = map[string]any{
				"role": "assistant", "model": models[(i/2)%len(models)],
				"content": []any{map[string]any{"type": "text", "text": "hello"}},
			}
		}
		parent = uid
		lines = append(lines, js(m))
	}
	lines = append(lines, o.ExtraLines...)
	f.write(filepath.Join(projDir, id+".jsonl"), strings.Join(lines, "\n")+"\n")

	if o.WithSubagent {
		sub := map[string]any{
			"type": "user", "isSidechain": true, "uuid": uuid(f.n + 5000),
			"timestamp": ts(start), "sessionId": id, "version": version,
			"cwd": cwds[0], "message": map[string]any{"role": "user", "content": "sub"},
		}
		f.write(filepath.Join(projDir, id, "subagents", "agent-a1.jsonl"), js(sub)+"\n")
	}
	if o.WithFileHistory {
		f.write(filepath.Join(f.cfg.FileHistoryDir(), id, "abc@v1"), "old content")
	}
	if o.WithMemory {
		f.write(filepath.Join(projDir, "memory", "MEMORY.md"), "# memory\n")
	}
	return id
}

// AddRunning registers a running session in sessions/<pid>.json.
func (f *Fix) AddRunning(pid int, id, cwd string) {
	f.t.Helper()
	s := js(map[string]any{"pid": pid, "sessionId": id, "cwd": cwd, "startedAt": 1797026102179})
	f.write(filepath.Join(f.cfg.SessionsDir(), fmt.Sprintf("%d.json", pid)), s)
}

// WriteHistory writes raw lines to history.jsonl.
func (f *Fix) WriteHistory(lines ...string) {
	f.t.Helper()
	f.write(f.cfg.HistoryFile(), strings.Join(lines, "\n")+"\n")
}

// WriteGlobalJSON writes the global .claude.json.
func (f *Fix) WriteGlobalJSON(s string) {
	f.t.Helper()
	f.write(f.cfg.GlobalJSON, s)
}
