//go:build darwin

package safety

import "path/filepath"

var platformTempRoots = []string{"/var/folders", "/private/var/folders", "/tmp", "/private/tmp"}

func systemDirs() []sysDir {
	d := []sysDir{
		{"/Users", true}, {"/Volumes", true}, {"/tmp", true},
		{"/var/folders", true}, {"/private/var/folders", true}, {"/private/tmp", true},
	}
	for _, p := range []string{"/System", "/Library", "/usr", "/etc", "/var", "/private", "/Applications", "/opt", "/bin", "/sbin"} {
		d = append(d, sysDir{p, false})
	}
	return d
}

func userDirs(home string) []namedDir { return englishDirs(home) }

func platformCloudRoots(home string) []string {
	return []string{filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")}
}
