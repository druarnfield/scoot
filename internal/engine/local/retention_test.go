package local_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// recordRun inserts what a run that started the given days ago left: the
// run with its outcome, and its pipeline runs, each written pipeline:outcome.
func recordRun(t *testing.T, exec func(string), project, environment string, daysAgo int, outcome, pipelineRuns string) string {
	t.Helper()
	// Run ids sort by when they were made, and a run that starts locks up to
	// the next one: an old run a test holds must not come after it.
	id := fmt.Sprintf("%012x", time.Now().AddDate(0, 0, -daysAgo).UnixMilli())
	id = id[:8] + "-" + id[8:] + someRunID(t)[13:]
	exec(fmt.Sprintf(`INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, outcome)
VALUES (N'%s', N'%s', N'%s', N'dev', N'[]', N'[]', 0, N'test', DATEADD(day, -%d, SYSUTCDATETIME()), N'%s')`, id, project, environment, daysAgo, outcome))
	for _, one := range strings.Fields(pipelineRuns) {
		pipeline, outcome, _ := strings.Cut(one, ":")
		exec(fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome, error_code, error_message)
SELECT run_id, N'%s', N'db.s.%[1]s', N'full', started_at, N'%[2]s', IIF(N'%[2]s' = N'failed', N'load_failed', NULL), IIF(N'%[2]s' = N'failed', N'made up', NULL) FROM _scoot.runs WHERE run_id = N'%[3]s'`, pipeline, outcome, id))
	}
	return id
}

// kept is the runs that are still recorded of those given, each with its
// pipelines, as "id: a b".
func kept(query func(string) [][]any, ids ...string) []string {
	out := []string{}
	for _, id := range ids {
		if len(query("SELECT 1 AS found FROM _scoot.runs WHERE run_id = N'"+id+"'")) == 0 {
			continue
		}
		line := id + ":"
		for _, row := range query("SELECT pipeline FROM _scoot.pipeline_runs WHERE run_id = N'" + id + "' ORDER BY pipeline") {
			line += " " + mssql.String(row[0])
		}
		out = append(out, line)
	}
	return out
}

// setting adds a line to the project's one environment, whose keys end the
// project file.
func setting(t *testing.T, dir, line string) {
	t.Helper()
	path := filepath.Join(dir, "scoot_project.yaml")
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(text, "    "+line+"\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ownRecords is a database of the test's own and a project of the one full
// pipeline a with a retention period of 30 days. Every test here that prunes
// has one: a run does not prune while another in the database is at it, and
// some of them hold or break the records.
type ownRecords struct {
	*testdb.OwnDatabase
	t   *testing.T
	f   *testdb.Fixture
	dir string
}

// newUnlimitedRecords is one without the retention period.
func newUnlimitedRecords(t *testing.T) *ownRecords {
	t.Helper()
	f := testdb.New(t)
	source(f, "src")
	srv, dir := ownDatabase(t, f, map[string]string{"a": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.a\nstrategy: full\n"})
	migrated(t, srv, int(state.Version))
	return &ownRecords{srv, t, f, dir}
}

func newOwnRecords(t *testing.T) *ownRecords {
	t.Helper()
	o := newUnlimitedRecords(t)
	setting(t, o.dir, "retention_days: 30")
	return o
}

func (o *ownRecords) exec(tsql string) { o.t.Helper(); execute(o.t, o.OwnDatabase, tsql) }

func (o *ownRecords) query(tsql string) [][]any {
	o.t.Helper()
	rows, err := o.Query(context.Background(), tsql)
	if err != nil {
		o.t.Fatalf("%s\n%v", tsql, err)
	}
	return rows
}

// old records two old successes of a pipeline that has left the project: the
// first is to be pruned and the second stays.
func (o *ownRecords) old() (goes, stays string) {
	o.t.Helper()
	return recordRun(o.t, o.exec, o.f.Project, "test", 90, "succeeded", "gone:succeeded"),
		recordRun(o.t, o.exec, o.f.Project, "test", 80, "succeeded", "gone:succeeded")
}

// manyOld records n old runs with no pipeline run, one a minute.
func (o *ownRecords) manyOld(n int) {
	o.t.Helper()
	o.exec(fmt.Sprintf(`INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, outcome)
SELECT LOWER(CONVERT(nchar(36), NEWID())), N'%s', N'test', N'dev', N'[]', N'[]', 0, N'test', DATEADD(minute, n.n, DATEADD(day, -90, SYSUTCDATETIME())), N'interrupted'
FROM (SELECT TOP (%d) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS n FROM sys.all_columns a CROSS JOIN sys.all_columns b) AS n`, o.f.Project, n))
}

// oldRuns counts the runs the retention period does not cover.
func (o *ownRecords) oldRuns() int64 {
	o.t.Helper()
	return mssql.Int(o.query("SELECT COUNT(*) AS n FROM _scoot.runs WHERE started_at < DATEADD(day, -30, SYSUTCDATETIME())")[0][0])
}

// ended checks that a run ended, and is recorded, with the outcome, that it
// returned no error, and that its closing line is its last.
func (o *ownRecords) ended(result engine.RunResult, sink *events, err error, want engine.Outcome) {
	o.t.Helper()
	if err != nil || result.Outcome != want {
		o.t.Errorf("the run: %s, %s, %v; want %s and no error", result.Outcome, outcomes(result), err, want)
	}
	if got := mssql.String(o.query("SELECT outcome FROM _scoot.runs WHERE run_id = N'" + result.RunID + "'")[0][0]); got != string(want) {
		o.t.Errorf("the run is recorded as %s, want %s", got, want)
	}
	if last := sink.list[len(sink.list)-1]; last.Event != engine.EventRunFinished || *last.Outcome != want {
		o.t.Errorf("the last event is %+v, want the closing line", last)
	}
}

// warned is the messages the run logged as warnings.
func warned(sink *events) []string {
	var out []string
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog && ev.Level == engine.LevelWarn {
			out = append(out, ev.Message)
		}
	}
	return out
}

// pruning runs the project and fails the test unless the run succeeded with
// no warning.
func pruning(t *testing.T, f *testdb.Fixture, dir string) engine.RunResult {
	t.Helper()
	result, sink, err := runIn(t, f, dir)
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the run: %s, %v", outcomes(result), err)
	}
	if said := warned(sink); len(said) > 0 {
		t.Fatalf("the run warned: %q", said)
	}
	return result
}

// What always stays is judged for each pipeline by itself, also for one that
// has left the project, as all of these but "a" have.
func TestARunPrunesWhatIsOlderThanTheRetentionPeriodAndKeepsWhatAlwaysStays(t *testing.T) {
	t.Parallel()
	o := newUnlimitedRecords(t)
	f := o.f

	// Each run is days ago:outcome, oldest first; a star says it stays.
	cases := map[string]string{
		"all_old":           "90:succeeded 60:succeeded 40:succeeded*",
		"loaded_since":      "90:succeeded 80:failed 60:succeeded 20:succeeded*",
		"by_a_day":          "33:succeeded 31:succeeded 29:succeeded* 28:succeeded*",
		"failing":           "90:succeeded 80:failed 70:succeeded* 60:failed* 50:failed 40:failed*",
		"failing_since_now": "90:succeeded 80:succeeded* 20:failed* 10:failed*",
		"fails_again":       "90:succeeded* 80:failed* 70:failed 20:failed* 10:interrupted*",
		"never_succeeded":   "90:interrupted 80:failed* 70:failed 60:failed*",
		"never_even_failed": "90:interrupted 80:skipped 70:interrupted*",
		"not_failures":      "90:succeeded* 80:interrupted 70:skipped 60:failed* 50:failed 40:skipped*",
		"put_right":         "90:failed 80:succeeded 70:failed 60:succeeded* 50:interrupted*",
		"once":              "90:failed*",
		"a":                 "90:succeeded 60:failed 40:failed",
	}
	var all, stay []string
	for pipeline, runs := range cases {
		for _, run := range strings.Fields(runs) {
			var days int
			var outcome string
			if _, err := fmt.Sscanf(strings.TrimSuffix(run, "*"), "%d:%s", &days, &outcome); err != nil {
				t.Fatal(err)
			}
			id := recordRun(t, o.exec, f.Project, "test", days, "failed", pipeline+":"+outcome)
			all = append(all, id)
			if strings.HasSuffix(run, "*") {
				stay = append(stay, id+": "+pipeline)
			}
		}
	}

	// Without the setting nothing goes, and no other command prunes.
	pruning(t, f, o.dir)
	before := map[string]string{}
	for pipeline := range cases {
		h := historyOf(t, f, o.dir, pipeline, 1)
		before[pipeline] = asJSON(t, h.Failure) + inHistory(h)[0]
	}
	setting(t, o.dir, "retention_days: 30")
	if _, err := planKeyed(t, f, o.dir, ""); err != nil {
		t.Fatal(err)
	}
	if got := kept(o.query, all...); len(got) != len(all) {
		t.Fatalf("%d of %d runs are left before any run with a retention period", len(got), len(all))
	}

	pruning(t, f, o.dir)
	got := kept(o.query, all...)
	for _, run := range got {
		if !slices.Contains(stay, run) {
			t.Errorf("not pruned: %s", run)
		}
	}
	for _, run := range stay {
		if !slices.Contains(got, run) {
			t.Errorf("pruned: %s", run)
		}
	}
	// What status says of where each began to fail is what it said before.
	for pipeline, want := range before {
		if pipeline == "a" {
			continue // It has succeeded once more.
		}
		h := historyOf(t, f, o.dir, pipeline, 1)
		if got := asJSON(t, h.Failure) + inHistory(h)[0]; got != want {
			t.Errorf("%s: status --history says\n%s\nand said before\n%s", pipeline, got, want)
		}
	}
	// A run that finds nothing more to prune prunes nothing more.
	pruning(t, f, o.dir)
	if again := kept(o.query, all...); !slices.Equal(again, got) {
		t.Errorf("the next run left %v of %v", again, got)
	}
}

// A run is kept in part: its row stays while one of its pipeline runs does,
// and a run that is still going is left whole.
func TestARunsRowStaysWhileOneOfItsPipelineRunsIsKept(t *testing.T) {
	t.Parallel()
	o := newOwnRecords(t)
	f, dir := o.f, o.dir
	record := func(daysAgo int, outcome, pipelineRuns string) string {
		return recordRun(t, o.exec, f.Project, "test", daysAgo, outcome, pipelineRuns)
	}
	empty := record(96, "interrupted", "")
	alive := record(95, "running", "p0:succeeded p1:failed p2:running")
	dead := record(94, "running", "p0:succeeded p1:running")
	// A run whose record was closed with a pipeline run it could not close.
	unknown := record(93, "failed", "p0:skipped p1:running")
	part := record(90, "failed", "p0:succeeded p1:succeeded p2:failed")
	whole := record(85, "succeeded", "p0:skipped p1:skipped")
	last := record(80, "failed", "p0:succeeded p1:failed")
	young := record(5, "interrupted", "")

	holder, err := o.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	for _, id := range []string{alive, unknown} {
		if granted, err := holder.Lock(context.Background(), state.RunLock(id), 0); err != nil || !granted {
			t.Fatalf("take the live run's lock: %t, %v", granted, err)
		}
	}

	result, _, err := runIn(t, f, dir) // It warns of the dead run.
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the run: %s, %v", outcomes(result), err)
	}
	want := []string{alive + ": p0 p1 p2", unknown + ": p1", part + ": p1 p2", last + ": p0 p1", young + ":"}
	if got := kept(o.query, empty, alive, dead, unknown, part, whole, last, young); !slices.Equal(got, want) {
		t.Errorf("left:\n got %q\nwant %q", got, want)
	}

	status, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: part})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(status); !slices.Equal(got, []string{"p1", "p2"}) || status.Run == nil || status.Run.RunID != part {
		t.Errorf("status --run shows %v of %+v, want what is left of the run", got, status.Run)
	}
	_, err = statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: whole})
	_ = engineError(t, err, engine.CodeUnknownRun)
}

func TestPruningTouchesOnlyTheRunRecordOfItsOwnProjectAndEnvironment(t *testing.T) {
	t.Parallel()
	o := newOwnRecords(t)
	f, elsewhere := o.f, "elsewhere"

	var others []string
	// SQL Server's = takes the last three for this run's own.
	for _, of := range [][2]string{{elsewhere, "test"}, {f.Project, "prod"}, {f.Project, "TEST"}, {f.Project, "test "}, {strings.ToUpper(f.Project), "test"}} {
		for _, daysAgo := range []int{90, 80} {
			others = append(others, recordRun(t, o.exec, of[0], of[1], daysAgo, "succeeded", "a:succeeded b:failed"))
		}
	}
	goes := recordRun(t, o.exec, f.Project, "test", 90, "succeeded", "a:succeeded")
	for _, project := range []string{f.Project, elsewhere} {
		o.exec(fmt.Sprintf(`INSERT INTO _scoot.targets (project, target, pipeline, strategy, created_run_id, last_success_run_id, created_at, last_success_at)
VALUES (N'%s', N'db.s.old', N'a', N'full', N'%[2]s', N'%[2]s', '2001-01-01', '2001-01-01')`, project, goes))
		o.exec(fmt.Sprintf(`INSERT INTO _scoot.definition_history (project, target, entry, format, document, run_id, recorded_at)
VALUES (N'%[1]s', N'db.s.old', 1, 1, N'{}', N'%[2]s', '2001-01-01'), (N'%[1]s', N'db.s.old', 2, 1, N'{}', N'%[2]s', '2001-01-02')`, project, goes))
	}
	left := kept(o.query, others...)
	if len(left) != len(others) {
		t.Fatalf("%d other runs are recorded, want %d", len(left), len(others))
	}

	pruning(t, f, o.dir)
	if got := kept(o.query, goes); len(got) != 0 {
		t.Fatalf("nothing was pruned: %v is left", got)
	}
	if got := kept(o.query, others...); !slices.Equal(got, left) {
		t.Errorf("of the other runs are left\n%q\nwant all of\n%q", got, left)
	}
	for table, want := range map[string]int64{"targets": 2, "definition_history": 4} {
		if got := mssql.Int(value(t, o.OwnDatabase, "SELECT COUNT(*) FROM _scoot."+table+" WHERE target = N'db.s.old'")); got != want {
			t.Errorf("%s holds %d of the old rows, want %d", table, got, want)
		}
	}
}

// The key is read before the run prunes, so the retry that comes first is
// still skipped, and the one after it loads again: scoot cannot tell.
func TestAPrunedRunKeyLoadsAgain(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2)")
	srv, dir := ownDatabase(t, f, map[string]string{"a": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.a\nstrategy: append\n"})
	setting(t, dir, "retention_days: 30")
	run := func(key, want string, rows int64) engine.RunResult {
		t.Helper()
		result, _, err := keyed(t, f, dir, key)
		if err != nil || outcomes(result) != want {
			t.Fatalf("the run under %s: %s, %v; want %s", key, outcomes(result), err, want)
		}
		if got := mssql.Int(value(t, srv, "SELECT COUNT(*) FROM dbo.a")); got != rows {
			t.Errorf("after the run under %s the target holds %d rows, want %d", key, got, rows)
		}
		return result
	}
	monday := run("monday", "a:succeeded", 2)
	for _, table := range []string{"runs", "pipeline_runs"} {
		execute(t, srv, "UPDATE _scoot."+table+" SET started_at = DATEADD(day, -40, started_at) WHERE run_id = N'"+monday.RunID+"'")
	}
	// While it is the latest success its key holds, whatever its age.
	run("monday", "a:skipped", 2)
	run("monday", "a:skipped", 2)
	run("tuesday", "a:succeeded", 4)
	run("monday", "a:succeeded", 6)
}

func TestAFailureToPruneIsAWarningAndChangesNothingElse(t *testing.T) {
	t.Parallel()
	for _, want := range []engine.Outcome{engine.OutcomeSucceeded, engine.OutcomeFailed} {
		t.Run(string(want), func(t *testing.T) {
			t.Parallel()
			o := newOwnRecords(t)
			goes, stays := o.old()
			// The run's row goes last: the pipeline run deleted before it
			// comes back.
			o.exec("CREATE TRIGGER _scoot.refuses ON _scoot.runs AFTER DELETE AS THROW 50001, N'made to fail', 1")
			if want == engine.OutcomeFailed {
				o.f.Exec("DROP TABLE " + o.f.Table("src"))
			}
			result, sink, err := runIn(t, o.f, o.dir)
			o.ended(result, sink, err, want)
			said := warned(sink)
			if len(said) != 1 || !strings.Contains(said[0], "could not prune") || !strings.Contains(said[0], "made to fail") {
				t.Errorf("warnings %q, want one that says pruning failed and why", said)
			}
			if got := kept(o.query, goes, stays); !slices.Equal(got, []string{goes + ": gone", stays + ": gone"}) {
				t.Errorf("left %q, want both runs whole", got)
			}

			// The next run that can prune does, whether or not it succeeds.
			o.exec("DROP TRIGGER _scoot.refuses")
			result, sink, err = runIn(t, o.f, o.dir)
			o.ended(result, sink, err, want)
			if got := kept(o.query, goes, stays); !slices.Equal(got, []string{stays + ": gone"}) {
				t.Errorf("then left %q, want the newer run only", got)
			}
		})
	}
}

// Pruning gives up on a lock long before the environment's lock wait, which
// is 60 seconds here: while it waits, it may hold up a migration, and that
// every apply.
func TestPruningGivesUpOnRowsAnotherSessionHolds(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		o := newOwnRecords(t)
		setSnapshot(t, o.OwnDatabase, setting)
		goes, _ := o.old()
		holder, _ := session(t, o.OwnDatabase)
		in(t, holder, "UPDATE _scoot.pipeline_runs SET load_ms = 1 WHERE run_id = N'"+goes+"'")

		var loaded time.Time
		result, sink, err := runWith(t, env(o.f.Env()), engine.RunRequest{ProjectDir: o.dir}, func(ev engine.Event) {
			if is(ev, engine.EventPipelineFinished, "a") {
				loaded = time.Now()
			}
		})
		if waited := time.Since(loaded); waited > 25*time.Second {
			t.Errorf("the run ended %s after its last pipeline", waited)
		}
		o.ended(result, sink, err, engine.OutcomeSucceeded)
		if said := warned(sink); len(said) != 1 || !strings.Contains(said[0], "another session held scoot's records for over 5 seconds") || !strings.Contains(said[0], "(SQL Server error 1222") {
			t.Errorf("warnings %q, want one that says what pruning waited for, with SQL Server's number", said)
		}
		in(t, holder, "COMMIT")
		if got := kept(o.query, goes); len(got) != 1 {
			t.Error("the held row was deleted")
		}
	})
}

func TestPruningStopsWhenTheStateSchemaHasMoved(t *testing.T) {
	t.Parallel()
	moved := fmt.Sprintf("the state schema moved to version %d", state.Version+1)

	t.Run("before it began", func(t *testing.T) {
		t.Parallel()
		o := newOwnRecords(t)
		goes, stays := o.old()
		result, sink, err := runWith(t, env(o.f.Env()), engine.RunRequest{ProjectDir: o.dir}, func(ev engine.Event) {
			if is(ev, engine.EventPipelineFinished, "a") {
				o.exec(newerMigration())
			}
		})
		o.ended(result, sink, err, engine.OutcomeSucceeded)
		if said := warned(sink); len(said) != 1 || !strings.Contains(said[0], moved) {
			t.Errorf("warnings %q, want one that says the state schema moved", said)
		}
		if got := kept(o.query, goes, stays); len(got) != 2 {
			t.Errorf("left %q, want both runs", got)
		}
	})

	// The rows of the second batch are already chosen when the schema moves.
	t.Run("between two batches", func(t *testing.T) {
		t.Parallel()
		o := newOwnRecords(t)
		o.manyOld(1500)
		o.exec("CREATE TRIGGER _scoot.moves ON _scoot.runs AFTER DELETE AS SET NOCOUNT ON; " + writeVersion())
		result, sink, err := runIn(t, o.f, o.dir)
		o.ended(result, sink, err, engine.OutcomeSucceeded)
		said := warned(sink)
		if len(said) != 1 || !strings.Contains(said[0], moved) || !strings.Contains(said[0], "1,000 runs") {
			t.Errorf("warnings %q, want one that says the state schema moved after 1,000 runs were pruned", said)
		}
		if left := o.oldRuns(); left != 500 {
			t.Errorf("%d old runs are left, want the 500 of the second batch", left)
		}
	})
}

func TestARunCancelledWhileItPrunesReturnsInTimeAndKeepsItsOutcome(t *testing.T) {
	// Not parallel: this measures how long a cancelled run takes to return.
	for _, setting := range []string{"OFF", "ON"} {
		t.Run("READ_COMMITTED_SNAPSHOT "+setting, func(t *testing.T) {
			o := newOwnRecords(t)
			setSnapshot(t, o.OwnDatabase, setting)
			goes, _ := o.old()
			holder, id := session(t, o.OwnDatabase)
			in(t, holder, "UPDATE _scoot.pipeline_runs SET load_ms = 1 WHERE run_id = N'"+goes+"'")

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			at := make(chan time.Time, 1)
			sink := &watched{on: func(ev engine.Event) {
				if is(ev, engine.EventPipelineFinished, "a") {
					go func() {
						if waitsBehind(o.f, id) == 0 {
							t.Error("pruning never waited for the held row")
						}
						at <- time.Now()
						cancel()
					}()
				}
			}}
			result, err := local.New(engine.Options{LookupEnv: env(o.f.Env()), Sink: sink, MinLevel: engine.LevelInfo}).Run(ctx, engine.RunRequest{ProjectDir: o.dir})
			returned := time.Now()
			select {
			case cancelled := <-at:
				if took := returned.Sub(cancelled); took > stopBound {
					t.Errorf("Run returned %s after it was cancelled, want within %s", took, stopBound)
				}
			default:
				t.Fatalf("the run was never cancelled: %s, %v", reasons(result), err)
			}
			// It was over and recorded before it was cancelled.
			o.ended(result, &sink.events, err, engine.OutcomeSucceeded)
			if said := warned(&sink.events); len(said) != 0 {
				t.Errorf("warnings %q, want none: nothing failed", said)
			}
			in(t, holder, "COMMIT")
			if got := kept(o.query, goes); len(got) != 1 {
				t.Error("the held row was deleted")
			}
		})
	}
}

func TestACancelledRunAndOneThatStoppedEarlyDoNotPrune(t *testing.T) {
	t.Parallel()
	t.Run("cancelled", func(t *testing.T) {
		t.Parallel()
		o := newOwnRecords(t)
		goes, _ := o.old()
		c := runCancelling(t, env(o.f.Env()), engine.RunRequest{ProjectDir: o.dir}, func(ev engine.Event, cancel func()) {
			if is(ev, engine.EventPipelineStarted, "a") {
				cancel()
			}
		})
		o.ended(c.result, c.sink, c.err, engine.OutcomeInterrupted)
		if got := kept(o.query, goes); len(got) != 1 {
			t.Error("the cancelled run pruned")
		}
		for _, ev := range c.sink.list {
			if strings.Contains(ev.Message, "prun") {
				t.Errorf("the cancelled run says of pruning: %s", ev.Message)
			}
		}
	})
	t.Run("stopped early", func(t *testing.T) {
		t.Parallel()
		o := newOwnRecords(t)
		goes, _ := o.old()
		o.exec("CREATE TRIGGER _scoot.refuses ON _scoot.pipeline_runs AFTER INSERT AS THROW 50001, N'made to fail', 1")
		_, _, err := runIn(t, o.f, o.dir)
		_ = engineError(t, err, engine.CodeStateUnwritable)
		if got := kept(o.query, goes); len(got) != 1 {
			t.Error("the run that stopped early pruned")
		}
	})
}

// A large backlog goes in transactions of at most 1,000 rows, of both tables
// together.
func TestPruningDeletesInSmallTransactions(t *testing.T) {
	t.Parallel()
	o := newOwnRecords(t)
	o.manyOld(700)
	o.exec(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome)
SELECT r.run_id, p.name, N'db.s.t', N'full', r.started_at, N'succeeded' FROM _scoot.runs AS r CROSS JOIN (VALUES (N'x'), (N'y'), (N'z')) AS p (name)`)
	o.exec("CREATE TABLE dbo.deletions (transaction_id bigint NOT NULL, n int NOT NULL)")
	for _, table := range []string{"runs", "pipeline_runs"} {
		o.exec("CREATE TRIGGER _scoot.counts_" + table + " ON _scoot." + table + " AFTER DELETE AS INSERT INTO dbo.deletions SELECT CURRENT_TRANSACTION_ID(), COUNT(*) FROM deleted")
	}
	// With these there are more rows than are found at a time.
	o.manyOld(20_000)
	pruning(t, o.f, o.dir)
	if left := o.oldRuns(); left != 1 {
		t.Errorf("%d old runs are left, want the latest of x, y and z", left)
	}
	row := o.query("SELECT SUM(t.n) AS rows, MAX(t.n) AS most, COUNT(*) AS transactions FROM (SELECT SUM(n) AS n FROM dbo.deletions GROUP BY transaction_id) AS t")[0]
	if rows, most, transactions := mssql.Int(row[0]), mssql.Int(row[1]), mssql.Int(row[2]); rows != 699*4+20_000 || most > 1000 || transactions > 25 {
		t.Errorf("%d rows in %d transactions of at most %d, want %d rows in some 23 of at most 1,000", rows, transactions, most, 699*4+20_000)
	}
}

