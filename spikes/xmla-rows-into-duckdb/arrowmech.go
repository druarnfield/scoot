package main

import (
	"context"
	"database/sql"
	"database/sql/driver"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory/mallocator"
	"github.com/duckdb/duckdb-go/v2"
)

func arrowSchema() *arrow.Schema {
	var fs []arrow.Field
	for i, ci := range colInfos() {
		var t arrow.DataType
		switch {
		case i < nS:
			t = arrow.BinaryTypes.String
		case i < nS+nF:
			t = arrow.PrimitiveTypes.Float64
		case i < nS+nF+nI:
			t = arrow.PrimitiveTypes.Int64
		case i < nS+nF+nI+nT:
			t = arrow.FixedWidthTypes.Timestamp_us
		default:
			t = arrow.FixedWidthTypes.Boolean
		}
		fs = append(fs, arrow.Field{Name: ci.Name, Type: t, Nullable: true})
	}
	return arrow.NewSchema(fs, nil)
}

// reader turns the feed into Arrow record batches of `size` rows, with buffers in C memory.
type reader struct {
	f      *feed
	schema *arrow.Schema
	bld    *array.RecordBuilder
	size   int
	left   []Row
	cur    arrow.RecordBatch
	err    error
}

func (r *reader) Retain()                        {}
func (r *reader) Release()                       {}
func (r *reader) Schema() *arrow.Schema          { return r.schema }
func (r *reader) RecordBatch() arrow.RecordBatch { return r.cur }
func (r *reader) Record() arrow.RecordBatch      { return r.cur }
func (r *reader) Err() error                     { return r.err }

func (r *reader) Next() bool {
	if r.cur != nil {
		r.cur.Release()
		r.cur = nil
	}
	n := 0
	for n < r.size {
		if len(r.left) == 0 {
			b, err := r.f.next()
			if err != nil {
				r.err = err
				return false
			}
			if b == nil {
				break
			}
			r.left = b
		}
		take := min(len(r.left), r.size-n)
		for k := range r.left[:take] {
			r.appendRow(&r.left[k])
		}
		r.left = r.left[take:]
		n += take
	}
	if n == 0 {
		r.bld.Release()
		return false
	}
	r.cur = r.bld.NewRecordBatch()
	return true
}

func (r *reader) appendRow(x *Row) {
	f := r.bld.Fields()
	for c := 0; c < nCols; c++ {
		if x.null(c) {
			f[c].AppendNull()
			continue
		}
		switch {
		case c < nS:
			f[c].(*array.StringBuilder).Append(x.S[c])
		case c < nS+nF:
			f[c].(*array.Float64Builder).Append(x.F[c-nS])
		case c < nS+nF+nI:
			f[c].(*array.Int64Builder).Append(x.I[c-nS-nF])
		case c < nS+nF+nI+nT:
			f[c].(*array.TimestampBuilder).Append(arrow.Timestamp(x.T[c-nS-nF-nI]))
		default:
			f[c].(*array.BooleanBuilder).Append(x.B[c-nS-nF-nI-nT])
		}
	}
}

func loadArrow(ctx context.Context, conn *sql.Conn, f *feed) error {
	sch := arrowSchema()
	rd := &reader{f: f, schema: sch, size: *batch, bld: array.NewRecordBuilder(mallocator.NewMallocator(), sch)}
	var release func()
	err := conn.Raw(func(dc any) error {
		a, err := duckdb.NewArrowFromConn(dc.(driver.Conn))
		if err != nil {
			return err
		}
		release, err = a.RegisterView(rd, "v")
		return err
	})
	if err != nil {
		return err
	}
	defer release()
	_, err = conn.ExecContext(ctx, "CREATE TABLE t AS SELECT * FROM v")
	if err == nil {
		err = rd.err
	}
	return err
}
