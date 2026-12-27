package ops

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/safety"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/sharedfile"
	"github.com/alexleyn/csm/core/transcript"
)

// User-facing warnings of a move.
const (
	warnWorktree        = "git worktree repair will be run"
	warnRewind          = "/rewind snapshots taken before the move may not restore"
	warnGlobalJSON      = "close Claude Code sessions and retry: project settings in ~/.claude.json remain on the old path"
	warnGlobalKeyExists = "project settings in ~/.claude.json remain on the old path: the new path already has an entry there"
	warnGitRepairPrefix = "git worktree repair failed: "
)

// verifyDelay is how long to wait before checking that ~/.claude.json kept
// our renamed keys (a running Claude Code may write its stale copy back).
var verifyDelay = 3 * time.Second

// Replaced in tests.
var (
	renameRoot        = os.Rename
	verifyProjectKeys = sharedfile.VerifyProjectKeys
	runGit            = func(dir string, args ...string) error {
		git, err := exec.LookPath("git")
		if err != nil {
			return nil // no git in PATH: nothing to repair with
		}
		out, err := exec.Command(git, append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
)

// PlanMove plans moving the session's project folder to newRoot together with
// every session rooted in it (nested folders included) and all Claude Code
// references to them.
func PlanMove(env Env, id, newRoot string) (Plan, error) {
	s, err := find(env, id)
	if err != nil {
		return Plan{}, err
	}
	return planMove(env, s, newRoot, map[string]bool{s.Key(): true})
}

// PlanMoveInto plans moving the projects of the selected sessions into parent,
// one plan per top-most root (a selected root nested in another selected root
// travels with it). Each plan's newRoot is parent/base(root).
func PlanMoveInto(env Env, ids []string, parent string) ([]Plan, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("no sessions selected")
	}
	if strings.TrimSpace(parent) == "" {
		return nil, fmt.Errorf("destination is empty")
	}
	parent, err := filepath.Abs(parent)
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	var ss []session.Session
	for _, id := range ids {
		s, err := find(env, id)
		if err != nil {
			return nil, err
		}
		if selected[s.Key()] {
			continue
		}
		selected[s.Key()] = true
		ss = append(ss, s)
	}
	var tops []session.Session
	for _, s := range ss {
		if s.Root != "" && (nestedInOther(s, ss) || hasRoot(tops, s.Root)) {
			continue
		}
		tops = append(tops, s)
	}
	plans := make([]Plan, 0, len(tops))
	names := map[string]int{}
	for _, s := range tops {
		dest := "" // a session without a known root gets a blocked plan
		if s.Root != "" {
			dest = filepath.Join(parent, filepath.Base(s.Root))
			names[foldName(filepath.Base(s.Root))]++
		}
		p, err := planMove(env, s, dest, selected)
		if err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	for i, p := range plans {
		if p.Root == "" {
			continue
		}
		if base := filepath.Base(p.Root); names[foldName(base)] > 1 {
			plans[i].Blockers = append(plans[i].Blockers, Blocker{p.Target.ID,
				fmt.Sprintf("another selected project has the same folder name %q", base)})
		}
	}
	return plans, nil
}

func nestedInOther(s session.Session, ss []session.Session) bool {
	for _, o := range ss {
		if o.Root != "" && paths.SamePathKey(o.Root) != paths.SamePathKey(s.Root) && paths.IsUnderFS(s.Root, o.Root) {
			return true
		}
	}
	return false
}

func hasRoot(ss []session.Session, root string) bool {
	key := paths.SamePathKey(root)
	for _, s := range ss {
		if s.Root != "" && paths.SamePathKey(s.Root) == key {
			return true
		}
	}
	return false
}

func foldName(s string) string {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.ToLower(s)
	}
	return s
}

func planMove(env Env, s session.Session, newRoot string, selected map[string]bool) (Plan, error) {
	p := Plan{Op: "move", Target: s, Root: s.Root}
	if strings.TrimSpace(newRoot) != "" {
		abs, err := filepath.Abs(newRoot)
		if err != nil {
			return p, err
		}
		p.NewRoot = abs
	}
	if s.Root == "" {
		p.Affected = []Affected{{Session: s, Locked: true}}
		p.Blockers = append(p.Blockers, Blocker{s.ID, "project folder is unknown"})
		p.Blockers = append(p.Blockers, CommonBlockers(env, []session.Session{s})...)
		return p, nil
	}
	if p.NewRoot == "" {
		return p, fmt.Errorf("destination is empty")
	}
	for _, a := range sessionsUnder(env, s) {
		p.Affected = append(p.Affected, Affected{Session: a, NewRoot: swapRoot(a.Root, s.Root, p.NewRoot), Locked: selected[a.Key()]})
	}
	p.Blockers = append(p.Blockers, folderBlockers(env, s.ID, s.Root, p.NewRoot)...)
	for _, a := range p.Affected {
		if a.Session.Running {
			reason := fmt.Sprintf("session is running (pid %d)", a.Session.PID)
			if a.Session.Key() != s.Key() {
				reason = fmt.Sprintf("nested session %s is running (pid %d)", short(a.Session.ID), a.Session.PID)
			}
			p.Blockers = append(p.Blockers, Blocker{a.Session.ID, reason})
		}
		if !a.Session.Meta.Recognized {
			p.Blockers = append(p.Blockers, Blocker{a.Session.ID, "unrecognised transcript format"})
		}
		// Folders are matched by on-disk identity, but the rewriters match
		// the recorded spelling of the root. On Windows the lexical IsUnder
		// folds case, so case variants are rewritten and not blocked there.
		if paths.IsUnderFS(a.Session.Root, s.Root) && !paths.IsUnder(a.Session.Root, s.Root) {
			p.Blockers = append(p.Blockers, Blocker{a.Session.ID, fmt.Sprintf(
				"session %s records the folder as %s; csm can only move sessions recorded under %s",
				short(a.Session.ID), a.Session.Root, s.Root)})
		}
	}
	_, bs := projectMoves(env, p)
	p.Blockers = append(p.Blockers, bs...)
	if needsWorktreeRepair(s.Root) {
		p.Warnings = append(p.Warnings, warnWorktree)
	}
	p.Warnings = append(p.Warnings, warnRewind)
	return p, nil
}

// sessionsUnder returns s followed by the other sessions rooted in s.Root.
func sessionsUnder(env Env, s session.Session) []session.Session {
	var others []session.Session
	for _, o := range AffectedUnder(env, s.Root) {
		if o.Key() != s.Key() {
			others = append(others, o)
		}
	}
	sort.SliceStable(others, func(i, j int) bool {
		if others[i].Root != others[j].Root {
			return others[i].Root < others[j].Root
		}
		return others[i].Meta.Modified.After(others[j].Meta.Modified)
	})
	return append([]session.Session{s}, others...)
}

// swapRoot replaces the oldRoot prefix of p (which is under oldRoot) with
// newRoot, keeping p's separator style. If p does not spell oldRoot
// literally (e.g. a case or symlink variant), the part of p below its own
// matching ancestor is appended to newRoot.
func swapRoot(p, oldRoot, newRoot string) string {
	if np, ok := paths.SwapPrefix(p, oldRoot, newRoot); ok {
		return np
	}
	if rel, err := filepath.Rel(paths.SamePathKey(oldRoot), paths.SamePathKey(p)); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		// rel is case-folded on some platforms; take the same number of
		// trailing components from p's own spelling.
		n := len(strings.Split(rel, string(filepath.Separator)))
		parts := strings.Split(filepath.Clean(p), string(filepath.Separator))
		if n <= len(parts) {
			return filepath.Join(append([]string{newRoot}, parts[len(parts)-n:]...)...)
		}
	}
	return newRoot
}

