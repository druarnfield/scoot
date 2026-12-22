package ssas_test

import "testing"

// peakRSS is not read on Windows, which has no getrusage: the benchmark
// reports no peak there rather than a made-up one.
func peakRSS(*testing.B) (float64, bool) { return 0, false }
