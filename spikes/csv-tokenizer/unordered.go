package csvtokenizer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// A trial of what the hand-back would have to become to go further: a table
// function DuckDB calls on several of its threads at once. Each thread
// takes the next range of the file, tokenizes and converts it, and writes
// its rows itself, so there is no queue and no one thread every row goes
// through. The rows land in no order: the table's rows are the file's, and
// are not in the file's order. A record's number never came from that
// order, so what does not fit is still reported by record, the same.
//
// It is not tablefunc: nothing of ADR 0015's function is used but its
// column kinds.

// IntoUnordered is Into by that table function. DuckDB must be set not to
// keep the order of the rows it is given (preserve_insertion_order), or it
// calls the function on one thread.
func (r Read) IntoUnordered(ctx context.Context, db *duck.DB, duckTable string) (int64, error) {
	into := make([]tablefunc.Column, len(r.Columns))
	converted := make([]*conversion.Column, len(r.Columns))
	selected := make([]string, len(r.Columns))
	infos := make([]duckdb.ColumnInfo, len(r.Columns))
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
		infos[i] = duckdb.ColumnInfo{Name: c.Name, T: info}
		name := sqltext.DuckName(c.Name)
		selected[i] = fmt.Sprintf("CAST(%s AS %s) AS %s", name, declared.DuckDB(), name)
	}
	if r.Range == 0 {
		r.Range = defaultRange
	}
	threads, err := db.Threads(ctx)
	if err != nil {
		return 0, err
	}
	if r.Workers == 0 {
		r.Workers = threads
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	reader := &reader{ctx: ctx, cancel: cancel, read: r, columns: converted}

	name := r.File.Name
	f, err := os.Open(r.File.Path)
	if err != nil {
		return 0, fmt.Errorf("the data file %s could not be opened: %w", name, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	reader.file, reader.size = f, info.Size()
	header, start, err := reader.header()
	if err != nil {
		return 0, fmt.Errorf("the header of the data file %s could not be read: %w", name, err)
	}
	reader.width = len(header)
	if reader.places, err = match(name, r.Columns, header); err != nil {
		return 0, err
	}
	started := time.Now()
	spans, err := reader.spans(start)
	if err != nil {
		return 0, err
	}
	if r.Took != nil {
		r.Took(time.Since(started))
	}

	source := &unordered{r: reader, infos: infos, spans: spans}
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	function := fmt.Sprintf("spike_csv_%d", functions.Add(1))
	err = duckdb.RegisterTableUDF(conn, function, duckdb.ParallelChunkTableFunction{
		BindArguments: func(map[string]any, ...any) (duckdb.ParallelChunkTableSource, error) { return source, nil },
	})
	if err != nil {
		return 0, err
	}
	var rows int64
	err = conn.QueryRowContext(ctx, fmt.Sprintf("CREATE TABLE %s AS SELECT %s FROM %s()", sqltext.DuckName(duckTable), strings.Join(selected, ", "), function)).Scan(&rows)

	// Every range is read, or the statement failed. The ranges are gone
	// through in the file's order now, and each record's number is the
	// records of the ranges before its own and its place within its range.
	var before int64
	for _, s := range spans {
		if s.err != nil {
			drop(ctx, db, duckTable)
			if !source.counted(s) {
				return 0, fmt.Errorf("the data file %s could not be read: record %d of the range at byte %d: %w", name, s.records+1, s.from, s.err)
			}
			return 0, fmt.Errorf("the data file %s could not be read: record %d: %w", name, before+s.records+1, s.err)
		}
		for i, m := range s.misfits {
			for j := range m.First {
				m.First[j].Place.Record += before
			}
			converted[i].AddMisfits(m)
		}
		before += s.records
	}
	if err != nil {
		return 0, err
	}
	if err := misfits(name, r.Columns, converted); err != nil {
		drop(ctx, db, duckTable)
		return 0, err
	}
	return rows, nil
}

func drop(ctx context.Context, db *duck.DB, table string) {
	_, _ = db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(table))
}

var functions atomic.Int64

func typeInfo(c tablefunc.Column) (duckdb.TypeInfo, error) {
	switch c.Kind {
	case tablefunc.Integer:
		return duckdb.NewTypeInfo(duckdb.TYPE_BIGINT)
	case tablefunc.Double:
		return duckdb.NewTypeInfo(duckdb.TYPE_DOUBLE)
	case tablefunc.Decimal:
		return duckdb.NewDecimalInfo(uint8(c.Precision), uint8(c.Scale))
	case tablefunc.Boolean:
		return duckdb.NewTypeInfo(duckdb.TYPE_BOOLEAN)
	case tablefunc.Timestamp:
		return duckdb.NewTypeInfo(duckdb.TYPE_TIMESTAMP)
	}
	return duckdb.NewTypeInfo(duckdb.TYPE_VARCHAR)
}

// unordered is the table function's source: the ranges, taken one at a time
// by whichever of DuckDB's threads asks next.
type unordered struct {
	r     *reader
	infos []duckdb.ColumnInfo
	spans []*span
	next  atomic.Int64
}

// thread is one DuckDB thread's side: a worker, and the range it has open.
type thread struct {
	w    *worker
	open *span
}

func (u *unordered) ColumnInfos() []duckdb.ColumnInfo     { return u.infos }
func (u *unordered) Cardinality() *duckdb.CardinalityInfo { return nil }
func (u *unordered) Init() duckdb.ParallelTableSourceInfo {
	return duckdb.ParallelTableSourceInfo{MaxThreads: u.r.read.Workers}
}

func (u *unordered) NewLocalState() any {
	columns := make([]*conversion.Column, len(u.r.columns))
	for i, c := range u.r.columns {
		columns[i] = c.Another()
		columns[i].From(u.r.read.File.Name)
	}
	return &thread{w: &worker{r: u.r, columns: columns, window: window{file: u.r.file, size: u.r.size}}}
}

// counted says every range before s was read to its end, so that the
// number of a record of s is known.
func (u *unordered) counted(s *span) bool {
	for _, before := range u.spans {
		if before == s {
			return true
		}
		select {
		case <-before.done:
		default:
			return false
		}
	}
	return true
}

// FillChunk gives DuckDB the next rows of the thread's range, or of the
// next range nobody has taken.
func (u *unordered) FillChunk(local any, chunk duckdb.DataChunk) error {
	t := local.(*thread)
	for {
		if u.r.ctx.Err() != nil {
			return context.Cause(u.r.ctx)
		}
		if t.open == nil {
			k := int(u.next.Add(1)) - 1
			if k >= len(u.spans) {
				return chunk.SetSize(0)
			}
			t.open = u.spans[k]
			t.w.open(t.open)
		}
		for _, c := range t.w.columns {
			c.NextBatch()
		}
		rows := t.w.convert(t.open, batchRows)
		if rows == 0 {
			s := t.open
			t.open = nil
			t.w.close(s)
			close(s.done)
			if s.err != nil {
				return errors.New("a range of the data file could not be read")
			}
			continue
		}
		for col, c := range t.w.columns {
			if err := write(chunk, col, c, rows); err != nil {
				return err
			}
		}
		return chunk.SetSize(rows)
	}
}

// write puts a converted column's rows into a chunk's vector, with the
// calls tablefunc makes: one for each value.
func write(chunk duckdb.DataChunk, col int, c *conversion.Column, rows int) error {
	holds := c.Holds()
	for row := range rows {
		var err error
		switch {
		case c.IsNull(row):
			err = chunk.SetValue(col, row, nil)
		case holds == conversion.Integers:
			err = duckdb.SetChunkValue(chunk, col, row, c.Int(row))
		case holds == conversion.Decimals && c.IsWide():
			err = duckdb.SetChunkValue(chunk, col, row, c.Wide(row).Big())
		case holds == conversion.Decimals:
			err = duckdb.SetChunkValue(chunk, col, row, c.Int(row))
		case holds == conversion.Floats:
			err = duckdb.SetChunkValue(chunk, col, row, c.Float(row))
		case holds == conversion.Booleans:
			err = duckdb.SetChunkValue(chunk, col, row, c.Bool(row))
		case holds == conversion.Dates:
			err = duckdb.SetChunkValue(chunk, col, row, time.UnixMicro(c.Int(row)*dayMicros).UTC())
		case holds == conversion.Times || holds == conversion.Timestamps:
			err = duckdb.SetChunkValue(chunk, col, row, time.UnixMicro(c.Int(row)).UTC())
		default:
			err = duckdb.SetChunkValue(chunk, col, row, string(c.Text(row)))
		}
		if err != nil {
			return err
		}
	}
	return nil
}