// folderBlockers checks the folder side of a move against the disk. It is run
// at plan time and again right before the move.
func folderBlockers(env Env, id, root, newRoot string) []Blocker {
	var bs []Blocker
	add := func(r string) { bs = append(bs, Blocker{id, r}) }
	if st, err := os.Stat(root); err != nil {
		add("project folder is missing")
	} else if !st.IsDir() {
		add("project folder is not a directory")
	}
	if r := safety.ProtectedReason(root, env.Cfg); r != "" {
		add(r)
	}
	inside := paths.IsUnder(newRoot, root)
	parent := filepath.Dir(newRoot)
	if rp, err := filepath.EvalSymlinks(parent); err == nil {
		resolved := filepath.Join(rp, filepath.Base(newRoot))
		realRoot := root
		if r, err := filepath.EvalSymlinks(root); err == nil {
			realRoot = r
		}
		inside = inside || paths.IsUnder(resolved, root) || paths.IsUnder(resolved, realRoot)
	} else if errors.Is(err, fs.ErrNotExist) {
		add("destination parent folder does not exist: " + parent)
	} else {
		add(fmt.Sprintf("cannot check destination parent folder %s: %v", parent, err))
	}
	if inside {
		add("destination is inside the project folder")
	}
	if _, err := os.Lstat(newRoot); err == nil {
		add("destination already exists: " + newRoot)
	} else if !errors.Is(err, fs.ErrNotExist) {
		add(fmt.Sprintf("cannot check destination %s: %v", newRoot, err))
	}
	return bs
}