// The limit is scoot's own, by scoot's clock, so nothing here is timed by the
// server: a server's clock and its waits need not agree with the machine's
// that scoot runs on (issue #470). The first transaction goes through and
// every later one waits behind a lock this test holds, so that when the limit
// comes exactly one has been deleted, however long the server takes.
func TestPruningStopsAtItsTimeLimitAndLeavesTheRestToTheNextRun(t *testing.T) {
	t.Parallel()
	const limit = 7 * time.Second
	o := newOwnRecords(t)
	o.manyOld(2500)
	o.exec("CREATE TABLE dbo.gate (held int NOT NULL)")
	o.exec("INSERT INTO dbo.gate VALUES (0)")
	o.exec("CREATE TABLE dbo.passed (rows int NOT NULL)")
	o.exec(`CREATE TRIGGER _scoot.gated ON _scoot.runs AFTER DELETE AS
BEGIN
	SET NOCOUNT ON
	DECLARE @rows int = (SELECT COUNT(*) FROM deleted)
	IF @rows = 0 RETURN
	-- Pruning gives up on a lock after five seconds, by the server's clock.
	SET LOCK_TIMEOUT -1
	IF EXISTS (SELECT * FROM dbo.passed)
		SELECT @rows = COUNT(*) FROM dbo.gate WITH (READCOMMITTEDLOCK)
	INSERT INTO dbo.passed VALUES (@rows)
END`)
	holder, _ := session(t, o.OwnDatabase)
	in(t, holder, "UPDATE dbo.gate SET held = 1")
	// A pruning that went on past its limit would wait for ever: the gate
	// opens long after the limit, and what it then deletes fails the test.
	late := time.AfterFunc(limit+20*time.Second, holder.Rollback)
	defer late.Stop()

	sink := &events{}
	began := time.Now()
	result, err := local.NewPruneFor(engine.Options{LookupEnv: env(o.f.Env()), Sink: sink, MinLevel: engine.LevelInfo}, limit).Run(context.Background(), engine.RunRequest{ProjectDir: o.dir})
	took := time.Since(began)
	o.ended(result, sink, err, engine.OutcomeSucceeded)
	if said := warned(sink); len(said) != 0 {
		t.Errorf("warnings %q, want none: nothing failed", said)
	}
	if left := o.oldRuns(); left != 1500 {
		t.Errorf("%d old runs are left, want the 1,500 it had no time for", left)
	}
	if said := sink.list[len(sink.list)-2].Message; !strings.Contains(said, "1,000 runs") || !strings.Contains(said, "stopped after 7 seconds") || !strings.Contains(said, "the next run") {
		t.Errorf("the line before the closing one: %q", said)
	}
	// Both by scoot's clock.
	if took < limit {
		t.Errorf("the run returned after %s, before its limit of %s for pruning", took, limit)
	}
	if recorded := time.Duration(result.DurationMS) * time.Millisecond; recorded > took-limit+time.Second {
		t.Errorf("the run is said to have taken %s of %s: that counts the pruning", recorded, took)
	}

	late.Stop()
	holder.Rollback()
	o.exec("DROP TRIGGER _scoot.gated")
	pruning(t, o.f, o.dir)
	if left := o.oldRuns(); left != 0 {
		t.Errorf("%d old runs are left after the next run", left)
	}
}

