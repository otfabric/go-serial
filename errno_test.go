// SPDX-License-Identifier: MIT

package serial

import (
	"errors"
	"syscall"
	"testing"
)

func TestErrnoErr(t *testing.T) {
	if err := errnoErr(0); err != nil {
		t.Fatalf("errnoErr(0) = %v; want nil", err)
	}
	if err := errnoErr(syscall.EINVAL); !errors.Is(err, syscall.EINVAL) {
		t.Fatalf("errnoErr(EINVAL) = %v; want EINVAL", err)
	}
}
