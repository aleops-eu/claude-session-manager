package session

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/alexleyn/csm/core/paths"
)

// Proc is a live Claude process listed in sessions/*.json.
type Proc struct {
	PID       int
	SessionID string
	Cwd       string
}

// RunningProcesses lists live processes from sessions/*.json.
func RunningProcesses(cfg paths.Config) ([]Proc, error) {
	var res []Proc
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
			Cwd       string `json:"cwd"`
		}
		if json.Unmarshal(b, &r) != nil || r.PID <= 0 || r.SessionID == "" {
			continue
		}
		if processAlive(r.PID) {
			res = append(res, Proc{r.PID, r.SessionID, r.Cwd})
		}
	}
	return res, nil
}

// RunningSessions maps sessionID to pid for live processes listed in sessions/*.json.
func RunningSessions(cfg paths.Config) (map[string]int, error) {
	res := map[string]int{}
	ps, err := RunningProcesses(cfg)
	for _, p := range ps {
		res[p.SessionID] = p.PID
	}
	return res, err
}
