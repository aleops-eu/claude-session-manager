package session

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/alexleyn/csm/core/paths"
)

// RunningSessions maps sessionID to pid for live processes listed in sessions/*.json.
func RunningSessions(cfg paths.Config) (map[string]int, error) {
	res := map[string]int{}
	files, err := filepath.Glob(filepath.Join(cfg.SessionsDir(), "*.json"))
	if err != nil {
		return res, err
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var r struct {
			PID       int    `json:"pid"`
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(b, &r) != nil || r.PID <= 0 || r.SessionID == "" {
			continue
		}
		if processAlive(r.PID) {
			res[r.SessionID] = r.PID
		}
	}
	return res, nil
}
