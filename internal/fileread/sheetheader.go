package fileread

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/workbook"
)

// Finding a sheet table's header (file sources spec #394, section 10): the
// row, or the header_rows rows, that hold every listed column that is not
// optional. No row number is declared, so each row is looked at as it goes
// by. A header more than one row deep is read with the rows above it joined
// "top / bottom", a merged cell counting for every column it covers.

// lookBack is how many rows above the header are kept for the heading of
// the first block of rows, which may stand above the header.
const lookBack = 8

// keptRow is a row above the header, kept while the header is looked for.
type keptRow struct {
	n     int32
	cells []workbook.Cell
}

// head is what the header says of one column of the sheet: its text, joined
// over the header's rows, and the key a column's name is compared by.
type head struct {
	col       int32
	text, key string
}

// window is a run of rows that hold every listed column: a header, unless
// the run one row lower holds them too.
type window struct {
	top, bottom int32
	heads       []head
}

// headerSearch finds the header of one sheet table.
type headerSearch struct {
	t *sheetTable
	// keeps is how many rows above the header are kept, and recent those
	// rows, the nearest last.
	keeps  int
	recent []keptRow
	// pending is a window that holds every listed column, while the row
	// below it may still belong to the header.
	pending *window
	// merged are the sheet's merged cells in the order of their first rows;
	// next is the first of them not yet met and active those that reach
	// into the window looked at.
	merged []workbook.Range
	next   int
	active []workbook.Range

	found       bool
	top, bottom int32
	// rows are the header's own rows, each with the cell every listed
	// column has there: a row of data that holds the same is the header
	// again.
	rows [][]workbook.Cell
	// nearest is the window that held the most listed columns, while none
	// holds them all.
	nearest struct {
		top, bottom int32
		found       int
		lacked      []string
		names       []string
	}
}

func (h *headerSearch) init(t *sheetTable) {
	h.t = t
	h.keeps = t.depth
	if len(t.heading) > 0 {
		h.keeps += lookBack
	}
}

// merges gives the search the sheet's merged cells, read ahead of its rows.
func (t *sheetTable) merges(merged []workbook.Range) {
	for _, m := range merged {
		if int(m.Row2) >= t.bounds.Row1 && int(m.Row1) <= t.bounds.Row2 && int(m.Col2) >= t.bounds.Col1 && int(m.Col1) <= t.bounds.Col2 {
			t.header.merged = append(t.header.merged, m)
		}
	}
	slices.SortStableFunc(t.header.merged, func(a, b workbook.Range) int { return int(a.Row1) - int(b.Row1) })
}

// above takes a row while the header is not found.
func (t *sheetTable) above(n int32, cells []workbook.Cell) error {
	h := &t.header
	current := keptRow{n: n, cells: cells}
	t.r.read.watch.above(n)
	if h.pending != nil {
		// The header is the last of the runs of rows, one below another,
		// that each hold every column: with a header two rows deep, the row
		// above it and its first row may hold them all too.
		for bottom := h.pending.bottom + 1; bottom <= n; bottom++ {
			lower := h.window(bottom, &current)
			if lower == nil {
				if err := h.settle(); err != nil {
					return err
				}
				return t.below(n, cells)
			}
			h.pending = lower
		}
		h.keep(current)
		return nil
	}
	t.takeBeside(n, cells)
	found := h.window(n, &current)
	switch {
	case found == nil:
		h.keep(current)
	case t.depth == 1:
		return h.take(found, &current)
	default:
		h.pending = found
		h.keep(current)
	}
	return nil
}

// keep copies a row above the header, and lets go of the oldest kept.
func (h *headerSearch) keep(row keptRow) {
	if h.keeps <= 1 && h.pending == nil {
		return // nothing looks back at it
	}
	var kept keptRow
	if len(h.recent) > h.keeps {
		kept = h.recent[0]
		copy(h.recent, h.recent[1:])
		h.recent = h.recent[:len(h.recent)-1]
	}
	kept.n, kept.cells = row.n, append(kept.cells[:0], row.cells...)
	size := 0
	for i := range row.cells {
		size += len(row.cells[i].Raw)
	}
	raw := make([]byte, 0, size)
	for i := range kept.cells {
		raw = append(raw, kept.cells[i].Raw...)
		kept.cells[i].Raw = raw[len(raw)-len(kept.cells[i].Raw):]
	}
	h.recent = append(h.recent, kept)
}

