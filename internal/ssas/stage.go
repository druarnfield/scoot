package ssas

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/xmla"
)

// The rows reach DuckDB through the shared table function (ADR 0015): this
// package decodes each cell once into a typed column of the function's
// batches.

// columnOf is the shared function's column a declared column of a kind is
// staged as: the table of the SSAS spec #123, section 10. It reports false
// for a kind with none.
func columnOf(name string, kind xmla.Kind) (tablefunc.Column, bool) {
	col := tablefunc.Column{Name: name}
	switch kind {
	case xmla.Int:
		col.Kind = tablefunc.Integer
	case xmla.Float:
		col.Kind = tablefunc.Double
	case xmla.Decimal:
		col.Kind, col.Precision, col.Scale = tablefunc.Decimal, decimalWidth, decimalScale
	case xmla.String:
		col.Kind = tablefunc.Text
	case xmla.Time:
		col.Kind = tablefunc.Timestamp
	case xmla.Bool:
		col.Kind = tablefunc.Boolean
	default:
		return col, false
	}
	return col, true
}

// Stage reads the statement's rows into a new DuckDB table, as one DuckDB
// statement, and returns how many it read. The table's columns are the
// statement's in its order, under the names how gives, each as the DuckDB
// type of its declared type. A column that declares none is read as its
// Reading says: with none, as a double. A cell that does not fit its reading
// fails the statement, naming the column, the row and the cell's type. A
// statement that ends in error, even after its last row, fails the DuckDB
// statement and leaves no table. The rows so far are counted into the
// context's counter (duck.CountRows), and taken back out if the statement
// fails. A statement is staged once.
func (s *Statement) Stage(ctx context.Context, db *duck.DB, duckTable string, how Staging) (int64, error) {
	return s.stage(ctx, db, duckTable, how, nil, true)
}

// Staging says how the columns of a statement are staged: under which
// names, and how a column is read or converted on its way. Each holds an
// entry for each of the statement's columns, in order.
type Staging struct {
	// Names are the columns' names in the extract table.
	Names []string
	// Readings say how a column that declares no type is read: a Reading
	// for each of the statement's columns, in order. It may be nil or
	// short, and a column with none is read as a double.
	Readings []Reading
	// Conversions hold, for a column whose type the pipeline overrides,
	// the type it declares; nil for any other column. It may be nil or
	// short, and only a chunked extract gives any.
	Conversions []*Conversion
}

// Conversion is the type a column override declares for a column of a
// chunked extract. Each chunk's statement converts a column the first chunk
// value's schema block declares a type for to it, so the extract table has
// the override's type whatever each chunk declares (SSAS spec #123, section
// 10). A column with no declared type is read as its Reading says, in every
// chunk, and is not converted here.
type Conversion struct {
	// Type is the type as a message names it, and DuckDB the DuckDB type
	// the column is converted to.
	Type, DuckDB string
}

// conversion is the column's conversion, or nil.
func (g Staging) conversion(i int) *Conversion {
	if i < len(g.Conversions) {
		return g.Conversions[i]
	}
	return nil
}

// stage is Stage when it creates the table, and otherwise inserts the
// statement's rows into the extract table that is already there. With a
// table to agree with, the statement's schema block is compared with that
// table's columns first: a later chunk's is, and so is the first chunk's
// when it is read again. Either way it is one DuckDB statement of its own,
// on a DuckDB connection of its own, which leaves none of its rows when it
// fails (ADR 0011).
func (s *Statement) stage(ctx context.Context, db *duck.DB, duckTable string, how Staging, into *extractTable, create bool) (staged int64, err error) {
	if s.staged || s.conn.statement != s {
		return 0, errors.New("ssas: the statement's rows are no longer there to stage")
	}
	s.staged = true
	// Whatever happens, the rows are not left open on the connection.
	defer s.Close()

	// The rows so far are the caller's to report. A statement that fails
	// leaves none of its rows, so it takes back the ones it counted: a
	// chunk that is read again is not counted twice.
	var counted atomic.Int64
	defer func() {
		if err != nil {
			duck.UncountRows(ctx, counted.Load())
		}
	}()

	// The DuckDB statement runs under both contexts: the caller's, and the
	// statement's own, which carries the time limit. Either ending stops
	// the other, so the socket is closed whichever it was.
	run, end := context.WithCancelCause(duck.CountRows(ctx, &counted))
	defer end(nil)
	defer context.AfterFunc(ctx, func() { s.stop(context.Cause(ctx)) })()
	defer context.AfterFunc(s.ctx, func() { end(context.Cause(s.ctx)) })()

	a, err := s.attempt(run, how, into)
	if err != nil {
		return 0, err
	}
	n, err := tablefunc.Run(run, db, tablefunc.Statement{Table: duckTable, Insert: !create, Select: a.selected}, a.columns, a)
	markEnded()
	// Why the statement was stopped, if it was. A reader the shared
	// function stopped because DuckDB had ended is no cause of it.
	cause := context.Cause(run)
	if errors.Is(cause, errStatementEnded) {
		cause = nil
	}
	switch {
	case errors.Is(err, tablefunc.ErrEndedEarly):
		return 0, errors.New("ssas: the DuckDB statement ended before the statement's rows did")
	case err != nil:
		return 0, stopped(cause, a.refusal(err))
	}
	return n, nil
}

