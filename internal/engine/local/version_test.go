package local_test

import (
	"context"
	"fmt"
	"slices"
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

// The version checks (spec #265, section 4). A migration here is a newer
// engine's, played by a session of the test's own: it takes the version row
// before anything else, as state.Migrate does.

// takeVersion, changeRecords and writeVersion are the three steps of a newer
// engine's migration.
const (
	takeVersion   = "SELECT MAX(version) AS version FROM _scoot.schema_version WITH (TABLOCKX, HOLDLOCK)"
	changeRecords = "ALTER TABLE _scoot.pipeline_runs ADD from_later int NULL"
)

func writeVersion() string {
	return fmt.Sprintf("UPDATE _scoot.schema_version SET version = %d", state.Version+1)
}

// newerMigration is the whole migration as one batch.
func newerMigration() string {
	return "SET XACT_ABORT ON; BEGIN TRANSACTION; " + takeVersion + "; " + changeRecords + "; " + writeVersion() + "; COMMIT"
}

// undoMigration takes the state schema back to this engine's version, for
// the next case in the same database.
func undoMigration(t *testing.T, srv *testdb.OwnDatabase) {
	t.Helper()
	execute(t, srv, "ALTER TABLE _scoot.pipeline_runs DROP COLUMN from_later")
	execute(t, srv, fmt.Sprintf("UPDATE _scoot.schema_version SET version = %d", state.Version))
}

func execute(t *testing.T, srv *testdb.OwnDatabase, tsql string) {
	t.Helper()
	if _, err := srv.Exec(context.Background(), tsql); err != nil {
		t.Fatalf("%s\n%v", tsql, err)
	}
}

// loadedOnce runs the project once with the lock wait as it is, so that each
// target exists, and then shortens the wait. A first run renames its load
// table, and SQL Server lets one session at a time on the whole server
// compile the procedure that does: beside other tests that wait alone can be
// longer than the one a test wants.
func loadedOnce(t *testing.T, f *testdb.Fixture, dir string, seconds int) {
	t.Helper()
	first, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil)
	if err != nil || first.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the first run: %s, %v", outcomes(first), err)
	}
	setting(t, dir, fmt.Sprintf("lock_wait_seconds: %d", seconds))
}

// eachSnapshotSetting runs a test in a database with READ_COMMITTED_SNAPSHOT
// off and in one with it on, under which a plain read takes no lock.
func eachSnapshotSetting(t *testing.T, test func(t *testing.T, setting string)) {
	for _, setting := range []string{"OFF", "ON"} {
		t.Run("READ_COMMITTED_SNAPSHOT "+setting, func(t *testing.T) {
			t.Parallel()
			test(t, setting)
		})
	}
}

// setSnapshot must be called before anything else connects to the database.
func setSnapshot(t *testing.T, srv *testdb.OwnDatabase, setting string) {
	t.Helper()
	execute(t, srv, "ALTER DATABASE CURRENT SET READ_COMMITTED_SNAPSHOT "+setting+" WITH ROLLBACK IMMEDIATE")
	want := int64(0)
	if setting == "ON" {
		want = 1
	}
	if got := mssql.Int(value(t, srv, "SELECT CAST(is_read_committed_snapshot_on AS int) FROM sys.databases WHERE name = DB_NAME()")); got != want {
		t.Fatalf("is_read_committed_snapshot_on = %d, want %d", got, want)
	}
}

// firstRows is what each target of strategyPipelines holds after a run over
// the source rows (1, a) and (2, b).
const firstRows = "1a 2b"

// strategies is every strategy, in the order the tests run them.
var strategies = []string{"full", "append", "group_replace", "merge"}

// strategyKeys is what the file of a pipeline of a strategy declares beside
// it, for a source with the columns id and grp.
var strategyKeys = map[string]string{"group_replace": "group_by: [grp]\n", "merge": "key: [grp]\nwatermark: id\n"}

// swept names the merge run with a sweep, which the tests of every strategy
// run beside them: its pipeline is the merge's.
const swept = "sweep"

// strategyRuns is every strategy, and the merge under a sweep.
var strategyRuns = append(append([]string{}, strategies...), swept)

