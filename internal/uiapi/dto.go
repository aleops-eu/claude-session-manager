// Package uiapi is the Wails-free service facade the GUI binds to. All
// arguments and results are JSON-serialisable; safety decisions stay in core.
package uiapi

import (
	"time"

	"github.com/alexleyn/csm/core/ops"
	"github.com/alexleyn/csm/core/session"
)

// Row is one session in the list.
type Row struct {
	// Key identifies the row: the same session id can sit in two project
	// folders. Every call that names a session takes this, not ID.
	Key         string `json:"key"`
	ID          string `json:"id"`
	Short       string `json:"short"`
	Name        string `json:"name"`
	FirstPrompt string `json:"firstPrompt"`
	Root        string `json:"root"`
	Model       string `json:"model"`
	Created     string `json:"created"`
	Modified    string `json:"modified"`
	Git         bool   `json:"git"`
	RootMissing bool   `json:"rootMissing"`
	Running     bool   `json:"running"`
	Recognized  bool   `json:"recognized"`
	Size        int64  `json:"size"`
	Messages    int    `json:"messages"`
	// RemoteControl is true when Claude Code recorded a Remote Control
	// session for this conversation.
	RemoteControl bool `json:"remoteControl"`
}

// ListResult is the whole session list with totals.
type ListResult struct {
	Rows      []Row  `json:"rows"`
	Total     int    `json:"total"`
	Missing   int    `json:"missing"`
	Running   int    `json:"running"`
	TotalSize int64  `json:"totalSize"`
	ConfigDir string `json:"configDir"`
	Home      string `json:"home"`
	Error     string `json:"error"`
	// ToolConfigError is set when the tool's own settings.json could not be read.
	ToolConfigError string `json:"toolConfigError"`
}

// Details is a Row plus the long-form metadata.
type Details struct {
	Row
	Cwds       []string `json:"cwds"`
	Models     []string `json:"models"`
	GitBranch  string   `json:"gitBranch"`
	Version    string   `json:"version"`
	ProjectDir string   `json:"projectDir"`
	RemoteURL  string   `json:"remoteUrl"`
}

// AffectedDTO is a session an operation touches.
type AffectedDTO struct {
	Row
	NewRoot string `json:"newRoot"`
	Locked  bool   `json:"locked"`
}

// BlockerDTO is a reason an operation cannot proceed.
type BlockerDTO struct {
	SessionID string `json:"sessionId"`
	Reason    string `json:"reason"`
}

// PlanDTO is a stored plan as shown in a confirmation dialog.
type PlanDTO struct {
	ID              string        `json:"id"`
	Op              string        `json:"op"`
	Root            string        `json:"root"`
	NewRoot         string        `json:"newRoot"`
	Affected        []AffectedDTO `json:"affected"`
	Blockers        []BlockerDTO  `json:"blockers"`
	Warnings        []string      `json:"warnings"`
	MemoryDeletable bool          `json:"memoryDeletable"`
	FolderSize      int64         `json:"folderSize"`
	// FolderSizePartial means FolderSize is a lower bound (the walk was capped).
	FolderSizePartial bool `json:"folderSizePartial"`
}

// ApplyRequest asks to run a stored plan.
type ApplyRequest struct {
	PlanID        string   `json:"planId"`
	Consented     []string `json:"consented"`
	IncludeMemory bool     `json:"includeMemory"`
	Name          string   `json:"name"`
}

// ApplyResult is the outcome of Apply.
type ApplyResult struct {
	BackupID string   `json:"backupId"`
	Warnings []string `json:"warnings"`
	Error    string   `json:"error"`
	Blocked  bool     `json:"blocked"`
}

func toRow(s session.Session) Row {
	r := Row{
		Key: s.Key(), ID: s.ID, Short: shortID(s.ID), Name: s.Name, FirstPrompt: s.Meta.FirstPrompt,
		Root: s.Root, Model: s.Meta.LastModel,
		Git: s.HasGit, RootMissing: s.RootMissing, Running: s.Running,
		Recognized: s.Meta.Recognized, Size: s.Size, Messages: s.Meta.Messages,
		RemoteControl: s.Meta.RemoteSession != "",
	}
	if !s.Meta.Created.IsZero() {
		r.Created = s.Meta.Created.Format(time.RFC3339)
	}
	if !s.Meta.Modified.IsZero() {
		r.Modified = s.Meta.Modified.Format(time.RFC3339)
	}
	return r
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func toPlanDTO(id string, p ops.Plan) PlanDTO {
	d := PlanDTO{
		ID: id, Op: p.Op, Root: p.Root, NewRoot: p.NewRoot,
		Affected: []AffectedDTO{}, Blockers: []BlockerDTO{},
		Warnings: append([]string{}, p.Warnings...), MemoryDeletable: p.MemoryDeletable,
	}
	for _, a := range p.Affected {
		d.Affected = append(d.Affected, AffectedDTO{Row: toRow(a.Session), NewRoot: a.NewRoot, Locked: a.Locked})
	}
	for _, b := range p.Blockers {
		d.Blockers = append(d.Blockers, BlockerDTO{SessionID: b.SessionID, Reason: b.Reason})
	}
	return d
}
