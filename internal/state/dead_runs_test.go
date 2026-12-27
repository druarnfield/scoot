package state_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestMarkingDeadRunsAtTheSameTimeIsSafe(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	scoot := srv.Server()
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	exec := func(tsql string) {
		t.Helper()
		if _, err := srv.Exec(ctx, tsql); err != nil {
			t.Fatalf("%s\n%v", tsql, err)
		}
	}
	// Twenty dead runs with two pipeline runs each, and one live run.
	const deadRuns = 20
	id := func(i int) string { return fmt.Sprintf("00000000-0000-7000-8000-%012d", i) }
	for i := 0; i <= deadRuns; i++ {
		exec(fmt.Sprintf(`INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, outcome)
VALUES (N'%s', N'p', N'e', N'dev', N'[]', N'[]', 0, N'test', SYSUTCDATETIME(), N'running')`, id(i)))
		for _, pipeline := range []string{"a", "b"} {
			exec(fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome)
VALUES (N'%s', N'%s', N'db.s.%s', N'full', SYSUTCDATETIME(), N'running')`, id(i), pipeline, pipeline))
		}
	}
	live, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Rollback()
	if granted, err := live.Lock(ctx, state.RunLock(id(0)), 0); err != nil || !granted {
		t.Fatalf("take the live run's lock: %t, %v", granted, err)
	}

	const markers = 8
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		total state.MarkedInterrupted
	)
	for range markers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			marked, err := state.MarkDeadRunsInterrupted(ctx, scoot, "p", "e")
			if err != nil {
				t.Errorf("marking failed beside another marking: %v", err)
			}
			mu.Lock()
			total.Runs += marked.Runs
			total.PipelineRuns += marked.PipelineRuns
			mu.Unlock()
		}()
	}
	wg.Wait()

	// Every dead row was marked once, by whichever call reached it.
	if total != (state.MarkedInterrupted{Runs: deadRuns, PipelineRuns: 2 * deadRuns}) {
		t.Errorf("the calls marked %+v between them, want %d runs and %d pipeline runs", total, deadRuns, 2*deadRuns)
	}
	count := func(table, outcome string) int64 {
		rows, err := srv.Query(ctx, fmt.Sprintf("SELECT COUNT(*) FROM _scoot.%s WHERE outcome = N'%s' AND (finished_at IS NOT NULL OR outcome = N'running')", table, outcome))
		if err != nil {
			t.Fatal(err)
		}
		return mssql.Int(rows[0][0])
	}
	if r, p := count("runs", "interrupted"), count("pipeline_runs", "interrupted"); r != deadRuns || p != 2*deadRuns {
		t.Errorf("%d runs and %d pipeline runs are interrupted, want %d and %d", r, p, deadRuns, 2*deadRuns)
	}
	if r, p := count("runs", "running"), count("pipeline_runs", "running"); r != 1 || p != 2 {
		t.Errorf("%d runs and %d pipeline runs are still running, want the live run's 1 and 2", r, p)
	}
}

// A live run writes its pipeline run's final update inside its control
// transaction, and holds that row until it commits. Marking dead runs, as
// another run does, does not wait for it.
func TestMarkingDeadRunsDoesNotWaitForARowALiveRunIsWriting(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	scoot := srv.Server()
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	exec := func(r mssql.Executor, tsql string) {
		t.Helper()
		if _, err := r.Exec(ctx, tsql); err != nil {
			t.Fatalf("%s\n%v", tsql, err)
		}
	}
	const liveRun, deadRun = "00000000-0000-7000-8000-000000000001", "00000000-0000-7000-8000-000000000002"
	for _, id := range []string{liveRun, deadRun} {
		exec(srv, fmt.Sprintf(`INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, outcome)
VALUES (N'%s', N'p', N'e', N'dev', N'[]', N'[]', 0, N'test', SYSUTCDATETIME(), N'running')`, id))
		exec(srv, fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome)
VALUES (N'%s', N'a', N'db.s.a', N'full', SYSUTCDATETIME(), N'running')`, id))
	}
	// The live run: it holds its lock, and its control transaction has
	// written the pipeline run's row and not yet committed.
	lock, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if granted, err := lock.Lock(ctx, state.RunLock(liveRun), 0); err != nil || !granted {
		t.Fatalf("take the live run's lock: %t, %v", granted, err)
	}
	control, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Rollback()
	within, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, c := range []struct {
		holds, update string
		want          state.MarkedInterrupted
	}{
		// The update takes the row of the table before those of its indexes.
		// Marking that waited here, with an index's row in hand, would be in
		// a deadlock with the update's next step.
		{"the table's row alone", "UPDATE _scoot.pipeline_runs SET extract_ms = 1", state.MarkedInterrupted{Runs: 1, PipelineRuns: 1}},
		{"the row and its indexes' rows", "UPDATE _scoot.pipeline_runs SET outcome = N'succeeded'", state.MarkedInterrupted{}},
	} {
		exec(control, c.update+" WHERE run_id = N'"+liveRun+"'")
		marked, err := state.MarkDeadRunsInterrupted(within, scoot, "p", "e")
		if err != nil {
			t.Fatalf("holding %s: marking dead runs waited for the live run: %v", c.holds, err)
		}
		if marked != c.want {
			t.Errorf("holding %s: marked %+v, want %+v", c.holds, marked, c.want)
		}
	}
}

