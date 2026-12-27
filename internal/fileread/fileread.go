// Package fileread reads the data files of one file set into an extract
// table (file sources spec #394, section 16, step 4): it holds the format
// readers, and hands every value that arrives as text to the one conversion
// (ADR 0026) before DuckDB is given it, through the table function of ADR
// 0015.
//
// It knows no source kind: a data file is a path on this machine, where a
// local source's files are and where a remote kind's are fetched to.
//
// CSV is the one format built so far.
package fileread

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// CSV is the format of a data file read as text.
const CSV = "csv"

// Column is one column a pipeline declares for its data files.
type Column struct {
	// Name is the column's name in the extract. A data file's column is
	// found by it (HeaderKey).
	Name string
	// Type is the SQL Server type the pipeline declares, from the fixed
	// list of types scoot can write.
	Type     string
	Nullable bool

	// Header, when given, is what its header reads in place of Name: a text
	// or a pattern (headerFits), any one of them.
	Header []string
	// Position is the column's place in the file, from 1, or 0 where its
	// entry gives none. With a header, both must hold.
	Position int
	// Optional says that a file may lack the column, which is then NULL.
	Optional bool
}

// DataFile is one data file of a file set.
type DataFile struct {
	// Name is its name under the source's root, as a message names it.
	Name string
	// Path is where its bytes are on this machine.
	Path string
	// Size is its size in bytes, as its listing gave it.
	Size int64
}

// Finished is one data file read to its end.
type Finished struct {
	// File is the data file's name.
	File string
	// Rows are the rows it gave the extract, and Bytes its size.
	Rows, Bytes int64
	// Took is how long reading and converting it took.
	Took time.Duration
}

// Read is the read of one file set.
type Read struct {
	// Format is the format every file of the set is in.
	Format string
	// Columns are every column the extract has, in its order.
	Columns []Column
	// Files are the file set, in the order they are read.
	Files []DataFile
	// CSV is how a CSV file is written; its zero value is every default.
	CSV CSVKeys
	// FileFinished, when set, is told of each data file read to its end. It
	// is called from another goroutine than Into's, one call at a time.
	FileFinished func(Finished)
}

// MisfitError is the failure of a read some of whose values do not fit the
// types their columns declare. It reports every column, across the whole
// file set.
type MisfitError struct {
	// Values is how many values did not fit.
	Values int64
	report string
}

func (e *MisfitError) Error() string { return e.report }

// Into reads every data file of the set into a new DuckDB table and returns
// how many rows it read. The table's columns are the declared ones, each of
// the DuckDB type its declared type is staged as. Every file is read to its
// end and every column converted before a value that does not fit fails the
// read, with a *MisfitError; a failed read leaves no table.
func (r Read) Into(ctx context.Context, db *duck.DB, duckTable string) (int64, error) {
	rows, err := r.into(ctx, db, duckTable)
	if err != nil && ctx.Err() != nil && !errors.Is(err, context.Cause(ctx)) {
		// DuckDB's word for a statement the cancel interrupted.
		err = fmt.Errorf("%w: %w", context.Cause(ctx), err)
	}
	return rows, err
}

func (r Read) into(ctx context.Context, db *duck.DB, duckTable string) (int64, error) {
	if r.Format != CSV {
		return 0, fmt.Errorf("the format %s is not built: this engine reads only %s", r.Format, CSV)
	}
	if len(r.Columns) == 0 {
		return 0, errors.New("a read of data files needs at least one column")
	}
	into := make([]tablefunc.Column, len(r.Columns))
	converted := make([]*conversion.Column, len(r.Columns))
	selected := make([]string, len(r.Columns))
	for i, c := range r.Columns {
		column, err := conversion.NewColumn(conversion.Spec{Type: c.Type})
		if err != nil {
			return 0, fmt.Errorf("column %s: %w", c.Name, err)
		}
		// Validated, so it parses.
		declared, _ := definition.ParseWritableType(c.Type)
		converted[i], into[i] = column, handed(c.Name, column)
		name := sqltext.DuckName(c.Name)
		selected[i] = fmt.Sprintf("CAST(%s AS %s) AS %s", name, declared.DuckDB(), name)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	converting, err := convertingOn(ctx, db)
	if err != nil {
		return 0, err
	}
	reader := &csvReader{ctx: ctx, cancel: cancel, db: db, read: r, columns: converted, converting: converting}
	return tablefunc.RunFilled(ctx, db, tablefunc.Statement{Table: duckTable, Select: strings.Join(selected, ", ")}, into, reader)
}

// handed is the column of the table function a converted column is handed
// to DuckDB as. A date and a time are handed as timestamps, which the
// statement casts.
func handed(name string, c *conversion.Column) tablefunc.Column {
	out := tablefunc.Column{Name: name}
	switch c.Holds() {
	case conversion.Integers:
		out.Kind = tablefunc.Integer
	case conversion.Decimals:
		out.Kind = tablefunc.Decimal
		out.Precision, out.Scale = c.PrecisionScale()
	case conversion.Floats:
		out.Kind = tablefunc.Double
	case conversion.Booleans:
		out.Kind = tablefunc.Boolean
	case conversion.Dates, conversion.Times, conversion.Timestamps:
		out.Kind = tablefunc.Timestamp
	default:
		out.Kind = tablefunc.Text
	}
	return out
}

const dayMicros = 86_400_000_000

// hand puts a converted column's last row into the batch's row being added.
func hand(b *tablefunc.Batch, at int, c *conversion.Column) {
	row := c.Len() - 1
	if c.IsNull(row) {
		b.Null(at)
		return
	}
	switch c.Holds() {
	case conversion.Integers:
		b.Int(at, c.Int(row))
	case conversion.Decimals:
		if c.IsWide() {
			b.WideDecimal(at, c.Wide(row).Big())
		} else {
			b.Decimal(at, c.Int(row))
		}
	case conversion.Floats:
		b.Double(at, c.Float(row))
	case conversion.Booleans:
		b.Bool(at, c.Bool(row))
	case conversion.Dates:
		b.Timestamp(at, c.Int(row)*dayMicros)
	case conversion.Times, conversion.Timestamps:
		b.Timestamp(at, c.Int(row))
	default:
		b.Text(at, string(c.Text(row)))
	}
}

// misfits is the failure of the columns' values that did not fit, or nil
// when every value fitted.
func misfits(files []DataFile, columns []Column, converted []*conversion.Column) error {
	var total int64
	var reports []string
	for i, c := range converted {
		count, _ := c.Misfits()
		if count == 0 {
			continue
		}
		total += count
		reports = append(reports, c.Report(columns[i].Name))
	}
	if total == 0 {
		return nil
	}
	of := "the data file " + files[0].Name
	if len(files) > 1 {
		of = "the " + numtext.Count(int64(len(files)), "data file") + " read"
	}
	its := "its columns declare"
	if len(files) > 1 {
		its = "their columns declare"
	}
	does := "do"
	if total == 1 {
		does = "does"
	}
	return &MisfitError{Values: total, report: fmt.Sprintf("%s of %s %s not fit the types %s. %s",
		numtext.Count(total, "value"), of, does, its, strings.Join(reports, " "))}
}
