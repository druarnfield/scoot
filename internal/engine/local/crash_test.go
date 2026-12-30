//go:build scoot_stagepoints

package local_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The crash-safety tests (step 1 spec, section 11, "What a dead run leaves").
// A pipeline `p` has run once; its source then changes, and its second run
// dies at a stage point. Each test checks what the dead run left, then runs
// the same command again under the same run key and checks what that run
// marks interrupted and that the target ends correct, no row loaded twice.
//
// They need a build with the tag scoot_stagepoints: `make test-crash`.

// crashKey is the run key the dying run and its retry share.
const crashKey = "scheduled__2026-12-18T02:00:00+00:00"

// What the target holds, as held prints it. The first run loads rows 1 and 2;
// the source then holds rows 3 and 4, in the groups b and c. The group is the
// key of a merge too, so that row 3 takes the place of row 2.
const untouched = "1a 2b"

// The merge run with a sweep (swept) is a row of the matrix of its own,
// beside the strategies. Its source also holds a row below the watermark that
// the target lacks, which only the sweep finds and a range reads. A sweep has
// no stage point of its own: its key table is there from the first one on.

// The merge has the id as its watermark: 2 after the first run, and 4 once
// the second has succeeded. No other strategy has one.
func checkWatermark(t *testing.T, f *testdb.Fixture, strategy string, changed bool) {
	t.Helper()
	want := "no record"
	if strategy == "merge" || strategy == swept {
		want = "2"
		if changed {
			want = "4"
		}
	}
	if got := watermarkOf(t, f, "dst"); got != want {
		t.Errorf("the watermark recorded is %s, want %s", got, want)
	}
}

// changed is what the second run leaves when it succeeds, once.
var changed = map[string]string{
	"full":          "3b 4c",
	"append":        "1a 2b 3b 4c",
	"group_replace": "1a 3b 4c",
	"merge":         "1a 3b 4c",
	swept:           "0d 1a 3b 4c",
}

// crashProject makes the pipeline `p` of a strategy, runs it once, and
// changes its source.
func crashProject(t *testing.T, strategy string) (*testdb.Fixture, string) {
	t.Helper()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, grp nvarchar(8) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a'), (2, N'b')")
	declared := strategy
	if strategy == swept {
		declared = "merge"
	}
	text := fmt.Sprintf("source: src\ntable: %s\ntarget: %s\nstrategy: %s\n", f.Table("src"), f.Table("dst"), declared) + strategyKeys[declared]
	dir := projectOf(t, f, map[string]string{"p": text})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("DELETE FROM " + f.Table("src"))
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'b'), (4, N'c')")
	if strategy == swept {
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (0, N'd')")
	}
	return f, dir
}

// crashTarget is every row of the target, in order: a row loaded twice
// shows twice.
func crashTarget(f *testdb.Fixture) string {
	rows := f.Query("SELECT CAST(id AS nvarchar(10)) + grp AS r FROM " + f.Table("dst") + " ORDER BY id")
	var out []string
	for _, r := range rows {
		out = append(out, mssql.String(r[0]))
	}
	return strings.Join(out, " ")
}

// left is what a run that died should leave, and what the next run should
// then do.
type left struct {
	// changed says the target holds the second run's change.
	changed bool
	// pipelineRun and run are the recorded outcomes.
	pipelineRun, run string
	// loadTable says a load table is left. A retry that loads drops it, and
	// one the run key skips leaves it to the next run that loads.
	loadTable bool
	// keyTable says the key table of a sweep is left, which goes as a load
	// table does.
	keyTable bool
	// marked is what the next run says it marked interrupted; empty when it
	// should mark nothing.
	marked string
	// free says that neither row is held by the dead run's own control
	// transaction once its run lock is free, so that the next run must mark
	// at least one of them.
	free bool
	// retry is the pipeline's outcome in the next run under the same key.
	retry engine.Outcome
}

// rolledBack is a run that failed or was stopped before its commit and said
// so itself.
func rolledBack(outcome string) left {
	return left{pipelineRun: outcome, run: outcome, retry: engine.OutcomeSucceeded}
}

// committed is a run whose commit landed.
func committed(run string) left {
	return left{changed: true, pipelineRun: "succeeded", run: run, retry: engine.OutcomeSkipped}
}

// killedAt is what a run leaves whose process is killed at a stage point.
func killedAt(strategy string, point engine.StagePoint) left {
	want := left{pipelineRun: "running", run: "running", marked: "1 earlier run and 1 pipeline run", retry: engine.OutcomeSucceeded}
	switch point {
	case engine.StagePointAfterStaging:
		want.free = true
	case engine.StagePointAfterLoad:
		want.loadTable, want.free = true, true
	case engine.StagePointBeforeCommit:
		// The server may still be rolling back the control transaction, which
		// holds the row of the pipeline run
		// (TestCrashWhatTheDeadRunsOwnControlTransactionKeepsFromBeingMarked).
		want.loadTable = true
	case engine.StagePointAfterCommit:
		want = committed("running")
		want.marked = "1 earlier run and 0 pipeline runs"
		// The swap of full drops its emptied load table after the
		// commit; the others drop theirs in it.
		want.loadTable = strategy == "full"
	}
	// The key table of a sweep is there from the first stage point
	// on, and is dropped only once the commit is over.
	want.keyTable = strategy == swept
	return want
}

// lastRecorded is the id and the recorded outcome of the project's latest
// run, and of its pipeline run.
func lastRecorded(t *testing.T, f *testdb.Fixture) (runID, run, pipelineRun string) {
	t.Helper()
	rows := f.Query(`SELECT TOP 1 r.run_id, r.outcome AS run_outcome, pr.outcome AS pipeline_outcome FROM _scoot.runs r
LEFT JOIN _scoot.pipeline_runs pr ON pr.run_id = r.run_id
WHERE r.project = N'` + f.Project + `' ORDER BY r.run_id DESC`)
	if len(rows) != 1 {
		t.Fatalf("%d runs rows for the project", len(rows))
	}
	return mssql.String(rows[0][0]), mssql.String(rows[0][1]), mssql.String(rows[0][2])
}

