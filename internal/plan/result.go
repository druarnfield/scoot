package plan

import (
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
)

// Header is what a plan says of the run it previews.
type Header struct {
	Project, Environment string
	FullRefresh, Reread  bool
	// RereadFrom is the value a reread starts from; empty when none was given.
	RereadFrom string
	// Sweep says a sweep was asked for.
	Sweep bool
	// RunKey is empty when none was given.
	RunKey string
	// StateSchemaExists is false when the environment has no state schema.
	StateSchemaExists bool
}

// Result is the plan of the pipelines the inputs describe, in the order
// given: each one decided by Decide.
func Result(h Header, inputs []Input) engine.PlanResult {
	result := engine.PlanResult{
		Project: h.Project, Environment: h.Environment, FullRefresh: h.FullRefresh, Reread: h.Reread || h.RereadFrom != "",
		Sweep: h.Sweep, StateSchemaExists: h.StateSchemaExists, Pipelines: []engine.PipelinePlan{},
	}
	if h.RunKey != "" {
		result.RunKey = &h.RunKey
	}
	if h.RereadFrom != "" {
		result.RereadFrom = &h.RereadFrom
	}
	for _, in := range inputs {
		entry := Entry(in, Decide(in))
		result.Pipelines = append(result.Pipelines, entry)
		result.Summary.Selected++
		switch entry.Outcome {
		case engine.PlanWouldRun:
			result.Summary.WouldRun++
		case engine.PlanBlocked:
			result.Summary.Blocked++
		case engine.PlanSkipped:
			result.Summary.Skipped++
		}
		result.Summary.Warnings += len(entry.Warnings)
	}
	return result
}

// Entry is a pipeline's part of a plan: its decision as the result says it.
func Entry(in Input, d Decision) engine.PipelinePlan {
	entry := engine.PipelinePlan{
		Pipeline: in.Pipeline, Source: in.Source.Name, SourceType: in.Source.kind(),
		Target: in.Target.Name, Strategy: in.Strategy,
		GroupBy:           spelled(in.GroupBy, d.Definition),
		Key:               spelled(in.Key, d.Definition),
		Outcome:           engine.PlanWouldRun,
		FirstRun:          d.FirstRun,
		CreatesSchema:     d.CreatesSchema,
		DefinitionChanges: []engine.DefinitionChange{},
		Warnings:          []engine.Warning{},
		// What was read is a fact of the plan, whatever was decided from it.
		ValuesStatementRan: in.Source.ValuesStatementRan,
	}
	if entry.GroupBy == nil {
		entry.GroupBy = []string{}
	}
	if entry.Key == nil {
		entry.Key = []string{}
	}
	if len(in.ClusteredIndex) > 0 {
		entry.ClusteredIndex = spelled(in.ClusteredIndex, d.Definition)
	}
	entry.TargetRows = in.Target.Rows
	for _, c := range d.Changes {
		if c.Change == engine.ChangeClusteredIndexChanged {
			// An index change names no column and fills only each side's
			// key; a side with no index is null.
			change := engine.DefinitionChange{Change: c.Change}
			if c.FromIndex != nil {
				change.From = &engine.DefinitionSide{ClusteredIndex: c.FromIndex}
			}
			if c.ToIndex != nil {
				change.To = &engine.DefinitionSide{ClusteredIndex: c.ToIndex}
			}
			entry.DefinitionChanges = append(entry.DefinitionChanges, change)
			continue
		}
		column := c.Column
		entry.DefinitionChanges = append(entry.DefinitionChanges, engine.DefinitionChange{
			Change: c.Change, Column: &column, From: side(c.From), To: side(c.To),
		})
	}
	if d.Skip == nil {
		entry.Files = in.filesResult()
	}
	if d.Skip != nil {
		entry.Outcome = engine.PlanSkipped
		entry.Skip = &engine.Skip{Code: d.Skip.Code, Message: d.Skip.Message}
		return entry
	}
	if d.Block != nil {
		entry.Outcome = engine.PlanBlocked
		entry.Block = &engine.Block{Code: d.Block.Code, Message: d.Block.Message}
		// What a blocked decision warns of says why it is blocked.
		entry.Warnings = append(entry.Warnings, d.Warnings...)
		return entry
	}
	if action := d.Action; !d.ReadsNothing {
		entry.Action = &action
	}
	entry.GrantsLost = d.GrantsLost
	if d.Definition != nil {
		entry.Warnings = append(entry.Warnings, d.Definition.Warnings...)
	}
	entry.Warnings = append(entry.Warnings, d.Warnings...)
	entry.Watermark = d.Watermark.Result()
	entry.Sweep = d.Sweep.Result()
	if d.FirstRun && d.Definition != nil {
		entry.Definition = []engine.DefinitionColumn{}
		for _, c := range d.Definition.Columns {
			entry.Definition = append(entry.Definition, engine.DefinitionColumn{Column: c.Name, Type: c.Type, Nullable: c.Nullable})
		}
	}
	return entry
}

// side is one side of a column's definition change; nil where the side has
// no such column.
func side(c *definition.Column) *engine.DefinitionSide {
	if c == nil {
		return nil
	}
	typ, nullable := c.Type, c.Nullable
	return &engine.DefinitionSide{Type: &typ, Nullable: &nullable}
}

// spelled is the columns a pipeline declares, each in the extract's
// spelling where the extract has it: a declared column matches an extract
// column ignoring case.
func spelled(declared []string, def *definition.Definition) []string {
	if def == nil {
		return definition.Definition{}.Spelled(declared)
	}
	return def.Spelled(declared)
}

// filesResult is the listing and the file set as a plan's document holds
// them; nil when there was no listing. A matching file that is left out is
// counted and not named.
func (in Input) filesResult() *engine.PlanFiles {
	f, set := in.Source.Files, in.FileSet()
	if f == nil {
		return nil
	}
	out := &engine.PlanFiles{
		Listed: int64(f.Listed), Matched: int64(f.Matched), Hidden: int64(f.Hidden), Settling: int64(set.Settling), Loaded: int64(set.Loaded),
		Fetched: engine.PlanFetched{
			Files: int64(set.Hashed + set.Compared), Bytes: set.HashedBytes + set.ComparedBytes,
			Compared: int64(set.Compared), Hashed: int64(set.Hashed),
		},
		FileSet: []engine.PlanFile{},
	}
	for _, file := range set.Read {
		if set.Compared > 0 && file.SHA256 != "" {
			// Hashed to see whether it changed and then compared with the
			// others: one file, fetched once.
			out.Fetched.Files, out.Fetched.Bytes = out.Fetched.Files-1, out.Fetched.Bytes-file.Size
		}
		parts := map[string]string{}
		for i, name := range f.Parts {
			parts[name] = file.NameParts[i]
		}
		out.FileSet = append(out.FileSet, engine.PlanFile{Name: file.Name, Reason: file.Reason, NameParts: parts})
	}
	return out
}
