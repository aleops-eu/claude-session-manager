package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/alexleyn/csm/core/update"
)

const exitUpdateAvailable = 10

func (a *app) client() *http.Client {
	if a.httpClient != nil {
		return a.httpClient
	}
	return update.NewClient(update.DefaultAllow)
}

func (a *app) exe() (string, error) {
	if a.exePath != nil {
		return a.exePath()
	}
	return defaultExePath()
}

func defaultExePath() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

func (a *app) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func stderrIsTTY() bool { return term.IsTerminal(int(os.Stderr.Fd())) }

// unavailableReason explains why rel cannot be installed, or "" if it can.
func unavailableReason(rel update.Release) string {
	if len(update.PublicKey) == 0 {
		return "this build has no release signing key"
	}
	name := update.CLIAssetName(rel.Version, runtime.GOOS, runtime.GOARCH)
	for _, n := range []string{name, "checksums.txt", "checksums.txt.sig"} {
		if _, ok := rel.Asset(n); !ok {
			return "release has no " + n
		}
	}
	return ""
}

func (a *app) updateCmd() *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Check for a new version and install it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !update.CanCheck(version) {
				a.printf("development build; updates are disabled\n")
				return nil
			}
			lt := a.latestTimeout
			if lt == 0 {
				lt = 30 * time.Second
			}
			lctx, lcancel := context.WithTimeout(cmd.Context(), lt)
			rel, err := update.Latest(lctx, a.client())
			lcancel()
			if err != nil {
				return err
			}
			st := update.LoadState(a.toolDir)
			st.LastCheck, st.Latest = a.clock(), rel.Version
			_ = update.SaveState(a.toolDir, st)
			if !update.Newer(rel.Version, version) {
				a.printf("csm is up to date (%s)\n", version)
				return nil
			}
			a.printf("Update available: %s → %s\n", version, rel.Version)
			if check {
				return &exitErr{code: exitUpdateAvailable}
			}
			if why := unavailableReason(rel); why != "" {
				a.printf("%s is available but cannot be installed automatically: %s. Download it from %s\n", rel.Version, why, rel.PageURL)
				return nil
			}
			ok, err := a.confirm("Install " + rel.Version + "?")
			if err != nil || !ok {
				return err
			}
			exe, err := a.exe()
			if err != nil {
				return err
			}
			// A fresh context: the prompt above may have taken a long time.
			ctx, cancel := context.WithTimeout(cmd.Context(), 15*time.Minute)
			defer cancel()
			if err := update.InstallCLI(ctx, a.client(), rel, version, exe, runtime.GOOS, runtime.GOARCH); err != nil {
				if errors.Is(err, update.ErrNotInstallable) {
					a.printf("%s is available but cannot be installed automatically: %v. Download it from %s\n", rel.Version, err, rel.PageURL)
					return nil
				}
				return err
			}
			a.printf("Installed %s\n", rel.Version)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only report whether an update exists (exit 10 if so)")
	return cmd
}

// maybeNotice prints the once-a-day "new version" hint to stderr.
func (a *app) maybeNotice(cmd *cobra.Command) {
	if a.errIsTTY == nil || !a.errIsTTY() || os.Getenv("CSM_NO_UPDATE_CHECK") == "1" || cmd.Name() == "update" {
		return
	}
	if f := cmd.Flags().Lookup("json"); f != nil && f.Value.String() == "true" {
		return
	}
	if !update.CanCheck(version) {
		return
	}
	now := a.clock()
	st := update.LoadState(a.toolDir)
	if !st.Due(now) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	st.LastCheck = now
	rel, err := update.Latest(ctx, a.client())
	if err == nil {
		st.Latest = rel.Version
	}
	_ = update.SaveState(a.toolDir, st)
	if err == nil && st.Skip != rel.Version && update.Newer(rel.Version, version) {
		a.eprintf("A new version of csm is available: %s (run \"csm update\")\n", rel.Version)
	}
}
