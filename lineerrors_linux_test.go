//go:build linux

// SPDX-License-Identifier: MIT

package serial

import (
	"errors"
	"syscall"
	"testing"
)

// LineErrors reads TIOCGICOUNT's frame, overrun, parity, break and buffer
// overrun counters, counted from the reading taken when the port opened.
func TestLineErrorsFromTheCounters(t *testing.T) {
	counters := [20]int32{}
	var fail error
	orig := icountIoctl
	t.Cleanup(func() { icountIoctl = orig })
	icountIoctl = func(fd int, c *[20]int32) error {
		if fd != 42 {
			t.Fatalf("fd %d", fd)
		}
		*c = counters
		return fail
	}
	p := newPort()
	p.fd = 42
	counters[6], counters[7], counters[8], counters[9], counters[10] = 10, 1, 2, 3, 4
	p.lineErrorBase, _ = readLineErrors(p.fd)
	counters[6], counters[8], counters[9] = 12, 7, 3
	var c LineErrorCounter = p
	got, err := c.LineErrors()
	if err != nil || got != (LineErrors{Framing: 2, Parity: 5}) {
		t.Fatalf("%+v %v", got, err)
	}
	fail = syscall.ENOTTY
	if _, err := c.LineErrors(); !errors.Is(err, syscall.ENOTTY) || err.Error() != "serial: line errors: inappropriate ioctl for device" {
		t.Fatalf("a device without counters: %v", err)
	}
	_ = p.Close()
	if _, err := c.LineErrors(); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed: %v", err)
	}
}

// A pseudo-terminal keeps no counters: Open still works, LineErrors says why
// it cannot count.
func TestLineErrorsOverPTY(t *testing.T) {
	master, slave, err := openPTY()
	if err != nil {
		skipNoPTY(t, err)
	}
	defer func() { _ = master.Close() }()
	p, err := Open(&Config{Address: slave})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	if _, err := p.(LineErrorCounter).LineErrors(); !errors.Is(err, syscall.ENOTTY) {
		t.Fatalf("LineErrors on a pty: %v", err)
	}
}
