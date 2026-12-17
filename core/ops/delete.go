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
	ss, ids, err := checkConsent(p, c)
	if err != nil {
		return nil, err
	}
	rm, err := prepareRemoval(env, p, c, ss, ids)
	if err != nil {
		return nil, err
	}
	m, err := backup.Create(env.ToolDir, "delete", env.Cfg.ConfigDir, rm.targets)
	if err != nil {
		return nil, fmt.Errorf("backup: %w", err)
	}
	// Re-check right after the backup: the narrowest window before mutating.
	if err := recheckRunning(env, ss); err != nil {
		discardBackup(env, m)
		return nil, err
	}
	return m, rm.execute(env, m, ids)
}

// checkConsent verifies blockers and per-session consent and returns the
// affected sessions with their ids.
func checkConsent(p Plan, c Consent) ([]session.Session, map[string]bool, error) {
	if len(p.Blockers) > 0 {
		return nil, nil, blockedErr(p.Blockers)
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
		return nil, nil, &ConsentMissingError{Missing: missing}
	}
	return ss, ids, nil
}

// removeAll is replaced in tests.
var removeAll = os.RemoveAll

// discardBackup deletes a just-created backup of an aborted operation.
func discardBackup(env Env, m *backup.Manifest) {
	if m != nil && m.ID != "" {
		_ = os.RemoveAll(filepath.Join(env.ToolDir, "backups", m.ID))
	}
}

// removal is the validated set of Claude-side paths to back up and remove.
type removal struct {
	targets, projDirs []string
}

func prepareRemoval(env Env, p Plan, c Consent, ss []session.Session, ids map[string]bool) (removal, error) {
	var rm removal
	if c.IncludeMemory {
		if !p.MemoryDeletable {
			return rm, fmt.Errorf("%w: project memory is not deletable, other sessions remain", ErrBlocked)
		}
		// Re-check against the disk: sessions may have appeared since planning.
		for dir := range projectDirs(ss) {
			left, err := otherTranscripts(dir, ids)
			if err != nil {
				return rm, err
			}
			if left {
				return rm, fmt.Errorf("%w: project memory is not deletable, other sessions remain", ErrBlocked)
			}
		}
	}
	rm.targets = append([]string(nil), p.Remove...)
	if c.IncludeMemory {
		for d := range projectDirs(ss) {
			rm.projDirs = append(rm.projDirs, d)
			rm.targets = append(rm.targets, filepath.Join(d, "memory"))
		}
	}
	for _, t := range rm.targets {
		if err := assertUnderConfig(env, t); err != nil {
			return rm, err
		}
	}
	for _, d := range rm.projDirs {
		if err := assertUnderConfig(env, d); err != nil {
			return rm, err
		}
	}
	return rm, nil
}

// execute removes the targets and history lines and saves the manifest.
func (rm removal) execute(env Env, m *backup.Manifest, ids map[string]bool) error {
	for _, t := range rm.targets {
		if err := removeAll(t); err != nil {
			return fmt.Errorf("remove %s: %w", t, err)
		}
	}
	for _, d := range rm.projDirs {
		// Non-recursive: only succeeds when nothing else remains.
		_ = os.Remove(d)
	}
	removed, err := sharedfile.RemoveHistorySessions(env.Cfg.HistoryFile(), ids)
	if err != nil {
		return fmt.Errorf("history: %w", err)
	}
	m.HistoryLines = removed
	if err := m.Save(env.ToolDir); err != nil {
		return fmt.Errorf("save manifest: %w", err)
	}
	return nil
}

func assertUnderConfig(env Env, p string) error {
	if filepath.Clean(p) == filepath.Clean(env.Cfg.ConfigDir) || !paths.IsUnder(p, env.Cfg.ConfigDir) {
		return fmt.Errorf("refusing to remove %s: not inside %s", p, env.Cfg.ConfigDir)
	}
	return nil
}
