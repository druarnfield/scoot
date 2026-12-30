package local_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// stopBound is how long a cancelled run may take to return: "about 5
// seconds".
const stopBound = 5 * time.Second

// cancelled is a run a test cancels: the result, and how long Run took to
// return once its context was cancelled.
type cancelled struct {
	result engine.RunResult
	sink   *events
	err    error
	took   time.Duration
	// after is each event that came after the cancellation, with how long
	// after.
	after []string
}

// inTime fails the test when the run took longer than the bound to return,
// saying when each event after the cancellation came.
func (c cancelled) inTime(t *testing.T) {
	t.Helper()
	if c.took > stopBound {
		t.Errorf("Run returned %s after it was cancelled, want within %s; after the cancellation:\n%s", c.took, stopBound, strings.Join(c.after, "\n"))
	}
}

// runCancelling runs a request, handing every event and the function that
// cancels the run to on. A stage that is running reports its progress every
// few milliseconds, so a test can cancel in the middle of one.
func runCancelling(t *testing.T, vars func(string) (string, bool), req engine.RunRequest, on func(ev engine.Event, cancel func())) cancelled {
	t.Helper()
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Minute)
	defer stop()
	ctx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	var (
		once sync.Once
		at   time.Time
	)
	cancel := func() {
		once.Do(func() {
			at = time.Now()
			cancelRun()
		})
	}
	var after []string
	sink := &watched{on: func(ev engine.Event) {
		if !at.IsZero() {
			after = append(after, fmt.Sprintf("  +%s %s %s", time.Since(at).Round(time.Millisecond), ev.Event, ev.Message))
		}
		on(ev, cancel)
	}}
	var eng engine.Engine = local.NewProgress(engine.Options{LookupEnv: vars, Sink: sink, MinLevel: engine.LevelInfo}, 10*time.Millisecond)
	result, err := eng.Run(ctx, req)
	if at.IsZero() {
		// What the run said on the way may be why it never got there.
		var said []string
		for _, ev := range sink.list {
			if ev.Level == engine.LevelWarn || ev.Level == engine.LevelError {
				said = append(said, "  "+ev.Message)
			}
		}
		t.Fatalf("the run was never cancelled: %s, %v; it said:\n%s", reasons(result), err, strings.Join(said, "\n"))
	}
	took := time.Since(at)
	return cancelled{result, &sink.events, err, took, append(after, fmt.Sprintf("  +%s Run returned", took.Round(time.Millisecond)))}
}

// during reports whether an event is the progress of a pipeline's stage.
func during(ev engine.Event, stage engine.Stage, pipeline string) bool {
	return is(ev, engine.EventStageProgress, pipeline) && ev.Stage != nil && *ev.Stage == stage
}

// manyRows makes a source of n rows, a multiple of 1,000: enough for a
// stage to be caught running.
func manyRows(f *testdb.Fixture, name string, n int) {
	f.Exec("CREATE TABLE " + f.Table(name+"_k") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table(name+"_k") + " SELECT TOP 1000 ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) FROM sys.all_columns")
	f.Exec(fmt.Sprintf("CREATE VIEW %s AS SELECT a.id * 1000 + b.id AS id, REPLICATE(N'x', 40) AS filler FROM %s a CROSS JOIN %s b WHERE a.id <= %d",
		f.Table(name), f.Table(name+"_k"), f.Table(name+"_k"), n/1000))
}

// stateOutcome is the outcome a row of the state schema holds, and whether
// it has a finished_at; the outcome is "" when there is no such row.
func stateOutcome(t *testing.T, f *testdb.Fixture, table, where string) (string, bool) {
	t.Helper()
	rows := f.Query("SELECT outcome, finished_at FROM _scoot." + table + " WHERE " + where)
	if len(rows) == 0 {
		return "", false
	}
	return mssql.String(rows[0][0]), !mssql.Null(rows[0][1])
}

