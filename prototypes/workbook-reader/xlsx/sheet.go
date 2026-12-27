// PROTOTYPE for issue #381. Throwaway code, not product code.

package xlsx

// sheet.go: one pass over a sheet part, by hand. The loop is a function from
// the window to rows, and holds no state outside sheetReader, so that blocks
// of rows could later be given to several of them.

import (
	"bytes"
	"errors"
	"fmt"
	"unicode/utf8"

	"scoot-prototype/workbookreader/cell"
)

const (
	MaxRow = 1 << 20 // 1,048,576
	MaxCol = 1 << 14 // 16,384, column XFD
)

// Cell is one cell that holds something. Raw is valid until the row
// function returns.
type Cell struct {
	Col   int32 // from 1
	Kind  cell.Kind
	Style int32 // index into the workbook's cell formats, or -1
	Raw   []byte
	off   int32 // while the row is read: where Raw starts in the row's buffer, or -1
}

type Row struct {
	N      int32 // from 1
	Hidden bool
	Cells  []Cell
}

// Range is a block of cells, corners included.
type Range struct{ Row1, Col1, Row2, Col2 int32 }

// Layout is what a sheet part says beside its cells. Hidden columns stand
// before the cells in the part and merged cells after them, so the merges
// are known only once the whole sheet has been passed over.
type Layout struct {
	HiddenCols [][2]int32 // spans, ends included
	Merges     []Range
	Rows       int32 // rows that held a cell
	Cells      int64
	LastRow    int32
}

// ReadSheet passes over the sheet once and calls fn for each row that holds
// a cell, in order. With fn nil it reads the layout alone.
func (b *Book) ReadSheet(i int, fn func(*Row) error) (*Layout, error) {
	s := &b.Sheets[i]
	if s.Kind != Worksheet {
		return nil, b.errAt(s.part, "", fmt.Errorf("sheet %q is a %s, which holds no cells to read", s.Name, s.Kind))
	}
	rc, err := b.open(s.part, b.lim.SheetBytes, "the sheet")
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	sr := &sheetReader{b: b, w: newWin(rc), fn: fn}
	run := sr.run
	if b.viaXML {
		run = func() error { return sr.runXML(rc) }
	}
	if err := run(); err != nil {
		var re rowErr
		if errors.As(err, &re) {
			return nil, re.error // the row function's own error, not the reader's
		}
		return nil, b.errAt(s.part, sr.place(), err)
	}
	return &sr.lay, nil
}

type rowErr struct{ error }

var errInvalidUTF8 = errors.New("text that is not UTF-8")

type sheetReader struct {
	b   *Book
	w   *win
	fn  func(*Row) error
	lay Layout

	row     Row
	buf     []byte // the values of the row being read, end to end
	rowOpen bool
	prevRow int32

	// the cell being read
	inCell             bool
	col, prevCol       int32
	style              int32
	typ                byte // 'n', 's', 't' (str), 'i' (inlineStr), 'b', 'e', 'd'
	hasV, hasF, hasIS  bool
	valOff             int
	collect            bool // character data now belongs to the cell's value
	inV, inIS, inT     bool
	inPh               int
	lastCR             bool
	cellDepth          int
	lastRef            []byte
	lastRefBuf         [16]byte
	inData, sawData    bool
	inCols, inMerges   bool
	depth              int
	rootSeen, rootDone bool
	open               [][]byte // names of the open elements outside the cells
}

func (sr *sheetReader) place() string {
	switch {
	case sr.inCell:
		return "cell " + cellName(sr.row.N, sr.col)
	case sr.rowOpen:
		return fmt.Sprintf("row %d", sr.row.N)
	case sr.inData:
		return fmt.Sprintf("after row %d", sr.prevRow)
	case sr.sawData:
		return "after the cells"
	}
	return "before the cells"
}

