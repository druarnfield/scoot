package fileread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/filepattern"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/workbook"
)

// The Excel read (file sources spec #394, section 10; ADRs 0026 and 0027).
// scoot's own format reader passes over each sheet the pipeline picks, once.
// The declared read finds the sheet table in it as the rows go by: the
// header is the row, or the rows, that hold every listed column (header.go),
// the rows below it are data until the table ends, and the excel block's
// rules say which of them are dropped. Each cell's stored value goes to the
// one conversion, and the rows to DuckDB through the table function of ADR
// 0015.
//
// Nothing is held but the batch being filled, a few rows above the header
// and the values a column carries from one row to those below it, so a
// failure met at the sheet's end, a zip entry's checksum among them, fails
// the statement that fills the table, which leaves no table. Only a header
// more than one row deep has a sheet passed over twice: its merged cells
// stand after its rows (ADR 0027).

// Excel is the format of a workbook's sheet table.
const Excel = "excel"

// ExcelKeys are the excel block's keys of which sheet is read and which of
// its rows count.
type ExcelKeys struct {
	// Sheet is a sheet's name, or a pattern exactly one sheet fits. Empty
	// reads the one sheet of a workbook that has one.
	Sheet string
	// Sheets is a sheet pattern, which may hold name parts: every sheet
	// that fits it is read. It is given in place of Sheet.
	Sheets string
	// ExcelTable, NamedRange and Range narrow where the table is looked
	// for, and at most one is given: an Excel table by its name, a defined
	// name, or a range as filepattern.ParseRange reads one.
	ExcelTable, NamedRange, Range string
	// HeaderRows is how many rows deep the header is, 1 when it is 0.
	// NoHeader says the sheet table has none: every column is then found by
	// its letter, and its first row is data.
	HeaderRows int
	NoHeader   bool
	// EveryRowHas are the columns every row of data holds. A row without
	// one fails the read unless a rule drops it.
	EveryRowHas []string
	// DropRows are texts: a row with a cell that reads like one is dropped.
	DropRows []string
	// EndsAt is a text: the row that holds it, and all below, are not read.
	// It must be found.
	EndsAt string
	// EndsAtBlankRow ends the table at the first blank row below a row of
	// data.
	EndsAtBlankRow bool
	// Password opens an encrypted workbook; empty where the pipeline
	// declares none. It is a secret: no message holds it.
	Password string
}

// Dropped is how many rows of a sheet table one rule dropped.
type Dropped struct {
	// Rule names the rule: RuleBlank, RuleRepeatedHeader, RuleTotalsRow, or
	// a drop_rows text as RuleDropRows names it.
	Rule string
	Rows int64
}

// The rules that drop a row unasked. RuleHeading is listed only for a read
// with a column that takes a section heading (Column.HeadingIn).
const (
	RuleBlank          = "blank"
	RuleRepeatedHeader = "repeated_header"
	RuleHeading        = "heading"
)

// depth is how many rows deep the header is; 0 for none.
func (k ExcelKeys) depth() int {
	switch {
	case k.NoHeader:
		return 0
	case k.HeaderRows < 1:
		return 1
	}
	return k.HeaderRows
}

// RuleDropRows is the name of the rule of one text of drop_rows.
func RuleDropRows(text string) string { return "drop_rows: " + text }

// excelReader reads the workbooks of a file set one after another. It is
// the filler of one tablefunc.RunFilled, and fills on one goroutine.
type excelReader struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	read   Read
	// columns convert, and hold what did not fit of the whole file set.
	columns []*conversion.Column
	// parts read the texts of the sheet pattern's name parts, one for each
	// of the read's row columns that is one and nil for the others.
	parts []*NamePart
}

func (r *excelReader) Fill(to *tablefunc.Batches) error {
	for _, file := range r.read.Files {
		if err := r.file(to, file); err != nil {
			return err
		}
	}
	return misfits(r.read.Files, r.read.Columns, r.columns)
}

// Stop ends the read: the pass over the open sheet stops at its next row.
func (r *excelReader) Stop() { r.cancel(errStopped) }