// Two markings deadlocked (issue 360). One had found a dead run's pipeline run
// in the table and held it to update it (a U lock); the other had found the
// same one in an index, held that index's row, and waited for the table's row,
// READPAST or not. The first then needed the index's row. Marking finds a row
// in the table itself before it holds anything of it, and passes over one that
// is held.
func TestMarkingDeadRunsDoesNotWaitForARowAnotherMarkingHasFound(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	scoot := srv.Server()
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	exec := func(tsql string) {
		t.Helper()
		if _, err := srv.Exec(ctx, tsql); err != nil {
			t.Fatalf("%s\n%v", tsql, err)
		}
	}
	// A run record with many finished runs and few pipeline runs: the server
	// then reads the pipeline runs before the runs, in an index.
	exec(`WITH n AS (SELECT TOP (3000) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS i FROM sys.all_columns a CROSS JOIN sys.all_columns b)
INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, finished_at, outcome)
SELECT N'00000000-0000-7000-9000-' + RIGHT(N'000000000000' + CAST(i AS nvarchar(12)), 12), N'p', N'e', N'dev', N'[]', N'[]', 0, N'test', SYSUTCDATETIME(), SYSUTCDATETIME(), N'succeeded' FROM n`)
	const found, free = "00000000-0000-7000-8000-000000000001", "00000000-0000-7000-8000-000000000002"
	for _, id := range []string{found, free} {
		exec(fmt.Sprintf(`INSERT INTO _scoot.runs (run_id, project, environment, engine_version, selectors, excludes, full_refresh, invoked_by, started_at, outcome)
VALUES (N'%s', N'p', N'e', N'dev', N'[]', N'[]', 0, N'test', SYSUTCDATETIME(), N'running')`, id))
		exec(fmt.Sprintf(`INSERT INTO _scoot.pipeline_runs (run_id, pipeline, target, strategy, started_at, outcome)
VALUES (N'%s', N'a', N'db.s.a', N'full', SYSUTCDATETIME(), N'running')`, id))
	}
	// Both runs are dead. The other marking has found one run's rows in the
	// two tables, and has written neither yet.
	other, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	for _, table := range []string{"pipeline_runs", "runs"} {
		if _, err := other.Query(ctx, "SELECT outcome FROM _scoot."+table+" WITH (UPDLOCK, ROWLOCK, INDEX(1)) WHERE run_id = N'"+found+"'"); err != nil {
			t.Fatal(err)
		}
	}

	within, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	marked, err := state.MarkDeadRunsInterrupted(within, scoot, "p", "e")
	if err != nil {
		t.Fatalf("marking dead runs waited for a row another marking has found: %v", err)
	}
	if want := (state.MarkedInterrupted{Runs: 1, PipelineRuns: 1}); marked != want {
		t.Errorf("marked %+v, want %+v: the run nobody holds", marked, want)
	}
}