// rowAt is a row by its number: the one being looked at, one kept, or nil
// for a row the sheet does not hold.
func (h *headerSearch) rowAt(n int32, current *keptRow) *keptRow {
	if current != nil && current.n == n {
		return current
	}
	for i := len(h.recent) - 1; i >= 0 && h.recent[i].n >= n; i-- {
		if h.recent[i].n == n {
			return &h.recent[i]
		}
	}
	return nil
}

// headText is what a cell of a header reads: its text, with each run of
// spaces and line breaks as one space, or the number as shown of a cell
// that holds a number, as a header of years or of dates does. It is empty
// for any other cell, and for a number scoot does not show.
func (t *sheetTable) headText(cell *workbook.Cell) string {
	text := string(cell.Raw)
	if cell.Kind != workbook.Text {
		shown, ok := t.shown.text(cell, t.date1904)
		if !ok {
			return ""
		}
		text = shown
	}
	return strings.Join(strings.Fields(text), " ")
}

// textAt is what a cell of a row reads as a header cell; empty for a cell
// that is not there.
func (t *sheetTable) textAt(row *keptRow, col int32) string {
	if row == nil {
		return ""
	}
	for i := range row.cells {
		if cell := &row.cells[i]; cell.Col == col {
			return t.headText(cell)
		}
	}
	return ""
}

// window looks at the rows that end at bottom as a header, and gives them
// when they hold every listed column that is not optional.
func (h *headerSearch) window(bottom int32, current *keptRow) *window {
	t := h.t
	top := bottom - int32(t.depth) + 1
	heads := h.heads(top, bottom, current)
	var lacked []string
	held := 0
	for i, c := range t.r.read.Columns {
		if t.kind[i] != ofCell || c.Position > 0 && len(c.Header) == 0 {
			continue // it is no cell of the row, or is found by its letter alone
		}
		switch {
		case slices.ContainsFunc(heads, func(h head) bool { return c.fits(h.key) }):
			held++
		case !c.Optional:
			lacked = append(lacked, c.shown())
		}
	}
	if len(lacked) > 0 {
		if held > h.nearest.found {
			names := make([]string, len(heads))
			for i, head := range heads {
				names[i] = head.text
			}
			h.nearest.top, h.nearest.bottom, h.nearest.found, h.nearest.lacked, h.nearest.names = top, bottom, held, lacked, names
		}
		return nil
	}
	if held == 0 {
		return nil // no listed column must be there, and these rows name none
	}
	return &window{top: top, bottom: bottom, heads: slices.Clone(heads)}
}

// heads are the header texts of the rows from top to bottom, in the order
// of the sheet's columns.
func (h *headerSearch) heads(top, bottom int32, current *keptRow) []head {
	var out []head
	if h.t.depth == 1 {
		row := h.rowAt(bottom, current)
		if row == nil {
			return nil
		}
		for i := range row.cells {
			cell := &row.cells[i]
			text := h.t.headText(cell)
			if key := HeaderKey(text); key != "" {
				out = append(out, head{col: cell.Col, text: text, key: key})
			}
		}
		return out
	}
	h.reach(top, bottom)
	parts := map[int32][]string{}
	add := func(col int32, text string) {
		if text != "" {
			parts[col] = append(parts[col], text)
		}
	}
	for n := top; n <= bottom; n++ {
		row := h.rowAt(n, current)
		// A merged cell counts for every column it covers, once in each: in
		// the first of the window's rows it reaches.
		for _, m := range h.active {
			if n != max(m.Row1, top) || m.Row2 < n {
				continue
			}
			text := ""
			if m.Row1 >= top && h.t.looksIn(m.Col1) {
				text = h.t.textAt(h.rowAt(m.Row1, current), m.Col1)
			}
			for col := max(m.Col1, int32(h.t.bounds.Col1)); col <= min(m.Col2, int32(h.t.bounds.Col2)); col++ {
				add(col, text)
			}
		}
		if row == nil {
			continue
		}
		for i := range row.cells {
			cell := &row.cells[i]
			if !h.merges(n, cell.Col) {
				add(cell.Col, h.t.headText(cell))
			}
		}
	}
	for col, texts := range parts {
		text := strings.Join(texts, " / ")
		if key := HeaderKey(text); key != "" {
			out = append(out, head{col: col, text: text, key: key})
		}
	}
	slices.SortFunc(out, func(a, b head) int { return int(a.col) - int(b.col) })
	return out
}

// looksIn says a column is one of those looked in.
func (t *sheetTable) looksIn(col int32) bool {
	return int(col) >= t.bounds.Col1 && int(col) <= t.bounds.Col2
}

