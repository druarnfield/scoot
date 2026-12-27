package local_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// late is how late the rows of a pipeline run were, on one line: how many,
// and how far below the watermark the furthest was.
func late(rows *int64, furthest *float64) string {
	count, by := "null", "null"
	if rows != nil {
		count = strconv.FormatInt(*rows, 10)
	}
	if furthest != nil {
		by = strconv.FormatFloat(*furthest, 'f', -1, 64)
	}
	return count + " by " + by
}

// lateIn is late of a pipeline in a run's result, after checking that
// status --run and status --history show the same.
func lateIn(t *testing.T, f *testdb.Fixture, dir string, result engine.RunResult, pipeline string) string {
	t.Helper()
	got := "null by null"
	for _, p := range result.Pipelines {
		if p.Pipeline == pipeline && p.Watermark != nil {
			got = late(p.Watermark.LateRows, p.Watermark.FurthestLate)
		}
	}
	byRun, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: result.RunID})
	if err != nil {
		t.Fatal(err)
	}
	p := shown(t, byRun, pipeline)
	if in := late(p.LateRows, p.FurthestLate); in != got || strings.Contains(strings.Join(p.NotRecorded, " "), "late") {
		t.Errorf("%s: status --run shows %s, not recorded %v; the run's result %s", pipeline, in, p.NotRecorded, got)
	}
	history, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, History: pipeline})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range history.History.PipelineRuns {
		if p.RunID != nil && *p.RunID == result.RunID {
			if in := late(p.LateRows, p.FurthestLate); in != got {
				t.Errorf("%s: status --history shows %s, the run's result %s", pipeline, in, got)
			}
			return got
		}
	}
	t.Fatalf("the history of %s has no run %s", pipeline, result.RunID)
	return ""
}

// lateWarnings are the warnings of a run that tell of a row close to the end
// of the overlap.
func lateWarnings(sink *events) []string {
	var out []string
	for _, ev := range sink.list {
		if ev.Level == engine.LevelWarn && strings.Contains(ev.Message, "below the watermark") {
			out = append(out, ev.Message)
		}
	}
	return out
}

// A row that arrives below the recorded watermark is late, whether its key is
// new to the target or the target holds it with another value of the
// watermark. One the overlap only reads again is not (#286, section 9).
func TestEachMergeSaysHowLateItsRowsWere(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-10T10:00:00'), (2, N'a', '2026-01-09T20:00:00'), (3, N'a', '2026-01-09T12:00:00'), (4, N'a', NULL)")
	dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "2 days")})
	run := func(when, change, want, says string) {
		t.Helper()
		if change != "" {
			f.Exec(change)
		}
		result, sink, err := runIn(t, f, dir)
		succeeded(t, result, err)
		if got := lateIn(t, f, dir, result, "dst"); got != want {
			t.Errorf("%s: late rows %s, want %s", when, got, want)
		}
		message := closing(t, sink)
		if says == "" && strings.Contains(message, "below the watermark") || !strings.Contains(message, says) {
			t.Errorf("%s: the closing line is %q, want it to say %q", when, message, says)
		}
		if got := lateWarnings(sink); len(got) != 0 {
			t.Errorf("%s: warned: %q", when, got)
		}
	}
	src := f.Table("src")
	run("a first run", "", "null by null", "")
	run("nothing new", "", "0 by null", "")
	// One new and one changed below the watermark, and one above it.
	run("a new and a changed row",
		"INSERT INTO "+src+" VALUES (5, N'a', '2026-01-10T09:59:59.750'), (6, N'a', '2026-01-10T11:00:00'); UPDATE "+src+" SET note = N'b', changed_at = '2026-01-09T14:00:00' WHERE id = 2",
		"2 by 72000", "; 2 rows arrived below the watermark, the furthest by 20h0m")
	run("the same rows again", "", "0 by null", "")
	run("one row, part of a second", "INSERT INTO "+src+" VALUES (7, N'a', '2026-01-10T10:59:59.997')", "1 by 0.003", "; 1 row arrived below the watermark, the furthest by 0.003s")
	run("an empty extract", "DELETE FROM "+src, "0 by null", "")
	if got := idsIn(f, "dst"); got != "1a 2b 3a 4a 5a 6a 7a" {
		t.Errorf("the target holds %s", got)
	}
}

