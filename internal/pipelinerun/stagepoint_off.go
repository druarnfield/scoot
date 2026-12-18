//go:build !scoot_stagepoints

package pipelinerun

import (
	"context"

	"github.com/druarnfield/scoot/internal/mssql"
)

type stagePointState struct{}

// reached does nothing: a released build has no stage points.
func (r *run) reached(context.Context, stagePoint, *mssql.Tx) error { return nil }
