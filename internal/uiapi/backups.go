package uiapi

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
)

// BackupDTO is one backup in the restore list. Sessions is the number of
// sessions the operation touched: the moved IDs for a move, otherwise the
// distinct top-level transcript (.jsonl) files among the backed-up entries.
type BackupDTO struct {
	ID          string `json:"id"`
	Op          string `json:"op"`
	Created     string `json:"created"`
	Sessions    int    `json:"sessions"`
	Restored    bool   `json:"restored"`
	TrashedRoot string `json:"trashedRoot"`
}

func sessionCount(m backup.Manifest) int {
	if m.Move != nil {
		return len(m.Move.SessionIDs)
	}
	seen := map[string]bool{}
	for _, e := range m.Entries {
		if e.IsDir || !strings.HasSuffix(e.Orig, ".jsonl") {
			continue
		}
		if filepath.Base(filepath.Dir(e.Orig)) == "subagents" {
			continue
		}
		seen[e.Orig] = true
	}
	return len(seen)
}

// Backups lists backups, newest first.
func (s *Service) Backups() ([]BackupDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ms, err := backup.List(s.toolDir)
	if err != nil {
		return nil, err
	}
	out := make([]BackupDTO, 0, len(ms))
	for _, m := range ms {
		out = append(out, BackupDTO{
			ID: m.ID, Op: m.Op, Created: m.Created.Format(time.RFC3339),
			Sessions: sessionCount(m), Restored: m.RestoredAt != nil, TrashedRoot: m.TrashedRoot,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out, nil
}

// PlanRestore plans undoing a backup.
func (s *Service) PlanRestore(id string) (PlanDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := ops.PlanRestore(s.env(), id)
	if err != nil {
		return PlanDTO{}, err
	}
	return toPlanDTO(s.plans.put(p), p), nil
}
