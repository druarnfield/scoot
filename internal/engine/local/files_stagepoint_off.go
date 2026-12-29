//go:build !scoot_stagepoints

package local

import (
	"context"

	"github.com/druarnfield/scoot/internal/mssql"
)

// beforeCommit and afterCommit do nothing: a released build has no stage
// points.
func (on *filesOf) beforeCommit(context.Context, *mssql.Tx) error { return nil }

func (on *filesOf) afterCommit(context.Context) error { return nil }
