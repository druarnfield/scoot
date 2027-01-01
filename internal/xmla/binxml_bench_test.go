package xmla

// The decoder's rate against the text scanner's (ticket #572), offline: each
// reads the same statement's reply from memory, every cell to a Value, and
// drops it. CAPTURES names the directory of a run's captures.

import (
	"bytes"
	"os"
	"sort"
	"testing"
)

func BenchmarkOffline(b *testing.B) {
	dir := os.Getenv("CAPTURES")
	if dir == "" {
		b.Skip("CAPTURES is not set")
	}
	pairs := offlinePairs(b, dir)
	var names []string
	for name := range pairs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		text, sx := unsealed(b, pairs[name][0]), unsealed(b, pairs[name][1])
		if len(text) < 4<<20 {
			continue
		}
		rows, err := DrainText(text)
		if err != nil {
			b.Logf("%s is not timed: the text reader ended with %v", name, err)
			continue
		}
		if n, err := DrainSX(bytes.NewReader(sx)); err != nil || n != rows {
			b.Logf("%s is not timed: binary gave %d rows of %d: %v", name, n, rows, err)
			continue
		}
		run := func(side string, input []byte, drain func() (int, error)) {
			b.Run(name+"/"+side, func(b *testing.B) {
				b.SetBytes(int64(len(input)))
				b.ReportAllocs()
				for b.Loop() {
					if n, err := drain(); err != nil || n != rows {
						b.Fatalf("%d rows of %d: %v", n, rows, err)
					}
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(rows), "ns/row")
				b.ReportMetric(float64(rows)*float64(b.N)/b.Elapsed().Seconds(), "rows/s")
			})
		}
		run("text", text, func() (int, error) { return DrainText(text) })
		run("binary", sx, func() (int, error) { return DrainSX(bytes.NewReader(sx)) })
	}
}
