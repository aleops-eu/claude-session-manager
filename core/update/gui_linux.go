package update

import (
	"os/exec"
	"syscall"
)

func startDetachedOS(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// launchInstallerOS starts the installer like any detached process; only
// Windows needs elevation.
func launchInstallerOS(name string, args ...string) error { return startDetachedOS(name, args...) }
