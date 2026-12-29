package fileread

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/filepattern"
	"github.com/druarnfield/scoot/internal/workbook"
)

// The preview of a workbook (file sources spec #394, section 22): each sheet
// the pipeline reads, row by row, with what became of each row. The workbook
// is read by the read a run makes of it, Read.Into, which tells a watch what
// it does with each row as it does it: so which row is the header, which is
// dropped and where the table ends are the run's own decisions, and what the
// read fails with is the run's own failure. The values of the rows shown are
// then converted once more, one at a time, by the conversion a run uses.

// What became of a row of a sheet: SheetRow.What.
const (
	// RowAbove is a row above the header, or one of a sheet whose header was
	// not found.
	RowAbove = "above"
	// RowHeader is a row of the header.
	RowHeader = "header"
	// RowRead is a row of data.
	RowRead = "read"
	// RowDropped is a row a rule dropped: SheetRow.Rule names it, as a run's
	// log does.
	RowDropped = "dropped"
	// RowHeading is a section heading a heading_in column takes.
	RowHeading = "heading"
	// RowBlank is a blank row.
	RowBlank = "blank"
	// RowLacks is a row without a column of every_row_has, which fails a
	// run.
	RowLacks = "lacks"
	// RowEnd is the row the table ends at: SheetRow.Rule says why.
	RowEnd = "end"
	// RowBelow is a row below the end.
	RowBelow = "below"
	// RowAsStored is a row of a sheet nothing is declared of: its cells as
	// the workbook stores them.
	RowAsStored = "as_stored"
)

// Why a sheet table ended: SheetPreview.Ended.
const (
	// EndsAtText is the row that holds the text of ends_at.
	EndsAtText = "ends_at"
	// EndsAtBlankRow is the first blank row below a row of data.
	EndsAtBlankRow = "ends_at_blank_row"
	// EndsWithCells is the end of the cells looked in.
	EndsWithCells = "cells"
	// EndsWithSheet is the end of the sheet.
	EndsWithSheet = "sheet"
)

// SheetsPreview is what one workbook holds, and what a run would make of it.
type SheetsPreview struct {
	// Sheets are the sheets the pipeline reads, in the workbook's order, as
	// far as the read got.
	Sheets []SheetPreview
	// Failure is what a run that reads the workbook fails with, in its
	// words; nil when a run would read it.
	Failure error
}

// SheetPreview is one sheet of a workbook, row by row.
type SheetPreview struct {
	Name string
	// Hidden says the sheet is hidden. Note says why a sheet nothing is
	// declared of has no rows to show: it is a chart sheet.
	Hidden bool
	Note   string
	// Cells are the cells looked in, as a range is written; empty for the
	// whole sheet.
	Cells string
	// HeaderTop and HeaderBottom are the header's rows; 0 where it was not
	// found, and in a sheet table with none.
	HeaderTop, HeaderBottom int
	// Columns are where each column of the data was found, in the read's
	// order, and Parts what the sheet's name gives each name part of the
	// sheet pattern.
	Columns []SheetColumn
	Parts   []SheetNamePart
	// NotLoaded are the headed columns no column of the read takes.
	NotLoaded []HeaderColumn
	// HiddenRows are the hidden rows that were read as data, and
	// HiddenColumns the hidden columns a column of the read is in, by
	// letter: both are loaded as any other.
	HiddenRows    []RowSpan
	HiddenColumns []string
	// Read is how many rows of data the sheet gave, and Dropped how many
	// each rule dropped, as a run's log counts them.
	Read    int64
	Dropped []Dropped
	// Ended says why the table ended, and EndedAt the last row before its
	// end; empty and 0 for a sheet that was not read to its table's end.
	Ended   string
	EndedAt int
	// Rows are what became of each row, in the sheet's order. Rows next to
	// each other that became the same are one entry, but for the rows of
	// data that are shown.
	Rows []SheetRow
}

// RowSpan is a run of rows, ends included.
type RowSpan struct{ First, Last int }

// SheetColumn is where one column of the read was found on a sheet.
type SheetColumn struct {
	// Header is what the header says of it, joined over the header's rows,
	// and Letter its column on the sheet: both empty for a column that is no
	// cell of the row, and for an optional column the sheet lacks.
	Header, Letter string
	// Note says what else there is to know: that it is filled down, that it
	// takes a heading or the cell beside a label, or that the sheet lacks it.
	Note string
}

