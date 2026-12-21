// Package session lists Claude Code sessions with their metadata.
package session

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/transcript"
)

// Session is one Claude Code session transcript plus derived data.
type Session struct {
	ID          string          `json:"id"`
	ProjectDir  string          `json:"projectDir"` // projects/<enc>
	File        string          `json:"file"`
	Root        string          `json:"root"` // "" if unknown
	Meta        transcript.Meta `json:"meta"`
	Name        string          `json:"name"` // custom title, then AI title, else ""
	HasGit      bool            `json:"hasGit"`
	RootMissing bool            `json:"rootMissing"`
	Running     bool            `json:"running"`
	PID         int             `json:"pid"`
	Size        int64           `json:"size"`      // transcript plus all existing tail paths
	TailPaths   []string        `json:"tailPaths"` // existing: <uuid>/, file-history/<uuid>, session-env/<uuid>, debug/<uuid>.txt
}

// Key identifies a session uniquely: the Claude project folder name plus the
// session id. The id alone is not unique when the same transcript sits in two
// project folders (a copy, or a move that the still-running session undid).
func (s Session) Key() string { return filepath.Base(s.ProjectDir) + "/" + s.ID }

// Find returns the session named by ref: a Key, or a bare id held by exactly
// one session.
func Find(ss []Session, ref string) (Session, error) {
	var found []Session
	for _, x := range ss {
		if x.Key() == ref || (!strings.Contains(ref, "/") && x.ID == ref) {
			found = append(found, x)
		}
	}
	switch len(found) {
	case 0:
		return Session{}, fmt.Errorf("session %s not found", ref)
	case 1:
		return found[0], nil
	}
	return Session{}, ambiguousCopies(ref, found)
}

func ambiguousCopies(ref string, found []Session) error {
	where := make([]string, len(found))
	for i, f := range found {
		where[i] = f.Root
		if where[i] == "" {
			where[i] = f.ProjectDir
		}
	}
	sort.Strings(where)
	return fmt.Errorf("session %s is in several projects (%s): name the project folder too, as <folder>/%s",
		ref, strings.Join(where, ", "), ref)
}

type candidate struct {
	dir, file string
	info      os.FileInfo
}

// Scan lists all sessions under cfg.ProjectsDir(), newest first.
// cacheDir may be empty to disable the metadata cache.
func Scan(cfg paths.Config, cacheDir string) ([]Session, error) {
	entries, err := os.ReadDir(cfg.ProjectsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var cands []candidate
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(cfg.ProjectsDir(), e.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, fe := range files {
			if fe.IsDir() || !strings.HasSuffix(fe.Name(), ".jsonl") || fe.Name() == ".jsonl" {
				continue
			}
			info, err := fe.Info()
			if err != nil {
				continue
			}
			cands = append(cands, candidate{dir, filepath.Join(dir, fe.Name()), info})
		}
	}

	cache := loadCache(cacheDir)
	procs, _ := RunningProcesses(cfg)

	out := make([]Session, len(cands))
	fresh := make([]cacheEntry, len(cands))
	hit := make([]bool, len(cands))
	failed := make([]bool, len(cands)) // ReadMeta failed: never cached
	work := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				c := cands[i]
				ent, ok := cache[c.file]
				if ok && ent.Size == c.info.Size() && ent.MTime == c.info.ModTime().UnixNano() {
					hit[i] = true
				} else {
					m, err := transcript.ReadMeta(c.file)
					if err != nil {
						m = transcript.Meta{}
						failed[i] = true
					}
					ent = cacheEntry{Size: c.info.Size(), MTime: c.info.ModTime().UnixNano(), Meta: m}
				}
				fresh[i] = ent
				out[i] = build(cfg, c, ent.Meta)
			}
		}()
	}
	for i := range cands {
		work <- i
	}
	close(work)
	wg.Wait()

	changed := len(cache) != len(cands)
	next := make(map[string]cacheEntry, len(cands))
	for i, c := range cands {
		if !hit[i] {
			changed = true
		}
		if !failed[i] {
			next[c.file] = fresh[i]
		}
	}
	MarkRunning(out, procs)
	if changed {
		saveCache(cacheDir, next)
	}
	SortBy(out, ColModified, true)
	return out, nil
}

