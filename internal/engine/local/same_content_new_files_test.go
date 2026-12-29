package local_test

// Two new files of one run with the same bytes both load under append, and
// the run warns as it does of a new file with a loaded file's bytes (the
// owner's ruling on the calls of file sources spec #394, entry 15; the fix
// pass). Every file is generated here, under made-up names.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestTwoNewFilesOfOneRunWithTheSameContentAreWarnedOf(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	// The first run of the target, where there is no list to compare with.
	s.put(t, "in/orders-nov.csv", mondayOrders)
	s.put(t, "in/orders-nov (1).csv", mondayOrders)
	s.put(t, "in/orders-oct.csv", tuesdayOrders)
	result, evs := s.run(t)
	loaded(t, result)
	said := warnedOnce(t, evs, engine.WarnSameContentLoaded)
	for _, want := range []string{
		"the data file in/orders-nov.csv has the same content as the data file in/orders-nov (1).csv, which this run reads as well",
		"both are new files and the 2 rows of each are loaded, so ", " holds them twice",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("the run warned\n  %s\nwant it to say\n  %s", said, want)
		}
	}
	if got, want := s.orderNumbers(t), "A-0001 A-0001 A-0002 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want %s: both files are loaded", got, want)
	}

	// A later run, which has a list: three new files of the same bytes are
	// two warnings, each of a file and the first that had its bytes, and a
	// file with no row is passed over.
	s.put(t, "in/orders-x1.csv", wednesdayOrders)
	s.put(t, "in/orders-x2.csv", wednesdayOrders)
	s.put(t, "in/orders-x3.csv", wednesdayOrders)
	s.put(t, "in/orders-y1.csv", ordersHeader)
	s.put(t, "in/orders-y2.csv", ordersHeader)
	result, evs = s.run(t)
	loaded(t, result)
	var lines []string
	for _, ev := range evs.list {
		if ev.Code != nil && *ev.Code == engine.WarnSameContentLoaded {
			lines = append(lines, ev.Message[:strings.Index(ev.Message, ", which")])
		}
	}
	sameLines(t, "the run warned of", lines, []string{
		"the data file in/orders-x2.csv has the same content as the data file in/orders-x1.csv",
		"the data file in/orders-x3.csv has the same content as the data file in/orders-x1.csv",
	})
}
