package state_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Marking passes over a row another session holds, and says so in no other
// way than its counts. The two tables are marked by a statement each, so one
// call can mark a dead run and pass over its pipeline run (issue 503). The
// next call marks what was passed over. A dead run nobody holds a row of is
// marked whole by the first call.
func TestAHeldPipelineRunIsPassedOverByOneMarkingAndMarkedByTheNext(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	scoot := srv.Server()
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	const held, free = "00000000-0000-7000-8000-000000000001", "00000000-0000-7000-8000-000000000002"
	for _, id := range []string{held, free} {
		for _, tsql := range []string{
			`INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, outcome)
VALUES (N'%s', N'p', N'e', N'dev', N'[]', N'[]', 0, N'test', SYSUTCDATETIME(), N'running')`,
			`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome)
VALUES (N'%s', N'a', N'db.s.a', N'full', SYSUTCDATETIME(), N'running')`,
		} {
			if _, err := srv.Exec(ctx, fmt.Sprintf(tsql, id)); err != nil {
				t.Fatal(err)
			}
		}
	}
	// outcomes is what is recorded of a run and of its pipeline run.
	outcomes := func(id string) string {
		t.Helper()
		rows, err := srv.Query(ctx, "SELECT r.outcome AS run_outcome, pr.outcome AS pipeline_outcome FROM _scoot.runs r JOIN _scoot.pipeline_runs pr ON pr.run_id = r.run_id WHERE r.run_id = N'"+id+"'")
		if err != nil || len(rows) != 1 {
			t.Fatalf("the rows of run %s: %v, %v", id, rows, err)
		}
		return mssql.String(rows[0][0]) + " " + mssql.String(rows[0][1])
	}

	// The lock an update or a delete of another session takes on each row it
	// looks at, whether or not it then changes it.
	other, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	if rows, err := other.Query(ctx, "SELECT outcome FROM _scoot.pipeline_runs WITH (UPDLOCK, ROWLOCK, INDEX(1)) WHERE run_id = N'"+held+"'"); err != nil || len(rows) != 1 {
		t.Fatalf("hold the pipeline run's row: %v, %v", rows, err)
	}

	within, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	first, err := state.MarkDeadRunsInterrupted(within, scoot, "p", "e")
	if err != nil {
		t.Fatalf("marking beside the held row: %v", err)
	}
	if want := (state.MarkedInterrupted{Runs: 2, PipelineRuns: 1}); first != want {
		t.Errorf("beside the held row the call marked %+v, want %+v", first, want)
	}
	if got := outcomes(held); got != "interrupted running" {
		t.Errorf("the run whose pipeline run is held, and its pipeline run, are recorded as %q, want the pipeline run passed over", got)
	}
	if got := outcomes(free); got != "interrupted interrupted" {
		t.Errorf("the run nobody holds a row of, and its pipeline run, are recorded as %q, want both interrupted", got)
	}

	other.Rollback()
	second, err := state.MarkDeadRunsInterrupted(within, scoot, "p", "e")
	if err != nil {
		t.Fatalf("marking once the row is free: %v", err)
	}
	if want := (state.MarkedInterrupted{PipelineRuns: 1}); second != want {
		t.Errorf("once the row is free the next call marked %+v, want %+v", second, want)
	}
	if got := outcomes(held); got != "interrupted interrupted" {
		t.Errorf("after the next call the run and its pipeline run are recorded as %q, want both interrupted", got)
	}
}
