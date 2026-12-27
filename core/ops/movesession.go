package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/sharedfile"
	"github.com/alexleyn/csm/core/transcript"
)

// rewriteHistoryExact is the forward history step of a move-session; a test hook.
var rewriteHistoryExact = sharedfile.RewriteHistoryProjectExact

// PlanMoveSession plans re-homing the selected sessions to the existing
// folder dest: their transcripts (and sibling dirs) move to dest's Claude
// project folder and the cwd / history entries equal to their old root are
// rewritten. No project files on disk are touched.
func PlanMoveSession(env Env, ids []string, dest string) (Plan, error) {
	if len(ids) == 0 {
		return Plan{}, fmt.Errorf("no sessions selected")
	}
	if strings.TrimSpace(dest) == "" {
		return Plan{}, fmt.Errorf("destination is empty")
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		return Plan{}, err
	}
	// Claude Code derives the project folder from the real cwd (on macOS
	// /tmp/x is /private/tmp/x), so re-home to the resolved path. A missing
	// destination keeps the absolute spelling for its blocker.
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		abs = r
	}
	p := Plan{Op: "move-session", NewRoot: abs}
	seen := map[string]bool{}
	var ss []session.Session
	for _, id := range ids {
		s, err := find(env, id)
		if err != nil {
			return Plan{}, err
		}
		if seen[s.Key()] {
			continue
		}
		seen[s.Key()] = true
		ss = append(ss, s)
		p.Affected = append(p.Affected, Affected{Session: s, NewRoot: abs, Locked: true})
	}
	p.Target, p.Root = ss[0], ss[0].Root
	for _, s := range ss[1:] {
		if paths.SamePathKey(s.Root) != paths.SamePathKey(p.Root) {
			p.Root = ""
		}
	}
	p.Blockers = moveSessionBlockers(env, ss, abs)
	return p, nil
}

// moveSessionBlockers checks a move-session against the disk. It is run at
// plan time and again right before the move.
func moveSessionBlockers(env Env, ss []session.Session, dest string) []Blocker {
	var bs []Blocker
	first := ss[0].ID
	st, err := os.Stat(dest)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		bs = append(bs, Blocker{first, "destination folder does not exist: " + dest})
	case err != nil:
		bs = append(bs, Blocker{first, fmt.Sprintf("cannot check destination %s: %v", dest, err)})
	case !st.IsDir():
		bs = append(bs, Blocker{first, "destination is not a folder: " + dest})
	}
	enc, err := paths.EncodeProjectDir(dest)
	if err != nil {
		return append(bs, Blocker{first, "the destination path is too long for Claude Code (encoded project folder name over 200 characters)"})
	}
	destDir := filepath.Join(env.Cfg.ProjectsDir(), enc)
	destKey := paths.SamePathKey(dest)
	ids := map[string]bool{}
	for _, s := range ss {
		add := func(r string) { bs = append(bs, Blocker{s.ID, r}) }
		if ids[s.ID] {
			add("session " + short(s.ID) + " is selected twice (copies in different projects); move them one at a time")
		}
		ids[s.ID] = true
		if s.Root == "" {
			add("project folder is unknown")
		} else if paths.SamePathKey(s.Root) == destKey || paths.SamePathKey(resolvedPath(s.Root)) == destKey {
			add("session is already in " + dest)
		}
		for _, p := range []string{filepath.Join(destDir, s.ID+".jsonl"), filepath.Join(destDir, s.ID)} {
			if _, err := os.Lstat(p); err == nil {
				add("the Claude project folder of " + dest + " already has " + filepath.Base(p))
			}
		}
	}
	return append(bs, CommonBlockers(env, ss)...)
}

// resolvedPath returns p with symlinks resolved, or p when that fails.
func resolvedPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// movedFiles lists what moves for s: the transcript, then the sibling dir if
// it was backed up.
func movedFiles(s session.Session, destDir string, stored map[string]string) []backup.MovedFile {
	out := []backup.MovedFile{{From: s.File, To: filepath.Join(destDir, s.ID+".jsonl")}}
	sib := filepath.Join(s.ProjectDir, s.ID)
	if stored[sib] != "" {
		out = append(out, backup.MovedFile{From: sib, To: filepath.Join(destDir, s.ID), IsDir: true})
	}
	return out
}