// file reads one workbook's sheet table.
func (r *excelReader) file(to *tablefunc.Batches, file DataFile) error {
	if r.ctx.Err() != nil {
		return context.Cause(r.ctx)
	}
	started := time.Now()
	book, f, err := openBook(file, r.read.Excel.Password)
	if err != nil {
		return err
	}
	defer f.Close()
	places, err := sheetsOf(book, r.read.Excel)
	if err != nil {
		return fmt.Errorf("the data file %s %w", file.Name, err)
	}
	for _, c := range r.columns {
		c.From(file.Name)
		c.Dates1904(book.Date1904)
	}
	r.read.watch.file(file.Name, book)
	finished := Finished{File: file.Name, Bytes: file.Size}
	for _, place := range places {
		table, err := r.sheet(to, file, book, place)
		if err != nil {
			return err
		}
		finished.Rows += table.rows
		for i, d := range table.dropped {
			if i == len(finished.Dropped) {
				finished.Dropped = append(finished.Dropped, Dropped{Rule: d.Rule})
			}
			finished.Dropped[i].Rows += d.Rows
		}
	}
	if r.read.FileFinished != nil {
		finished.Took = time.Since(started)
		r.read.FileFinished(finished)
	}
	return nil
}

// openBook opens one data file as a workbook, an encrypted one with the
// password the pipeline declares. Whoever opens it closes the file once
// the workbook is read.
func openBook(file DataFile, password string) (*workbook.Book, *os.File, error) {
	f, err := os.Open(file.Path)
	if err != nil {
		return nil, nil, fmt.Errorf("the data file %s could not be opened: %w", file.Name, pathless(err))
	}
	size, err := f.Seek(0, 2)
	if err != nil {
		f.Close()
		return nil, nil, fmt.Errorf("the data file %s could not be read: %w", file.Name, pathless(err))
	}
	book, err := workbook.Read(file.Name, f, size, workbook.Options{Password: password})
	if err != nil {
		f.Close()
		if errors.Is(err, workbook.ErrNoPassword) {
			return nil, nil, fmt.Errorf("the data file %s could not be read: %w: excel.password declares one, as {env: NAME}", file.Name, err)
		}
		if errors.Is(err, workbook.ErrWrongPassword) {
			// The value is never said, and what most often is wrong with one
			// that looks right is.
			return nil, nil, fmt.Errorf("the data file %s could not be read: %w: the value of excel.password's variable is used as it is, and a line break or a space at its end is part of it", file.Name, err)
		}
		return nil, nil, fmt.Errorf("the data file %s could not be read: %w", file.Name, err)
	}
	return book, f, nil
}

// sheet reads the sheet table of one sheet of a workbook.
func (r *excelReader) sheet(to *tablefunc.Batches, file DataFile, book *workbook.Book, place sheetPlace) (_ *sheetTable, err error) {
	table, err := newSheetTable(r, to, file.Name, book.Sheets[place.sheet].Name, place)
	if err != nil {
		return nil, err
	}
	table.date1904 = book.Date1904
	var layout *workbook.Layout
	r.read.watch.sheet(table, book.Sheets[place.sheet].Hidden())
	defer func() { r.read.watch.done(table, layout, err == nil) }()
	if table.depth > 1 {
		// The merged cells stand after the rows, and the header is read
		// by them: one more pass, which the pass over the rows checks.
		ahead, err := book.Layout(r.ctx, place.sheet)
		if err != nil {
			if r.ctx.Err() != nil {
				return nil, context.Cause(r.ctx)
			}
			return nil, fmt.Errorf("the data file %s could not be read: %w", file.Name, err)
		}
		table.merges(ahead.Merged)
	}
	if layout, err = book.Rows(r.ctx, place.sheet, table.row); err != nil {
		if r.ctx.Err() != nil {
			return nil, context.Cause(r.ctx)
		}
		if _, ours := err.(tableError); ours {
			return nil, err
		}
		return nil, fmt.Errorf("the data file %s could not be read: %w", file.Name, err)
	}
	if err := table.finish(); err != nil {
		return nil, err
	}
	return table, nil
}

// tableError is a failure of the declared read, which names its data file
// and its sheet itself.
type tableError struct{ error }

func (e tableError) Unwrap() error { return e.error }

// The kinds of a listed column, by where its value comes from.
const (
	// ofCell is a cell of the row, or the one above it under fill_down.
	ofCell = iota
	// ofHeading is the section heading above the row (heading_in).
	ofHeading
	// ofBeside is the cell beside a label above the table (right_of).
	ofBeside
)

// held is a cell kept from the row it stood on, for the rows below it: the
// value a column fills down, a section heading, or the cell beside a label.
type held struct {
	has  bool
	cell workbook.Cell
	at   conversion.Place
	// bad says it did not fit its column's type, which is said once: the
	// rows that take it after that are given nothing.
	bad bool
}

