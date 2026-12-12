package ops

import (
	"fmt"
	"strings"

	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/transcript"
)

// PlanRename plans appending a custom title to a session.
func PlanRename(env Env, id, name string) (Plan, error) {
	s, ok := find(env, id)
	if !ok {
		return Plan{}, fmt.Errorf("session %s not found", id)
	}
	p := Plan{Op: "rename", Target: s, Root: s.Root,
		Affected: []Affected{{Session: s, Locked: true}}}
	p.Blockers = CommonBlockers(env, p.affectedSessions())
	if strings.TrimSpace(name) == "" {
		p.Blockers = append(p.Blockers, Blocker{s.ID, "name must not be empty"})
	}
	return p, nil
}

// affectedSessions returns the sessions of the plan's Affected entries.
func (p Plan) affectedSessions() []session.Session {
	out := make([]session.Session, len(p.Affected))
	for i, a := range p.Affected {
		out[i] = a.Session
	}
	return out
}

// ApplyRename appends the custom title. It makes no backup: the change is
// append-only and reversible by renaming again.
func ApplyRename(env Env, p Plan, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return blockedErr([]Blocker{{p.Target.ID, "name must not be empty"}})
	}
	if len(p.Blockers) > 0 {
		return blockedErr(p.Blockers)
	}
	if err := recheckRunning(env, []session.Session{p.Target}); err != nil {
		return err
	}
	return transcript.AppendCustomTitle(p.Target.File, p.Target.ID, name)
}
