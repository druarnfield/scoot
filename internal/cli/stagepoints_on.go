//go:build scoot_stagepoints

package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/druarnfield/scoot/internal/engine"
)

// This file is compiled only under the build tag scoot_stagepoints: the
// crash-safety tests build a scoot with it and kill or signal that process
// while it stands at a stage point. A released scoot reads neither variable.
const (
	// EnvStagePoint names the stage point every pipeline run stands still
	// at until the command is cancelled.
	EnvStagePoint = "SCOOT_STAGE_POINT"
	// EnvStagePointReached names a file scoot writes the run id to when the
	// stage point is reached: how the test knows the process is there.
	EnvStagePointReached = "SCOOT_STAGE_POINT_REACHED"
)

// stagePoints holds the run still at the stage point SCOOT_STAGE_POINT
// names. A signal then finds the process exactly there: SIGKILL ends it,
// and after SIGINT or SIGTERM the run goes on from the point under its
// cancelled context.
func (a App) stagePoints() engine.StagePoints {
	point, _ := a.lookupEnv(EnvStagePoint)
	if point == "" {
		return engine.StagePoints{}
	}
	file, _ := a.lookupEnv(EnvStagePointReached)
	known := point == string(engine.StagePointFilesFetched)
	for _, p := range engine.StagePointList {
		known = known || string(p) == point
	}
	return engine.StagePoints{Reached: func(ctx context.Context, at engine.StagePointReached) error {
		if !known {
			return fmt.Errorf("%s names no stage point: %q", EnvStagePoint, point)
		}
		if string(at.Point) != point {
			return nil
		}
		if file != "" {
			if err := os.WriteFile(file, []byte(at.RunID), 0o644); err != nil {
				return fmt.Errorf("%s: %w", EnvStagePointReached, err)
			}
		}
		<-ctx.Done()
		return nil
	}}
}
