package local_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// reread runs the project in dir as a reread.
func reread(t *testing.T, f *testdb.Fixture, dir string) (engine.RunResult, *events, error) {
	t.Helper()
	return runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Reread: true}, nil)
}

// planOf plans what a request to run would do.
func planOf(t *testing.T, f *testdb.Fixture, req engine.PlanRequest) (engine.PlanResult, error) {
	t.Helper()
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env())})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return eng.Plan(ctx, req)
}

// saidOfReread is what a run's log says of the reread of a pipeline.
func saidOfReread(t *testing.T, sink *events, pipeline string) string {
	t.Helper()
	var said []string
	for _, ev := range sink.list {
		if is(ev, engine.EventLog, pipeline) && ev.Level == engine.LevelInfo {
			said = append(said, ev.Message)
		}
	}
	if len(said) != 1 {
		t.Fatalf("%s: the log says %q, want one line of the reread", pipeline, said)
	}
	return said[0]
}

// A reread loads the rows below the watermark that no run has read, none
// twice, and keeps those the source has purged, on a protected pipeline too.
// It writes a new watermark, which the next ordinary run goes on from, and
// status says that the run was a reread and why each read started where it did
// (#286, section 8).
func TestARereadLoadsWhatWasMissedAndDiscardsNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02'), (5, N'a', '2026-01-05')")
	dir := projectOf(t, f, map[string]string{
		"dst":   watermarkPipeline(f, "src", "dst", "changed_at") + "overlap: 1 day\nprotected: true\n",
		"whole": fullPipeline(f, "src", "whole"),
	})
	first, _, err := runIn(t, f, dir)
	if err != nil || first.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v, %s", err, reasons(first))
	}
	// The source purges row 1, commits row 3 too late for the overlap and
	// changes row 2 without moving its time.
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 1; UPDATE " + f.Table("src") + " SET note = N'b' WHERE id = 2")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'a', '2026-01-03')")
	ordinary, _, err := runIn(t, f, dir)
	if err != nil || idsIn(f, "dst") != "1a 2a 5a" {
		t.Fatalf("an ordinary run: %v; the target holds %s, want 1a 2a 5a", err, idsIn(f, "dst"))
	}

	plan, err := planOf(t, f, engine.PlanRequest{ProjectDir: dir, Reread: true})
	if err != nil {
		t.Fatal(err)
	}
	entry := planned(t, plan, "dst")
	if !plan.Reread || entry.Watermark == nil || startOf(*entry.Watermark) != "changed_at recorded null from null: reread" || len(entry.Warnings) != 0 {
		t.Errorf("the plan: reread %t, %+v, warnings %+v", plan.Reread, entry.Watermark, entry.Warnings)
	}
	result, sink, err := reread(t, f, dir)
	if err != nil || result.Outcome != engine.OutcomeSucceeded || !result.Reread || result.FullRefresh {
		t.Fatalf("the reread: %v, %+v", err, result)
	}
	p := result.Pipelines[0]
	if summary(p) != "3 3 2 null" || startOf(p.Watermark.PlanWatermark) != startOf(*entry.Watermark) {
		t.Errorf("the reread: change summary %s, read %s; want 3 3 2 null and what the plan says", summary(p), startOf(p.Watermark.PlanWatermark))
	}
	if p.Watermark.LateRows != nil {
		t.Errorf("the reread counts %d late rows, want none counted: it did not go on from the watermark", *p.Watermark.LateRows)
	}
	if got := idsIn(f, "dst"); got != "1a 2b 3a 5a" {
		t.Errorf("the target holds %s, want 1a 2b 3a 5a", got)
	}
	says(t, saidOfReread(t, sink, "dst"), "reads every row of "+f.Table("src"), "2026-01-05")
	says(t, saidOfReread(t, sink, "whole"), "--reread has no effect", "whole is a full pipeline")
	if warned := warningsIn(sink); len(warned) != 0 {
		t.Errorf("warned %q", warned)
	}

	for run, want := range map[string]struct {
		reread bool
		read   string
	}{
		ordinary.RunID: {false, "from 2026-01-04 00:00:00.000000 to 2026-01-05 00:00:00.000000: record"},
		result.RunID:   {true, "from null to 2026-01-05 00:00:00.000000: reread"},
	} {
		if got := readShown(t, f, dir, run, "dst"); got != want.read {
			t.Errorf("status shows %q, want %q", got, want.read)
		}
		status, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: run})
		if err != nil {
			t.Fatal(err)
		}
		if status.Run.Reread != want.reread {
			t.Errorf("status says a reread was asked for: %t, want %t", status.Run.Reread, want.reread)
		}
	}
	next, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")}))
	if p := succeeded(t, next, err); startOf(p.Watermark.PlanWatermark) != "changed_at recorded 2026-01-05 00:00:00.000000 from 2026-01-05 00:00:00.000000: record" {
		t.Errorf("the run after: read %s", startOf(p.Watermark.PlanWatermark))
	}
}

