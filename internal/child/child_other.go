//go:build !linux

// Package child keeps the programs the server runs on a short leash.
package child

import "os/exec"

// Leash makes cancellation end the program.
func Leash(cmd *exec.Cmd) { cmd.Cancel = func() error { return cmd.Process.Kill() } }

// Lower does nothing here.
func Lower(*exec.Cmd) {}
