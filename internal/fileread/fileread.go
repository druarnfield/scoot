// Package fileread reads the data files of one file set into an extract
// table (file sources spec #394, section 16, step 4): it holds the format
// readers, and hands every value that arrives as text to the one conversion
// (ADR 0026) before DuckDB is given it, through the table function of ADR
// 0015.
//
// It knows no source kind: a data file is a path on this machine, where a
// local source's files are and where a remote kind's are fetched to.
//
// CSV, Excel and Parquet are the formats built so far. A Parquet file's
// values are typed already, so its reader is DuckDB's own and the conversion
// has no part in it (parquet.go).
package fileread

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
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
	// list of types scoot can write. A column of a Parquet file may declare
	// none: it is then staged under the type its file states.
	Type     string
	Nullable bool
	// Keys are the column's own keys of how its values are written. A
	// Parquet file's values are typed already, and its columns have none.
	Keys Keys

	// Header, when given, is what its header reads in place of Name: a text
	// or a pattern (headerFits), any one of them.
	Header []string
	// Position is the column's place in the file, from 1, or 0 where its
	// entry gives none. With a header, both must hold.
	Position int
	// Optional says that a file may lack the column, which is then NULL.
	Optional bool

	// The keys of a workbook's column that does not come from one cell of
	// its row (file sources spec #394, section 10). FillDown gives a blank
	// cell the value above it. HeadingIn names the listed column a section
	// heading stands in, alone on its row, and Like the pattern such a
	// heading reads like; the heading is the column's value for every row
	// under it. RightOf is a label above the table: the column's value is
	// the cell beside it.
	FillDown      bool
	HeadingIn     string
	Like, RightOf string

	// AsWritten keeps each value of a CSV file as the file writes it, as
	// text and with nothing converted: Type, Nullable and Keys then say
	// nothing. A preview reads a file so.
	AsWritten bool

	// FileType is the type the files of a Parquet file set agreed on for a
	// column that declares none, when their footers were compared: a file
	// that states another fails the read. Empty when they were not.
	FileType string
}

// Keys are a column's own keys of the conversion, and Block those given once
// in the format's block for every column (ADR 0026).
type (
	Keys  = conversion.Keys
	Block = conversion.Block
)

// NamePart reads the text of one name part as its column's type. Whoever has
// a file set read holds one for each: a name part is known before any file
// is opened.
type NamePart = conversion.NamePart

// NewNamePart makes the reader of a name part from the SQL Server type its
// column has and, for a date, how it is written in the name.
func NewNamePart(typ, format string) (*NamePart, error) { return conversion.NewNamePart(typ, format) }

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
	// Dropped are the rows the read's rules dropped, a count for each rule,
	// those that dropped none too. Only a sheet table has rules.
	Dropped []Dropped
}

// RowsDropped is how many rows the rules dropped in all.
func (f Finished) RowsDropped() int64 {
	var rows int64
	for _, d := range f.Dropped {
		rows += d.Rows
	}
	return rows
}

// Read is the read of one file set.
type Read struct {
	// Format is the format every file of the set is in.
	Format string
	// Columns are the columns of the data, in the table's order.
	Columns []Column
	// RowColumns are the file columns the reader fills. They follow Columns
	// in the table.
	RowColumns []RowColumn
	// FileColumns are the names of every file column of the pipeline, those
	// the reader does not fill included: a data file that has a column of
	// one of these names fails the read.
	FileColumns []string
	// Block are the conversion's keys of the format's block.
	Block Block
	// Excel are the excel block's keys of which sheet is read and which of
	// its rows count.
	Excel ExcelKeys
	// Files are the file set, in the order they are read.
	Files []DataFile
	// CSV is how a CSV file is written; its zero value is every default.
	CSV CSVKeys
	// FileFinished, when set, is told of each data file read to its end. It
	// is called from another goroutine than Into's, one call at a time.
	FileFinished func(Finished)
	// FirstRecord, when set, is told the texts of each CSV file's first
	// record, which is its header where it has one, before any column is
	// looked for in it. It is called from another goroutine than Into's.
	FirstRecord func(texts []string)
	// watch, when set, is told what the read of a workbook does with each
	// row of each sheet: the preview of a workbook sets it (sheetwatch.go).
	watch *sheetWatch
}

// MisfitError is the failure of a read some of whose values do not fit the
// types their columns declare. It reports every column, across the whole
// file set: for each, how many values did not fit and the first of them in
// the order of the files.
type MisfitError struct {
	// Values is how many values did not fit.
	Values int64
	// Files is how many data files were read, and File the first's name.
	Files int
	File  string
	// Columns are the columns some value did not fit, in the pipeline's
	// order.
	Columns []ColumnMisfits
}

// ColumnMisfits are the values of one column that did not fit.
type ColumnMisfits struct {
	// Name is the column's name and Type its declared type.
	Name, Type string
	conversion.Misfits
}

