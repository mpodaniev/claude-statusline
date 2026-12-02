//go:build darwin || linux

package main

import (
	"os"
	"syscall"
	"unsafe"
)

// ttyWidth asks the controlling terminal for its width. stdin and stdout are
// pipes to Claude Code, so /dev/tty is the only way to reach the terminal.
func ttyWidth() int {
	f, err := os.Open("/dev/tty")
	if err != nil {
		return 0
	}
	defer f.Close()
	var ws struct{ Row, Col, X, Y uint16 }
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(),
		uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	if e != 0 {
		return 0
	}
	return int(ws.Col)
}
