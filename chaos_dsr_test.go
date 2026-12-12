//go:build darwin || linux || freebsd || openbsd || netbsd

// SPDX-License-Identifier: MIT

package serial

import (
	"errors"
	"fmt"
	"io"
	"math/rand"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestCloseStopsDSRFlow: every port opened with DTR/DSR flow control starts
// one sampling goroutine, and Close stops it: after many opens and closes no
// goroutine remains, and the output is resumed. An Open that fails because
// DSR cannot be read leaves no goroutine and no descriptor behind.
func TestCloseStopsDSRFlow(t *testing.T) {
	master, slave, err := openPTY()
	if err != nil {
		skipNoPTY(t, err)
	}
	defer func() { _ = master.Close() }()
	l := &fakeDSRLine{}
	l.install(t)
	leakCheck(t)
	for i := 0; i < 50; i++ {
		p, err := Open(&Config{Address: slave, FlowControl: FlowDTRDSR})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		if suspended, _, _ := l.state(); suspended {
			t.Fatalf("round %d: Close left the output suspended", i)
		}
	}

	before := openFDs()
	l.set(func(l *fakeDSRLine) { l.failGet = syscall.ENOTTY })
	for i := 0; i < 20; i++ {
		if _, err := Open(&Config{Address: slave, FlowControl: FlowDTRDSR}); !errors.Is(err, syscall.ENOTTY) {
			t.Fatalf("Open without DSR = %v; want ENOTTY", err)
		}
	}
	if after := openFDs(); before >= 0 && after != before {
		t.Fatalf("a failed Open left descriptors: %d open before, %d after", before, after)
	}
}

// TestChaosDSRFlowDuringClose: under DTR/DSR flow control, DSR and the input
// queue change at random while a Read, a Write and the modem-line methods
// run, and Close lands at a random moment. Close returns nil and resumes the
// output; the sampling goroutine and the callers' goroutines all end; every
// call that starts after Close returned gets ErrClosed; and no goroutine or
// descriptor leaks. The modem, output and input-queue ioctls are replaced:
// a pseudo-terminal has no modem lines.
func TestChaosDSRFlowDuringClose(t *testing.T) {
	r := chaosRand(t)
	l := &fakeDSRLine{}
	l.install(t)
	leakCheck(t)
	beforeFDs := openFDs()
	for round := 0; round < chaosScale(t, 30); round++ {
		master, slave, err := openPTY()
		if err != nil {
			skipNoPTY(t, err)
		}
		l.set(func(l *fakeDSRLine) { l.dsr, l.queue = r.Intn(2) == 0, 0 })
		p, err := Open(&Config{Address: slave, FlowControl: FlowDTRDSR, Timeout: time.Millisecond})
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		desc := fmt.Sprintf("round %d", round)
		drained := make(chan struct{})
		go func() {
			defer close(drained)
			_, _ = io.Copy(io.Discard, master)
		}()

		stop := make(chan struct{})
		var wg sync.WaitGroup
		errs := make(chan error, 16)
		report := func(err error) {
			select {
			case errs <- err:
			default:
			}
		}
		wg.Add(4)
		go func() { // the far end: DSR and the input queue at random
			defer wg.Done()
			wr := rand.New(rand.NewSource(int64(round)))
			for {
				select {
				case <-stop:
					return
				default:
				}
				l.set(func(l *fakeDSRLine) { l.dsr, l.queue = wr.Intn(2) == 0, wr.Intn(2*dsrInputHigh) })
				time.Sleep(time.Duration(wr.Intn(3000)) * time.Microsecond)
			}
		}()
		go func() { // reader
			defer wg.Done()
			buf := make([]byte, 16)
			for {
				_, err := p.Read(buf)
				if errors.Is(err, ErrClosed) {
					return
				}
				if err != nil && !errors.Is(err, ErrTimeout) {
					report(fmt.Errorf("%s: Read: %w", desc, err))
					return
				}
			}
		}()
		go func() { // writer
			defer wg.Done()
			for {
				if _, err := p.Write([]byte("dsr")); err != nil {
					if !errors.Is(err, ErrClosed) {
						report(fmt.Errorf("%s: Write: %w", desc, err))
					}
					return
				}
			}
		}()
		go func() { // modem lines: DTR belongs to the flow control
			defer wg.Done()
			lines := p.(ModemLines)
			for {
				err := lines.SetDTR(true)
				if errors.Is(err, ErrClosed) {
					return
				}
				if !errors.Is(err, ErrLineInUse) {
					report(fmt.Errorf("%s: SetDTR under DTR/DSR: %v; want ErrLineInUse", desc, err))
					return
				}
				var errno syscall.Errno
				if _, err := lines.ModemStatus(); err != nil && !errors.Is(err, ErrClosed) && !errors.As(err, &errno) {
					report(fmt.Errorf("%s: ModemStatus: %v", desc, err))
					return
				}
			}
		}()

		time.Sleep(time.Duration(r.Intn(5000)) * time.Microsecond)
		if err := p.Close(); err != nil {
			t.Fatalf("%s: Close: %v", desc, err)
		}
		if _, err := p.Write([]byte("x")); !errors.Is(err, ErrClosed) {
			t.Fatalf("%s: Write after Close: %v", desc, err)
		}
		if err := p.(ModemLines).SetDTR(true); !errors.Is(err, ErrClosed) {
			t.Fatalf("%s: SetDTR after Close: %v", desc, err)
		}
		if suspended, _, _ := l.state(); suspended {
			t.Fatalf("%s: Close left the output suspended", desc)
		}
		close(stop)
		wg.Wait()
		_ = master.Close()
		<-drained
		close(errs)
		for err := range errs {
			t.Error(err)
		}
		if t.Failed() {
			return
		}
	}
	if after := openFDs(); beforeFDs >= 0 && after > beforeFDs {
		t.Fatalf("fd leak: %d open before, %d after", beforeFDs, after)
	}
}
