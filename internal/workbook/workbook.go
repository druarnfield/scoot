// Package workbook is scoot's format reader for .xlsx and .xlsm workbooks
// (ADR 0027): Go code of scoot's own, from the zip to the cell. For each
// cell it gives the stored value, the kind, the number format and the
// address; for the workbook, the date system, the sheets with their names,
// kinds and whether each is hidden, defined names, Excel tables, merged
// cells, and hidden rows and columns.
//
// Nothing is read short and nothing is skipped: whatever the reader cannot
// follow fails, naming the workbook, the part and the cell or row. What a
// spreadsheet writer does not write is refused.
//
// An encrypted workbook is decrypted here too, in memory, with the password
// of Options (encrypted.go).
//
// The package imports the standard library only. It does not render a
// number as shown: that is built on top of it.
package workbook

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Limits are what a workbook may unpack to. A workbook past one is refused
// with the limit and the size found.
type Limits struct {
	// Sheet bounds one sheet's part, unpacked.
	Sheet uint64
	// SharedStrings bounds the shared strings' part, unpacked, which is
	// held in memory whole.
	SharedStrings uint64
	// Encrypted bounds an encrypted workbook's file, which is held in
	// memory whole while it is decrypted, and decrypted for as long as the
	// workbook is open.
	Encrypted uint64
}

// DefaultLimits are well above the design size of ADR 0027: a sheet of
// 400,000 rows by 30 columns unpacks to about 0.5 GB, and its shared
// strings to a few megabytes. The workbook itself is about 100 MB.
var DefaultLimits = Limits{Sheet: 4 << 30, SharedStrings: 1 << 30, Encrypted: 1 << 30}

// otherPartLimit bounds each small part the reader takes whole: the
// workbook part, the styles, a table, the relationships. None of a real
// workbook comes near it; it is there so that no part is without a bound.
const otherPartLimit = 256 << 20

// Options are how a workbook is opened.
type Options struct {
	// Limits replace DefaultLimits, each one where it is not nought.
	Limits Limits
	// Password opens an encrypted workbook. Empty is none declared: the
	// fixed password under which Excel encrypts a workbook that opens
	// without a prompt is then tried. It is in no failure of the reader.
	Password string
}

var (
	// ErrEncrypted is wrapped by every failure to open a workbook that is
	// encrypted: ErrNoPassword, ErrWrongPassword, ErrScheme and ErrDamaged
	// say which of the four it is.
	ErrEncrypted = errors.New("the workbook is encrypted")
	// ErrNotWorkbook is wrapped by the failure of a file that is no .xlsx
	// or .xlsm workbook at all.
	ErrNotWorkbook = errors.New("not a workbook")
	// ErrOverLimit is wrapped by the failure of a workbook that would
	// unpack past one of the Limits.
	ErrOverLimit = errors.New("over the limit")
)

// Error is every failure of the reader. It names the workbook and, where
// there is one, the sheet, the part and the place in it.
type Error struct {
	// File is the workbook, as it was named to Open or Read.
	File string
	// Sheet is the name of the sheet the part belongs to, or empty.
	Sheet string
	// Part is the name of the part in the zip, or empty.
	Part string
	// Place is where in the part: a cell, a row, a string.
	Place string
	Err   error
}

