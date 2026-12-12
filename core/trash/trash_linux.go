//go:build linux

package trash

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func dev(p string) (uint64, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(p, &st); err != nil {
		return 0, err
	}
	return uint64(st.Dev), nil
}

func MoveToTrash(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		home = filepath.Join(h, ".local", "share")
	}
	homeTrash := filepath.Join(home, "Trash")
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	pd, err := dev(abs)
	if err != nil {
		return err
	}
	hd, err := dev(home)
	if err != nil {
		return err
	}
	if pd == hd {
		return trashFreedesktop(abs, homeTrash, time.Now())
	}
	// Find the mount point: highest ancestor on the same device.
	mp := abs
	for {
		parent := filepath.Dir(mp)
		if parent == mp {
			break
		}
		d, err := dev(parent)
		if err != nil || d != pd {
			break
		}
		mp = parent
	}
	return trashFreedesktop(abs, filepath.Join(mp, fmt.Sprintf(".Trash-%d", os.Getuid())), time.Now())
}