// extractTable is the extract table a later chunk's rows are inserted into:
// what its insert must agree with (SSAS spec #123, section 9).
type extractTable struct {
	// columns are those of the first chunk value's schema block, which
	// fixed the table's, and how says how they were staged.
	columns []xmla.Column
	how     Staging
	// first is that chunk value, and fixes what a message calls it: the first
	// chunk value, or the first with a row when MDX chunks before it had none.
	first ChunkValue
	fixes string
}

// declared is a column's declared type as a message names it.
func declared(col xmla.Column) string {
	if col.XSDType == "" {
		return "no declared type"
	}
	return col.XSDType
}

// agree compares the chunk's schema block with the extract table's columns,
// before its insert starts. The columns must be the same ones in the same
// order, by the names the server gave them: those are all a chunk's column
// has, so a message about a column that is not the table's gives the
// server's names. For each column it returns the kind the function hands
// DuckDB, and for a column the chunk declares another type for, the error
// that a value in it is, which names the column as the extract table does:
// the chunk may hold none. A column whose type the pipeline overrides is
// left out of the comparison: it is handed over as the chunk declares it,
// and DuckDB converts it in the chunk's statement.
func (t *extractTable) agree(columns []xmla.Column) (kinds []xmla.Kind, disagree []error, err error) {
	for i, col := range columns {
		if i >= len(t.columns) {
			return nil, nil, fmt.Errorf("the chunk's statement returned the column %s, which that of %s, %s, did not: %[2]s fixes the extract table's columns", col.Name, t.fixes, t.first)
		}
		if at := t.columns[i]; col.Name != at.Name {
			return nil, nil, fmt.Errorf("column %d of the chunk's statement is %s, and in that of %s, %s, it is %s: %[3]s fixes the extract table's columns", i+1, col.Name, t.fixes, t.first, at.Name)
		}
	}
	if len(columns) < len(t.columns) {
		return nil, nil, fmt.Errorf("the chunk's statement returned no column %s, which that of %s, %s, did: %[2]s fixes the extract table's columns", t.columns[len(columns)].Name, t.fixes, t.first)
	}
	kinds, disagree = make([]xmla.Kind, len(columns)), make([]error, len(columns))
	for i, col := range columns {
		at := t.columns[i]
		kinds[i] = col.Type
		if col.Type == at.Type || t.how.conversion(i) != nil {
			continue
		}
		kinds[i] = at.Type
		disagree[i] = fmt.Errorf("column %s is %s in the chunk and %s in the extract table, whose columns %s, %s, fixed. "+
			"A chunk may declare another type only for a column it holds no value in, and the server types a column with no value xsd:long: "+
			"declare the column's type under the pipeline's columns, or put first a chunk value that has data in it",
			t.how.Names[i], declared(col), declared(at), t.fixes, t.first)
	}
	return kinds, disagree, nil
}

// errStatementEnded is the cause the statement's own context is ended with
// when the DuckDB statement has ended before its rows: nobody reads them.
var errStatementEnded = errors.New("ssas: the DuckDB statement has ended")

// attempt is one staging of the statement's rows: the columns the shared
// function returns, the select list over them, and the reader that decodes
// the rows into its batches.
type attempt struct {
	rows *xmla.Rows
	conn *Connection
	// stop ends the statement's own context, which closes the socket.
	stop context.CancelCauseFunc

	names []string
	kinds []xmla.Kind
	// readings holds, for a column of kind xmla.None, how its cells are
	// read.
	readings []Reading
	columns  []tablefunc.Column
	// arrived is how many rows the reader has read from the server.
	arrived int64
	// disagree is, for a column a chunk declares another type for than the
	// extract table has, the error a value in it is; nil for an attempt
	// that creates its table.
	disagree []error
	// selected is the select list of the DuckDB statement, and refusals
	// the errors it raises for a value that does not convert.
	selected string
	refusals []string
}

