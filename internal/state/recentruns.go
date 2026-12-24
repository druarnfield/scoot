package state

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
)

// ListedRun is a run's row, read for the list of recent runs.
type ListedRun struct {
	RunID string
	// Outcome is the recorded outcome, except that a running run that is
	// dead reads as interrupted.
	Outcome    string
	RunKey     *string
	StartedAt  time.Time
	FinishedAt *time.Time
}

// RecentRuns reads the project's newest runs in the environment, at most
// limit of them, newest first. It writes nothing, and it tests each running
// run's lock: one that is dead reads as interrupted.
func RecentRuns(ctx context.Context, r mssql.Executor, project, environment string, limit int) ([]ListedRun, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT TOP (%d) r.run_id, %s, r.run_key, r.started_at, r.finished_at
FROM _scoot.runs AS r
WHERE r.project = %s AND r.environment = %s
ORDER BY r.started_at DESC, r.run_id DESC`, limit, outcome("r.outcome"), lit(project), lit(environment)))
	if err != nil {
		return nil, err
	}
	var runs []ListedRun
	for _, row := range rows {
		run := ListedRun{
			RunID: strings.TrimSpace(mssql.String(row[0])), Outcome: mssql.String(row[1]),
			StartedAt: mssql.Time(row[3]), FinishedAt: optionalTime(row[4]),
		}
		if !mssql.Null(row[2]) {
			key := mssql.String(row[2])
			run.RunKey = &key
		}
		runs = append(runs, run)
	}
	return runs, nil
}
