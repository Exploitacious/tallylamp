//go:build !linux

package media

import "os/exec"

func leash(*exec.Cmd) {}
