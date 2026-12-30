package local_test

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// queuedForTheLock gives a hook for a run of the pipeline `dst`: as the
// pipeline run's extract ends, when its control transaction holds the
// target's lock, another session asks for that lock and waits. It is next in
// line, so it holds the lock from the moment the control transaction ends,
// and the drop of what the pipeline run made is not granted it. The session
// lets go when the test ends, or when release is called.
func queuedForTheLock(t *testing.T, f *testdb.Fixture) (on func(engine.Event), release func()) {
	t.Helper()
	bg := context.Background()
	waiter, err := f.Begin(bg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(waiter.Rollback)
	rows, err := waiter.Query(bg, "SELECT @@SPID AS spid")
	if err != nil {
		t.Fatal(err)
	}
	spid := mssql.Int(rows[0][0])
	name := state.TargetLock(strings.ToLower(testdb.Database() + "." + f.Table("dst")))
	asked := false
	on = func(ev engine.Event) {
		if asked || !is(ev, engine.EventStageFinished, "dst") || *ev.Stage != engine.StageExtract {
			return
		}
		asked = true
		go func() {
			if granted, err := waiter.Lock(bg, name, time.Minute); err != nil || !granted {
				t.Errorf("the session in line for the lock: granted %t, %v", granted, err)
			}
		}()
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			waits := f.Query(fmt.Sprintf("SELECT 1 AS waits FROM sys.dm_tran_locks WHERE request_session_id = %d AND resource_type = 'APPLICATION' AND request_status = 'WAIT'", spid))
			if len(waits) > 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Error("the other session never came to wait for the target's lock: the pipeline run does not hold it")
				return
			}
		}
	}
	return on, waiter.Rollback
}

// notDropped is the run's warnings that speak of a table that was not dropped.
func notDropped(sink *events) []string {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	var said []string
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog && ev.Level == engine.LevelWarn && strings.Contains(ev.Message, "was not dropped") {
			said = append(said, ev.Message)
		}
	}
	return said
}

// The drop of a load table takes the target's lock again, and warns when it
// is not granted. After a failure the holder is another run: this one's
// transaction was rolled back before the drop began. After a stop it may be
// this run's own: a statement the server did not confirm as cancelled had its
// connection closed, and the server holds the lock until it has rolled the
// transaction back. So the warning of a stopped run names both.
func TestTheWarningOfALoadTableNotDroppedSaysWhoMayHoldTheLock(t *testing.T) {
	t.Parallel()
	project := func(t *testing.T) (*testdb.Fixture, string) {
		t.Helper()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) NOT NULL)")
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'KX-7001')")
		dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
		first, _, err := runIn(t, f, dir)
		succeeded(t, first, err)
		return f, dir
	}
	check := func(t *testing.T, f *testdb.Fixture, dir string, sink *events, release func(), want string) {
		t.Helper()
		load := testdb.Database() + "." + f.Table("scoot_load_dst")
		target := testdb.Database() + "." + f.Table("dst")
		want = fmt.Sprintf("the load table %s was not dropped, because %s; the next run of the pipeline drops it", load, fmt.Sprintf(want, target))
		if said := notDropped(sink); len(said) != 1 || said[0] != want {
			t.Errorf("the run warned:\n  %s\nwant:\n  %s", strings.Join(said, "\n  "), want)
		}
		if !exists(t, f, "scoot_load_dst") {
			t.Error("the load table is gone, and the run was to be refused the lock for its drop")
		}
		if n := rowsIn(t, f, "dst"); n != 1 {
			t.Errorf("the target holds %d rows, want the 1 it held", n)
		}
		release()
		f.Exec("IF EXISTS (SELECT 1 FROM sys.indexes WHERE name = N'ux_code' AND object_id = OBJECT_ID(N'" + f.Table("dst") + "')) DROP INDEX ux_code ON " + f.Table("dst"))
		next, _, err := runIn(t, f, dir)
		succeeded(t, next, err)
		if exists(t, f, "scoot_load_dst") {
			t.Error("the load table is still there after the next run")
		}
		if n := rowsIn(t, f, "dst"); n != 2 {
			t.Errorf("after the next run the target holds %d rows, want 2", n)
		}
	}

	t.Run("a run that was stopped", func(t *testing.T) {
		t.Parallel()
		f, dir := project(t)
		queue, release := queuedForTheLock(t, f)
		run := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
			queue(ev)
			if is(ev, engine.EventStageFinished, "dst") && *ev.Stage == engine.StageLoad {
				cancel()
			}
		})
		if run.err != nil {
			t.Fatalf("a cancelled run returned an error: %v", run.err)
		}
		if got := outcomes(run.result); got != "dst:interrupted" {
			t.Fatalf("pipelines %s, want dst:interrupted", reasons(run.result))
		}
		check(t, f, dir, run.sink, release, "the lock on %s is still held, by this run's own transaction while SQL Server rolls it back or by another run")
	})

	t.Run("a run that failed", func(t *testing.T) {
		t.Parallel()
		f, dir := project(t)
		// Somebody else put a unique index on the target: the apply fails.
		f.Exec("CREATE UNIQUE INDEX ux_code ON " + f.Table("dst") + " (code)")
		queue, release := queuedForTheLock(t, f)
		result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, queue)
		failedPipeline(t, result, err, engine.FailApplyFailed)
		check(t, f, dir, sink, release, "another run holds the lock on %s")
	})
}

