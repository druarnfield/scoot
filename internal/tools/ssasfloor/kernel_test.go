package main

import (
	"errors"
	"strings"
	"testing"
)

// What the server's process used in the kernel over a read is the
// difference of two readings, as its CPU is. It is reported beside the CPU
// (#597), to tell the server's own work from the handing over of its bytes.
func TestTheServersKernelTimeIsReadAroundEachRead(t *testing.T) {
	used := 40.0
	read := withKernel(func(line, arm, bool) (reading, error) { used += 0.75; return reading{Seconds: 1, ServerCPU: 3}, nil },
		func() (float64, error) { return used, nil })
	r, err := read(grid, released, false)
	if err != nil || r.ServerKernel != 0.75 || r.ServerCPU != 3 || r.Seconds != 1 {
		t.Errorf("the read gave %+v, %v", r, err)
	}
	// A read from the playback has no server.
	if r, err := read(besideItsPlayback, playedBack, false); err != nil || r.ServerKernel != 0 {
		t.Errorf("a read from the playback gave %+v, %v", r, err)
	}
	// A figure that cannot be read stops the timing, as the CPU's does.
	gone := withKernel(func(line, arm, bool) (reading, error) { return reading{}, nil },
		func() (float64, error) { return 0, errors.New("no process is msmdsrv.exe") })
	if _, err := gone(grid, released, false); !errors.Is(err, errNoCPU) {
		t.Errorf("a kernel time that cannot be read gave %v", err)
	}
}

// The summary gives, beside the server's CPU of each arm, how much of it was
// in the kernel.
func TestTheSummaryGivesTheServersKernelTimeBesideItsCPU(t *testing.T) {
	f := &encoded{}
	read := func(l line, a arm, digest bool) (reading, error) {
		r, err := f.read(l, a, digest)
		r.ServerCPU, r.ServerKernel = 8, 1
		if a.asks == asksBinary {
			r.ServerCPU, r.ServerKernel = 2, 0.5
		}
		return r, err
	}
	text, err := floor([]line{underEach}, read, "A Processor 9000", &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| line | the other arm | read by | the other arm's CPU, middle | of it in the kernel | this read's CPU, middle | of it in the kernel | ratio, middle (least to most) |",
		"| dense under each response encoding | 0.3.2 | this build, binary | 8.00 s | 1.00 s | 2.00 s | 0.50 s | 0.25 (0.25 to 0.25) |",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
}
