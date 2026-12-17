package uiapi

import (
	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/core/toolconfig"
)

// ProfileDTO is one saved Claude folder.
type ProfileDTO struct {
	Name      string `json:"name"`
	ClaudeDir string `json:"claudeDir"`
}

// ProfilesDTO lists the profiles. Active is "" for the default profile;
// DefaultDir is the folder the default profile resolves to.
type ProfilesDTO struct {
	Active     string       `json:"active"`
	Profiles   []ProfileDTO `json:"profiles"`
	DefaultDir string       `json:"defaultDir"`
}

// Profiles returns the saved profiles and which one is active.
func (s *Service) Profiles() ProfilesDTO {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := ProfilesDTO{Profiles: []ProfileDTO{}}
	if _, ok := s.tool.ProfileDir(s.tool.ActiveProfile); ok {
		out.Active = s.tool.ActiveProfile
	}
	for _, p := range s.tool.Profiles {
		out.Profiles = append(out.Profiles, ProfileDTO{Name: p.Name, ClaudeDir: p.ClaudeDir})
	}
	if d, err := paths.DetectWith(""); err == nil {
		out.DefaultDir = d.ConfigDir
	}
	return out
}

// editProfiles applies fn to a copy of the tool settings, saves it, commits
// it, and re-detects the Claude folder when the effective one changed.
func (s *Service) editProfiles(fn func(c *toolconfig.Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.tool
	c.Profiles = append([]toolconfig.Profile(nil), s.tool.Profiles...)
	if err := fn(&c); err != nil {
		return err
	}
	cfg, err := paths.DetectWith(c.ActiveDir())
	if err != nil {
		return err
	}
	if err := toolconfig.Save(s.toolDir, c); err != nil {
		return err
	}
	s.tool = c
	s.toolConfigErr = ""
	if cfg.ConfigDir != s.cfg.ConfigDir || cfg.Explicit != s.cfg.Explicit {
		s.cfg = cfg
		s.sessions = nil
		s.plans.clear() // plans were made against the old folder
	}
	return nil
}

// AddProfile saves a named Claude folder.
func (s *Service) AddProfile(name, dir string) error {
	return s.editProfiles(func(c *toolconfig.Config) error { return c.AddProfile(name, dir) })
}

// RenameProfile renames a profile.
func (s *Service) RenameProfile(oldName, newName string) error {
	return s.editProfiles(func(c *toolconfig.Config) error { return c.RenameProfile(oldName, newName) })
}

// RemoveProfile forgets a profile (never its folder).
func (s *Service) RemoveProfile(name string) error {
	return s.editProfiles(func(c *toolconfig.Config) error { return c.RemoveProfile(name) })
}

// SwitchProfile activates a profile; "" activates the default.
func (s *Service) SwitchProfile(name string) error {
	return s.editProfiles(func(c *toolconfig.Config) error { return c.UseProfile(name) })
}