// A run is stopped while a statement of its control transaction is in flight
// on a server that says nothing: the cancel is not confirmed, and after half
// a second scoot closes the connection under the statement (#510). The
// environment is behind a relay that goes silent during the apply and lets go
// of its connections once the run has returned, at which the server rolls
// the transaction back.
//
// What is left is what a run that died leaves: the target as it was; the
// rows of the run recorded as interrupted, or left running with the run
// saying it could not record them; and the next run marks what was left
// running and loads once.
func TestARunStoppedInItsApplyOnAServerThatSaysNothingLeavesTheTargetAsItWas(t *testing.T) {
	// Not parallel: this measures how long a cancelled run takes to return.
	f := testdb.New(t)
	manyRows(f, "big", 200_000)
	// The environment's address is a variable of its own, so that the
	// source is read straight from the server and only the environment goes
	// through the relay.
	const host, port = "SCOOT_TEST_STOPPED_APPLY_HOST", "SCOOT_TEST_STOPPED_APPLY_PORT"
	projectFile := f.ProjectFile()
	for from, to := range map[string]string{"host: {env: " + testdb.EnvMSSQLHost + "}": "host: {env: " + host + "}", "port: {env: " + testdb.EnvMSSQLPort + "}": "port: {env: " + port + "}"} {
		if !strings.Contains(projectFile, from) {
			t.Fatalf("the project file has no %q", from)
		}
		projectFile = strings.Replace(projectFile, from, to, 1)
	}
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": projectFile,
		"sources/src.yaml":   f.SourceFile(),
		"pipelines/dst.yaml": appendPipeline(f, "big", "dst"),
	})
	direct, relayed := f.Env(), f.Env()
	direct[host], direct[port] = direct[testdb.EnvMSSQLHost], direct[testdb.EnvMSSQLPort]
	relay := testdb.NewRelay(t, net.JoinHostPort(direct[host], direct[port]))
	relayed[host], relayed[port] = "127.0.0.1", strconv.Itoa(relay.Port())
	straight := func() (engine.RunResult, *events, error) {
		return runWith(t, env(direct), engine.RunRequest{ProjectDir: dir}, nil)
	}

	first, _, err := straight()
	succeeded(t, first, err)
	before := objectID(t, f, "dst")

	run := runCancelling(t, env(relayed), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
		if during(ev, engine.StageApply, "dst") {
			relay.Hold()
			cancel()
		}
	})
	if run.err != nil {
		t.Fatalf("a cancelled run returned an error: %v", run.err)
	}
	// Not stopBound: a server that says nothing at all is the worst case for
	// a stop, and nothing limits a stop as a whole (#511). After the cut the
	// run still spends what it allows its drop and its records, neither of
	// which can connect, and that comes to most of 5 seconds. What is held
	// here is what the cut leaves; the half second itself is held in
	// internal/mssql. 15 seconds is when the command line gives up on a stop,
	// and the driver's own wait for the confirmation would pass it.
	const bound = 15 * time.Second
	if run.took > bound {
		t.Errorf("Run returned %s after it was cancelled, want within %s; after the cancellation:\n%s", run.took, bound, strings.Join(run.after, "\n"))
	}
	if got := outcomes(run.result); got != "dst:interrupted" || run.result.Outcome != engine.OutcomeInterrupted {
		t.Errorf("outcome %s, pipelines %s; want interrupted", run.result.Outcome, reasons(run.result))
	}
	// The server finds the connections gone, and rolls back.
	relay.Close()

	// The target as it was. The count waits for the rollback to end.
	if n := rowsIn(t, f, "dst"); n != 200_000 {
		t.Errorf("the target holds %d rows, want the 200000 it held", n)
	}
	if now := objectID(t, f, "dst"); now != before {
		t.Errorf("the target was replaced: object id %d, was %d", now, before)
	}
	where := "run_id = N'" + run.result.RunID + "'"
	leftRunning := stoppedRows(t, f, run)
	marked := runsUntilTheLockIsFree(t, straight)
	wantMarked := []string{"marked 1 earlier run and 1 pipeline run as interrupted: their process ended without recording an outcome"}
	if leftRunning == 0 {
		wantMarked = nil
	}
	if leftRunning == 1 || strings.Join(marked, "\n") != strings.Join(wantMarked, "\n") {
		t.Errorf("%d rows of the stopped run were left running, and the runs after it said %q, want %q", leftRunning, marked, wantMarked)
	}
	for _, table := range []string{"pipeline_runs", "runs"} {
		if outcome, finished := stateOutcome(t, f, table, where); outcome != "interrupted" || !finished {
			t.Errorf("after the next run the row of the stopped run in %s is recorded as %q (finished_at set: %t), want interrupted", table, outcome, finished)
		}
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.runs WHERE project = N'"+f.Project+"' AND outcome = N'running'")); n != 0 {
		t.Errorf("%d runs of the project are left running", n)
	}
	// Loaded once.
	if n := rowsIn(t, f, "dst"); n != 400_000 {
		t.Errorf("after the next run the target holds %d rows, want 400000: the 200000 it held and the source's once", n)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there after the next run")
	}
}

