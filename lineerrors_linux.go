//go:build linux

// SPDX-License-Identifier: MIT

package serial

import (
	"syscall"
	"unsafe"
)

// tiocgicount is Linux's TIOCGICOUNT: the serial driver's interrupt
// counters, struct serial_icounter_struct.
const tiocgicount = 0x545D

// icountIoctl reads the counters (cts, dsr, rng, dcd, rx, tx, frame,
// overrun, parity, brk, buf_overrun, then reserved); tests replace it.
var icountIoctl = func(fd int, c *[20]int32) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), tiocgicount, uintptr(unsafe.Pointer(c)))
	if errno != 0 {
		return errno
	}
	return nil
}

// readLineErrors reads the receiver's error counters of fd (TIOCGICOUNT),
// counted since the driver set up the port.
func readLineErrors(fd int) (LineErrors, error) {
	var c [20]int32
	if err := icountIoctl(fd, &c); err != nil {
		return LineErrors{}, err
	}
	n := func(v int32) uint64 { return uint64(uint32(v)) }
	return LineErrors{Framing: n(c[6]), Overrun: n(c[7]), Parity: n(c[8]), Break: n(c[9]), BufferOverrun: n(c[10])}, nil
}
