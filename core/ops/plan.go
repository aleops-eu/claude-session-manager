// Package ops is the shared operations layer: every front end builds a Plan,
// shows it to the user, then applies it. Safety rules live here.
package ops

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
)

// Env is everything an operation needs.
type Env struct {
	Cfg      paths.Config
	ToolDir  string
	Sessions []session.Session
}

// Blocker is a reason an operation cannot proceed.
type Blocker struct {
	SessionID string
	Reason    string
}

// Affected is a session an operation touches.
type Affected struct {
	Session session.Session
	NewRoot string // for move
	Locked  bool   // a session the user selected explicitly
}

// Plan describes an operation before it runs.
type Plan struct {
	Op              string
	Target          session.Session
	Root            string
	NewRoot         string
	Affected        []Affected
	Blockers        []Blocker
	Warnings        []string
	MemoryDeletable bool // the last session(s) of every touched project are being deleted
	Remove          []string
	BackupID        string // restore plans: the backup being restored
}

// Consent records what the user agreed to.
type Consent struct {
	Sessions      map[string]bool
	IncludeMemory bool
}

// ErrBlocked is returned when a plan has blockers or state changed under it.
var ErrBlocked = errors.New("operation is blocked")

// ErrConsentMissing matches *ConsentMissingError via errors.Is.
var ErrConsentMissing = errors.New("consent missing for affected sessions")

// ConsentMissingError lists the affected session ids without consent.
type ConsentMissingError struct{ Missing []string }

func (e *ConsentMissingError) Error() string {
	return fmt.Sprintf("consent missing for sessions: %s", strings.Join(e.Missing, ", "))
}

func (e *ConsentMissingError) Is(target error) bool { return target == ErrConsentMissing }

// CommonBlockers reports running sessions and unrecognised transcripts.
func CommonBlockers(env Env, ss []session.Session) []Blocker {
	var out []Blocker
	for _, s := range ss {
		if s.Running {
			out = append(out, Blocker{s.ID, fmt.Sprintf("session is running (pid %d)", s.PID)})
		}
		if !s.Meta.Recognized {
			out = append(out, Blocker{s.ID, "unrecognised transcript format"})
		}
	}
	return out
}

func blockedErr(bs []Blocker) error {
	parts := make([]string, len(bs))
	for i, b := range bs {
		parts[i] = b.SessionID + ": " + b.Reason
	}
	return fmt.Errorf("%w: %s", ErrBlocked, strings.Join(parts, "; "))
}

// recheckRunning re-reads running state right before a mutation.
func recheckRunning(env Env, ss []session.Session) error {
	procs, err := session.RunningProcesses(env.Cfg)
	if err != nil {
		return err
	}
	// Judge against the planned sessions plus the rest of the scan, so a copy
	// of the same id running in another project folder is told apart.
	now := make([]session.Session, 0, len(ss)+len(env.Sessions))
	seen := map[string]bool{}
	for _, s := range append(append([]session.Session(nil), ss...), env.Sessions...) {
		if seen[s.Key()] {
			continue
		}
		seen[s.Key()] = true
		s.Running, s.PID = false, 0
		now = append(now, s)
	}
	session.MarkRunning(now, procs)
	var bs []Blocker
	for _, s := range now[:countUnique(ss)] {
		if s.Running {
			bs = append(bs, Blocker{s.ID, fmt.Sprintf("session is running (pid %d)", s.PID)})
		}
	}
	if len(bs) > 0 {
		sort.Slice(bs, func(i, j int) bool { return bs[i].SessionID < bs[j].SessionID })
		return blockedErr(bs)
	}
	return nil
}

func countUnique(ss []session.Session) int {
	seen := map[string]bool{}
	for _, s := range ss {
		seen[s.Key()] = true
	}
	return len(seen)
}

// find resolves a session reference: a session Key, or an id that only one
// session has.
func find(env Env, ref string) (session.Session, error) {
	return session.Find(env.Sessions, ref)
}

// consented reports whether c covers s: by its Key, or by its bare id when no
// other affected session shares that id.
func consented(c Consent, s session.Session, affected []Affected) bool {
	if c.Sessions[s.Key()] {
		return true
	}
	if !c.Sessions[s.ID] {
		return false
	}
	for _, a := range affected {
		if a.Session.ID == s.ID && a.Session.Key() != s.Key() {
			return false
		}
	}
	return true
}

// sharedByID are the paths Claude keys by session id alone, outside the
// project folder: they belong to every copy of that id.
func sharedByID(env Env, s session.Session) map[string]bool {
	return map[string]bool{
		filepath.Join(env.Cfg.FileHistoryDir(), s.ID):          true,
		filepath.Join(env.Cfg.SessionEnvDir(), s.ID):           true,
		filepath.Join(env.Cfg.ConfigDir, "debug", s.ID+".txt"): true,
	}
}

// removalPaths lists what deleting the sessions removes: each transcript and
// its tail paths, except id-keyed data still used by a copy that stays.
// It also returns the ids whose history lines may go.
func removalPaths(env Env, ss []session.Session) (remove []string, historyIDs map[string]bool) {
	deleting := map[string]bool{}
	for _, s := range ss {
		deleting[s.Key()] = true
	}
	kept := map[string]bool{}
	for _, o := range env.Sessions {
		if !deleting[o.Key()] {
			kept[o.ID] = true
		}
	}
	historyIDs = map[string]bool{}
	for _, s := range ss {
		remove = append(remove, s.File)
		if !kept[s.ID] {
			remove = append(remove, s.TailPaths...)
			historyIDs[s.ID] = true
			continue
		}
		shared := sharedByID(env, s)
		for _, t := range s.TailPaths {
			if !shared[t] {
				remove = append(remove, t)
			}
		}
	}
	return remove, historyIDs
}
