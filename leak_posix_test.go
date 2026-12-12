//go:build darwin || linux || freebsd || openbsd || netbsd

// SPDX-License-Identifier: MIT

package serial

import (
	"runtime"
	"testing"
	"time"
)

// leakCheck records the goroutine count and, at the end of the test, fails
// if it has not come back to it within a second: a goroutine the library
// started outlived the port that owns it.
func leakCheck(t *testing.T) {
	t.Helper()
	before := runtime.NumGoroutine()
	t.Cleanup(func() {
		t.Helper()
		var now int
		for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if now = runtime.NumGoroutine(); now <= before {
				return
			}
		}
		buf := make([]byte, 1<<16)
		t.Errorf("goroutine leak: %d running before, %d after\n%s", before, now, buf[:runtime.Stack(buf, true)])
	})
}