// pipelineOfRun is the pipeline of strategyPipelines that a strategy run is of.
func pipelineOfRun(run string) string {
	if run == swept {
		return "merge"
	}
	return run
}

// sweeping makes a request a sweep where the strategy run is the sweep's.
func sweeping(run string) func(*engine.RunRequest) {
	return func(req *engine.RunRequest) { req.Sweep = run == swept }
}

// strategyPipelines is one pipeline of each strategy into dbo, each named
// for its strategy.
func strategyPipelines(f *testdb.Fixture) map[string]string {
	pipelines := map[string]string{}
	for _, strategy := range strategies {
		pipelines[strategy] = fmt.Sprintf("source: src\ntable: %s\ntarget: dbo.%s_dst\nstrategy: %s\n", f.Table("src"), strategy, strategy) + strategyKeys[strategy]
	}
	return pipelines
}

// targetRows is every row of a target of strategyPipelines, in order.
func targetRows(t *testing.T, srv *testdb.OwnDatabase, strategy string) string {
	t.Helper()
	rows, err := srv.Query(context.Background(), "SELECT CONCAT(id, grp) AS r FROM dbo."+strategy+"_dst ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		out = append(out, mssql.String(r[0]))
	}
	return strings.Join(out, " ")
}

// overtaken checks that the run stopped at the pipeline because the state
// schema had moved.
func overtaken(t *testing.T, result engine.RunResult, err error, pipeline string) {
	t.Helper()
	engErr := engineError(t, err, engine.CodeStateSchemaNewer)
	var p engine.PipelineResult
	for _, one := range result.Pipelines {
		if one.Pipeline == pipeline {
			p = one
		}
	}
	if p.Outcome == nil || *p.Outcome != engine.OutcomeFailed || p.Error == nil || p.Error.Code != engine.FailStateSchemaNewer {
		t.Fatalf("%s: outcome %v, error %+v; want failed with state_schema_newer", pipeline, p.Outcome, p.Error)
	}
	for _, message := range []string{engErr.Message, p.Error.Message} {
		for _, says := range []string{fmt.Sprintf("version %d", state.Version+1), fmt.Sprintf("version %d", state.Version), "nothing was changed"} {
			if !strings.Contains(message, says) {
				t.Errorf("the message does not say %q: %s", says, message)
			}
		}
	}
	if result.Outcome != engine.OutcomeFailed {
		t.Errorf("the run's outcome is %s, want failed", result.Outcome)
	}
}

// waitsBehind watches until a session of the same database waits for a lock
// the given one holds, and gives the waiting session, or 0 when none came to.
func waitsBehind(f *testdb.Fixture, session int64) int64 {
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		rows := f.Query(fmt.Sprintf("SELECT session_id FROM sys.dm_exec_requests WHERE blocking_session_id = %[1]d AND wait_type LIKE N'LCK%%' AND database_id = (SELECT database_id FROM sys.dm_exec_sessions WHERE session_id = %[1]d)", session))
		if len(rows) > 0 {
			return mssql.Int(rows[0][0])
		}
	}
	return 0
}

