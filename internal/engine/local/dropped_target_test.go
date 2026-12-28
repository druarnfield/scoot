package local_test

// A target table that is dropped while its list of loaded files stays (the
// fix pass of file sources spec #394), tested at the engine interface: the
// rows in the target, the list in _scoot and what the run warns of. Every
// file is generated here, under made-up names.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestADroppedTargetIsLoadedAgainFromEveryMatchingFile(t *testing.T) {
	t.Parallel()
	for name, strategy := range map[string]string{
		"append":        "append",
		"merge":         "merge\nkey: [order_no]",
		"group replace": "group_replace\ngroup_by: [ordered_on]",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := newDrop(t, f, "in/orders-*.csv", strategy)
			s.put(t, "in/orders-1.csv", mondayOrders)
			s.put(t, "in/orders-2.csv", tuesdayOrders)
			loaded(t, first(s.run(t)))

			f.Exec("DROP TABLE " + f.Table("orders"))
			s.put(t, "in/orders-3.csv", wednesdayOrders)

			entry := s.ordersPlan(t)
			if entry.Outcome != engine.PlanWouldRun {
				t.Fatalf("the plan: outcome %s, block %+v; want it to run", entry.Outcome, entry.Block)
			}
			if got := filesOf(t, entry); !strings.Contains(got, `"loaded":0,`) || strings.Count(got, `"reason":"new"`) != 3 {
				t.Errorf("the plan's files are %s, want each of the 3 matching files read as new and none left out as loaded", got)
			}

			result, evs := s.run(t)
			if p := loaded(t, result); *p.RowsInserted != 6 {
				t.Errorf("the run after the drop inserted %d rows, want 6: every matching file's", *p.RowsInserted)
			}
			if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003 A-0004 A-0005 A-0006"; got != want {
				t.Errorf("the target holds %s, want %s", got, want)
			}
			sameLines(t, "the list is", s.list(t, result.RunID), []string{
				loadedLine("in/orders-1.csv", mondayOrders, 2, "this run"),
				loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
				loadedLine("in/orders-3.csv", wednesdayOrders, 3, "this run"),
			})
			if got, want := codes(evs), "loaded_files_without_target"; got != want {
				t.Errorf("the run warned of %q, want %q", got, want)
			}
			if got := strings.Join(warningLines(evs), "\n"); !strings.Contains(got, f.Table("orders")) || !strings.Contains(got, "2 data files") {
				t.Errorf("the warning is %q, want it to name the target and the 2 data files the list held", got)
			}
		})
	}
}

func TestADroppedTargetWithNoNewFileIsLoadedAgainAndNotLeftMissing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	f.Exec("DROP TABLE " + f.Table("orders"))

	result, _ := s.run(t)
	loaded(t, result)
	if got, want := s.orderNumbers(t), "A-0001 A-0002"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
}

func TestADroppedTargetWarnsOfTheLoadedFilesThatNoLongerMatch(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	loaded(t, first(s.run(t)))
	f.Exec("DROP TABLE " + f.Table("orders"))
	s.remove(t, "in/orders-1.csv")

	result, evs := s.run(t)
	loaded(t, result)
	if got, want := s.orderNumbers(t), "A-0003"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	sameLines(t, "the list is", s.list(t, result.RunID), []string{loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run")})
	if got := strings.Join(warningLines(evs), "\n"); !strings.Contains(got, "in/orders-1.csv") {
		t.Errorf("the run warned %q, want it to name in/orders-1.csv, whose rows went with the table and cannot be read again", got)
	}
}

// A list made by `scoot files accept` before anything was loaded is no
// dropped target: its files stay left out.
func TestAFileAcceptedBeforeTheFirstRunIsStillLeftOutOfIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append")
	// A run makes scoot's records, whatever becomes of its pipeline.
	s.put(t, "in/returns-1.csv", mondayOrders)
	fileRunFailed(t, first(s.run(t)), engine.BlockNoMatchingFile)
	s.put(t, "in/orders-1.csv", mondayOrders)
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	if _, err := s.accept(t, false, "in/orders-1.csv"); err != nil {
		t.Fatal(err)
	}

	result, evs := s.run(t)
	loaded(t, result)
	if got, want := s.orderNumbers(t), "A-0003"; got != want {
		t.Errorf("the target holds %s, want %s: the accepted file is left out", got, want)
	}
	if got := codes(evs); got != "" {
		t.Errorf("the run warned of %q, want nothing", got)
	}
}
