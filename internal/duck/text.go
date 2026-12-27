package duck

import (
	"context"
	"fmt"
	"unsafe"

	"github.com/duckdb/duckdb-go/v2/mapping"
)

// ReadText runs a query whose every column is text (VARCHAR) as a streaming
// result, and has read take its rows a chunk at a time, as DuckDB holds
// them: no row is made in Go, and no value copied. It returns read's error,
// or DuckDB's for a query it refuses, a StatementError.
//
// Every chunk must be closed before read returns.
func (db *DB) ReadText(ctx context.Context, query string, read func(*TextRows) error) error {
	var failed error
	err := Scan(ctx, db, query, func(res *mapping.Result, types []mapping.LogicalType) {
		for i, t := range types {
			if id := mapping.GetTypeId(t); id != mapping.TypeVarchar {
				failed = fmt.Errorf("column %d of the query is not text: only text is read a chunk at a time", i+1)
				return
			}
		}
		failed = read(&TextRows{ctx: ctx, res: res, columns: len(types)})
	})
	if err != nil {
		return err
	}
	return failed
}

// TextRows are the rows of a ReadText still to come.
type TextRows struct {
	ctx     context.Context
	res     *mapping.Result
	columns int
}

// Next takes the next chunk of rows, in the order of the query's rows, or
// nil when they have ended. The chunk is the caller's until it closes it,
// whatever is read meanwhile: other goroutines may read chunks taken
// earlier while this one takes the next. Next itself is called by one
// goroutine at a time.
//
// The error is DuckDB's, a StatementError, or the cause of a context that
// has ended.
func (t *TextRows) Next() (*TextChunk, error) {
	if t.ctx.Err() != nil {
		return nil, context.Cause(t.ctx)
	}
	chunk := mapping.FetchChunk(*t.res)
	if chunk.Ptr == nil {
		text := mapping.ResultError(t.res)
		switch {
		case text == "":
			return nil, nil
		case t.ctx.Err() != nil:
			// The interrupt, which is the cancel.
			return nil, context.Cause(t.ctx)
		}
		return nil, StatementError(text)
	}
	rows := int(mapping.DataChunkGetSize(chunk))
	if rows == 0 {
		mapping.DestroyDataChunk(&chunk)
		return nil, nil
	}
	out := &TextChunk{chunk: chunk, rows: rows, columns: make([]TextColumn, t.columns)}
	for i := range out.columns {
		vec := mapping.DataChunkGetVector(chunk, mapping.IdxT(i))
		out.columns[i] = TextColumn{data: mapping.VectorGetData(vec), mask: mapping.VectorGetValidity(vec)}
	}
	return out, nil
}

// TextChunk is some rows of a ReadText, at most one DuckDB vector of them,
// held as DuckDB holds them.
type TextChunk struct {
	chunk   mapping.DataChunk
	rows    int
	columns []TextColumn
}

// Rows is how many rows the chunk holds.
func (c *TextChunk) Rows() int { return c.rows }

// Column is one column of the chunk, by its place in the query. It is valid
// until the chunk is closed.
func (c *TextChunk) Column(i int) TextColumn { return c.columns[i] }

// Close gives the chunk's memory back to DuckDB. Nothing read from it may
// be used afterwards.
func (c *TextChunk) Close() {
	if c.chunk.Ptr != nil {
		mapping.DestroyDataChunk(&c.chunk)
		c.columns = nil
	}
}

// TextColumn is one column of a TextChunk.
type TextColumn struct {
	// data is the vector's values, each a duckdb_string_t of 16 bytes, and
	// mask its validity, a bit a row, or nil when no row is NULL.
	data, mask unsafe.Pointer
}

// stringInline is the longest text a duckdb_string_t holds in itself.
const stringInline = 12

// At is a row's text, and whether it is there: a NULL is not. The bytes are
// DuckDB's own, read in place. They are valid until the chunk is closed and
// must not be changed.
func (c TextColumn) At(row int) (text []byte, there bool) {
	if c.mask != nil && *(*uint64)(unsafe.Add(c.mask, (row/64)*8))&(1<<(row%64)) == 0 {
		return nil, false
	}
	// A duckdb_string_t: the length in 4 bytes, then the text itself when
	// it is short, or 4 bytes of it and a pointer to all of it.
	p := unsafe.Add(c.data, row*16)
	n := *(*uint32)(p)
	if n <= stringInline {
		return unsafe.Slice((*byte)(unsafe.Add(p, 4)), int(n)), true
	}
	return unsafe.Slice(*(**byte)(unsafe.Add(p, 8)), int(n)), true
}
