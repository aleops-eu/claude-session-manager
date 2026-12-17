package main

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/toolconfig"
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
				folders := make([]string, len(ms))
				anyForeign := false
				for i, m := range ms {
					if a.foreignBackup(m) {
						folders[i] = tildePath(m.ConfigDir)
						if name := a.backupProfile(m); name != "" {
							folders[i] = name + " (" + folders[i] + ")"
						}
						anyForeign = true
					}
				}
				tw := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
				header := "ID\tOP\tCREATED\tSTATUS"
				if anyForeign {
					header += "\tFOLDER"
				}
				fmt.Fprintln(tw, header)
				for i, m := range ms {
					status := "available"
					if m.RestoredAt != nil {
						status = "restored " + fmtTime(*m.RestoredAt)
					}
					line := fmt.Sprintf("%s\t%s\t%s\t%s", m.ID, m.Op, fmtTime(m.Created), status)
					if anyForeign {
						line += "\t" + folders[i]
					}
					fmt.Fprintln(tw, line)
				}
				return tw.Flush()
			}
			if len(args) != 1 {
				return fmt.Errorf("usage: csm restore --list | csm restore <backup-id>")
			}
			if m, err := backup.Load(a.toolDir, args[0]); err == nil && a.foreignBackup(*m) {
				msg := fmt.Sprintf("backup %s belongs to %s", m.ID, m.ConfigDir)
				if name := a.backupProfile(*m); name != "" {
					msg += fmt.Sprintf(" (profile %q); rerun with --profile %s", name, name)
				}
				return &exitErr{code: exitBlocked, msg: msg}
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

// foreignBackup reports whether m was made in another Claude folder than the
// one this run uses.
func (a *app) foreignBackup(m backup.Manifest) bool {
	return m.ConfigDir != "" && paths.SamePathKey(m.ConfigDir) != paths.SamePathKey(a.cfg.ConfigDir)
}

// backupProfile names the profile whose folder m was made in: a saved
// profile, "default" for the default folder, "" when none matches.
func (a *app) backupProfile(m backup.Manifest) string {
	key := paths.SamePathKey(m.ConfigDir)
	if tc, err := toolconfig.Load(a.toolDir); err == nil {
		for _, p := range tc.Profiles {
			if paths.SamePathKey(p.ClaudeDir) == key {
				return p.Name
			}
		}
	}
	if def, err := paths.DetectWith(""); err == nil && paths.SamePathKey(def.ConfigDir) == key {
		return "default"
	}
	return ""
}
