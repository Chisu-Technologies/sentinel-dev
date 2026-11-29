//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// prepareProcessTree starts the agent in a process group of its own, so
// stopping it also stops what it started, such as its MCP server.
func prepareProcessTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessTree stops the agent and everything it started.
func killProcessTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}
