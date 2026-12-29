//go:build scoot_stagepoints

package local

import (
	"context"
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
)

// beforeCommit and afterCommit tell the test that a change of loaded files
// stands where a pipeline run's stage point of that name is, and return what
// it returns.
func (on *filesOf) beforeCommit(ctx context.Context, tx *mssql.Tx) error {
	if on.points.Reached == nil {
		return nil
	}
	rows, err := tx.Query(ctx, "SELECT @@SPID AS session_id")
	if err != nil {
		return fmt.Errorf("the session id of the change of loaded files could not be read: %w", err)
	}
	return on.points.Reached(ctx, engine.StagePointReached{
		Point: engine.StagePointBeforeCommit, Pipeline: on.pipeline.Name, ControlSession: int(mssql.Int(rows[0][0])),
	})
}

func (on *filesOf) afterCommit(ctx context.Context) error {
	if on.points.Reached == nil {
		return nil
	}
	return on.points.Reached(ctx, engine.StagePointReached{Point: engine.StagePointAfterCommit, Pipeline: on.pipeline.Name})
}