// A migration that commits while a pipeline run is extracting or loading is
// not held up by it, and the pipeline run then changes nothing.
func TestAPipelineRunOvertakenByAMigrationLeavesItsTargetUntouched(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, grp nvarchar(8) NOT NULL)")
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a'), (2, N'b')")
		srv, dir := ownDatabase(t, f, strategyPipelines(f))
		setSnapshot(t, srv, setting)
		if first, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil); err != nil || first.Counts.Succeeded != len(strategies) {
			t.Fatalf("the first run: %s, %v", outcomes(first), err)
		}

		for _, extract := range []struct{ name, change string }{
			{"rows", "DELETE FROM " + f.Table("src") + "; INSERT INTO " + f.Table("src") + " VALUES (3, N'b'), (4, N'c')"},
			{"empty", "DELETE FROM " + f.Table("src")},
		} {
			f.Exec(extract.change)
			for _, run := range strategyRuns {
				strategy := pipelineOfRun(run)
				if extract.name == "empty" && strategy == "full" {
					continue // It fails as an empty extract first.
				}
				for _, stage := range []engine.Stage{engine.StageExtract, engine.StageLoad} {
					t.Run(fmt.Sprintf("%s/%s/after %s", extract.name, run, stage), func(t *testing.T) {
						before := mssql.String(value(t, srv, "SELECT last_success_run_id FROM _scoot.targets WHERE pipeline = N'"+strategy+"'"))
						migrated := 0
						req := engine.RunRequest{ProjectDir: dir, Select: []string{strategy}}
						sweeping(run)(&req)
						result, sink, err := runWith(t, env(f.Env()), req, func(ev engine.Event) {
							if is(ev, engine.EventStageFinished, strategy) && *ev.Stage == stage {
								migrated++
								if _, err := srv.Exec(context.Background(), newerMigration()); err != nil {
									t.Error(err)
								}
							}
						})
						if migrated != 1 {
							t.Fatalf("migrated %d times, want once", migrated)
						}
						defer undoMigration(t, srv)
						overtaken(t, result, err, strategy)
						if got := targetRows(t, srv, strategy); got != firstRows {
							t.Errorf("the target holds %q, want %q", got, firstRows)
						}
						if !mssql.Null(value(t, srv, "SELECT OBJECT_ID(N'dbo.scoot_load_"+strategy+"_dst')")) {
							t.Error("a load table is left")
						}
						if !mssql.Null(value(t, srv, "SELECT OBJECT_ID(N'dbo.[scoot_load_"+strategy+"_dst$keys]')")) {
							t.Error("a key table is left")
						}
						if got := mssql.String(value(t, srv, "SELECT CONCAT(outcome, N' ', error_code) FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'")); got != "failed state_schema_newer" {
							t.Errorf("the pipeline run is recorded as %q", got)
						}
						if got := mssql.String(value(t, srv, "SELECT outcome FROM _scoot.runs WHERE run_id = N'"+result.RunID+"'")); got != "failed" {
							t.Errorf("the run is recorded as %s, want failed", got)
						}
						if after := mssql.String(value(t, srv, "SELECT last_success_run_id FROM _scoot.targets WHERE pipeline = N'"+strategy+"'")); after != before {
							t.Error("the target's record says the pipeline run succeeded")
						}
						if last := sink.list[len(sink.list)-1]; last.Event != engine.EventRunFinished {
							t.Errorf("the last event: %+v", last)
						}
					})
				}
			}
		}
	})
}

// A pipeline that starts after the migration stops before it reads its
// source, and the run stops with it.
func TestAMigrationBetweenTwoPipelinesStopsTheRunBeforeTheSecondReadsItsSource(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f := testdb.New(t)
		srv, dir := threePipelines(t, f)
		setSnapshot(t, srv, setting)
		result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
			if is(ev, engine.EventPipelineFinished, "a") {
				if _, err := srv.Exec(context.Background(), newerMigration()); err != nil {
					t.Error(err)
				}
				// A pipeline that looked for its source table would fail
				// as source_metadata_failed.
				f.Exec("DROP TABLE " + f.Table("src"))
			}
		})
		overtaken(t, result, err, "b")
		if got, want := outcomes(result), "a:succeeded b:state_schema_newer c:null"; got != want {
			t.Errorf("pipelines:\n got %s\nwant %s", got, want)
		}
		if result.Counts != (engine.RunCounts{Succeeded: 1, Failed: 1, NotStarted: 1}) {
			t.Errorf("counts %+v", result.Counts)
		}
		for _, ev := range sink.list {
			if is(ev, engine.EventPipelineStarted, "c") || is(ev, engine.EventStageFinished, "b") {
				t.Errorf("after the migration: %+v", ev)
			}
		}
		if got := mssql.Int(value(t, srv, "SELECT COUNT(*) FROM _scoot.pipeline_runs WHERE pipeline = N'c'")); got != 0 {
			t.Errorf("%d pipeline runs of c are recorded, want none", got)
		}
	})
}

