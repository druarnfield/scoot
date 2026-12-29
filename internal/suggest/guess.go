package suggest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/filepattern"
)

// table is the sheet table a draft is being made of, as far as it is
// guessed.
type table struct {
	book  *Book
	hints Hints
	g     *grid
	// row is the header's first row and depth how many rows it is; heads are
	// its texts by column, and cols the columns that have one, in order.
	row, depth int
	heads      map[int]string
	cols       []int
	// last is the last row taken for the table's.
	last int
	// data are the rows of data, totals the rows that total others, and
	// alone the rows with one cell filled, by that cell's column.
	data, totals []int
	alone        map[int][]int
	// another says another table starts below this one.
	another bool
	// headCol is the column section headings stand in, 0 for none; headings
	// are their texts and headLike a pattern they all fit, where there is one.
	headCol  int
	headings []string
	headLike string
	nulls    []string
	draft    Draft
}

// Guess drafts the declaration of one sheet table of a workbook: the sheet
// asked for, or the one whose header gives the most names. The error is a
// *NoDraft.
func Guess(book Book, hints Hints) (Draft, error) {
	if book.HeaderKey == nil {
		book.HeaderKey = strings.ToLower
	}
	headed, err := headedSheets(&book, hints)
	if err != nil {
		return Draft{}, err
	}
	best := headed[0]
	for _, c := range headed {
		if c.names > best.names {
			best = c
		}
	}
	t := &table{book: &book, hints: hints, g: best.g, row: best.row, depth: best.depth, alone: map[int][]int{}}
	t.draft.File, t.draft.Sheet = book.File, best.g.sheet.Name
	t.heads = t.g.headers(t.row, t.depth)
	t.where(headed)
	// An Excel table or a named range narrows the header too.
	t.heads = t.g.headers(t.row, t.depth)
	for col := range t.heads {
		t.cols = append(t.cols, col)
	}
	slices.Sort(t.cols)
	if len(t.cols) == 0 {
		return Draft{}, &NoDraft{Why: fmt.Sprintf("sheet %q: %s no text, so there is no header to draft columns from", t.g.sheet.Name, rowsHold(t.row, t.depth))}
	}
	if t.g.sheet.CutShort {
		t.note("Guessed from the sheet's first %d rows that hold a cell: what stands below them, such as a total or the table's end, was not seen.", len(t.g.sheet.Rows))
	}
	t.gaps()
	t.rows()
	if len(t.data) == 0 {
		return Draft{}, &NoDraft{Why: fmt.Sprintf("sheet %q: %s taken for the header, and no row of data stands under it: say where the table is with --sheet, --range or --header", t.g.sheet.Name, rowsAre(t.row, t.depth))}
	}
	t.sections()
	t.beside()
	t.columns()
	t.everyRowHas()
	t.ends()
	if len(t.nulls) > 0 {
		t.excel("null_words: [%s]  # these load as NULL in every column: check that is meant", inQuotes(t.nulls))
	}
	return t.draft, nil
}

func rowsHold(row, depth int) string {
	if depth == 1 {
		return fmt.Sprintf("row %d holds", row)
	}
	return fmt.Sprintf("rows %d to %d hold", row, row+depth-1)
}

func rowsAre(row, depth int) string {
	if depth == 1 {
		return fmt.Sprintf("row %d is", row)
	}
	return fmt.Sprintf("rows %d to %d are", row, row+depth-1)
}

func (t *table) note(format string, args ...any) {
	t.draft.Notes = append(t.draft.Notes, fmt.Sprintf(format, args...))
}

func (t *table) excel(format string, args ...any) {
	t.draft.Excel = append(t.draft.Excel, fmt.Sprintf(format, args...))
}

