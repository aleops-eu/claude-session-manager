package main

import (
	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/ops"
)

func (a *app) renameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rename <uid> <name>",
		Short: "Rename a session",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			env, err := a.loadEnv()
			if err != nil {
				return err
			}
			ids, err := resolve(env, args[:1])
			if err != nil {
				return err
			}
			p, err := ops.PlanRename(env, ids[0], args[1])
			if err != nil {
				return err
			}
			if len(p.Blockers) > 0 {
				a.printPlan(p)
				return &exitErr{code: exitBlocked, msg: "Blocked: nothing was changed."}
			}
			if err := ops.ApplyRename(env, p, args[1]); err != nil {
				return applyError(err)
			}
			a.printf("Renamed %s to %q.\n", short(ids[0]), args[1])
			for _, w := range p.Warnings {
				a.printf("Warning: %s\n", w)
			}
			return nil
		},
	}
}