// reach makes active the merged cells that reach into the rows from top to
// bottom. The rows looked at only ever move down the sheet.
func (h *headerSearch) reach(top, bottom int32) {
	for h.next < len(h.merged) && h.merged[h.next].Row1 <= bottom {
		h.active = append(h.active, h.merged[h.next])
		h.next++
	}
	h.active = slices.DeleteFunc(h.active, func(m workbook.Range) bool { return m.Row2 < top })
}

// merges says a cell is part of a merged cell.
func (h *headerSearch) merges(row, col int32) bool {
	return slices.ContainsFunc(h.active, func(m workbook.Range) bool {
		return m.Row1 <= row && row <= m.Row2 && m.Col1 <= col && col <= m.Col2
	})
}

// settle takes the window that is waiting on the row below it, if one is.
func (h *headerSearch) settle() error {
	if h.pending == nil {
		return nil
	}
	found := h.pending
	h.pending = nil
	return h.take(found, nil)
}

// take makes a window the header: each listed column is placed by it.
func (h *headerSearch) take(w *window, current *keptRow) error {
	t := h.t
	rows := fmt.Sprintf("row %d", w.bottom)
	if w.top != w.bottom {
		rows = fmt.Sprintf("rows %d to %d", w.top, w.bottom)
	}
	at := func(col int32) *head {
		if i := slices.IndexFunc(w.heads, func(h head) bool { return h.col == col }); i >= 0 {
			return &w.heads[i]
		}
		return nil
	}
	const found = "a column is found by its header's name, whatever its case, and with a space, a line break, - and / read as _"
	for i, c := range t.r.read.Columns {
		if t.kind[i] != ofCell {
			continue
		}
		var fit []*head
		for j := range w.heads {
			if c.fits(w.heads[j].key) {
				fit = append(fit, &w.heads[j])
			}
		}
		letter := int32(c.Position)
		switch there := at(letter); {
		case letter == 0 && len(fit) == 1:
			t.place(i, fit[0].col)
		case letter == 0 && len(fit) > 1:
			has := fmt.Sprintf("%s, has two columns for %s in its header, %s: %s and %s",
				t.in, c.shown(), rows, workbook.ColumnName(fit[0].col), workbook.ColumnName(fit[1].col))
			const rule = "; " + found + ": give the entry column: with the letter of the one it is"
			return tableError{&shapeError{said: has + " are both headed " + strconv.Quote(fit[0].text) + rule, recorded: has + rule}}
		case letter > 0 && !t.looksIn(letter):
			return tableError{fmt.Errorf("%s: %s is given column: %s, which is outside the cells looked in", t.in, c.Name, workbook.ColumnName(letter))}
		case letter > 0 && there != nil && c.fits(there.key):
			t.place(i, letter)
		case letter > 0 && len(fit) > 0:
			has := fmt.Sprintf("%s, has %s in column %s of its header, %s", t.in, c.shown(), workbook.ColumnName(fit[0].col), rows)
			says := fmt.Sprintf(", and the entry says column: %s: both must hold", workbook.ColumnName(letter))
			return tableError{&shapeError{said: has + ", headed " + strconv.Quote(fit[0].text) + says, recorded: has + says}}
		case letter > 0 && len(c.Header) == 0 && there == nil:
			// A column with no header is found by its letter alone.
			t.place(i, letter)
		case c.Optional:
		default:
			lacks := func(stands string) string {
				return fmt.Sprintf("%s, has no column %s at column: %s (%s) in its header, %s", t.in, c.shown(), workbook.ColumnName(letter), stands, rows)
			}
			if there == nil {
				return tableError{errors.New(lacks("which has no header"))}
			}
			return tableError{&shapeError{said: lacks("which is headed " + strconv.Quote(there.text)), recorded: lacks("which has another header")}}
		}
	}
	if err := t.overHeader(w, rows); err != nil {
		return err
	}
	h.found, h.top, h.bottom = true, w.top, w.bottom
	t.r.read.watch.header(w)
	t.last = w.bottom
	for n := w.top; n <= w.bottom; n++ {
		cells := make([]workbook.Cell, len(t.cells))
		if row := h.rowAt(n, current); row != nil {
			t.spread(row.cells)
			for i, cell := range t.cells {
				if cell != nil {
					cells[i] = *cell
					cells[i].Raw = slices.Clone(cell.Raw)
				}
			}
		}
		h.rows = append(h.rows, cells)
	}
	h.headingAbove(w.top)
	h.recent, h.merged, h.active = nil, nil, nil
	return nil
}

