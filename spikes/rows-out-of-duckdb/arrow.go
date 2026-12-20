//go:build duckdb_arrow

package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/duckdb/duckdb-go/v2"
)

// readArrow is the binding's Arrow interface: one record batch per DuckDB
// chunk, read by column through arrow-go's typed arrays.
func readArrow(ctx context.Context, conn *sql.Conn, query string, bulk bool) (sum, error) {
	var s sum
	err := conn.Raw(func(dc any) error {
		a, err := duckdb.NewArrowFromConn(dc.(driver.Conn))
		if err != nil {
			return err
		}
		rr, err := a.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rr.Release()
		first := true
		var out []any
		for rr.Next() {
			if first {
				markFirst()
				first = false
			}
			rec := rr.RecordBatch()
			n := int(rec.NumRows())
			s.Rows += uint64(n)
			for c := 0; c < int(rec.NumCols()); c++ {
				arrowColumn(&s, rec.Column(c), n)
			}
			if bulk {
				if out == nil {
					out = make([]any, rec.NumCols())
				}
				for r := 0; r < n; r++ {
					for c := range out {
						out[c] = arrowBoxed(rec.Column(c), r)
					}
					sink(out)
				}
			}
		}
		return rr.Err()
	})
	return s, err
}

func arrowColumn(s *sum, col arrow.Array, n int) {
	for r := 0; r < n; r++ {
		if col.IsNull(r) {
			s.Nulls++
			continue
		}
		switch a := col.(type) {
		case *array.String:
			s.Bytes += uint64(len(a.Value(r)))
		case *array.LargeString:
			s.Bytes += uint64(len(a.Value(r)))
		case *array.StringView:
			s.Bytes += uint64(len(a.Value(r)))
		case *array.Binary:
			s.Bytes += uint64(len(a.Value(r)))
		case *array.BinaryView:
			s.Bytes += uint64(len(a.Value(r)))
		case *array.Float64:
			s.Floats += math.Float64bits(a.Value(r))
		case *array.Int64:
			s.Ints += uint64(a.Value(r))
		case *array.Int32:
			s.Ints += uint64(int64(a.Value(r)))
		case *array.Int16:
			s.Ints += uint64(int64(a.Value(r)))
		case *array.Boolean:
			if a.Value(r) {
				s.Bools++
			}
		case *array.Timestamp:
			s.Temporal += uint64(int64(a.Value(r)))
		case *array.Date32:
			s.Temporal += uint64(int64(a.Value(r)) * 86_400_000_000)
		case *array.Decimal128:
			s.Decimals += a.Value(r).LowBits()
		case *array.Decimal64:
			s.Decimals += uint64(int64(a.Value(r)))
		default:
			panic(fmt.Sprintf("arrow reader: %T", col))
		}
	}
}

func arrowBoxed(col arrow.Array, r int) any {
	if col.IsNull(r) {
		return nil
	}
	switch a := col.(type) {
	case *array.String:
		return strings.Clone(a.Value(r))
	case *array.Binary:
		return append([]byte(nil), a.Value(r)...)
	case *array.Float64:
		return a.Value(r)
	case *array.Int64:
		return a.Value(r)
	case *array.Int32:
		return a.Value(r)
	case *array.Int16:
		return a.Value(r)
	case *array.Boolean:
		return a.Value(r)
	case *array.Timestamp:
		return time.UnixMicro(int64(a.Value(r))).UTC()
	case *array.Date32:
		return a.Value(r).ToTime()
	case *array.Decimal128:
		// The same formatting as the raw reader's, not arrow-go's
		// ToString, which goes through math/big for every value.
		t := a.DataType().(*arrow.Decimal128Type)
		v := a.Value(r)
		return hugeString(v.LowBits(), v.HighBits(), uint8(t.Scale))
	case *array.Decimal64:
		t := a.DataType().(*arrow.Decimal64Type)
		return a.Value(r).ToString(t.Scale)
	}
	return nil
}

func printArrowTypes(ctx context.Context, db *sql.DB) {
	conn, err := db.Conn(ctx)
	check(err)
	defer conn.Close()
	check(conn.Raw(func(dc any) error {
		a, err := duckdb.NewArrowFromConn(dc.(driver.Conn))
		if err != nil {
			return err
		}
		rr, err := a.QueryContext(ctx, "SELECT * EXCLUDE (id) FROM extract LIMIT 1")
		if err != nil {
			return err
		}
		defer rr.Release()
		for _, f := range rr.Schema().Fields() {
			fmt.Printf("arrow %-4s %v\n", f.Name, f.Type)
		}
		return nil
	}))
}
