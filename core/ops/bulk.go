package ops

import "github.com/alexleyn/csm/core/paths"

// PlanDeleteWithDataMany plans "delete with data" for several sessions: one
// plan per top-most project root. Equal and nested roots collapse into the
// outermost plan, and every session in ids is marked Locked there.
func PlanDeleteWithDataMany(env Env, ids []string) ([]Plan, error) {
	var all []Plan
	for _, id := range ids {
		p, err := PlanDeleteWithData(env, id)
		if err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	selected := map[string]bool{}
	for _, id := range ids {
		s, err := find(env, id)
		if err != nil {
			return nil, err
		}
		selected[s.Key()] = true
	}
	var out []Plan
	for i, p := range all {
		dup := false
		for j, q := range all {
			if i == j || p.Root == "" || q.Root == "" {
				continue
			}
			same := paths.SamePathKey(p.Root) == paths.SamePathKey(q.Root)
			if same && j < i {
				dup = true
			} else if !same && paths.IsUnderFS(p.Root, q.Root) {
				dup = true
			}
		}
		if dup {
			continue
		}
		for k := range p.Affected {
			if selected[p.Affected[k].Session.Key()] {
				p.Affected[k].Locked = true
			}
		}
		out = append(out, p)
	}
	return out, nil
}
