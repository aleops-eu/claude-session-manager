package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/toolconfig"
)

// profileErr maps validation errors to exit code 2.
func profileErr(err error) error {
	for _, e := range []error{toolconfig.ErrProfileNotFound, toolconfig.ErrProfileExists,
		toolconfig.ErrInvalidProfileName, toolconfig.ErrDuplicateFolder, toolconfig.ErrFolderMissing} {
		if errors.Is(err, e) {
			return &exitErr{code: exitBlocked, msg: err.Error()}
		}
	}
	return err
}

// mutateProfiles runs Load, fn and Save on the tool settings.
func (a *app) mutateProfiles(fn func(*toolconfig.Config) error) error {
	tc, err := toolconfig.Load(a.toolDir)
	if err != nil {
		return err
	}
	if err := fn(&tc); err != nil {
		return profileErr(err)
	}
	return toolconfig.Save(a.toolDir, tc)
}

func (a *app) profileCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "profile", Short: "Manage Claude folder profiles"}
	cmd.AddCommand(a.profileListCmd(), a.profileUseCmd(), a.profileAddCmd(), a.profileRenameCmd(), a.profileRmCmd())
	return cmd
}

func (a *app) profileListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List profiles",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			tc, err := toolconfig.Load(a.toolDir)
			if err != nil {
				return err
			}
			def, err := paths.DetectWith("")
			if err != nil {
				return err
			}
			envDir := ""
			if !a.profileSet {
				envDir = os.Getenv("CLAUDE_CONFIG_DIR")
			}
			if asJSON {
				ps := tc.Profiles
				if ps == nil {
					ps = []toolconfig.Profile{}
				}
				m := map[string]any{"active": tc.ActiveProfile, "profiles": ps, "defaultDir": def.ConfigDir}
				if envDir != "" {
					m["envOverride"] = envDir
				}
				b, err := json.MarshalIndent(m, "", "  ")
				if err != nil {
					return err
				}
				a.printf("%s\n", b)
				return nil
			}
			mark := func(on bool) string {
				if on {
					return "* "
				}
				return "  "
			}
			activeDefault := tc.ActiveDir() == ""
			a.printf("%sdefault\t%s\n", mark(activeDefault), def.ConfigDir)
			for _, p := range tc.Profiles {
				a.printf("%s%s\t%s\n", mark(!activeDefault && p.Name == tc.ActiveProfile), p.Name, p.ClaudeDir)
			}
			if envDir != "" {
				a.printf("(CLAUDE_CONFIG_DIR is set: %s is used in this shell)\n", envDir)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	return cmd
}

func (a *app) profileUseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "use <name>",
		Short: "Switch the active profile (default for the default folder)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			name := args[0]
			if strings.EqualFold(name, "default") {
				name = ""
			}
			stored := "default"
			if err := a.mutateProfiles(func(c *toolconfig.Config) error {
				if err := c.UseProfile(name); err != nil {
					return err
				}
				if c.ActiveProfile != "" {
					stored = c.ActiveProfile
				}
				return nil
			}); err != nil {
				return err
			}
			a.printf("Active profile: %s\n", stored)
			return nil
		},
	}
}

func (a *app) profileAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add <name> <dir>",
		Short: "Add a profile for a Claude folder",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			dir, err := filepath.Abs(args[1])
			if err != nil {
				return err
			}
			if err := a.mutateProfiles(func(c *toolconfig.Config) error { return c.AddProfile(args[0], dir) }); err != nil {
				return err
			}
			a.printf("Added profile %s: %s\n", args[0], dir)
			return nil
		},
	}
}

func (a *app) profileRenameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rename <old> <new>",
		Short: "Rename a profile",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := a.mutateProfiles(func(c *toolconfig.Config) error { return c.RenameProfile(args[0], args[1]) }); err != nil {
				return err
			}
			a.printf("Renamed %s to %s\n", args[0], args[1])
			return nil
		},
	}
}

func (a *app) profileRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <name>",
		Short: "Remove a profile (its folder is kept)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := a.mutateProfiles(func(c *toolconfig.Config) error { return c.RemoveProfile(args[0]) }); err != nil {
				return err
			}
			a.printf("Removed profile %s (its folder was kept).\n", args[0])
			return nil
		},
	}
}
