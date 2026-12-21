//go:build duckdb_arrow

package main

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory/mallocator"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/druarnfield/scoot/internal/duck"
)

const arrowBuilt = true

// records turns the stream's batches into Arrow record batches as DuckDB
// asks for them. Their buffers are C memory, as RegisterView requires.
type records struct {
	s      *stream
	ctx    context.Context
	schema *arrow.Schema
	bld    *array.RecordBuilder
	cur    arrow.RecordBatch
	err    error
	refs   atomic.Int64
}

func newRecords(ctx context.Context, s *stream) *records {
	fields := make([]arrow.Field, len(s.names))
	for i, n := range s.names {
		var t arrow.DataType
		switch s.kinds[i] {
		case kString:
			t = arrow.BinaryTypes.String
		case kBytes:
			t = arrow.BinaryTypes.Binary
		case kFloat64:
			t = arrow.PrimitiveTypes.Float64
		case kFloat32:
			t = arrow.PrimitiveTypes.Float32
		case kInt64:
			t = arrow.PrimitiveTypes.Int64
		case kBool:
			t = arrow.FixedWidthTypes.Boolean
		case kTime:
			t = &arrow.TimestampType{Unit: arrow.Microsecond}
		}
		fields[i] = arrow.Field{Name: n, Type: t, Nullable: true}
	}
	r := &records{s: s, ctx: ctx, schema: arrow.NewSchema(fields, nil)}
	r.bld = array.NewRecordBuilder(mallocator.NewMallocator(), r.schema)
	r.refs.Store(1)
	return r
}

func (r *records) Retain() { r.refs.Add(1) }
func (r *records) Release() {
	if r.refs.Add(-1) == 0 {
		if r.cur != nil {
			r.cur.Release()
			r.cur = nil
		}
		r.bld.Release()
	}
}
func (r *records) Schema() *arrow.Schema          { return r.schema }
func (r *records) Record() arrow.RecordBatch      { return r.cur }
func (r *records) RecordBatch() arrow.RecordBatch { return r.cur }
func (r *records) Err() error                     { return r.err }

func (r *records) Next() bool {
	if r.cur != nil {
		r.cur.Release()
		r.cur = nil
	}
	var (
		b    *batch
		more bool
	)
	select {
	case b, more = <-r.s.queue:
	case <-r.ctx.Done():
		r.err = context.Cause(r.ctx)
		return false
	}
	if !more {
		r.err = r.s.failure()
		return false
	}
	for c, k := range r.s.kinds {
		col := &b.cols[c]
		switch k {
		case kString:
			bl := r.bld.Field(c).(*array.StringBuilder)
			bl.Reserve(b.n)
			for i := 0; i < b.n; i++ {
				if col.null[i] {
					bl.AppendNull()
				} else if col.end != nil {
					bl.BinaryBuilder.Append(col.span(i))
				} else {
					bl.Append(col.str[i])
				}
			}
		case kBytes:
			bl := r.bld.Field(c).(*array.BinaryBuilder)
			bl.Reserve(b.n)
			for i := 0; i < b.n; i++ {
				if col.null[i] {
					bl.AppendNull()
				} else if col.end != nil {
					bl.Append(col.span(i))
				} else {
					bl.Append(col.byt[i])
				}
			}
		case kFloat64:
			bl := r.bld.Field(c).(*array.Float64Builder)
			bl.AppendValues(col.f64[:b.n], valid(col.null[:b.n]))
		case kFloat32:
			bl := r.bld.Field(c).(*array.Float32Builder)
			bl.AppendValues(col.f32[:b.n], valid(col.null[:b.n]))
		case kInt64:
			bl := r.bld.Field(c).(*array.Int64Builder)
			bl.AppendValues(col.i64[:b.n], valid(col.null[:b.n]))
		case kBool:
			bl := r.bld.Field(c).(*array.BooleanBuilder)
			bl.AppendValues(col.bl[:b.n], valid(col.null[:b.n]))
		case kTime:
			bl := r.bld.Field(c).(*array.TimestampBuilder)
			bl.Reserve(b.n)
			for i := 0; i < b.n; i++ {
				if col.null[i] {
					bl.AppendNull()
				} else {
					bl.UnsafeAppend(arrow.Timestamp(col.tm[i].UnixMicro()))
				}
			}
		}
	}
	r.s.recycle(b)
	r.cur = r.bld.NewRecordBatch()
	return true
}

func valid(null []bool) []bool {
	v := make([]bool, len(null))
	for i, n := range null {
		v[i] = !n
	}
	return v
}

// stageArrow lands the stream in a new table through an Arrow view.
func stageArrow(ctx context.Context, db *duck.DB, s *stream, table, selected string) (int64, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var release func()
	err = conn.Raw(func(dc any) error {
		a, err := duckdb.NewArrowFromConn(dc.(*duckdb.Conn))
		if err != nil {
			return err
		}
		release, err = a.RegisterView(newRecords(ctx, s), "rr_arrow")
		return err
	})
	if err != nil {
		return 0, err
	}
	defer release()
	return createFrom(ctx, conn, table, selected, "rr_arrow")
}

func createFrom(ctx context.Context, conn *sql.Conn, table, selected, from string) (int64, error) {
	var n int64
	err := conn.QueryRowContext(ctx, fmt.Sprintf("CREATE TABLE %s AS SELECT %s FROM %s WHERE %s", table, selected, from, duck.RowCounter)).Scan(&n)
	return n, err
}
