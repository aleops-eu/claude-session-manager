package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const stateFile = "update.json"

// State is the persisted check bookkeeping.
type State struct {
	LastCheck time.Time `json:"lastCheck"`
	Latest    string    `json:"latest"`
	Skip      string    `json:"skip"`
}

// LoadState reads toolDir/update.json; missing or corrupt gives zero.
func LoadState(toolDir string) State {
	var s State
	b, err := os.ReadFile(filepath.Join(toolDir, stateFile))
	if err != nil || json.Unmarshal(b, &s) != nil {
		return State{}
	}
	return s
}

// SaveState writes update.json atomically with mode 0600.
func SaveState(toolDir string, s State) error {
	if err := os.MkdirAll(toolDir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(toolDir, stateFile+".*.tmp")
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
	return os.Rename(tmp.Name(), filepath.Join(toolDir, stateFile))
}

// Due reports whether the last check is older than 24 h.
func (s State) Due(now time.Time) bool { return now.Sub(s.LastCheck) >= 24*time.Hour }
