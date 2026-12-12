//go:build darwin || linux || freebsd || openbsd || netbsd

// SPDX-License-Identifier: MIT

package serial

import (
	"errors"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeDSRLine replaces the modem, output and input-queue ioctls with a line
// whose DSR, DTR, output state and input queue a test sets and reads, from
// any goroutine.
type fakeDSRLine struct {
	mu        sync.Mutex
	dsr, dtr  bool
	suspended bool
	queue     int
	failGet   error
	failSet   error
	failOut   error
	failQueue error
	samples   int
}

func (l *fakeDSRLine) install(t *testing.T) {
	t.Helper()
	modem, out, queue := modemIoctl, outputIoctl, inputQueueIoctl
	t.Cleanup(func() { modemIoctl, outputIoctl, inputQueueIoctl = modem, out, queue })
	modemIoctl = func(_ int, req uintptr, bits *int32) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		switch req {
		case syscall.TIOCMGET:
			if l.failGet != nil {
				return l.failGet
			}
			l.samples++
			*bits = 0
			if l.dsr {
				*bits |= syscall.TIOCM_DSR
			}
			if l.dtr {
				*bits |= syscall.TIOCM_DTR
			}
		case syscall.TIOCMBIS, syscall.TIOCMBIC:
			if l.failSet != nil {
				return l.failSet
			}
			if *bits != syscall.TIOCM_DTR {
				t.Errorf("modem ioctl %#x on bits %#x; want DTR only", req, *bits)
			}
			l.dtr = req == syscall.TIOCMBIS
		default:
			t.Errorf("unexpected modem ioctl %#x", req)
		}
		return nil
	}
	outputIoctl = func(_ int, on bool) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.failOut != nil {
			return l.failOut
		}
		l.suspended = !on
		return nil
	}
	inputQueueIoctl = func(int) (int, error) {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.queue, l.failQueue
	}
}

func (l *fakeDSRLine) set(f func(l *fakeDSRLine)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f(l)
}

func (l *fakeDSRLine) state() (suspended, dtr bool, samples int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.suspended, l.dtr, l.samples
}

// TestDSRFlowStep: output is suspended while DSR is low and resumed when it
// rises; DTR drops at dsrInputHigh unread bytes and rises again only at
// dsrInputLow.
func TestDSRFlowStep(t *testing.T) {
	l := &fakeDSRLine{}
	l.install(t)
	f := &dsrFlow{fd: 7}
	steps := []struct {
		name          string
		dsr           bool
		queue         int
		suspended, dt bool
	}{
		{"DSR low at open: output held, DTR raised", false, 0, true, true},
		{"DSR rises: output resumes", true, 0, false, true},
		{"input below the high level: DTR stays", true, dsrInputHigh - 1, false, true},
		{"input at the high level: DTR drops", true, dsrInputHigh, false, false},
		{"input between the levels: DTR stays low", true, dsrInputLow + 1, false, false},
		{"input at the low level: DTR rises", true, dsrInputLow, false, true},
		{"DSR drops again: output held", false, 0, true, true},
		{"DSR still low: output still held", false, 0, true, true},
	}
	for _, s := range steps {
		l.set(func(l *fakeDSRLine) { l.dsr, l.queue = s.dsr, s.queue })
		if err := f.step(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		suspended, dtr, _ := l.state()
		if suspended != s.suspended || dtr != s.dt || f.held != s.suspended || f.dtr != s.dt {
			t.Fatalf("%s: suspended %v (held %v), DTR %v (%v); want %v, %v", s.name, suspended, f.held, dtr, f.dtr, s.suspended, s.dt)
		}
	}
	f.release()
	if suspended, _, _ := l.state(); suspended || f.held {
		t.Fatal("release left the output suspended")
	}
}

// TestDSRFlowStepErrors: each ioctl's failure is returned, wrapped with what
// it was for, and leaves the recorded state as the line is.
func TestDSRFlowStepErrors(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name  string
		setup func(l *fakeDSRLine, f *dsrFlow)
		want  string
	}{
		{"modem status", func(l *fakeDSRLine, _ *dsrFlow) { l.failGet = boom }, "modem status: boom"},
		{"output", func(l *fakeDSRLine, _ *dsrFlow) { l.failOut = boom }, "suspend or resume output: boom"},
		{"input queue", func(l *fakeDSRLine, _ *dsrFlow) { l.dsr = true; l.failQueue = boom }, "input queue: boom"},
		{"raise DTR", func(l *fakeDSRLine, _ *dsrFlow) { l.dsr = true; l.failSet = boom }, "set DTR: boom"},
		{"drop DTR", func(l *fakeDSRLine, f *dsrFlow) { l.dsr, l.queue, l.failSet, f.dtr = true, dsrInputHigh, boom, true }, "set DTR: boom"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := &fakeDSRLine{}
			l.install(t)
			f := &dsrFlow{fd: 7}
			c.setup(l, f)
			dtr := f.dtr
			err := f.step()
			if !errors.Is(err, boom) || err.Error() != c.want {
				t.Fatalf("step = %v; want %q", err, c.want)
			}
			if f.held || f.dtr != dtr {
				t.Fatalf("state changed on failure: held %v, DTR %v", f.held, f.dtr)
			}
		})
	}
}

