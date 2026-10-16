//go:build !windows

package main

import (
	"os/exec"
	"syscall"
	"time"
)

func configureExecCancel(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	// Bound cleanup when descendants retain stdout or stderr.
	cmd.WaitDelay = 5 * time.Second
}
