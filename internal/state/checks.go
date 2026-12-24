package state

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
)

// PROTOTYPE (#262): the results of declared checks, in the run record.

// RecordChecks writes a pipeline run's check results: in the control
// transaction when it succeeded, by a statement of its own when it did not.
func RecordChecks(ctx context.Context, r mssql.Executor, runID, pipeline string, checks []engine.CheckResult) error {
	if len(checks) == 0 {
		return nil
	}
	rows := make([]string, len(checks))
	for i, c := range checks {
		columns := "NULL"
		if len(c.Columns) > 0 {
			columns = lit(jsonList(c.Columns))
		}
		rows[i] = fmt.Sprintf("(%s, %s, %d, %s, %s, %s, %s, %s, %s, %s)", lit(runID), lit(pipeline), i+1, lit(c.Check), columns,
			lit(c.OnFailure), lit(string(c.Outcome)), number(c.Measured), number(c.Low), number(c.High))
	}
	_, err := r.Exec(ctx, `INSERT INTO _scoot.check_results
	(run_id, pipeline, ordinal, check_kind, columns, on_failure, outcome, measured, bound_low, bound_high)
VALUES `+strings.Join(rows, ",\n\t"))
	return err
}

// Checks reads the check results of some pipeline runs, by run id and
// pipeline.
func Checks(ctx context.Context, r mssql.Executor, runIDs []string) (map[[2]string][]engine.CheckResult, error) {
	found := map[[2]string][]engine.CheckResult{}
	if len(runIDs) == 0 {
		return found, nil
	}
	ids := make([]string, len(runIDs))
	for i, id := range runIDs {
		ids[i] = lit(id)
	}
	rows, err := r.Query(ctx, `SELECT run_id, pipeline, check_kind, columns, on_failure, outcome, measured, bound_low, bound_high
FROM _scoot.check_results WHERE run_id IN (`+strings.Join(ids, ", ")+`) ORDER BY run_id, pipeline, ordinal`)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		c := engine.CheckResult{
			Check: mssql.String(row[2]), Columns: []string{}, OnFailure: mssql.String(row[4]), Outcome: engine.CheckOutcome(mssql.String(row[5])),
			Measured: optionalInt(row[6]), Low: optionalInt(row[7]), High: optionalInt(row[8]),
		}
		if !mssql.Null(row[3]) {
			if err := json.Unmarshal([]byte(mssql.String(row[3])), &c.Columns); err != nil {
				return nil, err
			}
		}
		key := [2]string{strings.TrimSpace(mssql.String(row[0])), mssql.String(row[1])}
		found[key] = append(found[key], c)
	}
	return found, nil
}

// PastRuns is how many past runs the usual row count is taken from.
const PastRuns = 10

// PastRows reads the rows extracted by the target's latest successful
// pipeline runs under the strategy, newest first. Under append and group
// replace a full refresh, and the run that created the target, are left out:
// they read more than an ordinary run does.
func PastRows(ctx context.Context, r mssql.Executor, project, environment, target, strategy string) ([]int64, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT TOP (%d) pr.rows_extracted
FROM _scoot.pipeline_runs AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id
WHERE r.project = %[2]s AND r.environment = %[3]s AND LOWER(pr.target) = %[4]s AND pr.strategy = %[5]s
	AND pr.outcome = %[6]s AND pr.rows_extracted IS NOT NULL
	AND (pr.strategy = N'full' OR (r.full_refresh = 0 AND NOT EXISTS (
		SELECT 1 FROM _scoot.targets AS t WHERE t.project = r.project AND t.target = %[4]s AND t.created_run_id = pr.run_id)))
ORDER BY pr.finished_at DESC, pr.run_id DESC`,
		PastRuns, lit(project), lit(environment), lit(strings.ToLower(target)), lit(strategy), lit(string(engine.OutcomeSucceeded))))
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, row := range rows {
		out = append(out, mssql.Int(row[0]))
	}
	return out, nil
}