// From the check at the start of apply to the commit no migration gets in.
// Here one comes when the pipeline run has made its check and written no
// record yet: a reader of the load table holds it there. Nothing but the
// version is then between the two, and with a plain read under
// READ_COMMITTED_SNAPSHOT the migration would commit first and leave this
// engine's records in a newer schema.
func TestAMigrationWaitsFromTheCheckAtApplyToTheCommit(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, grp nvarchar(8) NOT NULL)")
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a'), (2, N'b')")
		srv, dir := ownDatabase(t, f, strategyPipelines(f))
		setSnapshot(t, srv, setting)
		if first, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil); err != nil || first.Counts.Succeeded != len(strategies) {
			t.Fatalf("the first run: %s, %v", outcomes(first), err)
		}
		for strategy, want := range map[string]string{"full": "1a 2b", "append": "1a 1a 2b 2b", "group_replace": "1a 2b", "merge": "1a 2b"} {
			t.Run(strategy, func(t *testing.T) {
				ctx := context.Background()
				migrated := make(chan error, 1)
				result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{strategy}}, func(ev engine.Event) {
					if !is(ev, engine.EventStageFinished, strategy) || *ev.Stage != engine.StageLoad {
						return
					}
					reader, err := srv.Begin(ctx)
					if err != nil {
						t.Error(err)
						migrated <- err
						return
					}
					rows, err := reader.Query(ctx, "SELECT @@SPID AS id, COUNT(*) AS n FROM dbo.scoot_load_"+strategy+"_dst WITH (TABLOCK, HOLDLOCK)")
					if err != nil {
						reader.Rollback()
						t.Error(err)
						migrated <- err
						return
					}
					go func() {
						defer reader.Rollback()
						run := waitsBehind(f, mssql.Int(rows[0][0]))
						if run == 0 {
							t.Error("the pipeline run never waited for the reader")
							migrated <- nil
							return
						}
						done := make(chan error, 1)
						go func() {
							_, err := srv.Exec(ctx, newerMigration())
							done <- err
						}()
						if waitsBehind(f, run) == 0 {
							t.Error("the migration did not wait for the pipeline run")
						}
						reader.Rollback()
						migrated <- <-done
					}()
				})
				if err := <-migrated; err != nil {
					t.Fatalf("the migration: %v", err)
				}
				undoMigration(t, srv)
				succeeded(t, result, err)
				if got := targetRows(t, srv, strategy); got != want {
					t.Errorf("the target holds %q, want %q", got, want)
				}
			})
		}
	})
}

// migrating starts today's engine over the saved records of a release, which
// it must migrate first, and returns at once. The caller reads how it ended.
func migrating(t *testing.T, r *testdb.SavedRecords) <-chan error {
	t.Helper()
	ended := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		result, err := local.New(engine.Options{LookupEnv: env(r.Env())}).Run(ctx, engine.RunRequest{ProjectDir: r.ProjectDir, Select: []string{"customers"}})
		if got := outcomes(result); err == nil && got != "customers:succeeded" {
			err = fmt.Errorf("the run: %s", got)
		}
		ended <- err
	}()
	return ended
}

// session opens a transaction of the test's own in the database, with its
// session id.
func session(t *testing.T, srv *testdb.OwnDatabase) (*testdb.Session, int64) {
	t.Helper()
	ctx := context.Background()
	s, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Rollback)
	rows, err := s.Query(ctx, "SELECT @@SPID AS id")
	if err != nil {
		t.Fatal(err)
	}
	return s, mssql.Int(rows[0][0])
}

// in runs a statement in a session. It may be called from a run's events.
func in(t *testing.T, s *testdb.Session, tsql string) {
	t.Helper()
	if _, err := s.Exec(context.Background(), tsql); err != nil {
		t.Errorf("%s\n%v", tsql, err)
	}
}

// holdVersion is what a pipeline run does first in its apply.
const holdVersion = "SELECT MAX(version) AS version FROM _scoot.schema_version WITH (HOLDLOCK)"

// writeRecords is what it does last: a change to each table it writes.
const writeRecords = "UPDATE _scoot.pipeline_runs SET apply_ms = 1; UPDATE _scoot.targets SET last_success_at = last_success_at"

