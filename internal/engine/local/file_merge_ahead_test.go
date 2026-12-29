package local_test

// A merge over data files that keeps the newest row of each key, where the
// age of a row is a part of its file's name (the owner's ruling on the calls
// of file sources spec #394, entry 3; the fix pass): a file named for a day
// still to come is an ordinary file, and is not held to the day-ahead check
// of a watermark that is a column of the data. Every file is generated here,
// under made-up names.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAFileNamedForADayStillToComeLoadsUnderNewest(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDatedDrop(t, f, "watermark: day\nduplicate_keys: newest\n")
	s.put(t, "in/orders-2026-11-03.csv", ordersHeader+order("A-0001", 5)+order("A-0002", 1))
	loaded(t, first(s.run(t)))
	// A forecast for a year that is far off.
	s.put(t, "in/orders-2062-12-31.csv", ordersHeader+order("A-0001", 9))
	result, evs := s.run(t)
	loaded(t, result)
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", said)
	}
	if got, want := s.units(t), "A-0001=9 A-0002=1"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	// It is the newest row of its key until a file of a later day has one.
	s.put(t, "in/orders-2026-11-04.csv", ordersHeader+order("A-0001", 6)+order("A-0002", 2))
	loaded(t, first(s.run(t)))
	if got, want := s.units(t), "A-0001=9 A-0002=2"; got != want {
		t.Errorf("after an earlier day's file the target holds %s, want %s", got, want)
	}
}

// Where the age of a row is a column of the data, a date far ahead still
// fails the check, as it does for a table.
func TestARowOfADataFileDatedFarAheadStillFailsUnderNewest(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDatedDrop(t, f, "watermark: ordered_on\nduplicate_keys: newest\n")
	s.put(t, "in/orders-2026-11-03.csv", ordersHeader+"A-0001,5,1.00,yes,2062-12-31,\n")
	message := fileRunFailed(t, first(s.run(t)), engine.FailCheckFailed)
	if want := "1 row holds a date more than a day ahead of scoot's clock"; !strings.Contains(message, want) {
		t.Errorf("the failure is %q, want it to say %q", message, want)
	}
}
