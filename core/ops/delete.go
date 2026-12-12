package ops

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/sharedfile"
)

// PlanDelete plans deleting the given sessions from Claude's storage.
func PlanDelete(env Env, ids []string) (Plan, error) {
	p := Plan{Op: "delete"}
	if len(ids) == 0 {
		return p, fmt.Errorf("no sessions selected")
	}
	seen := map[string]bool{}
	var ss []session.Session
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		s, ok := find(env, id)
		if !ok {
			return p, fmt.Errorf("session %s not found", id)
		}
		ss = append(ss, s)
		p.Affected = append(p.Affected, Affected{Session: s, Locked: true})
		p.Remove = append(p.Remove, s.File)
		p.Remove = append(p.Remove, s.TailPaths...)
	}
	if len(ss) == 1 {
		p.Target, p.Root = ss[0], ss[0].Root
	}
	p.Blockers = CommonBlockers(env, ss)
	p.MemoryDeletable = true
	for dir := range projectDirs(ss) {
		left, err := otherTranscripts(dir, seen)
		if err != nil {
			return p, err
		}
		if left {
			p.MemoryDeletable = false
		}
	}
	return p, nil
}

func projectDirs(ss []session.Session) map[string]bool {
	m := map[string]bool{}
	for _, s := range ss {
		m[s.ProjectDir] = true
	}
	return m
}

// otherTranscripts reports whether dir holds a .jsonl not being deleted.
func otherTranscripts(dir string, deleting map[string]bool) (bool, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".jsonl") {
			continue
		}
		if !deleting[strings.TrimSuffix(n, ".jsonl")] {
			return true, nil
		}
	}
	return false, nil
}

// ApplyDelete backs up and removes the planned files. On a mid-way failure it
// returns the error together with the manifest so the caller can offer restore.
func ApplyDelete(env Env, p Plan, c Consent) (*backup.Manifest, error) {
	if len(p.Blockers) > 0 {
		return nil, blockedErr(p.Blockers)
	}
	var missing []string
	ss := make([]session.Session, 0, len(p.Affected))
	ids := map[string]bool{}
	for _, a := range p.Affected {
		ss = append(ss, a.Session)
		ids[a.Session.ID] = true
		if !c.Sessions[a.Session.ID] {
			missing = append(missing, a.Session.ID)
		}
	}
	if len(missing) > 0 {
		return nil, &ConsentMissingError{Missing: missing}
	}
	if c.IncludeMemory && !p.MemoryDeletable {
		return nil, fmt.Errorf("%w: project memory is not deletable, other sessions remain", ErrBlocked)
	}
	if err := recheckRunning(env, ss); err != nil {
		return nil, err
	}

	targets := append([]string(nil), p.Remove...)
	var memDirs, projDirs []string
	if c.IncludeMemory {
		for d := range projectDirs(ss) {
			projDirs = append(projDirs, d)
			memDirs = append(memDirs, filepath.Join(d, "memory"))
		}
		targets = append(targets, memDirs...)
	}
	for _, t := range targets {
		if err := assertUnderConfig(env, t); err != nil {
			return nil, err
		}
	}
	for _, d := range projDirs {
		if err := assertUnderConfig(env, d); err != nil {
			return nil, err
		}
	}

	m, err := backup.Create(env.ToolDir, "delete", targets)
	if err != nil {
		return nil, fmt.Errorf("backup: %w", err)
	}
	for _, t := range targets {
		if err := os.RemoveAll(t); err != nil {
			return m, fmt.Errorf("remove %s: %w", t, err)
		}
	}
	for _, d := range projDirs {
		// Non-recursive: only succeeds when nothing else remains.
		_ = os.Remove(d)
	}
	removed, err := sharedfile.RemoveHistorySessions(env.Cfg.HistoryFile(), ids)
	if err != nil {
		return m, fmt.Errorf("history: %w", err)
	}
	m.HistoryLines = removed
	if err := m.Save(env.ToolDir); err != nil {
		return m, fmt.Errorf("save manifest: %w", err)
	}
	return m, nil
}

func assertUnderConfig(env Env, p string) error {
	if filepath.Clean(p) == filepath.Clean(env.Cfg.ConfigDir) || !paths.IsUnder(p, env.Cfg.ConfigDir) {
		return fmt.Errorf("refusing to remove %s: not inside %s", p, env.Cfg.ConfigDir)
	}
	return nil
}