// overHeader checks what stands over a header's columns: none is headed as a file
// column of the pipeline is named, and every cell beside a label of right_of
// was found above the header.
func (t *sheetTable) overHeader(w *window, rows string) error {
	// A header that is the name of a file column of the pipeline: two things
	// would have one name.
	for _, name := range t.r.read.FileColumns {
		key := HeaderKey(name)
		for _, head := range w.heads {
			if key != "" && head.key == key {
				at := fmt.Sprintf("in its header, at %s%d", workbook.ColumnName(head.col), w.bottom)
				return tableError{&shapeError{
					said: fmt.Sprintf("%s, has a column %s %s, and %s is a file column of the pipeline: give the file column another name",
						t.in, strconv.Quote(head.text), at, name),
					recorded: fmt.Sprintf("%s, has a column %s, with the name of %s, a file column of the pipeline: give the file column another name", t.in, at, name),
				}}
			}
		}
	}
	// The cell beside a label stands above the table.
	for _, listed := range t.besides {
		if held := &t.holds[listed]; !held.has || held.at.Row >= w.top {
			held.has = false
			return tableError{fmt.Errorf("%s: no row above the header, which is %s, holds a cell that reads %s with a value to its right, where right_of says %s takes its value",
				t.in, rows, strconv.Quote(t.r.read.Columns[listed].RightOf), t.r.read.Columns[listed].Name)}
		}
	}
	return nil
}

// headingAbove takes the heading of the first block of rows where it stands
// above the header: the nearest row above it that holds anything in the
// columns read, when that row is a heading.
func (h *headerSearch) headingAbove(top int32) {
	if len(h.t.heading) == 0 {
		return
	}
	for i := len(h.recent) - 1; i >= 0; i-- {
		row := &h.recent[i]
		if row.n >= top || !h.t.spread(row.cells) {
			continue
		}
		if h.t.isHeading(row.n) {
			h.t.r.read.watch.heading(row.n)
		}
		return
	}
}

// repeated says a row is the header again, as a sheet laid out for printing
// repeats it: each of its cells in the columns read holds what one row of
// the header holds there.
func (h *headerSearch) repeated(cells []*workbook.Cell) bool {
	for _, row := range h.rows {
		is := true
		for listed, cell := range cells {
			if !isBlank(cell) && !same(cell, &row[listed]) {
				is = false
				break
			}
		}
		if is {
			return true
		}
	}
	return false
}

// lost is the failure of a sheet whose header was not found.
func (h *headerSearch) lost() error {
	t := h.t
	const rule = "the header is the row that holds every listed column that is not optional"
	deep := ""
	if t.depth > 1 {
		deep = fmt.Sprintf(" (header_rows: %d reads %d rows as one header, joined top / bottom)", t.depth, t.depth)
	}
	if h.nearest.found == 0 {
		var listed []string
		for i, c := range t.r.read.Columns {
			if t.kind[i] == ofCell && (c.Position == 0 || len(c.Header) > 0) {
				listed = append(listed, c.shown())
			}
		}
		return fmt.Errorf("%s, has no header: no row of it holds a header of any listed column (%s); "+
			"%s%s, and a column is found by its header's name, whatever its case, and with a space, a line break, - and / read as _",
			t.in, strings.Join(listed, ", "), rule, deep)
	}
	rows, name := fmt.Sprintf("row %d", h.nearest.bottom), "names"
	if h.nearest.top != h.nearest.bottom {
		rows, name = fmt.Sprintf("rows %d to %d", h.nearest.top, h.nearest.bottom), "name"
	}
	lacks := fmt.Sprintf("%s, has no column %s: %s%s, and the nearest row to one is %s",
		t.in, list(h.nearest.lacked, "or"), rule, deep, rows)
	return &shapeError{said: fmt.Sprintf("%s, which %s %s", lacks, name, list(shown(h.nearest.names), "and")), recorded: lacks}
}

// takeBeside looks in a row above the header for the labels of the
// columns that take the value beside one (right_of): the first cell to the
// label's right that holds something. The first row that has it is taken.
func (t *sheetTable) takeBeside(n int32, cells []workbook.Cell) {
	for _, listed := range t.besides {
		if t.holds[listed].has {
			continue
		}
		for i := range cells {
			if !t.readAs(&cells[i]) || len(t.scratch) == 0 || !t.text[listed].fits(t.scratch) {
				continue
			}
			for j := i + 1; j < len(cells); j++ {
				if !isBlank(&cells[j]) {
					t.hold(listed, &cells[j], n)
					break
				}
			}
			break
		}
	}
}
