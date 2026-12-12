package ops

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/sharedfile"
	"time"
)

func warnTrashed(root string) string {
	return "Move the folder " + root + " back out of the Trash first; otherwise the restored sessions will show 'folder missing'"
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// PlanRestore plans undoing the backup with the given id.
func PlanRestore(env Env, id string) (Plan, error) {
	m, err := backup.Load(env.ToolDir, id)
	if err != nil {
		return Plan{}, fmt.Errorf("backup %s: %w", id, err)
	}
	p := Plan{Op: "restore-" + m.Op, BackupID: id}
	block := func(reason string) { p.Blockers = append(p.Blockers, Blocker{Reason: reason}) }
	if !m.RestoredAt.IsZero() {
		block("this backup was already restored on " + m.RestoredAt.Format("2006-01-02 15:04"))
		return p, nil
	}
	switch m.Op {
	case "delete", "delete-data":
		if m.Op == "delete-data" && m.TrashedRoot != "" {
			p.Root = m.TrashedRoot
			if _, err := os.Lstat(m.TrashedRoot); err != nil {
				p.Warnings = append(p.Warnings, warnTrashed(m.TrashedRoot))
			}
		}
		for _, e := range m.Entries {
			if err := assertUnderConfig(env, e.Orig); err != nil {
				block(err.Error())
			} else if _, err := os.Lstat(e.Orig); err == nil {
				block(e.Orig + " already exists")
			}
		}
	case "move":
		mp, err := planRestoreMove(env, m)
		if err != nil {
			return p, err
		}
		mp.Op, mp.BackupID = p.Op, id
		return mp, nil
	case "rename":
		block("rename cannot be restored; rename again instead")
	default:
		block("unknown backup operation " + m.Op)
	}
	return p, nil
}

func planRestoreMove(env Env, m *backup.Manifest) (Plan, error) {
	if m.Move == nil || len(m.Move.SessionIDs) == 0 {
		return Plan{Blockers: []Blocker{{Reason: "backup has no move information"}}}, nil
	}
	sid := m.Move.SessionIDs[0]
	if _, ok := find(env, sid); !ok {
		return Plan{Blockers: []Blocker{{SessionID: sid, Reason: "session " + shortID(sid) + " no longer exists"}}}, nil
	}
	return PlanMove(env, sid, m.Move.OldRoot)
}

// ApplyRestore re-checks the plan against the current disk and restores the backup.
func ApplyRestore(env Env, p Plan) error {
	if len(p.Blockers) > 0 {
		return blockedErr(p.Blockers)
	}
	m, err := backup.Load(env.ToolDir, p.BackupID)
	if err != nil {
		return fmt.Errorf("backup %s: %w", p.BackupID, err)
	}
	if !m.RestoredAt.IsZero() {
		return fmt.Errorf("%w: backup already restored", ErrBlocked)
	}
	switch m.Op {
	case "move":
		return applyRestoreMove(env, m)
	case "delete", "delete-data":
		return applyRestoreFiles(env, m)
	}
	return fmt.Errorf("%w: backup of %q cannot be restored", ErrBlocked, m.Op)
}

func applyRestoreMove(env Env, m *backup.Manifest) error {
	mp, err := planRestoreMove(env, m)
	if err != nil {
		return err
	}
	if len(mp.Blockers) > 0 {
		return blockedErr(mp.Blockers)
	}
	c := Consent{Sessions: map[string]bool{}}
	for _, a := range mp.Affected {
		c.Sessions[a.Session.ID] = true
	}
	if _, err := ApplyMove(env, mp, c); err != nil {
		return err
	}
	return markRestored(env, m)
}

func markRestored(env Env, m *backup.Manifest) error {
	m.RestoredAt = time.Now()
	if err := m.Save(env.ToolDir); err != nil {
		return fmt.Errorf("restored, but saving the manifest failed: %w", err)
	}
	return nil
}

func applyRestoreFiles(env Env, m *backup.Manifest) error {
	for _, e := range m.Entries {
		if err := assertUnderConfig(env, e.Orig); err != nil {
			return err
		}
		if _, err := os.Lstat(e.Orig); err == nil {
			return fmt.Errorf("%w: %s already exists", ErrBlocked, e.Orig)
		}
	}
	// Running sessions whose files are being restored.
	var ss = env.Sessions[:0:0]
	ids := map[string]bool{}
	for _, e := range m.Entries {
		for _, s := range env.Sessions {
			if filepath.Base(e.Orig) == s.ID+".jsonl" || filepath.Base(e.Orig) == s.ID {
				if !ids[s.ID] {
					ids[s.ID] = true
					ss = append(ss, s)
				}
			}
		}
	}
	if err := recheckRunning(env, ss); err != nil {
		return err
	}
	dir := filepath.Join(env.ToolDir, "backups", m.ID)
	var done []string
	undo := func() {
		for i := len(done) - 1; i >= 0; i-- {
			_ = os.RemoveAll(done[i])
		}
	}
	for _, e := range m.Entries {
		if err := mkParents(env, filepath.Dir(e.Orig)); err != nil {
			undo()
			return err
		}
		if err := copyNode(filepath.Join(dir, e.Stored), e.Orig); err != nil {
			_ = os.RemoveAll(e.Orig)
			undo()
			return fmt.Errorf("restore %s: %w", e.Orig, err)
		}
		done = append(done, e.Orig)
	}
	if len(m.HistoryLines) > 0 {
		if err := appendHistory(env.Cfg.HistoryFile(), m.HistoryLines); err != nil {
			undo()
			return fmt.Errorf("history: %w", err)
		}
	}
	return markRestored(env, m)
}

// mkParents creates missing directories up to dir with mode 0700.
func mkParents(env Env, dir string) error {
	if !paths.IsUnder(dir, env.Cfg.ConfigDir) {
		return nil
	}
	return os.MkdirAll(dir, 0o700)
}

func appendHistory(path string, lines []byte) error {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return os.WriteFile(path, lines, 0o600)
	}
	return sharedfile.GuardedRewrite(path, func(old []byte) ([]byte, error) {
		out := append([]byte(nil), old...)
		if len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		return append(out, lines...), nil
	})
}