// needsWorktreeRepair reports whether dir is a git worktree (.git is a file)
// or a repository with linked worktrees.
func needsWorktreeRepair(dir string) bool {
	if st, err := os.Lstat(filepath.Join(dir, ".git")); err == nil && st.Mode().IsRegular() {
		return true
	}
	st, err := os.Stat(filepath.Join(dir, ".git", "worktrees"))
	return err == nil && st.IsDir()
}

// dirMove renames one Claude project dir (projects/<enc>).
type dirMove struct{ src, dst string }

// projectMoves maps the Claude project dirs of the affected sessions to their
// new encoded names and reports what makes that unsafe.
func projectMoves(env Env, p Plan) ([]dirMove, []Blocker) {
	projects := env.Cfg.ProjectsDir()
	var bs []Blocker
	dst := map[string]string{}
	var order []string
	affected := map[string]bool{}
	for _, a := range p.Affected {
		affected[a.Session.Key()] = true
	}
	for _, a := range p.Affected {
		enc, err := paths.EncodeProjectDir(a.NewRoot)
		if err != nil {
			bs = append(bs, Blocker{a.Session.ID, "the new path is too long for Claude Code (encoded project folder name over 200 characters)"})
			continue
		}
		target := filepath.Join(projects, enc)
		srcs := []string{a.Session.ProjectDir}
		if oldEnc, err := paths.EncodeProjectDir(a.Session.Root); err == nil {
			if d := filepath.Join(projects, oldEnc); d != a.Session.ProjectDir {
				if _, err := os.Lstat(d); err == nil {
					srcs = append(srcs, d)
				}
			}
		}
		for _, src := range srcs {
			if prev, ok := dst[src]; ok {
				if prev != target {
					bs = append(bs, Blocker{a.Session.ID, fmt.Sprintf("Claude project folder %s holds sessions that would need different new names", src)})
				}
				continue
			}
			dst[src] = target
			order = append(order, src)
		}
	}
	for _, o := range env.Sessions {
		if _, ok := dst[o.ProjectDir]; ok && !affected[o.Key()] && o.Root != "" {
			bs = append(bs, Blocker{o.ID, fmt.Sprintf("Claude project folder %s also holds a session of another folder (%s)", o.ProjectDir, o.Root)})
		}
	}
	var moves []dirMove
	for _, src := range order {
		d := dst[src]
		if d == src {
			continue
		}
		if next, ok := dst[d]; ok && next != d {
			bs = append(bs, Blocker{p.Target.ID, fmt.Sprintf("the new Claude project folder %s is itself one of the folders being moved", d)})
			continue
		}
		moves = append(moves, dirMove{src, d})
	}
	return moves, bs
}

// transcriptFiles lists the affected transcripts and their subagent transcripts.
func transcriptFiles(p Plan) []string {
	var out []string
	for _, a := range p.Affected {
		s := a.Session
		out = append(out, s.File)
		subs, _ := filepath.Glob(filepath.Join(s.ProjectDir, s.ID, "subagents", "*.jsonl"))
		sort.Strings(subs)
		out = append(out, subs...)
	}
	return out
}

// RollbackError means a move failed and undoing it failed too. Left says what
// is still where; the backup holds the original Claude files.
type RollbackError struct {
	Cause     error
	Left      []string
	BackupID  string
	BackupDir string
}

func (e *RollbackError) Error() string {
	return fmt.Sprintf("move failed: %v; rollback incomplete, still left: %s; the original Claude files are in backup %s (%s)",
		e.Cause, strings.Join(e.Left, "; "), e.BackupID, e.BackupDir)
}

func (e *RollbackError) Unwrap() error { return e.Cause }

