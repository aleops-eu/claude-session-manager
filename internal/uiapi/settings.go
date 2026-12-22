package uiapi

import (
	"fmt"
	"strings"
	"time"

	"github.com/alexleyn/csm/core/settings"
	"github.com/alexleyn/csm/core/toolconfig"
)

// ClaudeSettings is the managed subset of a Claude Code settings.json. A nil
// field means "not set"; the frontend shows Claude's default (30 / 0 / true).
type ClaudeSettings struct {
	Scope                           string `json:"scope"`
	ProjectRoot                     string `json:"projectRoot"`
	CleanupPeriodDays               *int   `json:"cleanupPeriodDays"`
	DesktopSessionCleanupPeriodDays *int   `json:"desktopSessionCleanupPeriodDays"`
	FileCheckpointingEnabled        *bool  `json:"fileCheckpointingEnabled"`
	RemoteControlAtStartup          *bool  `json:"remoteControlAtStartup"`
	Path                            string `json:"path"`
}

func parseScope(scope, projectRoot string) (settings.Scope, error) {
	switch scope {
	case "user":
		return settings.ScopeUser, nil
	case "project":
		if strings.TrimSpace(projectRoot) == "" {
			return 0, fmt.Errorf("project folder is required for project settings")
		}
		return settings.ScopeProject, nil
	}
	return 0, fmt.Errorf("unknown settings scope %q", scope)
}

// GetClaudeSettings reads the managed keys from the scope's settings.json.
func (s *Service) GetClaudeSettings(scope, projectRoot string) (ClaudeSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc, err := parseScope(scope, projectRoot)
	if err != nil {
		return ClaudeSettings{}, err
	}
	path := settings.File(s.cfg, sc, projectRoot)
	out := ClaudeSettings{Scope: scope, ProjectRoot: projectRoot, Path: path}
	for _, k := range []string{settings.KeyCleanupPeriodDays, settings.KeyDesktopCleanupPeriodDays, settings.KeyFileCheckpointing, settings.KeyRemoteControlAtStartup} {
		v, set, err := settings.Get(path, k)
		if err != nil {
			return ClaudeSettings{}, err
		}
		if !set {
			continue
		}
		switch x := v.(type) {
		case int:
			if k == settings.KeyCleanupPeriodDays {
				out.CleanupPeriodDays = &x
			} else if k == settings.KeyDesktopCleanupPeriodDays {
				out.DesktopSessionCleanupPeriodDays = &x
			}
		case bool:
			switch k {
			case settings.KeyFileCheckpointing:
				out.FileCheckpointingEnabled = &x
			case settings.KeyRemoteControlAtStartup:
				out.RemoteControlAtStartup = &x
			}
		}
	}
	return out, nil
}

// SetClaudeSetting validates and writes one key; core rejects invalid values.
func (s *Service) SetClaudeSetting(scope, projectRoot, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc, err := parseScope(scope, projectRoot)
	if err != nil {
		return err
	}
	v, err := settings.ParseValue(key, value)
	if err != nil {
		return err
	}
	return settings.Set(settings.File(s.cfg, sc, projectRoot), key, v, sc)
}

// CleanupPreviewDTO is the result of CleanupPreview (one value, so Wails keeps both fields).
type CleanupPreviewDTO struct {
	Count int   `json:"count"`
	Bytes int64 `json:"bytes"`
}

// CleanupPreview counts sessions older than days from the last scan.
func (s *Service) CleanupPreview(days int) CleanupPreviewDTO {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, b := settings.CleanupPreview(s.sessions, days, time.Now())
	return CleanupPreviewDTO{Count: n, Bytes: b}
}

// GetToolConfig returns the tool's own settings.
func (s *Service) GetToolConfig() toolconfig.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tool
}

// SetToolConfig saves the tool settings. Profiles and the active profile are
// owned by the profile methods, so they are kept from the current settings;
// the legacy ClaudeDir is never written. It does not change the folder.
func (s *Service) SetToolConfig(c toolconfig.Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.BackupDays != nil {
		if err := toolconfig.ValidateBackupDays(*c.BackupDays); err != nil {
			return err
		}
	}
	cur := s.diskToolLocked() // keep profile edits made by the CLI meanwhile
	c.Profiles = cur.Profiles
	c.ActiveProfile = cur.ActiveProfile
	c.ClaudeDir = ""
	if err := toolconfig.Save(s.toolDir, c); err != nil {
		return err
	}
	s.tool = c
	s.toolConfigErr = "" // saving overwrote any unreadable file
	return nil
}
