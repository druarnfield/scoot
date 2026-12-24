package local

import (
	"context"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
)

// recentRuns is Status's list of the project's newest runs in the
// environment, whose state schema exists: at most limit of them, or the
// default number when limit is zero.
func recentRuns(ctx context.Context, instance *mssql.Server, projectName, envName string, limit int) ([]engine.ListedRun, error) {
	if limit == 0 {
		limit = engine.DefaultStatusLimit
	}
	recorded, err := state.RecentRuns(ctx, instance, projectName, envName, limit)
	if err != nil {
		return nil, unreadable(envName, err, "the runs could not be read")
	}
	runs := []engine.ListedRun{}
	for _, rec := range recorded {
		run := engine.ListedRun{
			RunID: rec.RunID, Outcome: engine.Outcome(rec.Outcome), RunKey: rec.RunKey, StartedAt: rfc3339(rec.StartedAt),
		}
		if rec.FinishedAt != nil {
			ms := rec.FinishedAt.Sub(rec.StartedAt).Milliseconds()
			run.DurationMS = &ms
		}
		runs = append(runs, run)
	}
	return runs, nil
}
