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

// Swept counts the rows a sweep marked interrupted.
type Swept struct {
	Runs, PipelineRuns int64
}

// Sweep marks interrupted every running row of the project and environment
// whose run is dead. It must be sent on a connection in the environment's
// default database, where the run locks are taken, and outside the run's
// own lock transaction. Two sweeps at once are safe: each statement changes
// only rows still running, and a row either sweep reaches ends the same.
//
// A sweep never waits for a row: one that another session holds locked is
// passed over (READPAST). Such a row is being written by a live run, inside
// its control transaction, or by another sweep; if it does belong to a dead
// run, the next sweep marks it.
func Sweep(ctx context.Context, r mssql.Executor, project, environment string) (Swept, error) {
	of := fmt.Sprintf("r.project = %s AND r.environment = %s AND %s", lit(project), lit(environment), dead)
	set := fmt.Sprintf("SET outcome = %s, finished_at = SYSUTCDATETIME()", lit(string(engine.OutcomeInterrupted)))
	var swept Swept
	var err error
	// The pipeline runs first, whatever the run's own row says: a run that
	// recorded itself interrupted may not have had time for its pipeline run.
	swept.PipelineRuns, err = r.Exec(ctx, fmt.Sprintf(`UPDATE pr %s
FROM _scoot.pipeline_runs pr WITH (READPAST) JOIN _scoot.runs r WITH (READPAST) ON r.run_id = pr.run_id
WHERE pr.outcome = %s AND %s`, set, lit(OutcomeRunning), of))
	if err != nil {
		return Swept{}, err
	}
	swept.Runs, err = r.Exec(ctx, fmt.Sprintf(`UPDATE r %s
FROM _scoot.runs r WITH (READPAST)
WHERE r.outcome = %s AND %s`, set, lit(OutcomeRunning), of))
	if err != nil {
		return Swept{}, err
	}
	return swept, nil
}
