package trash

import "testing"

func TestWindowsVolumeRoot(t *testing.T) {
	cases := map[string]string{
		`C:\Users\a\proj`:          `C:\`,
		`c:\x`:                     `c:\`,
		`D:\`:                      `D:\`,
		`\\server\share\dir\x`:     `\\server\share\`,
		`\\server\share`:           `\\server\share\`,
		`\\?\C:\Users\a`:           `\\?\C:\`,
		`\\?\UNC\server\share\dir`: `\\?\UNC\server\share\`,
		`C:/Users/a/proj`:          `C:\`,
		`relative\path`:            ``,
	}
	for in, want := range cases {
		if got := windowsVolumeRoot(in); got != want {
			t.Errorf("windowsVolumeRoot(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsNetworkFS(t *testing.T) {
	for _, n := range []string{"smbfs", "nfs", "afpfs", "webdav", "cifs", "ftp", "SMBFS"} {
		if !isNetworkFS(n) {
			t.Errorf("%s should be network", n)
		}
	}
	for _, n := range []string{"apfs", "hfs", "msdos", "exfat", ""} {
		if isNetworkFS(n) {
			t.Errorf("%s should not be network", n)
		}
	}
}
