package launch

import (
	"os/exec"
	"syscall"
)

func prepare(cmd *exec.Cmd, c Command) {
	if line := explorerCmdLine(c); line != "" {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	}
}
