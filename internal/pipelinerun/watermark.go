package pipelinerun

// PROTOTYPE (#252): throwaway.

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
)

// watermark is the watermark this run records: the greatest value among the
// rows it extracted, or, when it extracted none, the one it read past. It is
// never the source's own MAX and never a clock: scoot vouches only for rows
// it has seen.
func (r *run) watermark(ctx context.Context, stage string, w *plan.Watermark) (*state.Watermark, *failure) {
	if w == nil {
		return nil, nil
	}
	name, table := w.Column.Name, sqltext.DuckName(stage)
	failed := func(err error) (*state.Watermark, *failure) {
		return nil, fail(engine.FailCheckFailed, "the watermark could not be taken from the extract: %v", err)
	}
	if r.Pipeline.File.Strategy == project.StrategyMerge {
		return r.mergeWatermark(ctx, stage, w)
	}
	var typ string
	if err := r.DB.QueryRowContext(ctx, "SELECT data_type FROM duckdb_columns() WHERE table_name = ? AND column_name = ?", stage, name).Scan(&typ); err != nil {
		return failed(err)
	}
	var (
		top   sql.NullString
		nulls int64
	)
	if err := r.DB.QueryRowContext(ctx, fmt.Sprintf("SELECT %s, count(*) FILTER (WHERE %s IS NULL) FROM %s",
		source.WatermarkSQL(w.Family, name, typ), sqltext.DuckName(name), table)).Scan(&top, &nulls); err != nil {
		return failed(err)
	}
	if nulls > 0 {
		return nil, fail(engine.FailCheckFailed,
			"%s of the extract with a NULL in %s, the watermark column: no watermark is ever past a NULL, so such a row could not be loaded exactly once; give it a value, or leave it out in a query",
			numtext.Count(nulls, "row"), name)
	}
	keeps := &state.Watermark{Column: name, Family: w.Family, Value: w.After, Source: r.Source.Name, Reads: reads(r.Pipeline)}
	if top.Valid {
		keeps.Value = &top.String
	}
	r.result.Watermark = &engine.Watermark{Column: name, After: w.After, To: keeps.Value}
	return keeps, nil
}