// SheetNamePart is what a sheet's name gives one name part.
type SheetNamePart struct{ Column, Value string }

// SheetRow is what became of one row of a sheet, or of a run of rows.
type SheetRow struct {
	// Row is the row's number, and Last that of the last row of the run:
	// the same for one row.
	Row, Last int
	// What is one of the Row constants. Rule names the rule of a row that
	// was dropped, as a run's log does, why the table ended at an end row,
	// the column a row lacks, and the columns that take a heading. Text is a
	// heading's text.
	What, Rule, Text string
	// Hidden says the row is hidden in the workbook.
	Hidden bool
	// Values are a row of data's values, one for each column of the read;
	// nil for a row of data past those shown, and for any other row.
	Values []SheetValue
	// Cells are the row's cells as the workbook stores them, of the first
	// row of a run: of a row that is not data and not blank.
	Cells []SheetCell
}

// SheetCell is one cell as the workbook stores it.
type SheetCell struct {
	// At is the cell's address, such as B7.
	At string
	// Kind is what it holds, in the format reader's words, and Stored its
	// stored value, TRUE or FALSE for a boolean.
	Kind, Stored string
	// Format is the code of its number format; empty for General, and for a
	// cell that holds no number.
	Format string
	// Shown is the number as shown: what a text column loads from the
	// cell under that format. Nil for a cell with no Format, and for one
	// scoot does not show, which fails in a text column.
	Shown *string
}

// SheetValue is one value of a row of data and what became of it.
type SheetValue struct {
	// Cell is the cell the value came from, which is on a row above for a
	// value filled down, a heading and the cell beside a label; nil where
	// there is no cell.
	Cell *SheetCell
	// Became is the converted value as text; nil for NULL, and for a value
	// that does not fit.
	Became *string
	// Rounded says the converted value has fewer digits than the cell holds,
	// and TimeDropped that a date's time, other than midnight, was dropped.
	Rounded, TimeDropped bool
	// DateAsNumber says a cell formatted as a date or a time landed as a
	// number in a number column. ViewerFormat says the cell's format shows
	// by the settings of whoever opens the workbook.
	DateAsNumber, ViewerFormat bool
	// Misfit says why the value does not fit, in the words of the run's
	// report; empty when it fits.
	Misfit string
}

// PreviewSheets reads the read's one workbook as a run would and says what
// became of each row of each sheet. The values of the first rows of data are
// shown, at most so many of them over the workbook, or all when most is
// negative, and of the last rows of data of each sheet, so many of them;
// every row is read and converted whatever is shown. The error is of a
// preview that could not be made; a workbook a run would fail on is no
// error, but SheetsPreview.Failure.
func (r Read) PreviewSheets(ctx context.Context, db *duck.DB, most, last int) (SheetsPreview, error) {
	if r.Format != Excel || len(r.Files) != 1 {
		return SheetsPreview{}, fmt.Errorf("a preview of sheets is of one %s file", Excel)
	}
	watch := &sheetWatch{most: most, last: last, one: make([]*conversion.Column, len(r.Columns))}
	for i, c := range r.Columns {
		column, err := conversion.NewColumn(c.spec(r.Block))
		if err != nil {
			return SheetsPreview{}, fmt.Errorf("column %s: %w", c.Name, err)
		}
		watch.one[i] = column
	}
	watched := r
	watched.watch, watched.FileFinished = watch, nil
	const table = "scoot_preview"
	_, err := watched.Into(ctx, db, table)
	if ctx.Err() != nil {
		return SheetsPreview{}, context.Cause(ctx)
	}
	if err == nil {
		// Best effort: the table goes with the DuckDB if this fails.
		_, _ = db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+table)
	}
	return SheetsPreview{Sheets: watch.sheets, Failure: err}, nil
}

// sheetWatch is told what the declared read does with each row. A nil watch
// is told nothing, which is every read a run makes.
type sheetWatch struct {
	// most is how many rows of data are shown with their values, negative
	// for every one, and shown how many have been.
	most, shown int
	// last is how many of the last rows of data of each sheet are shown too,
	// and tail the last so many of the sheet being read that are past those
	// shown, the newest last: they are shown when the sheet is over.
	last int
	tail []tailRow
	// one converts a value of each column, one at a time.
	one    []*conversion.Column
	sheets []SheetPreview
	// t is the sheet being read and heads its header's texts.
	t     *sheetTable
	heads []head
}

