package local_test

// A Parquet value finer than 100 nanoseconds is cut to what its column
// holds, as every other read of scoot's cuts a fraction (the owner's ruling
// on the calls of file sources spec #394, entry 13; the fix pass). Every
// file is generated here, under made-up names.

import (
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAParquetTimeFinerThanAHundredNanosecondsIsCut(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "full", "")
	// Cut, not rounded: the last two digits go, before 1970 too, and a time
	// a moment before midnight stays in its day.
	s.putParquet(t, "in/orders-1.parquet", `SELECT 1 AS n, TIMESTAMP_NS '2026-03-04 05:06:07.123456789' AS at, TIMESTAMP_NS '1969-12-31 23:59:59.999999999' AS before,
	'23:59:59.999999999'::TIME_NS AS at_time, '2026-03-04 05:06:07.123456799+00'::TIMESTAMPTZ_NS AS at_utc`)
	result, evs := s.run(t)
	loaded(t, result)
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", said)
	}
	sameLines(t, "the target's columns are", s.targetColumns(t), []string{
		"n int NULL", "at datetime2(7) NULL", "before datetime2(7) NULL", "at_time time(7) NULL", "at_utc datetimeoffset(7) NULL",
	})
	sameLines(t, "the target holds", s.targetRows(t, "n", "CONVERT(nvarchar(40), at, 121)", "CONVERT(nvarchar(40), before, 121)", "CONVERT(nvarchar(40), at_time)", "CONVERT(nvarchar(40), at_utc, 121)"), []string{
		"2026-03-04 05:06:07.1234567 | 1969-12-31 23:59:59.9999999 | 23:59:59.9999999 | 2026-03-04 05:06:07.1234567 +00:00",
	})
}
