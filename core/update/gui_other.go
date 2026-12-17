//go:build !darwin && !linux && !windows

package update

import "os/exec"

func startDetachedOS(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// launchInstallerOS starts the installer like any detached process; only
// Windows needs elevation.
func launchInstallerOS(name string, args ...string) error { return startDetachedOS(name, args...) }
