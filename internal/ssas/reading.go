package ssas

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/xmla"
)

// How a column that declares no type is read (SSAS spec #123, section 10).
// Such a column, an MDX measure, can change type from cell to cell, and the
// server says nothing of it before its rows: what the engine reads from
// each cell is the pipeline's choice, made by a column override.

// ReadAs is what the engine reads from the cells of an undeclared column.
type ReadAs int

const (
	// AsDouble converts every numeric cell to a double, and takes no other
	// cell. It is how a column with no override is read.
	AsDouble ReadAs = iota
	// AsDecimal reads a decimal or integer cell exactly, from its printed
	// text, and takes no other cell: a double would pass through a double.
	AsDecimal
	// AsText keeps each cell as the server printed it, whatever its type.
	AsText
	// AsTime takes only date cells.
	AsTime
)

// Reading says how the cells of one undeclared column are read.
type Reading struct {
	As ReadAs
	// Precision and Scale are those of the decimal an AsDecimal reading
	// reads into, a DECIMAL(Precision,Scale) in the extract table.
	Precision, Scale int
}

// String is the reading as an error names it.
func (r Reading) String() string {
	switch r.As {
	case AsDecimal:
		return fmt.Sprintf("decimal(%d,%d)", r.Precision, r.Scale)
	case AsText:
		return "text"
	case AsTime:
		return "a date"
	}
	return "float"
}

// column is the shared function's column an undeclared column under the
// reading is staged as.
func (r Reading) column(name string) tablefunc.Column {
	col := tablefunc.Column{Name: name, Kind: tablefunc.Double}
	switch r.As {
	case AsDecimal:
		col.Kind, col.Precision, col.Scale = tablefunc.Decimal, r.Precision, r.Scale
	case AsText:
		col.Kind = tablefunc.Text
	case AsTime:
		col.Kind = tablefunc.Timestamp
	}
	return col
}

// cellType names the type a cell of an undeclared column arrived as.
func cellType(kind xmla.Kind) string {
	switch kind {
	case xmla.Int:
		return "an integer cell"
	case xmla.Float:
		return "a double cell"
	case xmla.Decimal:
		return "a decimal cell"
	case xmla.String:
		return "a string cell"
	case xmla.Time:
		return "a date cell"
	case xmla.Bool:
		return "a boolean cell"
	}
	return "a cell of a type scoot does not read"
}

// set decodes one cell of an undeclared column into the batch, read as the
// reading says. A cell that does not fit the reading is an error that names
// the cell's type and never holds its value.
func (r Reading) set(b *tablefunc.Batch, col int, v *xmla.Value) error {
	if v.Kind == xmla.Null {
		b.Null(col)
		return nil
	}
	switch r.As {
	case AsText:
		b.Text(col, v.Text)
		return nil
	case AsTime:
		if v.Kind != xmla.Time {
			return r.refuse(v, "only a date cell is")
		}
		b.Timestamp(col, v.Time.UnixMicro())
		return nil
	case AsDecimal:
		var text string
		switch v.Kind {
		case xmla.Int:
			text = strconv.FormatInt(v.Int, 10)
		case xmla.Decimal:
			text = v.Str
		default:
			return r.refuse(v, "only a decimal or integer cell is read exactly")
		}
		units, wide, err := fixedDecimal(text, r.Precision, r.Scale)
		switch err {
		case errDecimalPlaces:
			return fmt.Errorf("%s has more than %d decimal places, and the column is read as %s: it is not rounded", cellType(v.Kind), r.Scale, r)
		case errDecimalDigits:
			return fmt.Errorf("%s has more than %d digits before the point, and the column is read as %s", cellType(v.Kind), r.Precision-r.Scale, r)
		}
		setDecimal(b, col, units, wide)
		return nil
	}
	var f float64
	switch v.Kind {
	case xmla.Int:
		f = float64(v.Int)
	case xmla.Float:
		f = v.Float
	case xmla.Decimal:
		// A decimal too large for a double is its infinity, which the
		// check before writing meets.
		f, _ = strconv.ParseFloat(v.Str, 64)
		if f == 0 {
			f = 0 // the sign of a zero is not handed on (ADR 0030)
		}
	default:
		return r.refuse(v, "the column declares no type, and with no column override that says how to read it only a number is")
	}
	b.Double(col, f)
	return nil
}

// refuse is the error for a cell whose type the reading does not take.
func (r Reading) refuse(v *xmla.Value, why string) error {
	return errors.New(cellType(v.Kind) + ", and the column is read as " + r.String() + ": " + why)
}
