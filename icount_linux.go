//go:build linux && !(mips || mipsle || mips64 || mips64le)

// SPDX-License-Identifier: MIT

package serial

// tiocgicount is Linux's TIOCGICOUNT: the serial driver's interrupt
// counters, struct serial_icounter_struct.
const tiocgicount = 0x545D
