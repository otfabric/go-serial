//go:build darwin || linux || freebsd || openbsd || netbsd

// SPDX-License-Identifier: MIT

package serial

import (
	"fmt"
	"syscall"
	"time"
)

// dsrPoll is how often a port under DTR/DSR flow control samples DSR and its
// input queue.
const dsrPoll = 2 * time.Millisecond

// dsrInputHigh and dsrInputLow are the input queue levels, in bytes, at which
// a port under DTR/DSR flow control drops DTR (the other end stops sending)
// and raises it again. The terminal layer holds 4096 bytes.
const (
	dsrInputHigh = 2048
	dsrInputLow  = 512
)

// outputIoctl suspends (on false) or resumes (on true) the output of fd, as
// tcflow(3) TCOOFF and TCOON do; tests replace it.
var outputIoctl = suspendOutput

// inputQueueIoctl returns how many received bytes fd holds unread; tests
// replace it.
var inputQueueIoctl = inputQueue

// dsrFlow does flow control on DTR and DSR, which termios has no flag for,
// in user space. A goroutine samples DSR every dsrPoll: while it is low the
// port's output is suspended in the driver, so a Write queues its bytes and
// they go out once DSR rises, as under RTS/CTS. It also samples the input
// queue: DTR drops when dsrInputHigh bytes wait unread and rises again at
// dsrInputLow.
type dsrFlow struct {
	fd   int
	held bool // output suspended: DSR was low at the last sample
	dtr  bool // DTR asserted
	stop chan struct{}
	done chan struct{}
}

// startDSRFlow takes the first sample, so that Open fails on a port whose
// modem lines cannot be read and the output is held from the start when DSR
// is low, and starts sampling.
func startDSRFlow(fd int) (*dsrFlow, error) {
	f := &dsrFlow{fd: fd, stop: make(chan struct{}), done: make(chan struct{})}
	if err := f.step(); err != nil {
		f.release()
		return nil, fmt.Errorf("flow control %s: %w", FlowDTRDSR, err)
	}
	go f.run()
	return f, nil
}

func (f *dsrFlow) run() {
	defer close(f.done)
	t := time.NewTicker(dsrPoll)
	defer t.Stop()
	for {
		select {
		case <-f.stop:
			return
		case <-t.C:
		}
		// A port that went away fails its Read and Write; sampling goes
		// on until Close.
		_ = f.step()
	}
}

// step samples DSR and the input queue once and sets the output and DTR to
// match.
func (f *dsrFlow) step() error {
	var bits int32
	if err := modemIoctl(f.fd, syscall.TIOCMGET, &bits); err != nil {
		return fmt.Errorf("modem status: %w", err)
	}
	if dsr := bits&syscall.TIOCM_DSR != 0; dsr == f.held {
		if err := outputIoctl(f.fd, dsr); err != nil {
			return fmt.Errorf("suspend or resume output: %w", err)
		}
		f.held = !dsr
	}
	n, err := inputQueueIoctl(f.fd)
	if err != nil {
		return fmt.Errorf("input queue: %w", err)
	}
	switch {
	case f.dtr && n >= dsrInputHigh:
		if err := f.setDTR(false); err != nil {
			return err
		}
	case !f.dtr && n <= dsrInputLow:
		if err := f.setDTR(true); err != nil {
			return err
		}
	}
	return nil
}

func (f *dsrFlow) setDTR(on bool) error {
	bit := int32(syscall.TIOCM_DTR)
	req := uintptr(syscall.TIOCMBIC)
	if on {
		req = syscall.TIOCMBIS
	}
	if err := modemIoctl(f.fd, req, &bit); err != nil {
		return fmt.Errorf("set DTR: %w", err)
	}
	f.dtr = on
	return nil
}

// halt stops the sampling and resumes the output, before Close restores the
// terminal settings and closes the descriptor.
func (f *dsrFlow) halt() {
	close(f.stop)
	<-f.done
	f.release()
}

// release resumes the output when the flow control suspended it.
func (f *dsrFlow) release() {
	if f.held {
		_ = outputIoctl(f.fd, true)
		f.held = false
	}
}