// tailRow is a row of data kept with its values for the foot of its sheet.
type tailRow struct {
	row    int
	values []SheetValue
}

// foot shows the last rows of data of the sheet being read, which were said
// without their values as they went by.
func (w *sheetWatch) foot() {
	if len(w.sheets) == 0 {
		w.tail = nil
		return
	}
	sheet := w.cur()
	for _, kept := range w.tail {
		at := slices.IndexFunc(sheet.Rows, func(r SheetRow) bool { return r.Row <= kept.row && kept.row <= r.Last })
		if at < 0 || sheet.Rows[at].What != RowRead || sheet.Rows[at].Values != nil {
			continue // said to be something else since
		}
		was := sheet.Rows[at]
		var in []SheetRow
		if was.Row < kept.row {
			before := was
			before.Last = kept.row - 1
			in = append(in, before)
		}
		shown := was
		shown.Row, shown.Last, shown.Values = kept.row, kept.row, kept.values
		in = append(in, shown)
		if was.Last > kept.row {
			after := was
			after.Row = kept.row + 1
			in = append(in, after)
		}
		sheet.Rows = slices.Replace(sheet.Rows, at, at+1, in...)
	}
	w.tail = nil
}

func (w *sheetWatch) file(name string, book *workbook.Book) {
	if w == nil {
		return
	}
	for _, c := range w.one {
		c.From(name)
		c.Dates1904(book.Date1904)
	}
}

func (w *sheetWatch) sheet(t *sheetTable, hidden bool) {
	if w == nil {
		return
	}
	w.foot()
	w.t, w.heads = t, nil
	sheet := SheetPreview{Name: t.sheet, Hidden: hidden}
	if t.bounds != everyCell {
		sheet.Cells = rangeText(t.bounds)
	}
	for i, c := range t.r.read.RowColumns {
		if c.From == SheetPart {
			sheet.Parts = append(sheet.Parts, SheetNamePart{Column: c.Name, Value: t.parts[i]})
		}
	}
	w.sheets = append(w.sheets, sheet)
}

// rangeText is the cells looked in as a range is written: B:E, 4:20, B4:E20.
func rangeText(r filepattern.Range) string {
	columns := r.Col1 != 1 || r.Col2 != filepattern.MaxColumn
	rows := r.Row1 != 1 || r.Row2 != filepattern.MaxRow
	switch {
	case columns && rows:
		return workbook.CellName(int32(r.Row1), int32(r.Col1)) + ":" + workbook.CellName(int32(r.Row2), int32(r.Col2))
	case rows:
		return strconv.Itoa(r.Row1) + ":" + strconv.Itoa(r.Row2)
	}
	return workbook.ColumnName(int32(r.Col1)) + ":" + workbook.ColumnName(int32(r.Col2))
}

func (w *sheetWatch) cur() *SheetPreview { return &w.sheets[len(w.sheets)-1] }

// put adds what became of a row, or of a run of rows, below those said
// before it. A row said twice is what it was said to be last.
func (w *sheetWatch) put(row SheetRow) {
	if row.Last == 0 {
		row.Last = row.Row
	}
	row.Hidden = w.t.hidden && row.What != RowBlank && row.What != RowHeader
	w.place(row)
}

func (w *sheetWatch) place(row SheetRow) {
	sheet := w.cur()
	w.cut(row.Row)
	if n := len(sheet.Rows); n > 0 {
		last := &sheet.Rows[n-1]
		if last.Last+1 == row.Row && last.What == row.What && last.Rule == row.Rule && last.Text == row.Text && last.Hidden == row.Hidden && last.Values == nil && row.Values == nil {
			last.Last = row.Last
			return
		}
	}
	sheet.Rows = append(sheet.Rows, row)
}

// cut takes out what was said of the rows from one on.
func (w *sheetWatch) cut(from int) {
	sheet := w.cur()
	for n := len(sheet.Rows); n > 0 && sheet.Rows[n-1].Last >= from; n = len(sheet.Rows) {
		if sheet.Rows[n-1].Row >= from {
			sheet.Rows = sheet.Rows[:n-1]
			continue
		}
		sheet.Rows[n-1].Last = from - 1
	}
}

func (w *sheetWatch) above(n int32) {
	if w != nil {
		w.put(SheetRow{Row: int(n), What: RowAbove})
	}
}

