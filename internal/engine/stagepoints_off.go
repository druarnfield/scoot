//go:build !scoot_stagepoints

package engine

// StagePoints is the test-only option of the engine. It is empty here: the
// stage points exist only in a build made with the tag scoot_stagepoints,
// which only the crash-safety tests make.
type StagePoints struct{}
