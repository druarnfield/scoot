package extract_test

// A cancel that arrives as a data file's read ends (the fix pass of file
// sources spec #394).

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/druarnfield/scoot/internal/extract"
)

// cancelledAfter is a context that says it is cancelled from the nth time it
// is asked on: a cancel that arrives at one exact place in an extract, which
// no timer could put there.
type cancelledAfter struct {
	context.Context
	asked atomic.Int64
	n     int64
}

func (c *cancelledAfter) Err() error {
	if c.asked.Add(1) > c.n {
		return context.Canceled
	}
	return nil
}

// An extract that was cancelled never ends as one that read no row: wherever
// the cancel arrives, the extract fails.
func TestAnExtractOfDataFilesCancelledAnywhereFailsAndNeverEndsAsOneOfNoRows(t *testing.T) {
	// One file whose name gives the rows nothing is read straight into the
	// extract table, and any other file set by way of a table for each file.
	for name, c := range map[string]struct {
		pattern string
		files   map[string]string
	}{
		"one file":                  {"*.csv", map[string]string{"1.csv": "units\n1\n2\n"}},
		"one file with a name part": {"{n}.csv", map[string]string{"1.csv": "units\n1\n2\n"}},
		"two files":                 {"*.csv", map[string]string{"1.csv": "units\n1\n2\n", "2.csv": "units\n3\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			// A cancel at each place the extract asks, until one runs to its
			// end without being asked that often.
			for n := int64(0); n < 200; n++ {
				query, _ := pick(t, duckDB(t), c.files, extract.Files{Pattern: c.pattern}, extract.Progress{})
				ctx := &cancelledAfter{Context: context.Background(), n: n}
				rows, err := query.Extract(ctx, "stage")
				if ctx.asked.Load() <= n {
					if err != nil || rows == 0 {
						t.Fatalf("the extract that was never cancelled read %d rows and failed with %v", rows, err)
					}
					return
				}
				if err == nil && rows == 0 {
					t.Fatalf("cancelled the %s time it was asked, the extract ended with no rows and no error", ordinal(n+1))
				}
			}
			t.Fatal("the extract asked whether it was cancelled 200 times")
		})
	}
}

func ordinal(n int64) string {
	switch n {
	case 1:
		return "1st"
	case 2:
		return "2nd"
	case 3:
		return "3rd"
	}
	return fmt.Sprint(n) + "th"
}