// headedSheets are the sheets a draft could be of, each with the header found
// on it: the sheets the hint names, or every sheet that is not hidden.
func headedSheets(book *Book, hints Hints) ([]found, error) {
	var within *Cells
	if hints.Range != "" {
		cells, err := filepattern.ParseRange(hints.Range)
		if err != nil {
			return nil, &NoDraft{Why: "--range: " + err.Error()}
		}
		within = &cells
	}
	var out []found
	looked := 0
	for i := range book.Sheets {
		sheet := &book.Sheets[i]
		if hints.Sheet == "" && sheet.Hidden || hints.Sheet != "" && !like(hints.Sheet, sheet.Name) {
			continue
		}
		if sheet.NoCells {
			if hints.Sheet != "" && strings.EqualFold(strings.TrimSpace(hints.Sheet), sheet.Name) {
				return nil, &NoDraft{Why: fmt.Sprintf("sheet %q is a chart sheet or a macro sheet, which holds no cells to draft from", sheet.Name)}
			}
			continue
		}
		looked++
		g := newGrid(sheet, book.HeaderKey)
		if within != nil {
			g.bound(*within)
		}
		if hints.HeaderFirst > 0 {
			out = append(out, found{g: g, row: hints.HeaderFirst, depth: hints.HeaderLast - hints.HeaderFirst + 1, names: 1})
		} else if header, ok := g.findHeader(); ok {
			out = append(out, header)
		}
	}
	switch {
	case looked == 0 && hints.Sheet != "":
		return nil, &NoDraft{Why: fmt.Sprintf("no sheet of the workbook is named %s: its sheets are %s", hints.Sheet, sheetNames(book))}
	case looked == 0:
		return nil, &NoDraft{Why: "the workbook has no sheet of cells that is not hidden: name a hidden one with --sheet. Its sheets are " + sheetNames(book)}
	case len(out) == 0:
		return nil, &NoDraft{Why: "no row looks like a header: a row of names with values that are not words under them. If there is one, say where: --header 3, or --header 3:4 for a header of two rows"}
	}
	return out, nil
}

func sheetNames(book *Book) string {
	names := make([]string, len(book.Sheets))
	for i, sheet := range book.Sheets {
		names[i] = quote(sheet.Name)
		if sheet.Hidden {
			names[i] += " (hidden)"
		}
	}
	return strings.Join(names, ", ")
}

// where writes the keys that say which sheet and which of its cells: an
// Excel table or a named range whose first row is the header, the sheets
// that share the header, or the one sheet.
func (t *table) where(headed []found) {
	var alike, others []string
	for _, c := range headed {
		if fmt.Sprint(c.g.headers(c.row, c.depth)) == fmt.Sprint(t.heads) {
			alike = append(alike, c.g.sheet.Name)
		} else {
			others = append(others, quote(c.g.sheet.Name))
		}
	}
	holds := func(cells Cells) bool {
		inside := 0
		for col := range t.heads {
			if col >= cells.Col1 && col <= cells.Col2 {
				inside++
			}
		}
		return cells.Row1 == t.row && inside > 0
	}
	excelTable, named := "", ""
	for _, one := range t.g.sheet.ExcelTables {
		if excelTable == "" && t.hints.Range == "" && holds(one.At) {
			excelTable = one.Name
			t.g.bound(one.At)
		}
	}
	for _, name := range t.book.Names {
		if excelTable == "" && named == "" && t.hints.Range == "" && name.Sheet == t.g.sheet.Name && !strings.HasPrefix(name.Name, "_") && holds(name.At) {
			named = name.Name
			t.g.bound(name.At)
		}
	}
	sheets := 0
	for _, sheet := range t.book.Sheets {
		if !sheet.NoCells {
			sheets++
		}
	}
	switch prefix := commonPrefix(alike); {
	case excelTable != "":
		t.excel("excel_table: %s", quote(excelTable))
	case named != "":
		t.excel("named_range: %s", quote(named))
	case len(alike) > 1 && len(prefix) > 2:
		t.excel("sheets: %s", quote(prefix+"*"))
		t.note("%d sheets have the same header and are read together: %s.", len(alike), strings.Join(alike, ", "))
	case sheets > 1:
		t.excel("sheet: %s", quote(t.g.sheet.Name))
	}
	if len(others) > 0 && t.hints.Sheet == "" {
		t.note("Other sheets look like tables too: %s. For one of those, give --sheet.", strings.Join(others, ", "))
	}
	if t.hints.Range != "" {
		t.excel("range: %s", strings.ToUpper(strings.TrimSpace(t.hints.Range)))
	}
	if t.depth > 1 {
		t.excel("header_rows: %d", t.depth)
	}
}

// commonPrefix is what every name starts with, less the digits it ends in.
func commonPrefix(names []string) string {
	if len(names) == 0 {
		return ""
	}
	prefix := names[0]
	for _, name := range names {
		for !strings.HasPrefix(name, prefix) {
			_, size := lastRune(prefix)
			prefix = prefix[:len(prefix)-size]
		}
	}
	return strings.TrimRight(prefix, "0123456789")
}

// gaps says where an empty column stands between the header's columns: a
// table may stand on each side of it.
func (t *table) gaps() {
	if t.hints.Range != "" {
		return
	}
	for i := 1; i < len(t.cols); i++ {
		gap := t.cols[i-1] + 1
		if t.cols[i] == gap {
			continue
		}
		blank := true
		for row := t.row; row <= t.g.bottom(); row++ {
			blank = blank && t.g.show(row, gap) == ""
		}
		if blank {
			t.note("Column %s is empty. If there is a table on each side of it, give --range, such as %s:%s.", letters(gap), letters(t.cols[0]), letters(t.cols[i-1]))
			return
		}
	}
}