// The watermark a reread writes is that of the rows it read, also when it is
// below the one recorded: a number that was far too large is repaired. With
// no row it writes none, and the next run reads everything.
func TestARereadPassesOverTheRecordedWatermark(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, change_no bigint NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', 1), (2, N'a', 999999999)")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "change_no")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("UPDATE " + f.Table("src") + " SET change_no = 2 WHERE id = 2; INSERT INTO " + f.Table("src") + " VALUES (3, N'a', 3)")
	result, _, err := reread(t, f, dir)
	succeeded(t, result, err)
	if watermarkOf(t, f, "dst") != "3" || idsIn(f, "dst") != "1a 2a 3a" {
		t.Errorf("%s recorded and the target holds %s, want 3 and 1a 2a 3a", watermarkOf(t, f, "dst"), idsIn(f, "dst"))
	}
	f.Exec("DELETE FROM " + f.Table("src"))
	result, _, err = reread(t, f, dir)
	succeeded(t, result, err)
	if watermarkOf(t, f, "dst") != "none" || idsIn(f, "dst") != "1a 2a 3a" {
		t.Errorf("after an empty extract: %s recorded and the target holds %s, want none and 1a 2a 3a", watermarkOf(t, f, "dst"), idsIn(f, "dst"))
	}
}

// A reread that fails, or is cancelled, leaves the target and the watermark as
// they were, and the next ordinary run reads on from there.
func TestAFailedOrCancelledRereadLeavesTheOldWatermark(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	before := loadStateOf(f, "dst")
	asItWas := func(how string) {
		t.Helper()
		if got := loadStateOf(f, "dst"); !reflect.DeepEqual(got, before) || idsIn(f, "dst") != "1a 2a" {
			t.Errorf("%s: the load state is %q and the target holds %s, want both as they were", how, got, idsIn(f, "dst"))
		}
	}

	// Below the watermark one key is on two rows.
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'b', '2026-01-01'), (3, N'a', '2026-01-03')")
	failed, _, err := reread(t, f, dir)
	failedPipeline(t, failed, err, engine.FailCheckFailed)
	asItWas("a failed reread")
	if got := readShown(t, f, dir, failed.RunID, "dst"); got != "from null to null: reread" {
		t.Errorf("the failed reread is shown as %q", got)
	}
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE note = N'b'")
	for _, stage := range []engine.Stage{engine.StageExtract, engine.StageCheck, engine.StageLoad} {
		run := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Reread: true}, func(ev engine.Event, cancel func()) {
			if is(ev, engine.EventStageFinished, "dst") && *ev.Stage == stage {
				cancel()
			}
		})
		if run.err != nil || outcomes(run.result) != "dst:interrupted" {
			t.Fatalf("cancelled after %s: %v, %s", stage, run.err, reasons(run.result))
		}
		asItWas("cancelled after " + string(stage))
	}

	next, _, err := runIn(t, f, dir)
	p := succeeded(t, next, err)
	if got := startOf(p.Watermark.PlanWatermark); got != "changed_at recorded 2026-01-02 00:00:00.000000 from 2026-01-02 00:00:00.000000: record" || summary(p) != "2 2 1 null" {
		t.Errorf("the next run read %s, with the change summary %s", got, summary(p))
	}
}

