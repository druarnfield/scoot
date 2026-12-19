package xmla_test

// The client alone (spec #123, section 15): Query to the last row, the values
// dropped. A tool for comparing two clients on one machine, and no promise of
// a speed: the fake seals every frame in the same process. Read a profile
// without its functions (make bench-ssas-profile). CI runs no benchmark.

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// BenchmarkClient reads a reply of 1,000,000 rows of each workload, or of as
// many as SCOOT_BENCH_ROWS says.
func BenchmarkClient(b *testing.B) {
	for _, w := range xmlatest.Workloads {
		b.Run(w.Name, func(b *testing.B) {
			rows := xmlatest.BenchmarkRows(b, "SCOOT_BENCH_ROWS", 1_000_000)
			doc := w.Document(1, rows)
			srv := xmlatest.Start(b, xmlatest.Options{})
			srv.Stream(w.Statement, doc.Write)
			conn, err := xmla.Open(context.Background(), config(srv))
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = conn.Close() })

			measured := xmlatest.Measure(b, rows, doc.Len())
			for b.Loop() {
				read, err := conn.Query(context.Background(), w.Statement)
				if err != nil {
					b.Fatal(err)
				}
				n := 0
				for read.Next() {
					n++
				}
				if err := read.Err(); err != nil || n != rows {
					b.Fatalf("read %d rows of %d: %v", n, rows, err)
				}
			}
			measured.Report()
		})
	}
}
