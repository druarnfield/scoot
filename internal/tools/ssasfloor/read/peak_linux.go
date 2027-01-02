package main

import (
	"fmt"
	"syscall"
)

// peakMemory is the most memory this process has held so far, in bytes: its
// peak resident set.
func peakMemory() (int64, error) {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		return 0, fmt.Errorf("the peak memory: %w", err)
	}
	return u.Maxrss << 10, nil
}