// checkLeft checks what the dead run left against want, then runs again
// under the same run key and checks what it marked and the end state. again
// says that marking the dead run's rows took a second later run (settle).
func checkLeft(t *testing.T, f *testdb.Fixture, dir, strategy string, want left) (again bool) {
	t.Helper()
	return checkLeftBy(t, f, dir, strategy, want, func() (engine.RunResult, *events, error) {
		return keyed(t, f, dir, crashKey, sweeping(strategy))
	})
}

// checkLeftBy is checkLeft with the later runs made by later.
func checkLeftBy(t *testing.T, f *testdb.Fixture, dir, strategy string, want left, later func() (engine.RunResult, *events, error)) (again bool) {
	t.Helper()
	// The target.
	wantTarget := untouched
	if want.changed {
		wantTarget = changed[strategy]
	}
	if got := crashTarget(f); got != wantTarget {
		t.Errorf("the target holds %q, want %q", got, wantTarget)
	}
	checkWatermark(t, f, strategy, want.changed)
	// The state rows.
	dead, run, pipelineRun := lastRecorded(t, f)
	if run != want.run || pipelineRun != want.pipelineRun {
		t.Errorf("the run is recorded as %s and its pipeline run as %s, want %s and %s", run, pipelineRun, want.run, want.pipelineRun)
	}
	checkTablesLeft(t, f, want)

	// The next run, under the same run key: what it marks, and the retry.
	next, again, faults := settle(t, f, dead, want, later)
	for _, fault := range faults {
		t.Error(fault)
	}
	if len(next.Pipelines) != 1 || next.Pipelines[0].Outcome == nil || *next.Pipelines[0].Outcome != want.retry {
		t.Errorf("the retry: %s, want p:%s", outcomes(next), want.retry)
	}
	// The target is correct: the second run's change, exactly once.
	if got := crashTarget(f); got != changed[strategy] {
		t.Errorf("after the retry the target holds %q, want %q", got, changed[strategy])
	}
	checkWatermark(t, f, strategy, true)
	checkTablesGone(t, f, dir, want)
	return again
}

// settle makes the next run and says what is wrong with what it marked of the
// dead run, and with what is then recorded. The next run is held to want's
// very words, but for one case: marking passes over a row that another
// session holds at that moment and leaves it to the run after. So when the
// next run marked fewer rows than the dead run had running, settle makes one
// more, says so by again, and judges what the two marked between them. A next
// run that marked nothing at all of a dead run whose two rows were both free
// to mark is a fault whatever the run after it marks: one row may be held for
// a moment, and a marking that takes the run for a live one passes over both.
func settle(t *testing.T, f *testdb.Fixture, dead string, want left, later func() (engine.RunResult, *events, error)) (next engine.RunResult, again bool, faults []string) {
	t.Helper()
	fault := func(format string, args ...any) { faults = append(faults, fmt.Sprintf(format, args...)) }
	next, sink, err := later()
	if err != nil {
		t.Fatalf("the next run: %v", err)
	}
	marked := markedSaid(sink)
	running := want.running()
	first := markedCounts(t, marked)
	switch {
	case first.Runs < running.Runs || first.PipelineRuns < running.PipelineRuns:
		again = true
		_, sink, err := later()
		if err != nil {
			t.Fatalf("the run after the next: %v", err)
		}
		after := markedSaid(sink)
		t.Logf("the next run says %q, which is not all of the dead run's rows; the run after it says %q", marked, after)
		if want.free && first == (state.MarkedInterrupted{}) {
			fault("the next run marked nothing at all of the dead run, whose rows were both free to mark; want %s", want.marked)
		}
		second := markedCounts(t, after)
		if both := (state.MarkedInterrupted{Runs: first.Runs + second.Runs, PipelineRuns: first.PipelineRuns + second.PipelineRuns}); both != running {
			fault("the next run says %q and the run after it %q, want %s between them", marked, after, want.marked)
		}
	case want.marked == "" && marked != "":
		fault("the next run says: %s; want nothing marked", marked)
	case want.marked != "" && !strings.HasPrefix(marked, "marked "+want.marked+" as interrupted"):
		fault("the next run says %q, want %q", marked, want.marked)
	}
	// Whatever the dead run recorded or left running is settled now, and
	// nothing of the project is running.
	rows := f.Query("SELECT r.outcome AS run_outcome, pr.outcome AS pipeline_outcome FROM _scoot.runs r JOIN _scoot.pipeline_runs pr ON pr.run_id = r.run_id WHERE r.run_id = N'" + dead + "'")
	wantRun, wantPipelineRun := want.run, want.pipelineRun
	if wantRun == "running" {
		wantRun = "interrupted"
	}
	if wantPipelineRun == "running" {
		wantPipelineRun = "interrupted"
	}
	if len(rows) != 1 || mssql.String(rows[0][0]) != wantRun || mssql.String(rows[0][1]) != wantPipelineRun {
		fault("the dead run's rows after the later runs: %v, want %s and %s", rows, wantRun, wantPipelineRun)
	}
	if n := mssql.Int(one(t, f, `SELECT (SELECT COUNT(*) FROM _scoot.runs WHERE project = N'`+f.Project+`' AND outcome = N'running')
	+ (SELECT COUNT(*) FROM _scoot.pipeline_runs pr JOIN _scoot.runs r ON r.run_id = pr.run_id WHERE r.project = N'`+f.Project+`' AND pr.outcome = N'running')`)); n != 0 {
		fault("%d rows of the project are still running after the later runs", n)
	}
	return next, again, faults
}

// running is how many rows of each kind the dead run left running.
func (l left) running() (n state.MarkedInterrupted) {
	if l.run == "running" {
		n.Runs = 1
	}
	if l.pipelineRun == "running" {
		n.PipelineRuns = 1
	}
	return n
}

// markedCounts reads the counts out of what markedSaid gives.
func markedCounts(t *testing.T, said string) (n state.MarkedInterrupted) {
	t.Helper()
	if said == "" {
		return n
	}
	// The two words are "run" or "runs", as the count before each has it.
	var runs, pipelineRuns string
	if _, err := fmt.Sscanf(said, "marked %d earlier %s and %d pipeline %s as interrupted", &n.Runs, &runs, &n.PipelineRuns, &pipelineRuns); err != nil {
		t.Fatalf("read the counts of %q: %v", said, err)
	}
	return n
}

