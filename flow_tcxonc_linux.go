//go:build linux && !mips && !mipsle && !mips64 && !mips64le && !ppc64 && !ppc64le

// SPDX-License-Identifier: MIT

package serial

// tcxonc is Linux's TCXONC, the ioctl of tcflow(3).
const tcxonc = 0x540A
