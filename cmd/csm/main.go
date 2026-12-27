// Command csm is the non-interactive CLI of the Claude Code session manager.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/toolconfig"
	"github.com/alexleyn/csm/core/update"
	"github.com/alexleyn/csm/internal/appname"
)

// Exit codes.
const (
	exitOK      = 0
	exitError   = 1
	exitBlocked = 2
	exitOthers  = 3
	exitNoTTY   = 4
)

// exitErr carries an exit code (and an optional message for stderr).
type exitErr struct {
	code int
	msg  string
}

func (e *exitErr) Error() string { return e.msg }

// app holds the injectable environment of a CLI run.
type app struct {
	in        io.Reader
	out, err  io.Writer
	isTTY     func() bool
	runClaude func(dir string, args, env []string) error
	trash     func(path string) error // nil: the OS trash

	httpClient    *http.Client           // nil: update.NewClient(update.DefaultAllow)
	exePath       func() (string, error) // nil: the running binary
	now           func() time.Time       // nil: time.Now
	latestTimeout time.Duration          // 0: 30s; bounds only the release lookup
	errIsTTY      func() bool            // nil: no passive update notice

	reader     *bufio.Reader
	yes        bool
	profile    string
	profileSet bool // --profile was given

	cfg     paths.Config
	toolDir string
}

// version is set at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	a := &app{
		in: os.Stdin, out: os.Stdout, err: os.Stderr,
		isTTY: func() bool {
			return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
		},
		runClaude: execClaude,
		errIsTTY:  stderrIsTTY,
	}
	if exe, err := defaultExePath(); err == nil {
		update.CleanupOld(exe)
	}
	os.Exit(a.execute(os.Args[1:]))
}

// execute runs the root command and maps the outcome to an exit code.
func (a *app) execute(args []string) int {
	a.yes = false
	a.reader = bufio.NewReader(a.in)
	root := a.rootCmd()
	root.SetArgs(args)
	root.SetOut(a.out)
	root.SetErr(a.err)
	err := root.Execute()
	if err == nil {
		return exitOK
	}
	var ee *exitErr
	if errors.As(err, &ee) {
		if ee.msg != "" {
			fmt.Fprintln(a.err, ee.msg)
		}
		return ee.code
	}
	fmt.Fprintln(a.err, "Error:", err)
	return exitError
}

func (a *app) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:               appname.Name,
		Short:             "Manage Claude Code sessions",
		Version:           version,
		SilenceUsage:      true,
		SilenceErrors:     true,
		PersistentPostRun: func(cmd *cobra.Command, _ []string) { a.maybeNotice(cmd) },
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			td, err := appname.ToolDir()
			if err != nil {
				return err
			}
			tc, tcErr := toolconfig.Load(td)
			var cfg paths.Config
			a.profileSet = cmd.Flags().Changed("profile")
			switch {
			case a.profileSet:
				if tcErr != nil {
					return tcErr
				}
				dir := ""
				if !strings.EqualFold(a.profile, "default") {
					d, ok := tc.ProfileDir(a.profile)
					if !ok {
						return &exitErr{code: exitBlocked, msg: "unknown profile: " + a.profile}
					}
					dir = d
				}
				cfg, err = paths.DetectWith(dir)
			case os.Getenv("CLAUDE_CONFIG_DIR") != "" || tcErr != nil:
				cfg, err = paths.Detect()
			default:
				cfg, err = paths.DetectWith(tc.ActiveDir())
			}
			if err != nil {
				return err
			}
			a.cfg, a.toolDir = cfg, td
			if tcErr == nil {
				if days := tc.EffectiveBackupDays(); days > 0 {
					_ = backup.Prune(td, days)
				}
			}
			return nil
		},
	}
	root.PersistentFlags().BoolVarP(&a.yes, "yes", "y", false, "skip the confirmation prompt (never implies --yes-all-sessions)")
	root.PersistentFlags().StringVar(&a.profile, "profile", "", "use the named profile for this run (default: the default folder)")
	root.AddCommand(a.profileCmd(), a.listCmd(), a.showCmd(), a.renameCmd(), a.rmCmd(), a.mvCmd(), a.mvSessionCmd(), a.openCmd(), a.configCmd(), a.restoreCmd(), a.backupsCmd(), a.updateCmd())
	return root
}

