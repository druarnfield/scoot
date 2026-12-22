//go:build !windows

package ssas_test

import (
	"runtime"
	"syscall"
	"testing"
)

// peakRSS is the most memory the process has held since it started, as the
// OS counts it. It takes in DuckDB's, which Go's heap does not show, and a few
// MB that are the fake's.
func peakRSS(b *testing.B) (float64, bool) {
	b.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		b.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		return float64(usage.Maxrss), true // bytes there, KiB on Linux
	}
	return float64(usage.Maxrss) * 1024, true
}
