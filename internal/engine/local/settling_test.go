package local_test

// The settling time (file sources spec #394, sections 5 and 15; ADR 0023;
// issue #411), tested at the engine interface: a file is left for a later run
// until it has gone unmodified that long by the clock of the machine the run
// is on. The tests set that clock and the files' times.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

// noon is what the clock of these tests says at first.
var noon = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

// newSettling is a share whose pipeline, sales, declares settled_for: 15m
// under the strategy given, with the lines that go with it.
func newSettling(t *testing.T, f *testdb.Fixture, pattern, strategy string) share {
	t.Helper()
	s := newSales(t, f, pattern, "")
	writeIn(t, s.dir, map[string]string{
		"pipelines/sales.yaml": "source: share\nfiles: '" + pattern + "'\nformat: csv\nsettled_for: 15m\ntarget: " + f.Table("sales") +
			"\nstrategy: " + strategy + "\n" + salesColumns,
	})
	return s
}

// putAt writes a data file that was last modified then.
func (s share) putAt(t *testing.T, name, content string, at time.Time) {
	t.Helper()
	s.put(t, name, content)
	if err := os.Chtimes(filepath.Join(s.root, filepath.FromSlash(name)), at, at); err != nil {
		t.Fatal(err)
	}
}

// runAt is a run on a machine whose clock says at.
func (s share) runAt(t *testing.T, at time.Time, on func(engine.Event)) (engine.RunResult, *events) {
	t.Helper()
	sink := &watched{on: on}
	eng := local.NewClock(engine.Options{LookupEnv: env(s.vars), Sink: sink, MinLevel: engine.LevelInfo}, func() time.Time { return at })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := eng.Run(ctx, engine.RunRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	return result, &sink.events
}

// planAt is the pipeline's plan entry on such a machine.
func (s share) planAt(t *testing.T, at time.Time) engine.PipelinePlan {
	t.Helper()
	eng := local.NewClock(engine.Options{LookupEnv: env(s.vars)}, func() time.Time { return at })
	result, err := eng.Plan(context.Background(), engine.PlanRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	return planned(t, result, "sales")
}

// endsWith checks the end of a run's closing line.
func endsWith(t *testing.T, evs *events, want string) {
	t.Helper()
	if got := closingLine(t, evs); !strings.HasSuffix(got, want) {
		t.Errorf("the closing line is %q, want it to end %q", got, want)
	}
}

func TestAFileStillSettlingIsLeftForALaterRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSettling(t, f, "sales-*.csv", "append")
	s.putAt(t, "sales-1.csv", sold("A-1,1"), noon.Add(-time.Hour))
	s.putAt(t, "sales-2.csv", sold("B-1,2"), noon.Add(-10*time.Minute))

	entry := s.planAt(t, noon)
	theyAre(t, "the plan's file set is", fileSetOf(entry), "sales-1.csv new; 0 loaded")
	if entry.Files.Matched != 2 || entry.Files.Settling != 1 {
		t.Errorf("the plan counts %d matching files and %d still settling, want 2 and 1", entry.Files.Matched, entry.Files.Settling)
	}
	result, evs := s.runAt(t, noon, nil)
	loaded(t, result)
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-1.csv=1*")
	theyAre(t, "the run recorded", s.fileCounts(t, result.RunID), "2 matched, 1 read, 1 left out, 1 rows")
	endsWith(t, evs, "; from 1 data file, 1 left as still settling")

	// Five minutes later it has gone unmodified for 15.
	result, evs = s.runAt(t, noon.Add(5*time.Minute), nil)
	loaded(t, result)
	theyAre(t, "five minutes later the target holds", s.salesHeld(), "A-1:1 B-1:2")
	endsWith(t, evs, "; 1 new data file, 1 left out as loaded")

	// A loaded file that is being written again stops nothing until it has
	// settled, and the plan does not read it to see whether it changed.
	later := noon.Add(time.Hour)
	s.putAt(t, "sales-1.csv", sold("A-1,10"), later.Add(-time.Minute))
	if entry := s.planAt(t, later); entry.Block != nil || entry.Files.Settling != 1 || entry.Files.Loaded != 1 || entry.Files.Fetched.Files != 0 {
		t.Errorf("the plan: block %+v, files %+v; want 1 file still settling, 1 loaded and none read", entry.Block, entry.Files)
	}
	result, evs = s.runAt(t, later, nil)
	loaded(t, result)
	if got, want := closingLine(t, evs), "no new data file: of the 2 matching files 1 is loaded and 1 is still settling, and"; !strings.Contains(got, want) {
		t.Errorf("the closing line is %q, want it to say %q", got, want)
	}
	result, _ = s.runAt(t, later.Add(15*time.Minute), nil)
	fileRunFailed(t, result, engine.BlockChangedFile)
}

func TestWhereEveryMatchIsTooYoungTheRunSucceedsAndChangesNothing(t *testing.T) {
	t.Parallel()
	for name, strategy := range map[string]string{
		"full": "full", "append": "append", "merge": "merge\nkey: [order_no]", "group_replace": "group_replace\ngroup_by: [order_no]",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := newSettling(t, f, "sales-*.csv", strategy)
			// Written just now, by the clock of this machine.
			s.put(t, "sales-1.csv", sold("A-1,1"))
			s.put(t, "sales-2.csv", sold("B-1,2"))
			result, evs := s.run(t)
			loaded(t, result)
			if got, want := closingLine(t, evs), "no settled data file: the 2 matching files are still settling, and"; !strings.Contains(got, want) {
				t.Errorf("the closing line is %q, want it to say %q", got, want)
			}
			if exists(t, f, "sales") {
				t.Fatal("the run created the target")
			}

			// The same over a target with rows: it and its list stay.
			s.putAt(t, "sales-1.csv", sold("A-1,1"), noon.Add(-time.Hour))
			s.putAt(t, "sales-2.csv", sold("B-1,2"), noon.Add(-time.Hour))
			before, _ := s.runAt(t, noon, nil)
			loaded(t, before)
			s.putAt(t, "sales-1.csv", sold("A-1,100"), noon.Add(-time.Minute))
			s.putAt(t, "sales-2.csv", sold("B-1,200"), noon.Add(-time.Minute))
			if entry := s.planAt(t, noon); entry.Outcome != engine.PlanWouldRun || entry.Action != nil || entry.Files.Settling != 2 {
				t.Errorf("the plan: outcome %s, action %v, files %+v; want it to run, read nothing and count 2 still settling", entry.Outcome, entry.Action, entry.Files)
			}
			result, _ = s.runAt(t, noon, nil)
			if p := loaded(t, result); *p.RowsExtracted != 0 || *p.RowsDeleted != 0 || *p.RowsInserted != 0 {
				t.Errorf("the change summary is %s, want no row", summary(p))
			}
			theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2")
			theyAre(t, "the list is", s.recorded(before.RunID), "sales-1.csv=1* sales-2.csv=1*")
		})
	}
}

