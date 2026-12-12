package main

import (
	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/paths"
)

func (a *app) rmCmd() *cobra.Command {
	var o mutOpts
	var withData bool
	cmd := &cobra.Command{
		Use:   "rm <uid>...",
		Short: "Delete sessions from Claude (optionally with the project folder)",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			env, err := a.loadEnv()
			if err != nil {
				return err
			}
			ids, err := resolve(env, args)
			if err != nil {
				return err
			}
			var plans []ops.Plan
			apply := func(p ops.Plan, c ops.Consent) (*backup.Manifest, error) { return ops.ApplyDelete(env, p, c) }
			if withData {
				plans, err = planWithData(env, ids)
				apply = func(p ops.Plan, c ops.Consent) (*backup.Manifest, error) { return ops.ApplyDeleteWithData(env, p, c) }
			} else {
				var p ops.Plan
				p, err = ops.PlanDelete(env, ids)
				plans = []ops.Plan{p}
			}
			if err != nil {
				return err
			}
			return a.runPlans(plans, o, ids, apply)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&withData, "with-data", false, "also move the project folder to the Trash")
	f.BoolVar(&o.includeMemory, "include-memory", false, "also delete project memory when it is no longer used")
	f.BoolVar(&o.yesAll, "yes-all-sessions", false, "also affect sessions that were not selected")
	f.BoolVar(&o.dryRun, "dry-run", false, "print the plan and exit")
	return cmd
}

// planWithData plans each selected session, keeping only the top-most roots.
func planWithData(env ops.Env, ids []string) ([]ops.Plan, error) {
	var all []ops.Plan
	for _, id := range ids {
		p, err := ops.PlanDeleteWithData(env, id)
		if err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	var out []ops.Plan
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
		if !dup {
			out = append(out, p)
		}
	}
	return out, nil
}
