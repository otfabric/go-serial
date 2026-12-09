//go:build linux

// SPDX-License-Identifier: MIT

package serial

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

// TestSuspendOutputAndInputQueue: over a pseudo-terminal, a suspended output
// holds what is written until it is resumed, and the input queue counts the
// bytes waiting unread.
func TestSuspendOutputAndInputQueue(t *testing.T) {
	master, slave, err := openPTY()
	if err != nil {
		skipNoPTY(t, err)
	}
	defer func() { _ = master.Close() }()
	// openPTY leaves the master blocking (os.File.Fd does); a non-blocking
	// duplicate takes read deadlines.
	dup, err := syscall.Dup(int(master.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.SetNonblock(dup, true); err != nil {
		t.Fatal(err)
	}
	master = os.NewFile(uintptr(dup), "ptmx")
	defer func() { _ = master.Close() }()
	if err := master.SetReadDeadline(time.Now().Add(time.Second)); errors.Is(err, os.ErrNoDeadline) {
		t.Skip("the pseudo-terminal master takes no read deadline here")
	}
	p, err := Open(&Config{Address: slave, BaudRate: 9600, Timeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	fd := p.(*port).fd

	if _, err := master.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	var n int
	for end := time.Now().Add(time.Second); time.Now().Before(end) && n != 3; time.Sleep(time.Millisecond) {
		if n, err = inputQueue(fd); err != nil {
			t.Fatal(err)
		}
	}
	if n != 3 {
		t.Fatalf("input queue %d; want 3", n)
	}

	if err := suspendOutput(fd, false); err != nil {
		t.Fatal(err)
	}
	// A pseudo-terminal takes nothing while its output is suspended, so the
	// Write waits; a UART's driver queues it.
	wrote := make(chan error, 1)
	go func() {
		_, err := p.Write([]byte("held"))
		wrote <- err
	}()
	if got := readMaster(t, master, 100*time.Millisecond); got != "" {
		t.Fatalf("read %q while the output was suspended", got)
	}
	if err := suspendOutput(fd, true); err != nil {
		t.Fatal(err)
	}
	if got := readMaster(t, master, time.Second); got != "held" {
		t.Fatalf("read %q after the output resumed; want held", got)
	}
	if err := <-wrote; err != nil {
		t.Fatal(err)
	}

	if err := suspendOutput(-1, true); err != syscall.EBADF {
		t.Fatalf("suspendOutput on a bad descriptor = %v; want EBADF", err)
	}
	if _, err := inputQueue(-1); err != syscall.EBADF {
		t.Fatalf("inputQueue on a bad descriptor = %v; want EBADF", err)
	}
}

// readMaster reads what arrives on the master side within d.
func readMaster(t *testing.T, master *os.File, d time.Duration) string {
	t.Helper()
	_ = master.SetReadDeadline(time.Now().Add(d))
	var got []byte
	buf := make([]byte, 64)
	for {
		n, err := master.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil || len(got) >= 4 {
			return string(got)
		}
	}
}
