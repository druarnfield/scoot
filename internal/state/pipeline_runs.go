package state

import (
	"context"
	"fmt"

	"github.com/druarnfield/scoot/internal/mssql"
)

// PipelineRuns is what is recorded of one pipeline's pipeline runs.
type PipelineRuns struct {
	// Newest are the newest, newest first.
	Newest []Recorded
	// FirstFailure is the first failed pipeline run after the latest
	// success, or the first of all when none succeeded; nil when the
	// pipeline has not failed since. LastSuccess is that success, and nil
	// when FirstFailure is. Both are read whatever the limit.
	LastSuccess, FirstFailure *Recorded
}

// ReadPipelineRuns reads the pipeline's newest pipeline runs in the project and
// environment, at most limit of them, and the first failure after its latest
// success. It writes nothing, and it tests each running row's run lock: a row
// whose run is dead reads as interrupted. The order is that of the start, as
// in Latest.
func ReadPipelineRuns(ctx context.Context, r mssql.Executor, project, environment, pipeline string, limit int) (PipelineRuns, error) {
	of := fmt.Sprintf("r.project = %s AND r.environment = %s AND pr.pipeline = %s", lit(project), lit(environment), lit(pipeline))
	rows, err := r.Query(ctx, fmt.Sprintf(`WITH %s
SELECT %s, p.place, p.success, p.failure
FROM placed AS p JOIN _scoot.pipeline_runs AS pr ON pr.run_id = p.run_id AND pr.pipeline = p.pipeline JOIN _scoot.runs AS r ON r.run_id = pr.run_id
WHERE p.place <= %d OR p.place = p.failure OR (p.place = p.success AND p.failure IS NOT NULL)
ORDER BY p.place`, placedPipelineRuns(of), recordedColumns, limit))
	if err != nil {
		return PipelineRuns{}, err
	}
	var found PipelineRuns
	for _, row := range rows {
		rec, err := readRecorded(row)
		if err != nil {
			return PipelineRuns{}, err
		}
		// SQL Server's = passes over trailing spaces, and over case in most
		// collations. A pipeline's name has neither to pass over.
		if rec.Pipeline != pipeline {
			continue
		}
		place, success, failure := optionalInt(row[len(row)-3]), optionalInt(row[len(row)-2]), optionalInt(row[len(row)-1])
		if *place <= int64(limit) {
			found.Newest = append(found.Newest, rec)
		}
		if failure == nil {
			continue
		}
		switch {
		case *place == *failure:
			found.FirstFailure = &rec
		case success != nil && *place == *success:
			found.LastSuccess = &rec
		}
	}
	return found, nil
}
