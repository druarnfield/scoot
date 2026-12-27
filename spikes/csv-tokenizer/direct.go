package csvtokenizer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// A second trial of what the hand-back would have to become: the rows still
// reach DuckDB through one table function, on one thread, in the file's
// order, as ADR 0015 has it. What changes is who writes them. Each goroutine
// that converts a range writes its rows straight into a DuckDB chunk of its
// own, a column at a time into the vector's memory, and the table function
// only points its output at that chunk's vectors. So the one thread every
// row goes through copies no value.
//
// It is not tablefunc: it goes below the driver's DataChunk, to the
// bindings, which the driver does not offer a table function.

// IntoDirect is Into by that hand-back.
func (r Read) IntoDirect(ctx context.Context, db *duck.DB, duckTable string) (int64, error) {
	into := make([]tablefunc.Column, len(r.Columns))
	converted := make([]*conversion.Column, len(r.Columns))
	selected := make([]string, len(r.Columns))
	infos := make([]duckdb.ColumnInfo, len(r.Columns))
	types := make([]mapping.LogicalType, len(r.Columns))
	defer func() {
		for i := range types {
			mapping.DestroyLogicalType(&types[i])
		}
	}()
	for i, c := range r.Columns {
		column, err := conversion.NewColumn(conversion.Spec{Type: c.Type})
		if err != nil {
			return 0, fmt.Errorf("column %s: %w", c.Name, err)
		}
		declared, err := definition.ParseWritableType(c.Type)
		if err != nil {
			return 0, fmt.Errorf("column %s: %w", c.Name, err)
		}
		converted[i], into[i] = column, handed(c.Name, column)
		info, err := typeInfo(into[i])
		if err != nil {
			return 0, fmt.Errorf("column %s: %w", c.Name, err)
		}
		infos[i], types[i] = duckdb.ColumnInfo{Name: c.Name, T: info}, logicalType(into[i])
		name := sqltext.DuckName(c.Name)
		selected[i] = fmt.Sprintf("CAST(%s AS %s) AS %s", name, declared.DuckDB(), name)
	}
	if r.Range == 0 {
		r.Range = defaultRange
	}
	if r.Workers == 0 {
		threads, err := db.Threads(ctx)
		if err != nil {
			return 0, err
		}
		r.Workers = threads
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	source := &direct{
		infos: infos,
		// As many chunks may wait as the table function's queue holds batches.
		chunks: make(chan filled, 4),
	}
	reader := &reader{ctx: ctx, cancel: cancel, read: r, columns: converted, direct: source, kinds: into, types: types}

	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	function := fmt.Sprintf("spike_csv_%d", functions.Add(1))
	err = duckdb.RegisterTableUDF(conn, function, duckdb.ChunkTableFunction{
		BindArguments: func(map[string]any, ...any) (duckdb.ChunkTableSource, error) { return source, nil },
	})
	if err != nil {
		return 0, err
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		defer close(source.chunks)
		if err := reader.Fill(nil); err != nil {
			select {
			case source.chunks <- filled{err: err}:
			case <-ctx.Done():
			}
		}
	}()
	var rows int64
	err = conn.QueryRowContext(ctx, fmt.Sprintf("CREATE TABLE %s AS SELECT %s FROM %s()", sqltext.DuckName(duckTable), strings.Join(selected, ", "), function)).Scan(&rows)
	// The statement has ended. A reader still at work has nobody to read
	// for, and what it has filled is given back.
	cancel(errStopped)
	<-read
	for c := range source.chunks {
		mapping.DestroyDataChunk(&c.chunk)
	}
	if source.err != nil {
		return 0, source.err
	}
	if err != nil {
		return 0, err
	}
	return rows, nil
}

// logicalType is the DuckDB type of a column of the table function.
func logicalType(c tablefunc.Column) mapping.LogicalType {
	switch c.Kind {
	case tablefunc.Integer:
		return mapping.CreateLogicalType(mapping.TypeBigInt)
	case tablefunc.Double:
		return mapping.CreateLogicalType(mapping.TypeDouble)
	case tablefunc.Decimal:
		return mapping.CreateDecimalType(uint8(c.Precision), uint8(c.Scale))
	case tablefunc.Boolean:
		return mapping.CreateLogicalType(mapping.TypeBoolean)
	case tablefunc.Timestamp:
		return mapping.CreateLogicalType(mapping.TypeTimestamp)
	}
	return mapping.CreateLogicalType(mapping.TypeVarchar)
}

// filled is one DuckDB chunk a goroutine has written, or the error that
// ended the rows.
type filled struct {
	chunk mapping.DataChunk
	rows  int
	err   error
}

// direct is the table function's source: the chunks, in the file's order.
type direct struct {
	infos  []duckdb.ColumnInfo
	chunks chan filled
	// last is the chunk the function's output points at, until its next
	// call. err is the reader's error.
	last mapping.DataChunk
	err  error
}

func (d *direct) ColumnInfos() []duckdb.ColumnInfo     { return d.infos }
func (d *direct) Cardinality() *duckdb.CardinalityInfo { return nil }
func (d *direct) Init()                                {}

// FillChunk points the function's output at the next chunk's vectors.
func (d *direct) FillChunk(out duckdb.DataChunk) error {
	mapping.DestroyDataChunk(&d.last)
	next, more := <-d.chunks
	if !more {
		return out.SetSize(0)
	}
	if next.err != nil {
		d.err = next.err
		return next.err
	}
	if out.ColumnCount() != len(d.infos) {
		mapping.DestroyDataChunk(&next.chunk)
		d.err = errors.New("the statement does not take every column of the function, in their order")
		return d.err
	}
	// The driver's chunk holds DuckDB's as its first field, and offers no
	// way to it.
	raw := *(*mapping.DataChunk)(unsafe.Pointer(&out))
	for col := range d.infos {
		mapping.VectorReferenceVector(mapping.DataChunkGetVector(raw, mapping.IdxT(col)), mapping.DataChunkGetVector(next.chunk, mapping.IdxT(col)))
	}
	d.last = next.chunk
	return out.SetSize(next.rows)
}

// chunkOf writes rows of converted columns into a new DuckDB chunk.
func chunkOf(types []mapping.LogicalType, kinds []tablefunc.Column, columns []*conversion.Column, rows int) mapping.DataChunk {
	chunk := mapping.CreateDataChunk(types)
	for col, c := range columns {
		vec := mapping.DataChunkGetVector(chunk, mapping.IdxT(col))
		data := mapping.VectorGetData(vec)
		switch c.Holds() {
		case conversion.Integers, conversion.Times, conversion.Timestamps:
			out := unsafe.Slice((*int64)(data), rows)
			for row := range out {
				out[row] = c.Int(row)
			}
		case conversion.Dates:
			out := unsafe.Slice((*int64)(data), rows)
			for row := range out {
				out[row] = c.Int(row) * dayMicros
			}
		case conversion.Floats:
			out := unsafe.Slice((*float64)(data), rows)
			for row := range out {
				out[row] = c.Float(row)
			}
		case conversion.Booleans:
			out := unsafe.Slice((*bool)(data), rows)
			for row := range out {
				out[row] = c.Bool(row)
			}
		case conversion.Decimals:
			decimals(data, kinds[col].Precision, c, rows)
		default:
			texts(vec, data, c, rows)
		}
		nulls(vec, c, rows)
	}
	mapping.DataChunkSetSize(chunk, mapping.IdxT(rows))
	return chunk
}

// decimals writes a decimal column as DuckDB holds one of its precision: a
// count of its smallest units in 16, 32, 64 or 128 bits.
func decimals(data unsafe.Pointer, precision int, c *conversion.Column, rows int) {
	switch {
	case precision <= 4:
		out := unsafe.Slice((*int16)(data), rows)
		for row := range out {
			out[row] = int16(c.Int(row))
		}
	case precision <= 9:
		out := unsafe.Slice((*int32)(data), rows)
		for row := range out {
			out[row] = int32(c.Int(row))
		}
	case precision <= 18:
		out := unsafe.Slice((*int64)(data), rows)
		for row := range out {
			out[row] = c.Int(row)
		}
	case c.IsWide():
		out := unsafe.Slice((*conversion.Int128)(data), rows)
		for row := range out {
			out[row] = c.Wide(row)
		}
	default:
		out := unsafe.Slice((*conversion.Int128)(data), rows)
		for row := range out {
			v := c.Int(row)
			out[row] = conversion.Int128{Lo: uint64(v), Hi: v >> 63}
		}
	}
}

// text is a duckdb_string_t: the length, then the text itself when it is
// 12 bytes or fewer, with zeros after it.
type text struct {
	length uint32
	inline [12]byte
}

// texts writes a text column. A short value is written where the vector
// holds it; a longer one is copied by DuckDB into the vector's own memory,
// a call a value.
func texts(vec mapping.Vector, data unsafe.Pointer, c *conversion.Column, rows int) {
	out := unsafe.Slice((*text)(data), rows)
	for row := range out {
		if c.IsNull(row) {
			out[row] = text{}
			continue
		}
		value := c.Text(row)
		if len(value) > len(out[row].inline) {
			mapping.UnsafeVectorAssignStringElementLen(vec, mapping.IdxT(row), value)
			continue
		}
		out[row] = text{length: uint32(len(value))}
		copy(out[row].inline[:], value)
	}
}

// nulls marks the rows of a column that hold no value.
func nulls(vec mapping.Vector, c *conversion.Column, rows int) {
	var mask []uint64
	for row := range rows {
		if !c.IsNull(row) {
			continue
		}
		if mask == nil {
			mapping.VectorEnsureValidityWritable(vec)
			mask = unsafe.Slice((*uint64)(mapping.VectorGetValidity(vec)), (rows+63)/64)
		}
		mask[row/64] &^= 1 << (row % 64)
	}
}
