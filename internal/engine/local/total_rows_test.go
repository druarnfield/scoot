package local_test

import (
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// number is an optional number as text.
func number(n *int64) string {
	if n == nil {
		return "null"
	}
	return fmt.Sprint(*n)
}

// totalShown is a pipeline's total rows as plain status and status --run both
// show it, and what they say was not recorded.
func totalShown(t *testing.T, f *testdb.Fixture, dir, runID, pipeline string) string {
	t.Helper()
	var out [2]string
	for i, id := range []string{"", runID} {
		status, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: id})
		if err != nil {
			t.Fatal(err)
		}
		p := shown(t, status, pipeline)
		if p.RunID == nil || *p.RunID != runID {
			t.Fatalf("status shows the run %s of %s, want %s", text(p.RunID), pipeline, runID)
		}
		out[i] = fmt.Sprintf("%s, not recorded %q", number(p.TotalRows), p.NotRecorded)
	}
	if out[0] != out[1] {
		t.Errorf("status shows the total rows %s, and status --run %s", out[0], out[1])
	}
	return out[1]
}

// Whatever a pipeline run does to its target, the total rows it records are
// the rows the target then holds (spec #265, section 6).
func TestTheTotalRowsRecordedAreTheRowsTheTargetHolds(t *testing.T) {
	t.Parallel()
	type step struct {
		name string
		// rows are what the source holds for this run, and change is run
		// before it; %[1]s is the source table.
		rows, change string
		fullRefresh  bool
		want         int64
	}
	const (
		three = "(1, N'north', 10), (1, N'south', 11), (2, N'north', 20)"
		two   = "(2, N'south', 21), (3, N'north', 30)"
		wider = "ALTER TABLE %[1]s ADD channel int NULL"
	)
	cases := []struct {
		name     string
		pipeline func(f *testdb.Fixture) string
		steps    []step
	}{
		{"full", func(f *testdb.Fixture) string { return fullPipeline(f, "src", "dst") + "allow_empty: true\n" }, []step{
			{name: "a first run", rows: three, want: 3},
			{name: "a later run", rows: two, want: 2},
			{name: "a definition change", rows: three, change: wider, want: 3},
			{name: "an empty extract", want: 0},
			{name: "a run into an empty target", rows: two, want: 2},
		}},
		{"append", func(f *testdb.Fixture) string { return appendPipeline(f, "src", "dst") }, []step{
			{name: "a first run", rows: three, want: 3},
			{name: "a later run", rows: two, want: 5},
			{name: "an empty extract", want: 5},
			{name: "an added column", rows: two, change: wider, want: 7},
			{name: "a full refresh", rows: three, fullRefresh: true, want: 3},
			{name: "a run after it", rows: two, want: 5},
		}},
		{"append with an empty first run and a clustered index", func(f *testdb.Fixture) string {
			return appendPipeline(f, "src", "dst") + "clustered_index: [period]\n"
		}, []step{
			{name: "a first run", want: 0},
			{name: "a second empty extract", want: 0},
			{name: "rows", rows: three, want: 3},
			{name: "more rows", rows: two, want: 5},
		}},
		{"group replace", func(f *testdb.Fixture) string { return groupReplacePipeline(f, "src", "dst", "period") }, []step{
			{name: "a first run", rows: three, want: 3},
			// Period 2 is replaced, one row for one, and period 3 is new.
			{name: "a later run", rows: two, want: 4},
			{name: "an empty extract", want: 4},
			{name: "a group that shrinks", rows: "(1, N'north', 12)", want: 3},
			{name: "a full refresh", rows: two, fullRefresh: true, want: 2},
		}},
		{"merge", func(f *testdb.Fixture) string { return mergePipeline(f, "src", "dst", "period", "region") }, []step{
			{name: "a first run", rows: three, want: 3},
			{name: "two new rows", rows: two, want: 5},
			{name: "an empty extract", want: 5},
			{name: "every row replaced by itself", rows: two, want: 5},
			// One row is replaced and one is new.
			{name: "an added column", rows: "(1, N'south', 12), (4, N'west', 40)", change: wider, want: 6},
			{name: "a full refresh", rows: three, fullRefresh: true, want: 3},
			{name: "a run after it", rows: "(2, N'north', 22)", want: 3},
		}},
		{"merge with an empty first run", func(f *testdb.Fixture) string { return mergePipeline(f, "src", "dst", "period", "region") }, []step{
			{name: "a first run", want: 0},
			{name: "rows", rows: three, want: 3},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "")
			dir := projectOf(t, f, map[string]string{"dst": c.pipeline(f)})
			for _, s := range c.steps {
				if s.change != "" {
					f.Exec(fmt.Sprintf(s.change, f.Table("src")))
				}
				restate(f, s.rows)
				result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, FullRefresh: s.fullRefresh}, nil)
				succeeded(t, result, err)
				if held := rowsIn(t, f, "dst"); held != s.want {
					t.Fatalf("%s: the target holds %d rows, want %d", s.name, held, s.want)
				}
				if got, want := totalShown(t, f, dir, result.RunID, "dst"), fmt.Sprintf("%d, not recorded []", s.want); got != want {
					t.Errorf("%s: the total rows are %s, want %s", s.name, got, want)
				}
			}
		})
	}
}

