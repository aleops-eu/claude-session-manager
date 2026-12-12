package main

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
)

func (a *app) restoreCmd() *cobra.Command {
	var list bool
	var o mutOpts
	cmd := &cobra.Command{
		Use:   "restore --list | restore <backup-id>",
		Short: "List backups or undo an operation",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if list {
				ms, err := backup.List(a.toolDir)
				if err != nil {
					return err
				}
				if len(ms) == 0 {
					a.printf("No backups.\n")
					return nil
				}
				tw := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "ID\tOP\tCREATED\tSTATUS")
				for _, m := range ms {
					status := "available"
					if m.RestoredAt != nil {
						status = "restored " + fmtTime(*m.RestoredAt)
					}
					fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", m.ID, m.Op, fmtTime(m.Created), status)
				}
				return tw.Flush()
			}
			if len(args) != 1 {
				return fmt.Errorf("usage: csm restore --list | csm restore <backup-id>")
			}
			env, err := a.loadEnv()
			if err != nil {
				return err
			}
			p, err := ops.PlanRestore(env, args[0])
			if err != nil {
				return err
			}
			// Sessions that appeared in a moved folder since the move are
			// not covered by the backup: they need --yes-all-sessions.
			if err := a.gate([]ops.Plan{p}, o, nil); err != nil {
				return err
			}
			ok, err := a.confirm("Restore this backup?")
			if err != nil {
				return err
			}
			if !ok {
				a.printf("Cancelled.\n")
				return nil
			}
			if err := ops.ApplyRestore(env, p, consentFor(p, o)); err != nil {
				return a.applyError(err, nil, p.Op)
			}
			a.report(nil, p)
			return nil
		},
	}
	cmd.Flags().BoolVar(&list, "list", false, "list backups")
	cmd.Flags().BoolVar(&o.yesAll, "yes-all-sessions", false, "also move back sessions started in the moved folder since")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "print the plan and exit")
	return cmd
}
