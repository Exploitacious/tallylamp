package main

import (
	"os"
	"syscall"
	"unsafe"
)

// hideTyping turns off a terminal's echo until the returned func is called. Without a
// terminal it does nothing.
func hideTyping(f *os.File) (restore func()) {
	var was syscall.Termios
	set := func(request uintptr, t *syscall.Termios) bool {
		_, _, no := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), request, uintptr(unsafe.Pointer(t)))
		return no == 0
	}
	if !set(syscall.TCGETS, &was) {
		return func() {}
	}
	quiet := was
	quiet.Lflag &^= syscall.ECHO
	if !set(syscall.TCSETS, &quiet) {
		return func() {}
	}
	return func() {
		set(syscall.TCSETS, &was)
		os.Stderr.WriteString("\n") // the one that was typed was not shown either
	}
}
