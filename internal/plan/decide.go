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
	// Type is the source's type, as a source file writes it; empty is SQL
	// Server.
	Type string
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
	derive := definition.FromSQLServerTable
	if src.Type == project.SourceOracle {
		derive = definition.FromOracleTable
	}
	def, err := derive(src.Columns)
	if err != nil {
		return blocked(engine.BlockRefusedType, "%s has %v", src.Object, err)
	}

	d := decideTarget(in)
	d.Definition = &def
	return d
}

// decideTarget is the part of a decision made from the target alone.
func decideTarget(in Input) Decision {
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
