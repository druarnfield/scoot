package state

import (
	"context"
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
)

// dead is true of a run, aliased r, whose run lock is free: its process is
// gone. Nothing is judged by elapsed time. The Session owner form tests the
// lock from outside any transaction; a lock a live run holds in its
// transaction refuses it all the same.
const dead = "APPLOCK_TEST(N'public', N'scoot:run:' + r.run_id, N'Exclusive', N'Session') = 1"

// tableFirst is how marking reads the rows it updates: in the table itself
// (its clustered index), by their key, passing over a row that another
// session holds. The update then holds a table's row before any row of the
// table's indexes, as every other update of it does.
//
// Without it the server may read the rows to update in an index. It then
// holds that index's row and waits for the table's row, which READPAST does
// not spare it; and a marking that holds the table's row waits for the
// index's row. That was a deadlock between two markings (issue 360).
const tableFirst = "READPAST, FORCESEEK, INDEX(1)"

// MarkedInterrupted counts the rows of dead runs that were marked
// interrupted.
type MarkedInterrupted struct {
	Runs, PipelineRuns int64
}

// MarkDeadRunsInterrupted marks interrupted every running row of the project
// and environment whose run is dead. It must be sent on a connection in the
// environment's default database, where the run locks are taken, and outside
// the run's own lock transaction. Two calls at once are safe: each statement changes
// only rows still running, and a row either call reaches ends the same.
//
// It never waits for a row: one that another session holds locked is
// passed over (READPAST). Such a row is being written by a live run, inside
// its control transaction, or by another call; if it does belong to a dead
// run, the next call marks it.
//
// Each statement names its table twice: once to find the rows still running,
// which the server may do in any index, and once to update them, which it
// does in the table itself (tableFirst).
func MarkDeadRunsInterrupted(ctx context.Context, r mssql.Executor, project, environment string) (MarkedInterrupted, error) {
	of := fmt.Sprintf("r.project = %s AND r.environment = %s AND %s", lit(project), lit(environment), dead)
	set := fmt.Sprintf("SET outcome = %s, finished_at = SYSUTCDATETIME()", lit(string(engine.OutcomeInterrupted)))
	var marked MarkedInterrupted
	var err error
	// The pipeline runs first, whatever the run's own row says: a run that
	// recorded itself interrupted may not have had time for its pipeline run.
	marked.PipelineRuns, err = r.Exec(ctx, fmt.Sprintf(`UPDATE pr %[1]s
FROM _scoot.pipeline_runs found WITH (READPAST) JOIN _scoot.runs r WITH (READPAST) ON r.run_id = found.run_id
JOIN _scoot.pipeline_runs pr WITH (%[4]s) ON pr.run_id = found.run_id AND pr.pipeline = found.pipeline
WHERE found.outcome = %[2]s AND pr.outcome = %[2]s AND %[3]s`, set, lit(OutcomeRunning), of, tableFirst))
	if err != nil {
		return MarkedInterrupted{}, err
	}
	marked.Runs, err = r.Exec(ctx, fmt.Sprintf(`UPDATE r %[1]s
FROM _scoot.runs found WITH (READPAST) JOIN _scoot.runs r WITH (%[4]s) ON r.run_id = found.run_id
WHERE found.outcome = %[2]s AND found.project = %[5]s AND found.environment = %[6]s AND r.outcome = %[2]s AND %[3]s`,
		set, lit(OutcomeRunning), of, tableFirst, lit(project), lit(environment)))
	if err != nil {
		return MarkedInterrupted{}, err
	}
	return marked, nil
}
