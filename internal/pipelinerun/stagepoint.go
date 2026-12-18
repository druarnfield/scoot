package pipelinerun

// stagePoint is a place in a pipeline run where a build made for the
// crash-safety tests can make it die. In a released build reaching one does
// nothing: the names, and the option that acts on them, exist only under
// the build tag scoot_stagepoints.
type stagePoint int

const (
	afterStaging stagePoint = iota
	afterLoad
	beforeCommit
	afterCommit
)
