package state

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
)

// Pruning deletes the rows of the run record that are older than an
// environment's retention period, but for those that always stay, which
// FindPrunable lists. It touches no other record. The rows to go are found
// first, with no lock held, and then deleted by their keys in small
// transactions, each of which checks the version before it deletes.
//
// Finding and deleting can be apart because a row found has recorded its
// outcome, which never changes again, and each new pipeline run only pushes
// it further from its pipeline's latest. (A pipeline run that succeeds after
// running for longer than the retention period could make another failure the
// first after it; pruning does not look ahead to that.) A later engine may
// keep kinds of row this one does not know, which is what the version is for.

const (
	// pruneBatch is the most rows one transaction deletes. SQL Server takes
	// a table lock in place of about 5,000 row locks.
	pruneBatch = 1000
	// pruneFound is the most pipeline runs found at a time.
	pruneFound = 20 * pruneBatch
	// pruneWait is the longest pruning waits for a lock. It is not the
	// environment's lock wait: while a transaction of pruning holds the
	// version and waits, a migration waits behind it, and every apply behind
	// the migration.
	pruneWait = 5 * time.Second
	// maxRetentionDays stands for any longer period, which SQL Server could
	// not take from today's date.
	maxRetentionDays = 365_000
)

// PruneLock names the lock a run holds for as long as it prunes: one run at
// a time prunes in a database, whatever its project. Two side by side find the
// same rows, and finding rows beside another run's deletes has been seen to
// deadlock.
const PruneLock = "scoot:prune"

// PruneBatch is rows for one transaction to delete.
type PruneBatch struct {
	pipelineRuns []pipelineRunKey
	// runs are the runs of those pipeline runs, and runs that have none.
	// Each goes only if no pipeline run of it is left.
	runs []string
}

type pipelineRunKey struct{ runID, pipeline string }

// Pruned counts the rows deleted.
type Pruned struct {
	Runs, PipelineRuns int64
}

// placedPipelineRuns is common table expressions, the last named placed: the
// pipeline runs, aliased pr and of runs aliased r, that the condition picks,
// each with its place among its pipeline's, 1 being the newest, and the
// places of that pipeline's latest success and of the first failure after it.
// A run picked that has no pipeline run is a row with no pipeline.
// The failure is the first of all when none succeeded, and both places are
// NULL when there is no such pipeline run. Only one recorded as failed is a
// failure. The order is that of the start.
//
// ReadHistory compares the two, and pruning keeps them: they must be the
// same pipeline runs, so both read them from here.
func placedPipelineRuns(where string) string {
	return fmt.Sprintf(`ordered AS (
	SELECT r.run_id, r.started_at AS run_started_at, r.outcome AS run_outcome, pr.pipeline, pr.outcome,
		ROW_NUMBER() OVER (PARTITION BY pr.pipeline ORDER BY pr.started_at DESC, pr.run_id DESC) AS place
	FROM _scoot.runs AS r LEFT JOIN _scoot.pipeline_runs AS pr ON pr.run_id = r.run_id
	WHERE %s
), succeeded AS (
	SELECT *, MIN(CASE WHEN outcome = %s THEN place END) OVER (PARTITION BY pipeline) AS success FROM ordered
), placed AS (
	SELECT *, MAX(CASE WHEN outcome = %s AND (success IS NULL OR place < success) THEN place END) OVER (PARTITION BY pipeline) AS failure FROM succeeded
)`, where, lit(string(engine.OutcomeSucceeded)), lit(string(engine.OutcomeFailed)))
}

// exactly is true of a column that holds the text and nothing SQL Server's =
// passes over, which is case in most collations and trailing spaces in all.
func exactly(column, text string) string {
	return fmt.Sprintf("%[1]s = %[2]s AND %[1]s = %[2]s COLLATE Latin1_General_100_BIN2 AND DATALENGTH(%[1]s) = DATALENGTH(%[2]s)", column, lit(text))
}

