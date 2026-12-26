package local_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// sweepRecorded is what the run record holds of a pipeline run's sweep, on one
// line and without its time, or "none" where it holds nothing.
func sweepRecorded(s *engine.RunSweep) string {
	if s == nil {
		return "none"
	}
	return fmt.Sprintf("%d compared, %d missing, %d different, %d not at source, %d ranges", s.Compared, s.Missing, s.Different, s.NotAtSource, s.Ranges)
}

// sweepShown is what status --run shows of a pipeline's sweep in a run, after
// checking that the run's header says whether a sweep was asked for, that
// status --history shows the same for the pipeline run, and that neither calls
// it not recorded.
func sweepShown(t *testing.T, f *testdb.Fixture, dir string, result engine.RunResult, pipeline string) *engine.RunSweep {
	t.Helper()
	byRun, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: result.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if byRun.Run.Sweep != result.Sweep {
		t.Errorf("status --run says of run %s that a sweep was asked for: %t; its result says %t", result.RunID, byRun.Run.Sweep, result.Sweep)
	}
	p := shown(t, byRun, pipeline)
	if slices.Contains(p.NotRecorded, "sweep") {
		t.Errorf("%s: status --run calls the sweep not recorded: %v", pipeline, p.NotRecorded)
	}
	history, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, History: pipeline})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range history.History.PipelineRuns {
		if in.RunID != nil && *in.RunID == result.RunID {
			if sweepRecorded(in.Sweep) != sweepRecorded(p.Sweep) || (p.Sweep != nil && in.Sweep.MS != p.Sweep.MS) || slices.Contains(in.NotRecorded, "sweep") {
				t.Errorf("%s: status --history shows %+v, not recorded %v; status --run shows %+v", pipeline, in.Sweep, in.NotRecorded, p.Sweep)
			}
			return p.Sweep
		}
	}
	t.Fatalf("the history of %s has no run %s", pipeline, result.RunID)
	return nil
}

// After a sweep, status --run and status --history show what the run's result
// and the closing line of its log said: the rows compared, missing, different
// and no longer at the source, the ranges and the time (#321, sections 8 and
// 9).
func TestStatusShowsWhatASweepComparedAndFound(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	src := f.Table("src")
	// Days below the overlap: a new row and a change to row 3. Row 7 is deleted
	// at the source.
	f.Exec("INSERT INTO " + src + " VALUES (11, N'a', '2026-01-05T12:00:00'); UPDATE " + src + " SET note = N'b', changed_at = '2026-01-03T18:00:00' WHERE id = 3; DELETE FROM " + src + " WHERE id = 7")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	got := sweepShown(t, f, dir, result, "dst")
	if want := "10 compared, 1 missing, 1 different, 1 not at source, 2 ranges"; sweepRecorded(got) != want || sweepRecorded(p.Sweep) != want {
		t.Fatalf("status shows the sweep as %s and the result as %s, want %s", sweepRecorded(got), sweepRecorded(p.Sweep), want)
	}
	if got.MS != p.Sweep.MS {
		t.Errorf("status shows the sweep's time as %d ms, the result as %d ms", got.MS, p.Sweep.MS)
	}

	// A second sweep finds nothing to read again, and that too is recorded.
	again, _, err := sweep(t, f, dir)
	succeeded(t, again, err)
	if got := sweepRecorded(sweepShown(t, f, dir, again, "dst")); got != "10 compared, 0 missing, 0 different, 1 not at source, 0 ranges" {
		t.Errorf("status shows the second sweep as %s", got)
	}
	// The first one's record is as it was.
	if got := sweepRecorded(sweepShown(t, f, dir, result, "dst")); got != "10 compared, 1 missing, 1 different, 1 not at source, 2 ranges" {
		t.Errorf("after a second sweep, status shows the first as %s", got)
	}
}

// A run that was no sweep records that it was none, and no pipeline run of it
// has anything of a sweep. Nor has a pipeline run a sweep had no effect on,
// here a first run, though its run records that a sweep was asked for. Status
// calls neither "not recorded".
func TestStatusShowsNoSweepWhereNoComparisonWasMade(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01T10:00:00'), (2, N'a', '2026-01-02T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "1 day")})

	first, _, err := sweep(t, f, dir)
	succeeded(t, first, err)
	if !first.Sweep {
		t.Fatal("the result does not say that a sweep was asked for")
	}
	if got := sweepShown(t, f, dir, first, "dst"); got != nil {
		t.Errorf("status shows a sweep of a first run: %+v", got)
	}

	ordinary, _, err := runIn(t, f, dir)
	succeeded(t, ordinary, err)
	if ordinary.Sweep {
		t.Fatal("the result of an ordinary run says that a sweep was asked for")
	}
	if got := sweepShown(t, f, dir, ordinary, "dst"); got != nil {
		t.Errorf("status shows a sweep in a run that was none: %+v", got)
	}
}

// A sweep that fails after its comparison records that the run was a sweep
// and nothing of what it found, which is in its log only. The sweep after it
// finds the same again and records it.
func TestAFailedSweepRecordsThatItWasOneAndNoneOfItsCounts(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (11, N'a', '2026-01-05T12:00:00')")
	f.Exec("ALTER TABLE " + f.Table("dst") + " ADD CONSTRAINT " + "ck_" + f.Schema + " CHECK (id <> 11)")

	result, sink, err := sweep(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailApplyFailed)
	if got := found(p); got != "11 compared, 1 missing, 0 different, 1 ranges" {
		t.Fatalf("the failed sweep found: %s", got)
	}
	if said := saidOfSweep(sink, "dst"); len(said) == 0 {
		t.Error("the log of the failed sweep says nothing of what it found")
	}
	if got := sweepShown(t, f, dir, result, "dst"); got != nil {
		t.Errorf("status shows what a failed sweep found: %+v", got)
	}

	f.Exec("ALTER TABLE " + f.Table("dst") + " DROP CONSTRAINT " + "ck_" + f.Schema)
	again, _, err := sweep(t, f, dir)
	succeeded(t, again, err)
	if got := sweepRecorded(sweepShown(t, f, dir, again, "dst")); got != "11 compared, 1 missing, 0 different, 0 not at source, 1 ranges" {
		t.Errorf("status shows the sweep after the failed one as %s", got)
	}
}
