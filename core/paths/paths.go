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
	// Explicit is true when the location came from an override or
	// $CLAUDE_CONFIG_DIR rather than the ~/.claude default.
	Explicit bool
}

// Detect resolves CONFIG_DIR: $CLAUDE_CONFIG_DIR, else ~/.claude. The global
// file is $CLAUDE_CONFIG_DIR/.claude.json, else ~/.claude.json. A relative
// $CLAUDE_CONFIG_DIR is made absolute against the working directory.
func Detect() (Config, error) { return DetectWith("") }

// DetectWith is Detect with a non-empty override taking precedence over
// $CLAUDE_CONFIG_DIR. An override naming the default ~/.claude folder (in any
// spelling: trailing slash, symlink, case on case-insensitive systems) gives
// the default config, so launches don't set CLAUDE_CONFIG_DIR and the global
// file stays ~/.claude.json. $CLAUDE_CONFIG_DIR itself is honoured as-is, as
// Claude does.
func DetectWith(override string) (Config, error) {
	home, homeErr := os.UserHomeDir()
	def := func() Config {
		return Config{
			ConfigDir:  filepath.Join(home, ".claude"),
			GlobalJSON: filepath.Join(home, ".claude.json"),
		}
	}
	if override != "" && homeErr == nil && SamePathKey(override) == SamePathKey(filepath.Join(home, ".claude")) {
		return def(), nil
	}
	d := override
	if d == "" {
		d = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	if d != "" {
		if abs, err := filepath.Abs(d); err == nil {
			d = abs
		}
		return Config{ConfigDir: d, GlobalJSON: filepath.Join(d, ".claude.json"), Explicit: true}, nil
	}
	if homeErr != nil {
		return Config{}, homeErr
	}
	return def(), nil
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

// looksWindows reports whether s is a Windows absolute path (drive letter or
// UNC). Such strings are never absolute on Unix, so recorded Windows paths
// can be handled on any OS.
func looksWindows(s string) bool {
	if strings.HasPrefix(s, `\\`) {
		return true
	}
	return len(s) >= 2 && s[1] == ':' && ((s[0] >= 'a' && s[0] <= 'z') || (s[0] >= 'A' && s[0] <= 'Z'))
}

func windowsStyle(strs ...string) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	for _, s := range strs {
		if looksWindows(s) {
			return true
		}
	}
	return false
}

// SwapPrefix replaces the leading oldRoot of the recorded path p with newRoot
// when p equals oldRoot or is inside it (lexically, on the exact spelling;
// for Windows paths '/' and '\' are equivalent and case is ignored). The part
// of p after the prefix is kept byte for byte. For Windows paths the new
// prefix takes the separator style of p: all '/' gives '/', all '\' gives '\'.
func SwapPrefix(p, oldRoot, newRoot string) (string, bool) {
	win := windowsStyle(p, oldRoot)
	isSep := func(c byte) bool { return c == '/' || (win && c == '\\') }
	trim := func(s string) string {
		for len(s) > 0 && isSep(s[len(s)-1]) {
			s = s[:len(s)-1]
		}
		return s
	}
	oldTrim, newTrim := trim(oldRoot), trim(newRoot)
	if len(p) < len(oldTrim) {
		return p, false
	}
	for i := 0; i < len(oldTrim); i++ {
		a, b := p[i], oldTrim[i]
		if isSep(a) && isSep(b) {
			continue
		}
		if win {
			a, b = lowerASCII(a), lowerASCII(b)
		}
		if a != b {
			return p, false
		}
	}
	rest := p[len(oldTrim):]
	if rest != "" && !isSep(rest[0]) {
		return p, false
	}
	if trim(rest) == "" {
		rest = ""
	}
	np := newTrim + rest
	if rest == "" && (newTrim == "" || newTrim[len(newTrim)-1] == ':') {
		np = newRoot // a root such as "/" or `D:\`
	}
	if win {
		hasF, hasB := strings.Contains(p, "/"), strings.Contains(p, `\`)
		head := len(np) - len(rest)
		switch {
		case hasF && !hasB:
			np = strings.ReplaceAll(np[:head], `\`, "/") + rest
		case hasB && !hasF:
			np = strings.ReplaceAll(np[:head], "/", `\`) + rest
		}
	}
	return np, true
}

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// LexicalKey returns a comparison key for a recorded path string: trailing
// separators removed; for Windows paths '\' becomes '/' and case is folded.
func LexicalKey(p string) string {
	if windowsStyle(p) {
		p = strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	}
	for len(p) > 1 && strings.HasSuffix(p, "/") && !strings.HasSuffix(p, ":/") {
		p = p[:len(p)-1]
	}
	return p
}
