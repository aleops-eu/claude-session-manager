// Package ops is the shared operations layer: every front end builds a Plan,
// shows it to the user, then applies it. Safety rules live here.
package ops

import (
	"errors"
	"fmt"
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
	run, err := session.RunningSessions(env.Cfg)
	if err != nil {
		return err
	}
	var bs []Blocker
	for _, s := range ss {
		if pid, ok := run[s.ID]; ok {
			bs = append(bs, Blocker{s.ID, fmt.Sprintf("session is running (pid %d)", pid)})
		}
	}
	if len(bs) > 0 {
		sort.Slice(bs, func(i, j int) bool { return bs[i].SessionID < bs[j].SessionID })
		return blockedErr(bs)
	}
	return nil
}

func find(env Env, id string) (session.Session, bool) {
	for _, s := range env.Sessions {
		if s.ID == id {
			return s, true
		}
	}
	return session.Session{}, false
}
