package local_test

// A listed name that fits the file pattern only when case is ignored is not
// read, since a name's case counts, and plan and the run say so (the owner's
// ruling on the calls of file sources spec #394, entry 5; the fix pass).
// Every file is generated here, under made-up names.

import (
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestANameThatFitsOnlyWhenCaseIsIgnoredIsNotReadAndIsWarnedOf(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs a file system that keeps two names apart by their case")
	}
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/ORDERS-2.CSV", tuesdayOrders)
	s.put(t, "in/orders-3.Csv", wednesdayOrders)
	s.put(t, "in/notes.txt", "no data\n")
	s.put(t, "in/.orders-9.CSV", "hidden\n")

	const want = "2 names listed on the source share fit in/orders-*.csv only when case is ignored, and are not read: in/ORDERS-2.CSV, in/orders-3.Csv; " +
		"a name's case counts: rename the files, or write the pattern as they are named"
	entry := s.ordersPlan(t)
	said := ""
	for _, w := range entry.Warnings {
		if w.Code == engine.WarnFileNameCase {
			said = w.Message
		}
	}
	if said != want {
		t.Errorf("the plan's warning is\n  %s\nwant\n  %s", said, want)
	}
	result, evs := s.run(t)
	loaded(t, result)
	if got := warnedOnce(t, evs, engine.WarnFileNameCase); got != want {
		t.Errorf("the run warned\n  %s\nwant\n  %s", got, want)
	}
	if got, want := s.orderNumbers(t), "A-0001 A-0002"; got != want {
		t.Errorf("the target holds %s, want %s: the rows of the one file that matches", got, want)
	}

	// With nothing new to read the run still says it.
	_, evs = s.run(t)
	warnedOnce(t, evs, engine.WarnFileNameCase)
}

func TestWhereNoNameMatchesTheFailureNamesThoseThatFitButForTheirCase(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs a file system that keeps two names apart by their case")
	}
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/ORDERS-2.CSV", tuesdayOrders)
	message := fileRunFailed(t, first(s.run(t)), engine.BlockNoMatchingFile)
	if want := "1 name fits only when case is ignored: in/ORDERS-2.CSV"; !strings.Contains(message, want) {
		t.Errorf("the failure is %q, want it to say %q", message, want)
	}
}
