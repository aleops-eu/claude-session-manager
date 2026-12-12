// Package safety decides whether a project folder may be trashed or moved as a whole.
package safety

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexleyn/csm/core/paths"
	"github.com/alexleyn/csm/internal/appname"
)

// protectMode says how much of a system folder is protected.
type protectMode int

const (
	protectSubtree  protectMode = iota // the folder and everything inside it
	protectExact                       // only the folder itself
	protectChildren                    // the folder and its direct children (mount points)
)

type sysDir struct {
	path string
	mode protectMode
}

type namedDir struct{ name, path string }

// normalize makes an absolute, symlink-resolved, clean path. For a path that
// does not exist, the longest existing ancestor is resolved and the rest re-appended.
func normalize(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	rest := ""
	cur := abs
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Clean(filepath.Join(r, rest))
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(abs)
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

func fold(p string) string {
	if foldCase {
		return strings.ToLower(p)
	}
	return p
}

// under reports whether child equals or is inside parent (case-insensitive where the FS is).
func under(child, parent string) bool { return paths.IsUnder(fold(child), fold(parent)) }

func same(a, b string) bool { return under(a, b) && under(b, a) }

// ProtectedReason returns "" when path may be trashed/moved whole, otherwise a
// short user-facing reason.
func ProtectedReason(path string, cfg paths.Config) string {
	p := normalize(path)
	refuse := func(what string) string { return fmt.Sprintf("Refusing: %s %s.", p, what) }

	if filepath.Dir(p) == p {
		return refuse("is a drive root")
	}
	if isVolumeRoot(p) {
		return refuse("is a mounted volume root")
	}
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		return fmt.Sprintf("Refusing: cannot determine home folder, so %s cannot be checked.", p)
	}
	home := normalize(h)
	{
		if same(p, home) {
			return refuse("is the home folder")
		}
		for _, d := range userDirs(home) {
			if same(p, normalize(d.path)) {
				return refuse("is the standard user folder " + d.name)
			}
		}
		for _, c := range cloudRoots(home) {
			if same(p, normalize(c)) {
				return refuse("is a cloud storage folder")
			}
		}
	}
	if cfg.ConfigDir != "" {
		if under(normalize(cfg.ConfigDir), p) {
			return refuse("contains the Claude config folder")
		}
		for _, d := range []string{cfg.ProjectsDir(), cfg.FileHistoryDir(), cfg.SessionEnvDir(), cfg.SessionsDir()} {
			if under(p, normalize(d)) {
				return refuse("is Claude data (" + filepath.Base(d) + ")")
			}
		}
	}
	tool, err := appname.ToolDir()
	if err != nil {
		return fmt.Sprintf("Refusing: cannot determine the %s folder, so %s cannot be checked.", appname.Name, p)
	}
	if under(normalize(tool), p) {
		return refuse("contains the " + appname.Name + " folder")
	}

	inTemp := false
	for _, t := range tempRoots() {
		if under(p, t) && !same(p, t) {
			inTemp = true
		}
	}
	for _, s := range systemDirs() {
		if r := sysDirReason(p, s, inTemp); r != "" {
			return r
		}
	}
	return ""
}

// sysDirReason checks the normalized path p against one system folder.
func sysDirReason(p string, s sysDir, inTemp bool) string {
	sp := normalize(s.path)
	if same(p, sp) {
		return fmt.Sprintf("Refusing: %s is the system folder %s.", p, sp)
	}
	if inTemp || !under(p, sp) {
		return ""
	}
	switch s.mode {
	case protectSubtree:
		return fmt.Sprintf("Refusing: %s is inside the system folder %s.", p, sp)
	case protectChildren:
		if same(filepath.Dir(p), sp) {
			return fmt.Sprintf("Refusing: %s is a mount point in %s.", p, sp)
		}
	}
	return ""
}

// tempRoots lists temp folders whose descendants are never protected as system paths.
func tempRoots() []string {
	var r []string
	for _, t := range platformTempRoots() {
		r = append(r, normalize(t))
	}
	return r
}

// cloudRoots returns cloud-sync root folders under home.
func cloudRoots(home string) []string {
	var out []string
	out = append(out, platformCloudRoots(home)...)
	out = append(out, filepath.Join(home, "Dropbox"), filepath.Join(home, "Google Drive"))
	for _, pat := range []string{
		filepath.Join(home, "OneDrive*"),
		filepath.Join(home, "Library", "CloudStorage", "*"),
	} {
		m, _ := filepath.Glob(pat)
		out = append(out, m...)
	}
	return out
}

var englishUserDirs = []string{"Documents", "Desktop", "Downloads", "Pictures", "Music", "Movies", "Videos", "Public"}

func englishDirs(home string) []namedDir {
	var out []namedDir
	for _, n := range englishUserDirs {
		out = append(out, namedDir{n, filepath.Join(home, n)})
	}
	return out
}

func trimQuotes(s string) string { return strings.Trim(strings.TrimSpace(s), `"'`) }
