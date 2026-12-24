package state

import (
	"context"
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
)

// History is one pipeline's pipeline runs, read for its history.
type History struct {
	// PipelineRuns are the newest, newest first.
	PipelineRuns []Recorded
	// FirstFailure is the first failed pipeline run after the latest
	// success, or the first of all when none succeeded; nil when the
	// pipeline has not failed since. LastSuccess is that success, and nil
	// when FirstFailure is. Both are read whatever the limit.
	LastSuccess, FirstFailure *Recorded
}

// ReadHistory reads the pipeline's newest pipeline runs in the project and
// environment, at most limit of them, and the first failure after its latest
// success. It writes nothing, and it tests each running row's run lock: a row
// whose run is dead reads as interrupted. The order is that of the start, as
// in Latest.
func ReadHistory(ctx context.Context, r mssql.Executor, project, environment, pipeline string, limit int) (History, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`WITH placed AS (
	SELECT pr.run_id, pr.pipeline, pr.outcome, ROW_NUMBER() OVER (ORDER BY pr.started_at DESC, pr.run_id DESC) AS place
	FROM _scoot.pipeline_runs AS pr JOIN _scoot.runs AS r ON r.run_id = pr.run_id
	WHERE r.project = %[1]s AND r.environment = %[2]s AND pr.pipeline = %[3]s
), succeeded AS (
	SELECT *, MIN(CASE WHEN outcome = %[4]s THEN place END) OVER () AS success FROM placed
), failed AS (
	SELECT *, MAX(CASE WHEN outcome = %[5]s AND (success IS NULL OR place < success) THEN place END) OVER () AS failure FROM succeeded
)
SELECT %[6]s, f.place, f.success, f.failure
FROM failed AS f JOIN _scoot.pipeline_runs AS pr ON pr.run_id = f.run_id AND pr.pipeline = f.pipeline JOIN _scoot.runs AS r ON r.run_id = pr.run_id
WHERE f.place <= %[7]d OR f.place = f.failure OR (f.place = f.success AND f.failure IS NOT NULL)
ORDER BY f.place`, lit(project), lit(environment), lit(pipeline), lit(string(engine.OutcomeSucceeded)), lit(string(engine.OutcomeFailed)), recordedColumns, limit))
	if err != nil {
		return History{}, err
	}
	var h History
	for _, row := range rows {
		rec, err := readRecorded(row)
		if err != nil {
			return History{}, err
		}
		// SQL Server's = passes over trailing spaces, and over case in most
		// collations. A pipeline's name has neither to pass over.
		if rec.Pipeline != pipeline {
			continue
		}
		place, success, failure := optionalInt(row[len(row)-3]), optionalInt(row[len(row)-2]), optionalInt(row[len(row)-1])
		if *place <= int64(limit) {
			h.PipelineRuns = append(h.PipelineRuns, rec)
		}
		if failure == nil {
			continue
		}
		switch {
		case *place == *failure:
			h.FirstFailure = &rec
		case success != nil && *place == *success:
			h.LastSuccess = &rec
		}
	}
	return h, nil
}
