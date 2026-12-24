package state

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/mssql"
)

// DefinitionEntry is one entry of a target's definition history.
type DefinitionEntry struct {
	// Entry numbers the target's entries from 1.
	Entry int64
	RunID string
	// RecordedAt is when it was written, by SQL Server's clock, in UTC.
	RecordedAt time.Time
	// Unreadable is why the entry cannot be read; nil when it can. Definition
	// is then empty.
	Unreadable error
	Definition definition.HistoryEntry
}

// ReadDefinitionHistory reads a target's definition history, newest first:
// its last entry alone when only is 1, and all of it when only is zero. An
// entry that cannot be read is there and says why. It writes nothing.
func ReadDefinitionHistory(ctx context.Context, r mssql.Executor, project, target string, only int) ([]DefinitionEntry, error) {
	top := ""
	if only > 0 {
		top = fmt.Sprintf("TOP (%d) ", only)
	}
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT %sentry, format, document, run_id, recorded_at FROM %s ORDER BY entry DESC", top, definitionHistoryOf(project, target)))
	if err != nil {
		return nil, err
	}
	var entries []DefinitionEntry
	for _, row := range rows {
		e := DefinitionEntry{Entry: mssql.Int(row[0]), RunID: strings.TrimSpace(mssql.String(row[3])), RecordedAt: mssql.Time(row[4])}
		e.Definition, e.Unreadable = definition.ReadHistoryEntry(mssql.Int(row[1]), mssql.String(row[2]))
		entries = append(entries, e)
	}
	return entries, nil
}

// AddDefinition writes a target's next entry. It is run inside the control
// transaction, under the target's lock, so no other run numbers an entry of
// the target meanwhile.
func AddDefinition(ctx context.Context, r mssql.Executor, project, target, runID string, entry definition.HistoryEntry) error {
	document, err := entry.Document()
	if err != nil {
		return err
	}
	_, err = r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.definition_history (project, target, entry, format, document, run_id, recorded_at)
SELECT %s, %s, COALESCE(MAX(entry), 0) + 1, %d, %s, %s, SYSUTCDATETIME() FROM %s`,
		lit(project), lit(strings.ToLower(target)), definition.HistoryFormat, lit(document), lit(runID), definitionHistoryOf(project, target)))
	return err
}

// definitionHistoryOf is the FROM and WHERE of a target's entries. They are
// always found through the key: a scan would wait for the entry of any other
// target whose control transaction is still open.
func definitionHistoryOf(project, target string) string {
	return fmt.Sprintf("_scoot.definition_history WITH (FORCESEEK) WHERE project = %s AND target = %s", lit(project), lit(strings.ToLower(target)))
}