// ApplyMoveSession re-checks the plan, backs up the transcripts, their sibling
// dirs and history.jsonl, then moves each session into the destination's
// Claude project folder and rewrites its root references. Each completed
// step is journaled; on failure the steps are undone in reverse order and the
// backup is discarded. If undoing fails too, a *RollbackError and the
// manifest are returned.
func ApplyMoveSession(env Env, p Plan) (*backup.Manifest, error) {
	if len(p.Blockers) > 0 {
		return nil, blockedErr(p.Blockers)
	}
	if p.Op != "move-session" || p.NewRoot == "" || len(p.Affected) == 0 {
		return nil, fmt.Errorf("%w: not a move-session plan", ErrBlocked)
	}
	dest := p.NewRoot
	ss := make([]session.Session, len(p.Affected))
	for i, a := range p.Affected {
		ss[i] = a.Session
	}
	if bs := moveSessionBlockers(env, ss, dest); len(bs) > 0 {
		return nil, blockedErr(bs)
	}
	enc, err := paths.EncodeProjectDir(dest)
	if err != nil {
		return nil, err
	}
	destDir := filepath.Join(env.Cfg.ProjectsDir(), enc)
	var files []string
	for _, s := range ss {
		files = append(files, s.File, filepath.Join(s.ProjectDir, s.ID))
	}
	m, err := backup.Create(env.ToolDir, "move-session", env.Cfg.ConfigDir, append(files, env.Cfg.HistoryFile()))
	if err != nil {
		return nil, fmt.Errorf("backup: %w", err)
	}
	abort := func(err error) (*backup.Manifest, error) {
		discardBackup(env, m)
		return nil, err
	}
	tx := &moveTx{env: env, m: m, stored: map[string]string{}}
	for _, e := range m.Entries {
		tx.stored[e.Orig] = filepath.Join(env.ToolDir, "backups", m.ID, e.Stored)
	}
	info := &backup.MoveSessionInfo{Dest: dest}
	for _, s := range ss {
		if tx.stored[s.File] == "" {
			return abort(fmt.Errorf("%w: transcript %s is gone", ErrBlocked, s.File))
		}
		info.Sessions = append(info.Sessions, backup.MovedSession{ID: s.ID, OldRoot: s.Root, Files: movedFiles(s, destDir, tx.stored)})
	}
	m.MoveSession = info
	if err := m.Save(env.ToolDir); err != nil {
		return abort(fmt.Errorf("save manifest: %w", err))
	}
	// Re-check right after the backup: the narrowest window before mutating.
	if err := recheckRunning(env, ss); err != nil {
		return abort(err)
	}
	if bs := moveSessionBlockers(env, ss, dest); len(bs) > 0 {
		return abort(blockedErr(bs))
	}
	if err := tx.runMoveSession(destDir, info); err != nil {
		return tx.fail(err)
	}
	for _, s := range ss {
		// Best effort: drop a Claude project folder this move left empty.
		_ = os.Remove(s.ProjectDir)
	}
	return m, nil
}

