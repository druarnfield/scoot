package main

import (
	"errors"
	"fmt"
)

// serverProgram is Analysis Services' process. A runner has one server.
const serverProgram = "msmdsrv.exe"

// errNoCPU is under the error of a read whose server's CPU is not known. It
// stops the timing: a figure of 0.00 that nobody had read was once taken for
// a reading (#550).
var errNoCPU = errors.New("the server's CPU cannot be read, so the timing stopped")

// withKernel is read with what the server's process used in the kernel over
// each read, which is a part of what withCPU gives: the difference of used,
// the seconds of kernel time it has used since it began, before and after.
// It may be nothing over a read. Where it cannot be read the timing stops,
// as for the CPU.
func withKernel(read reader, used func() (float64, error)) reader {
	return func(l line, a arm, digest bool) (reading, error) {
		if a.played {
			// The server has no part in it.
			return read(l, a, digest)
		}
		before, err := used()
		if err != nil {
			return reading{}, fmt.Errorf("%w: its kernel time: %w", errNoCPU, err)
		}
		r, err := read(l, a, digest)
		if err != nil {
			return r, err
		}
		after, err := used()
		if err != nil {
			return r, fmt.Errorf("%w: its kernel time: %w", errNoCPU, err)
		}
		r.ServerKernel = after - before
		return r, nil
	}
}

// withCPU is read with what the server's process used over each read: the
// difference of used, the seconds of CPU it has used since it began, before
// and after.
func withCPU(read reader, used func() (float64, error)) reader {
	return func(l line, a arm, digest bool) (reading, error) {
		if a.played {
			// The server has no part in it.
			return read(l, a, digest)
		}
		before, err := used()
		if err != nil {
			return reading{}, fmt.Errorf("%w: %w", errNoCPU, err)
		}
		if before <= 0 {
			return reading{}, fmt.Errorf("%w: it is %.2f s before the read", errNoCPU, before)
		}
		r, err := read(l, a, digest)
		if err != nil {
			return r, err
		}
		after, err := used()
		if err != nil {
			return r, fmt.Errorf("%w: %w", errNoCPU, err)
		}
		if r.ServerCPU = after - before; r.ServerCPU <= 0 {
			return r, fmt.Errorf("%w: it was %.2f s before the read and %.2f s after", errNoCPU, before, after)
		}
		return r, nil
	}
}