// The furthest is measured from the source's values. An override of the
// watermark's column can round them, or give them a type of another order, and
// only the target's own value says whether it holds the row already.
func TestHowLateARowWasIsToldByTheSourcesValueUnderAnOverride(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	cases := []struct {
		column, override, overlap string
		// The greatest value, one the overlap reads again, and a late one.
		greatest, again, late string
		by                    string
	}{
		{"datetime2(3)", "datetime2(0)", "1 day", "'2026-01-10T10:00:00.400'", "'2026-01-10T09:00:00.700'", "'2026-01-10T08:00:00.650'", "7199.75"},
		// The late value and the watermark are one once they are rounded.
		{"datetime2(3)", "date", "2 days", "'2026-01-10T10:00:00'", "'2026-01-09T10:00:00'", "'2026-01-10T01:00:00'", "32400"},
		{"decimal(9,3)", "decimal(9,0)", "20", "100.250", "95.500", "90.125", "10.125"},
		{"int", "varchar(10)", "20", "100", "95", "9 * 10 + 1", "9"},
		{"money", "float", "20", "0.2500", "-1.1000", "-0.7501", "1.0001"},
	}
	pipelines := map[string]string{}
	name := func(prefix string, i int) string { return prefix + "_" + string(rune('a'+i)) }
	insert := func(i int, id, value string) {
		f.Exec("INSERT INTO " + f.Table(name("src", i)) + " VALUES (" + id + ", N'a', " + value + ")")
	}
	for i, c := range cases {
		f.Exec("CREATE TABLE " + f.Table(name("src", i)) + " (id int NOT NULL, note nvarchar(5) NOT NULL, mark " + c.column + " NULL)")
		insert(i, "1", c.greatest)
		insert(i, "2", c.again)
		pipelines[name("dst", i)] = overlapPipeline(f, name("src", i), name("dst", i), "mark", c.overlap) + "columns:\n  mark:\n    type: " + c.override + "\n"
	}
	dir := projectOf(t, f, pipelines)
	first, _, err := runIn(t, f, dir)
	everySucceeded(t, first, err)
	for i, c := range cases {
		insert(i, "3", c.late)
	}
	for _, by := range []func(i int) string{func(i int) string { return "1 by " + cases[i].by }, func(int) string { return "0 by null" }} {
		result, _, err := runIn(t, f, dir)
		everySucceeded(t, result, err)
		for i, c := range cases {
			if got := lateIn(t, f, dir, result, name("dst", i)); got != by(i) {
				t.Errorf("%s as %s: late rows %s, want %s", c.column, c.override, got, by(i))
			}
			if got := columnsOf(t, f, name("dst", i)); len(got) != 3 {
				t.Errorf("%s as %s: the target's columns are %q, want 3 of them", c.column, c.override, got)
			}
		}
	}
}

// The warning comes when the furthest late row is over three quarters of the
// overlap below the watermark, and not at three quarters. It names the sweep,
// which looks for those that were later still.
func TestALateRowCloseToTheEndOfTheOverlapWarns(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-10T10:00:00')")
	f.Exec("CREATE TABLE " + f.Table("numbered") + " (id int NOT NULL, note nvarchar(5) NOT NULL); INSERT INTO " + f.Table("numbered") + " VALUES (1000, N'a')")
	dated := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "2 hours")})
	numbered := projectOf(t, f, map[string]string{"by_id": overlapPipeline(f, "numbered", "by_id", "id", "100")})
	step := func(dir, insert, warns string) {
		t.Helper()
		f.Exec(insert)
		result, sink, err := runIn(t, f, dir)
		succeeded(t, result, err)
		got := lateWarnings(sink)
		if warns == "" {
			if len(got) != 0 {
				t.Errorf("after %s: warned %q", insert, got)
			}
			return
		}
		if len(got) != 1 {
			t.Fatalf("after %s: %d warnings %q, want one", insert, len(got), got)
		}
		says(t, got[0], warns, "over three quarters", "others may have been later still", "--sweep looks for them", "a wider overlap")
	}
	step(dated, "SELECT 1", "")
	step(dated, "INSERT INTO "+f.Table("src")+" VALUES (2, N'a', '2026-01-10T08:30:00')", "")
	step(dated, "INSERT INTO "+f.Table("src")+" VALUES (3, N'a', '2026-01-10T08:29:59')", "1h30m1s below the watermark on changed_at")
	// The same rows read again are not late.
	step(dated, "SELECT 1", "")
	step(numbered, "SELECT 1", "")
	step(numbered, "INSERT INTO "+f.Table("numbered")+" VALUES (925, N'a')", "")
	step(numbered, "INSERT INTO "+f.Table("numbered")+" VALUES (924, N'a')", "a row arrived 76 below the watermark on id")
}