// header is told the rows taken as the header, which were said to be above
// it while it was looked for.
func (w *sheetWatch) header(found *window) {
	if w == nil {
		return
	}
	sheet := w.cur()
	sheet.HeaderTop, sheet.HeaderBottom = int(found.top), int(found.bottom)
	w.heads = slices.Clone(found.heads)
	w.cut(int(found.top))
	w.place(SheetRow{Row: int(found.top), Last: int(found.bottom), What: RowHeader})
}

func (w *sheetWatch) blank(first, last int32) {
	if w != nil {
		w.put(SheetRow{Row: int(first), Last: int(last), What: RowBlank})
	}
}

func (w *sheetWatch) below(n int32) {
	if w != nil {
		w.put(SheetRow{Row: int(n), What: RowBelow})
	}
}

func (w *sheetWatch) dropped(n int32, rule string, cells []workbook.Cell) {
	if w != nil {
		w.put(SheetRow{Row: int(n), What: RowDropped, Rule: rule, Cells: w.t.storedCells(n, cells)})
	}
}

func (w *sheetWatch) lacks(n int32, column string, cells []workbook.Cell) {
	if w != nil {
		w.put(SheetRow{Row: int(n), What: RowLacks, Rule: column, Cells: w.t.storedCells(n, cells)})
	}
}

// heading is told a row is a section heading, which the read has just kept
// for the columns that take it. The row may stand above the header.
func (w *sheetWatch) heading(n int32) {
	if w == nil {
		return
	}
	t := w.t
	row := SheetRow{Row: int(n), Last: int(n), What: RowHeading}
	var takes []string
	for _, listed := range t.heading {
		if held := &t.holds[listed]; held.has && held.at.Row == n {
			takes = append(takes, t.r.read.Columns[listed].Name)
			row.Text = strings.TrimSpace(string(held.cell.Raw))
			row.Cells = w.t.storedCells(n, []workbook.Cell{held.cell})
		}
	}
	row.Rule = strings.Join(takes, ", ")
	sheet := w.cur()
	if len(sheet.Rows) == 0 || sheet.Rows[len(sheet.Rows)-1].Last < int(n) {
		w.put(row)
		return
	}
	// A heading above the header, among the rows said before it.
	at := slices.IndexFunc(sheet.Rows, func(r SheetRow) bool { return r.Last >= int(n) })
	was := sheet.Rows[at]
	var in []SheetRow
	if was.Row < int(n) {
		before := was
		before.Last = int(n) - 1
		in = append(in, before)
	}
	in = append(in, row)
	if was.Last > int(n) {
		after := was
		after.Row = int(n) + 1
		in = append(in, after)
	}
	sheet.Rows = slices.Replace(sheet.Rows, at, at+1, in...)
}

// ended is told the row the table ends at, and why.
func (w *sheetWatch) ended(n int32, why string, cells []workbook.Cell) {
	if w == nil {
		return
	}
	row := SheetRow{Row: int(n), Last: int(n), What: RowEnd, Rule: why, Cells: w.t.storedCells(n, cells)}
	if cells == nil {
		w.place(row) // a blank row, which may be one the sheet does not hold
	} else {
		w.put(row)
	}
	sheet := w.cur()
	sheet.Ended, sheet.EndedAt = why, int(n)-1
}

// pastTheCells is told the first row below the cells looked in.
func (w *sheetWatch) pastTheCells(n int32) {
	if w == nil {
		return
	}
	if sheet := w.cur(); sheet.Ended == "" {
		sheet.Ended, sheet.EndedAt = EndsWithCells, w.t.bounds.Row2
	}
	w.put(SheetRow{Row: int(n), What: RowBelow})
}

// read is told a row of data, which the read has just converted.
func (w *sheetWatch) read(n int32) {
	if w == nil {
		return
	}
	t, sheet := w.t, w.cur()
	sheet.Read++
	if t.hidden {
		if spans := sheet.HiddenRows; len(spans) > 0 && spans[len(spans)-1].Last == int(n)-1 {
			spans[len(spans)-1].Last = int(n)
		} else {
			sheet.HiddenRows = append(sheet.HiddenRows, RowSpan{First: int(n), Last: int(n)})
		}
	}
	row := SheetRow{Row: int(n), What: RowRead}
	values := func() []SheetValue {
		out := make([]SheetValue, len(w.one))
		for i, column := range w.one {
			out[i] = w.value(i, column, n)
		}
		return out
	}
	switch {
	case w.most < 0 || w.shown < w.most:
		w.shown++
		row.Values = values()
	case w.last > 0:
		// Converted as it goes by, while the read holds its cells: which
		// rows are the sheet's last is known when the sheet is over.
		if len(w.tail) == w.last {
			w.tail = append(w.tail[:0], w.tail[1:]...)
		}
		w.tail = append(w.tail, tailRow{row: int(n), values: values()})
	}
	w.put(row)
}