// TestDSRFlowSamples: started, the flow control holds the output while DSR
// is low and resumes it on its own when DSR rises; halt stops the sampling
// and leaves the output resumed.
func TestDSRFlowSamples(t *testing.T) {
	l := &fakeDSRLine{}
	l.install(t)
	f, err := startDSRFlow(7)
	if err != nil {
		t.Fatal(err)
	}
	if suspended, dtr, _ := l.state(); !suspended || !dtr {
		t.Fatalf("after start: suspended %v, DTR %v; want true, true", suspended, dtr)
	}
	l.set(func(l *fakeDSRLine) { l.dsr = true })
	waitFor(t, "the output resumed", func() bool { s, _, _ := l.state(); return !s })
	l.set(func(l *fakeDSRLine) { l.queue = dsrInputHigh })
	waitFor(t, "DTR dropped", func() bool { _, d, _ := l.state(); return !d })
	l.set(func(l *fakeDSRLine) { l.dsr, l.queue = false, 0 })
	waitFor(t, "the output held and DTR raised", func() bool { s, d, _ := l.state(); return s && d })
	f.halt()
	suspended, _, samples := l.state()
	if suspended {
		t.Fatal("halt left the output suspended")
	}
	time.Sleep(5 * dsrPoll)
	if _, _, after := l.state(); after != samples {
		t.Fatalf("sampled %d more times after halt", after-samples)
	}
}

// TestDSRFlowKeepsSamplingThroughErrors: a failed sample does not stop the
// sampling.
func TestDSRFlowKeepsSamplingThroughErrors(t *testing.T) {
	l := &fakeDSRLine{dsr: true}
	l.install(t)
	f, err := startDSRFlow(7)
	if err != nil {
		t.Fatal(err)
	}
	defer f.halt()
	l.set(func(l *fakeDSRLine) { l.failQueue = errors.New("gone") })
	_, _, before := l.state()
	waitFor(t, "two more samples", func() bool { _, _, n := l.state(); return n >= before+2 })
	l.set(func(l *fakeDSRLine) { l.failQueue, l.dsr = nil, false })
	waitFor(t, "the output held", func() bool { s, _, _ := l.state(); return s })
}

// TestDSRFlowStartFails: a port whose modem lines cannot be read does not
// start, and says why.
func TestDSRFlowStartFails(t *testing.T) {
	l := &fakeDSRLine{failGet: syscall.ENOTTY}
	l.install(t)
	if _, err := startDSRFlow(7); !errors.Is(err, syscall.ENOTTY) || err.Error() != "flow control dtr-dsr: modem status: "+syscall.ENOTTY.Error() {
		t.Fatalf("startDSRFlow = %v", err)
	}
}

// TestOpenDTRDSR: a port opened with DTR/DSR flow control holds its output
// while DSR is low, Close stops the sampling, and a port whose modem lines
// cannot be read fails Open with the operating system's error.
func TestOpenDTRDSR(t *testing.T) {
	master, slave, err := openPTY()
	if err != nil {
		skipNoPTY(t, err)
	}
	defer func() { _ = master.Close() }()

	l := &fakeDSRLine{}
	l.install(t)
	p, err := Open(&Config{Address: slave, BaudRate: 9600, FlowControl: FlowDTRDSR, Timeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if suspended, dtr, _ := l.state(); !suspended || !dtr {
		t.Fatalf("after Open: suspended %v, DTR %v; want true, true", suspended, dtr)
	}
	if err := p.(ModemLines).SetDTR(false); !errors.Is(err, ErrLineInUse) {
		t.Fatalf("SetDTR under DTR/DSR = %v; want ErrLineInUse", err)
	}
	l.set(func(l *fakeDSRLine) { l.dsr = true })
	waitFor(t, "the output resumed", func() bool { s, _, _ := l.state(); return !s })
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if pp := p.(*port); pp.flow != nil {
		t.Fatal("Close kept the flow control")
	}

	l.set(func(l *fakeDSRLine) { l.failGet = syscall.ENOTTY })
	if _, err := Open(&Config{Address: slave, FlowControl: FlowDTRDSR}); !errors.Is(err, syscall.ENOTTY) ||
		errors.Is(err, ErrUnsupportedPlatform) || errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("Open without modem lines = %v; want the OS error", err)
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(dsrPoll) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}
