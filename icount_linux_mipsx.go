//go:build linux && (mips || mipsle || mips64 || mips64le)

// SPDX-License-Identifier: MIT

package serial

// tiocgicount is TIOCGICOUNT on MIPS, whose terminal ioctls are numbered
// apart from the other Linux architectures.
const tiocgicount = 0x5492
