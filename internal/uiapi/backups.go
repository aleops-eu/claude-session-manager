package uiapi

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alexleyn/csm/core/backup"
	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/paths"
)

// BackupDTO is one backup in the restore list. Sessions is the number of
// sessions the operation touched: the moved IDs for a move (or move-session), otherwise the
// distinct top-level transcript (.jsonl) files among the backed-up entries.
type BackupDTO struct {
	ID          string `json:"id"`
	Op          string `json:"op"`
	Created     string `json:"created"`
	Sessions    int    `json:"sessions"`
	Restored    bool   `json:"restored"`
	TrashedRoot string `json:"trashedRoot"`
	Size        int64  `json:"size"`
	ConfigDir   string `json:"configDir"`
	// Foreign is set when the backup was made in another Claude folder than
	// the current one; ProfileName names the saved profile of that folder
	// ("" when none matches).
	Foreign     bool   `json:"foreign"`
	ProfileName string `json:"profileName"`
}

// DeleteBackupsResult reports which backups were moved to the Trash; Error is
// set when some failed (the rest are still deleted).
type DeleteBackupsResult struct {
	Deleted []string `json:"deleted"`
	Error   string   `json:"error"`
}

func sessionCount(m backup.Manifest) int {
	if m.Move != nil {
		return len(m.Move.SessionIDs)
	}
	if m.MoveSession != nil {
		return len(m.MoveSession.Sessions)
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
	ms, err := backup.List(s.toolDir)
	toolDir := s.toolDir
	tool := s.diskToolLocked()
	curKey := paths.SamePathKey(s.cfg.ConfigDir)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	out := make([]BackupDTO, 0, len(ms))
	for _, m := range ms {
		size, _ := backup.Size(toolDir, m.ID) // measured outside the lock; best effort
		d := BackupDTO{
			ID: m.ID, Op: m.Op, Created: m.Created.Format(time.RFC3339),
			Sessions: sessionCount(m), Restored: m.RestoredAt != nil, TrashedRoot: m.TrashedRoot, Size: size, ConfigDir: m.ConfigDir,
		}
		if m.ConfigDir != "" {
			d.Foreign = paths.SamePathKey(m.ConfigDir) != curKey
			d.ProfileName = profileNameFor(tool, m.ConfigDir)
		}
		out = append(out, d)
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

// DeleteBackups moves the given backups to the Trash. Plans are dropped
// afterwards: a stored restore plan may point at a backup that is now gone.
func (s *Service) DeleteBackups(ids []string) (DeleteBackupsResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	deleted, err := backup.Delete(s.toolDir, ids, s.moveBackup)
	if len(deleted) > 0 {
		s.plans.clear()
	}
	res := DeleteBackupsResult{Deleted: deleted}
	if res.Deleted == nil {
		res.Deleted = []string{}
	}
	if err != nil {
		res.Error = err.Error()
	}
	return res, nil
}
