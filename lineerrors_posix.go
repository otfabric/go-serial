//go:build darwin || linux || freebsd || openbsd || netbsd

// SPDX-License-Identifier: MIT

package serial

import "fmt"

// LineErrors returns the counts of flagged characters since the port was
// opened (Linux: TIOCGICOUNT).
func (p *port) LineErrors() (LineErrors, error) {
	fd, _, err := p.begin()
	if err != nil {
		return LineErrors{}, err
	}
	defer p.end()
	now, err := readLineErrors(fd)
	if err != nil {
		return LineErrors{}, fmt.Errorf("serial: line errors: %w", err)
	}
	return now.Sub(p.lineErrorBase), nil
}
