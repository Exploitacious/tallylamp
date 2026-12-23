//go:build !linux

package film

import "os/exec"

func leash(cmd *exec.Cmd) { cmd.Cancel = func() error { return cmd.Process.Kill() } }