// A run that selects an append pipeline, and one that is a full refresh too,
// is refused as a whole by plan and by run, and is not recorded.
func TestARereadThatIsRefusedRecordsNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01')")
	dir := projectOf(t, f, map[string]string{
		"a_merge": watermarkPipeline(f, "src", "a_merge", "changed_at"), "b_log": appendPipeline(f, "src", "b_log"), "c_log": appendPipeline(f, "src", "c_log"),
	})
	first, _, err := runIn(t, f, dir)
	if err != nil || first.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v, %s", err, reasons(first))
	}
	runs := func() int64 {
		return mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.runs WHERE project = N'"+f.Project+"'"))
	}
	before := runs()
	for name, c := range map[string]struct {
		req  engine.RunRequest
		says []string
	}{
		"append pipelines":    {engine.RunRequest{Reread: true}, []string{"b_log, c_log are append pipelines", "nothing was run"}},
		"with a full refresh": {engine.RunRequest{Reread: true, FullRefresh: true, Select: []string{"a_merge"}}, []string{"--reread and --full-refresh do not go together"}},
	} {
		c.req.ProjectDir = dir
		_, planErr := planOf(t, f, engine.PlanRequest(c.req))
		result, _, runErr := runWith(t, env(f.Env()), c.req, nil)
		for by, err := range map[string]error{"plan": planErr, "run": runErr} {
			says(t, engineError(t, err, engine.CodeRereadRefused).Message, c.says...)
			if err.Error() != planErr.Error() {
				t.Errorf("%s: %s says %v, and plan %v", name, by, err, planErr)
			}
		}
		if result.RunID != "" || runs() != before {
			t.Errorf("%s: %+v, and %d runs are recorded, want the %d there were", name, result, runs(), before)
		}
	}
	without, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Reread: true, Exclude: []string{"b_log", "c_log"}}, nil)
	succeeded(t, without, err)
}

// A reread under a used run key skips what had succeeded under it, and rereads
// the rest.
func TestARereadUnderAUsedRunKeySkipsWhatHadSucceeded(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01')")
	dir := projectOf(t, f, map[string]string{"a": watermarkPipeline(f, "src", "a", "changed_at"), "b": watermarkPipeline(f, "late", "b", "changed_at")})
	first, _, err := keyed(t, f, dir, "monday")
	if err != nil || outcomes(first) != "a:succeeded b:source_metadata_failed" {
		t.Fatalf("%v, %s", err, reasons(first))
	}
	f.Exec("SELECT * INTO " + f.Table("late") + " FROM " + f.Table("src"))
	for _, want := range []string{"a:skipped b:succeeded", "a:skipped b:skipped"} {
		again, sink, err := keyed(t, f, dir, "monday", func(req *engine.RunRequest) { req.Reread = true })
		if err != nil || outcomes(again) != want {
			t.Fatalf("%v, %s; want %s", err, reasons(again), want)
		}
		for _, ev := range sink.list {
			if is(ev, engine.EventLog, "a") {
				t.Errorf("the log says of a skipped pipeline: %s", ev.Message)
			}
		}
	}
	other, _, err := keyed(t, f, dir, "a reread by hand", func(req *engine.RunRequest) { req.Reread = true })
	if err != nil || outcomes(other) != "a:succeeded b:succeeded" {
		t.Errorf("under another key: %v, %s", err, reasons(other))
	}
}

// Where every row is read already, the log says that a reread had no effect.
func TestTheLogSaysWhereARereadHadNoEffect(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01')")
	dir := projectOf(t, f, map[string]string{
		"a_full": fullPipeline(f, "src", "a_full"), "b_grouped": groupReplacePipeline(f, "src", "b_grouped", "id"),
		"c_merge": mergePipeline(f, "src", "c_merge", "id"), "d_new": mergePipeline(f, "src", "d_new", "id"),
	})
	first, _, err := runIn(t, f, dir)
	if err != nil || first.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v, %s", err, reasons(first))
	}
	writePipeline(t, dir, "d_new", watermarkPipeline(f, "src", "d_new", "changed_at"))
	result, sink, err := reread(t, f, dir)
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v, %s", err, reasons(result))
	}
	for pipeline, why := range map[string]string{
		"a_full": "a full pipeline", "b_grouped": "a group replace pipeline", "c_merge": "declares no watermark", "d_new": "no watermark is recorded",
	} {
		says(t, saidOfReread(t, sink, pipeline), "--reread has no effect on what "+pipeline+" reads", why)
	}
	if got := readShown(t, f, dir, result.RunID, "d_new"); got != "from null to 2026-01-01 00:00:00.000000: watermark_missing" {
		t.Errorf("status shows %q", got)
	}
}

// changesCase is a source whose key a1 has become A1, which the target
// compares as equal: a table that tells the two apart, so that it can hold
// both.
func changesCase(t *testing.T, f *testdb.Fixture, pipeline string) (dir string) {
	t.Helper()
	versions(f, "(N'a1', N'v1', '2026-01-01'), (N'b1', N'v1', '2026-01-02')")
	dir = projectOf(t, f, map[string]string{"dst": pipeline})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("UPDATE " + f.Table("src") + " SET code = N'A1', note = N'v2', changed_at = '2026-01-03' WHERE code = N'a1'")
	return dir
}

