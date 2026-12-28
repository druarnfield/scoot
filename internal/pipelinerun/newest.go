package pipelinerun

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// newestRow is how a merge that keeps the newest row of each key tells which
// that is. It is nil for a pipeline that does not.
type newestRow struct {
	// column is the watermark column, whose greatest value is the newest.
	column string
	// rank is a column of the staged extract and of the load table that holds
	// each row's place in the order of the watermark's values; empty where the
	// load table's watermark column has that order itself.
	rank string
	// ahead is the rows of the extract dated more than a day ahead, which
	// fail the check: nil when there are none.
	ahead *definition.Violation
}

// ofTheName says a column is a name part, of the file pattern or of the sheet
// pattern.
func (r *run) ofTheName(column string) bool {
	is := func(part string) bool { return strings.EqualFold(part, column) }
	return slices.ContainsFunc(r.Pipeline.NameParts(), is) || slices.ContainsFunc(r.Pipeline.SheetParts(), is)
}

// newestBy settles that for one staged extract. It is called before the check
// converts the extract: a column override can round two values of the watermark
// to one, or give the column a type of another order, text for one. The rows
// of such a column are ranked by the source's value, in a column of their own.
//
// A row dated far ahead would be the newest of its key on every run, and the
// real changes to the key would be left out. Those rows are counted here, by
// the source's value too, for the check to report.
func (r *run) newestBy(ctx context.Context, stage string, def definition.Definition, w *plan.Watermark) (*newestRow, error) {
	if w == nil || r.Pipeline.File.DuplicateKeys != project.DuplicatesNewest {
		return nil, nil
	}
	n := &newestRow{column: w.Column.Name}
	at := def.Find(n.column)
	if at < 0 {
		return n, nil
	}
	declared := def.Columns[at].Declared != nil
	if !declared && w.Family != source.FamilyDatetime {
		return n, nil
	}
	value, err := stagedValue(ctx, r.DB, stage, w.Column, w.Family)
	if err != nil {
		return nil, err
	}
	// A date in a file's name is no clock's reading: a file named for a day
	// still to come, a forecast or a period's end, is an ordinary file, and
	// a merge over files starts no read from the watermark.
	if w.Family == source.FamilyDatetime && !r.ofTheName(n.column) {
		c := def.Columns[at]
		found, err := offended(ctx, r.DB, stage, []definition.Check{{
			Column: c.Name, Type: c.Written(), Kind: definition.CheckWatermarkAhead,
			Offends: pastLimit(value, r.aheadLimit()),
			// As the source gave it; a sign or a space leads Oracle's text.
			Shows: "ltrim(CAST(" + sqltext.DuckName(w.Column.Name) + " AS VARCHAR))",
		}})
		if err != nil {
			return nil, err
		}
		if len(found) > 0 {
			n.ahead = &found[0]
		}
	}
	if !declared {
		return n, nil
	}
	n.rank = "scoot_rank"
	for def.Find(n.rank) >= 0 {
		n.rank += "_"
	}
	table, rank := sqltext.DuckName(stage), sqltext.DuckName(n.rank)
	for _, statement := range []string{
		fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s BIGINT", table, rank),
		fmt.Sprintf("UPDATE %s AS s SET %s = o.place FROM (SELECT rowid AS id, dense_rank() OVER (ORDER BY %s) AS place FROM %[1]s) AS o WHERE s.rowid = o.id", table, rank, value),
	} {
		if _, err := execStaged(ctx, r.DB, statement); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// watermark is the watermark column, and empty for a pipeline that does not
// keep the newest row.
func (n *newestRow) watermark() string {
	if n == nil {
		return ""
	}
	return n.column
}

// farAhead is what the check is to report of rows dated far ahead.
func (n *newestRow) farAhead() []definition.Violation {
	if n == nil || n.ahead == nil {
		return nil
	}
	return []definition.Violation{*n.ahead}
}

// ranked is the load table's definition, and the extract column that fills
// each of its columns, with the rank where there is one.
func (n *newestRow) ranked(def definition.Definition, extractNames []string) (definition.Definition, []string) {
	if n == nil || n.rank == "" {
		return def, extractNames
	}
	def.Columns = append(append([]definition.Column{}, def.Columns...), definition.Column{Name: n.rank, Type: "bigint"})
	return def, append(append([]string{}, extractNames...), n.rank)
}

// by is the column of the load table whose greatest value is the newest row.
// def is that table's definition, with the rank where there is one.
func (n *newestRow) by(def definition.Definition) string {
	if n.rank != "" {
		return n.rank
	}
	return def.Spelled([]string{n.column})[0]
}

// keepNewest leaves in a filled table, the load table or the key table of a
// sweep, the newest row of each key, and every row that ties for it, and
// returns how many it deleted. The server is asked, because only it compares
// keys as the target does. The rank then goes: the load table may become the
// target.
func (r *run) keepNewest(ctx context.Context, in filling, key []string, n *newestRow) (int64, *failure) {
	older, err := r.Environment.Exec(ctx, definition.KeepNewest(in.table, key, n.by(in.def)))
	if err == nil && n.rank != "" {
		_, err = r.Environment.Exec(ctx, definition.DropColumn(in.table, n.rank))
	}
	if err != nil {
		return 0, failWith(engine.FailLoadFailed, err, "could not leave only the newest row of each key in %s %s", in.called, in.table)
	}
	return older, nil
}

// dropOlderThanTarget deletes from the filled load table of a merge over data
// files every row of which the target holds a newer one, and returns how many
// went. Loaded files limit what such a merge reads, and nothing says that a
// file read now is newer than those read before it: one that arrives late
// would put old values back (ADR 0022). A row as new as the target's stays,
// so a corrected file corrects its rows.
//
// The load table holds one row for each key by now, and no rank: the two
// tables' watermark columns are of one type, and are compared as they are.
// The target is only read, on a connection of its own that waits for a lock
// as long as the control transaction does.
func (r *run) dropOlderThanTarget(ctx context.Context, load definition.Table, def definition.Definition, key []string, n *newestRow) (int64, *failure) {
	watermark := def.Spelled([]string{n.column})[0]
	dropped, err := func() (int64, error) {
		tx, err := r.Environment.Begin(ctx)
		if err != nil {
			return 0, err
		}
		defer tx.Rollback()
		if err := tx.SetLockTimeout(ctx, r.LockWait); err != nil {
			return 0, err
		}
		rows, err := tx.Exec(ctx, definition.DeleteOlderThanTarget(r.Target, load, key, watermark))
		if err != nil {
			return 0, err
		}
		return rows, tx.Commit(ctx)
	}()
	if err != nil {
		return 0, failWith(engine.FailLoadFailed, err, "could not drop from the load table %s the rows of which %s holds a newer one", load, r.Target)
	}
	return dropped, nil
}
