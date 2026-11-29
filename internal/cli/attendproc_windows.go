//go:build windows

package cli

import (
	"os/exec"
	"strconv"
	"syscall"
)

// prepareProcessTree starts the agent in a process group of its own. On
// Windows Claude Code is a script that starts node, which starts the MCP
// server: killing the first process would leave the others running.
func prepareProcessTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// killProcessTree stops the agent and everything it started.
func killProcessTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	_ = cmd.Process.Kill()
}
