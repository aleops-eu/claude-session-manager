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