func (tx *moveTx) runMoveSession(destDir string, info *backup.MoveSessionInfo) error {
	if err := os.Mkdir(destDir, 0o700); err == nil {
		tx.push("an empty Claude project folder "+destDir+" was created", func() error { return os.Remove(destDir) })
	} else if !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create %s: %w", destDir, err)
	}
	for _, ms := range info.Sessions {
		for _, f := range ms.Files {
			f := f
			if _, err := os.Lstat(f.To); err == nil {
				return fmt.Errorf("%s already exists", f.To)
			}
			if err := os.Rename(f.From, f.To); err != nil {
				return fmt.Errorf("move %s: %w", f.From, err)
			}
			tx.push(fmt.Sprintf("%s is at %s", f.From, f.To), func() error { return os.Rename(f.To, f.From) })
			if f.IsDir {
				continue
			}
			tx.push(f.To+" is rewritten to the new folder", func() error { return restoreFileAt(tx.stored[f.From], f.To) })
			if _, err := transcript.RewriteCwdExact(f.To, ms.OldRoot, info.Dest); err != nil {
				return fmt.Errorf("rewrite %s: %w", f.To, err)
			}
		}
	}
	// history.jsonl is shared with running Claude Code processes: undone by
	// the reverse transform, never by restoring bytes.
	if hist := tx.env.Cfg.HistoryFile(); tx.stored[hist] != "" {
		for _, ms := range info.Sessions {
			ids, oldRoot := map[string]bool{ms.ID: true}, ms.OldRoot
			if err := rewriteHistoryExact(hist, ids, oldRoot, info.Dest); err != nil {
				return fmt.Errorf("history: %w", err)
			}
			tx.push(hist+" has project paths of "+short(ms.ID)+" rewritten to the new folder",
				func() error { return sharedfile.RewriteHistoryProjectExact(hist, ids, info.Dest, oldRoot) })
		}
	}
	for i, ms := range info.Sessions {
		st, err := os.Stat(ms.Files[0].To)
		if err != nil {
			return err
		}
		info.Sessions[i].Files[0].Size, info.Sessions[i].Files[0].ModTime = st.Size(), st.ModTime()
	}
	if err := tx.m.Save(tx.env.ToolDir); err != nil {
		return fmt.Errorf("save manifest: %w", err)
	}
	return nil
}

// planRestoreMoveSession plans moving the sessions of a move-session back.
func planRestoreMoveSession(env Env, m *backup.Manifest) Plan {
	p := Plan{}
	if m.MoveSession == nil {
		p.Blockers = []Blocker{{Reason: "backup has no move-session information"}}
		return p
	}
	p.Root = m.MoveSession.Dest
	byFile := map[string]session.Session{}
	for _, s := range env.Sessions {
		byFile[s.File] = s
	}
	for _, ms := range m.MoveSession.Sessions {
		if s, ok := byFile[ms.Files[0].To]; ok {
			p.Affected = append(p.Affected, Affected{Session: s, NewRoot: ms.OldRoot, Locked: true})
			if s.Running {
				p.Blockers = append(p.Blockers, Blocker{s.ID, fmt.Sprintf("session is running (pid %d)", s.PID)})
			}
		}
	}
	p.Blockers = append(p.Blockers, restoreMoveSessionBlockers(env, m)...)
	return p
}

// restoreMoveSessionBlockers checks the disk side of undoing a move-session.
func restoreMoveSessionBlockers(env Env, m *backup.Manifest) []Blocker {
	var bs []Blocker
	stored := map[string]bool{}
	for _, e := range m.Entries {
		stored[e.Orig] = true
	}
	for _, ms := range m.MoveSession.Sessions {
		add := func(r string) { bs = append(bs, Blocker{ms.ID, r}) }
		if len(ms.Files) > 0 && ms.Files[0].Size == 0 && ms.Files[0].ModTime.IsZero() {
			// The manifest was saved before the move finished (a failed
			// rollback): the moved state was never recorded.
			add("the move of session " + short(ms.ID) + " did not finish; its original files are in the \"files\" folder of backup " + m.ID +
				" (" + filepath.Join(env.ToolDir, "backups", m.ID, "files") + ")")
			continue
		}
		for i, f := range ms.Files {
			if err := assertUnderConfig(env, f.From); err != nil {
				add(err.Error())
				continue
			}
			if err := assertUnderConfig(env, f.To); err != nil {
				add(err.Error())
				continue
			}
			if _, err := os.Lstat(f.From); err == nil {
				add(f.From + " already exists")
			}
			st, err := os.Lstat(f.To)
			switch {
			case err != nil && (i == 0 || !stored[f.From]):
				add("session " + short(ms.ID) + " is no longer at " + f.To)
			case i == 0 && !stored[f.From]:
				add("backup has no copy of " + f.From)
			case i == 0 && (st.Size() != f.Size || !st.ModTime().Equal(f.ModTime)):
				add("session " + short(ms.ID) + " changed since the move; move it back with Move session instead")
			}
		}
	}
	return bs
}

