package local_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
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

// withLockWait gives the project's one environment a lock_wait_seconds. Its
// keys end the project file.
func withLockWait(t *testing.T, dir string, seconds int) {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(dir, "scoot_project.yaml"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := fmt.Fprintf(file, "    lock_wait_seconds: %d\n", seconds); err != nil {
		t.Fatal(err)
	}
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

// strategyPipelines is one pipeline of each strategy into dbo, each named
// for its strategy.
func strategyPipelines(f *testdb.Fixture) map[string]string {
	pipelines := map[string]string{}
	for _, strategy := range []string{"full", "append", "group_replace"} {
		text := fmt.Sprintf("source: src\ntable: %s\ntarget: dbo.%s_dst\nstrategy: %s\n", f.Table("src"), strategy, strategy)
		if strategy == "group_replace" {
			text += "group_by: [grp]\n"
		}
		pipelines[strategy] = text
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

// waitsBehind watches until a session waits for a lock the given one holds,
// and gives the waiting session, or 0 when none came to.
func waitsBehind(f *testdb.Fixture, session int64) int64 {
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		rows := f.Query(fmt.Sprintf("SELECT session_id FROM sys.dm_exec_requests WHERE blocking_session_id = %d AND wait_type LIKE N'LCK%%'", session))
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
		if first, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil); err != nil || first.Counts.Succeeded != 3 {
			t.Fatalf("the first run: %s, %v", outcomes(first), err)
		}

		for _, extract := range []struct{ name, change string }{
			{"rows", "DELETE FROM " + f.Table("src") + "; INSERT INTO " + f.Table("src") + " VALUES (3, N'b'), (4, N'c')"},
			{"empty", "DELETE FROM " + f.Table("src")},
		} {
			f.Exec(extract.change)
			for _, strategy := range []string{"full", "append", "group_replace"} {
				if extract.name == "empty" && strategy == "full" {
					continue // It fails as an empty extract first.
				}
				for _, stage := range []engine.Stage{engine.StageExtract, engine.StageLoad} {
					t.Run(fmt.Sprintf("%s/%s/after %s", extract.name, strategy, stage), func(t *testing.T) {
						before := mssql.String(value(t, srv, "SELECT last_success_run_id FROM _scoot.targets WHERE pipeline = N'"+strategy+"'"))
						migrated := 0
						result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Select: []string{strategy}}, func(ev engine.Event) {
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
		if first, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil); err != nil || first.Counts.Succeeded != 3 {
			t.Fatalf("the first run: %s, %v", outcomes(first), err)
		}
		for strategy, want := range map[string]string{"full": "1a 2b", "append": "1a 1a 2b 2b", "group_replace": "1a 2b"} {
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
