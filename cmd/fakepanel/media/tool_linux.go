package media

import (
	"os/exec"
	"syscall"
)

// leash has the kernel end the program if we die first. These films have no end, so
// one that is left behind would encode for ever.
func leash(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
