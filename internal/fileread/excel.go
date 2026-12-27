package fileread

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/workbook"
)

// The Excel read (file sources spec #394, section 10; ADRs 0026 and 0027).
// scoot's own format reader passes over the one sheet the pipeline picks,
// once. The declared read finds the sheet table in it as the rows go by: the
// header is the first row that holds every listed column, the rows below it
// are data until the table ends, and the excel block's rules say which of
// them are dropped. Each cell's stored value goes to the one conversion,
// and the rows to DuckDB through the table function of ADR 0015.
//
// Nothing is read ahead and nothing is held but the batch being filled, so
// a failure met at the sheet's end, a zip entry's checksum among them, fails
// the statement that fills the table, which leaves no table.

// Excel is the format of a workbook's sheet table.
const Excel = "excel"

// ExcelKeys are the excel block's keys of which sheet is read and which of
// its rows count.
type ExcelKeys struct {
	// Sheet is a sheet's name, or a pattern exactly one sheet fits. Empty
	// reads the one sheet of a workbook that has one.
	Sheet string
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
}

// Dropped is how many rows of a sheet table one rule dropped.
type Dropped struct {
	// Rule names the rule: RuleBlank, RuleRepeatedHeader, or a drop_rows
	// text as RuleDropRows names it.
	Rule string
	Rows int64
}

// The rules that drop a row unasked.
const (
	RuleBlank          = "blank"
	RuleRepeatedHeader = "repeated_header"
)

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
	f, err := os.Open(file.Path)
	if err != nil {
		return fmt.Errorf("the data file %s could not be opened: %w", file.Name, pathless(err))
	}
	defer f.Close()
	size, err := f.Seek(0, 2)
	if err != nil {
		return fmt.Errorf("the data file %s could not be read: %w", file.Name, pathless(err))
	}
	book, err := workbook.Read(file.Name, f, size, workbook.Options{})
	if err != nil {
		return fmt.Errorf("the data file %s could not be read: %w", file.Name, err)
	}
	at, err := pickSheet(book.Sheets, r.read.Excel.Sheet)
	if err != nil {
		return fmt.Errorf("the data file %s %w", file.Name, err)
	}
	for _, c := range r.columns {
		c.From(file.Name)
		c.Dates1904(book.Date1904)
	}
	table := newSheetTable(r, to, file.Name, book.Sheets[at].Name)
	if _, err := book.Rows(at, table.row); err != nil {
		if r.ctx.Err() != nil {
			return context.Cause(r.ctx)
		}
		return fmt.Errorf("the data file %s could not be read: %w", file.Name, err)
	}
	if err := table.finish(); err != nil {
		return err
	}
	if r.read.FileFinished != nil {
		r.read.FileFinished(Finished{File: file.Name, Rows: table.rows, Bytes: file.Size, Took: time.Since(started), Dropped: table.dropped})
	}
	return nil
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

	// The header. keyOf is each listed column's header key, empty for a
	// column that is no cell of the row; col its column on the sheet, 0
	// until the header is found and for an optional column the sheet lacks;
	// heading the header's text there, squashed.
	keyOf     []string
	col       []int32
	heading   [][]rune
	headerRow int32
	// byCol says which listed columns each column of the sheet is.
	byCol [][]int
	// nearest is the row that held the most listed columns, while no row
	// holds them all.
	nearest struct {
		row    int32
		found  int
		lacked []string
		names  []string
	}

	// The rows below the header. last is the number of the last one seen,
	// and ended says the table is over.
	last     int32
	ended    bool
	endFound bool
	rows     int64
	dropped  []Dropped
	must     []int
	drops    []textPattern
	endsAt   textPattern
	// lacking are the first rows without a column of every_row_has, and
	// lacked how many there were.
	lacking []string
	lacked  int64

	batch   *tablefunc.Batch
	cells   []*workbook.Cell
	scratch []rune
	elapsed map[*workbook.Format]bool
}

func newSheetTable(r *excelReader, to *tablefunc.Batches, file, sheet string) *sheetTable {
	n := len(r.read.Columns)
	t := &sheetTable{
		r: r, to: to, keys: r.read.Excel, file: file, sheet: sheet,
		in:    fmt.Sprintf("the data file %s, sheet %s", file, strconv.Quote(sheet)),
		keyOf: make([]string, n), col: make([]int32, n), heading: make([][]rune, n), cells: make([]*workbook.Cell, n),
		elapsed: map[*workbook.Format]bool{},
	}
	for i, c := range r.read.Columns {
		t.keyOf[i] = HeaderKey(c.Name)
	}
	t.dropped = []Dropped{{Rule: RuleBlank}, {Rule: RuleRepeatedHeader}}
	for _, text := range t.keys.DropRows {
		t.drops = append(t.drops, newTextPattern(text))
		t.dropped = append(t.dropped, Dropped{Rule: RuleDropRows(text)})
	}
	t.endsAt = newTextPattern(t.keys.EndsAt)
	for _, name := range t.keys.EveryRowHas {
		for i, c := range r.read.Columns {
			if strings.EqualFold(c.Name, name) {
				t.must = append(t.must, i)
			}
		}
	}
	return t
}