// A loaded file that is being written again holds the whole target of a full
// pipeline: a run that read the others would replace every row without its
// rows (the owner's ruling on entry 1 of the calls of file sources spec #394).
func TestAFullRunReadsNothingWhileALoadedFileIsStillSettling(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSettling(t, f, "sales-*.csv", "full")
	s.putAt(t, "sales-1.csv", sold("A-1,1"), noon.Add(-time.Hour))
	s.putAt(t, "sales-2.csv", sold("B-1,2"), noon.Add(-time.Hour))
	loaded(t, first(s.runAt(t, noon, nil)))
	s.putAt(t, "sales-2.csv", sold("B-1,3"), noon)
	s.putAt(t, "sales-3.csv", sold("C-1,4"), noon.Add(-time.Hour))
	entry := s.planAt(t, noon.Add(10*time.Minute))
	theyAre(t, "the plan warns of", planCodes(entry), "held_while_settling")
	theyAre(t, "the plan's file set is", fileSetOf(entry), "; 1 loaded")
	if entry.Files.Settling != 2 {
		t.Errorf("the plan counts %d files still settling, want 2: the one written again and the new one that waits with it", entry.Files.Settling)
	}
	result, evs := s.runAt(t, noon.Add(10*time.Minute), nil)
	loaded(t, result)
	held := warnedOnce(t, evs, engine.WarnHeldWhileSettling)
	for _, want := range []string{"still settling: sales-2.csv; a run now would replace every row of ", "so nothing is read: 1 other file waits with it"} {
		if !strings.Contains(held, want) {
			t.Errorf("the run warned\n  %s\nwant it to say\n  %s", held, want)
		}
	}
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-1.csv=1 sales-2.csv=1")
	result, evs = s.runAt(t, noon.Add(15*time.Minute), nil)
	loaded(t, result)
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("once it settled the run warned: %q", said)
	}
	theyAre(t, "once it settled the target holds", s.salesHeld(), "A-1:1 B-1:3 C-1:4")
}

// A new file still settling holds nothing: full loads the target without it,
// and with it once it has settled.
func TestAFullRunReadsWithoutANewFileStillSettling(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSettling(t, f, "sales-*.csv", "full")
	s.putAt(t, "sales-1.csv", sold("A-1,1"), noon.Add(-time.Hour))
	loaded(t, first(s.runAt(t, noon, nil)))
	s.putAt(t, "sales-2.csv", sold("B-1,3"), noon)
	result, evs := s.runAt(t, noon.Add(10*time.Minute), nil)
	loaded(t, result)
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("the run warned: %q", said)
	}
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1")
	loaded(t, first(s.runAt(t, noon.Add(15*time.Minute), nil)))
	theyAre(t, "once it settled the target holds", s.salesHeld(), "A-1:1 B-1:3")
}