// A run that must migrate waits for a live apply before it has changed
// anything, so the apply can still write every record: both finish.
func TestARunThatMigratesWaitsForALiveApplyAndBothSucceed(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f, r := testdb.New(t), testdb.RestoreRecords(t, "0.1.0")
		setSnapshot(t, r.OwnDatabase, setting)
		apply, id := session(t, r.OwnDatabase)
		in(t, apply, holdVersion)
		ended := migrating(t, r)
		if waitsBehind(f, id) == 0 {
			t.Error("the migration did not wait for the apply")
		}
		in(t, apply, writeRecords)
		in(t, apply, "COMMIT")
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
		if got := stateVersion(t, r); got != state.Version {
			t.Errorf("the state schema is at version %d, want %d", got, state.Version)
		}
	})
}

// A migration gives up after lock_wait_seconds, with nothing changed, and
// says what it waited for: an apply that goes on, or another session's hold
// on one of the tables, as a run of v0.1.0 has, which holds no version.
func TestAMigrationThatWaitsTooLongStopsTheRunWithNothingChanged(t *testing.T) {
	t.Parallel()
	for name, held := range map[string]struct{ by, says string }{
		"a live apply":        {holdVersion, "another run was changing its target"},
		"a run that is older": {writeRecords, "another session was using scoot's records"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := testdb.RestoreRecords(t, "0.1.0")
			setting(t, r.ProjectDir, "lock_wait_seconds: 2")
			before := savedState(t, r)
			other, _ := session(t, r.OwnDatabase)
			in(t, other, held.by)
			var err error
			select {
			case err = <-migrating(t, r):
			case <-time.After(30 * time.Second):
				t.Fatal("the run still waits after 30 seconds")
			}
			engErr := engineError(t, err, engine.CodeStateUnwritable)
			for _, says := range []string{held.says, "2 seconds", "lock_wait_seconds", "nothing was changed"} {
				if !strings.Contains(engErr.Message, says) {
					t.Errorf("the message does not say %q: %s", says, engErr.Message)
				}
			}
			other.Rollback()
			if after := savedState(t, r); !slices.Equal(after, before) {
				t.Error("the migration that gave up changed the records")
			}
			if err := <-migrating(t, r); err != nil {
				t.Errorf("the next run: %v", err)
			}
		})
	}
}

// runWithin runs a project and fails the test when it is not over in time:
// a wait that nothing bounds would otherwise last until the other session
// ends.
func runWithin(t *testing.T, limit time.Duration, f *testdb.Fixture, req engine.RunRequest, on func(engine.Event)) (engine.RunResult, error) {
	t.Helper()
	type ended struct {
		result engine.RunResult
		err    error
	}
	done := make(chan ended, 1)
	var (
		began = time.Now()
		mu    sync.Mutex
		said  []string
	)
	go func() {
		result, _, err := runWith(t, env(f.Env()), req, func(ev engine.Event) {
			line := fmt.Sprintf("%6.1fs %s", time.Since(began).Seconds(), ev.Event)
			if ev.Pipeline != nil {
				line += " " + *ev.Pipeline
			}
			if ev.Stage != nil {
				line += " " + string(*ev.Stage)
			}
			mu.Lock()
			said = append(said, line)
			mu.Unlock()
			on(ev)
		})
		done <- ended{result, err}
	}()
	select {
	case e := <-done:
		return e.result, e.err
	case <-time.After(limit):
		// Where it stands, and what SQL Server is waiting for: a slow
		// machine and a wait nothing bounds look the same otherwise.
		var waits []string
		for _, row := range f.Query("SELECT CONCAT(DB_NAME(r.database_id), ' ', r.session_id, ' behind ', r.blocking_session_id, ', ', r.wait_type, ' ', r.wait_time, ' ms, ', r.wait_resource, ': ', LEFT(t.text, 200)) FROM sys.dm_exec_requests AS r CROSS APPLY sys.dm_exec_sql_text(r.sql_handle) AS t WHERE r.session_id <> @@SPID") {
			waits = append(waits, mssql.String(row[0]))
		}
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("the run still waits after %s\n its events:\n%s\n the server's requests:\n%s", limit, strings.Join(said, "\n"), strings.Join(waits, "\n"))
		return engine.RunResult{}, nil
	}
}

