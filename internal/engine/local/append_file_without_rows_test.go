package local_test

// A data file scoot loaded when it held no rows, and that comes again with
// some under its name, is loaded as new by an append (issue #514): scoot's own
// record of it says that the target got nothing from it. Tested at the engine
// interface, as the loaded files are.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAnAppendLoadsAFileAsNewThatItLoadedWithNoRows(t *testing.T) {
	t.Parallel()
	s := newDrop(t, testdb.New(t), "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", ordersHeader)
	before := first(s.run(t))
	loaded(t, before)
	sameLines(t, "after the first run the list is", s.list(t, before.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "this run"),
		loadedLine("in/orders-2.csv", ordersHeader, 0, "this run"),
	})

	// The next day it comes with its rows, beside a file that is new.
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	s.put(t, "in/orders-3.csv", wednesdayOrders)
	entry := s.ordersPlan(t)
	if entry.Outcome != engine.PlanWouldRun || entry.Block != nil || len(entry.Warnings) != 0 {
		t.Fatalf("the plan: outcome %s, block %+v, warnings %+v; want a run that nothing stops", entry.Outcome, entry.Block, entry.Warnings)
	}
	if want := `"file_set":[{"name":"in/orders-2.csv","reason":"new","name_parts":{}},{"name":"in/orders-3.csv","reason":"new","name_parts":{}}]}`; !strings.HasSuffix(filesOf(t, entry), want) {
		t.Errorf("the plan's files are\n  %s\nwant them to end\n  %s", filesOf(t, entry), want)
	}

	result, evs := s.run(t)
	if p := loaded(t, result); *p.RowsInserted != 4 {
		t.Errorf("the run inserted %d rows, want the 4 of the two files", *p.RowsInserted)
	}
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002 A-0003 A-0004 A-0005 A-0006")
	sameLines(t, "the list is", s.list(t, result.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "an earlier run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
		loadedLine("in/orders-3.csv", wednesdayOrders, 3, "this run"),
	})
	theyAre(t, "the run recorded", s.fileCounts(t, result.RunID), "3 matched, 2 read, 1 left out, 4 rows")
	endsWith(t, evs, "; 2 new data files, 1 left out as loaded")
	if warned := warningLines(evs); len(warned) != 0 {
		t.Errorf("the run warned %q, want nothing", warned)
	}

	// It is a loaded file with rows from then on: left out as it is, and
	// stopping the pipeline once it changes.
	if p := loaded(t, first(s.run(t))); *p.RowsInserted != 0 {
		t.Errorf("the run after it inserted %d rows, want none", *p.RowsInserted)
	}
	s.put(t, "in/orders-2.csv", strings.Replace(tuesdayOrders, "A-0003,2,", "A-0003,12,", 1))
	fileRunFailed(t, first(s.run(t)), engine.BlockChangedFile)
}

// Where another file stops the pipeline, the run loads nothing of the set and
// the record of the file with no rows stays, so it is new to the next run too.
func TestAFileLoadedWithNoRowsWaitsBehindAChangedFileAndIsStillNew(t *testing.T) {
	t.Parallel()
	s := newDrop(t, testdb.New(t), "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", ordersHeader)
	before := first(s.run(t))
	loaded(t, before)

	s.put(t, "in/orders-1.csv", strings.Replace(mondayOrders, "A-0002,1,", "A-0002,17,", 1))
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	message := fileRunFailed(t, first(s.run(t)), engine.BlockChangedFile)
	if !strings.HasPrefix(message, "1 loaded file changed ") || !strings.Contains(message, ": in/orders-1.csv; its rows are in the target") || strings.Contains(message, "orders-2.csv") {
		t.Errorf("the run failed with %q; want it to name in/orders-1.csv alone", message)
	}
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002")
	sameLines(t, "the list is", s.list(t, before.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "this run"),
		loadedLine("in/orders-2.csv", ordersHeader, 0, "this run"),
	})

	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	theyAre(t, "once the first file is put back the target holds", s.orderNumbers(t), "A-0001 A-0002 A-0003")
}

// Forgetting a file leaves its rows in the target, and its record goes with
// what they were: the file is new when it comes back with no rows, and new
// again when it then comes with some (docs/reference/loaded-files-by-hand.md).
func TestAFileForgottenWithItsRowsLeftIsNewWithNoRowsAndNewAgainWithRows(t *testing.T) {
	t.Parallel()
	s := newDrop(t, testdb.New(t), "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	if _, err := s.engine().ForgetFiles(within(t), engine.FilesChangeRequest{ProjectDir: s.dir, Pipeline: "orders", Files: []string{"in/orders-1.csv"}}); err != nil {
		t.Fatal(err)
	}

	s.put(t, "in/orders-1.csv", ordersHeader)
	empty := first(s.run(t))
	loaded(t, empty)
	sameLines(t, "after it came back with no rows the list is", s.list(t, empty.RunID), []string{loadedLine("in/orders-1.csv", ordersHeader, 0, "this run")})
	theyAre(t, "the target holds", s.orderNumbers(t), "A-0001 A-0002")

	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	theyAre(t, "after it came with rows the target holds", s.orderNumbers(t), "A-0001 A-0001 A-0002 A-0002")
}
