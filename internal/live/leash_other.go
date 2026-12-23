//go:build !linux

package live

import (
	"os/exec"
	"syscall"
)

// leash puts a command in its own process group. Only Linux can also tie its life
// to ours; elsewhere it ends when its input does.
func leash(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