// A plain reread is the way out of a key that is equal only as the target
// compares: it has read every key of the source, so it replaces the row, and
// says so. It does on a protected pipeline, on a merge with no watermark and
// where the newest row of a key is kept; and it fails where the source holds
// both keys (#286, section 3, rule 4).
func TestARereadReplacesAKeyWrittenAnotherWayUnlessTheSourceHoldsBoth(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		pipeline func(f *testdb.Fixture) string
		// both is what the error says when the source holds both.
		both string
	}{
		"past a watermark": {func(f *testdb.Fixture) string {
			return mergePipeline(f, "src", "dst", "code") + "watermark: changed_at\n"
		}, "on more than one row"},
		"protected":            {func(f *testdb.Fixture) string { return mergePipeline(f, "src", "dst", "code") + "protected: true\n" }, "on more than one row"},
		"with no watermark":    {func(f *testdb.Fixture) string { return mergePipeline(f, "src", "dst", "code") }, "on more than one row"},
		"with the newest kept": {func(f *testdb.Fixture) string { return newestPipeline(f, "changed_at") }, "in more than one way"},
		"with the newest kept, by a rounded watermark": {func(f *testdb.Fixture) string {
			return newestPipeline(f, "changed_at") + "columns:\n  changed_at:\n    type: date\n"
		}, "in more than one way"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			dir := changesCase(t, f, c.pipeline(f))
			// The key that is there is the older row, or another row.
			addVersions(f, "(N'a1', N'v1', '2026-01-02T12:00:00')")
			result, _, err := reread(t, f, dir)
			says(t, failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message, c.both, "code 'A1'")
			if got := notes(f); got != "a1=v1 b1=v1" {
				t.Errorf("the source holds both, and the target %s, want it as it was", got)
			}

			f.Exec("DELETE FROM " + f.Table("src") + " WHERE code = N'a1'")
			stopped, _, err := runIn(t, f, dir)
			says(t, failedPipeline(t, stopped, err, engine.FailCheckFailed).Error.Message, "code 'A1' would replace code 'a1'", "run with --reread")
			result, sink, err := reread(t, f, dir)
			if got := summary(succeeded(t, result, err)); got != "2 2 2 null" {
				t.Errorf("the reread's change summary = %s, want 2 2 2 null", got)
			}
			if got := notes(f); got != "A1=v2 b1=v1" {
				t.Errorf("the target holds %s, want A1=v2 b1=v1", got)
			}
			warned := warningsIn(sink)
			if len(warned) != 1 {
				t.Fatalf("warned %q, want one warning of the replaced key", warned)
			}
			says(t, warned[0], "1 key", "code 'A1' replaces code 'a1'")
			next, _, err := runIn(t, f, dir)
			succeeded(t, next, err)
		})
	}
}

// A read of every row that scoot chose by itself does not replace such a key:
// nobody has said that the two are one row.
func TestAReadOfEveryRowThatWasNotAskedForStillStopsOnAKeyWrittenAnotherWay(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := changesCase(t, f, mergePipeline(f, "src", "dst", "code")+"watermark: changed_at\n")
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD region nvarchar(8) NULL")
	result, _, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message, "code 'A1' would replace code 'a1'")
	if p.Watermark == nil || p.Watermark.Reason != engine.ReadColumnAdded || notes(f) != "a1=v1 b1=v1" {
		t.Errorf("read for %+v, and the target holds %s", p.Watermark, notes(f))
	}
}

// Under newest, a key the source has held in two ways stops a reread only
// where the target would lose one: not when the target's row is replaced by
// its own key.
func TestARereadUnderNewestGoesOnWhereTheTargetsKeyIsTheNewestOne(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	versions(f, "(N'A1', N'v1', '2026-01-01'), (N'a1', N'v2', '2026-01-02')")
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at")})
	for i, run := range []func(*testing.T, *testdb.Fixture, string) (engine.RunResult, *events, error){runIn, reread} {
		result, sink, err := run(t, f, dir)
		succeeded(t, result, err)
		if warned := strings.Join(warningsIn(sink), "\n"); notes(f) != "a1=v2" || warned != "" {
			t.Errorf("run %d: the target holds %s, and warned %q", i+1, notes(f), warned)
		}
	}
}
