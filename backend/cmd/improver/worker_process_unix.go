//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

func configureWorkerProcess(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func killWorkerProcessTree(pid int)        { _ = syscall.Kill(-pid, syscall.SIGKILL) }
func fenceWorkerProcess(cmd *exec.Cmd) (func(), error) {
	pid := cmd.Process.Pid
	return func() { killWorkerProcessTree(pid) }, nil
}
