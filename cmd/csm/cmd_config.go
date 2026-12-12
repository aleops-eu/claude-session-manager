package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/settings"
)

func (a *app) settingsPath(project string) (string, settings.Scope, error) {
	if project == "" {
		return settings.File(a.cfg, settings.ScopeUser, ""), settings.ScopeUser, nil
	}
	abs, err := filepath.Abs(project)
	if err != nil {
		return "", 0, err
	}
	return settings.File(a.cfg, settings.ScopeProject, abs), settings.ScopeProject, nil
}

func (a *app) configCmd() *cobra.Command {
	var project string
	cmd := &cobra.Command{Use: "config", Short: "Read and change session retention settings"}
	cmd.PersistentFlags().StringVar(&project, "project", "", "use the project's .claude/settings.json instead of the user file")

	cmd.AddCommand(&cobra.Command{
		Use: "get <key>", Short: "Print a setting", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			path, _, err := a.settingsPath(project)
			if err != nil {
				return err
			}
			v, set, err := settings.Get(path, args[0])
			if err != nil {
				return err
			}
			if !set {
				a.printf("(not set)\n")
				return nil
			}
			a.printf("%v\n", v)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use: "set <key> <value>", Short: "Change a setting", Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			v, err := settings.ParseValue(args[0], args[1])
			if err != nil {
				return err
			}
			path, scope, err := a.settingsPath(project)
			if err != nil {
				return err
			}
			if err := settings.Set(path, args[0], v, scope); err != nil {
				return err
			}
			a.printf("%s = %v (%s)\n", args[0], v, path)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use: "preview <days>", Short: "Show what a cleanup period would delete", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			days, err := strconv.Atoi(args[0])
			if err != nil || days < 1 {
				return fmt.Errorf("days must be a whole number >= 1")
			}
			ss, err := a.scan()
			if err != nil {
				return err
			}
			n, size := settings.CleanupPreview(ss, days, time.Now())
			a.printf("With a %d-day period, %d session(s) (%s) would be cleaned up.\n", days, n, humanSize(size))
			return nil
		},
	})
	return cmd
}