func (sr *sheetReader) run() error {
	w := sr.w
	for {
		raw, more, ok := w.text()
		if sr.collect && len(raw) > 0 {
			var err error
			if sr.buf, err = appendText(sr.buf, raw, &sr.lastCR); err != nil {
				return err
			}
		}
		if more {
			continue
		}
		if !ok {
			if err := w.fail(); err != nil {
				return err
			}
			switch {
			case sr.inData:
				return errors.New("the sheet ends before </sheetData>")
			case !sr.rootDone:
				return errors.New("the sheet ends before </worksheet>")
			case !sr.sawData:
				return errors.New("the sheet has no <sheetData>")
			}
			return nil
		}
		t, kind, err := w.tag()
		if err != nil {
			return err
		}
		if kind != tagElem {
			if kind == tagCDATA && sr.collect {
				sr.buf = append(sr.buf, t...)
				sr.lastCR = false
			}
			continue
		}
		name, attrs, end, self := splitTag(t)
		if sr.inCell {
			if err := sr.inCellTag(name, end, self); err != nil {
				return err
			}
			continue
		}
		if sr.rowOpen {
			switch {
			case string(name) == "c" && !end:
				if err := sr.startCell(attrs, self); err != nil {
					return err
				}
			case string(name) == "row" && end:
				if err := sr.endRow(); err != nil {
					return err
				}
			default:
				// Nothing else belongs in a row. An extension list would be
				// stepped over by depth; none has been seen here.
				return fmt.Errorf("<%s> inside a row", t)
			}
			continue
		}
		if sr.inData {
			switch {
			case string(name) == "row" && !end:
				if err := sr.startRow(attrs, self); err != nil {
					return err
				}
			case string(name) == "sheetData" && end:
				sr.inData = false
				sr.depth--
				sr.open = sr.open[:len(sr.open)-1]
			default:
				return fmt.Errorf("<%s> between rows", t)
			}
			continue
		}
		// Outside the cells: rare tags, so the plain way.
		if end {
			sr.depth--
			full := bytes.TrimRight(t[1:], " \t\r\n")
			if sr.depth < 0 || !bytes.Equal(full, sr.open[len(sr.open)-1]) {
				return fmt.Errorf("<%s> closes nothing that is open", t)
			}
			sr.open = sr.open[:len(sr.open)-1]
			switch string(name) {
			case "cols":
				sr.inCols = false
			case "mergeCells":
				sr.inMerges = false
			}
			if sr.depth == 0 {
				sr.rootDone = true
			}
			continue
		}
		if sr.depth == 0 {
			if sr.rootSeen {
				return errors.New("a second root element")
			}
			sr.rootSeen = true
			if string(name) != "worksheet" {
				return fmt.Errorf("the root element is <%s>, not a worksheet", name)
			}
			if self {
				sr.rootDone = true
			}
		}
		if !self {
			sr.depth++
			// The few elements outside the cells are held by name, so that
			// each must be closed by its own end tag.
			sr.open = append(sr.open, append([]byte(nil), bytes.TrimRight(t[:len(t)-len(attrs)], " \t\r\n")...))
		}
		switch string(name) {
		case "sheetData":
			if sr.depth != 2-b2i(self) || sr.sawData {
				return errors.New("<sheetData> out of place")
			}
			sr.sawData = true
			sr.inData = !self
			if sr.inData && sr.fn == nil {
				// Only the layout is wanted: step over the cells without
				// reading them. A sheet whose comment or CDATA holds the
				// words "sheetData>" would be misread here, so a layout read
				// this way is checked against the full pass (CheckLayout).
				if !w.skipTo("sheetData>") {
					if err := w.fail(); err != nil {
						return err
					}
					return errors.New("the sheet ends before </sheetData>")
				}
				sr.inData = false
				sr.depth--
				sr.open = sr.open[:len(sr.open)-1]
			}
		case "cols":
			sr.inCols = !self && sr.depth == 2
		case "col":
			if sr.inCols {
				if err := sr.colSpan(attrs); err != nil {
					return err
				}
			}
		case "mergeCells":
			sr.inMerges = !self && sr.depth == 2
		case "mergeCell":
			if sr.inMerges {
				if err := sr.merge(attrs); err != nil {
					return err
				}
			}
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (sr *sheetReader) startRow(attrs []byte, self bool) error {
	sr.rowInit()
	for rest := attrs; ; {
		name, val, r, ok := nextAttr(rest)
		if !ok {
			sr.rowOpen = true
			return errors.New("the row's attributes will not parse")
		}
		if name == nil {
			break
		}
		rest = r
		if err := sr.rowAttr(string(name), val); err != nil {
			return err
		}
	}
	return sr.rowBegin(self)
}

func (sr *sheetReader) rowInit() { sr.row.N, sr.row.Hidden = sr.prevRow+1, false }

func (sr *sheetReader) rowAttr(name string, val []byte) error {
	switch name {
	case "r":
		v, ok := atoi(val, MaxRow)
		if !ok || v < 1 {
			return fmt.Errorf("a row numbered %q", val)
		}
		sr.row.N = int32(v)
	case "hidden":
		sr.row.Hidden = truthy(string(val))
	}
	return nil
}

func (sr *sheetReader) rowBegin(self bool) error {
	n := sr.row.N
	if n <= sr.prevRow {
		return fmt.Errorf("row %d stands after row %d", n, sr.prevRow)
	}
	if n > MaxRow {
		return fmt.Errorf("row %d is past the last row a sheet can have", n)
	}
	sr.prevRow = n
	sr.row.Cells = sr.row.Cells[:0]
	sr.buf = sr.buf[:0]
	sr.col = 0
	sr.rowOpen = !self
	return nil
}

func (sr *sheetReader) endRow() error {
	sr.rowOpen = false
	cells := sr.row.Cells
	if len(cells) == 0 {
		return nil
	}
	for i := range cells {
		if c := &cells[i]; c.off >= 0 {
			c.Raw = sr.buf[c.off : int(c.off)+len(c.Raw) : int(c.off)+len(c.Raw)]
		}
	}
	sr.lay.Rows++
	sr.lay.Cells += int64(len(cells))
	sr.lay.LastRow = sr.row.N
	if sr.fn != nil {
		if err := sr.fn(&sr.row); err != nil {
			return rowErr{err}
		}
	}
	return nil
}

func (sr *sheetReader) startCell(attrs []byte, self bool) error {
	sr.cellInit()
	for rest := attrs; ; {
		name, val, r, ok := nextAttr(rest)
		if !ok {
			return errors.New("the cell's attributes will not parse")
		}
		if name == nil {
			break
		}
		rest = r
		if err := sr.cellAttr(string(name), val); err != nil {
			return err
		}
	}
	return sr.cellBegin(self)
}

func (sr *sheetReader) cellInit() {
	sr.prevCol = sr.col
	sr.col++
	sr.typ, sr.style = 'n', -1
	sr.inCell = true // so that a failure names the cell
}

func (sr *sheetReader) cellAttr(name string, val []byte) error {
	switch name {
	case "r":
		c, row, ok := parseRef(val)
		if !ok {
			return fmt.Errorf("a cell reference of %q", val)
		}
		sr.col = c
		if row != sr.row.N {
			return fmt.Errorf("a cell that calls itself %s", val)
		}
	case "t":
		switch string(val) {
		case "n":
			sr.typ = 'n'
		case "s":
			sr.typ = 's'
		case "str":
			sr.typ = 't'
		case "inlineStr":
			sr.typ = 'i'
		case "b":
			sr.typ = 'b'
		case "e":
			sr.typ = 'e'
		case "d":
			sr.typ = 'd'
		default:
			return fmt.Errorf("a cell type of %q", val)
		}
	case "s":
		v, ok := atoi(val, 1<<30)
		if !ok {
			return fmt.Errorf("a style of %q", val)
		}
		sr.style = int32(v)
	}
	return nil
}

func (sr *sheetReader) cellBegin(self bool) error {
	if sr.col <= sr.prevCol {
		return fmt.Errorf("the cell stands after %s", cellName(sr.row.N, sr.prevCol))
	}
	if sr.col > MaxCol {
		return errors.New("the cell is past the last column a sheet can have")
	}
	if sr.style >= 0 && sr.b.hasStyles && int(sr.style) >= len(sr.b.fmtByXf) {
		return fmt.Errorf("style %d, where the workbook has %d", sr.style, len(sr.b.fmtByXf))
	}
	if self {
		sr.inCell = false
		return nil
	}
	sr.hasV, sr.hasF, sr.hasIS = false, false, false
	sr.valOff = len(sr.buf)
	sr.cellDepth = 0
	return nil
}

// inCellTag handles a tag met between <c> and </c>.
func (sr *sheetReader) inCellTag(name []byte, end, self bool) error {
	if sr.cellDepth == 0 && end {
		if string(name) != "c" {
			return fmt.Errorf("</%s> where </c> should stand", name)
		}
		return sr.endCell()
	}
	if end {
		sr.cellDepth--
	} else if !self {
		sr.cellDepth++
	}
	switch string(name) {
	case "v":
		// direct child of <c> only
		if end {
			if sr.cellDepth == 0 {
				sr.inV, sr.collect = false, false
			}
		} else if sr.cellDepth == 1-b2i(self) {
			if sr.hasV {
				return errors.New("a cell with two values")
			}
			sr.hasV = true
			if sr.typ != 'i' && !self { // a <v> beside an inline string is not its text
				sr.inV, sr.collect = true, true
				sr.lastCR = false
			}
		}
	case "f":
		if !end && sr.cellDepth == 1-b2i(self) {
			sr.hasF = true
		}
	case "is":
		if end {
			if sr.cellDepth == 0 {
				sr.inIS = false
			}
		} else if sr.cellDepth == 1-b2i(self) {
			if sr.hasIS {
				return errors.New("a cell with two inline strings")
			}
			sr.hasIS = true
			sr.inIS = !self && sr.typ == 'i'
		}
	case "t":
		if sr.inIS {
			sr.inT = !end && !self
			sr.collect = sr.inT && sr.inPh == 0
			if sr.collect {
				sr.lastCR = false
			}
		}
	case "rPh":
		if sr.inIS {
			if end {
				sr.inPh--
			} else if !self {
				sr.inPh++
			}
		}
	}
	return nil
}

func (sr *sheetReader) endCell() error {
	sr.inV, sr.inIS, sr.inT, sr.collect, sr.inPh = false, false, false, false, 0
	val := sr.buf[sr.valOff:]
	c := Cell{Col: sr.col, Style: sr.style, off: -1}
	keep := func(v []byte) { // v is a slice of sr.buf from valOff on
		c.off = int32(sr.valOff)
		c.Raw = v // only its length is used until the row ends
		sr.buf = sr.buf[:sr.valOff+len(v)]
	}
	switch sr.typ {
	case 'i':
		if !sr.hasIS {
			sr.buf = sr.buf[:sr.valOff]
			break
		}
		if hasEscape(val) {
			val = decodeEscapes(val)
		}
		if !utf8.Valid(val) {
			return errInvalidUTF8
		}
		c.Kind = cell.Text
		keep(val)
	case 't':
		if !sr.hasV {
			// A formula's text result with no <v> at all was never saved;
			// with an empty <v> it is saved, and is empty text.
			if sr.hasF {
				c.Kind = cell.FormulaNoValue
			}
			sr.buf = sr.buf[:sr.valOff]
			break
		}
		if hasEscape(val) {
			val = decodeEscapes(val)
		}
		if !utf8.Valid(val) {
			return errInvalidUTF8
		}
		c.Kind = cell.Text
		keep(val)
	default:
		val = trimXMLSpace(val)
		if len(val) == 0 {
			sr.buf = sr.buf[:sr.valOff]
			if sr.hasF {
				c.Kind = cell.FormulaNoValue
			}
			break
		}
		switch sr.typ {
		case 's':
			i, ok := atoi(val, 1<<31-1)
			if !ok {
				return fmt.Errorf("a shared string numbered %q", val)
			}
			if i >= len(sr.b.sst.refs) {
				return fmt.Errorf("shared string %d, where the workbook has %d", i, len(sr.b.sst.refs))
			}
			c.Kind = cell.Text
			c.Raw = sr.b.sst.get(i)
			sr.buf = sr.buf[:sr.valOff]
		case 'n':
			if !isNumber(val) {
				return fmt.Errorf("a number cell holding %q", clip(val))
			}
			c.Kind = cell.Number
			keep(moveFront(sr.buf, sr.valOff, val))
		case 'b':
			switch string(val) {
			case "1", "true":
				val = append(sr.buf[:sr.valOff], '1')
			case "0", "false":
				val = append(sr.buf[:sr.valOff], '0')
			default:
				return fmt.Errorf("a boolean cell holding %q", clip(val))
			}
			sr.buf = val
			c.Kind = cell.Bool
			keep(val[sr.valOff:])
		case 'e':
			c.Kind = cell.Error
			keep(moveFront(sr.buf, sr.valOff, val))
		case 'd':
			c.Kind = cell.ISODate
			keep(moveFront(sr.buf, sr.valOff, val))
		}
	}
	sr.inCell = false
	if c.Kind != cell.Blank {
		sr.row.Cells = append(sr.row.Cells, c)
	}
	return nil
}

// moveFront copies a trimmed value to where the cell's value began.
func moveFront(buf []byte, off int, v []byte) []byte {
	n := copy(buf[off:], v)
	return buf[off : off+n]
}

func clip(v []byte) []byte {
	if len(v) > 40 {
		return append(append([]byte(nil), v[:40]...), "..."...)
	}
	return v
}

func trimXMLSpace(v []byte) []byte {
	for len(v) > 0 && isSpace(v[0]) {
		v = v[1:]
	}
	for len(v) > 0 && isSpace(v[len(v)-1]) {
		v = v[:len(v)-1]
	}
	return v
}

// isNumber reports whether v is written as XML Schema writes a double:
// digits with an optional sign, point and exponent, or INF, -INF or NaN,
// which no number cell should hold and which are refused here.
func isNumber(v []byte) bool {
	i, digits := 0, 0
	if v[0] == '-' || v[0] == '+' {
		i++
	}
	for ; i < len(v) && v[i] >= '0' && v[i] <= '9'; i++ {
		digits++
	}
	if i < len(v) && v[i] == '.' {
		for i++; i < len(v) && v[i] >= '0' && v[i] <= '9'; i++ {
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(v) && (v[i] == 'e' || v[i] == 'E') {
		i++
		if i < len(v) && (v[i] == '-' || v[i] == '+') {
			i++
		}
		d := 0
		for ; i < len(v) && v[i] >= '0' && v[i] <= '9'; i++ {
			d++
		}
		if d == 0 {
			return false
		}
	}
	return i == len(v)
}

func atoi(v []byte, max int) (int, bool) {
	if len(v) == 0 || len(v) > 10 {
		return 0, false
	}
	n := 0
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, n <= max
}

// parseRef reads "BC12". It refuses a column past XFD and a row past the
// last, so neither can overflow.
func parseRef(v []byte) (col, row int32, ok bool) {
	i := 0
	for ; i < len(v); i++ {
		c := v[i] | 0x20
		if c < 'a' || c > 'z' {
			break
		}
		if col = col*26 + int32(c-'a'+1); col > MaxCol {
			return 0, 0, false
		}
	}
	if i == 0 || i == len(v) {
		return 0, 0, false
	}
	for ; i < len(v); i++ {
		c := v[i]
		if c < '0' || c > '9' {
			return 0, 0, false
		}
		if row = row*10 + int32(c-'0'); row > MaxRow {
			return 0, 0, false
		}
	}
	return col, row, row >= 1
}

// parseRange reads "B2:D9" or "B2", with or without $ signs.
func parseRange(s string) (Range, bool, error) {
	var clean []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '$' {
			clean = append(clean, s[i])
		}
	}
	a, b := clean, clean
	single := true
	for i, c := range clean {
		if c == ':' {
			a, b, single = clean[:i], clean[i+1:], false
			break
		}
	}
	c1, r1, ok1 := parseRef(a)
	c2, r2, ok2 := parseRef(b)
	if !ok1 || !ok2 || r2 < r1 || c2 < c1 {
		return Range{}, false, fmt.Errorf("%q is not a range of cells", s)
	}
	return Range{r1, c1, r2, c2}, single, nil
}

func (sr *sheetReader) merge(attrs []byte) error {
	for rest := attrs; ; {
		name, val, r, ok := nextAttr(rest)
		if !ok {
			return errors.New("a merged cell's attributes will not parse")
		}
		if name == nil {
			return errors.New("a merged cell with no ref")
		}
		rest = r
		if string(name) == "ref" {
			return sr.mergeRef(string(val))
		}
	}
}

func (sr *sheetReader) mergeRef(ref string) error {
	rg, _, err := parseRange(ref)
	if err != nil {
		return fmt.Errorf("a merged cell: %w", err)
	}
	sr.lay.Merges = append(sr.lay.Merges, rg)
	return nil
}

func (sr *sheetReader) colSpan(attrs []byte) error {
	var lo, hi, hidden []byte
	for rest := attrs; ; {
		name, val, r, ok := nextAttr(rest)
		if !ok {
			return errors.New("a column's attributes will not parse")
		}
		if name == nil {
			break
		}
		rest = r
		switch string(name) {
		case "min":
			lo = val
		case "max":
			hi = val
		case "hidden":
			hidden = val
		}
	}
	return sr.colSpanOf(lo, hi, hidden)
}

func (sr *sheetReader) colSpanOf(min, max, hidden []byte) error {
	if !truthy(string(hidden)) {
		return nil
	}
	lo, ok1 := atoi(min, MaxCol)
	hi, ok2 := atoi(max, MaxCol)
	if !ok1 || !ok2 || lo < 1 || hi < lo {
		return fmt.Errorf("a hidden column span from %q to %q", min, max)
	}
	sr.lay.HiddenCols = append(sr.lay.HiddenCols, [2]int32{int32(lo), int32(hi)})
	return nil
}

func colName(col int32) string {
	var b [3]byte
	i := len(b)
	for col > 0 {
		col--
		i--
		b[i] = byte('A' + col%26)
		col /= 26
	}
	return string(b[i:])
}

func cellName(row, col int32) string { return fmt.Sprintf("%s%d", colName(col), row) }

// CellName gives "B7" for row 7, column 2.
func CellName(row, col int32) string { return cellName(row, col) }

// CheckLayout fails if a layout read ahead of the cells differs from what
// the full pass found.
func (b *Book) CheckLayout(i int, ahead, full *Layout) error {
	same := len(ahead.Merges) == len(full.Merges) && len(ahead.HiddenCols) == len(full.HiddenCols)
	for j := 0; same && j < len(full.Merges); j++ {
		same = ahead.Merges[j] == full.Merges[j]
	}
	for j := 0; same && j < len(full.HiddenCols); j++ {
		same = ahead.HiddenCols[j] == full.HiddenCols[j]
	}
	if !same {
		return b.errAt(b.Sheets[i].part, "", errors.New("the merged cells read ahead of the rows are not those found after them"))
	}
	return nil
}
