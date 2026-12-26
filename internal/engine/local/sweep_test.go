package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// sweep runs the project in dir with a sweep asked for.
func sweep(t *testing.T, f *testdb.Fixture, dir string, more ...func(*engine.RunRequest)) (engine.RunResult, *events, error) {
	t.Helper()
	req := engine.RunRequest{ProjectDir: dir, Sweep: true}
	for _, change := range more {
		change(&req)
	}
	return runWith(t, env(f.Env()), req, nil)
}

// found is what a pipeline run's sweep compared and found, on one line: the
// rows compared, missing and different, and the ranges read again. It is
// "none" where no comparison was made.
func found(p engine.PipelineResult) string {
	if p.Sweep == nil {
		return "none"
	}
	return fmt.Sprintf("%d compared, %d missing, %d different, %d ranges", p.Sweep.Compared, p.Sweep.Missing, p.Sweep.Different, p.Sweep.Ranges)
}

// partOf is one pipeline's part of a run's result.
func partOf(t *testing.T, result engine.RunResult, pipeline string) engine.PipelineResult {
	t.Helper()
	for _, p := range result.Pipelines {
		if p.Pipeline == pipeline {
			return p
		}
	}
	t.Fatalf("the run has no pipeline %s", pipeline)
	return engine.PipelineResult{}
}

// saidOfSweep are the log lines of a pipeline that speak of the sweep, but
// for its closing line.
func saidOfSweep(sink *events, pipeline string) []string {
	var said []string
	for _, ev := range sink.list {
		if is(ev, engine.EventLog, pipeline) && strings.Contains(ev.Message, "sweep") {
			said = append(said, ev.Message)
		}
	}
	return said
}

// tenDays is a source of ten rows, one for each of the first ten days of
// January, and a merge of it by id that reads from one day below its
// watermark, after its first run.
func tenDays(t *testing.T, f *testdb.Fixture) string {
	t.Helper()
	var rows []string
	for day := 1; day <= 10; day++ {
		rows = append(rows, fmt.Sprintf("(%d, N'a', '2026-01-%02dT10:00:00')", day, day))
	}
	changedRows(f, strings.Join(rows, ", "))
	dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "1 day")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	return dir
}

// A sweep finds the rows that arrived further below the watermark than the
// overlap reaches, a new one and a changed one, and loads them with the
// ordinary read, none twice. A second sweep finds nothing (#321, sections 3
// and 9).
func TestASweepLoadsARowAndAChangeThatArrivedDaysBelowTheOverlap(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	src := f.Table("src")
	// Days below the overlap: a row that is new, and a change to row 3.
	f.Exec("INSERT INTO " + src + " VALUES (11, N'a', '2026-01-05T12:00:00'); UPDATE " + src + " SET note = N'b', changed_at = '2026-01-03T18:00:00' WHERE id = 3")
	ordinary, _, err := runIn(t, f, dir)
	succeeded(t, ordinary, err)
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a" {
		t.Fatalf("an ordinary run loaded what is below its overlap: the target holds %s", got)
	}

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if !result.Sweep {
		t.Error("the result does not say that a sweep was asked for")
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3b 4a 5a 6a 7a 8a 9a 10a 11a" {
		t.Errorf("after the sweep the target holds %s", got)
	}
	if got := found(p); got != "11 compared, 1 missing, 1 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// The range from row 3 to row 11 holds rows 3, 4, 5 and 11, and the
	// ordinary read rows 9 and 10. Rows 4 and 5 are what the target holds.
	if got := summary(p); got != "6 4 3 null" {
		t.Errorf("the change summary is %s, want 6 4 3 null", got)
	}
	if got := watermarkOf(t, f, "dst"); got != "2026-01-10 10:00:00.000000" {
		t.Errorf("the watermark after the sweep is %s", got)
	}
	says(t, closing(t, sink), "the sweep compared 11 rows in ", ": 1 missing, 1 different, read again in 1 range")
	if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
		t.Error("a table is left beside the target")
	}

	again, sink, err := sweep(t, f, dir)
	p = succeeded(t, again, err)
	if got := found(p); got != "11 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("a second sweep found: %s", got)
	}
	if got := summary(p); got != "2 2 2 null" {
		t.Errorf("the change summary of a second sweep is %s, want 2 2 2 null", got)
	}
	if got := rowsIn(t, f, "dst"); got != 11 {
		t.Errorf("the target holds %d rows, want 11", got)
	}
	says(t, closing(t, sink), "the sweep compared 11 rows in ", ": nothing is missing or different")
}
