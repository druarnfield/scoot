package fileread

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/tablefunc"
)

// The file columns only a format reader can fill, because only it knows
// which row it is reading (ADR 0024). They stand after the columns of the
// data, and every format fills them through Read.handRow. A file column that
// is the same for every row of a file (its name, a part of its name) is not
// the reader's: whoever has it read adds that.

// What a RowColumn holds.
const (
	// RowNumber is the row's number in its file: Row.Number.
	RowNumber = "row_number"
	// SheetName is the name of the sheet the row sat on: Row.Sheet.
	SheetName = "sheet_name"
	// SheetPart is a name part of the sheet pattern: the text the sheet's
	// name gives it, read as the column's type (Row.Parts).
	SheetPart = "sheet_name_part"
)

// RowColumn is one file column the reader fills.
type RowColumn struct {
	// Name is the column's name in the extract.
	Name string
	// From is RowNumber, SheetName or SheetPart. The table has the first as
	// BIGINT and the others as VARCHAR: the check before writing converts
	// each to the type its entry declares.
	From string
	// Type and Format are a sheet pattern's name part's alone: the SQL
	// Server type its column has and, for a date, how it is written in the
	// sheet's name. Its value in the table is written as DuckDB casts text
	// to that type.
	Type, Format string
}

// Row is where a row of the extract sat in its data file.
type Row struct {
	// Number is the record's position from 1, the header not counted; in a
	// workbook the sheet's own row number.
	Number int64
	// Sheet is the sheet's name; empty in a format that has none.
	Sheet string
	// Parts are the values of the sheet pattern's name parts, each at the
	// place of its row column; nil where there is none.
	Parts []string
}

// rowColumns are the table function's columns of the read's row columns, in
// their order, which follow those of the data.
func (r Read) rowColumns() ([]tablefunc.Column, error) {
	var out []tablefunc.Column
	for _, c := range r.RowColumns {
		column := tablefunc.Column{Name: c.Name}
		switch {
		case c.From == RowNumber:
			column.Kind = tablefunc.Integer
		case (c.From == SheetName || c.From == SheetPart) && r.Format == Excel:
			column.Kind = tablefunc.Text
		default:
			return nil, fmt.Errorf("column %s: a %s file gives no %s", c.Name, r.Format, c.From)
		}
		out = append(out, column)
	}
	return out, nil
}

// handRow puts the row columns of the batch's row being added, which come
// after the columns of the data.
func (r Read) handRow(b *tablefunc.Batch, row Row) {
	for i, c := range r.RowColumns {
		at := len(r.Columns) + i
		switch c.From {
		case SheetName:
			b.Text(at, row.Sheet)
		case SheetPart:
			b.Text(at, row.Parts[i])
		default:
			b.Int(at, row.Number)
		}
	}
}

// noFileColumn fails a data file one of whose headers is the name of a file
// column, whether the pipeline lists it or not: two things would have one
// name, and an author who wrote the one may have meant the other. The error
// is worded to follow the file's name.
func (r Read) noFileColumn(headers []string) error { return noFileColumn(r.FileColumns, headers) }

func noFileColumn(fileColumns, headers []string) error {
	for _, name := range fileColumns {
		key := HeaderKey(name)
		for i, header := range headers {
			if key != "" && HeaderKey(header) == key {
				return &shapeError{
					said:     fmt.Sprintf("has a column %q, the %s, and %s is a file column of the pipeline: give the file column another name", header, ordinal(i+1), name),
					recorded: fmt.Sprintf("has a column, the %s, with the name of %s, a file column of the pipeline: give the file column another name", ordinal(i+1), name),
				}
			}
		}
	}
	return nil
}
