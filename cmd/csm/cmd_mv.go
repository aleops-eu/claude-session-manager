package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
)

func (a *app) mvCmd() *cobra.Command {
	var o mutOpts
	var into string
	cmd := &cobra.Command{
		Use:   "mv <uid> <dest> | mv <uid>... --into <parent>",
		Short: "Move project folders together with their sessions",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if into == "" && len(args) != 2 {
				return fmt.Errorf("usage: csm mv <uid> <dest> | csm mv <uid>... --into <parent>")
			}
			env, err := a.loadEnv()
			if err != nil {
				return err
			}
			var plans []ops.Plan
			var ids []string
			if into != "" {
				ids, err = resolve(env, args)
				if err != nil {
					return err
				}
				if plans, err = ops.PlanMoveInto(env, ids, into); err != nil {
					return err
				}
			} else {
				ids, err = resolve(env, args[:1])
				if err != nil {
					return err
				}
				p, err := ops.PlanMove(env, ids[0], args[1])
				if err != nil {
					return err
				}
				plans = []ops.Plan{p}
			}
			return a.runPlans(plans, o, ids, func(p ops.Plan, c ops.Consent) (*backup.Manifest, error) {
				return ops.ApplyMove(env, p, c)
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&into, "into", "", "move every selected project into this parent folder")
	f.BoolVar(&o.yesAll, "yes-all-sessions", false, "also affect sessions that were not selected")
	f.BoolVar(&o.dryRun, "dry-run", false, "print the plan and exit")
	return cmd
}
