package local

import (
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/state"
)

// definitionHistory is a target's entries, newest first, as Status shows
// them: each compared with the one before it where both can be read.
func definitionHistory(entries []state.DefinitionEntry) []engine.DefinitionEntry {
	out := []engine.DefinitionEntry{}
	for i, e := range entries {
		shown := engine.DefinitionEntry{
			Entry: e.Entry, RunID: e.RunID, RecordedAt: rfc3339(e.RecordedAt),
			Columns: []engine.DefinitionEntryColumn{}, Changes: []engine.DefinitionEntryChange{},
		}
		if e.Unreadable != nil {
			why := e.Unreadable.Error()
			shown.Unreadable = &why
			out = append(out, shown)
			continue
		}
		shown.ClusteredIndex = e.Definition.ClusteredIndex
		for _, c := range e.Definition.Columns {
			shown.Columns = append(shown.Columns, engine.DefinitionEntryColumn{
				Column: c.Name, Type: c.FullType(), Nullable: c.Nullable, SourceType: sourceType(c),
			})
		}
		if i+1 < len(entries) && entries[i+1].Unreadable == nil {
			before := entries[i+1]
			shown.ComparedWith = &before.Entry
			for _, c := range definition.CompareHistory(before.Definition, e.Definition) {
				shown.Changes = append(shown.Changes, entryChange(c))
			}
		}
		out = append(out, shown)
	}
	return out
}

func entryChange(c definition.HistoryChange) engine.DefinitionEntryChange {
	if c.Change == engine.ChangeClusteredIndexChanged {
		index := func(key []string) *engine.DefinitionEntrySide {
			if key == nil {
				return nil
			}
			return &engine.DefinitionEntrySide{ClusteredIndex: key}
		}
		return engine.DefinitionEntryChange{Change: c.Change, From: index(c.FromIndex), To: index(c.ToIndex)}
	}
	column := func(c *definition.HistoryColumn) *engine.DefinitionEntrySide {
		if c == nil {
			return nil
		}
		typ := c.FullType()
		return &engine.DefinitionEntrySide{Type: &typ, Nullable: &c.Nullable, SourceType: sourceType(*c)}
	}
	return engine.DefinitionEntryChange{Change: c.Change, Column: &c.Column, From: column(c.From), To: column(c.To)}
}

// sourceType is a column's source type; nil when the source declares none.
func sourceType(c definition.HistoryColumn) *string {
	if c.SourceType == "" {
		return nil
	}
	return &c.SourceType
}
