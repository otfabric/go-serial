//go:build linux

// SPDX-License-Identifier: MIT

package serial

import (
	"syscall"
	"unsafe"
)

// suspendOutput suspends or resumes the output of fd (TCXONC with TCOOFF or
// TCOON).
func suspendOutput(fd int, on bool) error {
	arg := uintptr(0) // TCOOFF
	if on {
		arg = 1 // TCOON
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), tcxonc, arg); errno != 0 {
		return errno
	}
	return nil
}

// inputQueue returns the bytes fd holds unread (TIOCINQ).
func inputQueue(fd int) (int, error) {
	var n int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TIOCINQ, uintptr(unsafe.Pointer(&n))); errno != 0 {
		return 0, errno
	}
	return int(n), nil
}
