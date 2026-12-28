//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// stopWithChildren gives the command a process group of its own. Without it, the
// processes that test the inputs would go on and disturb the next target.
func stopWithChildren(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
