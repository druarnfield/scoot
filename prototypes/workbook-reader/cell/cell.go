// Package cell holds the few types the format reader and the conversion share.
// PROTOTYPE for issue #381. Throwaway code, not product code.
package cell

// Kind says what a cell holds, as the workbook stores it.
type Kind uint8

const (
	// Blank is a cell that is not there. The reader never hands one out;
	// the conversion uses it for a column with no cell on a row.
	Blank Kind = iota
	// Number: Raw is the number as the file writes it, e.g. "106.82999999999998" or "4.5E-2".
	Number
	// Text: Raw is the text, entities and _xHHHH_ escapes decoded. May be empty.
	Text
	// Bool: Raw is "1" or "0".
	Bool
	// Error: Raw is the error as written, e.g. "#N/A".
	Error
	// ISODate: a strict Open XML cell of type date. Raw is ISO 8601 text.
	ISODate
	// FormulaNoValue: a formula with no saved value. Raw is empty.
	FormulaNoValue
)

func (k Kind) String() string {
	return [...]string{"blank", "number", "text", "boolean", "error", "isodate", "formula-no-value"}[k]
}

// Value is one cell as the conversion sees it. Raw is only valid until the
// reader moves to the next row, so anything kept must be copied.
type Value struct {
	Kind Kind
	Raw  []byte
	// Format is the cell's number format code as the workbook's styles give
	// it ("General", "0.00", "dd/mm/yyyy", ...). It matters only where a cell
	// is read as shown.
	Format string
}