// filled are the columns of a row that hold something, among those from the
// header's first column to its last.
func (t *table) filled(row int) []int {
	var out []int
	for _, col := range t.g.columns(row) {
		if col >= t.cols[0] && col <= t.cols[len(t.cols)-1] {
			out = append(out, col)
		}
	}
	return out
}

// repeats says a row holds what a row of the header holds, and nothing
// else.
func (t *table) repeats(row int) bool {
	filled := t.filled(row)
	for i := range t.depth {
		same := len(filled) > 0
		for _, col := range filled {
			same = same && t.g.show(row, col) == t.g.show(t.row+i, col)
		}
		if same {
			return true
		}
	}
	return false
}

// isTotal says a row's first words name a total, and that it fills fewer
// columns than the header has.
func (t *table) isTotal(row int) bool {
	filled := t.filled(row)
	for _, col := range filled {
		if text := t.g.show(row, col); looksText(text) {
			return totalish.MatchString(text) && len(filled) < len(t.cols)
		}
	}
	return false
}

// rows says what each row under the header is: a row of data, a total, a
// row with one cell alone, or nothing. Where a row of words stands over
// columns that hold numbers above it, another table starts, and this one
// ends above that.
func (t *table) rows() {
	under := t.row + t.depth
	t.last = t.g.bottom()
	for row := under + 1; row <= t.last; row++ {
		filled, words := t.filled(row), 0
		for _, col := range filled {
			if !looksText(t.g.show(row, col)) {
				words = -len(t.cols) - 1
			} else if first := t.g.show(under, col); first != "" && !looksText(first) {
				words++
			}
		}
		if words < 2 || t.repeats(row) {
			continue
		}
		from := row
		for from > under && len(t.filled(from-1)) > 0 {
			from--
		}
		t.note("Another table seems to start on row %d. For that one, give --range %s%d:%s%d.", row, letters(filled[0]), from, letters(filled[len(filled)-1]), t.last)
		t.last, t.another = from-1, true
		break
	}
	for row := under; row <= t.last; row++ {
		switch filled := t.filled(row); {
		case len(filled) == 0 || t.repeats(row):
		case t.isTotal(row):
			t.totals = append(t.totals, row)
		case len(filled) == 1:
			t.alone[filled[0]] = append(t.alone[filled[0]], row)
		default:
			t.data = append(t.data, row)
		}
	}
}

// sections finds the section headings: a cell alone on its row, in one
// column, with rows of data under it, twice or more.
func (t *table) sections() {
	for col, rows := range t.alone {
		var with []string
		for i, row := range rows {
			next := t.last + 1
			if i+1 < len(rows) {
				next = rows[i+1]
			}
			if slices.ContainsFunc(t.data, func(data int) bool { return data > row && data < next }) {
				with = append(with, t.g.show(row, col))
			}
		}
		if len(with) > len(t.headings) || len(with) == len(t.headings) && len(with) > 0 && col < t.headCol {
			t.headCol, t.headings = col, with
		}
	}
	// The first heading may stand above the header.
	if above := t.g.columns(t.row - 1); len(t.headings) > 0 && len(above) == 1 && above[0] == t.headCol {
		t.headings = append([]string{t.g.show(t.row-1, t.headCol)}, t.headings...)
	}
	if len(t.headings) < 2 {
		t.headCol, t.headings = 0, nil
		return
	}
	if prefix := commonPrefix(t.headings); len(prefix) > 2 {
		t.headLike = prefix + "*"
	}
}

// beside drafts a column for each label above the header that ends in a
// colon and has a value in the cell to its right.
func (t *table) beside() {
	for row := t.g.within.Row1; row < t.row; row++ {
		for _, col := range t.g.columns(row) {
			label, value := t.g.show(row, col), t.g.show(row, col+1)
			if t.g.at(row, col).Kind != Text || !strings.HasSuffix(label, ":") || value == "" || plain(label) == "" {
				continue
			}
			t.draft.Columns = append(t.draft.Columns, Column{
				Name: t.unused(plain(label)), Type: textType(len([]rune(value)) * 2), Keys: []string{"right_of: " + quote(label)},
				Note: "the cell beside the label, above the header: " + strconv.Quote(clip(value)) + " on this sheet",
			})
		}
	}
}

// unused is a column's name, with a number after it where the draft has
// the name already.
func (t *table) unused(name string) string {
	taken := func(name string) bool {
		return slices.ContainsFunc(t.draft.Columns, func(c Column) bool { return c.Name == name })
	}
	if !taken(name) {
		return name
	}
	for n := 2; ; n++ {
		if numbered := fmt.Sprintf("%s_%d", name, n); !taken(numbered) {
			return numbered
		}
	}
}

