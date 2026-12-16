package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/trash"
)

func (a *app) backupsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "backups", Short: "Manage backups"}
	cmd.AddCommand(a.backupsRmCmd())
	return cmd
}

func (a *app) backupsRmCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "rm <backup-id>... | rm --all",
		Short: "Move backups to the trash",
		RunE: func(_ *cobra.Command, args []string) error {
			if all == (len(args) > 0) {
				return errors.New("usage: csm backups rm <backup-id>... | csm backups rm --all")
			}
			ids := slices.Clone(args)
			if all {
				ms, err := backup.List(a.toolDir)
				if err != nil {
					return err
				}
				ids = ids[:0:0]
				for _, m := range ms {
					ids = append(ids, m.ID)
				}
				if ents, err := os.ReadDir(filepath.Join(a.toolDir, "backups")); err == nil {
					skipped := 0
					for _, e := range ents {
						if e.IsDir() && !slices.Contains(ids, e.Name()) {
							skipped++
						}
					}
					if skipped > 0 {
						a.printf("Skipped %d invalid backup folder(s).\n", skipped)
					}
				}
				if len(ids) == 0 {
					a.printf("No backups.\n")
					return nil
				}
			}
			slices.Sort(ids)
			ids = slices.Compact(ids)
			var total int64
			for _, id := range ids {
				n, err := backup.Size(a.toolDir, id)
				if err != nil {
					return fmt.Errorf("%s: %w", id, err)
				}
				total += n
			}
			a.printf("Would move %d backup(s) to the trash (%s):\n", len(ids), humanSize(total))
			for _, id := range ids {
				a.printf("  %s\n", id)
			}
			ok, err := a.confirm("Move to the trash?")
			if err != nil {
				return err
			}
			if !ok {
				a.printf("Cancelled.\n")
				return nil
			}
			move := a.trash
			if move == nil {
				move = trash.MoveToTrash
			}
			done, err := backup.Delete(a.toolDir, ids, move)
			a.printf("Moved %d backup(s) to the trash.\n", len(done))
			return err
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "delete every backup")
	return cmd
}