// FindPrunable finds rows of the project and environment whose run started
// more than the given days ago and that do not always stay, oldest first,
// and whether there may be more. These always stay, whatever their age:
//
//   - each pipeline's latest pipeline run, whether or not the pipeline is
//     still in the project;
//   - each pipeline's latest success, and its first failure after that;
//   - a run that is running and all its pipeline runs, and a pipeline run
//     that is running;
//   - the run of each of these.
//
// It checks the version first, and holds no lock when it returns. The caller
// holds the prune lock.
func FindPrunable(ctx context.Context, r mssql.Executor, project, environment string, days int) (batches []PruneBatch, more bool, err error) {
	if err := CheckVersion(ctx, r, pruneWait); err != nil {
		return nil, false, pruneError(err)
	}
	// One pass over the two tables: joined to either again, the plan read
	// them once for each row.
	rows, err := WithLockWait(r, pruneWait).Query(ctx, fmt.Sprintf(`SET DEADLOCK_PRIORITY LOW;
WITH %s
SELECT TOP (%d) run_id, pipeline
FROM placed
WHERE run_outcome <> %[3]s AND run_started_at < DATEADD(day, -%[4]d, SYSUTCDATETIME())
	AND (pipeline IS NULL OR outcome <> %[3]s AND place <> 1 AND place <> COALESCE(success, 0) AND place <> COALESCE(failure, 0))
ORDER BY run_started_at, run_id, pipeline`,
		placedPipelineRuns(exactly("r.project", project)+" AND "+exactly("r.environment", environment)),
		pruneFound, lit(OutcomeRunning), min(days, maxRetentionDays)))
	if err != nil {
		return nil, false, pruneError(err)
	}
	var b PruneBatch
	for _, row := range rows {
		run := strings.TrimSpace(mssql.String(row[0]))
		// A run counts once in each batch that may delete it.
		size, sameRun := 1, len(b.runs) > 0 && b.runs[len(b.runs)-1] == run
		if !mssql.Null(row[1]) && !sameRun {
			size = 2
		}
		if len(b.runs)+len(b.pipelineRuns)+size > pruneBatch {
			batches, b, sameRun = append(batches, b), PruneBatch{}, false
		}
		if !sameRun {
			b.runs = append(b.runs, run)
		}
		if !mssql.Null(row[1]) {
			b.pipelineRuns = append(b.pipelineRuns, pipelineRunKey{run, mssql.String(row[1])})
		}
	}
	if len(b.runs) > 0 {
		batches = append(batches, b)
	}
	return batches, len(rows) == pruneFound, nil
}

// Prune deletes one batch in the transaction it is handed, which the caller
// commits, holding the prune lock in another. The engine error
// state_schema_newer says a newer engine has migrated the state schema:
// nothing is deleted then, and nothing more may be.
func Prune(ctx context.Context, tx *mssql.Tx, b PruneBatch) (pruned Pruned, err error) {
	if err := HoldVersion(ctx, tx, pruneWait); err != nil {
		return Pruned{}, pruneError(err)
	}
	// In a deadlock with another run it is pruning that gives way.
	if _, err := tx.Exec(ctx, "SET DEADLOCK_PRIORITY LOW"); err != nil {
		return Pruned{}, err
	}
	if len(b.pipelineRuns) > 0 {
		keys := make([]string, len(b.pipelineRuns))
		for i, k := range b.pipelineRuns {
			keys[i] = fmt.Sprintf("(%s, %s)", lit(k.runID), lit(k.pipeline))
		}
		pruned.PipelineRuns, err = tx.Exec(ctx, fmt.Sprintf(`DELETE pr
FROM (VALUES %s) AS old (run_id, pipeline) INNER LOOP JOIN _scoot.pipeline_runs AS pr WITH (ROWLOCK, FORCESEEK) ON pr.run_id = old.run_id AND pr.pipeline = old.pipeline`,
			strings.Join(keys, ", ")))
		if err != nil {
			return Pruned{}, pruneError(err)
		}
	}
	keys := make([]string, len(b.runs))
	for i, run := range b.runs {
		keys[i] = "(" + lit(run) + ")"
	}
	pruned.Runs, err = tx.Exec(ctx, fmt.Sprintf(`DELETE r
FROM (VALUES %s) AS old (run_id) INNER LOOP JOIN _scoot.runs AS r WITH (ROWLOCK, FORCESEEK) ON r.run_id = old.run_id
WHERE NOT EXISTS (SELECT 1 FROM _scoot.pipeline_runs AS pr WITH (FORCESEEK) WHERE pr.run_id = r.run_id)`, strings.Join(keys, ", ")))
	if err != nil {
		return Pruned{}, pruneError(err)
	}
	return pruned, nil
}

// pruneError words a lock wait that ended: how long it was is not from the
// environment's setting, as it is elsewhere.
func pruneError(err error) error {
	var sqlErr *mssql.Error
	if !errors.As(err, &sqlErr) || !sqlErr.Has(mssql.LockTimeoutNumber) {
		return err
	}
	return &mssql.Error{
		Number: mssql.LockTimeoutNumber, Cause: err,
		Text: fmt.Sprintf("another session held scoot's records for over %s", numtext.Count(int64(pruneWait/time.Second), "second")),
	}
}
