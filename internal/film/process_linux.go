package film

import (
	"os/exec"
	"syscall"
)

// leash puts the program in its own process group, has the kernel end it if we
// die first, and makes cancellation reach the whole group.
func leash(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
