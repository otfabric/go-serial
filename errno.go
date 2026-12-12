// SPDX-License-Identifier: MIT

package serial

import "syscall"

// errnoErr returns the error of a raw system call: nil when errno is 0, else
// errno. The ioctl seams that tests replace (modemIoctl, icountIoctl,
// outputIoctl) use it, so their mapping is tested on every platform although
// no test device answers every ioctl.
func errnoErr(errno syscall.Errno) error {
	if errno != 0 {
		return errno
	}
	return nil
}
