package pipelinerun

// PROTOTYPE (#258): throwaway.

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
)

// mergeWatermark is the watermark a merge records: the greatest value among
// the rows it extracted that is not in the future. Rows with none, or with
// one in the future, stay above every watermark: they are read again on every
// run, which under a key is harmless. "The future" starts a day from now, so
// that a source that keeps local time needs no time zone.
func (r *run) mergeWatermark(ctx context.Context, stage string, w *plan.Watermark) (*state.Watermark, *failure) {
	name, table := w.Column.Name, sqltext.DuckName(stage)
	failed := func(err error) (*state.Watermark, *failure) {
		return nil, fail(engine.FailCheckFailed, "the watermark could not be taken from the extract: %v", err)
	}
	var typ string
	if err := r.DB.QueryRowContext(ctx, "SELECT data_type FROM duckdb_columns() WHERE table_name = ? AND column_name = ?", stage, name).Scan(&typ); err != nil {
		return failed(err)
	}
	passes := sqltext.DuckName(name) + " IS NOT NULL"
	if w.Family == source.WatermarkDatetime {
		limit := sqltext.String(time.Now().UTC().Add(24 * time.Hour).Format("2006-01-02 15:04:05"))
		if typ == "VARCHAR" {
			passes += " AND ltrim(" + sqltext.DuckName(name) + ") <= " + limit
		} else {
			passes += " AND " + sqltext.DuckName(name) + " <= TIMESTAMP " + limit
		}
	}
	var (
		top          sql.NullString
		all, passing int64
	)
	if err := r.DB.QueryRowContext(ctx, fmt.Sprintf("SELECT %s, count(*), (SELECT count(*) FROM %s) FROM %s WHERE %s",
		source.WatermarkSQL(w.Family, name, typ), table, table, passes)).Scan(&top, &passing, &all); err != nil {
		return failed(err)
	}
	keeps := &state.Watermark{Column: name, Family: w.Family, Value: w.After, Source: r.Source.Name, Reads: reads(r.Pipeline)}
	if top.Valid {
		keeps.Value = &top.String
	}
	r.result.Watermark = &engine.Watermark{Column: name, After: w.After, From: w.From, Overlap: w.Overlap, To: keeps.Value, Always: all - passing}
	return keeps, nil
}

// key is merge's key in the extract's spelling; nil under another strategy.
func (r *run) key(def definition.Definition) []string {
	if r.Pipeline.File.Strategy != project.StrategyMerge {
		return nil
	}
	return def.Spelled(r.Pipeline.File.Key)
}

// noNullKeys fails a merge whose extract has a row with a NULL in its key.
func (r *run) noNullKeys(ctx context.Context, stage string, key []string) *failure {
	if key == nil {
		return nil
	}
	null := make([]string, len(key))
	for i, name := range key {
		null[i] = sqltext.DuckName(name) + " IS NULL"
	}
	var n int64
	if err := r.DB.QueryRowContext(ctx, "SELECT count(*) FROM "+sqltext.DuckName(stage)+" WHERE "+strings.Join(null, " OR ")).Scan(&n); err != nil {
		return fail(engine.FailCheckFailed, "the key could not be checked: %v", err)
	}
	if n > 0 {
		return fail(engine.FailCheckFailed,
			"%s of the extract with a NULL in the key (%s): such a row names no row of %s to replace; give it a value, or leave it out in a query",
			numtext.Count(n, "row"), strings.Join(key, ", "), r.Target)
	}
	return nil
}

// oneRowPerKey makes sure the filled load table holds one row for each key,
// as the target's collation compares keys, and returns how many older
// versions it dropped. It asks the server, not DuckDB: a1 and A1 are two keys
// to DuckDB and one to most SQL Server databases.
func (r *run) oneRowPerKey(ctx context.Context, load definition.Table, key []string) (dropped int64, f *failure) {
	file := r.Pipeline.File
	if file.DuplicateKeys == project.DuplicatesNewest {
		var err error
		if dropped, err = r.Environment.Exec(ctx, definition.DropOlderVersions(load, key, file.Watermark)); err != nil {
			return 0, failWith(engine.FailLoadFailed, err, "could not drop the older versions in %s", load)
		}
	}
	rows, err := r.Environment.Query(ctx, definition.DuplicateKeys(load, key))
	if err != nil {
		return 0, failWith(engine.FailLoadFailed, err, "could not check the keys of %s", load)
	}
	if keys := mssql.Int(rows[0][0]); keys > 0 {
		what := "nothing says which is right"
		if file.DuplicateKeys == project.DuplicatesNewest {
			what = "they have the same " + file.Watermark + " too, so none is the newest"
		}
		return 0, fail(engine.FailCheckFailed, "the extract has %s with the same key (%s) as another, %s in all, as %s compares them, and %s",
			numtext.Count(mssql.Int(rows[0][1]), "row"), strings.Join(key, ", "), numtext.Count(keys, "key"), r.Target.Database, what)
	}
	return dropped, nil
}
