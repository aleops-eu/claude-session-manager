// Package paths locates Claude Code data on disk.
package paths

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrPathTooLong is returned when an encoded project dir exceeds 200 characters.
var ErrPathTooLong = errors.New("encoded project path is longer than 200 characters")

const maxEncodedLen = 200

// Config holds the locations of Claude Code data.
type Config struct {
	ConfigDir  string
	GlobalJSON string
}

// Detect resolves CONFIG_DIR: $CLAUDE_CONFIG_DIR, else ~/.claude. The global
// file is $CLAUDE_CONFIG_DIR/.claude.json, else ~/.claude.json. A relative
// $CLAUDE_CONFIG_DIR is made absolute against the working directory.
func Detect() (Config, error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		if abs, err := filepath.Abs(d); err == nil {
			d = abs
		}
		return Config{ConfigDir: d, GlobalJSON: filepath.Join(d, ".claude.json")}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	return Config{
		ConfigDir:  filepath.Join(home, ".claude"),
		GlobalJSON: filepath.Join(home, ".claude.json"),
	}, nil
}

func (c Config) ProjectsDir() string    { return filepath.Join(c.ConfigDir, "projects") }
func (c Config) FileHistoryDir() string { return filepath.Join(c.ConfigDir, "file-history") }
func (c Config) SessionEnvDir() string  { return filepath.Join(c.ConfigDir, "session-env") }
func (c Config) SessionsDir() string    { return filepath.Join(c.ConfigDir, "sessions") }
func (c Config) HistoryFile() string    { return filepath.Join(c.ConfigDir, "history.jsonl") }
func (c Config) SettingsFile() string   { return filepath.Join(c.ConfigDir, "settings.json") }

// EncodeProjectDir mimics JavaScript str.replace(/[^a-zA-Z0-9]/g, "-"): every
// UTF-16 code unit outside [A-Za-z0-9] becomes '-' (an astral character gives
// two). The 200 limit counts UTF-16 code units.
func EncodeProjectDir(abs string) (string, error) {
	var b strings.Builder
	n := 0
	for _, r := range abs {
		units := 1
		if r > 0xFFFF {
			units = 2
		}
		n += units
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteString(strings.Repeat("-", units))
		}
	}
	if n > maxEncodedLen {
		return "", ErrPathTooLong
	}
	return b.String(), nil
}

// IsUnder reports whether child equals parent or is nested inside it, on a
// path-segment boundary. Case-insensitive on Windows.
func IsUnder(child, parent string) bool {
	return isUnder(child, parent, filepath.Separator, runtime.GOOS == "windows")
}

// isUnder is the pure comparison, parameterised by separator and case folding.
func isUnder(child, parent string, sep byte, fold bool) bool {
	child, parent = cleanSep(child, sep), cleanSep(parent, sep)
	if fold {
		child, parent = strings.ToLower(child), strings.ToLower(parent)
	}
	if child == parent {
		return true
	}
	if !strings.HasSuffix(parent, string(sep)) {
		parent += string(sep)
	}
	return strings.HasPrefix(child, parent)
}

// cleanSep lexically cleans p using sep (accepting '/' too when sep is '\\').
func cleanSep(p string, sep byte) string {
	if sep == '\\' {
		p = strings.ReplaceAll(p, "/", "\\")
	}
	s := string(sep)
	rooted := strings.HasPrefix(p, s)
	var stack []string
	for _, part := range strings.Split(p, s) {
		switch {
		case part == "" || part == ".":
		case part == "..":
			if len(stack) > 0 && stack[len(stack)-1] != ".." && !strings.HasSuffix(stack[len(stack)-1], ":") {
				stack = stack[:len(stack)-1]
			} else if !rooted {
				stack = append(stack, part)
			}
		default:
			stack = append(stack, part)
		}
	}
	out := strings.Join(stack, s)
	if rooted {
		return s + out
	}
	return out
}

// SamePathKey returns a comparison key for the file-system identity of p: an
// absolute, clean path with symlinks resolved (for a path that does not
// exist, its longest existing ancestor is resolved and the rest re-appended),
// case-folded on darwin and windows. Use it only for comparisons, never as a
// path to write back.
func SamePathKey(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	key := abs
	rest := ""
	cur := abs
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			key = filepath.Join(r, rest)
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
	key = filepath.Clean(key)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

// IsUnderFS reports whether child is parent or nested inside it on disk,
// comparing SamePathKey of both (symlinks resolved, case-insensitive where
// the platform's default file system is).
func IsUnderFS(child, parent string) bool {
	return isUnder(SamePathKey(child), SamePathKey(parent), filepath.Separator, false)
}
