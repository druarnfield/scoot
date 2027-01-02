package xmla_test

// What reading a binary XML reply costs in Go's heap, beside the text
// reader's ceilings in alloc_test.go (the SSAS reader spec #581: the budget
// of the read path). The binary reader takes no memory for a cell in the
// steady state: a number, a date and a boolean are made of their stored
// bytes, and a string is cut from a block that many strings share.

import (
	"context"
	"math"
	"runtime"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// binaryAllocationCeilings is the most allocations reading one row of each
// workload from binary XML may cost, on average and with its share of the
// frames' own. Each is set as allocationCeilings are: rounded up to a whole
// number, so one more allocation a row fails. Raise one only on purpose,
// and say why in the commit.
var binaryAllocationCeilings = map[string]float64{
	xmlatest.NarrowTyped.Name: 1,
	xmlatest.WideMixed.Name:   1,
	// A row of this workload is 24 KB of binary XML, twice its text: three
	// or four sealed frames, which cost their allocations here as they do
	// under the text reader's ceilings, and a third of a block of strings.
	xmlatest.LongStrings.Name: 6,
	xmlatest.UntypedMDX.Name:  1,
}

// streamedBinary is a workload's rows, at the schema block, from a fake
// that writes them in binary XML as they are read.
func streamedBinary(tb testing.TB, w xmlatest.Workload, rows int) *xmla.Rows {
	tb.Helper()
	doc := w.Document(1, rows)
	twin, err := doc.Binary()
	if err != nil {
		tb.Fatal(err)
	}
	srv := xmlatest.Start(tb, xmlatest.Options{})
	srv.StreamInBinary(w.Statement, doc.Write, twin.Write)
	conn, err := xmla.Open(context.Background(), config(srv))
	if err != nil {
		tb.Fatalf("Open: %v", err)
	}
	tb.Cleanup(func() { _ = conn.Close() })
	read, err := conn.QueryAs(context.Background(), w.Statement, xmla.Binary)
	if err != nil {
		tb.Fatalf("QueryAs: %v", err)
	}
	return read
}

// The fake allocates nothing once its reply is under way, so every
// allocation counted is the client's.
func TestReadingARowOfBinaryXMLAllocatesNoMoreThanItsCeiling(t *testing.T) {
	for _, w := range xmlatest.Workloads {
		t.Run(w.Name, func(t *testing.T) {
			const warm, counted = 256, 2 * 256
			rows := streamedBinary(t, w, warm+counted+1)
			skipRows(t, rows, warm)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			skipRows(t, rows, counted)
			runtime.ReadMemStats(&after)
			_ = rows.Close()

			perRow := float64(after.Mallocs-before.Mallocs) / counted
			t.Logf("%.3f allocations a row", perRow)
			if ceiling := binaryAllocationCeilings[w.Name]; perRow > ceiling {
				t.Errorf("reading a row allocates %.2f times, and its ceiling is %.0f", perRow, ceiling)
			} else if math.Ceil(perRow) < ceiling {
				t.Errorf("reading a row allocates only %.2f times: lower its ceiling of %.0f to %.0f, or the next change can give it back unseen", perRow, ceiling, math.Ceil(perRow))
			}
		})
	}
}

// The rows of a workload read from binary XML are the rows read from text.
func TestAWorkloadReadsTheSameFromBinaryXML(t *testing.T) {
	for _, w := range xmlatest.Workloads {
		t.Run(w.Name, func(t *testing.T) {
			const rows = 600
			text, binary := streamed(t, w, rows), streamedBinary(t, w, rows)
			sameRead(t, readOf{columns: text.Columns(), rows: readAll(t, text)}, readOf{columns: binary.Columns(), rows: readAll(t, binary)})
		})
	}
}
