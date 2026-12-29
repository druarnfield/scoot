// Package suggest makes the one guess scoot makes: the draft of a sheet
// table's declaration, from the cells a workbook stores (file sources spec
// #394, section 22). scoot suggest prints the draft for a person to check; a
// pipeline run never guesses, and nothing here is used by one.
//
// The package is pure: it is handed a workbook's cells and gives a draft's
// text. The format reader fills the cells in and the run's own read shows
// what the draft gives.
package suggest

import "github.com/druarnfield/scoot/internal/filepattern"

// Kind is what a cell holds.
type Kind uint8

const (
	// Text is a cell of text.
	Text Kind = iota
	// Number is a stored number, a date serial among them.
	Number
	// Boolean is TRUE or FALSE.
	Boolean
	// Error is one of Excel's errors, such as #N/A.
	Error
	// ISODate is a date a strict workbook writes as ISO text.
	ISODate
	// NoSavedValue is a formula Excel saved no value with.
	NoSavedValue
)

// Cell is one cell of a sheet.
type Cell struct {
	// Col is its column, from 1.
	Col  int
	Kind Kind
	// Stored is the stored value: the text, the number's digits, TRUE or
	// FALSE, the error's text.
	Stored string
	// Shown is the cell as a person reads it: a number under a number
	// format as that format shows it, and the stored value otherwise.
	Shown string
	// DateFormat says a number's format is one of a date or a time.
	DateFormat bool
	// Head is what the cell reads as a cell of a header, by the run's own
	// reading of one: empty for a cell a run reads no header of.
	Head string
}

// Row is the cells one row holds, in the order of their columns.
type Row struct {
	// N is the row's number on its sheet, from 1.
	N     int
	Cells []Cell
}

// Cells is a block of a sheet's cells, ends included.
type Cells = filepattern.Range

// ExcelTable is an Excel table of a sheet, by its name.
type ExcelTable struct {
	Name string
	At   Cells
}

// Sheet is one sheet of a workbook.
type Sheet struct {
	Name string
	// Hidden says the sheet is hidden, and NoCells that it is a chart sheet
	// or a macro sheet, which a pipeline cannot read.
	Hidden, NoCells bool
	// Rows are the rows that hold a cell, in order: the first of them where
	// CutShort says the sheet holds more.
	Rows     []Row
	CutShort bool
	// Merged are the sheet's merged cells, and ExcelTables its Excel tables.
	Merged      []Cells
	ExcelTables []ExcelTable
}

// DefinedName is a name the whole workbook defines for one block of one
// sheet's cells.
type DefinedName struct {
	Name, Sheet string
	At          Cells
}

// Book is a workbook as the guess reads it.
type Book struct {
	// File is the workbook's name, for the draft's first line.
	File   string
	Sheets []Sheet
	Names  []DefinedName
	// HeaderKey is the rule a column's name is matched to its header by: a
	// column whose name gives its header's key needs no header key of its
	// own.
	HeaderKey func(string) string
}

// Hints are what the person asking says of where the table is.
type Hints struct {
	// Sheet is a sheet's name, or a pattern in Excel's wildcards.
	Sheet string
	// Range is where on the sheet to look, as excel.range is written.
	Range string
	// HeaderFirst and HeaderLast are the header's rows; 0 to have them
	// found.
	HeaderFirst, HeaderLast int
}

// NoDraft is the error of a workbook no draft can be made of, in words for
// whoever asked for one.
type NoDraft struct{ Why string }

func (e *NoDraft) Error() string { return e.Why }