// attempt is the state of one staging of the statement's rows, its columns
// staged as how says, into a new table or into the one that is there.
func (s *Statement) attempt(ctx context.Context, how Staging, into *extractTable) (*attempt, error) {
	columns := s.schema()
	kinds := make([]xmla.Kind, len(columns))
	for i, col := range columns {
		kinds[i] = col.Type
	}
	// The columns of the extract table: this statement's, or those of the
	// first chunk value's.
	table := columns
	var disagree []error
	if into != nil {
		var err error
		if kinds, disagree, err = into.agree(columns); err != nil {
			return nil, err
		}
		table = into.columns
	}
	names := how.Names
	if len(names) != len(columns) {
		return nil, fmt.Errorf("ssas: %d names for the statement's %d columns", len(names), len(columns))
	}
	a := &attempt{rows: s.rows, conn: s.conn, stop: s.stop, disagree: disagree}
	var converted []string
	for i, col := range columns {
		var reading Reading
		column, ok := columnOf(names[i], kinds[i])
		if kinds[i] == xmla.None {
			if i < len(how.Readings) {
				reading = how.Readings[i]
			}
			column = reading.column(names[i])
			if err := column.Valid(); err != nil {
				return nil, fmt.Errorf("column %s cannot be read as %s: %w", names[i], reading, err)
			}
		} else if !ok {
			return nil, fmt.Errorf("column %s is %s, which is not staged", names[i], col.XSDType)
		}
		a.names = append(a.names, names[i])
		a.kinds = append(a.kinds, kinds[i])
		a.readings = append(a.readings, reading)
		a.columns = append(a.columns, column)
		// An overridden column the extract table's schema block declares
		// a type for is converted to the override's in the statement. A
		// value that does not convert fails it, with an error of scoot's
		// own that names the column and never holds the value.
		if to := how.conversion(i); to != nil && table[i].Type != xmla.None {
			q := sqltext.DuckName(names[i])
			refusal := fmt.Sprintf("column %s holds a value that does not convert to %s, the type the pipeline's columns declare for it", names[i], to.Type)
			// The error DuckDB raises opens with a mark that numbers the
			// refusal, which is how it is known again whatever DuckDB
			// writes around it and however it writes the name.
			mark := fmt.Sprintf(refusalMark, len(a.refusals))
			a.refusals = append(a.refusals, refusal)
			converted = append(converted, fmt.Sprintf("CASE WHEN %[1]s IS NOT NULL AND TRY_CAST(%[1]s AS %[2]s) IS NULL THEN error(%[3]s) ELSE CAST(%[1]s AS %[2]s) END AS %[1]s",
				q, to.DuckDB, sqltext.String(mark+refusal)))
		}
	}
	a.selected = "*"
	if converted != nil {
		a.selected = "* REPLACE (" + strings.Join(converted, ", ") + ")"
	}
	return a, nil
}

// refusal is the error of a DuckDB statement that failed with err: the
// attempt's own words when it was a value that does not convert, since
// DuckDB puts its own around them.
func (a *attempt) refusal(err error) error {
	for i, refusal := range a.refusals {
		if strings.Contains(err.Error(), fmt.Sprintf(refusalMark, i)) {
			return errors.New(refusal)
		}
	}
	return err
}

// errNoPrintedText is why a cell read as the server printed it fails the
// read when its reply came as binary XML: the client hands on no printed
// text from one (xmla.Value.Text), and an empty text is never landed in its
// place. It never holds the cell's value.
var errNoPrintedText = errors.New("the cell came in a binary XML reply, which does not carry the text the server printed, " +
	"and the column is read as text: set `response_encoding: text` on the source to read it as text")

// refusalMark opens the error a statement raises for a value that does not
// convert: the number of the attempt's refusal, in a form no column name or
// type is written in.
const refusalMark = "scoot refusal #%d#: "

// Read is the attempt as the shared function's reader: it decodes the rows
// from the server, a row at a time, into the batch. A cell that does not
// fit its column fails the statement, naming the column, and for an
// undeclared column the row. The rows ending in error fail it too, said
// with how many had arrived.
func (a *attempt) Read(b *tablefunc.Batch) (bool, error) {
	for !b.Full() {
		markReading()
		if !a.rows.Next() {
			markHanding()
			if err := a.rows.Err(); err != nil {
				return false, a.conn.rowsFailure(err, a.arrived)
			}
			return false, nil
		}
		markFilling()
		a.arrived++
		for col, v := range a.rows.Row() {
			if a.disagree != nil && a.disagree[col] != nil && v.Kind != xmla.Null {
				return false, a.disagree[col]
			}
			if kind := a.kinds[col]; kind == xmla.None {
				if a.readings[col].As == AsText && v.Kind != xmla.Null && a.rows.Binary() {
					return false, fmt.Errorf("column %s, row %d: %w", a.names[col], a.arrived, errNoPrintedText)
				}
				if err := a.readings[col].set(b, col, &v); err != nil {
					return false, fmt.Errorf("column %s, row %d: %w", a.names[col], a.arrived, err)
				}
			} else if err := setValue(b, col, kind, &v); err != nil {
				return false, fmt.Errorf("column %s: %w", a.names[col], err)
			}
		}
		b.Add()
	}
	markHanding()
	return true, nil
}

// Stop closes the socket, where the reader waits on the server.
func (a *attempt) Stop() { a.stop(errStatementEnded) }
