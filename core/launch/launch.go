// Package launch builds and runs the OS commands that open a session in a
// terminal and reveal a path in the file manager.
package launch

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
)

// TerminalCommand returns the command that opens a terminal in dir running
// `claude --resume <sessionID>`. A non-empty template is split into arguments
// (single and double quotes are honoured) and {dir} / {cmd} are substituted;
// {cmd} as a whole argument expands to the separate words of the command.
// On linux a template with neither {dir} nor {cmd} is a terminal program name.
// lookPath is used to detect available terminals (windows, linux).
func TerminalCommand(goos, dir, sessionID, template string, lookPath func(string) (string, error)) (string, []string, error) {
	cmdWords := []string{"claude", "--resume", sessionID}
	if strings.TrimSpace(template) != "" {
		words, err := splitArgs(template)
		if err != nil {
			return "", nil, err
		}
		if len(words) == 0 {
			return "", nil, errors.New("empty terminal template")
		}
		if goos == "linux" && !strings.Contains(template, "{cmd}") && !strings.Contains(template, "{dir}") {
			n, a := linuxCommand(words[0], words[1:], dir, sessionID)
			return n, a, nil
		}
		var out []string
		for _, w := range words {
			if w == "{cmd}" {
				out = append(out, cmdWords...)
				continue
			}
			w = strings.ReplaceAll(w, "{dir}", dir)
			w = strings.ReplaceAll(w, "{cmd}", strings.Join(cmdWords, " "))
			out = append(out, w)
		}
		return out[0], out[1:], nil
	}
	switch goos {
	case "darwin":
		sh := "cd " + shQuote(dir) + " && claude --resume " + shQuote(sessionID)
		return "osascript", []string{
			"-e", `tell application "Terminal" to do script "` + appleScriptEscape(sh) + `"`,
			"-e", `tell application "Terminal" to activate`,
		}, nil
	case "windows":
		if lookPath != nil {
			if _, err := lookPath("wt.exe"); err == nil {
				return "wt.exe", append([]string{"-d", dir}, cmdWords...), nil
			}
		}
		return "cmd.exe", append([]string{"/c", "start", "", "/d", dir, "cmd.exe", "/k"}, cmdWords...), nil
	default:
		if lookPath != nil {
			for _, term := range []string{"x-terminal-emulator", "gnome-terminal", "konsole", "xterm"} {
				if _, err := lookPath(term); err == nil {
					n, a := linuxCommand(term, nil, dir, sessionID)
					return n, a, nil
				}
			}
		}
		return "", nil, errors.New("no terminal emulator found; set one in Settings")
	}
}

// linuxCommand runs `cd dir && exec claude --resume id` through sh inside term.
func linuxCommand(term string, termArgs []string, dir, sessionID string) (string, []string) {
	flag := "-e"
	if filepath.Base(term) == "gnome-terminal" {
		flag = "--"
	}
	script := "cd " + shQuote(dir) + " && exec claude --resume " + shQuote(sessionID)
	args := append(append([]string{}, termArgs...), flag, "sh", "-c", script)
	return term, args
}

// RevealCommand returns the command that shows path in the file manager.
func RevealCommand(goos, path string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{"-R", path}
	case "windows":
		return "explorer.exe", []string{"/select," + path}
	default:
		return "xdg-open", []string{filepath.Dir(path)}
	}
}

// Run starts the command without waiting for it to finish.
func Run(name string, args []string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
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