func TestCancellingARunDuringALoadStopsItCleanlyAndRecordsItInterrupted(t *testing.T) {
	// Not parallel: this measures how long a cancelled run takes to return.
	f := testdb.New(t)
	source(f, "small")
	manyRows(f, "big", 400_000)
	dir := projectOf(t, f, map[string]string{
		"a": appendPipeline(f, "small", "a"),
		"b": appendPipeline(f, "big", "b"),
		"c": appendPipeline(f, "small", "c"),
	})

	run := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
		if during(ev, engine.StageLoad, "b") {
			cancel()
		}
	})

	// A cancelled run is a result, not an error.
	if run.err != nil {
		t.Fatalf("a cancelled run returned an error: %v", run.err)
	}
	run.inTime(t)
	result := run.result
	if got, want := outcomes(result), "a:succeeded b:interrupted c:null"; got != want {
		t.Errorf("pipelines:\n got %s\nwant %s", got, want)
	}
	if result.Outcome != engine.OutcomeInterrupted || result.Counts != (engine.RunCounts{Succeeded: 1, Interrupted: 1, NotStarted: 1}) {
		t.Errorf("outcome %s, counts %+v; want interrupted with 1 succeeded, 1 interrupted, 1 not started", result.Outcome, result.Counts)
	}
	if b := result.Pipelines[1]; b.Error != nil || b.ExtractMS == nil || b.LoadMS != nil || b.RowsInserted != nil {
		t.Errorf("the interrupted pipeline: %+v; want no error, and only the stages that finished", b)
	}

	// Nothing is half done: no target, no load table, no managed target.
	if exists(t, f, "b") || exists(t, f, "scoot_load_b") || exists(t, f, "c") {
		t.Error("the interrupted run left a target or a load table behind")
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.targets WHERE project = N'"+f.Project+"'")); n != 1 {
		t.Errorf("%d targets rows, want only a's", n)
	}

	// The pipeline run and the run are recorded, and nothing of c.
	run_ := "run_id = N'" + result.RunID + "'"
	if outcome, finished := stateOutcome(t, f, "pipeline_runs", run_+" AND pipeline = N'b'"); outcome != "interrupted" || !finished {
		t.Errorf("b is recorded as %q (finished_at set: %t), want interrupted", outcome, finished)
	}
	if outcome, finished := stateOutcome(t, f, "runs", run_); outcome != "interrupted" || !finished {
		t.Errorf("the run is recorded as %q (finished_at set: %t), want interrupted", outcome, finished)
	}
	if outcome, _ := stateOutcome(t, f, "pipeline_runs", run_+" AND pipeline = N'c'"); outcome != "" {
		t.Errorf("c was never started and has a row: %s", outcome)
	}

	// No further pipeline is started, and the closing line says interrupted.
	for _, ev := range run.sink.list {
		if is(ev, engine.EventPipelineStarted, "c") {
			t.Error("c was started after the run was cancelled")
		}
	}
	last := run.sink.list[len(run.sink.list)-1]
	if last.Event != engine.EventRunFinished || last.Outcome == nil || *last.Outcome != engine.OutcomeInterrupted ||
		!strings.Contains(last.Message, " interrupted in ") || !strings.HasSuffix(last.Message, ": 1 succeeded, 1 interrupted, 1 not started") {
		t.Errorf("closing line: %+v", last)
	}
	for _, ev := range run.sink.list {
		if is(ev, engine.EventPipelineFinished, "b") && (ev.Outcome == nil || *ev.Outcome != engine.OutcomeInterrupted || ev.Level != engine.LevelWarn) {
			t.Errorf("b's pipeline_finished: %+v", ev)
		}
	}

	// No lock is left: the same pipelines run straight away.
	again, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := outcomes(again), "a:succeeded b:succeeded c:succeeded"; got != want {
		t.Errorf("the next run:\n got %s\nwant %s", got, want)
	}
}

func TestACancelledRunStopsInTimeEvenWhenItsLoadTableCannotBeDropped(t *testing.T) {
	// Not parallel: this measures how long a cancelled run takes to return.
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	ctx := context.Background()

	// Once the load table is filled another session locks it, and the run
	// is cancelled: the drop can only wait.
	var holder *testdb.Session
	run := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
		if ev.Event != engine.EventStageFinished || !is(ev, engine.EventStageFinished, "dst") || *ev.Stage != engine.StageLoad {
			return
		}
		var err error
		if holder, err = f.Begin(ctx); err != nil {
			t.Error(err)
			return
		}
		if _, err := holder.Query(ctx, "SELECT COUNT(*) FROM "+f.Table("scoot_load_dst")+" WITH (TABLOCKX, HOLDLOCK)"); err != nil {
			t.Error(err)
		}
		cancel()
	})
	if holder == nil {
		t.Fatal("the load never finished")
	}
	defer holder.Rollback()

	if run.err != nil {
		t.Fatalf("a cancelled run returned an error: %v", run.err)
	}
	run.inTime(t)
	if got := outcomes(run.result); got != "dst:interrupted" || run.result.Outcome != engine.OutcomeInterrupted {
		t.Errorf("the run is %s with %s", run.result.Outcome, got)
	}
	if exists(t, f, "dst") {
		t.Error("the target was created")
	}
	// One load table is left, and the log says so.
	if !exists(t, f, "scoot_load_dst") {
		t.Error("the load table is gone, though another session held it")
	}
	var warned bool
	for _, ev := range run.sink.list {
		if is(ev, engine.EventLog, "dst") && ev.Level == engine.LevelWarn && strings.Contains(ev.Message, "scoot_load_dst") {
			warned = true
		}
	}
	if !warned {
		t.Error("no warning says the load table was left behind")
	}
	where := "run_id = N'" + run.result.RunID + "'"
	if outcome, _ := stateOutcome(t, f, "pipeline_runs", where); outcome != "interrupted" {
		t.Errorf("the pipeline run is recorded as %q", outcome)
	}
	if outcome, _ := stateOutcome(t, f, "runs", where); outcome != "interrupted" {
		t.Errorf("the run is recorded as %q", outcome)
	}

	// The next run of the pipeline removes the leftover.
	holder.Rollback()
	again, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(again); got != "dst:succeeded" {
		t.Errorf("the next run: %s", got)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the next run left the load table")
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 1 {
		t.Errorf("the target holds %d rows, want 1", n)
	}
}

