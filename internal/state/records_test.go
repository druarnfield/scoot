package state_test

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A state write whose statement landed but whose reply was lost is tried
// again on a fresh connection. The second try must find the row already
// there and succeed, not collide with it.
func TestTheRowInsertingStateWritesCanBeTriedAgainAfterTheyLanded(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	count := func(tsql string) int64 {
		t.Helper()
		rows, err := srv.Query(ctx, tsql)
		if err != nil {
			t.Fatal(err)
		}
		return mssql.Int(rows[0][0])
	}

	run := state.Run{ID: "01890000-0000-7000-8000-000000000001", Project: "p", Environment: "dev", EngineVersion: "dev"}
	first, err := state.StartRun(ctx, srv.Server(), run)
	if err != nil {
		t.Fatal(err)
	}
	again, err := state.StartRun(ctx, srv.Server(), run)
	if err != nil {
		t.Fatalf("the run's row again: %v", err)
	}
	if !again.Equal(first) {
		t.Errorf("started_at the second time: %v, want the row's %v", again, first)
	}
	if n := count("SELECT COUNT(*) FROM _scoot.runs"); n != 1 {
		t.Errorf("%d rows in _scoot.runs, want 1", n)
	}

	started := state.PipelineRun{RunID: run.ID, Pipeline: "a", Project: "p", Target: "db.dbo.a", Strategy: "full"}
	skipped := state.PipelineRun{RunID: run.ID, Pipeline: "b", Project: "p", Target: "db.dbo.b", Strategy: "full"}
	for range 2 {
		if err := state.StartPipelineRun(ctx, srv.Server(), started); err != nil {
			t.Fatalf("the pipeline run's row: %v", err)
		}
		if err := state.SkipPipelineRun(ctx, srv.Server(), skipped, "already succeeded"); err != nil {
			t.Fatalf("the skipped pipeline run's row: %v", err)
		}
	}
	if n := count("SELECT COUNT(*) FROM _scoot.pipeline_runs WHERE pipeline = N'a' AND outcome = N'running'"); n != 1 {
		t.Errorf("%d running rows for a, want 1", n)
	}
	if n := count("SELECT COUNT(*) FROM _scoot.pipeline_runs WHERE pipeline = N'b' AND outcome = N'skipped'"); n != 1 {
		t.Errorf("%d skipped rows for b, want 1", n)
	}
}

// Fail and Skip are statements of their own, sent after the control
// transaction is over. Neither may change a row that has recorded an
// outcome: only a running pipeline run fails or is skipped.
func TestAFailureOrASkipNeverOverwritesARecordedOutcome(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	run := state.Run{ID: "01890000-0000-7000-8000-000000000002", Project: "p", Environment: "dev", EngineVersion: "dev"}
	if _, err := state.StartRun(ctx, srv.Server(), run); err != nil {
		t.Fatal(err)
	}
	outcome := func(pipeline string) string {
		t.Helper()
		rows, err := srv.Query(ctx, "SELECT outcome + N'|' + COALESCE(error_code, N'-') + N'|' + COALESCE(skip_reason, N'-') AS o FROM _scoot.pipeline_runs WHERE pipeline = N'"+pipeline+"'")
		if err != nil || len(rows) != 1 {
			t.Fatalf("%d rows, %v", len(rows), err)
		}
		return mssql.String(rows[0][0])
	}
	failure := engine.PipelineError{Code: engine.FailLoadFailed, Message: "a slice failed"}
	for _, pipeline := range []string{"done", "live", "passed"} {
		if err := state.StartPipelineRun(ctx, srv.Server(), state.PipelineRun{RunID: run.ID, Pipeline: pipeline, Project: "p", Target: "db.dbo." + pipeline, Strategy: "full"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := srv.Exec(ctx, "UPDATE _scoot.pipeline_runs SET outcome = N'succeeded' WHERE pipeline = N'done'"); err != nil {
		t.Fatal(err)
	}
	if err := state.Fail(ctx, srv.Server(), run.ID, "done", state.Stages{}, failure); err != nil {
		t.Fatal(err)
	}
	if err := state.Skip(ctx, srv.Server(), run.ID, "done", "protected"); err != nil {
		t.Fatal(err)
	}
	if got := outcome("done"); got != "succeeded|-|-" {
		t.Errorf("a succeeded row reads %s after a failure and a skip, want it untouched", got)
	}
	// A running row takes either, and the first one stands.
	if err := state.Fail(ctx, srv.Server(), run.ID, "live", state.Stages{}, failure); err != nil {
		t.Fatal(err)
	}
	if err := state.Skip(ctx, srv.Server(), run.ID, "live", "protected"); err != nil {
		t.Fatal(err)
	}
	if got := outcome("live"); got != "failed|load_failed|-" {
		t.Errorf("a running row that failed reads %s", got)
	}
	if err := state.Skip(ctx, srv.Server(), run.ID, "passed", "protected"); err != nil {
		t.Fatal(err)
	}
	if got := outcome("passed"); got != "skipped|-|protected" {
		t.Errorf("a running row that was skipped reads %s", got)
	}
}
