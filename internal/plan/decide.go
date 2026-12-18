package plan

import (
	"fmt"
	"strconv"
	"strings"
	"time"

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
	// Columns are the live table's columns, each type as a definition
	// writes it; nil unless the table exists and is a managed target.
	Columns []definition.Column
	// Rows is the table's row count, from table metadata; nil unless the
	// table exists and is a managed target.
	Rows *int64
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
	// Succeeded is the pipeline's earlier success under the run's run key;
	// nil when the run has no key or the pipeline has not succeeded under
	// it. When it is set nothing else of the pipeline need be known.
	Succeeded *EarlierSuccess
}

// EarlierSuccess is a pipeline run that succeeded in an earlier run of the
// same project and environment under the same run key.
type EarlierSuccess struct {
	RunKey string
	// RunID is the earlier run and At when the pipeline run succeeded.
	RunID string
	At    time.Time
}

// Skip says why a run leaves a pipeline alone.
type Skip struct {
	Code    engine.SkipCode
	Message string
}

// Block says why a pipeline cannot run.
type Block struct {
	Code    engine.PipelineErrorCode
	Message string
}

// Decision is what a run would do to one target. Plan shows it and Run does
// it: nothing else decides an action, a block or a skip.
type Decision struct {
	// Action is empty when the pipeline is blocked or skipped.
	Action engine.Action
	// FirstRun says the run would create the target.
	FirstRun bool
	// CreatesSchema says the run would create the target's schema.
	CreatesSchema bool
	// Definition is the target definition derived from the source's
	// columns; nil when it could not be derived.
	Definition *definition.Definition
	// Changes are the differences between the derived definition and the
	// live table, whether the run applies them or is blocked by them; empty
	// on a first run.
	Changes []definition.Change
	Block   *Block
	// Skip is set when the run skips the pipeline: nothing of its source or
	// its target is looked at.
	Skip *Skip
}

// Decide turns what is known of a pipeline, its source and its target into
// the action a run takes, or the block that stops it.
func Decide(in Input) Decision {
	// A pipeline that already succeeded under the run key is skipped before
	// anything of it is read: a retry redoes only what did not succeed.
	if e := in.Succeeded; e != nil {
		return Decision{Skip: &Skip{Code: engine.SkipRunKey, Message: fmt.Sprintf(
			"already succeeded in run %s at %s under the run key %q", e.RunID, e.At.UTC().Format("2006-01-02T15:04:05Z"), e.RunKey)}}
	}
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

// decideTarget is the part of a decision made from the target, given the
// definition the source's columns derive.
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
	switch in.Strategy {
	case project.StrategyAppend:
		return inPlace(in, def, engine.ActionInsert)
	case project.StrategyGroupReplace:
		return inPlace(in, def, engine.ActionReplaceGroups)
	}
	return Decision{Action: engine.ActionTruncateAndSwitch}
}

// inPlace decides a later run of a strategy that changes its target in
// place: append and group replace. A column the extract gained is added to
// the table; any other definition change needs the table replaced, which
// only --full-refresh does.
func inPlace(in Input, def definition.Definition, action engine.Action) Decision {
	changes := definition.Compare(definition.Definition{Columns: in.Target.Columns}, def)
	var needs []string
	for _, c := range changes {
		switch c.Change {
		case engine.ChangeColumnRemoved:
			needs = append(needs, fmt.Sprintf("column %s (%s) was removed from the extract", c.Column, c.From.Written()))
		case engine.ChangeTypeChanged, engine.ChangeNullabilityChanged:
			needs = append(needs, fmt.Sprintf("column %s changed from %s to %s", c.Column, c.From.Written(), c.To.Written()))
		}
	}
	if needs == nil {
		return Decision{Action: action, Changes: changes}
	}
	discards := "which discards the rows it holds"
	if in.Target.Rows != nil {
		discards = "which discards the " + rows(*in.Target.Rows) + " it holds"
	}
	d := blocked(engine.BlockDefinitionChangeNeedsFullRefresh,
		"the definition of %s changed in a way %s cannot apply in place: %s; run with --full-refresh to replace the table, %s and loads the current extract",
		in.Target.Name, strategyWords[in.Strategy], strings.Join(needs, "; "), discards)
	d.Changes = changes
	return d
}

var strategyWords = map[string]string{
	project.StrategyAppend:       "an append pipeline",
	project.StrategyGroupReplace: "a group replace pipeline",
}

// rows is a row count in words: 1 row, 1,234,567 rows.
func rows(n int64) string {
	if n == 1 {
		return "1 row"
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String() + " rows"
}

func blocked(code engine.PipelineErrorCode, format string, args ...any) Decision {
	return Decision{Block: &Block{Code: code, Message: fmt.Sprintf(format, args...)}}
}