// markedSaid is the warning of a run that marked rows of dead runs, and
// empty when it marked none.
func markedSaid(sink *events) string {
	var said string
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog && ev.Level == engine.LevelWarn && strings.HasPrefix(ev.Message, "marked ") {
			said = ev.Message
		}
	}
	return said
}

// checkTablesLeft checks which tables the dead run left beside the target.
func checkTablesLeft(t *testing.T, f *testdb.Fixture, want left) {
	t.Helper()
	if got := exists(t, f, "scoot_load_dst"); got != want.loadTable {
		t.Errorf("a load table is left: %v, want %v", got, want.loadTable)
	}
	if got := exists(t, f, "scoot_load_dst$keys"); got != want.keyTable {
		t.Errorf("a key table is left: %v, want %v", got, want.keyTable)
	}
}

// checkTablesGone checks that the next run that loads leaves no table beside
// the target. A retry that was skipped loaded nothing, so one more run does.
func checkTablesGone(t *testing.T, f *testdb.Fixture, dir string, want left) {
	t.Helper()
	if want.loadTable && want.retry == engine.OutcomeSkipped {
		if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("scoot_load_dst"))); n != 0 {
			t.Errorf("the load table left after a commit holds %d rows, want none", n)
		}
	}
	if (want.loadTable || want.keyTable) && want.retry == engine.OutcomeSkipped {
		later, _, err := runIn(t, f, dir)
		succeeded(t, later, err)
	}
	if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
		t.Error("a load table or a key table is left after the next run that loads")
	}
}

