// Package toolconfig stores the tool's own settings (not Claude's).
package toolconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const fileName = "settings.json"

// Config is the tool's user settings. Language is "", "en" or "ru". Terminal
// is empty for the OS default, else a command template with {dir} and {cmd}.
type Config struct {
	// ClaudeDir is the legacy single folder; Load migrates it into a profile.
	ClaudeDir string `json:"claudeDir,omitempty"`
	// Profiles are named Claude folders; ActiveProfile names the one in use
	// ("" or an unknown name means the default folder).
	Profiles      []Profile `json:"profiles,omitempty"`
	ActiveProfile string    `json:"activeProfile,omitempty"`
	Language      string    `json:"language"`
	Terminal      string    `json:"terminal"`
	// BackupDays is how long backups are kept: nil means the default (30),
	// 0 means keep forever.
	BackupDays *int `json:"backupDays,omitempty"`
	// AutoUpdateCheck turns the GUI's automatic update check on or off; nil
	// means on.
	AutoUpdateCheck *bool `json:"autoUpdateCheck,omitempty"`
}

// UpdateCheckEnabled reports whether automatic update checks are on.
func (c Config) UpdateCheckEnabled() bool {
	return c.AutoUpdateCheck == nil || *c.AutoUpdateCheck
}

const (
	defaultBackupDays = 30
	maxBackupDays     = 36500
)

// EffectiveBackupDays returns the retention in days (0 = keep forever).
func (c Config) EffectiveBackupDays() int {
	if c.BackupDays == nil || *c.BackupDays < 0 {
		return defaultBackupDays
	}
	if *c.BackupDays > maxBackupDays {
		// An out-of-range hand-edited value must never delete anything.
		return 0
	}
	return *c.BackupDays
}

// ValidateBackupDays rejects retention values outside 0-36500 days.
func ValidateBackupDays(n int) error {
	if n < 0 || n > maxBackupDays {
		return fmt.Errorf("backup retention must be 0-%d days: %d", maxBackupDays, n)
	}
	return nil
}

// Load reads toolDir/settings.json; a missing file gives the zero Config.
func Load(toolDir string) (Config, error) {
	var c Config
	b, err := os.ReadFile(filepath.Join(toolDir, fileName))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	c.migrate()
	return c, nil
}

// Save writes toolDir/settings.json atomically with mode 0600.
func Save(toolDir string, c Config) error {
	if err := os.MkdirAll(toolDir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(toolDir, fileName+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(toolDir, fileName))
}
