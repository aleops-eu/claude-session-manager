package ops

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/sharedfile"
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
	if m.RestoredAt != nil {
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
			} else if _, err := os.Lstat(e.Orig); err == nil && !sameAsStored(env, m, e) {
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
	case "move-session":
		mp := planRestoreMoveSession(env, m)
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
	var s session.Session
	exists := false
	for _, x := range env.Sessions {
		if x.ID != sid {
			continue
		}
		exists = true
		if x.Root != "" && paths.SamePathKey(x.Root) == paths.SamePathKey(m.Move.NewRoot) {
			s = x
		}
	}
	if !exists {
		return Plan{Blockers: []Blocker{{SessionID: sid, Reason: "session " + shortID(sid) + " no longer exists"}}}, nil
	}
	if s.ID == "" {
		return Plan{Blockers: []Blocker{{SessionID: sid, Reason: "session is no longer at " + m.Move.NewRoot}}}, nil
	}
	mp, err := PlanMove(env, s.Key(), m.Move.OldRoot)
	if err != nil {
		return mp, err
	}
	// Only the sessions of the original move are consented by the backup;
	// sessions that appeared in the folder since need the caller's consent.
	moved := map[string]bool{}
	for _, id := range m.Move.SessionIDs {
		moved[id] = true
	}
	for i := range mp.Affected {
		mp.Affected[i].Locked = moved[mp.Affected[i].Session.ID]
	}
	return mp, nil
}