// value converts the value a column of the read takes on a row of data, as
// the read does, and says what became of it.
func (w *sheetWatch) value(listed int, column *conversion.Column, n int32) SheetValue {
	t := w.t
	at := conversion.Place{Sheet: t.sheet, Row: n, Col: t.col[listed]}
	cell := t.cells[listed]
	if t.keeps(listed) {
		cell = nil
		if held := &t.holds[listed]; held.has {
			cell, at = &held.cell, held.at
		}
	}
	var v SheetValue
	column.NextBatch()
	if cell == nil {
		column.Absent(at)
	} else {
		stored := w.t.storedCells(at.Row, []workbook.Cell{*cell})[0]
		// What the value became says what a run loads: the number as shown
		// is said beside a cell that is no value of a row of data.
		stored.Shown = nil
		v.Cell = &stored
		column.Cell(t.stored(cell), at)
	}
	count, first := column.Misfits()
	switch {
	case count > 0:
		v.Misfit = first[0].String()
		column.TakeMisfits()
	case !column.IsNull(0):
		became := column.Written(0)
		v.Became = &became
		lost := column.LostOfCell(0, t.stored(cell))
		v.Rounded, v.TimeDropped = lost == conversion.Rounded, lost == conversion.TimeDropped
		number := column.Holds() == conversion.Integers || column.Holds() == conversion.Decimals || column.Holds() == conversion.Floats
		v.DateAsNumber = number && cell.Kind == workbook.Number && t.r.read.Columns[listed].Keys.Duration == "" && t.shown.isDate(cell.Format)
	}
	v.ViewerFormat = cell != nil && cell.Kind == workbook.Number && t.shown.byViewer(cell.Format)
	return v
}

// storedCells are a row's cells as the workbook stores them, each number
// under a number format with what it shows.
func (t *sheetTable) storedCells(row int32, cells []workbook.Cell) []SheetCell {
	out := make([]SheetCell, len(cells))
	for i := range cells {
		cell := &cells[i]
		out[i] = SheetCell{At: workbook.CellName(row, cell.Col), Kind: cell.Kind.String(), Stored: string(cell.Raw)}
		switch {
		case cell.Kind == workbook.Boolean:
			out[i].Stored = "FALSE"
			if string(cell.Raw) == "1" {
				out[i].Stored = "TRUE"
			}
		case cell.Kind == workbook.Number && cell.Format != nil && !isGeneral(cell.Format):
			if out[i].Format = cell.Format.Code; out[i].Format == "" {
				out[i].Format = "built-in format " + strconv.Itoa(cell.Format.ID)
			}
			if shown, ok := t.shown.text(cell, t.date1904); ok {
				out[i].Shown = &shown
			}
		}
	}
	return out
}

func isGeneral(f *workbook.Format) bool {
	return f.ID == 0 || strings.EqualFold(f.Code, "General")
}