// ApplyMove backs up the Claude files, moves the folder, then rewrites every
// reference. Each completed step is journaled; on failure the steps are undone
// in reverse order and the backup is discarded. If undoing fails too, a
// *RollbackError and the manifest are returned.
func ApplyMove(env Env, p Plan, c Consent) (*backup.Manifest, error) {
	ss, _, err := checkConsent(p, c)
	if err != nil {
		return nil, err
	}
	if p.Op != "move" || p.Root == "" || p.NewRoot == "" {
		return nil, fmt.Errorf("%w: not a move plan with a known project folder", ErrBlocked)
	}
	if bs := folderBlockers(env, p.Target.ID, p.Root, p.NewRoot); len(bs) > 0 {
		return nil, blockedErr(bs)
	}
	moves, bs := projectMoves(env, p)
	if len(bs) > 0 {
		return nil, blockedErr(bs)
	}
	files := transcriptFiles(p)
	m, err := backup.Create(env.ToolDir, "move", env.Cfg.ConfigDir, append(append([]string(nil), files...), env.Cfg.HistoryFile(), env.Cfg.GlobalJSON))
	if err != nil {
		return nil, fmt.Errorf("backup: %w", err)
	}
	order := make([]string, len(p.Affected))
	for i, a := range p.Affected {
		order[i] = a.Session.ID
	}
	m.Move = &backup.MoveInfo{OldRoot: p.Root, NewRoot: p.NewRoot, SessionIDs: order}
	if err := m.Save(env.ToolDir); err != nil {
		discardBackup(env, m)
		return nil, fmt.Errorf("save manifest: %w", err)
	}
	// Re-check right after the backup: the narrowest window before mutating.
	abort := func(err error) (*backup.Manifest, error) {
		discardBackup(env, m)
		return nil, err
	}
	if err := recheckRunning(env, ss); err != nil {
		return abort(err)
	}
	if err := recheckProcsUnder(env, p.Root); err != nil {
		return abort(err)
	}
	if bs := folderBlockers(env, p.Target.ID, p.Root, p.NewRoot); len(bs) > 0 {
		return abort(blockedErr(bs))
	}
	tx := &moveTx{env: env, m: m, root: p.Root, newRoot: p.NewRoot, stored: map[string]string{}}
	for _, e := range m.Entries {
		tx.stored[e.Orig] = filepath.Join(env.ToolDir, "backups", m.ID, e.Stored)
	}
	ids := map[string]bool{}
	for _, x := range ss {
		ids[x.ID] = true
	}
	if err := tx.run(files, moves, ids); err != nil {
		return tx.fail(err)
	}
	if len(tx.warnings) > 0 {
		m.Warnings = tx.warnings
		// Best effort: the move is complete and its MoveInfo is already saved.
		_ = m.Save(env.ToolDir)
	}
	return m, nil
}

type undoStep struct {
	desc string // what is left where if this undo fails
	fn   func() error
}

// moveTx is the journal of one move.
type moveTx struct {
	env           Env
	m             *backup.Manifest
	root, newRoot string
	stored        map[string]string // original path → its copy in the backup
	undo          []undoStep
	emptied       []string // merged-away project dirs, removed when all succeeded
	warnings      []string
}

func (tx *moveTx) push(desc string, fn func() error) {
	tx.undo = append(tx.undo, undoStep{desc, fn})
}

