//go:build darwin || freebsd || openbsd || netbsd

// SPDX-License-Identifier: MIT

package serial

import (
	"syscall"
	"unsafe"
)

// fionread is FIONREAD, _IOR('f', 127, int), the same on macOS and the BSDs.
const fionread = 0x4004667f

// suspendOutput suspends or resumes the output of fd (TIOCSTOP or
// TIOCSTART).
func suspendOutput(fd int, on bool) error {
	req := uintptr(syscall.TIOCSTOP)
	if on {
		req = syscall.TIOCSTART
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, 0); errno != 0 {
		return errno
	}
	return nil
}

// inputQueue returns the bytes fd holds unread (FIONREAD).
func inputQueue(fd int) (int, error) {
	var n int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), fionread, uintptr(unsafe.Pointer(&n))); errno != 0 {
		return 0, errno
	}
	return int(n), nil
}