// Two runs that end together do not prune side by side: the one that comes
// second leaves it to the first, or to the next run, and says so: a project
// whose runs always come second would otherwise go unpruned with no sign.
func TestARunLeavesPruningToAnotherThatIsAtIt(t *testing.T) {
	t.Parallel()
	o := newOwnRecords(t)
	goes, _ := o.old()
	other, _ := session(t, o.OwnDatabase)
	if granted, err := other.Lock(context.Background(), state.PruneLock, 0); err != nil || !granted {
		t.Fatalf("take the lock: %t, %v", granted, err)
	}
	result, sink, err := runIn(t, o.f, o.dir)
	o.ended(result, sink, err, engine.OutcomeSucceeded)
	if got := kept(o.query, goes); len(got) != 1 {
		t.Error("the run pruned beside another")
	}
	if last := sink.list[len(sink.list)-2]; last.Event != engine.EventLog || last.Level != engine.LevelInfo ||
		!strings.Contains(last.Message, "did not prune") || !strings.Contains(last.Message, "another run") || !strings.Contains(last.Message, "a later run") {
		t.Errorf("the line before the closing one: %+v, want an info line that says the pruning is left to a later run", last)
	}
	other.Rollback()
	pruning(t, o.f, o.dir)
	if got := kept(o.query, goes); len(got) != 0 {
		t.Error("the next run did not prune")
	}
}

// A period longer than SQL Server's calendar keeps everything.
func TestARetentionPeriodOfAnyLengthIsAPeriod(t *testing.T) {
	t.Parallel()
	o := newOwnRecords(t)
	goes, _ := o.old()
	path := filepath.Join(o.dir, "scoot_project.yaml")
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(text), "retention_days: 30", "retention_days: 9000000000", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	pruning(t, o.f, o.dir)
	if got := kept(o.query, goes); len(got) != 1 {
		t.Error("a run of 90 days ago was pruned")
	}
}