// row takes the sheet's next row that holds a cell.
func (t *sheetTable) row(row *workbook.Row) error {
	switch {
	case t.ended:
		return nil
	case t.headerRow == 0:
		return t.header(row)
	case row.N&1023 == 0 && t.r.ctx.Err() != nil:
		return context.Cause(t.r.ctx)
	}
	// A row the sheet does not hold is a blank row.
	if gap := int64(row.N - t.last - 1); gap > 0 {
		if t.blank(gap) {
			return nil
		}
	}
	t.last = row.N
	if t.keys.EndsAt != "" && t.reads(row, t.endsAt) {
		t.ended, t.endFound = true, true
		return nil
	}
	clear(t.cells)
	filled := false
	for i := range row.Cells {
		cell := &row.Cells[i]
		if int(cell.Col) >= len(t.byCol) {
			break
		}
		for _, listed := range t.byCol[cell.Col] {
			t.cells[listed] = cell
			filled = filled || !isBlank(cell)
		}
	}
	switch {
	case !filled:
		t.blank(1)
		return nil
	case t.repeatsHeader():
		t.dropped[1].Rows++
		return nil
	}
	for i, drop := range t.drops {
		if t.reads(row, drop) {
			t.dropped[2+i].Rows++
			return nil
		}
	}
	for _, listed := range t.must {
		if isBlank(t.cells[listed]) {
			if t.lacked++; len(t.lacking) < conversion.Kept {
				t.lacking = append(t.lacking, fmt.Sprintf("row %d has no %s", row.N, t.r.read.Columns[listed].Name))
			}
			return nil
		}
	}
	return t.add(row)
}

// blank counts blank rows, and says whether they end the table: under
// ends_at_blank_row the first one below a row of data does.
func (t *sheetTable) blank(rows int64) (ended bool) {
	if t.keys.EndsAtBlankRow && t.rows > 0 {
		t.ended = true
		return true
	}
	t.dropped[0].Rows += rows
	return false
}

// isBlank says a cell is blank: it is not there, or it holds empty text or
// only spaces.
func isBlank(cell *workbook.Cell) bool {
	return cell == nil || cell.Kind == workbook.Text && len(conversion.Trimmed(cell.Raw)) == 0
}

// reads says whether a cell of the row reads like a pattern. Only a cell of
// text is read: a number is not shown as its cell shows it.
func (t *sheetTable) reads(row *workbook.Row, pattern textPattern) bool {
	for i := range row.Cells {
		if cell := &row.Cells[i]; cell.Kind == workbook.Text {
			t.scratch = squashed(t.scratch[:0], cell.Raw)
			if len(t.scratch) > 0 && pattern.fits(t.scratch) {
				return true
			}
		}
	}
	return false
}

// repeatsHeader says the row is the header again, as a sheet laid out for
// printing repeats it: each of its cells in the columns read holds what the
// header holds there.
func (t *sheetTable) repeatsHeader() bool {
	for listed, cell := range t.cells {
		if isBlank(cell) {
			continue
		}
		if cell.Kind != workbook.Text {
			return false
		}
		t.scratch = squashed(t.scratch[:0], cell.Raw)
		if string(t.scratch) != string(t.heading[listed]) {
			return false
		}
	}
	return true
}

// header looks at a row above the table: it is the header when it holds
// every listed column that is not optional.
func (t *sheetTable) header(row *workbook.Row) error {
	columns := t.r.read.Columns
	found := make([][]int, len(columns))
	var names []string
	for at := range row.Cells {
		cell := &row.Cells[at]
		if cell.Kind != workbook.Text {
			continue
		}
		key := HeaderKey(string(cell.Raw))
		if key == "" {
			continue
		}
		names = append(names, string(cell.Raw))
		for i := range columns {
			if t.keyOf[i] == key {
				found[i] = append(found[i], at)
			}
		}
	}
	var lacked []string
	held := 0
	for i, c := range columns {
		switch {
		case t.keyOf[i] == "":
		case len(found[i]) > 0:
			held++
		case !c.Optional:
			lacked = append(lacked, c.Name)
		}
	}
	if len(lacked) > 0 {
		if held > t.nearest.found {
			t.nearest.row, t.nearest.found, t.nearest.lacked, t.nearest.names = row.N, held, lacked, names
		}
		return nil
	}
	if held == 0 {
		return nil // every listed column is optional, and this row names none
	}
	for i, c := range columns {
		if len(found[i]) > 1 {
			one, other := &row.Cells[found[i][0]], &row.Cells[found[i][1]]
			return fmt.Errorf("%s, has two columns for %s in its header, row %d: %s and %s are both headed %s; "+
				"a column is found by its header's name, whatever its case, and with a space, a line break, - and / read as _",
				t.in, c.Name, row.N, workbook.ColumnName(one.Col), workbook.ColumnName(other.Col), strconv.Quote(strings.Join(strings.Fields(string(one.Raw)), " ")))
		}
	}
	// A header that is the name of a file column of the pipeline: two things
	// would have one name.
	for _, name := range t.r.read.FileColumns {
		key := HeaderKey(name)
		for at := range row.Cells {
			if cell := &row.Cells[at]; cell.Kind == workbook.Text && key != "" && HeaderKey(string(cell.Raw)) == key {
				return fmt.Errorf("%s, has a column %s in its header, at %s%d, and %s is a file column of the pipeline: give the file column another name",
					t.in, strconv.Quote(strings.Join(strings.Fields(string(cell.Raw)), " ")), workbook.ColumnName(cell.Col), row.N, name)
			}
		}
	}
	t.headerRow, t.last = row.N, row.N
	for i := range columns {
		if len(found[i]) == 0 {
			continue
		}
		cell := &row.Cells[found[i][0]]
		t.col[i], t.heading[i] = cell.Col, squashed(nil, cell.Raw)
		for int(cell.Col) >= len(t.byCol) {
			t.byCol = append(t.byCol, nil)
		}
		t.byCol[cell.Col] = append(t.byCol[cell.Col], i)
	}
	return nil
}

