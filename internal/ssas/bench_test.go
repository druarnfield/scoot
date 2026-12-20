package ssas_test

// The whole extract (SSAS spec #123, section 15): the client, the table
// function and a DuckDB table. A tool for comparing two versions on one
// machine, as BenchmarkClient in internal/xmla is.

import (
	"context"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// BenchmarkExtract stages a reply of 10,000,000 rows of the wide mixed
// workload, or of as many as SCOOT_BENCH_EXTRACT_ROWS says.
func BenchmarkExtract(b *testing.B) {
	w := xmlatest.WideMixed
	b.Run(w.Name, func(b *testing.B) {
		rows := xmlatest.BenchmarkRows(b, "SCOOT_BENCH_EXTRACT_ROWS", 10_000_000)
		doc := w.Document(1, rows)
		srv := xmlatest.Start(b, xmlatest.Options{})
		srv.Stream(w.Statement, doc.Write)
		ctx := context.Background()
		conn, err := ssas.Open(ctx, config(srv))
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(conn.Close)
		db, err := duck.Open(ctx, duck.Options{TempDir: b.TempDir()})
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { _ = db.Close() })

		measured := xmlatest.Measure(b, rows, doc.Len())
		for b.Loop() {
			st, err := conn.Query(ctx, w.Statement, time.Hour)
			if err != nil {
				b.Fatal(err)
			}
			n, err := st.Stage(ctx, db, "extract", ssas.Staging{Names: serverNames(st)})
			if err != nil || n != int64(rows) {
				b.Fatalf("staged %d rows of %d: %v", n, rows, err)
			}
			b.StopTimer()
			if _, err := db.ExecContext(ctx, "DROP TABLE extract"); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
		}
		measured.Report()
		b.ReportMetric(peakRSS(b)/(1<<20), "peak-RSS-MiB")
	})
}

// peakRSS is the most memory the process has held since it started, as the
// OS counts it. It takes in DuckDB's, which Go's heap does not show, and a few
// MB that are the fake's.
func peakRSS(b *testing.B) float64 {
	b.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		b.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		return float64(usage.Maxrss) // bytes there, KiB on Linux
	}
	return float64(usage.Maxrss) * 1024
}
