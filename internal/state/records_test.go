package state_test

import (
	"context"
	"testing"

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
	first, err := state.StartRun(ctx, srv, run)
	if err != nil {
		t.Fatal(err)
	}
	again, err := state.StartRun(ctx, srv, run)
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
		if err := state.StartPipelineRun(ctx, srv, started); err != nil {
			t.Fatalf("the pipeline run's row: %v", err)
		}
		if err := state.SkipPipelineRun(ctx, srv, skipped, "already succeeded"); err != nil {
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