// sheetTable is the declared read of one sheet: where its header is, which
// of its rows are data, and each of those on its way to DuckDB.
type sheetTable struct {
	r    *excelReader
	to   *tablefunc.Batches
	keys ExcelKeys
	// in says where the table is, as a message begins.
	in          string
	file, sheet string
	// bounds are the cells looked in, and depth how many rows deep the
	// header is.
	bounds filepattern.Range
	depth  int
	// totals are the totals rows of the Excel table read (excel_totals.go).
	totals totalsRows
	// parts are the values of the read's row columns that are name parts of
	// the sheet pattern, by the row column's place.
	parts []string

	// The listed columns. kind says where each one's value comes from; col
	// is its column on the sheet, 0 until the header is found, for an
	// optional column the sheet lacks and for one that is no cell of the
	// row. over is the listed column a heading column's headings stand in,
	// and text the pattern of its headings or of a label column's label.
	kind    []int
	col     []int32
	over    []int
	text    []textPattern
	holds   []held
	fills   []int
	besides []int
	heading []int
	// byCol says which listed columns each column of the sheet is.
	byCol [][]int

	header headerSearch

	// The rows below the header. last is the number of the last one seen,
	// and ended says the table is over.
	last     int32
	ended    bool
	endFound bool
	rows     int64
	dropped  []Dropped
	// headingRule and dropRules are the places in dropped of the headings
	// and of the first text of drop_rows.
	headingRule, dropRules int
	must                   []int
	drops                  []textPattern
	endsAt                 textPattern
	// lacking are the first rows without a column of every_row_has, and
	// lacked how many there were.
	lacking []string
	lacked  int64

	// hidden says the row being taken is hidden, which only a preview asks.
	hidden bool

	batch   *tablefunc.Batch
	cells   []*workbook.Cell
	scratch []rune
	elapsed map[*workbook.Format]bool
	// shown reads the number formats and shows a header cell that holds a
	// number, in the date system of the workbook, which date1904 says.
	shown    *shownAs
	date1904 bool
}

