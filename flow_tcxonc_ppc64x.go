//go:build linux && (ppc64 || ppc64le)

// SPDX-License-Identifier: MIT

package serial

// tcxonc is Linux's TCXONC on POWER, _IO('t', 30), the ioctl of tcflow(3).
const tcxonc = 0x2000741e
