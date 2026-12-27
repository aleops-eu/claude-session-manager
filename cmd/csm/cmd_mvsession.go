package main

import (
	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/ops"
)

func (a *app) mvSessionCmd() *cobra.Command {
	var o mutOpts
	cmd := &cobra.Command{
		Use:   "mv-session <uid>... <folder>",
		Short: "Move sessions to another folder without moving project files",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			env, err := a.loadEnv()
			if err != nil {
				return err
			}
			last := len(args) - 1
			ids, err := resolve(env, args[:last])
			if err != nil {
				return err
			}
			p, err := ops.PlanMoveSession(env, ids, args[last])
			if err != nil {
				return err
			}
			// Every affected session was selected, so there is no
			// --yes-all-sessions here.
			if err := a.gate([]ops.Plan{p}, o, nil); err != nil {
				return err
			}
			ok, err := a.confirm("Apply move-session?")
			if err != nil {
				return err
			}
			if !ok {
				a.printf("Cancelled.\n")
				return nil
			}
			m, err := ops.ApplyMoveSession(env, p)
			if err != nil {
				return a.applyError(err, m, p.Op)
			}
			a.printf("Moved %d session(s) to %s. Backup: %s\n", len(p.Affected), tildePath(p.NewRoot), m.ID)
			for _, w := range append(p.Warnings, m.Warnings...) {
				a.printf("Warning: %s\n", w)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "print the plan and exit")
	return cmd
}