// waitedForAMigration checks that a pipeline failed because a migration was
// not done in time, and that its message says so, with how long that was, and
// blames no reader.
func waitedForAMigration(t *testing.T, p engine.PipelineResult, waited string) {
	t.Helper()
	if p.Error == nil || p.Error.Code != engine.FailLockTimeout {
		t.Fatalf("%s: %+v, want lock_timeout", p.Pipeline, p.Error)
	}
	for _, says := range []string{"migrating the state schema", waited, "lock_wait_seconds", "nothing was changed"} {
		if !strings.Contains(p.Error.Message, says) {
			t.Errorf("the message does not say %q: %s", says, p.Error.Message)
		}
	}
	if strings.Contains(p.Error.Message, "reader") {
		t.Errorf("the message blames a reader: %s", p.Error.Message)
	}
}

// Each check waits lock_wait_seconds for a migration that is going on, and
// the pipeline run then fails with lock_timeout. The run goes on.
func TestAPipelineRunGivesUpOnAMigrationThatGoesOnTooLong(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f := testdb.New(t)
		srv, dir := threePipelines(t, f)
		setSnapshot(t, srv, setting)
		loadedOnce(t, f, dir, 2)
		f.Exec("UPDATE " + f.Table("src") + " SET id = 2")
		migration, _ := session(t, srv)
		result, err := runWithin(t, time.Minute, f, engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
			// It takes the version when a has loaded, and gives up when b
			// is over.
			if is(ev, engine.EventStageFinished, "a") && *ev.Stage == engine.StageLoad {
				in(t, migration, takeVersion)
			}
			if is(ev, engine.EventPipelineFinished, "b") {
				migration.Rollback()
			}
		})
		if err != nil {
			t.Fatalf("a wait that ran out is not an engine error: %v", err)
		}
		if got, want := outcomes(result), "a:lock_timeout b:lock_timeout c:succeeded"; got != want {
			t.Fatalf("pipelines:\n got %s\nwant %s", got, want)
		}
		waitedForAMigration(t, result.Pipelines[0], "2 seconds")
		waitedForAMigration(t, result.Pipelines[1], "2 seconds")
		if got := mssql.String(value(t, srv, "SELECT CONCAT((SELECT id FROM dbo.a), (SELECT id FROM dbo.b), (SELECT id FROM dbo.c))")); got != "112" {
			t.Errorf("a, b and c hold %s, want 112: only c loaded the changed row", got)
		}
		if !mssql.Null(value(t, srv, "SELECT COALESCE(OBJECT_ID(N'dbo.scoot_load_a'), OBJECT_ID(N'dbo.scoot_load_b'))")) {
			t.Error("a load table is left")
		}
		// Where plain reads take locks, b's first check waits and its
		// source is not read.
		if read := result.Pipelines[1].ExtractMS != nil; read != (setting == "ON") {
			t.Errorf("b read its source: %v, with READ_COMMITTED_SNAPSHOT %s", read, setting)
		}
	})
}