// applyRestoreMoveSession moves the sessions back to their old Claude project
// folders, puts the original transcripts back from the backup and rewrites
// their history lines back. On failure completed steps are undone.
func applyRestoreMoveSession(env Env, m *backup.Manifest) error {
	if m.MoveSession == nil {
		return fmt.Errorf("%w: backup has no move-session information", ErrBlocked)
	}
	if bs := restoreMoveSessionBlockers(env, m); len(bs) > 0 {
		return blockedErr(bs)
	}
	if err := recheckManifestRunning(env, m); err != nil {
		return err
	}
	dir := filepath.Join(env.ToolDir, "backups", m.ID)
	stored := map[string]string{}
	for _, e := range m.Entries {
		stored[e.Orig] = filepath.Join(dir, e.Stored)
	}
	var undo []func() error
	var staged []string
	fail := func(cause error) error {
		errs := []error{cause}
		for i := len(undo) - 1; i >= 0; i-- {
			if err := undo[i](); err != nil {
				errs = append(errs, fmt.Errorf("rollback: %w", err))
			}
		}
		return errors.Join(errs...)
	}
	for _, ms := range m.MoveSession.Sessions {
		for _, f := range ms.Files {
			f := f
			made, err := mkParents(env, filepath.Dir(f.From))
			for i := len(made) - 1; i >= 0; i-- {
				d := made[i]
				undo = append(undo, func() error { return os.Remove(d) })
			}
			if err != nil {
				return fail(err)
			}
			if f.IsDir {
				if _, err := os.Lstat(f.To); err == nil {
					if err := os.Rename(f.To, f.From); err != nil {
						return fail(fmt.Errorf("move %s back: %w", f.To, err))
					}
					undo = append(undo, func() error { return os.Rename(f.From, f.To) })
					continue
				}
			}
			// Put the original back first; the moved copy is set aside next
			// to itself and dropped only when everything succeeded.
			var created []string
			err = restoreEntry(stored[f.From], f.From, &created)
			for i := len(created) - 1; i >= 0; i-- {
				c := created[i]
				undo = append(undo, func() error { return os.RemoveAll(c) })
			}
			if err != nil {
				return fail(fmt.Errorf("restore %s: %w", f.From, err))
			}
			if f.IsDir {
				continue
			}
			aside := filepath.Join(filepath.Dir(f.To), ".csm-restore-"+filepath.Base(f.To))
			if _, err := os.Lstat(aside); err == nil {
				return fail(fmt.Errorf("%s already exists", aside))
			}
			if err := os.Rename(f.To, aside); err != nil {
				return fail(fmt.Errorf("set aside %s: %w", f.To, err))
			}
			undo = append(undo, func() error { return os.Rename(aside, f.To) })
			staged = append(staged, aside)
		}
		if hist := env.Cfg.HistoryFile(); stored[hist] != "" {
			ids, dest, oldRoot := map[string]bool{ms.ID: true}, m.MoveSession.Dest, ms.OldRoot
			if err := sharedfile.RewriteHistoryProjectExact(hist, ids, dest, oldRoot); err != nil {
				return fail(fmt.Errorf("history: %w", err))
			}
			undo = append(undo, func() error { return sharedfile.RewriteHistoryProjectExact(hist, ids, oldRoot, dest) })
		}
	}
	for _, s := range staged {
		_ = os.Remove(s)
	}
	for _, ms := range m.MoveSession.Sessions {
		// Best effort: drop a destination Claude project folder left empty.
		_ = os.Remove(filepath.Dir(ms.Files[0].To))
	}
	return markRestored(env, m)
}
