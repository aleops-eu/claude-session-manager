package toolconfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/alexleyn/csm/core/paths"
)

// Profile is a named Claude folder.
type Profile struct {
	Name      string `json:"name"`
	ClaudeDir string `json:"claudeDir"`
}

var (
	ErrProfileNotFound    = errors.New("profile not found")
	ErrProfileExists      = errors.New("profile already exists")
	ErrInvalidProfileName = errors.New("invalid profile name")
	ErrDuplicateFolder    = errors.New("folder already used by another profile")
	ErrFolderMissing      = errors.New("folder does not exist")
)

const maxProfileName = 40

// validName trims name and checks length and reserved words.
func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > maxProfileName {
		return "", ErrInvalidProfileName
	}
	if l := strings.ToLower(name); l == "default" || l == "по умолчанию" {
		return "", ErrInvalidProfileName
	}
	return name, nil
}

func (c Config) find(name string) int {
	for i, p := range c.Profiles {
		if strings.EqualFold(p.Name, name) {
			return i
		}
	}
	return -1
}

// AddProfile adds a profile for an existing absolute folder.
func (c *Config) AddProfile(name, dir string) error {
	name, err := validName(name)
	if err != nil {
		return err
	}
	if c.find(name) >= 0 {
		return ErrProfileExists
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("profile folder must be an absolute path: %q", dir)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ErrFolderMissing
	}
	key := paths.SamePathKey(dir)
	for _, p := range c.Profiles {
		if paths.SamePathKey(p.ClaudeDir) == key {
			return ErrDuplicateFolder
		}
	}
	c.Profiles = append(c.Profiles, Profile{Name: name, ClaudeDir: filepath.Clean(dir)})
	return nil
}

// RenameProfile renames a profile, keeping it active if it was.
func (c *Config) RenameProfile(old, newName string) error {
	i := c.find(old)
	if i < 0 {
		return ErrProfileNotFound
	}
	nn, err := validName(newName)
	if err != nil {
		return err
	}
	if j := c.find(nn); j >= 0 && j != i {
		return ErrProfileExists
	}
	wasActive := strings.EqualFold(c.ActiveProfile, c.Profiles[i].Name)
	c.Profiles[i].Name = nn
	if wasActive {
		c.ActiveProfile = nn
	}
	return nil
}

// RemoveProfile drops a profile (never its folder); removing the active one
// activates the default.
func (c *Config) RemoveProfile(name string) error {
	i := c.find(name)
	if i < 0 {
		return ErrProfileNotFound
	}
	if strings.EqualFold(c.ActiveProfile, c.Profiles[i].Name) {
		c.ActiveProfile = ""
	}
	c.Profiles = append(c.Profiles[:i:i], c.Profiles[i+1:]...)
	return nil
}

// UseProfile activates a profile; "" activates the default.
func (c *Config) UseProfile(name string) error {
	if name == "" {
		c.ActiveProfile = ""
		return nil
	}
	i := c.find(name)
	if i < 0 {
		return ErrProfileNotFound
	}
	c.ActiveProfile = c.Profiles[i].Name
	return nil
}

// ProfileDir returns the folder of the named profile.
func (c Config) ProfileDir(name string) (string, bool) {
	if i := c.find(name); i >= 0 {
		return c.Profiles[i].ClaudeDir, true
	}
	return "", false
}

// ActiveDir returns the active profile's folder, "" for the default or an
// unknown active name.
func (c Config) ActiveDir() string {
	if c.ActiveProfile == "" {
		return ""
	}
	d, _ := c.ProfileDir(c.ActiveProfile)
	return d
}

// migrate turns the legacy ClaudeDir into the active profile.
func (c *Config) migrate() {
	if c.ClaudeDir == "" || len(c.Profiles) > 0 {
		return
	}
	base := filepath.Base(filepath.Clean(c.ClaudeDir))
	name, err := validName(base)
	if err != nil || strings.Trim(name, `/\.`) == "" {
		// A root folder ("/", `C:\`) has no usable base name.
		name = "Profile"
	}
	c.Profiles = []Profile{{Name: name, ClaudeDir: c.ClaudeDir}}
	c.ActiveProfile = name
	c.ClaudeDir = ""
}
