//go:build linux && (mips || mipsle || mips64 || mips64le)

// SPDX-License-Identifier: MIT

package serial

// tcxonc is Linux's TCXONC on MIPS, the ioctl of tcflow(3).
const tcxonc = 0x5406
