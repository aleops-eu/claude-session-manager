package ops

import (
	"fmt"
	"os"
	"sort"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/safety"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/trash"
)

// moveToTrash is replaced in tests.
var moveToTrash = trash.MoveToTrash

// AffectedUnder returns every session whose root is root or inside it on disk
// (symlinks resolved, case-insensitive where the platform is).
func AffectedUnder(env Env, root string) []session.Session {
	var out []session.Session
	for _, s := range env.Sessions {
		if s.Root != "" && paths.IsUnderFS(s.Root, root) {
			out = append(out, s)
		}
	}
	return out
}

// PlanDeleteWithData plans trashing the session's project folder and deleting
// every session rooted in it (nested folders included) from Claude.
func PlanDeleteWithData(env Env, id string) (Plan, error) {
	s, ok := find(env, id)
	if !ok {
		return Plan{}, fmt.Errorf("session %s not found", id)
	}
	p := Plan{Op: "delete-data", Target: s, Root: s.Root}
	if s.Root == "" {
		p.Blockers = append(p.Blockers, Blocker{s.ID, "project folder is unknown — use 'delete from Claude' instead"})
		p.Affected = []Affected{{Session: s, Locked: true}}
		p.Blockers = append(p.Blockers, CommonBlockers(env, []session.Session{s})...)
		return p, nil
	}
	others := []session.Session{}
	for _, o := range AffectedUnder(env, s.Root) {
		if o.ID != s.ID {
			others = append(others, o)
		}
	}
	sort.SliceStable(others, func(i, j int) bool {
		if others[i].Root != others[j].Root {
			return others[i].Root < others[j].Root
		}
		return others[i].Meta.Modified.After(others[j].Meta.Modified)
	})
	all := append([]session.Session{s}, others...)
	deleting := map[string]bool{}
	for i, a := range all {
		p.Affected = append(p.Affected, Affected{Session: a, Locked: i == 0})
		p.Remove = append(p.Remove, a.File)
		p.Remove = append(p.Remove, a.TailPaths...)
		deleting[a.ID] = true
	}

	if s.RootMissing {
		p.Blockers = append(p.Blockers, Blocker{s.ID, "project folder is missing — use 'delete from Claude' instead"})
	}
	if r := safety.ProtectedReason(s.Root, env.Cfg); r != "" {
		p.Blockers = append(p.Blockers, Blocker{s.ID, r})
	}
	for _, a := range all {
		if a.Running {
			reason := fmt.Sprintf("session is running (pid %d)", a.PID)
			if a.ID != s.ID {
				reason = fmt.Sprintf("nested session %s is running (pid %d)", short(a.ID), a.PID)
			}
			p.Blockers = append(p.Blockers, Blocker{a.ID, reason})
		}
		if !a.Meta.Recognized {
			p.Blockers = append(p.Blockers, Blocker{a.ID, "unrecognised transcript format"})
		}
	}

	p.MemoryDeletable = true
	for dir := range projectDirs(all) {
		left, err := otherTranscripts(dir, deleting)
		if err != nil {
			return p, err
		}
		if left {
			p.MemoryDeletable = false
		}
	}
	return p, nil
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// ApplyDeleteWithData backs up the Claude files of all affected sessions,
// moves the project folder to the OS trash, then removes the Claude files. If
// the trash step fails nothing in Claude's storage has been touched.
func ApplyDeleteWithData(env Env, p Plan, c Consent) (*backup.Manifest, error) {
	ss, ids, err := checkConsent(p, c)
	if err != nil {
		return nil, err
	}
	if p.Root == "" {
		return nil, fmt.Errorf("%w: project folder is unknown", ErrBlocked)
	}
	if r := safety.ProtectedReason(p.Root, env.Cfg); r != "" {
		return nil, fmt.Errorf("%w: %s", ErrBlocked, r)
	}
	if _, err := os.Lstat(p.Root); err != nil {
		return nil, fmt.Errorf("%w: project folder is missing — use 'delete from Claude' instead", ErrBlocked)
	}
	rm, err := prepareRemoval(env, p, c, ss, ids)
	if err != nil {
		return nil, err
	}
	m, err := backup.Create(env.ToolDir, "delete-data", env.Cfg.ConfigDir, rm.targets)
	if err != nil {
		return nil, fmt.Errorf("backup: %w", err)
	}
	if err := recheckRunning(env, ss); err != nil {
		discardBackup(env, m)
		return nil, err
	}
	if err := recheckProcsUnder(env, p.Root); err != nil {
		discardBackup(env, m)
		return nil, err
	}
	if err := moveToTrash(p.Root); err != nil {
		discardBackup(env, m)
		return nil, fmt.Errorf("move to trash: %w", err)
	}
	// Persist where the folder went before touching Claude's files.
	m.TrashedRoot = p.Root
	if err := m.Save(env.ToolDir); err != nil {
		return m, fmt.Errorf("save manifest: %w", err)
	}
	return m, rm.execute(env, m, ids)
}

// recheckProcsUnder blocks when any live Claude process runs in root or below,
// which also catches sessions started after planning.
func recheckProcsUnder(env Env, root string) error {
	ps, err := session.RunningProcesses(env.Cfg)
	if err != nil {
		return err
	}
	var bs []Blocker
	for _, pr := range ps {
		if pr.Cwd != "" && paths.IsUnderFS(pr.Cwd, root) {
			bs = append(bs, Blocker{pr.SessionID, fmt.Sprintf("a Claude process is running inside the project folder (pid %d)", pr.PID)})
		}
	}
	if len(bs) > 0 {
		return blockedErr(bs)
	}
	return nil
}
