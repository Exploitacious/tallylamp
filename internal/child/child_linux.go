// Package child keeps the programs the server runs on a short leash.
package child

import (
	"os/exec"
	"syscall"
)

// Leash puts a program in its own process group, has the kernel end it if we die first, and makes
// cancellation reach the whole group. The kernel ties that to the thread that started it, so a
// caller that may lose its thread locks it for as long as the program runs.
func Leash(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// Lower gives a program that has started, and what it starts, the lowest priority: what nobody
// waits for must not slow down what somebody watches.
func Lower(cmd *exec.Cmd) {
	// An error means that it has ended already, or that the system does not let us: it then runs as
	// it is, which is no reason to stop it.
	_ = syscall.Setpriority(syscall.PRIO_PGRP, cmd.Process.Pid, 19)
}
