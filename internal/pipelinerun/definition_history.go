package pipelinerun

import (
	"context"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/state"
)

// lastDefinition is the last entry of the target's definition history; nil
// when it has none, and when the last one cannot be read, which is a warning:
// the history only informs, so it never stops a load. The target's lock is
// held, so nothing adds an entry after it but this pipeline run.
//
// It is read on a connection of its own, before the target is changed: a
// statement that fails in the control transaction ends that transaction.
func (r *run) lastDefinition(ctx context.Context) *definition.HistoryEntry {
	entries, err := state.ReadDefinitionHistory(ctx, state.WithLockWait(r.Environment, r.LockWait), r.Project, r.Target.Key(), 1)
	if err == nil && len(entries) == 0 {
		return nil
	}
	if err == nil {
		err = entries[0].Unreadable
	}
	if err != nil {
		// A run that is being cancelled could not read it for that reason,
		// and records nothing.
		if ctx.Err() == nil {
			r.warn("the last entry of the definition history of %s could not be read; if this pipeline run succeeds it records a new one, which is not shown as a change: %v", r.Target, err)
		}
		return nil
	}
	return &entries[0].Definition
}

// recordDefinition writes the definition the target now has as an entry of
// its definition history, when it differs from the last one. It is run inside
// the control transaction.
func (r *run) recordDefinition(ctx context.Context, control *mssql.Tx, last *definition.HistoryEntry, now definition.HistoryEntry) error {
	if last != nil && len(definition.CompareHistory(*last, now)) == 0 {
		return nil
	}
	return state.AddDefinition(ctx, control, r.Project, r.Target.Key(), r.RunID, now)
}

// definitionAfter is the definition the target has once this pipeline run has
// changed it: worked out, because reading table metadata in the control
// transaction, after its own DDL, deadlocks with other pipeline runs.
//
// before is the target as it was found, how the way the load table reaches it
// and loaded the load table's definition. moves is false when the extract was
// empty and the target is left as it is: a definition change that waits for
// rows is then no part of it. The source types are always those just read,
// which KeepSourceTypes corrects for a column the extract did not say.
func definitionAfter(before plan.Target, decision plan.Decision, how engine.Action, loaded definition.Definition, moves bool) definition.HistoryEntry {
	if !how.InPlace() {
		// The load table became the target, or one just like it.
		return definition.ForHistory(loaded, loaded.Spelled(decision.ClusteredIndex))
	}
	after := definition.Definition{DefaultCollation: loaded.DefaultCollation}
	for _, c := range before.Columns {
		if at := loaded.Find(c.Name); at >= 0 {
			c.SourceType = loaded.Columns[at].SourceType
		}
		after.Columns = append(after.Columns, c)
	}
	if !moves {
		var key []string
		if before.ClusteredIndex != nil {
			key = append([]string{}, before.ClusteredIndex.Columns...)
		}
		return definition.ForHistory(after, key)
	}
	for _, c := range decision.Changes {
		if c.Change == engine.ChangeColumnAdded {
			after.Columns = append(after.Columns, *c.To)
		}
	}
	return definition.ForHistory(after, after.Spelled(decision.ClusteredIndex))
}
