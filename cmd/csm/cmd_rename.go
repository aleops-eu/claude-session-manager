package main

import (
	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/ops"
)

func (a *app) renameCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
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
			a.printf("Rename %s: '%s' -> '%s'\n", short(p.Target.ID), p.Target.Name, args[1])
			if len(p.Blockers) > 0 {
				for _, b := range p.Blockers {
					a.printf("  BLOCKED: %s\n", blockerText(b))
				}
				return &exitErr{code: exitBlocked, msg: "Blocked: nothing was changed."}
			}
			if dryRun {
				return nil
			}
			if err := ops.ApplyRename(env, p, args[1]); err != nil {
				return a.applyError(err, nil, p.Op)
			}
			a.printf("Renamed %s to %q.\n", short(p.Target.ID), args[1])
			for _, w := range p.Warnings {
				a.printf("Warning: %s\n", w)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the change and exit")
	return cmd
}
