package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/session"
)

func execClaude(dir string, args []string) error {
	c := exec.Command("claude", args...)
	c.Dir = dir
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

func (a *app) openCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "open <uid>",
		Short: "Resume a session with claude in its project folder",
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
			if s.Root == "" {
				return fmt.Errorf("project folder of %s is unknown", short(s.ID))
			}
			if st, err := os.Stat(s.Root); err != nil || !st.IsDir() {
				return fmt.Errorf("project folder %s is missing", s.Root)
			}
			err = a.runClaude(s.Root, []string{"--resume", s.ID})
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				return &exitErr{code: ee.ExitCode()}
			}
			return err
		},
	}
}
