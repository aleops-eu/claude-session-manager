// Package launch builds and runs the OS commands that open a session in a
// terminal and reveal a path in the file manager.
package launch

import (
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Command is a process to start: program, arguments and working directory
// (empty Dir means inherit).
type Command struct {
	Name string
	Args []string
	Dir  string
	// Env holds extra KEY=VALUE entries added to the inherited environment.
	Env []string
}

// TerminalCommand returns the command that opens a terminal in dir running
// `claude --resume <sessionID>`. A non-empty template is split into arguments
// (single and double quotes are honoured) and {dir} / {cmd} are substituted
// in a single pass; {cmd} as a whole argument expands to the separate words of
// the command, inside a larger argument to their shell-quoted joined form.
// With a configDir (except on windows) the command is prefixed with
// `env CLAUDE_CONFIG_DIR=<dir>`. On linux a template with neither {dir} nor {cmd} is a terminal
// program name. A non-empty configDir is passed to claude as CLAUDE_CONFIG_DIR.
// lookPath is used to detect available terminals (windows, linux).
func TerminalCommand(goos, dir, sessionID, template, configDir string, lookPath func(string) (string, error)) (Command, error) {
	return terminalCommand(goos, dir, sessionID, template, configDir, lookPath, nil)
}

// TerminalCommandRemote is TerminalCommand with Remote Control turned on for
// the resumed session (claude --resume <id> --remote-control).
func TerminalCommandRemote(goos, dir, sessionID, template, configDir string, lookPath func(string) (string, error)) (Command, error) {
	return terminalCommand(goos, dir, sessionID, template, configDir, lookPath, []string{"--remote-control"})
}

// extra holds fixed flags appended after the session id; they must need no
// quoting.
func terminalCommand(goos, dir, sessionID, template, configDir string, lookPath func(string) (string, error), extra []string) (Command, error) {
	if !uuidRe.MatchString(sessionID) {
		return Command{}, errors.New("invalid session id")
	}
	cmdWords := append([]string{"claude", "--resume", sessionID}, extra...)
	tail := ""
	for _, e := range extra {
		tail += " " + e
	}
	var env []string
	if configDir != "" {
		env = []string{"CLAUDE_CONFIG_DIR=" + configDir}
	}
	// A template's {cmd} carries the folder itself: terminals that hand the
	// command to an already running instance drop our environment. Windows has
	// no `env`, so there Command.Env alone carries it.
	tmplWords := cmdWords
	if configDir != "" && goos != "windows" {
		tmplWords = append([]string{"env", "CLAUDE_CONFIG_DIR=" + configDir}, cmdWords...)
	}
	if strings.TrimSpace(template) != "" {
		words, err := splitArgs(template)
		if err != nil {
			return Command{}, err
		}
		if len(words) == 0 {
			return Command{}, errors.New("empty terminal template")
		}
		if goos == "linux" && !strings.Contains(template, "{cmd}") && !strings.Contains(template, "{dir}") {
			c := linuxCommand(words[0], words[1:], dir, sessionID, configDir, tail)
			c.Env = env
			return c, nil
		}
		joined := make([]string, len(tmplWords))
		for i, w := range tmplWords {
			joined[i] = shQuote(w)
		}
		repl := strings.NewReplacer("{dir}", dir, "{cmd}", strings.Join(joined, " "))
		var out []string
		for _, w := range words {
			if w == "{cmd}" {
				out = append(out, tmplWords...)
				continue
			}
			out = append(out, repl.Replace(w))
		}
		return Command{Name: out[0], Args: out[1:], Dir: dir, Env: env}, nil
	}
	switch goos {
	case "darwin":
		sh := "cd -- " + shQuote(dir) + " && "
		if configDir != "" {
			sh += "CLAUDE_CONFIG_DIR=" + shQuote(configDir) + " "
		}
		sh += "claude --resume " + shQuote(sessionID) + tail
		return Command{Name: "osascript", Args: []string{
			"-e", `tell application "Terminal" to do script "` + appleScriptEscape(sh) + `"`,
			"-e", `tell application "Terminal" to activate`,
		}}, nil
	case "windows":
		if lookPath != nil && configDir == "" {
			if _, err := lookPath("wt.exe"); err == nil {
				// wt.exe treats ';' as its command separator, so escape it in the dir.
				wtDir := strings.ReplaceAll(dir, ";", `\;`)
				args := append([]string{"-d", wtDir, "cmd.exe", "/k"}, cmdWords...)
				return Command{Name: "wt.exe", Args: args, Dir: dir}, nil
			}
		}
		// With a config folder wt.exe is skipped: start hands its environment on,
		// a running Windows Terminal does not.
		// The directory goes through Command.Dir, never through cmd.exe's parser.
		return Command{Name: "cmd.exe", Args: append([]string{"/c", "start", "", "cmd.exe", "/k"}, cmdWords...), Dir: dir, Env: env}, nil
	default:
		if lookPath != nil {
			for _, term := range []string{"x-terminal-emulator", "gnome-terminal", "konsole", "xterm"} {
				if _, err := lookPath(term); err == nil {
					return linuxCommand(term, nil, dir, sessionID, configDir, tail), nil
				}
			}
		}
		return Command{}, errors.New("no terminal emulator found; set one in Settings")
	}
}

// linuxCommand runs `cd -- dir && exec claude --resume id` through sh inside term.
func linuxCommand(term string, termArgs []string, dir, sessionID, configDir, tail string) Command {
	flag := "-e"
	if filepath.Base(term) == "gnome-terminal" {
		flag = "--"
	}
	script := "cd -- " + shQuote(dir) + " && exec "
	if configDir != "" {
		script += "env CLAUDE_CONFIG_DIR=" + shQuote(configDir) + " "
	}
	script += "claude --resume " + shQuote(sessionID) + tail
	args := append(append([]string{}, termArgs...), flag, "sh", "-c", script)
	return Command{Name: term, Args: args}
}

// RevealCommand returns the command that shows path in the file manager.
func RevealCommand(goos, path string) Command {
	switch goos {
	case "darwin":
		return Command{Name: "open", Args: []string{"-R", path}}
	case "windows":
		return Command{Name: "explorer.exe", Args: []string{"/select," + path}}
	default:
		return Command{Name: "xdg-open", Args: []string{slashDir(path)}}
	}
}

// Run starts the command without waiting for it to finish.
func Run(c Command) error {
	cmd := exec.Command(c.Name, c.Args...)
	cmd.Dir = c.Dir
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	prepare(cmd, c)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// explorerCmdLine builds the raw command line for explorer.exe so that
// `/select,<path>` keeps its path quoted the way explorer expects. It returns
// "" when c is not an explorer /select invocation.
func explorerCmdLine(c Command) string {
	if c.Name != "explorer.exe" || len(c.Args) != 1 || !strings.HasPrefix(c.Args[0], "/select,") {
		return ""
	}
	return `explorer.exe /select,"` + strings.TrimPrefix(c.Args[0], "/select,") + `"`
}

func shQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_@%+=:,./-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func appleScriptEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// splitArgs splits s on whitespace, honouring single and double quotes.
func splitArgs(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	var quote rune
	has := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, has = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote in terminal template")
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out, nil
}

// slashDir returns the parent of a slash-separated (non-Windows) path,
// independent of the host OS the code runs on.
func slashDir(p string) string { return path.Dir(p) }
