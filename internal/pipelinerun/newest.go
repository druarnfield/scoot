package pipelinerun

import (
	"context"
	"fmt"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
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
}

// newestBy settles that for one staged extract. It is called before the check
// converts the extract: a column override can round two values of the watermark
// to one, or give the column a type of another order, text for one. The rows
// of such a column are ranked by the source's value, in a column of their own.
func (r *run) newestBy(ctx context.Context, stage string, def definition.Definition, w *plan.Watermark) (*newestRow, error) {
	if w == nil || r.Pipeline.File.DuplicateKeys != project.DuplicatesNewest {
		return nil, nil
	}
	n := &newestRow{column: w.Column.Name}
	if at := def.Find(n.column); at < 0 || def.Columns[at].Declared == nil {
		return n, nil
	}
	value, err := stagedValue(ctx, r.DB, stage, w.Column, w.Family)
	if err != nil {
		return nil, err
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

// keepNewest leaves in the filled load table the newest row of each key, and
// every row that ties for it, and returns how many it deleted. The server is
// asked, because only it compares keys as the target does. The rank then goes:
// the load table may become the target.
func (r *run) keepNewest(ctx context.Context, load definition.Table, def definition.Definition, key []string, n *newestRow) (int64, *failure) {
	older, err := r.Environment.Exec(ctx, definition.KeepNewest(load, key, n.by(def)))
	if err == nil && n.rank != "" {
		_, err = r.Environment.Exec(ctx, definition.DropColumn(load, n.rank))
	}
	if err != nil {
		return 0, failWith(engine.FailLoadFailed, err, "could not leave only the newest row of each key in the load table %s", load)
	}
	return older, nil
}
