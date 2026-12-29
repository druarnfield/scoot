//go:build scoot_stagepoints

package engine

import "context"

// This file is compiled only under the build tag scoot_stagepoints, which
// only the crash-safety tests build with. A released scoot has no stage
// point: there StagePoints is an empty struct, and nothing can be made to
// happen at one.

// StagePoint names a point in a pipeline run where a crash-safety test can
// make the run die: return an error, or hold the run still while the test
// kills the process or its control connection.
type StagePoint string

const (
	// StagePointAfterStaging is reached when the extract is staged in
	// DuckDB, before the check.
	StagePointAfterStaging StagePoint = "after_staging"
	// StagePointAfterLoad is reached when the load table is filled.
	StagePointAfterLoad StagePoint = "after_load"
	// StagePointBeforeCommit is reached inside the control transaction, when
	// the target is changed and the final state written, before the commit.
	StagePointBeforeCommit StagePoint = "before_commit"
	// StagePointAfterCommit is reached when the commit has landed, before
	// scoot acts on its answer.
	StagePointAfterCommit StagePoint = "after_commit"
)

// StagePointFilesFetched is reached by a pipeline run that reads data files
// from a source that is not on this machine, when its file set is fetched
// whole and no row is read: the copies are on disk, and nothing of the run
// is in the target or in scoot's records. No other pipeline run reaches it,
// so it is not in StagePointList, and no control session comes with it.
const StagePointFilesFetched StagePoint = "files_fetched"

// StagePointList is every stage point that every pipeline run reaches, in
// the order it reaches them.
var StagePointList = []StagePoint{StagePointAfterStaging, StagePointAfterLoad, StagePointBeforeCommit, StagePointAfterCommit}

// StagePoints is the test-only option of the engine.
type StagePoints struct {
	// Reached is called at each stage point of each pipeline run, on the
	// pipeline run's goroutine: the run stands still until it returns. An
	// error it returns is taken as the failure of what the pipeline run was
	// doing there. At StagePointAfterCommit that is the commit: the error is
	// taken as the answer to a COMMIT that did land.
	//
	// A change of loaded files outside a run (ForgetFiles, AcceptFiles)
	// reaches the two about its commit in the same way, with no run id, and
	// no control session after it.
	Reached func(ctx context.Context, at StagePointReached) error
}

// StagePointReached says which stage point was reached and by what.
type StagePointReached struct {
	Point    StagePoint
	RunID    string
	Pipeline string
	// ControlSession is the SQL Server session id of the pipeline run's
	// control connection: what a test kills from the server.
	ControlSession int
}
