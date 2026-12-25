package state

import (
	"context"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
)

// The kinds of load state held as documents in _scoot.load_state. The
// strategy, the grouping columns and the merge key are load state too, and
// are columns of _scoot.targets.
const kindWatermark = "watermark"

// ReadLoadState reads the load state a target has: its recorded watermark, nil
// when it has none. A record this engine cannot read is no error of the
// environment: damage says which and why, and the watermark is nil. That is a
// record of a kind it does not know, as well as a known one in a format it
// does not know or whose document is not of its format. It writes nothing.
func ReadLoadState(ctx context.Context, r mssql.Executor, project, target string) (w *source.Watermark, damage string, err error) {
	rows, err := r.Query(ctx, "SELECT kind, format, document FROM "+loadStateOf(project, target)+" ORDER BY kind")
	if err != nil {
		return nil, "", err
	}
	var damaged []string
	for _, row := range rows {
		kind := mssql.String(row[0])
		if kind != kindWatermark {
			damaged = append(damaged, fmt.Sprintf("it has a record of the kind %q, which this engine does not know", kind))
			continue
		}
		read, unreadable := source.ReadWatermark(mssql.Int(row[1]), mssql.String(row[2]))
		if unreadable != nil {
			damaged = append(damaged, "its watermark cannot be read: "+unreadable.Error())
			continue
		}
		w = &read
	}
	if damaged != nil {
		return nil, strings.Join(damaged, "; "), nil
	}
	return w, "", nil
}

// ReplaceLoadState leaves a target with only the load state a successful
// pipeline run vouches for: the watermark, or none when it is nil. Whatever
// else is recorded for the target goes, whatever its kind. It is run inside
// the control transaction, under the target's lock and after HoldVersion.
func ReplaceLoadState(ctx context.Context, r mssql.Executor, project, target, pipeline, runID string, w *source.Watermark) error {
	// A DELETE takes no FORCESEEK: the key's index is named, which is then
	// sought in.
	if _, err := r.Exec(ctx, fmt.Sprintf("DELETE s FROM _scoot.load_state AS s WITH (INDEX (pk_scoot_load_state)) WHERE s.project = %s AND s.target = %s",
		lit(project), lit(strings.ToLower(target)))); err != nil {
		return err
	}
	if w == nil {
		return nil
	}
	document, err := w.Document()
	if err != nil {
		return err
	}
	_, err = r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at)
VALUES (%s, %s, %s, %d, %s, %s, %s, SYSUTCDATETIME())`,
		lit(project), lit(strings.ToLower(target)), lit(kindWatermark), source.WatermarkFormat, lit(document), lit(pipeline), lit(runID)))
	return err
}

// loadStateOf is the FROM and WHERE of a target's load state, always found
// through the key, for the reason definitionHistoryOf gives.
func loadStateOf(project, target string) string {
	return fmt.Sprintf("_scoot.load_state WITH (FORCESEEK) WHERE project = %s AND target = %s", lit(project), lit(strings.ToLower(target)))
}