// someRunID is a run id no run has.
func someRunID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// stateSchema makes the state schema in the binary's database when no run
// has yet: a test that writes state rows itself may be the first to need it.
func stateSchema(t *testing.T, f *testdb.Fixture) {
	t.Helper()
	ctx := context.Background()
	// Migrate is scoot's own code, and takes a transaction of scoot's own.
	tx, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := state.Migrate(ctx, tx, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// recordedRun writes the rows an earlier run left: the run with its outcome
// and one pipeline run per given outcome, named p0, p1 and so on.
func recordedRun(t *testing.T, f *testdb.Fixture, project, environment, outcome string, pipelineOutcomes ...string) string {
	t.Helper()
	stateSchema(t, f)
	id := someRunID(t)
	f.Exec(fmt.Sprintf(`INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, outcome)
VALUES (N'%s', N'%s', N'%s', N'dev', N'[]', N'[]', 0, N'test', DATEADD(day, -3, SYSUTCDATETIME()), N'%s')`, id, project, environment, outcome))
	for i, po := range pipelineOutcomes {
		f.Exec(fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome)
VALUES (N'%s', N'p%d', N'db.s.t%d', N'full', DATEADD(day, -3, SYSUTCDATETIME()), N'%s')`, id, i, i, po))
	}
	return id
}

// rowsOf is a recorded run as "run-outcome: p0-outcome p1-outcome", with a
// star after each outcome that has a finished_at.
func rowsOf(t *testing.T, f *testdb.Fixture, runID string) string {
	t.Helper()
	mark := func(row []any) string {
		s := mssql.String(row[0])
		if !mssql.Null(row[1]) {
			s += "*"
		}
		return s
	}
	run := f.Query("SELECT outcome, finished_at FROM _scoot.runs WHERE run_id = N'" + runID + "'")
	if len(run) != 1 {
		t.Fatalf("%d runs rows for %s", len(run), runID)
	}
	var pipelines []string
	for _, row := range f.Query("SELECT outcome, finished_at FROM _scoot.pipeline_runs WHERE run_id = N'" + runID + "' ORDER BY pipeline") {
		pipelines = append(pipelines, mark(row))
	}
	return mark(run[0]) + ": " + strings.Join(pipelines, " ")
}

func TestARunMarksTheRowsOfDeadRunsInterruptedBeforeItStarts(t *testing.T) {
	// Not parallel: marking dead runs passes over a row that another session
	// holds locked and leaves it to the next run, and the clean-up of every other
	// test, a DELETE by project in the same state schema, locks each row it
	// reads.
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	ctx := context.Background()
	other := f.Project + "_other"
	t.Cleanup(func() {
		f.Exec("DELETE FROM _scoot.pipeline_runs WHERE run_id IN (SELECT run_id FROM _scoot.runs WHERE project = N'" + other + "')")
		f.Exec("DELETE FROM _scoot.runs WHERE project = N'" + other + "'")
	})

	// A run that died: nothing holds its lock. It started three days ago,
	// which decides nothing.
	dead := recordedRun(t, f, f.Project, "test", "running", "succeeded", "running")
	// A run that recorded itself interrupted but had no time for its
	// pipeline run.
	half := recordedRun(t, f, f.Project, "test", "interrupted", "running")
	// A run as old that is alive: its process holds its lock.
	alive := recordedRun(t, f, f.Project, "test", "running", "running")
	holder, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if granted, err := holder.Lock(ctx, state.RunLock(alive), 0); err != nil || !granted {
		t.Fatalf("take the live run's lock: %t, %v", granted, err)
	}
	// Dead runs of another environment and of another project are not this
	// run's to judge.
	elsewhere := recordedRun(t, f, f.Project, "prod", "running", "running")
	theirs := recordedRun(t, f, other, "test", "running", "running")

	result, sink, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(result); got != "dst:succeeded" {
		t.Errorf("the run: %s", got)
	}
	for id, want := range map[string]string{
		dead:      "interrupted*: succeeded interrupted*",
		half:      "interrupted: interrupted*",
		alive:     "running: running",
		elsewhere: "running: running",
		theirs:    "running: running",
	} {
		if got := rowsOf(t, f, id); got != want {
			t.Errorf("run %s:\n got %s\nwant %s", id, got, want)
		}
	}
	// The log says what was marked.
	var said bool
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog && ev.Level == engine.LevelWarn && strings.Contains(ev.Message, "1 earlier run and 2 pipeline runs") {
			said = true
		}
	}
	if !said {
		t.Errorf("no warning says what was marked interrupted: %v", sink.kinds())
	}

	// Once the live run's process is gone its rows are marked too.
	holder.Rollback()
	if _, _, err := runIn(t, f, dir); err != nil {
		t.Fatal(err)
	}
	if got, want := rowsOf(t, f, alive), "interrupted*: interrupted*"; got != want {
		t.Errorf("the run whose process has gone:\n got %s\nwant %s", got, want)
	}
}

func TestARunWhoseRunLockConnectionIsGoneStopsBeforeItsNextPipeline(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	srv, dir := threePipelines(t, f)

	// After the first pipeline the server kills the connection that holds
	// the run lock: to every other run this one now looks dead.
	killed := 0
	result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if !is(ev, engine.EventPipelineFinished, "a") {
			return
		}
		killed += killSessions(f, `session_id IN (SELECT request_session_id FROM sys.dm_tran_locks
WHERE resource_type = 'APPLICATION' AND resource_database_id = DB_ID(N'`+srv.Database()+`'))`)
	})
	if killed != 1 {
		t.Fatalf("%d connections held an application lock and were killed, want the run lock's one", killed)
	}
	engErr := engineError(t, err, engine.CodeStateUnwritable)
	if !strings.Contains(engErr.Message, "run lock") {
		t.Errorf("the message does not name the run lock: %s", engErr.Message)
	}
	if got, want := outcomes(result), "a:succeeded b:null c:null"; got != want {
		t.Errorf("pipelines:\n got %s\nwant %s", got, want)
	}
	if !mssql.Null(value(t, srv, "SELECT OBJECT_ID(N'dbo.b')")) {
		t.Error("a pipeline ran after the run lock was lost")
	}
	if n := mssql.Int(value(t, srv, "SELECT COUNT(*) FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'")); n != 1 {
		t.Errorf("%d pipeline_runs rows, want only a's", n)
	}
}

func TestCancellingARunWhoseSourceIsSilentStillStopsInTime(t *testing.T) {
	// Not parallel: this measures how long a cancelled run takes to return.
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	ctx := context.Background()

	// Another session holds the source table, so the extract's SELECT waits
	// and SQL Server sends nothing: the extension cannot be interrupted.
	holder, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := holder.Query(ctx, "SELECT COUNT(*) FROM "+f.Table("src")+" WITH (TABLOCKX, HOLDLOCK)"); err != nil {
		t.Fatal(err)
	}
	run := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
		if during(ev, engine.StageExtract, "dst") {
			cancel()
		}
	})
	if run.err != nil {
		t.Fatalf("a cancelled run returned an error: %v", run.err)
	}
	run.inTime(t)
	if got := outcomes(run.result); got != "dst:interrupted" || run.result.Outcome != engine.OutcomeInterrupted {
		t.Errorf("the run is %s with %s", run.result.Outcome, got)
	}
	where := "run_id = N'" + run.result.RunID + "'"
	if outcome, _ := stateOutcome(t, f, "pipeline_runs", where); outcome != "interrupted" {
		t.Errorf("the pipeline run is recorded as %q", outcome)
	}
	if outcome, _ := stateOutcome(t, f, "runs", where); outcome != "interrupted" {
		t.Errorf("the run is recorded as %q", outcome)
	}

	// The engine still works once the source answers.
	holder.Rollback()
	again, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(again); got != "dst:succeeded" {
		t.Errorf("the next run: %s", got)
	}
}

func TestARunCancelledBeforeItStartsAPipelineIsInterruptedWithNothingStarted(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{"a": appendPipeline(f, "src", "a"), "b": appendPipeline(f, "src", "b")})

	// The first statement scoot sends, long before any pipeline, is where
	// the run is cancelled.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sink := &watched{on: func(ev engine.Event) {
		if ev.Level == engine.LevelDebug {
			cancel()
		}
	}}
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env()), Sink: sink, MinLevel: engine.LevelDebug})
	result, err := eng.Run(ctx, engine.RunRequest{ProjectDir: dir})
	if err != nil {
		t.Fatalf("a cancelled run returned an error: %v", err)
	}
	if got := outcomes(result); got != "a:null b:null" {
		t.Errorf("pipelines: %s", got)
	}
	if result.RunID == "" || result.Outcome != engine.OutcomeInterrupted || result.Counts != (engine.RunCounts{NotStarted: 2}) {
		t.Errorf("run %q: outcome %s, counts %+v; want interrupted with 2 not started", result.RunID, result.Outcome, result.Counts)
	}
	last := sink.list[len(sink.list)-1]
	if last.Event != engine.EventRunFinished || !strings.HasSuffix(last.Message, ": 0 succeeded, 2 not started") {
		t.Errorf("closing line: %+v", last)
	}
	if exists(t, f, "a") {
		t.Error("a pipeline ran")
	}
}

// A cancelled full refresh, and a cancelled append caught in its apply,
// leave the target as it was: the same table and the same rows, and both
// pipeline runs recorded interrupted. The load table goes at once, unless
// the apply's statement, left running, still holds it: then the next run drops
// it.
func TestACancelledFullRefreshOrApplyLeavesTheTargetAsItWas(t *testing.T) {
	// Not parallel: this measures how long a cancelled run takes to return.
	f := testdb.New(t)
	manyRows(f, "big", 400_000)
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "big", "dst")})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)
	before := objectID(t, f, "dst")

	check := func(t *testing.T, run cancelled, loadGone bool) {
		t.Helper()
		if run.err != nil {
			t.Fatalf("a cancelled run returned an error: %v", run.err)
		}
		run.inTime(t)
		if got := outcomes(run.result); got != "dst:interrupted" || run.result.Outcome != engine.OutcomeInterrupted {
			t.Errorf("outcome %s, pipelines %s; want interrupted", run.result.Outcome, reasons(run.result))
		}
		if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 400_000 {
			t.Errorf("the target holds %d rows, want the 400000 it held", n)
		}
		if now := objectID(t, f, "dst"); now != before {
			t.Errorf("the target was replaced: object id %d, was %d", now, before)
		}
		if loadGone && exists(t, f, "scoot_load_dst") {
			t.Error("the load table is still there")
		}
		where := "run_id = N'" + run.result.RunID + "'"
		if outcome, finished := stateOutcome(t, f, "pipeline_runs", where); outcome != "interrupted" || !finished {
			t.Errorf("the pipeline run is recorded as %q (finished_at set: %t), want interrupted", outcome, finished)
		}
		if outcome, finished := stateOutcome(t, f, "runs", where); outcome != "interrupted" || !finished {
			t.Errorf("the run is recorded as %q (finished_at set: %t), want interrupted", outcome, finished)
		}
	}

	t.Run("a full refresh during its load", func(t *testing.T) {
		check(t, runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, FullRefresh: true}, func(ev engine.Event, cancel func()) {
			if during(ev, engine.StageLoad, "dst") {
				cancel()
			}
		}), true)
	})
	t.Run("a run cancelled as its check begins", func(t *testing.T) {
		run := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
			if is(ev, engine.EventStageFinished, "dst") && *ev.Stage == engine.StageExtract {
				cancel()
			}
		})
		check(t, run, true)
		if p := run.result.Pipelines[0]; p.ExtractMS == nil || p.CheckMS != nil || p.LoadMS != nil {
			t.Errorf("the interrupted pipeline: %+v; want it stopped at the check", p)
		}
	})
	t.Run("an append during its apply", func(t *testing.T) {
		check(t, runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
			if during(ev, engine.StageApply, "dst") {
				cancel()
			}
		}), false)
		// The next run gets the target's lock once the statement left running
		// has rolled back, and drops any leftover load table.
		deadline := time.Now().Add(time.Minute)
		for {
			next, _, err := runIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			p := next.Pipelines[0]
			if p.Error != nil && p.Error.Code == engine.FailTargetLockHeld && time.Now().Before(deadline) {
				time.Sleep(500 * time.Millisecond)
				continue
			}
			succeeded(t, next, err)
			break
		}
		if exists(t, f, "scoot_load_dst") {
			t.Error("the load table is still there after the next run")
		}
	})
}