func (e *MisfitError) Error() string { return e.said(conversion.Report) }

// Recorded is the failure as scoot's records keep it: each column with its
// count and the places of its first values, and no value, reason or key to
// declare, each of which can hold text from a cell (file sources spec #394,
// section 20). The whole of it is in the run's result and its log.
func (e *MisfitError) Recorded() string {
	return e.said(conversion.Places) + " The values are in the run's log, and are not kept in scoot's records."
}

// said is the failure, with each column as report gives it.
func (e *MisfitError) said(report func(name, typ string, m conversion.Misfits) string) string {
	reports := make([]string, len(e.Columns))
	for i, c := range e.Columns {
		reports[i] = report(c.Name, c.Type, c.Misfits)
	}
	of, its := "the data file "+e.File, "its columns declare"
	if e.Files > 1 {
		of, its = "the "+numtext.Count(int64(e.Files), "data file")+" read", "their columns declare"
	}
	does := "do"
	if e.Values == 1 {
		does = "does"
	}
	return fmt.Sprintf("%s of %s %s not fit the types %s. %s",
		numtext.Count(e.Values, "value"), of, does, its, strings.Join(reports, " "))
}

// Add adds the values that did not fit of a read of the same columns, of
// data files that follow this one's in the file set.
func (e *MisfitError) Add(next *MisfitError) {
	e.Values += next.Values
	e.Files += next.Files
	if e.File == "" {
		e.File = next.File
	}
	for _, c := range next.Columns {
		at := slices.IndexFunc(e.Columns, func(held ColumnMisfits) bool { return held.Name == c.Name })
		if at < 0 {
			// Its place among the columns is not known here: the first
			// read to report a column puts it after those before it.
			e.Columns = append(e.Columns, ColumnMisfits{Name: c.Name, Type: c.Type})
			at = len(e.Columns) - 1
		}
		e.Columns[at].Add(c.Misfits)
	}
}

// Into reads every data file of the set into a new DuckDB table and returns
// how many rows it read. The table's columns are the data's, each of the
// DuckDB type its declared type is staged as, and then the row columns. Every file is read to its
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
	switch r.Format {
	case CSV, Excel:
	case Parquet:
		return r.parquet(ctx, db, duckTable)
	default:
		return 0, fmt.Errorf("the format %s is not built: this engine reads only %s, %s and %s", r.Format, CSV, Excel, Parquet)
	}
	if len(r.Columns) == 0 {
		return 0, errors.New("a read of data files needs at least one column")
	}
	into := make([]tablefunc.Column, len(r.Columns))
	converted := make([]*conversion.Column, len(r.Columns))
	selected := make([]string, len(r.Columns))
	for i, c := range r.Columns {
		column, err := conversion.NewColumn(c.spec(r.Block))
		if err != nil {
			return 0, fmt.Errorf("column %s: %w", c.Name, err)
		}
		converted[i], into[i] = column, handed(c.Name, column)
		name := sqltext.DuckName(c.Name)
		selected[i] = fmt.Sprintf("CAST(%s AS %s) AS %s", name, c.staged(), name)
	}
	ofRows, err := r.rowColumns()
	if err != nil {
		return 0, err
	}
	for _, c := range ofRows {
		into, selected = append(into, c), append(selected, sqltext.DuckName(c.Name))
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var reader tablefunc.Filler
	if r.Format == Excel {
		parts := make([]*NamePart, len(r.RowColumns))
		for i, c := range r.RowColumns {
			if c.From != SheetPart {
				continue
			}
			if parts[i], err = NewNamePart(c.Type, c.Format); err != nil {
				return 0, fmt.Errorf("the name part %s: %w", c.Name, err)
			}
		}
		reader = &excelReader{ctx: ctx, cancel: cancel, read: r, columns: converted, parts: parts}
	} else {
		converting, err := convertingOn(ctx, db)
		if err != nil {
			return 0, err
		}
		reader = &csvReader{ctx: ctx, cancel: cancel, db: db, read: r, columns: converted, converting: converting}
	}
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
func hand(b *tablefunc.Batch, at int, c *conversion.Column) { handAt(b, at, c, c.Len()-1) } //nolint:unused // for a reader that hands each row as it converts it

// handAt puts a row of a converted column into the batch's row being added.
func handAt(b *tablefunc.Batch, at int, c *conversion.Column, row int) {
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
	failure := &MisfitError{Files: len(files)}
	if len(files) > 0 {
		failure.File = files[0].Name
	}
	for i, c := range converted {
		count, first := c.Misfits()
		if count == 0 {
			continue
		}
		failure.Values += count
		failure.Columns = append(failure.Columns, ColumnMisfits{
			Name: columns[i].Name, Type: c.Type(), Misfits: conversion.Misfits{Count: count, First: first},
		})
	}
	if failure.Values == 0 {
		return nil
	}
	return failure
}