func (tx *moveTx) run(files []string, moves []dirMove, ids map[string]bool) error {
	crossDev, err := tx.moveFolder()
	if err != nil {
		return err
	}
	// Transcripts are rewritten in place before their dirs are renamed, so
	// undo (reverse order) renames the dirs back first and then restores the
	// transcripts to their original paths.
	for _, f := range files {
		if _, ok := tx.stored[f]; !ok {
			continue // vanished before the backup
		}
		f := f
		tx.push(f+" is rewritten to the new path", func() error { return tx.restoreFile(f) })
		if _, err := transcript.RewriteCwdPrefix(f, tx.root, tx.newRoot); err != nil {
			return fmt.Errorf("rewrite %s: %w", f, err)
		}
	}
	for _, mv := range moves {
		if err := tx.moveProjectDir(mv); err != nil {
			return err
		}
	}
	// Files shared with running Claude Code processes are undone by the
	// reverse transform, never by restoring bytes: other sessions may have
	// written to them in the meantime.
	if hist := tx.env.Cfg.HistoryFile(); tx.stored[hist] != "" {
		tx.push(hist+" has project paths of the moved sessions rewritten to the new path",
			func() error { return sharedfile.RewriteHistoryProject(hist, ids, tx.newRoot, tx.root) })
		if err := sharedfile.RewriteHistoryProject(hist, ids, tx.root, tx.newRoot); err != nil {
			return fmt.Errorf("history: %w", err)
		}
	}
	if g := tx.env.Cfg.GlobalJSON; tx.stored[g] != "" {
		renamed, w := moveGlobalKeys(g, tx.root, tx.newRoot)
		if w != "" {
			tx.warnings = append(tx.warnings, w)
		}
		if len(renamed) > 0 {
			tx.push(fmt.Sprintf("%s has project keys renamed to the new path (%s)", g, strings.Join(renamed, ", ")),
				func() error {
					_, err := sharedfile.RenameProjectKeys(g, tx.newRoot, tx.root)
					return err // no keys left to rename is fine (nil)
				})
		}
	}
	if crossDev {
		// Past this point the move cannot be undone, so it comes last.
		if err := moveToTrash(tx.root); err != nil {
			return fmt.Errorf("move the original folder %s to trash: %w", tx.root, err)
		}
	}
	for _, d := range tx.emptied {
		removeEmptyDirs(d)
	}
	if needsWorktreeRepair(tx.newRoot) {
		if err := runGit(tx.newRoot, "worktree", "repair"); err != nil {
			tx.warnings = append(tx.warnings, warnGitRepairPrefix+err.Error())
		}
	}
	return nil
}

// fail undoes the journal in reverse order.
func (tx *moveTx) fail(cause error) (*backup.Manifest, error) {
	var left []string
	for i := len(tx.undo) - 1; i >= 0; i-- {
		if err := tx.undo[i].fn(); err != nil {
			left = append(left, fmt.Sprintf("%s (undo failed: %v)", tx.undo[i].desc, err))
		}
	}
	if len(left) > 0 {
		return tx.m, &RollbackError{Cause: cause, Left: left, BackupID: tx.m.ID,
			BackupDir: filepath.Join(tx.env.ToolDir, "backups", tx.m.ID)}
	}
	discardBackup(tx.env, tx.m)
	if len(tx.undo) == 0 {
		return nil, fmt.Errorf("move failed, nothing was changed: %w", cause)
	}
	return nil, fmt.Errorf("move failed, all changes were rolled back: %w", cause)
}

func (tx *moveTx) moveFolder() (crossDev bool, err error) {
	root, newRoot := tx.root, tx.newRoot
	err = renameRoot(root, newRoot)
	if err == nil {
		tx.push(fmt.Sprintf("the project folder is at %s instead of %s", newRoot, root),
			func() error { return renameRoot(newRoot, root) })
		return false, nil
	}
	if !isCrossDevice(err) {
		return false, fmt.Errorf("move folder: %w", err)
	}
	if err := os.Mkdir(newRoot, 0o700); err != nil {
		return true, fmt.Errorf("create %s: %w", newRoot, err)
	}
	tx.push(fmt.Sprintf("a copy of the project folder remains at %s (the original is intact at %s)", newRoot, root),
		func() error { return removeCopy(newRoot) })
	if err := copyContents(root, newRoot); err != nil {
		return true, fmt.Errorf("copy folder to another disk: %w", err)
	}
	sn, sb, err := treeStats(root)
	if err != nil {
		return true, err
	}
	dn, db, err := treeStats(newRoot)
	if err != nil {
		return true, err
	}
	if sn != dn || sb != db {
		return true, fmt.Errorf("copy of %s is incomplete: %d files/%d bytes, want %d/%d", root, dn, db, sn, sb)
	}
	return true, nil
}

func isCrossDevice(err error) bool {
	if errors.Is(err, syscall.EXDEV) {
		return true
	}
	var en syscall.Errno
	return runtime.GOOS == "windows" && errors.As(err, &en) && en == 17 // ERROR_NOT_SAME_DEVICE
}

// copyContents copies the entries of src into the existing dir dst, then
// gives dst the mode and mtime of src. Symlinks are copied as links.
func copyContents(src, dst string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if err := copyNode(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	if err := os.Chmod(dst, st.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dst, st.ModTime(), st.ModTime())
}

func copyNode(src, dst string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case st.Mode()&os.ModeSymlink != 0:
		t, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(t, dst)
	case st.IsDir():
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		return copyContents(src, dst)
	case st.Mode().IsRegular():
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		if err := os.Chmod(dst, st.Mode().Perm()); err != nil {
			return err
		}
		return os.Chtimes(dst, st.ModTime(), st.ModTime())
	default:
		return fmt.Errorf("cannot copy special file %s", src)
	}
}

