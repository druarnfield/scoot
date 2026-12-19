package xmlatest

import (
	"os"
	"runtime"
	"strconv"
	"testing"
)

// BenchmarkRows is how many rows a benchmark's reply has: what the variable
// says, or usual when it is not set.
func BenchmarkRows(b *testing.B, variable string, usual int) int {
	b.Helper()
	text := os.Getenv(variable)
	if text == "" {
		return usual
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		b.Fatalf("%s is %q, not a number of rows", variable, text)
	}
	return n
}

// Measurement is what a benchmark reports for each row read.
type Measurement struct {
	b      *testing.B
	rows   int
	before runtime.MemStats
}

// Measure starts a measurement of a benchmark whose every turn reads a reply
// of that many rows and bytes. Call it when all is set up, right before the
// loop.
func Measure(b *testing.B, rows int, bytes int64) *Measurement {
	b.SetBytes(bytes) // MB/s
	m := &Measurement{b: b, rows: rows}
	runtime.ReadMemStats(&m.before)
	return m
}

// Report reports rows a second, and allocations and bytes allocated a row.
// Call it right after the loop.
func (m *Measurement) Report() {
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	rows := float64(m.rows) * float64(m.b.N)
	m.b.ReportMetric(rows/m.b.Elapsed().Seconds(), "rows/s")
	m.b.ReportMetric(float64(after.Mallocs-m.before.Mallocs)/rows, "allocs/row")
	m.b.ReportMetric(float64(after.TotalAlloc-m.before.TotalAlloc)/rows, "heap-B/row")
}
