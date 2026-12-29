// Package parquettest writes the small Parquet files the tests read. Write
// has DuckDB write one from a query, which gives every type DuckDB's own
// writer has. Footer writes one by hand that holds a footer and no row, for
// the types DuckDB's writer lacks and other writers have: BSON, FLOAT16,
// INT96, a decimal of more than 38 digits, bytes of a fixed length.
package parquettest

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Write writes a Parquet file with the rows of a DuckDB query, in a DuckDB
// of its own whose time zone is UTC, and returns the file's size.
func Write(t testing.TB, path, query string) int64 {
	t.Helper()
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "SET GLOBAL TimeZone = 'UTC'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "COPY ("+query+") TO "+sqltext.String(path)+" (FORMAT parquet)"); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// The physical types of the Parquet format, by their numbers there.
const (
	Boolean = iota
	Int32
	Int64
	Int96
	Float
	Double
	ByteArray
	FixedLenByteArray
)

// The converted types of the Parquet format that Footer's callers use, by
// their numbers there. NoConverted is a column that has none.
const (
	NoConverted     = -1
	UTF8            = 0
	Decimal         = 5
	TimeMillis      = 7
	TimestampMillis = 9
	TimestampMicros = 10
	BSON            = 20
	Interval        = 21
)

// The logical types Footer writes. NoLogical is a column that has none.
const (
	NoLogical = iota
	LogicalBSON
	LogicalFloat16
	LogicalTimeNanos
	LogicalTimeNanosUTC
	LogicalTimestampNanosUTC
	LogicalUnknown
)

// Column is one column of a footer written by hand.
type Column struct {
	Name string
	// Type is the physical type, and Length the length of a
	// FixedLenByteArray.
	Type, Length int
	// Converted is the converted type, or NoConverted; Precision and Scale
	// are a Decimal's.
	Converted        int
	Precision, Scale int
	// Logical is the logical type, or NoLogical.
	Logical int
	// Required marks the column REQUIRED; it is OPTIONAL otherwise.
	Required bool
}

// Footer writes a Parquet file that states these columns and holds no row.
func Footer(t testing.TB, path string, columns ...Column) {
	t.Helper()
	var w thrift
	// FileMetaData: version, schema, num_rows, row_groups.
	w.i32(1, 1)
	w.list(2, len(columns)+1)
	// The root, whose children are the columns.
	w.nested(func() {
		w.binary(4, "schema")
		w.i32(5, int32(len(columns)))
	})
	for _, c := range columns {
		w.nested(func() {
			w.i32(1, int32(c.Type))
			if c.Type == FixedLenByteArray {
				w.i32(2, int32(c.Length))
			}
			repetition := int32(1)
			if c.Required {
				repetition = 0
			}
			w.i32(3, repetition)
			w.binary(4, c.Name)
			if c.Converted != NoConverted {
				w.i32(6, int32(c.Converted))
			}
			if c.Converted == Decimal {
				w.i32(7, int32(c.Scale))
				w.i32(8, int32(c.Precision))
			}
			w.logical(c.Logical)
		})
	}
	w.i64(3, 0)
	w.list(4, 0)
	w.stop()

	file := append([]byte("PAR1"), w.out...)
	file = binary.LittleEndian.AppendUint32(file, uint32(len(w.out)))
	file = append(file, "PAR1"...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}
}

// thrift writes Thrift's compact protocol, as far as a footer needs it.
type thrift struct {
	out  []byte
	last []int16
	id   int16
}

const (
	thriftTrue   = 1
	thriftFalse  = 2
	thriftI32    = 5
	thriftI64    = 6
	thriftBinary = 8
	thriftList   = 9
	thriftStruct = 12
)

func (w *thrift) field(id int16, typ byte) {
	if delta := id - w.id; delta > 0 && delta <= 15 {
		w.out = append(w.out, byte(delta)<<4|typ)
	} else {
		w.out = append(w.out, typ)
		w.varint(uint64(uint16(id<<1) ^ uint16(id>>15)))
	}
	w.id = id
}

func (w *thrift) varint(v uint64) { w.out = binary.AppendUvarint(w.out, v) }

func (w *thrift) i32(id int16, v int32) {
	w.field(id, thriftI32)
	w.varint(uint64(uint32(v<<1) ^ uint32(v>>31)))
}

func (w *thrift) i64(id int16, v int64) {
	w.field(id, thriftI64)
	w.varint(uint64(v<<1) ^ uint64(v>>63))
}

func (w *thrift) binary(id int16, s string) {
	w.field(id, thriftBinary)
	w.varint(uint64(len(s)))
	w.out = append(w.out, s...)
}

func (w *thrift) bool(id int16, v bool) {
	if v {
		w.field(id, thriftTrue)
	} else {
		w.field(id, thriftFalse)
	}
}

// list starts a list of structs.
func (w *thrift) list(id int16, size int) {
	w.field(id, thriftList)
	if size < 15 {
		w.out = append(w.out, byte(size)<<4|thriftStruct)
		return
	}
	w.out = append(w.out, 0xf0|thriftStruct)
	w.varint(uint64(size))
}

// nested writes one struct of a list, or the struct of a field begun with
// begin.
func (w *thrift) nested(fields func()) {
	w.last, w.id = append(w.last, w.id), 0
	fields()
	w.out = append(w.out, 0)
	w.id, w.last = w.last[len(w.last)-1], w.last[:len(w.last)-1]
}

func (w *thrift) begin(id int16, fields func()) {
	w.field(id, thriftStruct)
	w.nested(fields)
}

func (w *thrift) stop() { w.out = append(w.out, 0) }

// logical writes a column's LogicalType, a union: the field's number says
// which type it is.
func (w *thrift) logical(which int) {
	nanos := func(utc bool) func() {
		return func() {
			w.bool(1, utc)
			w.begin(2, func() { w.begin(3, func() {}) })
		}
	}
	empty := func() {}
	switch which {
	case LogicalBSON:
		w.begin(10, func() { w.begin(13, empty) })
	case LogicalFloat16:
		w.begin(10, func() { w.begin(15, empty) })
	case LogicalTimeNanos:
		w.begin(10, func() { w.begin(7, nanos(false)) })
	case LogicalTimeNanosUTC:
		w.begin(10, func() { w.begin(7, nanos(true)) })
	case LogicalTimestampNanosUTC:
		w.begin(10, func() { w.begin(8, nanos(true)) })
	case LogicalUnknown:
		w.begin(10, func() { w.begin(11, empty) })
	}
}