func newSheetTable(r *excelReader, to *tablefunc.Batches, file string, sheet string, place sheetPlace) (*sheetTable, error) {
	columns := r.read.Columns
	n := len(columns)
	t := &sheetTable{
		r: r, to: to, keys: r.read.Excel, file: file, sheet: sheet, bounds: place.cells, depth: r.read.Excel.depth(),
		in:   fmt.Sprintf("the data file %s, sheet %s", file, strconv.Quote(sheet)),
		kind: make([]int, n), col: make([]int32, n), over: make([]int, n), text: make([]textPattern, n), holds: make([]held, n),
		cells: make([]*workbook.Cell, n), elapsed: map[*workbook.Format]bool{}, headingRule: -1,
		shown: newShownAs(r.read.Block), totals: totalsOf(place),
	}
	for i, c := range columns {
		switch {
		case c.HeadingIn != "":
			t.kind[i], t.over[i] = ofHeading, slices.IndexFunc(columns, func(o Column) bool { return strings.EqualFold(o.Name, c.HeadingIn) })
			if t.over[i] < 0 || columns[t.over[i]].HeadingIn != "" || columns[t.over[i]].RightOf != "" {
				return nil, fmt.Errorf("column %s: heading_in: %s is not a listed column that is read from a cell of the row", c.Name, c.HeadingIn)
			}
			t.text[i] = newTextPattern(c.Like)
			t.heading = append(t.heading, i)
		case c.RightOf != "":
			t.kind[i], t.text[i] = ofBeside, newTextPattern(c.RightOf)
			t.besides = append(t.besides, i)
		case c.FillDown:
			t.fills = append(t.fills, i)
		}
	}
	t.dropped = []Dropped{{Rule: RuleBlank}, {Rule: RuleRepeatedHeader}}
	if len(t.heading) > 0 {
		t.headingRule = len(t.dropped)
		t.dropped = append(t.dropped, Dropped{Rule: RuleHeading})
	}
	t.dropRules = len(t.dropped)
	for _, text := range t.keys.DropRows {
		t.drops = append(t.drops, newTextPattern(text))
		t.dropped = append(t.dropped, Dropped{Rule: RuleDropRows(text)})
	}
	t.endsAt = newTextPattern(t.keys.EndsAt)
	for _, name := range t.keys.EveryRowHas {
		for i, c := range columns {
			if strings.EqualFold(c.Name, name) {
				t.must = append(t.must, i)
			}
		}
	}
	if err := t.nameParts(place); err != nil {
		return nil, err
	}
	t.header.init(t)
	if t.depth == 0 {
		if err := t.byLetter(); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// nameParts reads the texts the sheet's name gives the sheet pattern's name
// parts, each as its column's type.
func (t *sheetTable) nameParts(place sheetPlace) error {
	t.parts = make([]string, len(t.r.read.RowColumns))
	for i, c := range t.r.read.RowColumns {
		if c.From != SheetPart {
			continue
		}
		at := slices.IndexFunc(place.partNames, func(name string) bool { return strings.EqualFold(name, c.Name) })
		if at < 0 {
			return fmt.Errorf("column %s: sheets has no name part {%s} to take its value from", c.Name, c.Name)
		}
		value, reason := t.r.parts[i].Read(place.parts[at])
		if reason != "" {
			return tableError{fmt.Errorf("%s: the name part %s of the sheet's name is %s, which %s (%s)",
				t.in, c.Name, strconv.Quote(place.parts[at]), reason, t.r.parts[i].Type())}
		}
		t.parts[i] = value
	}
	return nil
}

// byLetter places every column of a sheet table with no header, whose
// first row is data.
func (t *sheetTable) byLetter() error {
	for i, c := range t.r.read.Columns {
		switch {
		case t.kind[i] != ofCell:
		case c.Position == 0:
			return fmt.Errorf("column %s: a sheet table with no header is read by letter, and the column gives no column: the letter it is found by", c.Name)
		default:
			t.place(i, int32(c.Position))
		}
	}
	t.header.found = true
	t.last = int32(t.bounds.Row1) - 1
	return nil
}

// place says which column of the sheet a listed column is.
func (t *sheetTable) place(listed int, col int32) {
	t.col[listed] = col
	for int(col) >= len(t.byCol) {
		t.byCol = append(t.byCol, nil)
	}
	t.byCol[col] = append(t.byCol[col], listed)
	slices.SortStableFunc(t.fills, func(a, b int) int { return int(t.col[a]) - int(t.col[b]) })
}

// row takes the sheet's next row that holds a cell.
func (t *sheetTable) row(row *workbook.Row) error {
	switch {
	case int(row.N) < t.bounds.Row1:
		return nil
	case t.ended:
		t.r.read.watch.below(row.N)
		return nil
	case int(row.N) > t.bounds.Row2:
		err := t.end()
		t.r.read.watch.pastTheCells(row.N)
		return err
	}
	t.hidden = row.Hidden
	cells := t.within(row.Cells)
	switch {
	case len(cells) == 0:
		return nil // a row with nothing in the cells looked in is a row the sheet does not hold
	case !t.header.found:
		return t.above(row.N, cells)
	case t.totalsRow(row.N, cells):
		return nil
	}
	return t.below(row.N, cells)
}

// within are a row's cells in the columns looked in.
func (t *sheetTable) within(cells []workbook.Cell) []workbook.Cell {
	if t.bounds.Col1 == 1 && t.bounds.Col2 == filepattern.MaxColumn {
		return cells
	}
	from := 0
	for from < len(cells) && int(cells[from].Col) < t.bounds.Col1 {
		from++
	}
	to := from
	for to < len(cells) && int(cells[to].Col) <= t.bounds.Col2 {
		to++
	}
	return cells[from:to]
}

// end ends the table where the cells looked in do.
func (t *sheetTable) end() error {
	if err := t.header.settle(); err != nil {
		return err
	}
	t.ended = true
	return nil
}

// below takes a row below the header.
func (t *sheetTable) below(n int32, cells []workbook.Cell) error {
	// A row the sheet does not hold is a blank row.
	watch := t.r.read.watch
	if gap := int64(n - t.last - 1); gap > 0 {
		if t.blank(t.last+1, gap) {
			watch.below(n)
			return nil
		}
	}
	t.last = n
	if t.keys.EndsAt != "" && t.reads(cells, t.endsAt) {
		t.ended, t.endFound = true, true
		watch.ended(n, EndsAtText, cells)
		return nil
	}
	switch {
	case !t.spread(cells):
		t.blank(n, 1)
		return nil
	case t.header.repeated(t.cells):
		t.dropped[1].Rows++
		watch.dropped(n, RuleRepeatedHeader, cells)
		return nil
	case t.isHeading(n):
		t.dropped[t.headingRule].Rows++
		watch.heading(n)
		return nil
	}
	for i, drop := range t.drops {
		if t.reads(cells, drop) {
			t.dropped[t.dropRules+i].Rows++
			watch.dropped(n, t.dropped[t.dropRules+i].Rule, cells)
			return nil
		}
	}
	for _, listed := range t.must {
		if isBlank(t.cells[listed]) {
			if t.lacked++; len(t.lacking) < conversion.Kept {
				t.lacking = append(t.lacking, fmt.Sprintf("row %d has no %s", n, t.r.read.Columns[listed].Name))
			}
			watch.lacks(n, t.r.read.Columns[listed].Name, cells)
			return nil
		}
	}
	return t.add(n)
}

// spread puts a row's cells under the listed columns they are, and says
// whether any of those holds something.
func (t *sheetTable) spread(cells []workbook.Cell) (filled bool) {
	clear(t.cells)
	for i := range cells {
		cell := &cells[i]
		if int(cell.Col) >= len(t.byCol) {
			break
		}
		for _, listed := range t.byCol[cell.Col] {
			t.cells[listed] = cell
			filled = filled || !isBlank(cell)
		}
	}
	return filled
}

// isHeading says the row is a section heading, and keeps it for the columns
// that take it: of the columns read it holds one cell alone, a text, in the
// column a heading_in names, and it reads like that entry's pattern where
// it gives one.
func (t *sheetTable) isHeading(n int32) bool {
	if len(t.heading) == 0 {
		return false
	}
	var only *workbook.Cell
	for _, cell := range t.cells {
		switch {
		case isBlank(cell) || only != nil && only.Col == cell.Col:
		case only != nil:
			return false
		default:
			only = cell
		}
	}
	if only == nil || !t.readAs(only) {
		return false
	}
	is := false
	for _, listed := range t.heading {
		if t.col[t.over[listed]] != only.Col {
			continue
		}
		// With no pattern only a text is a heading: a boolean or an error
		// alone on its row is one only where a pattern says so.
		if t.text[listed].written == "" && only.Kind != workbook.Text || t.text[listed].written != "" && !t.text[listed].fits(t.scratch) {
			continue
		}
		t.hold(listed, only, n)
		is = true
	}
	return is
}

// hold keeps a cell for the rows below it.
func (t *sheetTable) hold(listed int, cell *workbook.Cell, row int32) {
	h := &t.holds[listed]
	raw := append(h.cell.Raw[:0], cell.Raw...)
	h.cell, h.has, h.bad = *cell, true, false
	h.cell.Raw = raw
	h.at = conversion.Place{Sheet: t.sheet, Row: row, Col: cell.Col}
}

// blank counts the blank rows from one on, and says whether they end the
// table: under ends_at_blank_row the first one below a row of data does.
func (t *sheetTable) blank(first int32, rows int64) (ended bool) {
	if t.keys.EndsAtBlankRow && t.rows > 0 {
		t.ended = true
		t.r.read.watch.ended(first, EndsAtBlankRow, nil)
		return true
	}
	t.dropped[0].Rows += rows
	t.r.read.watch.blank(first, first+int32(rows)-1)
	return false
}

// isBlank says a cell is blank: it is not there, or it holds empty text or
// only spaces.
func isBlank(cell *workbook.Cell) bool {
	return cell == nil || cell.Kind == workbook.Text && len(conversion.Trimmed(cell.Raw)) == 0
}

// reads says whether a cell of the row reads like a pattern.
func (t *sheetTable) reads(cells []workbook.Cell, pattern textPattern) bool {
	for i := range cells {
		if t.readAs(&cells[i]) && len(t.scratch) > 0 && pattern.fits(t.scratch) {
			return true
		}
	}
	return false
}

// readAs puts in scratch what a cell reads as to the texts of drop_rows,
// ends_at, like and right_of, and says whether it reads as anything: a cell
// of text, and a boolean and an error as shown, which is how a null word is
// matched too. A number is not read: it is not shown as its cell shows it.
func (t *sheetTable) readAs(cell *workbook.Cell) bool {
	switch cell.Kind {
	case workbook.Text, workbook.ErrorValue:
		t.scratch = squashed(t.scratch[:0], cell.Raw)
	case workbook.Boolean:
		t.scratch = append(t.scratch[:0], []rune("false")...)
		if len(cell.Raw) == 1 && cell.Raw[0] == '1' {
			t.scratch = append(t.scratch[:0], []rune("true")...)
		}
	default:
		return false
	}
	return true
}

// add converts a row of data and puts it in the batch.
func (t *sheetTable) add(n int32) error {
	if t.batch == nil {
		t.batch = t.to.Empty()
		for _, c := range t.r.columns {
			c.NextBatch()
		}
	}
	// A new value in a column that fills down is kept, and clears those
	// filled down to its right. fills is in the order of the sheet.
	for _, listed := range t.fills {
		if cell := t.cells[listed]; !isBlank(cell) {
			t.hold(listed, cell, n)
			for _, other := range t.fills {
				if t.col[other] > t.col[listed] {
					t.holds[other].has = false
				}
			}
		}
	}
	at := conversion.Place{Sheet: t.sheet, Row: n}
	for i, column := range t.r.columns {
		at.Col = t.col[i]
		switch cell := t.cells[i]; {
		case t.keeps(i):
			t.kept(i, column, at)
		case cell == nil:
			column.Absent(at)
		default:
			column.Cell(t.stored(cell), at)
		}
		hand(t.batch, i, column)
	}
	t.r.read.watch.read(n)
	// The sheet's name, the row's own number on it and the name parts of
	// the sheet pattern, where the pipeline declares a column for any.
	t.r.read.handRow(t.batch, Row{Number: int64(n), Sheet: t.sheet, Parts: t.parts})
	t.batch.Add()
	t.rows++
	if t.batch.Full() {
		return t.flush()
	}
	return nil
}

// keeps says a listed column takes its value from a cell kept from a row
// above: a value filled down, a section heading, or the cell beside a label.
func (t *sheetTable) keeps(listed int) bool {
	return t.kind[listed] != ofCell || t.r.read.Columns[listed].FillDown
}

// kept converts the cell a column keeps from a row above, which is named by
// its own place when it does not fit.
func (t *sheetTable) kept(listed int, column *conversion.Column, at conversion.Place) {
	h := &t.holds[listed]
	if !h.has || h.bad {
		column.Absent(at)
		return
	}
	before := column.Failed()
	column.Cell(t.stored(&h.cell), h.at)
	h.bad = column.Failed() > before
}

// stored is a cell's stored value as the conversion takes one, with its
// number format: a text column loads a number as its format shows it.
func (t *sheetTable) stored(cell *workbook.Cell) conversion.Stored {
	v := t.shown.stored(cell)
	if f := cell.Format; cell.Kind == workbook.Number && f != nil && f.Code != "" {
		is, known := t.elapsed[f]
		if !known {
			is = isTimeFormat(f.Code)
			t.elapsed[f] = is
		}
		v.Elapsed = is
	}
	return v
}

// flush hands the batch being filled to DuckDB.
func (t *sheetTable) flush() error {
	if t.batch == nil {
		return nil
	}
	b := t.batch
	t.batch = nil
	if !t.to.Hand(b) {
		t.r.cancel(errStopped)
		return errStopped
	}
	return nil
}

// finish ends the sheet: what could only be known at its end is said here.
func (t *sheetTable) finish() error {
	if err := t.header.settle(); err != nil {
		return err
	}
	switch {
	case !t.header.found:
		return tableError{t.header.lost()}
	case t.lacked > 0:
		more := ""
		if rest := t.lacked - int64(len(t.lacking)); rest > 0 {
			more = fmt.Sprintf(", and %s more", numtext.Count(rest, "row"))
		}
		return tableError{fmt.Errorf("%s: %s%s. every_row_has says every row of data holds it: a row that is not data is dropped by a text of drop_rows, "+
			"and rows below the table are left out by ends_at or ends_at_blank_row", t.in, list(t.lacking, "and"), more)}
	case t.keys.EndsAt != "" && !t.endFound:
		below := "below the first row looked in"
		if t.depth > 0 {
			below = fmt.Sprintf("below the header, which is row %d,", t.header.bottom)
		}
		return tableError{fmt.Errorf("%s: no cell %s reads %s, where ends_at says the table ends",
			t.in, below, strconv.Quote(t.keys.EndsAt))}
	}
	return t.flush()
}

// same says two cells hold the same thing: the same text but for case and
// spaces, or the same stored value.
func same(a, b *workbook.Cell) bool {
	if a.Kind != b.Kind {
		return false
	}
	if a.Kind == workbook.Text {
		return string(squashed(nil, a.Raw)) == string(squashed(nil, b.Raw))
	}
	return bytes.Equal(a.Raw, b.Raw)
}
