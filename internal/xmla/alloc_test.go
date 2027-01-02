package xmla_test

// What reading costs in Go's heap, held by ordinary tests (spec #123, section
// 15). Counts of allocations are the same on any machine; times are not, and
// no test looks at one.

import (
	"context"
	"math"
	"runtime"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// allocationCeilings is the most allocations reading one row of each workload
// may cost, on average and with its share of the frames' own. They were set
// from the first working client, each rounded up to a whole number, so one
// more allocation a row fails. Raise one only on purpose, and say why in the
// commit.
//
// They fell when every reply came compressed (#582): a sealed frame costs
// its allocations, a compressed reply is far fewer frames for its rows, and
// the decode stage reads each block into buffers it keeps.
var allocationCeilings = map[string]float64{
	xmlatest.NarrowTyped.Name: 8,
	xmlatest.WideMixed.Name:   31,
	xmlatest.LongStrings.Name: 9,
	xmlatest.UntypedMDX.Name:  15,
}

// streamed is a workload's rows, at the schema block, from a fake that writes
// them as they are read.
func streamed(tb testing.TB, w xmlatest.Workload, rows int) *xmla.Rows {
	tb.Helper()
	srv := xmlatest.Start(tb, xmlatest.Options{})
	srv.Stream(w.Statement, w.Document(1, rows).Write)
	conn, err := xmla.Open(context.Background(), config(srv))
	if err != nil {
		tb.Fatalf("Open: %v", err)
	}
	tb.Cleanup(func() { _ = conn.Close() })
	read, err := conn.Query(context.Background(), w.Statement)
	if err != nil {
		tb.Fatalf("Query: %v", err)
	}
	return read
}

// skipRows reads n rows and drops them.
func skipRows(tb testing.TB, rows *xmla.Rows, n int) {
	tb.Helper()
	for i := range n {
		if !rows.Next() {
			tb.Fatalf("the rows ended after %d of %d: %v", i, n, rows.Err())
		}
	}
}

// Acceptance check 16 of #123. The fake allocates nothing once its reply is
// under way, so every allocation counted is the client's.
func TestReadingARowAllocatesNoMoreThanItsCeiling(t *testing.T) {
	heldToItsCeiling(t, allocationCeilings, streamed)
}

// heldToItsCeiling reads each workload's rows as read gives them, and fails
// where a row costs more allocations than its ceiling, or so many fewer that
// the ceiling holds nothing.
func heldToItsCeiling(t *testing.T, ceilings map[string]float64, read func(tb testing.TB, w xmlatest.Workload, rows int) *xmla.Rows) {
	for _, w := range xmlatest.Workloads {
		t.Run(w.Name, func(t *testing.T) {
			// Whole turns of the generator's block, after one to let every
			// buffer reach its size.
			const warm, counted = 256, 2 * 256
			rows := read(t, w, warm+counted+1)
			skipRows(t, rows, warm)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			skipRows(t, rows, counted)
			runtime.ReadMemStats(&after)
			_ = rows.Close()

			perRow := float64(after.Mallocs-before.Mallocs) / counted
			t.Logf("%.3f allocations a row", perRow)
			if ceiling := ceilings[w.Name]; perRow > ceiling {
				t.Errorf("reading a row allocates %.2f times, and its ceiling is %.0f", perRow, ceiling)
			} else if math.Ceil(perRow) < ceiling {
				t.Errorf("reading a row allocates only %.2f times: lower its ceiling of %.0f to %.0f, or the next change can give it back unseen", perRow, ceiling, math.Ceil(perRow))
			}
		})
	}
}

// Memory follows the rows in flight and not the length of the result: what
// the heap holds after a quarter of a long result is what it holds at its
// end.
func TestTheHeapStaysFlatOverALongResult(t *testing.T) {
	staysFlat(t, streamed, func(w xmlatest.Workload) xmlatest.Document { return w.Document(1, 256) })
}

// staysFlat reads a long reply of each workload as read gives its rows, and
// fails where the heap holds more late in the reply than it held after the
// first quarter. sample is 256 rows of the reply as it is on the wire, for
// its bytes a row.
func staysFlat(t *testing.T, read func(tb testing.TB, w xmlatest.Workload, rows int) *xmla.Rows, sample func(xmlatest.Workload) xmlatest.Document) {
	for _, w := range xmlatest.Workloads {
		t.Run(w.Name, func(t *testing.T) {
			// 8 MB of reply, many times every buffer the client has.
			perRow := int(sample(w).Len() / 256)
			quarter := 2 << 20 / perRow
			rows := read(t, w, 4*quarter+1)

			held := make([]uint64, 4)
			for i := range held {
				skipRows(t, rows, quarter)
				runtime.GC()
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				held[i] = m.HeapAlloc
			}
			_ = rows.Close()

			// A forty-eighth of what is read between the first and the last.
			const slack = 128 << 10
			for i, h := range held {
				if h > held[0]+slack {
					t.Errorf("after %d rows the heap holds %d bytes, and after %d it held %d", (i+1)*quarter, h, quarter, held[0])
				}
			}
		})
	}
}
