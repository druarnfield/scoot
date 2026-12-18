package plan

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// Source is what is known of what a pipeline reads: its columns, or why
// there are none.
type Source struct {
	// Name is the source's name.
	Name string
	// Object is what the pipeline reads from it, as the pipeline writes it.
	Object string
	// Unreachable is the error of a source that could not be connected to;
	// empty when it connected.
	Unreachable string
	// MetadataError is the error of a source that connected and whose
	// metadata could not be read; empty when it was read.
	MetadataError string
	// Columns are the extract's columns, in the extract's order.
	Columns []source.Column
}

// Target is what is known of a pipeline's target before a run touches it.
type Target struct {
	// Name is the target as one three-part name.
	Name string
	// DatabaseExists, SchemaExists and TableExists say what the instance
	// holds.
	DatabaseExists, SchemaExists, TableExists bool
	// Managed says the state schema records the target as scoot's own.
	Managed bool
	// Columns are the table's columns as it stands, from its own metadata;
	// nil when there is no table.
	Columns []source.Column
	// Rows is the table's row count, from table metadata.
	Rows int64
}

// Input is what a decision is made from: the pipeline as its file declares
// it, the environment's settings, and what the source, the instance and the
// state schema say. Nothing in it is a source row.
type Input struct {
	// Pipeline is the pipeline's name.
	Pipeline string
	Strategy string
	// GroupBy and ClusteredIndex are the columns as the pipeline declares
	// them; nil when it declares none.
	GroupBy        []string
	ClusteredIndex []string
	// CreateSchemas is the environment's create_schemas.
	CreateSchemas bool
	Source        Source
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
	// FirstRun says the run would create the target.
	FirstRun bool
	// CreatesSchema says the run would create the target's schema.
	CreatesSchema bool
	// Definition is the target definition derived from the source's
	// columns; nil when it could not be derived.
	Definition *definition.Definition
	// Live is the definition the target's table has now; nil when there is
	// no managed table to compare with.
	Live *definition.Definition
	// Changes are the differences between Live and Definition that the run
	// would apply.
	Changes []definition.Change
	// GrantsLost says the run would replace a table that exists, losing the
	// grants made directly on it.
	GrantsLost bool
	// TargetRows is the target's row count before the run, from table
	// metadata; nil when there is no managed table to count.
	TargetRows *int64
	Block      *Block
}

// Decide turns what is known of a pipeline, its source and its target into
// the action a run takes, or the block that stops it.
func Decide(in Input) Decision {
	// The source first: without its columns there is no definition.
	src := in.Source
	switch {
	case src.Unreachable != "":
		return blocked(engine.BlockSourceUnreachable,
			"the source %s could not be connected to: %s; check its connection values and that it is up", src.Name, src.Unreachable)
	case src.MetadataError != "":
		return blocked(engine.BlockSourceMetadataFailed,
			"the columns of %s could not be read from the source %s: %s", src.Object, src.Name, src.MetadataError)
	}
	def, err := definition.FromSQLServerTable(src.Columns)
	if err != nil {
		return blocked(engine.BlockRefusedType, "%s has %v", src.Object, err)
	}

	d := decideTarget(in, def)
	d.Definition = &def
	return d
}

// decideTarget is the part of a decision made from the target and the
// definition derived for it.
func decideTarget(in Input, def definition.Definition) Decision {
	t := in.Target
	switch {
	case !t.DatabaseExists:
		return blocked(engine.BlockMissingDatabase,
			"the database of %s does not exist, and scoot never creates one: create it, or correct the target", t.Name)
	case t.TableExists && !t.Managed:
		return blocked(engine.BlockTargetNotManaged,
			"%s exists and scoot has no record of creating it; scoot writes only to targets it created: drop or rename the table, or give the pipeline another target", t.Name)
	case !t.SchemaExists && !in.CreateSchemas:
		return blocked(engine.BlockMissingSchema,
			"the schema of %s does not exist and the environment's create_schemas is false: create the schema, or set create_schemas to true", t.Name)
	case !t.TableExists:
		// A first run is the same under every strategy.
		return Decision{Action: engine.ActionCreateTable, FirstRun: true, CreatesSchema: !t.SchemaExists}
	}
	// A managed target that exists: the derived definition is compared with
	// the table as it stands, not with a record of it.
	live := definition.FromLiveTable(t.Columns)
	rows := t.Rows
	d := Decision{Live: &live, TargetRows: &rows}
	switch in.Strategy {
	case project.StrategyAppend:
		d.Action = engine.ActionInsert
		return d
	case project.StrategyGroupReplace:
		d.Action = engine.ActionReplaceGroups
		return d
	}
	// Full applies every change, by replacing the table; with none the
	// table keeps its identity.
	d.Changes = definition.Changes(live, def)
	if len(d.Changes) == 0 {
		d.Action = engine.ActionTruncateAndSwitch
		return d
	}
	d.Action, d.GrantsLost = engine.ActionReplaceTable, true
	return d
}

func blocked(code engine.PipelineErrorCode, format string, args ...any) Decision {
	return Decision{Block: &Block{Code: code, Message: fmt.Sprintf(format, args...)}}
}
