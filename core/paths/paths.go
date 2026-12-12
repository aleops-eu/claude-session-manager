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
// file is $CLAUDE_CONFIG_DIR/.claude.json, else ~/.claude.json.
func Detect() (Config, error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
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

// EncodeProjectDir replaces every character outside [A-Za-z0-9] with '-'.
func EncodeProjectDir(abs string) (string, error) {
	var b strings.Builder
	n := 0
	for _, r := range abs {
		n++
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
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
	child, parent = filepath.Clean(child), filepath.Clean(parent)
	if runtime.GOOS == "windows" {
		child, parent = strings.ToLower(child), strings.ToLower(parent)
	}
	if child == parent {
		return true
	}
	sep := string(filepath.Separator)
	if !strings.HasSuffix(parent, sep) {
		parent += sep
	}
	return strings.HasPrefix(child, parent)
}
