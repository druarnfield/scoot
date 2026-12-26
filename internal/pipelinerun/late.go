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
// run that does not count them: one whose read did not start an overlap below
// the recorded watermark has read nothing below it, or every row.
type lateRows struct {
	from *plan.Watermark
	// below is a column of the staged extract and of the load table that holds
	// the watermark column's value where that is below the recorded watermark,
	// and typ its type in the load table; both empty when no row is below it.
	below, typ string
	// rows is how many rows were late, and furthest how far below the recorded
	// watermark the furthest was; nil when there was none.
	rows     int64
	furthest *big.Rat
}

// decimalType is a DuckDB decimal, with its scale.
var decimalType = regexp.MustCompile(`^DECIMAL\(\d+,(\d+)\)$`)

// rowsBelow finds the rows of a staged extract that are below the recorded
// watermark. Those are the late ones and those the overlap read again, which
// only the target can tell apart. It is called before the check converts the
// extract: a column override can round the value, or give it a type of another
// order.
func (r *run) rowsBelow(ctx context.Context, stage string, def definition.Definition, w *plan.Watermark) (*lateRows, error) {
	if w == nil || w.Reason != engine.ReadFromRecord || w.Overlap == (source.Overlap{}) {
		return nil, nil
	}
	late := &lateRows{from: w}
	value, err := stagedValue(ctx, r.DB, stage, w.Column, w.Family)
	if err != nil {
		return nil, err
	}
	staged, typ := "TIMESTAMP", "datetime2(6)"
	if w.Family == source.FamilyNumber {
		scale, err := stagedScale(ctx, r.DB, stage, value)
		if err != nil {
			return nil, err
		}
		staged = "DECIMAL(38," + scale + ")"
		typ = "decimal(38," + scale + ")"
	}
	below := "scoot_below"
	for def.Find(below) >= 0 {
		below += "_"
	}
	table, column := sqltext.DuckName(stage), sqltext.DuckName(below)
	if _, err := execStaged(ctx, r.DB, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, staged)); err != nil {
		return nil, err
	}
	// A recorded number the present type cannot hold is no value: nothing is
	// below it then.
	done, err := execStaged(ctx, r.DB, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %[3]s < TRY_CAST(%s AS %s)",
		table, column, value, sqltext.String(*w.Record.Value), staged))
	if err != nil {
		return nil, err
	}
	n, err := done.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n > 0 {
		late.below, late.typ = below, typ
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
	if l.rows = mssql.Int(rows[0][0]); l.rows > 0 {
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
// overlap: one later still would have been missed, and nothing else says so.
func (r *run) warnOfLateRows(l *lateRows) {
	if l == nil || l.furthest == nil || !l.from.Overlap.NearsEnd(l.furthest) {
		return
	}
	_, furthest := l.recorded()
	r.warn("a row arrived %s below the watermark on %s, which is over three quarters of the overlap of %s: a row later than the overlap is missed, and nothing says so; give a wider overlap",
		numtext.Behind(*furthest, *l.from.Record.Value), l.from.Column.Name, l.from.Overlap)
}
