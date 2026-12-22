package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/session"
)

func (a *app) showCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <uid>",
		Short: "Show session details",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			ss, err := a.scan()
			if err != nil {
				return err
			}
			s, err := session.FindByPrefix(ss, args[0])
			if err != nil {
				return err
			}
			status := "idle"
			if s.Running {
				status = fmt.Sprintf("running (pid %d)", s.PID)
			}
			root := tildePath(s.Root)
			if s.RootMissing {
				root += " (missing)"
			}
			a.printf("ID:        %s\n", s.ID)
			a.printf("Name:      %s\n", s.Name)
			a.printf("Status:    %s\n", status)
			a.printf("Folder:    %s\n", root)
			a.printf("Models:    %s\n", strings.Join(s.Meta.Models, ", "))
			a.printf("Branch:    %s\n", s.Meta.GitBranch)
			a.printf("Created:   %s\n", fmtTime(s.Meta.Created))
			a.printf("Modified:  %s\n", fmtTime(s.Meta.Modified))
			a.printf("Messages:  %d\n", s.Meta.Messages)
			a.printf("Size:      %s\n", humanSize(s.Size))
			a.printf("File:      %s\n", s.File)
			if s.Meta.RemoteURL != "" {
				a.printf("Remote:    %s\n", s.Meta.RemoteURL)
			} else if s.Meta.RemoteSession != "" {
				a.printf("Remote:    %s\n", s.Meta.RemoteSession)
			}
			if s.Meta.FirstPrompt != "" {
				a.printf("Prompt:    %s\n", oneLine(s.Meta.FirstPrompt, 200))
			}
			return nil
		},
	}
}