// sameAsStored reports whether the original path of a file entry still exists
// as a regular file byte-identical to its stored copy (e.g. after a half-done
// delete). Directories are never considered identical.
func sameAsStored(env Env, m *backup.Manifest, e backup.Entry) bool {
	if e.IsDir {
		return false
	}
	stored := filepath.Join(env.ToolDir, "backups", m.ID, e.Stored)
	a, err1 := os.Lstat(e.Orig)
	b, err2 := os.Lstat(stored)
	if err1 != nil || err2 != nil || !a.Mode().IsRegular() || !b.Mode().IsRegular() || a.Size() != b.Size() {
		return false
	}
	x, err1 := os.ReadFile(e.Orig)
	y, err2 := os.ReadFile(stored)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

// ApplyRestore re-checks the plan against the current disk and restores the
// backup. For a move, c must consent to every affected session that was not
// part of the original move; it is ignored for other operations.
func ApplyRestore(env Env, p Plan, c Consent) error {
	if len(p.Blockers) > 0 {
		return blockedErr(p.Blockers)
	}
	m, err := backup.Load(env.ToolDir, p.BackupID)
	if err != nil {
		return fmt.Errorf("backup %s: %w", p.BackupID, err)
	}
	if m.RestoredAt != nil {
		return fmt.Errorf("%w: backup already restored", ErrBlocked)
	}
	switch m.Op {
	case "move":
		return applyRestoreMove(env, m, p, c)
	case "move-session":
		return applyRestoreMoveSession(env, m)
	case "delete", "delete-data":
		return applyRestoreFiles(env, m)
	}
	return fmt.Errorf("%w: backup of %q cannot be restored", ErrBlocked, m.Op)
}

func applyRestoreMove(env Env, m *backup.Manifest, p Plan, c Consent) error {
	mp, err := planRestoreMove(env, m)
	if err != nil {
		return err
	}
	if len(mp.Blockers) > 0 {
		return blockedErr(mp.Blockers)
	}
	planned := map[string]bool{}
	for _, a := range p.Affected {
		planned[a.Session.Key()] = true
	}
	same := len(planned) == len(mp.Affected)
	for _, a := range mp.Affected {
		same = same && planned[a.Session.Key()]
	}
	if !same {
		return fmt.Errorf("%w: the sessions in %s changed since planning; plan the restore again", ErrBlocked, m.Move.NewRoot)
	}
	full := Consent{Sessions: map[string]bool{}}
	var missing []string
	for _, a := range mp.Affected {
		if !a.Locked && !consented(c, a.Session, mp.Affected) {
			missing = append(missing, a.Session.ID)
		}
		full.Sessions[a.Session.Key()] = true
	}
	if len(missing) > 0 {
		return &ConsentMissingError{Missing: missing}
	}
	if _, err := ApplyMove(env, mp, full); err != nil {
		return err
	}
	return markRestored(env, m)
}

func markRestored(env Env, m *backup.Manifest) error {
	now := time.Now()
	m.RestoredAt = &now
	if err := m.Save(env.ToolDir); err != nil {
		return fmt.Errorf("restored, but saving the manifest failed: %w", err)
	}
	return nil
}

// manifestSessionIDs derives the session ids a backup refers to.
func manifestSessionIDs(m *backup.Manifest) map[string]bool {
	ids := map[string]bool{}
	for _, e := range m.Entries {
		ids[strings.TrimSuffix(filepath.Base(e.Orig), ".jsonl")] = true
	}
	if m.Move != nil {
		for _, id := range m.Move.SessionIDs {
			ids[id] = true
		}
	}
	if m.MoveSession != nil {
		for _, s := range m.MoveSession.Sessions {
			ids[s.ID] = true
		}
	}
	return ids
}

// recheckManifestRunning blocks when any session of the backup is running.
func recheckManifestRunning(env Env, m *backup.Manifest) error {
	run, err := session.RunningSessions(env.Cfg)
	if err != nil {
		return err
	}
	var bs []Blocker
	for id := range manifestSessionIDs(m) {
		if pid, ok := run[id]; ok {
			bs = append(bs, Blocker{id, fmt.Sprintf("session is running (pid %d)", pid)})
		}
	}
	if len(bs) > 0 {
		sort.Slice(bs, func(i, j int) bool { return bs[i].SessionID < bs[j].SessionID })
		return blockedErr(bs)
	}
	return nil
}

func applyRestoreFiles(env Env, m *backup.Manifest) error {
	skip := map[int]bool{} // originals still present and identical to the backup
	for i, e := range m.Entries {
		if err := assertUnderConfig(env, e.Orig); err != nil {
			return err
		}
		if _, err := os.Lstat(e.Orig); err == nil {
			if !sameAsStored(env, m, e) {
				return fmt.Errorf("%w: %s already exists", ErrBlocked, e.Orig)
			}
			skip[i] = true
		}
	}
	if err := recheckManifestRunning(env, m); err != nil {
		return err
	}
	dir := filepath.Join(env.ToolDir, "backups", m.ID)
	var created []string // paths created by this run, in creation order
	fail := func(cause error) error {
		errs := []error{cause}
		for i := len(created) - 1; i >= 0; i-- {
			if err := os.RemoveAll(created[i]); err != nil {
				errs = append(errs, fmt.Errorf("rollback: leftover %s: %w", created[i], err))
			}
		}
		return errors.Join(errs...)
	}
	for i, e := range m.Entries {
		if skip[i] {
			continue
		}
		made, err := mkParents(env, filepath.Dir(e.Orig))
		created = append(created, made...)
		if err != nil {
			return fail(err)
		}
		if err := restoreEntry(filepath.Join(dir, e.Stored), e.Orig, &created); err != nil {
			return fail(fmt.Errorf("restore %s: %w", e.Orig, err))
		}
	}
	if len(m.HistoryLines) > 0 {
		madeHist, err := appendHistory(env.Cfg.HistoryFile(), m.HistoryLines)
		if madeHist {
			created = append(created, env.Cfg.HistoryFile())
		}
		if err != nil {
			return fail(fmt.Errorf("history: %w", err))
		}
	}
	return markRestored(env, m)
}

// restoreEntry copies src to dst, creating dst exclusively: an existing dst is
// never touched. dst is appended to created once this call owns it.
func restoreEntry(src, dst string, created *[]string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		*created = append(*created, dst)
		return copyContents(src, dst)
	}
	err = copyNode(src, dst)
	if err != nil && errors.Is(err, fs.ErrExist) {
		return err // dst belongs to someone else
	}
	// Partial files from a failed copy are ours; add so rollback removes them.
	*created = append(*created, dst)
	return err
}

// mkParents creates missing directories up to dir (0700 under the config
// dir) and returns the ones it created, outermost first.
func mkParents(env Env, dir string) ([]string, error) {
	if !paths.IsUnder(dir, env.Cfg.ConfigDir) {
		return nil, nil
	}
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(d); err == nil || !paths.IsUnder(d, env.Cfg.ConfigDir) {
			break
		}
		missing = append(missing, d)
	}
	var made []string
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return made, err
		} else if err == nil {
			made = append(made, missing[i])
		}
	}
	return made, nil
}

// appendHistory appends lines to path; created reports that this call made the file.
func appendHistory(path string, lines []byte) (created bool, err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, werr := f.Write(lines)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		return true, werr
	}
	if !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	return false, sharedfile.GuardedRewrite(path, func(old []byte) ([]byte, error) {
		out := append([]byte(nil), old...)
		if len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		return append(out, lines...), nil
	})
}