func (e *Error) Error() string {
	s := "the workbook " + strconv.Quote(e.File)
	switch {
	case e.Sheet != "" && e.Part != "":
		s += ", sheet " + strconv.Quote(e.Sheet) + " (part " + e.Part + ")"
	case e.Part != "":
		s += ", part " + e.Part
	}
	if e.Place != "" {
		s += ", " + e.Place
	}
	return s + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// Kind says what a cell holds, as the workbook stores it.
type Kind uint8

const (
	// Blank is a cell the sheet does not hold, or holds with no value. The
	// reader hands none out: a row gives only the cells that hold something.
	Blank Kind = iota
	// Number: Raw is the number as the workbook writes it, such as
	// "106.82999999999998" or "4.5E-2".
	Number
	// Text: Raw is the text, which may be empty.
	Text
	// Boolean: Raw is "1" or "0".
	Boolean
	// ErrorValue: Raw is the error as the workbook writes it, such as "#N/A".
	ErrorValue
	// ISODate is a cell of strict Open XML's date type: Raw is ISO 8601 text.
	ISODate
	// FormulaNoValue is a formula with no saved value. Raw is empty.
	FormulaNoValue
)

func (k Kind) String() string {
	return [...]string{"blank", "number", "text", "boolean", "error", "ISO date", "formula with no saved value"}[k]
}

// Format is a number format.
type Format struct {
	// ID is the format's number in the workbook's styles. Below 164 it is
	// one of Excel's built-in formats.
	ID int
	// Code is the format's code, such as "General" or "dd/mm/yyyy". It is
	// empty for a built-in format that the workbook gives no code for and
	// that has none in every language.
	Code string
}

var general = &Format{ID: 0, Code: "General"}

// Cell is one cell that holds something.
type Cell struct {
	// Col is the cell's column, from 1.
	Col  int32
	Kind Kind
	// Format is the number format of the cell's style, never nil. A cell
	// with no style is General.
	Format *Format
	// Raw is the stored value. It is valid only until the function the row
	// was handed to returns.
	Raw []byte
	// off is where Raw starts in the row's buffer while the row is read,
	// or -1.
	off int32
}

// Row is one row of a sheet that holds a cell.
type Row struct {
	// N is the row's number, from 1.
	N      int32
	Hidden bool
	// Cells are the row's cells that hold something, in the order of their
	// columns.
	Cells []Cell
}

// Range is a block of cells, corners included, rows and columns from 1.
type Range struct{ Row1, Col1, Row2, Col2 int32 }

// String gives the range as a sheet writes it, such as "A5:B6".
func (r Range) String() string {
	return CellName(r.Row1, r.Col1) + ":" + CellName(r.Row2, r.Col2)
}

// Columns is a span of columns, ends included, from 1.
type Columns struct{ First, Last int32 }

// Layout is what a sheet's part says beside its cells.
type Layout struct {
	HiddenColumns []Columns
	// Merged are the sheet's merged cells. They stand after the rows in the
	// part, so Rows knows them only once it has passed over every row;
	// Layout reads them ahead.
	Merged []Range
}

// SheetKind says what a sheet is.
type SheetKind uint8

const (
	// SheetOfCells is a sheet a pipeline can read.
	SheetOfCells SheetKind = iota
	ChartSheet
	DialogSheet
	MacroSheet
	// UnknownSheet is a sheet whose relationship is of a type the reader
	// does not know.
	UnknownSheet
)

func (k SheetKind) String() string {
	return [...]string{"sheet", "chart sheet", "dialog sheet", "macro sheet", "sheet of an unknown kind"}[k]
}

// The states a workbook gives a sheet.
const (
	Visible    = "visible"
	Hidden     = "hidden"
	VeryHidden = "veryHidden"
)

// Sheet is one sheet of a workbook, as the workbook part lists it.
type Sheet struct {
	Name string
	Kind SheetKind
	// State is Visible, Hidden or VeryHidden.
	State string
	// Tables are the sheet's Excel tables.
	Tables []Table
	part   string
}

// Hidden reports whether the sheet is hidden, either way.
func (s Sheet) Hidden() bool { return s.State != Visible }

// Table is an Excel table.
type Table struct {
	Name, DisplayName string
	Ref               Range
	// HeaderRows and TotalsRows are how many rows of Ref are each.
	HeaderRows, TotalsRows int
	Columns                []string
}

// DefinedName is a name the workbook defines.
type DefinedName struct {
	Name string
	// Sheet is the index of the sheet the name is local to, or -1.
	Sheet  int
	Hidden bool
	// Refers is what the name refers to, as the workbook writes it.
	Refers string
}

const (
	// MaxRow is the last row a sheet can have: 1,048,576.
	MaxRow = 1 << 20
	// MaxColumn is the last column a sheet can have: 16,384, column XFD.
	MaxColumn = 1 << 14
)

// ColumnName gives "B" for column 2.
func ColumnName(col int32) string {
	var b [8]byte
	i := len(b)
	for col > 0 && i > 0 {
		col--
		i--
		b[i] = byte('A' + col%26)
		col /= 26
	}
	return string(b[i:])
}

// CellName gives "B7" for row 7, column 2.
func CellName(row, col int32) string {
	return ColumnName(col) + strconv.Itoa(int(row))
}

// cfbMagic begins a compound file, which is what an encrypted workbook is
// kept in.
const cfbMagic = "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"

// Open reads everything of the workbook in a file but its sheets' cells.
// The caller closes the Book.
func Open(file string, o Options) (*Book, error) {
	if err := byName(file); err != nil {
		return nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, &Error{File: file, Err: err}
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, &Error{File: file, Err: err}
	}
	b, err := readThrough(file, f, st.Size(), o, tokenizer{})
	if err != nil {
		f.Close()
		return nil, err
	}
	b.closer = f
	return b, nil
}

// Read is Open for a workbook that is held some other way. The name is the
// workbook's, for messages.
func Read(name string, r io.ReaderAt, size int64, o Options) (*Book, error) {
	return readThrough(name, r, size, o, tokenizer{})
}

// byName refuses the two workbook formats that are not read, by the file's
// ending.
func byName(file string) error {
	for _, end := range []string{".xls", ".xlsb"} {
		if strings.HasSuffix(strings.ToLower(file), end) {
			return &Error{File: file, Err: fmt.Errorf("%w scoot reads: it is an %s workbook, and only .xlsx and .xlsm are read", ErrNotWorkbook, end)}
		}
	}
	return nil
}

// sniff tells what is no zip from the file's first bytes, and reports
// whether they are a compound file's.
func sniff(r io.ReaderAt, size int64) (compound bool, err error) {
	if size == 0 {
		return false, fmt.Errorf("%w: the file is empty", ErrNotWorkbook)
	}
	head := make([]byte, 8)
	n, err := r.ReadAt(head, 0)
	if n == 0 && err != nil {
		return false, err
	}
	head = head[:n]
	switch {
	case string(head) == cfbMagic:
		return true, nil
	case strings.HasPrefix(string(head), "PK"):
		return false, nil
	}
	if t := strings.TrimLeft(string(head), " \t\r\n\xEF\xBB\xBF"); strings.HasPrefix(t, "<") {
		return false, fmt.Errorf("%w: it begins as a web page does", ErrNotWorkbook)
	}
	return false, fmt.Errorf("%w: it does not begin as a zip file does", ErrNotWorkbook)
}