// runAt runs the project under the crash run key with a hook at the stage
// points.
func runAt(t *testing.T, f *testdb.Fixture, dir string, reached func(context.Context, engine.StagePointReached) error, more ...func(*engine.RunRequest)) (engine.RunResult, *events, error) {
	t.Helper()
	sink := &events{}
	var eng engine.Engine = local.New(engine.Options{
		LookupEnv: env(f.Env()), Sink: sink, MinLevel: engine.LevelInfo,
		StagePoints: engine.StagePoints{Reached: reached},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	req := engine.RunRequest{ProjectDir: dir, RunKey: crashKey}
	for _, change := range more {
		change(&req)
	}
	result, err := eng.Run(ctx, req)
	return result, sink, err
}

// each runs a test for every strategy, and for the merge under a sweep, at
// every stage point, in parallel.
func each(t *testing.T, test func(t *testing.T, strategy string, point engine.StagePoint)) {
	for _, strategy := range strategyRuns {
		for _, point := range engine.StagePointList {
			t.Run(strategy+"/"+string(point), func(t *testing.T) {
				t.Parallel()
				test(t, strategy, point)
			})
		}
	}
}

// An error at a stage point fails the pipeline run where it stood: before
// the commit the target is untouched and the load table dropped; an error
// answering a commit that landed changes nothing of what was committed.
func TestCrashAnErrorAtAStagePoint(t *testing.T) {
	failsAs := map[engine.StagePoint]engine.PipelineErrorCode{
		engine.StagePointAfterStaging: engine.FailExtractFailed,
		engine.StagePointAfterLoad:    engine.FailLoadFailed,
		engine.StagePointBeforeCommit: engine.FailApplyFailed,
	}
	each(t, func(t *testing.T, strategy string, point engine.StagePoint) {
		f, dir := crashProject(t, strategy)
		reached := 0
		result, _, err := runAt(t, f, dir, func(_ context.Context, at engine.StagePointReached) error {
			if at.Point != point {
				return nil
			}
			reached++
			if at.Pipeline != "p" || at.RunID == "" || at.ControlSession == 0 {
				t.Errorf("the stage point says %+v", at)
			}
			return fmt.Errorf("injected at %s", at.Point)
		}, sweeping(strategy))
		if reached != 1 {
			t.Fatalf("the stage point was reached %d times, want once", reached)
		}
		if point == engine.StagePointAfterCommit {
			// The commit landed; its row says so, and scoot believes the row.
			p := succeeded(t, result, err)
			// The sweep's range brings the row below the watermark as well.
			inserted := map[bool]int64{false: 2, true: 3}[strategy == swept]
			if p.RowsInserted == nil || *p.RowsInserted != inserted {
				t.Errorf("the change summary: %s", summary(p))
			}
			checkLeft(t, f, dir, strategy, committed("succeeded"))
			return
		}
		p := failedPipeline(t, result, err, failsAs[point])
		if !strings.Contains(p.Error.Message, "injected at "+string(point)) {
			t.Errorf("the message does not carry the error: %s", p.Error.Message)
		}
		checkLeft(t, f, dir, strategy, rolledBack("failed"))
	})
}

// sessionKiller kills a pipeline run's control connection from the server.
// It notes the session at the first stage point, while the connection is
// surely the run's, and kills that same session later: SQL Server gives a
// session id that has ended to the next connection, and the next connection
// may be another test's.
type sessionKiller struct {
	f      *testdb.Fixture
	id     int
	logged string
}

func (k *sessionKiller) note(at engine.StagePointReached) {
	if k.id != 0 {
		return
	}
	k.id = at.ControlSession
	k.logged = mssql.String(k.f.Query(fmt.Sprintf(
		"SELECT CONVERT(nvarchar(30), login_time, 126) AS logged FROM sys.dm_exec_sessions WHERE session_id = %d", k.id))[0][0])
}

// kill reports whether the session was there to kill.
func (k *sessionKiller) kill() bool {
	rows := k.f.Query(fmt.Sprintf(`DECLARE @n int = 0;
IF EXISTS (SELECT 1 FROM sys.dm_exec_sessions WHERE session_id = %[1]d AND CONVERT(nvarchar(30), login_time, 126) = N'%[2]s')
BEGIN
	BEGIN TRY KILL %[1]d; SET @n = 1 END TRY BEGIN CATCH END CATCH
END;
SELECT @n AS killed`, k.id, k.logged))
	return mssql.Int(rows[0][0]) == 1
}

// The control connection killed from the server: the control transaction
// rolls back, so before the commit the target is untouched whatever had
// been done in it, and the pipeline run fails. A commit sent on the dead
// connection returns an error, and the row, read again, says it did not
// land. Killed after the commit, nothing that was committed changes.
func TestCrashTheControlConnectionKilledAtAStagePoint(t *testing.T) {
	each(t, func(t *testing.T, strategy string, point engine.StagePoint) {
		f, dir := crashProject(t, strategy)
		killer := &sessionKiller{f: f}
		killed := false
		result, _, err := runAt(t, f, dir, func(_ context.Context, at engine.StagePointReached) error {
			killer.note(at)
			if at.Point == point {
				killed = killer.kill()
			}
			return nil
		}, sweeping(strategy))
		if point == engine.StagePointAfterCommit {
			// The connection was released at the commit; it may already be
			// gone.
			if !killed {
				t.Log("the control connection was gone before it could be killed")
			}
			succeeded(t, result, err)
			checkLeft(t, f, dir, strategy, committed("succeeded"))
			return
		}
		if !killed {
			t.Fatal("the control connection was not killed: the test proves nothing")
		}
		p := failedPipeline(t, result, err, engine.FailApplyFailed)
		if point == engine.StagePointBeforeCommit && !strings.Contains(p.Error.Message, "did not land") {
			t.Errorf("the message does not say the commit did not land: %s", p.Error.Message)
		}
		checkLeft(t, f, dir, strategy, rolledBack("failed"))
	})
}

// When the commit returns an error and the row cannot be read again either,
// scoot does not know whether the commit landed: the pipeline run is
// reported failed with outcome_unknown and its row is left running.
func TestCrashACommitErrorWhoseRowCannotBeReadAgainIsOutcomeUnknown(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	srv, dir := ownDatabase(t, f, map[string]string{
		"p": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.dst\nstrategy: append\n",
	})
	ctx := context.Background()
	first, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil)
	succeeded(t, first, err)

	// Before the commit the server kills the control connection, and the
	// state schema loses the table the row is in.
	killer := &sessionKiller{f: f}
	result, _, err := runAt(t, f, dir, func(_ context.Context, at engine.StagePointReached) error {
		killer.note(at)
		if at.Point != engine.StagePointBeforeCommit {
			return nil
		}
		if !killer.kill() {
			t.Error("the control connection was not killed")
		}
		if _, err := srv.Exec(ctx, "EXEC sp_rename N'_scoot.pipeline_runs', N'pipeline_runs_gone'"); err != nil {
			t.Error(err)
		}
		return nil
	})
	if _, err := srv.Exec(ctx, "EXEC sp_rename N'_scoot.pipeline_runs_gone', N'pipeline_runs'"); err != nil {
		t.Fatal(err)
	}
	p := failedPipeline(t, result, err, engine.FailOutcomeUnknown)
	if !strings.Contains(p.Error.Message, "outcome unknown, check `status`") {
		t.Errorf("the message: %s", p.Error.Message)
	}

	// The row was not touched; the run itself is closed as failed.
	if got := mssql.String(value(t, srv, "SELECT outcome FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'")); got != "running" {
		t.Errorf("the pipeline run is recorded as %s, want it left running", got)
	}
	if got := mssql.String(value(t, srv, "SELECT outcome FROM _scoot.runs WHERE run_id = N'"+result.RunID+"'")); got != "failed" {
		t.Errorf("the run is recorded as %s, want failed", got)
	}
	if got := mssql.Int(value(t, srv, "SELECT COUNT(*) FROM dbo.dst")); got != 1 {
		t.Errorf("the target holds %d rows, want the first run's 1", got)
	}

	// The next run marks the row its dead run left, and loads.
	next, sink, err := keyed(t, f, dir, crashKey)
	succeeded(t, next, err)
	var marked string
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog && strings.HasPrefix(ev.Message, "marked ") {
			marked = ev.Message
		}
	}
	if !strings.HasPrefix(marked, "marked 0 earlier runs and 1 pipeline run as interrupted") {
		t.Errorf("the next run says %q", marked)
	}
	if got := mssql.String(value(t, srv, "SELECT outcome FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'")); got != "interrupted" {
		t.Errorf("after the next run the pipeline run is recorded as %s, want interrupted", got)
	}
	if got := mssql.Int(value(t, srv, "SELECT COUNT(*) FROM dbo.dst")); got != 2 {
		t.Errorf("after the next run the target holds %d rows, want 2", got)
	}
}

// sweepOption is the option of the command that makes the run a sweep, where
// the row of the matrix is the sweep's.
func sweepOption(strategy string) []string {
	if strategy == swept {
		return []string{"--sweep"}
	}
	return nil
}

// scootBinary builds the scoot command with the stage points in it.
func scootBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "scoot")
	build := exec.Command("go", "build", "-tags", "scoot_stagepoints", "-o", bin, "github.com/druarnfield/scoot/cmd/scoot")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// signalled is how a signalled scoot process ended.
type signalled struct {
	// state is how the process ended; took is how long after the signal.
	state  *os.ProcessState
	took   time.Duration
	stderr string
}

