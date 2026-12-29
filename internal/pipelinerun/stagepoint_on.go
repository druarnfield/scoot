//go:build scoot_stagepoints

package pipelinerun

import (
	"context"
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
)

type stagePointState struct {
	// session is the control connection's session id, read at the first
	// stage point: after the commit the connection is no longer the run's
	// to ask.
	session int
}

var stagePointNames = map[stagePoint]engine.StagePoint{
	afterStaging: engine.StagePointAfterStaging,
	afterLoad:    engine.StagePointAfterLoad,
	beforeCommit: engine.StagePointBeforeCommit,
	afterCommit:  engine.StagePointAfterCommit,
	filesFetched: engine.StagePointFilesFetched,
}

// reached tells the test a stage point was reached and returns what it
// returns.
func (r *run) reached(ctx context.Context, at stagePoint, control *mssql.Tx) error {
	if r.StagePoints.Reached == nil {
		return nil
	}
	if r.points.session == 0 && at != afterCommit && control != nil {
		rows, err := control.Query(ctx, "SELECT @@SPID AS session_id")
		if err != nil {
			return fmt.Errorf("stage point %s: the control connection's session id could not be read: %w", stagePointNames[at], err)
		}
		r.points.session = int(mssql.Int(rows[0][0]))
	}
	return r.StagePoints.Reached(ctx, engine.StagePointReached{
		Point: stagePointNames[at], RunID: r.RunID, Pipeline: r.Pipeline.Name, ControlSession: r.points.session,
	})
}