// What a pipeline run reads of scoot's records before its apply can meet a
// migration too: one that came after the first check of the version, or, where
// a plain read of the version takes no lock, one that check did not see. The
// wait then ends as it does at the checks.
func TestAPipelineRunThatCannotReadItsRecordsForAMigrationSaysSo(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		for name, read := range map[string]struct{ table, runKey string }{
			"the target's record": {"targets", ""},
			"the run key":         {"runs", "nightly"},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				f := testdb.New(t)
				srv, dir := threePipelines(t, f)
				setSnapshot(t, srv, setting)
				loadedOnce(t, f, dir, 2)
				f.Exec("UPDATE " + f.Table("src") + " SET id = 2")
				migration, _ := session(t, srv)
				result, err := runWithin(t, time.Minute, f, engine.RunRequest{ProjectDir: dir, RunKey: read.runKey}, func(ev engine.Event) {
					if is(ev, engine.EventPipelineStarted, "a") {
						// With the setting off the first check would wait
						// for the version. This stands for a migration that
						// takes both just after that check, so it leaves the
						// version alone.
						if setting == "ON" {
							in(t, migration, takeVersion)
						}
						in(t, migration, "ALTER TABLE _scoot."+read.table+" ADD from_later int NULL")
					}
					if is(ev, engine.EventPipelineFinished, "a") {
						migration.Rollback()
					}
				})
				if err != nil {
					t.Fatalf("a wait that ran out is not an engine error: %v", err)
				}
				if got, want := outcomes(result), "a:lock_timeout b:succeeded c:succeeded"; got != want {
					t.Fatalf("pipelines:\n got %s\nwant %s\n%+v", got, want, result.Pipelines[0].Error)
				}
				waitedForAMigration(t, result.Pipelines[0], "5 seconds")
				if number := result.Pipelines[0].Error.SQLErrorNumber; number == nil || *number != mssql.LockTimeoutNumber {
					t.Errorf("sql_error_number %v, want %d", number, mssql.LockTimeoutNumber)
				}
				if result.Pipelines[0].ExtractMS != nil {
					t.Error("a read its source's rows")
				}
				if got := mssql.String(value(t, srv, "SELECT CONCAT((SELECT id FROM dbo.a), (SELECT id FROM dbo.b), (SELECT id FROM dbo.c))")); got != "122" {
					t.Errorf("a, b and c hold %s, want 122: a did not load the changed row", got)
				}
			})
		}
	})
}

// A migration that already has the table a failure is recorded in does not
// hold the run for as long as it lasts, either: the run stops and says so.
func TestARunThatCannotRecordAFailureBecauseOfAMigrationStops(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	srv, dir := threePipelines(t, f)
	loadedOnce(t, f, dir, 2)
	migration, _ := session(t, srv)
	result, err := runWithin(t, time.Minute, f, engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if is(ev, engine.EventStageFinished, "a") && *ev.Stage == engine.StageLoad {
			in(t, migration, takeVersion)
			in(t, migration, changeRecords)
		}
	})
	engErr := engineError(t, err, engine.CodeStateUnwritable)
	for _, says := range []string{"could not record the failure of a", "migrating the state schema"} {
		if !strings.Contains(engErr.Message, says) {
			t.Errorf("the message does not say %q: %s", says, engErr.Message)
		}
	}
	if got, want := outcomes(result), "a:lock_timeout b:null c:null"; got != want {
		t.Fatalf("pipelines:\n got %s\nwant %s", got, want)
	}
	waitedForAMigration(t, result.Pipelines[0], "2 seconds")
	// The row stays running until a run marks it, as a dead run's does.
	migration.Rollback()
	if got := mssql.String(value(t, srv, "SELECT outcome FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'")); got != "running" {
		t.Errorf("the pipeline run is recorded as %s, want running", got)
	}
	next, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil)
	if got := outcomes(next); err != nil || got != "a:succeeded b:succeeded c:succeeded" {
		t.Errorf("the next run: %s, %v", got, err)
	}
	if got := mssql.String(value(t, srv, "SELECT outcome FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'")); got != "interrupted" {
		t.Errorf("after the next run the pipeline run is recorded as %s, want interrupted", got)
	}
}

// A run that is cancelled while it waits for a migration stops in the time
// any cancelled run has, and leaves its target alone.
func TestARunCancelledWhileItWaitsForAMigrationStopsInTime(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	srv, dir := threePipelines(t, f)
	migration, id := session(t, srv)
	waited := false
	c := runCancelling(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event, cancel func()) {
		if is(ev, engine.EventStageFinished, "a") && *ev.Stage == engine.StageLoad {
			in(t, migration, takeVersion)
		}
		if during(ev, engine.StageApply, "a") && !waited {
			if waited = waitsBehind(f, id) != 0; !waited {
				t.Error("the pipeline run did not wait for the migration")
			}
			cancel()
		}
	})
	c.inTime(t)
	if got, want := outcomes(c.result), "a:interrupted b:null c:null"; got != want {
		t.Errorf("pipelines:\n got %s\nwant %s", got, want)
	}
	if !mssql.Null(value(t, srv, "SELECT COALESCE(OBJECT_ID(N'dbo.a'), OBJECT_ID(N'dbo.scoot_load_a'))")) {
		t.Error("the target was made, or a load table is left")
	}
}
