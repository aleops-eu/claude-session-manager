// Package safety decides whether a project folder may be trashed or moved as a whole.
package safety

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexleyn/csm/core/paths"
)

type sysDir struct {
	path      string
	exactOnly bool // only the folder itself is protected, not its descendants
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
	home := ""
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		home = normalize(h)
	}
	if home != "" {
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
	if cfg.ConfigDir != "" && under(normalize(cfg.ConfigDir), p) {
		return refuse("contains the Claude config folder")
	}

	inTemp := false
	for _, t := range tempRoots() {
		if under(p, t) && !same(p, t) {
			inTemp = true
		}
	}
	for _, s := range systemDirs() {
		sp := normalize(s.path)
		if same(p, sp) {
			return refuse("is the system folder " + sp)
		}
		if !s.exactOnly && !inTemp && under(p, sp) {
			return refuse("is inside the system folder " + sp)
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