// Of the runs that do not sweep, only one that started an overlap below the
// recorded watermark counts late rows. Any other has no count, which is not a count of none.
func TestOnlyAReadFromBelowTheRecordedWatermarkCountsLateRows(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL, ver rowversion)")
	insert := func(id, at string) {
		f.Exec("INSERT INTO " + f.Table("src") + " (id, note, changed_at) VALUES (" + id + ", N'a', '" + at + "')")
	}
	insert("1", "2026-01-10")
	project := func(text string) string { return projectOf(t, f, map[string]string{"dst": text}) }
	lapped := project(overlapPipeline(f, "src", "dst", "changed_at", "10 days"))
	step := func(when, dir string, run func(*testing.T, *testdb.Fixture, string) (engine.RunResult, *events, error), reason engine.ReadReason, want string) {
		t.Helper()
		result, sink, err := run(t, f, dir)
		p := succeeded(t, result, err)
		if got := lateIn(t, f, dir, result, "dst"); got != want {
			t.Errorf("%s: late rows %s, want %s", when, got, want)
		}
		if p.Watermark != nil && p.Watermark.Reason != reason {
			t.Errorf("%s: read for %s, want %s", when, p.Watermark.Reason, reason)
		}
		if message := closing(t, sink); want == "null by null" && strings.Contains(message, "below the watermark") {
			t.Errorf("%s: the closing line is %q", when, message)
		}
	}
	const none = "null by null"
	step("a first run", lapped, runIn, engine.ReadFirstRun, none)
	insert("2", "2026-01-09")
	step("a full refresh", lapped, refresh, engine.ReadFullRefresh, none)
	insert("3", "2026-01-08")
	step("no overlap", project(overlapPipeline(f, "src", "dst", "changed_at", "")), runIn, engine.ReadFromRecord, none)
	step("a changed watermark", project(overlapPipeline(f, "src", "dst", "ver", "")), runIn, engine.ReadWatermarkChanged, none)
	step("a rowversion", project(overlapPipeline(f, "src", "dst", "ver", "")), runIn, engine.ReadFromRecord, none)
	step("no watermark", project(mergePipeline(f, "src", "dst", "id")), runIn, "", none)
	insert("4", "2026-01-07")
	step("no recorded watermark", lapped, runIn, engine.ReadWatermarkMissing, none)
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD extra int NULL")
	insert("5", "2026-01-06")
	step("an added column", lapped, runIn, engine.ReadColumnAdded, none)
	insert("6", "2026-01-05")
	step("the recorded watermark", lapped, runIn, engine.ReadFromRecord, "1 by 432000")
}

// Under newest the older versions of a key are dropped before late rows are
// counted, so one that arrives late behind a newer one is none. The value is
// the source's, under an override too.
func TestAnOlderVersionThatNewestLeavesOutIsNotLate(t *testing.T) {
	t.Parallel()
	for _, columns := range []string{"", "columns:\n  changed_at:\n    type: datetime2(0)\n"} {
		f := testdb.New(t)
		versions(f, "(N'a1', N'v2', '2026-01-10T10:00:00'), (N'b1', N'v1', '2026-01-10T07:00:00')")
		dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at") + "overlap: 1 day\n" + columns})
		first, _, err := runIn(t, f, dir)
		succeeded(t, first, err)
		addVersions(f, "(N'a1', N'v1', '2026-01-10T01:00:00'), (N'b1', N'v3', '2026-01-10T09:00:00.250'), (N'b1', N'v2', '2026-01-10T08:00:00')")
		result, _, err := runIn(t, f, dir)
		succeeded(t, result, err)
		if got := lateIn(t, f, dir, result, "dst"); got != "1 by 3599.75" {
			t.Errorf("%q: late rows %s, want 1 by 3599.75", columns, got)
		}
		if got := notes(f); got != "a1=v2 b1=v3" {
			t.Errorf("%q: the target holds %s, want a1=v2 b1=v3", columns, got)
		}
	}
}

// A pipeline run that fails after its rows were counted records none and
// warns of none: the next one reads them again and finds them late.
func TestAFailedRunRecordsNoLateRows(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-10T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", "2 hours")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (2, N'a', '2026-01-10T08:00:00')")
	f.Exec("ALTER TABLE " + f.Table("dst") + " ADD CONSTRAINT " + "ck_" + f.Schema + " CHECK (id <> 2)")
	result, sink, err := runIn(t, f, dir)
	failedPipeline(t, result, err, engine.FailApplyFailed)
	if got, warned := lateIn(t, f, dir, result, "dst"), lateWarnings(sink); got != "null by null" || len(warned) != 0 {
		t.Errorf("a failed run: late rows %s and the warnings %q, want neither", got, warned)
	}
	f.Exec("ALTER TABLE " + f.Table("dst") + " DROP CONSTRAINT " + "ck_" + f.Schema)
	result, sink, err = runIn(t, f, dir)
	succeeded(t, result, err)
	if got, warned := lateIn(t, f, dir, result, "dst"), lateWarnings(sink); got != "1 by 7200" || len(warned) != 1 {
		t.Errorf("the run after it: late rows %s and the warnings %q, want 1 by 7200 and one", got, warned)
	}
}
