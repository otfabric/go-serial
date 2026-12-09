// SPDX-License-Identifier: MIT

package serial

import "testing"

func TestLineErrorsSubAndAny(t *testing.T) {
	now := LineErrors{Framing: 5, Parity: 3, Overrun: 1, BufferOverrun: 2, Break: 4}
	base := LineErrors{Framing: 2, Parity: 3, Overrun: 4}
	got := now.Sub(base)
	if want := (LineErrors{Framing: 3, BufferOverrun: 2, Break: 4}); got != want {
		t.Fatalf("Sub: %+v, want %+v", got, want)
	}
	if !got.Any() || (LineErrors{}).Any() {
		t.Fatal("Any")
	}
}

func TestCommErrorFlagsCount(t *testing.T) {
	var e LineErrors
	addCommErrors(&e, commFrame|commRxParity)
	addCommErrors(&e, commFrame|commOverrun|commRxOver|commBreak)
	addCommErrors(&e, 0)
	if want := (LineErrors{Framing: 2, Parity: 1, Overrun: 1, BufferOverrun: 1, Break: 1}); e != want {
		t.Fatalf("%+v, want %+v", e, want)
	}
}