// MarkRunning flags the sessions of live processes. When one id sits in
// several project folders, only the copy whose folder matches the process's
// working directory is flagged; if none matches, every copy is, to stay safe.
func MarkRunning(out []Session, procs []Proc) {
	for _, p := range procs {
		var copies []int
		match := -1
		for i := range out {
			if out[i].ID != p.SessionID {
				continue
			}
			copies = append(copies, i)
			if p.Cwd != "" {
				if enc, err := paths.EncodeProjectDir(p.Cwd); err == nil && enc == filepath.Base(out[i].ProjectDir) {
					match = i
				}
			}
		}
		if match >= 0 && len(copies) > 1 {
			copies = []int{match}
		}
		for _, i := range copies {
			out[i].Running, out[i].PID = true, p.PID
		}
	}
}

func build(cfg paths.Config, c candidate, m transcript.Meta) Session {
	id := strings.TrimSuffix(filepath.Base(c.file), ".jsonl")
	if m.Modified.IsZero() {
		m.Modified = c.info.ModTime()
	}
	s := Session{ID: id, ProjectDir: c.dir, File: c.file, Meta: m, Size: c.info.Size()}
	s.Name = m.CustomTitle
	if s.Name == "" {
		s.Name = m.AITitle
	}
	s.Root = pickRoot(m.Cwds, filepath.Base(c.dir))
	if s.Root != "" {
		if _, err := os.Stat(s.Root); err != nil {
			s.RootMissing = os.IsNotExist(err)
		} else if _, err := os.Stat(filepath.Join(s.Root, ".git")); err == nil {
			s.HasGit = true
		}
	}
	for _, p := range []string{
		filepath.Join(c.dir, id),
		filepath.Join(cfg.FileHistoryDir(), id),
		filepath.Join(cfg.SessionEnvDir(), id),
		filepath.Join(cfg.ConfigDir, "debug", id+".txt"),
	} {
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		s.TailPaths = append(s.TailPaths, p)
		s.Size += treeSize(p)
	}
	return s
}

func pickRoot(cwds []string, enc string) string {
	if len(cwds) == 0 {
		return ""
	}
	for _, c := range cwds {
		if e, err := paths.EncodeProjectDir(c); err == nil && e == enc {
			return c
		}
	}
	return cwds[0]
}

func treeSize(p string) int64 {
	var n int64
	filepath.WalkDir(p, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if i, err := d.Info(); err == nil {
			n += i.Size()
		}
		return nil
	})
	return n
}

// FindByPrefix returns the single session named by ref: an id prefix, or
// <folder>/<id prefix> where folder is the project folder (as a path) or the
// Claude project folder name; the folder form picks one copy of a session id
// that sits in several projects.
func FindByPrefix(s []Session, ref string) (Session, error) {
	folder, prefix := "", ref
	if i := strings.LastIndexAny(ref, `/\`); i >= 0 {
		folder, prefix = ref[:i], ref[i+1:]
	}
	var found []Session
	for _, x := range s {
		if prefix != "" && strings.HasPrefix(x.ID, prefix) && inFolder(x, folder) {
			found = append(found, x)
		}
	}
	switch len(found) {
	case 0:
		return Session{}, fmt.Errorf("session %q not found", ref)
	case 1:
		return found[0], nil
	}
	ids := make([]string, 0, len(found))
	seen := map[string]bool{}
	for _, f := range found {
		if !seen[f.ID] {
			seen[f.ID] = true
			ids = append(ids, f.ID)
		}
	}
	if len(ids) == 1 {
		return Session{}, ambiguousCopies(ref, found)
	}
	sort.Strings(ids)
	return Session{}, fmt.Errorf("prefix %q is ambiguous: %s", ref, strings.Join(ids, ", "))
}

func inFolder(s Session, folder string) bool {
	if folder == "" {
		return true
	}
	if folder == filepath.Base(s.ProjectDir) {
		return true
	}
	abs, err := filepath.Abs(folder)
	return err == nil && s.Root != "" && paths.SamePathKey(abs) == paths.SamePathKey(s.Root)
}
