package ssas

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
)

// InvalidChunkValuesError is why what a values statement returned cannot be
// a pipeline's chunk values: no value, a NULL, a value twice, a value that
// has no literal, or not the one column they come from. The statement
// itself did not fail.
type InvalidChunkValuesError struct {
	text string
	// Unread says the answer was refused at its columns, with none of its
	// rows read. Otherwise it was read to its end.
	Unread bool
}

func (e *InvalidChunkValuesError) Error() string { return e.text }

func invalidChunkValues(format string, args ...any) error {
	return &InvalidChunkValuesError{text: fmt.Sprintf(format, args...)}
}

func refusedAtColumns(format string, args ...any) error {
	return &InvalidChunkValuesError{text: fmt.Sprintf(format, args...), Unread: true}
}

// ChunkValues runs a values statement to its end and returns the chunk
// values its one column holds, in the order returned, each of the type the
// column declares: a whole number, text, or a date. The limit is the
// statement's time limit, as for Query, and runs until its last row is
// read. The error is an *InvalidChunkValuesError when the statement ran and
// what it returned cannot be chunk values. The connection can carry another
// statement after an answer that was read to its end, values that are
// invalid among them. An answer of the wrong number of columns, or of a
// column that cannot hold chunk values, is refused at its schema block with
// its rows unread, and the connection carries no statement after it.
//
// The reply is asked as text whatever the connection says: a chunk value is
// an identity, and a double in a string column may be spelled differently
// in binary XML (the SSAS reader spec #581, section 7).
func (c *Connection) ChunkValues(ctx context.Context, statement string, limit time.Duration) ([]ChunkValue, error) {
	st, err := c.queryAsText(ctx, statement, limit)
	if err != nil {
		return nil, err
	}
	defer st.Close()

	columns := st.rows.Columns()
	if len(columns) != 1 {
		names := make([]string, len(columns))
		for i, col := range columns {
			names[i] = col.Name
		}
		return nil, refusedAtColumns("it returned %d columns (%s), and chunk values come from a statement of one column", len(columns), strings.Join(names, ", "))
	}
	column := columns[0]
	switch column.Type {
	case xmla.Int, xmla.String, xmla.Time:
	default:
		return nil, refusedAtColumns("its column %s is %s, and a chunk value is text, a whole number or a date: convert the column in the statement", column.Name, declared(column))
	}

	var values []ChunkValue
	// invalid is the first fault found. The rows are read on past it, so
	// that a statement the server goes on to fail is told of as that.
	var invalid error
	rowOf := map[string]int{}
	for row := 1; st.rows.Next(); row++ {
		if invalid != nil {
			continue
		}
		cell := st.rows.Row()[0]
		if cell.Kind == xmla.Null {
			invalid = invalidChunkValues("its column %s holds a NULL in row %d: leave blank values out in the statement", column.Name, row)
			continue
		}
		value, ok := chunkValueOf(cell)
		if !ok {
			invalid = invalidChunkValues("its column %s holds a date with a time of day in row %d, and a chunk value is a whole date: return dates, or text, from the statement", column.Name, row)
			continue
		}
		if first, twice := rowOf[value.Text]; twice {
			invalid = invalidChunkValues("its column %s holds the chunk value %s twice, in rows %d and %d: return each value once", column.Name, value, first, row)
			continue
		}
		rowOf[value.Text] = row
		values = append(values, value)
	}
	if err := st.rows.Err(); err != nil {
		return nil, stopped(context.Cause(st.ctx), c.statementFailure(err))
	}
	if invalid != nil {
		return nil, invalid
	}
	if len(values) == 0 {
		return nil, invalidChunkValues("it returned no chunk value, and at least one is needed")
	}
	return values, nil
}

// chunkValueOf is a cell of a values statement as a chunk value, or false
// for a date with a time of day, which a date literal would lose.
func chunkValueOf(cell xmla.Value) (ChunkValue, bool) {
	switch cell.Kind {
	case xmla.Int:
		return ChunkValue{Type: chunkInteger, Text: strconv.FormatInt(cell.Int, 10)}, true
	case xmla.Time:
		day := cell.Time.Format(time.DateOnly)
		return ChunkValue{Type: chunkDate, Text: day}, cell.Time.Equal(cell.Time.Truncate(24 * time.Hour))
	}
	return ChunkValue{Type: chunkText, Text: cell.Str}, true
}
