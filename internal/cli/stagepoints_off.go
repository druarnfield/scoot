//go:build !scoot_stagepoints

package cli

import "github.com/druarnfield/scoot/internal/engine"

// stagePoints is empty: a released scoot has no stage points.
func (a App) stagePoints() engine.StagePoints { return engine.StagePoints{} }