// done is told a sheet is over: read to its end, or as far as the read got
// before it failed. layout is what the sheet's part says beside its cells,
// nil where its rows were not passed over to their end.
func (w *sheetWatch) done(t *sheetTable, layout *workbook.Layout, whole bool) {
	if w == nil {
		return
	}
	w.foot()
	sheet := w.cur()
	sheet.Dropped = slices.Clone(t.dropped)
	if whole && sheet.Ended == "" {
		sheet.Ended, sheet.EndedAt = EndsWithSheet, int(t.last)
	}
	taken := map[int32]bool{}
	for i, c := range t.r.read.Columns {
		var column SheetColumn
		switch {
		case t.kind[i] == ofHeading:
			column.Note = "the heading above, in " + t.r.read.Columns[t.over[i]].Name
		case t.kind[i] == ofBeside:
			column.Note = "beside " + strconv.Quote(c.RightOf)
			if held := &t.holds[i]; held.has {
				column.Note += ", in " + workbook.CellName(held.at.Row, held.at.Col)
			}
		case t.col[i] == 0 && !t.header.found:
		case t.col[i] == 0:
			column.Note = "not on the sheet: NULL"
		default:
			taken[t.col[i]] = true
			column.Letter = workbook.ColumnName(t.col[i])
			if at := slices.IndexFunc(w.heads, func(h head) bool { return h.col == t.col[i] }); at >= 0 {
				column.Header = w.heads[at].text
			}
			if c.FillDown {
				column.Note = "filled down"
			}
			if layout != nil && slices.ContainsFunc(layout.HiddenColumns, func(h workbook.Columns) bool { return h.First <= t.col[i] && t.col[i] <= h.Last }) {
				sheet.HiddenColumns = append(sheet.HiddenColumns, column.Letter)
			}
		}
		sheet.Columns = append(sheet.Columns, column)
	}
	for _, h := range w.heads {
		if !taken[h.col] {
			sheet.NotLoaded = append(sheet.NotLoaded, HeaderColumn{Place: int(h.col), Header: h.text})
		}
	}
}

// StoredSheets shows a workbook nothing is declared of: the cells of its
// sheets as the workbook stores them, row by row. The sheets are those the
// excel block picks, where it says which, and every sheet otherwise. At most
// so many rows are shown over the workbook, or all when most is negative;
// every row is read whatever is shown. The read's columns are not looked at.
func (r Read) StoredSheets(ctx context.Context, most int) (SheetsPreview, error) {
	if r.Format != Excel || len(r.Files) != 1 {
		return SheetsPreview{}, fmt.Errorf("a preview of sheets is of one %s file", Excel)
	}
	file := r.Files[0]
	book, f, err := openBook(file, r.Excel.Password)
	if err != nil {
		return SheetsPreview{Failure: err}, nil
	}
	defer f.Close()
	var places []sheetPlace
	if k := r.Excel; k.Sheet != "" || k.Sheets != "" || k.ExcelTable != "" || k.NamedRange != "" || k.Range != "" {
		if places, err = sheetsOf(book, k); err != nil {
			return SheetsPreview{Failure: fmt.Errorf("the data file %s %w", file.Name, err)}, nil
		}
	} else {
		for at := range book.Sheets {
			places = append(places, sheetPlace{sheet: at, cells: everyCell})
		}
	}
	var out SheetsPreview
	shown := 0
	for _, place := range places {
		of := book.Sheets[place.sheet]
		sheet := SheetPreview{Name: of.Name, Hidden: of.Hidden()}
		if place.cells != everyCell {
			sheet.Cells = rangeText(place.cells)
		}
		if of.Kind != workbook.SheetOfCells {
			sheet.Note = "a " + of.Kind.String() + ", which holds no cells"
			out.Sheets = append(out.Sheets, sheet)
			continue
		}
		within := sheetTable{bounds: place.cells, shown: newShownAs(r.Block), date1904: book.Date1904}
		layout, err := book.Rows(place.sheet, func(row *workbook.Row) error {
			if row.N&1023 == 0 && ctx.Err() != nil {
				return context.Cause(ctx)
			}
			cells := within.within(row.Cells)
			if int(row.N) < place.cells.Row1 || int(row.N) > place.cells.Row2 || len(cells) == 0 {
				return nil
			}
			sheet.Read++
			if most < 0 || shown < most {
				shown++
				sheet.Rows = append(sheet.Rows, SheetRow{Row: int(row.N), Last: int(row.N), What: RowAsStored, Hidden: row.Hidden, Cells: within.storedCells(row.N, cells)})
			}
			return nil
		})
		if ctx.Err() != nil {
			return SheetsPreview{}, context.Cause(ctx)
		}
		if err != nil {
			out.Sheets = append(out.Sheets, sheet)
			out.Failure = fmt.Errorf("the data file %s could not be read: %w", file.Name, err)
			return out, nil
		}
		for _, hidden := range layout.HiddenColumns {
			name := workbook.ColumnName(hidden.First)
			if hidden.Last != hidden.First {
				name += ":" + workbook.ColumnName(hidden.Last)
			}
			sheet.HiddenColumns = append(sheet.HiddenColumns, name)
		}
		out.Sheets = append(out.Sheets, sheet)
	}
	return out, nil
}
