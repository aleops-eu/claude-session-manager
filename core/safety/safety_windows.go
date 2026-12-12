//go:build windows

package safety

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const foldCase = true

func platformTempRoots() []string {
	var r []string
	for _, e := range []string{"TEMP", "TMP"} {
		if v := os.Getenv(e); v != "" {
			r = append(r, v)
		}
	}
	return r
}

func isVolumeRoot(p string) bool { return false }

func systemDirs() []sysDir {
	var d []sysDir
	for _, e := range []string{"WINDIR", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		if v := os.Getenv(e); v != "" {
			d = append(d, sysDir{v, protectSubtree})
		}
	}
	d = append(d, sysDir{`C:\Users`, protectExact}, sysDir{`C:\`, protectExact})
	for c := 'A'; c <= 'Z'; c++ {
		root := string(c) + `:\`
		if _, err := os.Stat(root); err == nil {
			d = append(d, sysDir{root, protectExact})
		}
	}
	return d
}

func userDirs(home string) []namedDir {
	known := []struct {
		name string
		id   *windows.KNOWNFOLDERID
	}{
		{"Documents", windows.FOLDERID_Documents}, {"Desktop", windows.FOLDERID_Desktop},
		{"Downloads", windows.FOLDERID_Downloads}, {"Pictures", windows.FOLDERID_Pictures},
		{"Music", windows.FOLDERID_Music}, {"Videos", windows.FOLDERID_Videos},
		{"Public", windows.FOLDERID_Public},
	}
	out := englishDirs(home)
	for _, k := range known {
		if p, err := windows.KnownFolderPath(k.id, 0); err == nil && p != "" {
			out = append(out, namedDir{k.name, filepath.Clean(p)})
		}
	}
	return out
}

func platformCloudRoots(home string) []string { return nil }
