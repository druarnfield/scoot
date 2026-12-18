package plan

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
)

// Target is what is known of a pipeline's target before a run touches it.
type Target struct {
	// Name is the target as one three-part name.
	Name string
	// DatabaseExists, SchemaExists and TableExists say what the instance
	// holds.
	DatabaseExists, SchemaExists, TableExists bool
	// Managed says the state schema records the target as scoot's own.
	Managed bool
}

// Input is what a decision is made from.
type Input struct {
	Strategy string
	// CreateSchemas is the environment's create_schemas.
	CreateSchemas bool
	Target        Target
}

// Block says why a pipeline cannot run.
type Block struct {
	Code    engine.PipelineErrorCode
	Message string
}

// Decision is what a run would do to one target. Plan shows it and Run does
// it: nothing else decides an action or a block.
type Decision struct {
	// Action is empty when the pipeline is blocked.
	Action engine.Action
	// FirstRun says the target does not exist yet.
	FirstRun bool
	// CreatesSchema says the run would create the target's schema.
	CreatesSchema bool
	Block         *Block
}

// Decide turns what is known of a pipeline and its target into the action a
// run takes, or the block that stops it.
func Decide(in Input) Decision {
	t := in.Target
	switch {
	case !t.DatabaseExists:
		return blocked(engine.BlockMissingDatabase,
			"the database of %s does not exist, and scoot never creates one", t.Name)
	case t.TableExists && !t.Managed:
		return blocked(engine.BlockTargetNotManaged,
			"%s exists and scoot has no record of creating it; scoot writes only to targets it created", t.Name)
	case !t.SchemaExists && !in.CreateSchemas:
		return blocked(engine.BlockMissingSchema,
			"the schema of %s does not exist and the environment's create_schemas is false", t.Name)
	case !t.TableExists:
		// A first run is the same under every strategy.
		return Decision{Action: engine.ActionCreateTable, FirstRun: true, CreatesSchema: !t.SchemaExists}
	}
	switch in.Strategy {
	case project.StrategyAppend:
		return Decision{Action: engine.ActionInsert}
	case project.StrategyGroupReplace:
		return Decision{Action: engine.ActionReplaceGroups}
	}
	return Decision{Action: engine.ActionTruncateAndSwitch}
}

func blocked(code engine.PipelineErrorCode, format string, args ...any) Decision {
	return Decision{Block: &Block{Code: code, Message: fmt.Sprintf(format, args...)}}
}