// treeStats counts non-directory entries under dir and the bytes of regular files.
func treeStats(dir string) (n int, size int64, err error) {
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		n++
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			size += info.Size()
		}
		return nil
	})
	return n, size, err
}

// removeCopy deletes a copy this move created, read-only dirs included.
func removeCopy(dir string) error {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

// moveProjectDir renames src to dst, or merges src into an existing dst entry
// by entry; a name clash aborts the move.
func (tx *moveTx) moveProjectDir(mv dirMove) error {
	if _, err := os.Lstat(mv.src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	_, err := os.Lstat(mv.dst)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.Rename(mv.src, mv.dst); err != nil {
			return fmt.Errorf("rename Claude project folder: %w", err)
		}
		tx.push(fmt.Sprintf("Claude project folder is at %s instead of %s", mv.dst, mv.src),
			func() error { return os.Rename(mv.dst, mv.src) })
		return nil
	}
	if err != nil {
		return err
	}
	if err := tx.merge(mv.src, mv.dst); err != nil {
		return err
	}
	tx.emptied = append(tx.emptied, mv.src)
	return nil
}

func (tx *moveTx) merge(src, dst string) error {
	if st, err := os.Lstat(dst); err != nil || !st.IsDir() {
		return fmt.Errorf("cannot merge Claude project folders: %s already exists", dst)
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range ents {
		s, d := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		st, err := os.Lstat(d)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := os.Rename(s, d); err != nil {
				return fmt.Errorf("move %s: %w", s, err)
			}
			tx.push(fmt.Sprintf("%s is at %s", s, d), func() error { return os.Rename(d, s) })
		case err != nil:
			return err
		case e.IsDir() && st.IsDir():
			if err := tx.merge(s, d); err != nil {
				return err
			}
		default:
			return fmt.Errorf("cannot merge Claude project folders: %s already exists", d)
		}
	}
	return nil
}

// removeEmptyDirs removes dir and its subdirs bottom-up where they are empty.
func removeEmptyDirs(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
}

// restoreFile puts the backed-up bytes, mode and mtime back at orig atomically.
func (tx *moveTx) restoreFile(orig string) error {
	return restoreFileAt(tx.stored[orig], orig)
}

// restoreFileAt atomically replaces orig with the bytes, mode and mtime of src.
func restoreFileAt(src, orig string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(orig), ".csm-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, st.Mode().Perm())
	}
	if werr == nil {
		werr = os.Chtimes(name, st.ModTime(), st.ModTime())
	}
	if werr == nil {
		werr = os.Rename(name, orig)
	}
	if werr != nil {
		os.Remove(name)
	}
	return werr
}

// moveGlobalKeys renames the project keys in ~/.claude.json and checks after
// verifyDelay that they stuck (a running Claude Code may write its copy back);
// it retries once. It returns the keys it renamed (for undo) and a warning,
// never a failure.
func moveGlobalKeys(path, oldRoot, newRoot string) (renamedKeys []string, warning string) {
	var want []string
	var lastErr error
	for try := 0; try < 2; try++ {
		renamed, err := sharedfile.RenameProjectKeys(path, oldRoot, newRoot)
		switch {
		case errors.Is(err, sharedfile.ErrKeyExists):
			if try == 0 || len(want) == 0 {
				return want, warnGlobalKeyExists
			}
			// On the retry this means the first rename partly survived.
		case err != nil:
			lastErr = err
			continue
		}
		want = appendNew(want, renamed)
		if len(want) == 0 {
			return nil, "" // no settings stored for this folder
		}
		time.Sleep(verifyDelay)
		ok, err := verifyProjectKeys(path, want)
		if err == nil && ok {
			return want, ""
		}
		lastErr = err
	}
	if lastErr != nil {
		return want, warnGlobalJSON + " (" + lastErr.Error() + ")"
	}
	return want, warnGlobalJSON
}

func appendNew(dst, src []string) []string {
	for _, s := range src {
		dup := false
		for _, d := range dst {
			dup = dup || d == s
		}
		if !dup {
			dst = append(dst, s)
		}
	}
	return dst
}