// Only a pipeline run that succeeded says how many rows its target holds. For
// any other the value does not apply, which is not "not recorded".
func TestOnlyAPipelineRunThatSucceededRecordsTotalRows(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	req := engine.RunRequest{ProjectDir: dir, RunKey: "2026-12-24"}
	run := func(want, total string) {
		t.Helper()
		result, _, err := runWith(t, env(f.Env()), req, nil)
		if err != nil || outcomes(result) != want {
			t.Fatalf("the run: %s, %v; want %s", outcomes(result), err, want)
		}
		if got := totalShown(t, f, dir, result.RunID, "dst"); got != total {
			t.Errorf("%s: the total rows are %s, want %s", want, got, total)
		}
	}
	run("dst:succeeded", "2, not recorded []")
	run("dst:skipped", "null, not recorded []")

	// A failure before the target is read, and one after its rows were
	// counted and the extract was loaded.
	req.RunKey = ""
	f.Exec("ALTER TABLE " + f.Table("dst") + " ADD CHECK (amount < 100)")
	restate(f, "(3, N'north', 100)")
	run("dst:apply_failed", "null, not recorded []")
	f.Exec("DROP TABLE " + f.Table("src"))
	run("dst:source_metadata_failed", "null, not recorded []")

	// Stopped once the extract was loaded.
	sales(f, "(3, N'north', 30)")
	stopped := runCancelling(t, env(f.Env()), req, func(ev engine.Event, cancel func()) {
		if ev.Event == engine.EventStageFinished && ev.Stage != nil && *ev.Stage == engine.StageLoad {
			cancel()
		}
	})
	if stopped.err != nil || outcomes(stopped.result) != "dst:interrupted" {
		t.Fatalf("the stopped run: %s, %v", outcomes(stopped.result), stopped.err)
	}
	if got := totalShown(t, f, dir, stopped.result.RunID, "dst"); got != "null, not recorded []" {
		t.Errorf("interrupted: the total rows are %s", got)
	}
}

// Rows something else adds while the pipeline run reads its source are not in
// the count it starts from. Where it then deletes more rows than it counted,
// the total is still no fewer than the rows it loaded.
func TestTheTotalRowsAreNeverFewerThanTheRowsLoaded(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20)")
	dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "period")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	restate(f, "(1, N'north', 11)")
	second, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if ev.Event == engine.EventStageFinished && ev.Stage != nil && *ev.Stage == engine.StageExtract {
			f.Exec("INSERT INTO " + f.Table("dst") + " (period, amount) VALUES (1, 1), (1, 2), (1, 3), (1, 4)")
		}
	})
	if got := summary(succeeded(t, second, err)); got != "1 1 5 1" {
		t.Fatalf("change summary = %s, want 5 rows deleted of the 2 counted", got)
	}
	if got := totalShown(t, f, dir, second.RunID, "dst"); got != "1, not recorded []" {
		t.Errorf("the total rows are %s, want the 1 loaded", got)
	}
}
