//go:build linux

package safety

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const foldCase = false

func platformTempRoots() []string { return []string{"/tmp", "/var/tmp"} }

func isVolumeRoot(p string) bool { return false }

func systemDirs() []sysDir {
	d := []sysDir{{"/home", protectExact}, {"/tmp", protectExact}, {"/var/tmp", protectExact}, {"/root", protectExact}}
	for _, p := range []string{"/usr", "/etc", "/var", "/bin", "/sbin", "/lib", "/lib64", "/boot", "/dev", "/proc", "/sys"} {
		d = append(d, sysDir{p, protectSubtree})
	}
	// Mount-point parents: the folder and its direct children (/mnt/c,
	// /media/user) are protected, deeper project folders are not.
	d = append(d, sysDir{"/mnt", protectChildren}, sysDir{"/media", protectChildren})
	// Service/app roots: only the folder itself.
	d = append(d, sysDir{"/srv", protectExact}, sysDir{"/opt", protectExact})
	return d
}

var xdgLine = regexp.MustCompile(`^\s*XDG_([A-Z]+)_DIR\s*=\s*(.+?)\s*$`)

// userDirs returns the English defaults plus any localized folders from user-dirs.dirs.
func userDirs(home string) []namedDir {
	out := englishDirs(home)
	cfgHome := os.Getenv("XDG_CONFIG_HOME")
	if cfgHome == "" {
		cfgHome = filepath.Join(home, ".config")
	}
	f, err := os.Open(filepath.Join(cfgHome, "user-dirs.dirs"))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := xdgLine.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		switch m[1] {
		case "DOCUMENTS", "DESKTOP", "DOWNLOAD", "PICTURES", "MUSIC", "VIDEOS", "PUBLICSHARE":
		default:
			continue
		}
		v := trimQuotes(m[2])
		v = strings.ReplaceAll(v, "$HOME", home)
		if !filepath.IsAbs(v) {
			continue
		}
		out = append(out, namedDir{filepath.Base(v), v})
	}
	return out
}

func platformCloudRoots(home string) []string { return nil }