// butUnrecorded is what a run stopped by a signal leaves when it should have
// left l, given what the process wrote to stderr. A stopped run has about a
// second and a half to record that it was interrupted. On a busy server a
// row is now and then not written in that time: the process then says so of
// that row, and the row stays running for the next run to mark (issue 471).
// A row left running that the process did not say so of is still a fault.
// unrecorded names the rows it said so of, and is empty when it said none.
func (l left) butUnrecorded(stderr string) (_ left, unrecorded string) {
	const stays = "the row stays running until the next run marks it interrupted"
	var rows []string
	runs, pipelineRuns := 0, 0
	for _, line := range strings.Split(stderr, "\n") {
		if !strings.Contains(line, stays) {
			continue
		}
		switch {
		case strings.Contains(line, "could not record p as interrupted in _scoot.pipeline_runs"):
			l.pipelineRun, pipelineRuns = "running", 1
			rows = append(rows, "its pipeline run")
		case strings.Contains(line, "could not close the run's record in _scoot.runs"):
			l.run, runs = "running", 1
			rows = append(rows, "the run")
		}
	}
	if len(rows) == 0 {
		return l, ""
	}
	l.marked = fmt.Sprintf("%d earlier run%s and %d pipeline run%s", runs, plural(runs), pipelineRuns, plural(pipelineRuns))
	return l, strings.Join(rows, " and ")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// allowance counts the subtests in which a check let pass what it allows for
// now and then, and bounds them: what every subtest needs is no longer an
// exception but a fault of scoot.
type allowance struct {
	// what says, of a subtest, what was let pass.
	what  string
	limit int

	mu    sync.Mutex
	asked int
	used  []string
}

// note counts a subtest, and whether it used the allowance.
func (a *allowance) note(subtest string, used bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked++
	if used {
		a.used = append(a.used, subtest)
	}
}

// count words how often the allowance was used, and over says it was used
// more often than its limit.
func (a *allowance) count() (said string, over bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	said = fmt.Sprintf("in %d of %d subtests %s; at most %d may", len(a.used), a.asked, a.what, a.limit)
	if len(a.used) > 0 {
		slices.Sort(a.used)
		said += ": " + strings.Join(a.used, ", ")
	}
	return said, len(a.used) > a.limit
}

// report fails the test when an allowance was used too often, and logs each
// count when not. go test shows no log of a test that passed, so on GitHub
// Actions the counts are written to the summary of the job as well.
func report(t *testing.T, allowances ...*allowance) {
	t.Helper()
	var lines strings.Builder
	for _, a := range allowances {
		said, over := a.count()
		if over {
			t.Error(said)
		} else {
			t.Log(said)
		}
		fmt.Fprintf(&lines, "- %s: %s\n", t.Name(), said)
	}
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return
	}
	summary, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		_, err = summary.WriteString(lines.String())
		err = errors.Join(err, summary.Close())
	}
	if err != nil {
		t.Errorf("write the job's summary: %v", err)
	}
}

// tell prints, for a subtest that failed, what only the process knows: how it
// ended, how long after the signal, and all it wrote to stderr. A process
// that could not record its outcome in the time it had says so there, and one
// that was ended for not stopping in time says that (issue 471). Defer it.
func (r signalled) tell(t *testing.T) {
	t.Helper()
	if t.Failed() {
		t.Logf("the process ended as %s, %s after the signal, and wrote to stderr:\n%s", r.state, r.took.Round(time.Millisecond), r.stderr)
	}
}

// signalAt starts `scoot run` under the crash run key as a process of its
// own, waits until it stands at the stage point, sends it the signal and
// waits for it to end.
func signalAt(t *testing.T, bin string, f *testdb.Fixture, dir string, point engine.StagePoint, signal syscall.Signal, options ...string) signalled {
	t.Helper()
	return signalWith(t, bin, f, f.Env(), dir, point, signal, options...)
}

// signalWith is signalAt for a project that reads more variables than the
// fixture's.
func signalWith(t *testing.T, bin string, f *testdb.Fixture, variables map[string]string, dir string, point engine.StagePoint, signal syscall.Signal, options ...string) signalled {
	t.Helper()
	return signalOnce(t, bin, f, variables, dir, point, signal, nil, options...)
}