// add converts a row of data and puts it in the batch.
func (t *sheetTable) add(row *workbook.Row) error {
	if t.batch == nil {
		t.batch = t.to.Empty()
		for _, c := range t.r.columns {
			c.NextBatch()
		}
	}
	at := conversion.Place{Sheet: t.sheet, Row: row.N}
	for i, column := range t.r.columns {
		at.Col = t.col[i]
		if cell := t.cells[i]; cell == nil {
			column.Absent(at)
		} else {
			column.Cell(t.stored(cell), at)
		}
		hand(t.batch, i, column)
	}
	// The sheet's name and the row's own number on it, where the pipeline
	// declares a column for either.
	t.r.read.handRow(t.batch, Row{Number: int64(row.N), Sheet: t.sheet})
	t.batch.Add()
	t.rows++
	if t.batch.Full() {
		return t.flush()
	}
	return nil
}

// stored is a cell's stored value as the conversion takes one.
func (t *sheetTable) stored(cell *workbook.Cell) conversion.Stored {
	v := conversion.Stored{Raw: cell.Raw}
	switch cell.Kind {
	case workbook.Number:
		v.Kind = conversion.Number
		if f := cell.Format; f != nil && f.Code != "" {
			is, known := t.elapsed[f]
			if !known {
				is = isTimeFormat(f.Code)
				t.elapsed[f] = is
			}
			v.Elapsed = is
		}
	case workbook.Boolean:
		v.Kind = conversion.Boolean
	case workbook.ErrorValue:
		v.Kind = conversion.Error
	case workbook.ISODate:
		v.Kind = conversion.ISODate
	case workbook.FormulaNoValue:
		v.Kind = conversion.NoSavedValue
	default:
		v.Kind = conversion.Text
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
	switch {
	case t.headerRow == 0 && t.nearest.found == 0:
		var listed []string
		for i, c := range t.r.read.Columns {
			if t.keyOf[i] != "" {
				listed = append(listed, c.Name)
			}
		}
		return fmt.Errorf("%s, has no header: no row of it holds a header of any listed column (%s); "+
			"the header is the row that holds every listed column that is not optional, and a column is found by its header's name, whatever its case, and with a space, a line break, - and / read as _",
			t.in, strings.Join(listed, ", "))
	case t.headerRow == 0:
		return fmt.Errorf("%s, has no column %s: the header is the row that holds every listed column that is not optional, "+
			"and the nearest row to one is row %d, which names %s",
			t.in, list(t.nearest.lacked, "or"), t.nearest.row, list(shown(fieldsOf(t.nearest.names)), "and"))
	case t.lacked > 0:
		more := ""
		if rest := t.lacked - int64(len(t.lacking)); rest > 0 {
			more = fmt.Sprintf(", and %s more", numtext.Count(rest, "row"))
		}
		return fmt.Errorf("%s: %s%s. every_row_has says every row of data holds it: a row that is not data is dropped by a text of drop_rows, "+
			"and rows below the table are left out by ends_at or ends_at_blank_row", t.in, list(t.lacking, "and"), more)
	case t.keys.EndsAt != "" && !t.endFound:
		return fmt.Errorf("%s: no cell below the header, which is row %d, reads %s, where ends_at says the table ends",
			t.in, t.headerRow, strconv.Quote(t.keys.EndsAt))
	}
	return t.flush()
}

// fieldsOf are a header's names as shown takes them.
func fieldsOf(names []string) []field {
	out := make([]field, len(names))
	for i, name := range names {
		out[i] = field{text: name}
	}
	return out
}
