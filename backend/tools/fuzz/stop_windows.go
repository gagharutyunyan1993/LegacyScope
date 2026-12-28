package main

import (
	"os/exec"
	"strconv"
)

// stopWithChildren stops the command together with the processes that test the
// inputs. Otherwise, they would go on and disturb the next target.
func stopWithChildren(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		return exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	}
}
