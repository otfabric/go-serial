//go:build darwin || freebsd || openbsd || netbsd

// SPDX-License-Identifier: MIT

package serial

// readLineErrors: macOS and the BSDs have no call that reads a serial port's
// error counters.
func readLineErrors(int) (LineErrors, error) {
	return LineErrors{}, ErrUnsupportedPlatform
}
