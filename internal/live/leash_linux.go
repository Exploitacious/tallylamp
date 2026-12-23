package live

import (
	"os/exec"
	"syscall"
)

// leash puts a command in its own process group and has the kernel kill it when
// this process dies, however it dies.
func leash(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}
