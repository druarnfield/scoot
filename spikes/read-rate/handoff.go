package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/druarnfield/scoot/internal/duck"
)

// The table functions: the sequential one is the hand-off ADR 0010 built for
// SSAS (one DuckDB thread drains the queue), the parallel one the binding's
// ParallelChunkTableFunction over the same queue.
const (
	rowsFunction    = "rr_rows"
	rowsFunctionPar = "rr_rows_par"
)

var streams sync.Map // key -> *rowsSource

// rowsSource is a stream as a table function sees it.
type rowsSource struct {
	*stream
	ctx     context.Context
	threads int
}

func (s *rowsSource) ColumnInfos() []duckdb.ColumnInfo {
	out := make([]duckdb.ColumnInfo, len(s.names))
	for i, n := range s.names {
		var t duckdb.Type
		switch s.kinds[i] {
		case kString:
			t = duckdb.TYPE_VARCHAR
		case kBytes:
			t = duckdb.TYPE_BLOB
		case kFloat64:
			t = duckdb.TYPE_DOUBLE
		case kFloat32:
			t = duckdb.TYPE_FLOAT
		case kInt64:
			t = duckdb.TYPE_BIGINT
		case kBool:
			t = duckdb.TYPE_BOOLEAN
		case kTime:
			t = duckdb.TYPE_TIMESTAMP
		}
		info, _ := duckdb.NewTypeInfo(t)
		out[i] = duckdb.ColumnInfo{Name: n, T: info}
	}
	return out
}

func (s *rowsSource) Cardinality() *duckdb.CardinalityInfo { return nil }

// fill hands DuckDB the next batch, or an empty chunk at the end.
func (s *rowsSource) fill(chunk duckdb.DataChunk) error {
	var (
		b    *batch
		more bool
	)
	select {
	case b, more = <-s.queue:
	case <-s.ctx.Done():
		return context.Cause(s.ctx)
	}
	if !more {
		if err := s.failure(); err != nil {
			return err
		}
		return chunk.SetSize(0)
	}
	for c, k := range s.kinds {
		col := &b.cols[c]
		var err error
		if col.end != nil && bulk {
			// One call into DuckDB a column: values and NULLs together.
			if err = assignPacked(&chunk, c, col, b.n, k == kString); err != nil {
				return fmt.Errorf("column %s: %w", s.names[c], err)
			}
			continue
		}
		for r := 0; r < b.n && err == nil; r++ {
			if col.null[r] {
				err = chunk.SetValue(c, r, nil)
				continue
			}
			if col.end != nil {
				// Packed: the bytes straight from the buffer, a call a value.
				err = duckdb.SetChunkValue(chunk, c, r, col.span(r))
				continue
			}
			switch k {
			case kString:
				err = duckdb.SetChunkValue(chunk, c, r, col.str[r])
			case kBytes:
				err = duckdb.SetChunkValue(chunk, c, r, col.byt[r])
			case kFloat64:
				err = duckdb.SetChunkValue(chunk, c, r, col.f64[r])
			case kFloat32:
				err = duckdb.SetChunkValue(chunk, c, r, col.f32[r])
			case kInt64:
				err = duckdb.SetChunkValue(chunk, c, r, col.i64[r])
			case kBool:
				err = duckdb.SetChunkValue(chunk, c, r, col.bl[r])
			case kTime:
				err = duckdb.SetChunkValue(chunk, c, r, col.tm[r])
			}
		}
		if err != nil {
			return fmt.Errorf("column %s: %w", s.names[c], err)
		}
	}
	n := b.n
	s.recycle(b)
	return chunk.SetSize(n)
}

type seqSource struct{ *rowsSource }

func (s seqSource) Init()                                  {}
func (s seqSource) FillChunk(chunk duckdb.DataChunk) error { return s.fill(chunk) }

type parSource struct{ *rowsSource }

func (s parSource) Init() duckdb.ParallelTableSourceInfo {
	return duckdb.ParallelTableSourceInfo{MaxThreads: s.threads}
}
func (s parSource) NewLocalState() any                            { return &struct{}{} }
func (s parSource) FillChunk(_ any, chunk duckdb.DataChunk) error { return s.fill(chunk) }

func lookup(args []any) (*rowsSource, error) {
	if len(args) == 1 {
		if key, ok := args[0].(string); ok {
			if s, found := streams.Load(key); found {
				return s.(*rowsSource), nil
			}
		}
	}
	return nil, errors.New("no such rows")
}

func register(ctx context.Context, db *duck.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	key, err := duckdb.NewTypeInfo(duckdb.TYPE_VARCHAR)
	if err != nil {
		return err
	}
	cfg := duckdb.TableFunctionConfig{Arguments: []duckdb.TypeInfo{key}}
	if err := duckdb.RegisterTableUDF(conn, rowsFunction, duckdb.ChunkTableFunction{Config: cfg,
		BindArguments: func(_ map[string]any, args ...any) (duckdb.ChunkTableSource, error) {
			s, err := lookup(args)
			if err != nil {
				return nil, err
			}
			return seqSource{s}, nil
		}}); err != nil {
		return err
	}
	return duckdb.RegisterTableUDF(conn, rowsFunctionPar, duckdb.ParallelChunkTableFunction{Config: cfg,
		BindArguments: func(_ map[string]any, args ...any) (duckdb.ParallelChunkTableSource, error) {
			s, err := lookup(args)
			if err != nil {
				return nil, err
			}
			return parSource{s}, nil
		}})
}

// stageFunction lands the stream in a new table through a table function,
// as one CREATE TABLE AS, and returns the rows it landed.
func stageFunction(ctx context.Context, db *duck.DB, s *stream, table, selected string, parallel bool, threads int) (int64, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	return stageFunctionOn(ctx, conn, s, table, selected, parallel, threads)
}

func stageFunctionOn(ctx context.Context, conn *sql.Conn, s *stream, table, selected string, parallel bool, threads int) (int64, error) {
	const key = "the-rows"
	streams.Store(key, &rowsSource{stream: s, ctx: ctx, threads: threads})
	defer streams.Delete(key)
	fn := rowsFunction
	if parallel {
		fn = rowsFunctionPar
	}
	var n int64
	err := conn.QueryRowContext(ctx, fmt.Sprintf("CREATE TABLE %s AS SELECT %s FROM %s('%s') WHERE %s", table, selected, fn, key, duck.RowCounter)).Scan(&n)
	return n, err
}
