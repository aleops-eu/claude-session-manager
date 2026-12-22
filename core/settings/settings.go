// Package settings reads and writes Claude Code's session-retention settings
// and previews what a given retention period would clean up.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/alexleyn/csm/core/internal/orderedjson"
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/session"
	"github.com/alexleyn/csm/core/sharedfile"
)

// Scope selects which settings.json is addressed.
type Scope int

const (
	ScopeUser Scope = iota
	ScopeProject
)

// Supported setting keys.
const (
	KeyCleanupPeriodDays        = "cleanupPeriodDays"
	KeyDesktopCleanupPeriodDays = "desktopSessionCleanupPeriodDays"
	KeyFileCheckpointing        = "fileCheckpointingEnabled"
	// KeyRemoteControlAtStartup is "Enable Remote Control for all sessions".
	// Claude Code ignores true in project settings, so only user scope is
	// written.
	KeyRemoteControlAtStartup = "remoteControlAtStartup"
)

// File returns the settings.json path for the scope.
func File(cfg paths.Config, scope Scope, projectRoot string) string {
	if scope == ScopeProject {
		return filepath.Join(projectRoot, ".claude", "settings.json")
	}
	return cfg.SettingsFile()
}

func checkInt(key string, n int) error {
	switch key {
	case KeyCleanupPeriodDays:
		if n < 1 {
			return errors.New("cleanupPeriodDays must be a whole number ≥ 1 (0 is not allowed by Claude Code)")
		}
	case KeyDesktopCleanupPeriodDays:
		if n < 0 {
			return errors.New("desktopSessionCleanupPeriodDays must be a whole number ≥ 0")
		}
	}
	return nil
}

func validate(key string, value any, scope Scope) (json.RawMessage, error) {
	switch key {
	case KeyCleanupPeriodDays, KeyDesktopCleanupPeriodDays:
		if key == KeyDesktopCleanupPeriodDays && scope != ScopeUser {
			return nil, errors.New("desktopSessionCleanupPeriodDays can only be set in user settings")
		}
		var n int
		switch v := value.(type) {
		case int:
			n = v
		case int64:
			n = int(v)
		default:
			return nil, fmt.Errorf("%s must be a whole number", key)
		}
		if err := checkInt(key, n); err != nil {
			return nil, err
		}
		return json.RawMessage(strconv.Itoa(n)), nil
	case KeyFileCheckpointing, KeyRemoteControlAtStartup:
		if key == KeyRemoteControlAtStartup && scope != ScopeUser {
			return nil, errors.New("remoteControlAtStartup can only be set in user settings")
		}
		b, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("%s must be true or false", key)
		}
		return json.RawMessage(strconv.FormatBool(b)), nil
	}
	return nil, fmt.Errorf("unknown setting %q", key)
}

// ParseValue converts user input to the typed value Set expects, validating it.
func ParseValue(key, s string) (any, error) {
	switch key {
	case KeyCleanupPeriodDays, KeyDesktopCleanupPeriodDays:
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil, fmt.Errorf("%s must be a whole number", key)
		}
		if err := checkInt(key, n); err != nil {
			return nil, err
		}
		return n, nil
	case KeyFileCheckpointing, KeyRemoteControlAtStartup:
		if s != "true" && s != "false" {
			return nil, fmt.Errorf("%s must be true or false", key)
		}
		return s == "true", nil
	}
	return nil, fmt.Errorf("unknown setting %q", key)
}

func decode(data []byte) (orderedjson.Object, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return orderedjson.Object{}, nil
	}
	return orderedjson.Decode(data)
}

// Get returns the current value of key (int or bool for known keys). A missing
// file or key yields set=false.
func Get(path, key string) (value any, set bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	obj, err := decode(data)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", path, err)
	}
	raw, ok := obj.Get(key)
	if !ok {
		return nil, false, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, false, err
	}
	if f, isNum := v.(float64); isNum && f == float64(int(f)) {
		v = int(f)
	}
	return v, true, nil
}

// Set validates and writes one setting, keeping key order and all other keys.
// A missing file (and, for projects, its .claude directory) is created.
func Set(path, key string, value any, scope Scope) error {
	raw, err := validate(key, value, scope)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		_, werr := f.WriteString("{}\n")
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return werr
		}
	} else if !errors.Is(err, os.ErrExist) {
		return err
	} else if _, serr := os.Stat(path); errors.Is(serr, os.ErrNotExist) {
		return fmt.Errorf("%s is a symlink to a missing file; not writing", path)
	} else if serr != nil {
		return serr
	}
	return sharedfile.GuardedRewrite(path, func(old []byte) ([]byte, error) {
		obj, err := decode(old)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		obj.Set(key, raw)
		return append(orderedjson.Encode(obj, "  "), '\n'), nil
	})
}

// CleanupPreview counts sessions last modified before now-days and sums their sizes.
func CleanupPreview(sessions []session.Session, days int, now time.Time) (count int, bytes int64) {
	cutoff := now.AddDate(0, 0, -days)
	for _, s := range sessions {
		if s.Meta.Modified.Before(cutoff) {
			count++
			bytes += s.Size
		}
	}
	return
}
