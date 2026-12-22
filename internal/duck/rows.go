package duck

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/duckdb/duckdb-go/v2"
)

// RowCounter is a condition that is true for every row and counts the rows
// it sees into the counter of the statement's context (CountRows). Put in a
// WHERE clause, it gives the rows so far of a long statement: DuckDB's own
// query progress knows nothing of a table function's rows.
const RowCounter = "scoot_count_rows()"

type counterKey struct{}

// CountRows returns a context under which RowCounter adds each row it sees
// to n. n may be read while the statement runs. A context that counts
// already goes on counting into its own counter as well.
func CountRows(ctx context.Context, n *atomic.Int64) context.Context {
	return context.WithValue(ctx, counterKey{}, append(counting(ctx), n))
}

// AddRows adds n rows to every counter of the context: the rows of a
// statement that runs outside DuckDB, counted by the Go code that moves
// them.
func AddRows(ctx context.Context, n int64) {
	counters, _ := ctx.Value(counterKey{}).([]*atomic.Int64)
	for _, counter := range counters {
		counter.Add(n)
	}
}

// UncountRows takes n rows back out of every counter of the context: the
// rows a statement counted and then did not keep, because it failed.
func UncountRows(ctx context.Context, n int64) {
	for _, counter := range counting(ctx) {
		counter.Add(-n)
	}
}

// counting are the counters of a context, a new slice each time.
func counting(ctx context.Context) []*atomic.Int64 {
	counters, _ := ctx.Value(counterKey{}).([]*atomic.Int64)
	return slices.Clone(counters)
}

// registerRowCounter makes RowCounter known to the database.
func registerRowCounter(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := duckdb.RegisterScalarUDF(conn, "scoot_count_rows", rowCounter{}); err != nil {
		return fmt.Errorf("register the row counter: %w", err)
	}
	return nil
}

type rowCounter struct{}

func (rowCounter) Config() duckdb.ScalarFuncConfig {
	boolean, _ := duckdb.NewTypeInfo(duckdb.TYPE_BOOLEAN)
	// Volatile: never folded into a constant, so it runs on every chunk.
	return duckdb.ScalarFuncConfig{ResultTypeInfo: boolean, Volatile: true}
}

func (rowCounter) Executor() duckdb.ScalarFuncExecutor {
	return duckdb.ScalarFuncExecutor{
		ChunkContextExecutor: func(ctx context.Context, chunk *duckdb.ChunkIteratorState) error {
			if counters, _ := ctx.Value(counterKey{}).([]*atomic.Int64); len(counters) > 0 {
				rows := int64(chunk.GetInputChunk().GetSize())
				for _, n := range counters {
					n.Add(rows)
				}
			}
			for row, err := range chunk.Rows() {
				if err != nil {
					return err
				}
				if err := row.SetResult(true); err != nil {
					return err
				}
			}
			return nil
		},
		// The binder is here for when it runs, not for what it does: at
		// bind, once and on one thread, the driver takes the statement's
		// context from it. With no binder the driver (setCtx in its
		// scalar_udf.go, as of the version this was written against)
		// stores the context the first time the function runs, from every
		// DuckDB thread that runs it and with nothing to keep them apart:
		// a data race.
		ScalarBinder: func(statement context.Context, _ []duckdb.ScalarUDFArg) (context.Context, error) {
			return statement, nil
		},
	}
}