// fill is how many rows of data hold something in a column.
func (t *table) fill(col int) int {
	n := 0
	for _, row := range t.data {
		if t.g.show(row, col) != "" {
			n++
		}
	}
	return n
}

func (t *table) full(col int) bool { return t.fill(col) == len(t.data) }

// everyRowHas picks the column every row of data holds: one that is filled
// on each of them and, where there are totals, that a total leaves blank,
// so that a total nobody listed fails the run and is not loaded. Beside a
// heading's column it lists a second, since a heading is a row that holds
// its own column alone.
func (t *table) everyRowHas() {
	var keys []Column
	inTotals := func(col int) bool {
		return slices.ContainsFunc(t.totals, func(row int) bool { return t.g.show(row, col) != "" })
	}
	for _, blankInTotals := range []bool{true, false} {
		for _, c := range t.draft.Columns {
			if len(keys) > 0 || c.col == 0 || c.fillDown || !t.full(c.col) {
				continue
			}
			if !blankInTotals || !inTotals(c.col) {
				keys = append(keys, c)
			}
		}
	}
	if t.headCol > 0 && len(keys) == 1 {
		for _, c := range t.draft.Columns {
			if c.col > t.headCol && c.col != keys[0].col && t.full(c.col) {
				keys = append(keys, c)
				break
			}
		}
	}
	slices.SortFunc(keys, func(a, b Column) int { return a.col - b.col })
	if len(keys) == 0 {
		t.excel("every_row_has: []  # no column is filled on every row of data: choose the columns a row of data always holds")
		return
	}
	names := make([]string, len(keys))
	for i, c := range keys {
		names[i] = quote(c.Name)
	}
	t.excel("every_row_has: [%s]  # filled on every row of data in this file", strings.Join(names, ", "))
}

// ends writes the rows to drop, by the first words of each total, and where
// the table ends: at a blank row, or at the text of the first row below the
// data that is no row of it.
func (t *table) ends() {
	var labels []string
	for _, row := range t.totals {
		for _, col := range t.filled(row) {
			if text := t.g.show(row, col); looksText(text) && t.g.at(row, col).Kind == Text {
				if text = escaped(text); !slices.Contains(labels, text) {
					labels = append(labels, text)
				}
				break
			}
		}
	}
	labels = together(labels)
	lastData := t.data[len(t.data)-1]
	gap := false
	for row := t.data[0]; row < lastData; row++ {
		gap = gap || len(t.filled(row)) == 0
	}
	loose := ""
	for row := lastData + 1; row <= t.last && loose == ""; row++ {
		filled := t.filled(row)
		if len(filled) != 1 || slices.Contains(t.totals, row) || t.g.at(row, filled[0]).Kind != Text {
			continue
		}
		if text := t.g.show(row, filled[0]); filled[0] != t.headCol || t.headLike != "" && !like(t.headLike, text) {
			loose = text
		}
	}
	// The last total, where it stands once and below the data, is the
	// better end: a table ends at its grand total.
	if n := len(labels); n > 0 && (loose != "" || t.another) && t.once(labels[n-1], lastData) {
		loose, labels, gap = labels[n-1], labels[:n-1], true
	}
	if len(labels) > 0 {
		t.excel("drop_rows: [%s]", quoteAll(labels))
	}
	blankBelow := lastData < t.g.bottom() && len(t.filled(lastData+1)) == 0
	switch {
	case loose != "" && !gap && blankBelow, loose == "" && t.another && !gap && blankBelow:
		t.excel("ends_at_blank_row: true")
	case loose != "":
		t.excel("ends_at: %s", quote(escaped(loose)))
	case t.another:
		t.note("Nothing was found that ends this table above the next one: give ends_at a text of the row it ends at.")
	}
}

// together puts the totals that start "Total " under one pattern, where
// there are two or more.
func together(labels []string) []string {
	starts := 0
	for _, label := range labels {
		if strings.HasPrefix(label, "Total ") {
			starts++
		}
	}
	if starts < 2 {
		return labels
	}
	return append([]string{"Total *"}, slices.DeleteFunc(labels, func(label string) bool { return strings.HasPrefix(label, "Total ") })...)
}

// once says exactly one total row holds a text, and that it stands below
// the last row of data.
func (t *table) once(label string, lastData int) bool {
	times := 0
	for _, row := range t.totals {
		for _, col := range t.filled(row) {
			if like(label, t.g.show(row, col)) {
				if times++; row < lastData {
					return false
				}
			}
		}
	}
	return times == 1
}