func (a *app) scan() ([]session.Session, error) {
	return session.Scan(a.cfg, session.FolderCacheDir(filepath.Join(a.toolDir, "cache"), a.cfg))
}

func (a *app) loadEnv() (ops.Env, error) {
	ss, err := a.scan()
	if err != nil {
		return ops.Env{}, err
	}
	return ops.Env{Cfg: a.cfg, ToolDir: a.toolDir, Sessions: ss}, nil
}

// resolve maps uid prefixes (or <folder>/<uid>) to session Keys.
func resolve(env ops.Env, uids []string) ([]string, error) {
	ids := make([]string, len(uids))
	for i, u := range uids {
		s, err := session.FindByPrefix(env.Sessions, u)
		if err != nil {
			return nil, err
		}
		ids[i] = s.Key()
	}
	return ids, nil
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func home() string { h, _ := os.UserHomeDir(); return h }

func tildePath(p string) string {
	h := home()
	if h != "" && (p == h || strings.HasPrefix(p, h+string(filepath.Separator))) {
		return "~" + p[len(h):]
	}
	return p
}

func humanSize(n int64) string {
	const k = 1024
	switch {
	case n >= k*k*k:
		return fmt.Sprintf("%.1fG", float64(n)/(k*k*k))
	case n >= k*k:
		return fmt.Sprintf("%.1fM", float64(n)/(k*k))
	case n >= k:
		return fmt.Sprintf("%.1fK", float64(n)/k)
	}
	return fmt.Sprintf("%dB", n)
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}

// mutOpts are the flags shared by the mutating commands.
type mutOpts struct {
	yesAll, dryRun, includeMemory bool
}

func (a *app) eprintf(f string, args ...any) { fmt.Fprintf(a.err, f, args...) }

func (a *app) printf(f string, args ...any) { fmt.Fprintf(a.out, f, args...) }

func (a *app) printPlan(p ops.Plan) {
	a.printf("Plan: %s\n", p.Op)
	if p.Root != "" {
		a.printf("  Folder:  %s\n", tildePath(p.Root))
	}
	if p.NewRoot != "" {
		a.printf("  New:     %s\n", tildePath(p.NewRoot))
	}
	if p.BackupID != "" {
		a.printf("  Backup:  %s\n", p.BackupID)
	}
	if len(p.Affected) > 0 {
		a.printf("  Sessions:\n")
	}
	for _, x := range p.Affected {
		mark := " "
		if !x.Locked {
			mark = "+"
		}
		line := fmt.Sprintf("   %s %s  %s", mark, short(x.Session.ID), sessionLabel(x.Session))
		if x.NewRoot != "" && x.NewRoot != x.Session.Root {
			// Without a common folder above, each line names its own.
			if p.Root == "" {
				line += "  " + tildePath(x.Session.Root)
			}
			line += "  -> " + tildePath(x.NewRoot)
		}
		a.printf("%s\n", line)
	}
	for _, x := range p.Affected {
		if !x.Locked {
			a.printf("  (+ = also affected, not selected)\n")
			break
		}
	}
	if p.MemoryDeletable {
		a.printf("  Project memory can also be deleted (--include-memory).\n")
	}
	for _, w := range p.Warnings {
		a.printf("  Warning: %s\n", w)
	}
	for _, b := range p.Blockers {
		a.printf("  BLOCKED: %s\n", blockerText(b))
	}
}

func blockerText(b ops.Blocker) string {
	if b.SessionID == "" {
		return b.Reason
	}
	return short(b.SessionID) + ": " + b.Reason
}

func sessionLabel(s session.Session) string {
	if s.Name != "" {
		return s.Name
	}
	if s.Meta.FirstPrompt != "" {
		return oneLine(s.Meta.FirstPrompt, 40)
	}
	return "(no name)"
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}

// others returns the affected sessions that were not explicitly selected
// (neither by the plan nor by the user on the command line).
func others(p ops.Plan, selected map[string]bool) []ops.Affected {
	var out []ops.Affected
	for _, x := range p.Affected {
		if !x.Locked && !selected[x.Session.Key()] && !selected[x.Session.ID] {
			out = append(out, x)
		}
	}
	return out
}

func consentFor(p ops.Plan, o mutOpts) ops.Consent {
	c := ops.Consent{Sessions: map[string]bool{}, IncludeMemory: o.includeMemory}
	for _, x := range p.Affected {
		c.Sessions[x.Session.Key()] = true
	}
	return c
}

// gate checks blockers and consent for all plans, printing them first.
// It returns nil when the plans may be confirmed and applied.
func (a *app) gate(plans []ops.Plan, o mutOpts, selected map[string]bool) error {
	blocked := false
	for _, p := range plans {
		a.printPlan(p)
		if len(p.Blockers) > 0 {
			blocked = true
		}
	}
	if blocked {
		return &exitErr{code: exitBlocked, msg: "Blocked: nothing was changed."}
	}
	if o.dryRun {
		return &exitErr{code: exitOK}
	}
	if !o.yesAll {
		var lines []string
		for _, p := range plans {
			for _, x := range others(p, selected) {
				lines = append(lines, fmt.Sprintf("  %s  %s  (%s)", short(x.Session.ID), sessionLabel(x.Session), tildePath(x.Session.Root)))
			}
		}
		if len(lines) > 0 {
			return &exitErr{code: exitOthers, msg: "Other sessions would be affected:\n" + strings.Join(lines, "\n") +
				"\nRe-run with --yes-all-sessions to include them."}
		}
	}
	return nil
}

// confirm asks [y/N]; returns false when the user declines.
func (a *app) confirm(question string) (bool, error) {
	if a.yes {
		return true, nil
	}
	if !a.isTTY() {
		return false, &exitErr{code: exitNoTTY, msg: "Not a terminal: pass --yes to confirm."}
	}
	a.printf("%s [y/N] ", question)
	line, _ := a.reader.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes", nil
}

func (a *app) report(m *backup.Manifest, p ops.Plan) {
	if m != nil {
		a.printf("Done. Backup: %s (undo with: csm restore %s)\n", m.ID, m.ID)
	} else {
		a.printf("Done.\n")
	}
	for _, w := range p.Warnings {
		a.printf("Warning: %s\n", w)
	}
	if m != nil {
		for _, w := range m.Warnings {
			a.printf("Warning: %s\n", w)
		}
	}
}

// runPlans gates, confirms and applies each plan separately.
func (a *app) runPlans(plans []ops.Plan, o mutOpts, ids []string, apply func(ops.Plan, ops.Consent) (*backup.Manifest, error)) error {
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	if err := a.gate(plans, o, selected); err != nil {
		return err
	}
	for _, p := range plans {
		ok, err := a.confirm(fmt.Sprintf("Apply %s?", p.Op))
		if err != nil {
			return err
		}
		if !ok {
			a.printf("Cancelled.\n")
			return nil
		}
		m, err := apply(p, consentFor(p, o))
		if err != nil {
			return a.applyError(err, m, p.Op)
		}
		a.report(m, p)
	}
	return nil
}

// applyError maps an apply failure to an exit code and message. Whenever a
// backup was made it is named: with a restore hint, except after a failed
// move or move-session rollback, whose backup only holds the original Claude files.
func (a *app) applyError(err error, m *backup.Manifest, op string) error {
	id := ""
	if m != nil {
		id = m.ID
		if m.Op != "" {
			op = m.Op
		}
	}
	var rb *ops.RollbackError
	isRB := errors.As(err, &rb)
	if isRB && id == "" {
		id = rb.BackupID
	}
	hint := ""
	switch {
	case id == "":
	case isRB && (op == "move" || op == "restore-move" || op == "move-session"):
		hint = fmt.Sprintf("\nOriginal Claude files are in %s; see manifest.json there.",
			filepath.Join(a.toolDir, "backups", id, "files"))
	default:
		hint = fmt.Sprintf("\nBackup: %s. To recover run: csm restore %s", id, id)
	}
	switch {
	case isRB:
		return &exitErr{code: exitError, msg: "Error: " + err.Error() + hint}
	case errors.Is(err, ops.ErrBlocked):
		return &exitErr{code: exitBlocked, msg: "Blocked: " + err.Error() + hint}
	case errors.Is(err, ops.ErrConsentMissing):
		return &exitErr{code: exitOthers, msg: err.Error() + hint}
	case hint != "":
		return &exitErr{code: exitError, msg: "Error: " + err.Error() + hint}
	}
	return err
}