// signalOnce is signalWith, and calls standing with the run id once the
// process stands at the stage point, before it sends the signal.
func signalOnce(t *testing.T, bin string, f *testdb.Fixture, variables map[string]string, dir string, point engine.StagePoint, signal syscall.Signal, standing func(runID string), options ...string) signalled {
	t.Helper()
	reached := filepath.Join(t.TempDir(), "reached")
	cmd := exec.Command(bin, append([]string{"run", "--project-dir", dir, "--run-key", crashKey}, options...)...)
	// Only the fixture's variables and the stage point reach the process.
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SCOOT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	for name, value := range variables {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	cmd.Env = append(cmd.Env, "SCOOT_STAGE_POINT="+string(point), "SCOOT_STAGE_POINT_REACHED="+reached)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start scoot: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()

	var runID []byte
	deadline := time.Now().Add(2 * time.Minute)
	for {
		// The file holds the run id once the stage point is reached.
		if id, err := os.ReadFile(reached); err == nil && len(id) == 36 {
			runID = id
			break
		}
		select {
		case <-exited:
			t.Fatalf("the run ended before it reached %s:\n%s", point, stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			<-exited
			t.Fatalf("the run never reached %s:\n%s", point, stderr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if standing != nil {
		standing(string(runID))
	}
	if err := cmd.Process.Signal(signal); err != nil {
		t.Fatalf("signal the process: %v", err)
	}
	sent := time.Now()
	select {
	case <-exited:
	case <-time.After(time.Minute):
		_ = cmd.Process.Kill()
		<-exited
		t.Fatalf("the process did not end within a minute of the signal:\n%s", stderr.String())
	}
	took := time.Since(sent)

	// The server has noticed the process is gone once its run lock is free:
	// from then on what the dead run left is what the next run finds.
	free := "SELECT APPLOCK_TEST(N'public', N'scoot:run:" + string(runID) + "', N'Exclusive', N'Session')"
	for wait := time.Now().Add(30 * time.Second); mssql.Int(one(t, f, free)) != 1; {
		if time.Now().After(wait) {
			t.Fatalf("the run lock of the ended process is still held after 30 seconds")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return signalled{state: cmd.ProcessState, took: took, stderr: stderr.String()}
}

// A scoot process killed at a stage point records nothing, and leaves what
// "What a dead run leaves" says: the target untouched and both rows running
// until the commit, with the load table once it was filled; after the
// commit the target changed, the pipeline run succeeded and only the run's
// row running, with an empty load table under full. The next run marks the
// running rows interrupted.
//
// SIGTERM at the same points stops the run cleanly: before the commit the
// control transaction rolls back, the load table is dropped and both rows
// say interrupted; after it the pipeline run stays succeeded.
func TestCrashTheProcessSignalledAtAStagePoint(t *testing.T) {
	if _, have := testdb.MSSQL(""); !have {
		t.Skip("needs the test databases")
	}
	bin := scootBinary(t)
	// What the two groups of subtests may let pass, and how often. A stopped
	// run that did not record itself in time was seen once, and then in none
	// of 120 (issue 471). A second later run was needed twice in three whole
	// runs of the suite (issue 503), and in none of the six after them. At
	// two in three runs, more than three in one run come about once in 200.
	names := strings.NewReplacer(t.Name()+"/", "")
	unrecordedRuns := &allowance{what: "the stopped process said it could not record a row in time", limit: 2}
	secondRuns := &allowance{what: "the next run marked fewer rows than the dead run had running, and the run after it the rest", limit: 3}

	t.Run("SIGKILL", func(t *testing.T) {
		each(t, func(t *testing.T, strategy string, point engine.StagePoint) {
			f, dir := crashProject(t, strategy)
			r := signalAt(t, bin, f, dir, point, syscall.SIGKILL, sweepOption(strategy)...)
			defer r.tell(t)
			if ws, ok := r.state.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
				t.Errorf("the process ended as %s, want killed", r.state)
			}
			secondRuns.note(names.Replace(t.Name()), checkLeft(t, f, dir, strategy, killedAt(strategy, point)))
		})
	})

	t.Run("SIGTERM", func(t *testing.T) {
		each(t, func(t *testing.T, strategy string, point engine.StagePoint) {
			f, dir := crashProject(t, strategy)
			r := signalAt(t, bin, f, dir, point, syscall.SIGTERM, sweepOption(strategy)...)
			defer r.tell(t)
			t.Logf("the process ended %s after SIGTERM", r.took.Round(time.Millisecond))
			if r.state.ExitCode() != 143 {
				t.Errorf("exit %d, want 143:\n%s", r.state.ExitCode(), r.stderr)
			}
			// "Within about 5 seconds", and a moment for a busy machine.
			if r.took > 8*time.Second {
				t.Errorf("the process ended %s after SIGTERM, want within about 5 seconds", r.took)
			}
			want := rolledBack("interrupted")
			if point == engine.StagePointAfterCommit {
				want = committed("interrupted")
			}
			want, unrecorded := want.butUnrecorded(r.stderr)
			if unrecorded != "" {
				t.Logf("the process said it could not record %s in the time it had: left running for the next run to mark", unrecorded)
			}
			unrecordedRuns.note(names.Replace(t.Name()), unrecorded != "")
			again := checkLeft(t, f, dir, strategy, want)
			if want.running() != (state.MarkedInterrupted{}) {
				secondRuns.note(names.Replace(t.Name()), again)
			}
		})
	})

	report(t, unrecordedRuns, secondRuns)
}

// An allowance is over its limit from the first use past it, and its count
// names the subtests that used it.
func TestCrashAnAllowanceUsedTooOftenIsAFault(t *testing.T) {
	a := &allowance{what: "it rained", limit: 2}
	for _, c := range []struct {
		subtest string
		used    bool
		said    string
		over    bool
	}{
		{"mon", false, "in 0 of 1 subtests it rained; at most 2 may", false},
		{"wed", true, "in 1 of 2 subtests it rained; at most 2 may: wed", false},
		{"tue", true, "in 2 of 3 subtests it rained; at most 2 may: tue, wed", false},
		{"thu", true, "in 3 of 4 subtests it rained; at most 2 may: thu, tue, wed", true},
	} {
		a.note(c.subtest, c.used)
		if said, over := a.count(); said != c.said || over != c.over {
			t.Errorf("after %s: %q and over %v, want %q and %v", c.subtest, said, over, c.said, c.over)
		}
	}
}

// The check of what a dead run left allows for one thing: marking passes over
// a row that another session holds for a moment, as another test's marking or
// clean-up may in the state schema the crash tests share, and leaves it to
// the run after (issue 503). A row that is still running after that run is a
// fault all the same.
func TestCrashAPipelineRunPassedOverIsMarkedByTheRunAfter(t *testing.T) {
	t.Parallel()
	f, dir := crashProject(t, "full")
	signalAt(t, scootBinary(t), f, dir, engine.StagePointAfterLoad, syscall.SIGKILL)
	dead, _, _ := lastRecorded(t, f)
	want := left{pipelineRun: "running", run: "running", marked: "1 earlier run and 1 pipeline run", loadTable: true, retry: engine.OutcomeSucceeded}

	runs := 0
	checkLeftBy(t, f, dir, "full", want, func() (engine.RunResult, *events, error) {
		runs++
		if runs == 1 {
			return runPastHeldRows(t, f, dir, dead, "pipeline_runs")
		}
		return keyed(t, f, dir, crashKey)
	})
	if runs != 2 {
		t.Errorf("the check made %d later runs, want 2: one that passes over the row and one that marks it", runs)
	}
}

func TestCrashAPipelineRunLeftRunningByTwoLaterRunsIsAFault(t *testing.T) {
	t.Parallel()
	f, dir := crashProject(t, "full")
	signalAt(t, scootBinary(t), f, dir, engine.StagePointAfterLoad, syscall.SIGKILL)
	dead, _, _ := lastRecorded(t, f)
	want := left{pipelineRun: "running", run: "running", marked: "1 earlier run and 1 pipeline run", loadTable: true, retry: engine.OutcomeSucceeded}

	runs := 0
	_, _, faults := settle(t, f, dead, want, func() (engine.RunResult, *events, error) {
		runs++
		return runPastHeldRows(t, f, dir, dead, "pipeline_runs")
	})
	if runs != 2 {
		t.Errorf("the check made %d later runs, want 2", runs)
	}
	said := strings.Join(faults, "\n")
	for _, fault := range []string{
		"want 1 earlier run and 1 pipeline run between them",
		"[[interrupted running]], want interrupted and interrupted",
		"1 rows of the project are still running",
	} {
		if !strings.Contains(said, fault) {
			t.Errorf("the faults do not say %q:\n%s", fault, said)
		}
	}
}

// A next run that marks nothing at all of a dead run is a fault where both
// rows were there to be marked, and not where the dead run's own control
// transaction may still hold one of them.
func TestCrashALaterRunThatMarksNothingAtAllIsAFaultWhereBothRowsAreFree(t *testing.T) {
	bin := ""
	if _, have := testdb.MSSQL(""); have {
		bin = scootBinary(t)
	}
	for _, c := range []struct {
		point engine.StagePoint
		fault bool
	}{
		{engine.StagePointAfterLoad, true},
		{engine.StagePointBeforeCommit, false},
	} {
		t.Run(string(c.point), func(t *testing.T) {
			t.Parallel()
			f, dir := crashProject(t, "full")
			signalAt(t, bin, f, dir, c.point, syscall.SIGKILL)
			dead, _, _ := lastRecorded(t, f)

			runs := 0
			_, _, faults := settle(t, f, dead, killedAt("full", c.point), func() (engine.RunResult, *events, error) {
				runs++
				if runs == 1 {
					return runPastHeldRows(t, f, dir, dead, "pipeline_runs", "runs")
				}
				return keyed(t, f, dir, crashKey)
			})
			if runs != 2 {
				t.Errorf("the check made %d later runs, want 2", runs)
			}
			said := strings.Join(faults, "\n")
			if c.fault && (len(faults) != 1 || !strings.Contains(said, "marked nothing at all")) || !c.fault && len(faults) != 0 {
				t.Errorf("the faults are %q, want one that says the next run marked nothing at all: %v", said, c.fault)
			}
		})
	}
}

// What the next run finds when the server has noticed the end of a dead
// process's run lock connection and not yet that of its control connection.
// The two are connections of their own, so the run is dead by its lock while
// its control transaction is still there. Before the commit that transaction
// holds the row of the pipeline run, whose success it wrote, and only the
// run's own row can be marked; at the points before it, it holds neither.
func TestCrashWhatTheDeadRunsOwnControlTransactionKeepsFromBeingMarked(t *testing.T) {
	bin := ""
	if _, have := testdb.MSSQL(""); have {
		bin = scootBinary(t)
	}
	for _, c := range []struct {
		point        engine.StagePoint
		pipelineRuns int64
	}{
		{engine.StagePointAfterStaging, 1},
		{engine.StagePointAfterLoad, 1},
		{engine.StagePointBeforeCommit, 0},
	} {
		t.Run(string(c.point), func(t *testing.T) {
			t.Parallel()
			f, dir := crashProject(t, "full")
			ctx := context.Background()
			// markUntil marks until as many rows are marked as wanted: another
			// test's session may hold a row for a moment.
			markUntil := func(want state.MarkedInterrupted) (marked state.MarkedInterrupted) {
				for end := time.Now().Add(20 * time.Second); marked != want && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
					n, err := state.MarkDeadRunsInterrupted(ctx, f.Server(), f.Project, "test")
					if err != nil {
						t.Fatal(err)
					}
					marked.Runs += n.Runs
					marked.PipelineRuns += n.PipelineRuns
				}
				return marked
			}
			signalOnce(t, bin, f, f.Env(), dir, c.point, syscall.SIGKILL, func(runID string) {
				endRunLock(t, f, runID)
				want := state.MarkedInterrupted{Runs: 1, PipelineRuns: c.pipelineRuns}
				if marked := markUntil(want); marked != want {
					t.Errorf("with the run lock gone and the control transaction there, marking reached %+v, want %+v", marked, want)
				}
				// Looked at again after a moment, what the transaction holds is
				// still passed over.
				time.Sleep(200 * time.Millisecond)
				if n, err := state.MarkDeadRunsInterrupted(ctx, f.Server(), f.Project, "test"); err != nil || n != (state.MarkedInterrupted{}) {
					t.Errorf("marking again reached %+v, %v; want nothing more", n, err)
				}
			}, sweepOption("full")...)
			rest := state.MarkedInterrupted{PipelineRuns: 1 - c.pipelineRuns}
			if marked := markUntil(rest); marked != rest {
				t.Errorf("once the process was gone, marking reached %+v, want %+v", marked, rest)
			}
		})
	}
}

// endRunLock kills the session that holds a run's lock, from the server, and
// waits until the lock is free. SQL Server shows the first 32 characters of a
// lock's name.
func endRunLock(t *testing.T, f *testdb.Fixture, runID string) {
	t.Helper()
	name := "scoot:run:" + runID
	holders := f.Query("SELECT request_session_id FROM sys.dm_tran_locks WHERE resource_type = 'APPLICATION' AND request_status = 'GRANT' AND CHARINDEX(N'[" + name[:32] + "]', resource_description) > 0")
	if len(holders) != 1 {
		t.Fatalf("%d sessions hold the run lock, want 1", len(holders))
	}
	f.Exec(fmt.Sprintf("KILL %d", mssql.Int(holders[0][0])))
	free := "SELECT APPLOCK_TEST(N'public', N'" + name + "', N'Exclusive', N'Session')"
	for end := time.Now().Add(30 * time.Second); mssql.Int(one(t, f, free)) != 1; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the run lock is still held 30 seconds after its session was killed")
		}
	}
}

// A run stopped by SIGTERM has a moment to record that it was interrupted. On
// a server that does not answer in that moment, here because another session
// holds the run's two rows, it says of each row that it could not record it,
// exits 143 in time all the same, and leaves both rows running; the next run
// marks them, as it does a dead run's. This is what issue 471 saw once, by
// itself, on a loaded machine.
func TestCrashARunStoppedBySIGTERMThatCannotRecordItInTimeLeavesItsRowsToTheNextRun(t *testing.T) {
	t.Parallel()
	f, dir := crashProject(t, "full")
	ctx := context.Background()
	other, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	r := signalOnce(t, scootBinary(t), f, f.Env(), dir, engine.StagePointAfterLoad, syscall.SIGTERM, func(runID string) {
		for _, table := range []string{"pipeline_runs", "runs"} {
			hold, cancel := context.WithTimeout(ctx, 30*time.Second)
			rows, err := other.Query(hold, "SELECT outcome FROM _scoot."+table+" WITH (UPDLOCK, ROWLOCK, INDEX(1)) WHERE run_id = N'"+runID+"'")
			cancel()
			if err != nil || len(rows) != 1 {
				t.Fatalf("hold the run's row of %s: %v, %v", table, rows, err)
			}
		}
	})
	other.Rollback()
	defer r.tell(t)

	if r.state.ExitCode() != 143 {
		t.Errorf("exit %d, want 143", r.state.ExitCode())
	}
	if r.took > 8*time.Second {
		t.Errorf("the process ended %s after SIGTERM, want within about 5 seconds", r.took)
	}
	for _, said := range []string{
		"could not record p as interrupted in _scoot.pipeline_runs",
		"could not close the run's record in _scoot.runs",
	} {
		if !strings.Contains(r.stderr, said) || strings.Count(r.stderr, "the row stays running until the next run marks it interrupted") != 2 {
			t.Errorf("stderr does not say %q and, twice, that the row stays running", said)
		}
	}
	// The SIGTERM subtests read the process's words the same way.
	want, unrecorded := rolledBack("interrupted").butUnrecorded(r.stderr)
	if unrecorded != "its pipeline run and the run" {
		t.Errorf("the process is read as saying it could not record %q, want its pipeline run and the run", unrecorded)
	}
	if held := (left{pipelineRun: "running", run: "running", marked: "1 earlier run and 1 pipeline run", retry: engine.OutcomeSucceeded}); want != held {
		t.Errorf("the run is expected to leave %+v, want %+v", want, held)
	}
	checkLeft(t, f, dir, "full", want)
}

// A row is expected to be left running only where the process said it could
// not record that row: a stopped run that says nothing must have recorded
// both, and one that speaks of one row must have recorded the other.
func TestCrashOnlyARowTheStoppedProcessSpokeOfMayBeLeftRunning(t *testing.T) {
	const (
		pipelineRun = "WARN - state_unwritable: could not record p as interrupted in _scoot.pipeline_runs: context deadline exceeded; the row stays running until the next run marks it interrupted\n"
		run         = "WARN - state_unwritable: could not close the run's record in _scoot.runs: context deadline exceeded; the row stays running until the next run marks it interrupted\n"
		other       = "WARN - received SIGTERM: stopping\nWARN p interrupted after 8.3 s\n"
	)
	for _, c := range []struct {
		name, stderr string
		from, want   left
		unrecorded   string
	}{
		{"nothing said", other, rolledBack("interrupted"), rolledBack("interrupted"), ""},
		{"the pipeline run", other + pipelineRun, rolledBack("interrupted"),
			left{pipelineRun: "running", run: "interrupted", marked: "0 earlier runs and 1 pipeline run", retry: engine.OutcomeSucceeded}, "its pipeline run"},
		{"the run", other + run, rolledBack("interrupted"),
			left{pipelineRun: "interrupted", run: "running", marked: "1 earlier run and 0 pipeline runs", retry: engine.OutcomeSucceeded}, "the run"},
		{"both", pipelineRun + other + run, rolledBack("interrupted"),
			left{pipelineRun: "running", run: "running", marked: "1 earlier run and 1 pipeline run", retry: engine.OutcomeSucceeded}, "its pipeline run and the run"},
		{"the run, after the commit", other + run, committed("interrupted"),
			left{changed: true, pipelineRun: "succeeded", run: "running", marked: "1 earlier run and 0 pipeline runs", retry: engine.OutcomeSkipped}, "the run"},
	} {
		got, unrecorded := c.from.butUnrecorded(c.stderr)
		if got != c.want || unrecorded != c.unrecorded {
			t.Errorf("%s: left %+v and %q, want %+v and %q", c.name, got, unrecorded, c.want, c.unrecorded)
		}
	}
}

// runPastHeldRows runs the project again under the crash run key while
// another session holds the dead run's row in each of the tables. It lets go
// once the run has started, which is after it marked the dead runs: held for
// longer, a row could stop another test's clean-up that this run waits for.
func runPastHeldRows(t *testing.T, f *testdb.Fixture, dir, dead string, tables ...string) (engine.RunResult, *events, error) {
	t.Helper()
	ctx := context.Background()
	other, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	for _, table := range tables {
		if rows, err := other.Query(ctx, "SELECT outcome FROM _scoot."+table+" WITH (UPDLOCK, ROWLOCK, INDEX(1)) WHERE run_id = N'"+dead+"'"); err != nil || len(rows) != 1 {
			t.Fatalf("hold the dead run's row of %s: %v, %v", table, rows, err)
		}
	}
	return runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, RunKey: crashKey}, func(ev engine.Event) {
		if ev.Event == engine.EventRunStarted {
			other.Rollback()
		}
	})
}

// An entry of the definition history commits with the change it records, or
// not at all: an error just before the commit leaves none, and the retry
// writes it.
func TestCrashAnEntryOfTheDefinitionHistoryCommitsWithItsChange(t *testing.T) {
	for _, strategy := range strategies {
		t.Run(strategy, func(t *testing.T) {
			t.Parallel()
			f, dir := crashProject(t, strategy)
			f.Exec("ALTER TABLE " + f.Table("src") + " ADD channel int NULL")
			result, _, err := runAt(t, f, dir, func(_ context.Context, at engine.StagePointReached) error {
				if at.Point == engine.StagePointBeforeCommit {
					return fmt.Errorf("injected at %s", at.Point)
				}
				return nil
			})
			failedPipeline(t, result, err, engine.FailApplyFailed)
			if entries := entriesOf(t, f, dir, "p"); len(entries) != 1 {
				t.Errorf("the pipeline run that rolled back left an entry: %s", asJSON(t, entries))
			}
			retry, _, err := keyed(t, f, dir, crashKey)
			succeeded(t, retry, err)
			if entries := entriesOf(t, f, dir, "p"); len(entries) != 2 || entryChanges(entries[0]) != "column_added channel: - > int from int" {
				t.Errorf("after the retry the entries are %s, want a second for the added column", asJSON(t, entries))
			}
		})
	}
}