// A loaded file that is being written again holds its group: no file of the
// group is read until it has settled, so its rows never leave the target,
// and the other groups are read as ever.
func TestAGroupIsHeldWhileALoadedFileOfItIsStillSettlingAndReadOnceItSettles(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}_*.csv", "[month]", byMonthDate+"settled_for: 15m\n")
	s.putAt(t, "sales-2026-01_a.csv", sold("A-1,1"), noon.Add(-time.Hour))
	s.putAt(t, "sales-2026-01_b.csv", sold("B-1,2"), noon.Add(-time.Hour))
	s.putAt(t, "sales-2026-02_a.csv", sold("F-1,9"), noon.Add(-time.Hour))
	loaded(t, first(s.runAt(t, noon, nil)))

	// A third file of January has settled while a fourth is uploaded, the
	// second is uploaded again with the bytes it had, and February has a new
	// file that has settled.
	now := noon.Add(time.Hour)
	s.putAt(t, "sales-2026-01_b.csv", sold("B-1,2"), now.Add(-time.Minute))
	s.putAt(t, "sales-2026-01_c.csv", sold("C-1,3"), now.Add(-20*time.Minute))
	s.putAt(t, "sales-2026-01_d.csv", sold("D-1,4"), now.Add(-time.Minute))
	s.putAt(t, "sales-2026-02_b.csv", sold("G-1,8"), now.Add(-20*time.Minute))
	entry := s.planAt(t, now)
	theyAre(t, "the plan's file set is", fileSetOf(entry), "sales-2026-02_a.csv group_read_again, sales-2026-02_b.csv new; 1 loaded")
	theyAre(t, "the plan warns of", planCodes(entry), "held_while_settling")
	if entry.Files.Settling != 3 {
		t.Errorf("the plan counts %d files still settling, want 3: the one written again and the two new ones of its group", entry.Files.Settling)
	}
	result, evs := s.runAt(t, now, nil)
	loaded(t, result)
	held := warnedOnce(t, evs, engine.WarnHeldWhileSettling)
	for _, want := range []string{"1 loaded file of sales is still settling: sales-2026-01_b.csv; a run that read its group now would replace the group in ", "so the group is held and no file of it is read: 2 other files wait with it"} {
		if !strings.Contains(held, want) {
			t.Errorf("the run warned\n  %s\nwant it to say\n  %s", held, want)
		}
	}
	theyAre(t, "the target holds", s.salesHeld(), "A-1:1 B-1:2 F-1:9 G-1:8")
	theyAre(t, "the list is", s.recorded(result.RunID), "sales-2026-01_a.csv=1 sales-2026-01_b.csv=1 sales-2026-02_a.csv=1* sales-2026-02_b.csv=1*")
	endsWith(t, evs, "; 1 new data file, 1 read again with its group, 1 left out as loaded, 3 left as still settling")

	// The group is read once they settle.
	now = now.Add(15 * time.Minute)
	theyAre(t, "then the plan's file set is", fileSetOf(s.planAt(t, now)),
		"sales-2026-01_a.csv group_read_again, sales-2026-01_b.csv group_read_again, sales-2026-01_c.csv new, sales-2026-01_d.csv new; 2 loaded")
	result, evs = s.runAt(t, now, nil)
	loaded(t, result)
	if said := warningLines(evs); len(said) > 0 {
		t.Errorf("once they settled the run warned: %q", said)
	}
	theyAre(t, "once they settled the target holds", s.salesHeld(), "A-1:1 B-1:2 C-1:3 D-1:4 F-1:9 G-1:8")
}

// A file may be written again after it was listed and before it is read. What
// is there then has not settled, and may be a part of a file.
func TestAFileModifiedAfterItWasListedFailsTheRunWhereItHasNotSettled(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSettling(t, f, "sales-*.csv", "append")
	s.putAt(t, "sales-1.csv", sold("A-1,1"), noon.Add(-time.Hour))
	s.putAt(t, "sales-2.csv", sold("B-1,2", "B-2,3"), noon.Add(-time.Hour))
	result, _ := s.runAt(t, noon, func(ev engine.Event) {
		if ev.Event == engine.EventFileFinished && ev.File != nil && *ev.File == "sales-1.csv" {
			s.putAt(t, "sales-2.csv", sold("B-1,2"), noon.Add(time.Second))
		}
	})
	message := fileRunFailed(t, result, engine.FailExtractFailed)
	if want := "the data file sales-2.csv was modified after it was listed, at 2026-11-20 12:00:01 UTC, and settled_for: 15m has a run leave it"; !strings.Contains(message, want) {
		t.Errorf("the run failed with %q, want it to say %q", message, want)
	}
	if exists(t, f, "sales") {
		t.Error("the run created the target")
	}
}
