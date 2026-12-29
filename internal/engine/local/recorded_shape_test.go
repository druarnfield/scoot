package local_test

// What scoot's records keep of a data file that is not the shape its pipeline
// declares: not the names in the row taken for a header, which are values
// where a file came without its header (file sources spec #394, section 20;
// the owner's decision of 29 December 2026).

import (
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestTheNamesInARowTakenForAHeaderAreNotWrittenToScootsRecords(t *testing.T) {
	t.Parallel()
	t.Run("a CSV file that came without its header", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		s := newShare(t, f, "orders.csv")
		s.put(t, "orders.csv", "KX-7001,5,10.00,yes,2026-12-01,2026-12-01 08:00:00\nKX-7002,6,11.00,no,2026-12-01,2026-12-01 09:00:00\n")
		result, sink := s.run(t)
		textsNotRecorded(t, f, result, sink, engine.FailExtractFailed, []string{"KX-7001", "2026-12-01 08:00:00"}, []string{
			"the data file orders.csv has no column order_no, units, net,", "its header names 6 columns; the names are in the run's log, and are not kept in scoot's records",
		})
	})
}
