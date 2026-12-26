package pipelinerun

import (
	"context"
	"fmt"
	"math/big"
	"regexp"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// lateRows is how late the rows of one extract were. It is nil for a pipeline
// run that does not count them: one that did not go on from the recorded
// watermark has read every row, and one that did, with no overlap and no
// sweep, has read nothing below it.
type lateRows struct {
	from *plan.Watermark
	// swept says a sweep looked for every late row there is.
	swept bool
	// below is a column of the staged extract and of the load table that holds
	// the watermark column's value where that is below the recorded watermark,
	// and typ its type in the load table; both empty when no row is below it.
	below, typ string
	// rows is how many rows were late, and furthest how far below the recorded
	// watermark the furthest was; nil when there was none, and for a
	// rowversion.
	rows     int64
	furthest *big.Rat
}

// decimalType is a DuckDB decimal, with its scale.
var decimalType = regexp.MustCompile(`^DECIMAL\(\d+,(\d+)\)$`)

// rowsBelow finds the rows of a staged extract that are below the recorded
// watermark. Those are the late ones and those the overlap or a range of a
// sweep read again, which only the target can tell apart. It is called before
// the check converts the extract: a column override can round the value, or
// give it a type of another order. swept says a sweep compared the pipeline.
func (r *run) rowsBelow(ctx context.Context, stage string, def definition.Definition, w *plan.Watermark, swept bool) (*lateRows, error) {
	if w == nil || w.Reason != engine.ReadFromRecord || !swept && w.Overlap == (source.Overlap{}) {
		return nil, nil
	}
	late := &lateRows{from: w, swept: swept}
	// Held as a sweep holds the values below the start of the read, with the
	// recorded value in the start's place.
	recorded := *w
	recorded.From = w.Record.Value
	b, err := r.belowStart(ctx, stage, &recorded)
	if err != nil {
		return nil, err
	}
	below := "scoot_below"
	for def.Find(below) >= 0 {
		below += "_"
	}
	table, column := sqltext.DuckName(stage), sqltext.DuckName(below)
	if _, err := execStaged(ctx, r.DB, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, b.staged)); err != nil {
		return nil, err
	}
	done, err := execStaged(ctx, r.DB, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %[3]s < %s", table, column, b.value, b.start))
	if err != nil {
		return nil, err
	}
	n, err := done.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n > 0 {
		late.below, late.typ = below, b.typ
	}
	return late, nil
}

// stagedScale is the scale of a number in a staged extract: 0 for a whole
// one, and for an extract with no row.
func stagedScale(ctx context.Context, db stagedDB, stage, value string) (string, error) {
	rows, err := queryStaged(ctx, db, fmt.Sprintf("SELECT typeof(%s) FROM %s LIMIT 1", value, sqltext.DuckName(stage)))
	if err != nil {
		return "", err
	}
	defer rows.Close()
	scale := "0"
	for rows.Next() {
		var typ string
		if err := rows.Scan(&typ); err != nil {
			return "", err
		}
		if parts := decimalType.FindStringSubmatch(typ); parts != nil {
			scale = parts[1]
		}
	}
	return scale, rows.Err()
}

// loaded is the load table's definition, and the extract column that fills
// each of its columns, with the value below the watermark where a row has one.
// The column stays in the load table, which such a run never makes the target.
func (l *lateRows) loaded(def definition.Definition, extractNames []string) (definition.Definition, []string) {
	if l == nil || l.below == "" {
		return def, extractNames
	}
	def.Columns = append(append([]definition.Column{}, def.Columns...), definition.Column{Name: l.below, Type: l.typ, Nullable: true})
	return def, append(append([]string{}, extractNames...), l.below)
}

// countLate counts the late rows of the filled load table: those below the
// recorded watermark that the target does not hold with the same key and the
// same watermark value. It reads the target in the control transaction, under
// the target's lock and the lock wait.
func (r *run) countLate(ctx context.Context, control *mssql.Tx, load definition.Table, def definition.Definition, key []string, l *lateRows) *failure {
	if l == nil || l.below == "" {
		return nil
	}
	watermark := def.Spelled([]string{l.from.Column.Name})[0]
	rows, err := control.Query(ctx, definition.LateRows(r.Target, load, key, watermark, l.below, l.typ))
	if err != nil {
		return r.applyFailure(err, "could not tell the late rows of the extract from those %s holds", r.Target)
	}
	if l.rows = mssql.Int(rows[0][0]); l.rows > 0 && l.from.Family != source.FamilyRowversion {
		l.furthest = source.Behind(l.from.Family, *l.from.Record.Value, mssql.String(rows[0][1]))
	}
	return nil
}

// recorded is the count and the furthest as a pipeline run records them.
func (l *lateRows) recorded() (rows *int64, furthest *float64) {
	if l == nil {
		return nil, nil
	}
	if l.furthest != nil {
		by, _ := l.furthest.Float64()
		furthest = &by
	}
	return &l.rows, furthest
}

// warnOfLateRows warns when the furthest late row came close to the end of the
// overlap: others may have been later still, and only a sweep reads those. A
// sweep gives no such warning: its advice is to sweep.
func (r *run) warnOfLateRows(l *lateRows) {
	if l == nil || l.swept || l.furthest == nil || !l.from.Overlap.NearsEnd(l.furthest) {
		return
	}
	_, furthest := l.recorded()
	r.warn("a row arrived %s below the watermark on %s, which is over three quarters of the overlap of %s: others may have been later still, and no ordinary run reads those: a run with --sweep looks for them, and a wider overlap catches the next ones",
		numtext.Behind(*furthest, *l.from.Record.Value), l.from.Column.Name, l.from.Overlap)
}
