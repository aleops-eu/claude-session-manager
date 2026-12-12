package trash

import "strings"

// windowsVolumeRoot returns the root of the volume holding the absolute
// Windows path p, with a trailing backslash (C:\, \\server\share\,
// \\?\C:\, \\?\UNC\server\share\). It returns "" when p has no volume. It is
// pure string logic so it can be tested on any OS.
func windowsVolumeRoot(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	switch {
	case strings.HasPrefix(p, `\\?\UNC\`):
		if s := uncShare(p[len(`\\?\UNC\`):]); s != "" {
			return `\\?\UNC\` + s + `\`
		}
		return ""
	case strings.HasPrefix(p, `\\?\`):
		if r := driveRoot(p[len(`\\?\`):]); r != "" {
			return `\\?\` + r
		}
		return ""
	case strings.HasPrefix(p, `\\`):
		if s := uncShare(p[2:]); s != "" {
			return `\\` + s + `\`
		}
		return ""
	}
	return driveRoot(p)
}

func driveRoot(p string) string {
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return p[:2] + `\`
	}
	return ""
}

// uncShare returns "server\share" from "server\share[\rest]".
func uncShare(p string) string {
	parts := strings.SplitN(p, `\`, 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return parts[0] + `\` + parts[1]
}

// isNetworkFS reports whether a macOS f_fstypename names a network or
// trash-less filesystem, on which "trashing" deletes immediately.
func isNetworkFS(fstype string) bool {
	switch strings.ToLower(fstype) {
	case "smbfs", "nfs", "afpfs", "webdav", "cifs", "ftp":
		return true
	}
	return false
}
