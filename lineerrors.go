// SPDX-License-Identifier: MIT

package serial

// LineErrors counts the characters the port's receiver flagged since the port
// was opened: a framing error (no stop bit where one belongs: a different baud
// rate or character size, or noise), a parity error (the parity bit does not
// match), an overrun (the UART lost characters it had no room for), a buffer
// overrun (the driver's receive buffer was full) and a break (the line held at
// space for longer than a character).
//
// What a flagged character reads as depends on the platform: on Linux, with
// parity checking on (Config.Parity even or odd), a framing or parity error
// and a break read as a 0 byte; without it a framing error reads as the
// character received.
type LineErrors struct {
	Framing       uint64
	Parity        uint64
	Overrun       uint64
	BufferOverrun uint64
	Break         uint64
}

// Any reports whether any count is not zero.
func (e LineErrors) Any() bool { return e != LineErrors{} }

// Sub returns the counts since an earlier reading: e minus before, each count
// at least 0.
func (e LineErrors) Sub(before LineErrors) LineErrors {
	sub := func(a, b uint64) uint64 {
		if a < b {
			return 0
		}
		return a - b
	}
	return LineErrors{
		Framing:       sub(e.Framing, before.Framing),
		Parity:        sub(e.Parity, before.Parity),
		Overrun:       sub(e.Overrun, before.Overrun),
		BufferOverrun: sub(e.BufferOverrun, before.BufferOverrun),
		Break:         sub(e.Break, before.Break),
	}
}

// LineErrorCounter is implemented by the port Open returns on Linux and
// Windows (p.(serial.LineErrorCounter)). On macOS and the BSDs LineErrors
// returns ErrUnsupportedPlatform; a device that keeps no counters (a
// pseudo-terminal) returns the operating system's error, wrapped as
// "serial: line errors: …".
type LineErrorCounter interface {
	// LineErrors returns the counts since the port was opened.
	LineErrors() (LineErrors, error)
}