// stoppedRows checks the rows of a stopped run: each is recorded as
// interrupted, or is left running and the run said it could not record it.
// It gives how many are left running.
func stoppedRows(t *testing.T, f *testdb.Fixture, run cancelled) (leftRunning int) {
	t.Helper()
	where := "run_id = N'" + run.result.RunID + "'"
	for table, could := range map[string]string{"pipeline_runs": "could not record dst as interrupted", "runs": "could not close the run's record"} {
		outcome, _ := stateOutcome(t, f, table, where)
		switch outcome {
		case "interrupted":
		case "running":
			leftRunning++
			said := false
			for _, ev := range run.sink.list {
				said = said || (ev.Level == engine.LevelWarn || ev.Level == engine.LevelError) && strings.Contains(ev.Message, could)
			}
			if !said {
				t.Errorf("the row of the stopped run in %s is left running, and the run never said %q; after the cancellation:\n%s", table, could, strings.Join(run.after, "\n"))
			}
		default:
			t.Errorf("the row of the stopped run in %s is recorded as %q, want interrupted or running", table, outcome)
		}
	}
	return leftRunning
}

// runsUntilTheLockIsFree makes the next run, and again while it fails because
// the target's lock is held: the server holds it until it has rolled the
// stopped run back. The last must succeed. It gives what the runs said they
// marked as interrupted.
func runsUntilTheLockIsFree(t *testing.T, run func() (engine.RunResult, *events, error)) (marked []string) {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for {
		next, sink, err := run()
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range sink.list {
			if ev.Event == engine.EventLog && ev.Level == engine.LevelWarn && strings.HasPrefix(ev.Message, "marked ") {
				marked = append(marked, ev.Message)
			}
		}
		if p := next.Pipelines[0]; p.Error != nil && p.Error.Code == engine.FailTargetLockHeld && time.Now().Before(deadline) {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		succeeded(t, next, err)
		return marked
	}
}
