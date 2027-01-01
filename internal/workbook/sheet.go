package workbook

// sheet.go: the rules of a sheet's part: what a row and a cell are, and
// what is refused. Every reading of a sheet follows them: the tokenizer,
// and in the tests the reading through encoding/xml. They hold all their
// state in one sheetRules, so that blocks of rows could later be given to
// several.

import (
	"context"
	"errors"
	"fmt"
)

// Rows passes over a sheet once and calls fn for each row that holds a
// cell, in order. It gives what the sheet's part says beside its cells. A
// failure of fn stops the pass and is returned as it is, and so is the cause
// of ctx, which is asked at every row of the part, one that holds no cell too.
//
// Where Layout was called for the sheet first, Rows fails if it finds other
// merged cells or hidden columns than Layout did.
func (b *Book) Rows(ctx context.Context, sheet int, fn func(*Row) error) (*Layout, error) {
	lay, err := b.pass(ctx, sheet, fn, false)
	if err != nil {
		return nil, err
	}
	if ahead := b.ahead[sheet]; ahead != nil && !sameLayout(ahead, lay) {
		return nil, b.errIn(sheet, b.Sheets[sheet].part, "", errors.New("the merged cells and hidden columns read ahead of the rows are not those found after them"))
	}
	return lay, nil
}

// Layout passes over a sheet for what its part says beside its cells,
// stepping over the cells: the merged cells stand after the rows, and a
// read that needs them to find its header needs them first. ctx stops it as
// it does Rows.
func (b *Book) Layout(ctx context.Context, sheet int) (*Layout, error) {
	lay, err := b.pass(ctx, sheet, func(*Row) error { return nil }, true)
	if err != nil {
		return nil, err
	}
	b.ahead[sheet] = lay
	return lay, nil
}

func (b *Book) pass(ctx context.Context, sheet int, fn func(*Row) error, skipCells bool) (*Layout, error) {
	s := &b.Sheets[sheet]
	if s.Kind != SheetOfCells {
		return nil, b.errIn(sheet, s.part, "", fmt.Errorf("it is a %s, which holds no cells to read", s.Kind))
	}
	r, err := b.open(s.part, b.lim.Sheet, "the sheet")
	if err != nil {
		return nil, b.errIn(sheet, s.part, "", err)
	}
	rules := &sheetRules{ctx: ctx, b: b, fn: fn, skipCells: skipCells}
	if err := b.how.sheet(r, rules); err != nil {
		var re rowErr
		if errors.As(err, &re) {
			return nil, re.error
		}
		return nil, b.errIn(sheet, s.part, rules.place(), err)
	}
	return &rules.lay, nil
}

func sameLayout(a, b *Layout) bool {
	if len(a.Merged) != len(b.Merged) || len(a.HiddenColumns) != len(b.HiddenColumns) {
		return false
	}
	for i := range a.Merged {
		if a.Merged[i] != b.Merged[i] {
			return false
		}
	}
	for i := range a.HiddenColumns {
		if a.HiddenColumns[i] != b.HiddenColumns[i] {
			return false
		}
	}
	return true
}

// rowErr marks a failure of the function the rows are handed to, or the
// cause of a cancel, which are not the reader's.
type rowErr struct{ error }

type sheetRules struct {
	ctx context.Context
	b   *Book
	fn  func(*Row) error
	lay Layout
	// skipCells lets a reading step over the cells without reading them.
	skipCells bool

	row     Row
	buf     []byte // the values of the row being read, end to end
	rowOpen bool
	prevRow int32

	// The cell being read.
	inCell            bool
	col, prevCol      int32
	style             int32 // the cell's style number, or -1
	typ               byte  // 'n', 's', 't' (str), 'i' (inlineStr), 'b', 'e', 'd'
	hasV, hasF, hasIS bool
	valOff            int
	// collect says character data now belongs to the cell's value: a
	// reading appends it to buf.
	collect   bool
	lastCR    bool // the tokenizer's: the data so far ended in a carriage return
	inIS      bool
	inPh      int
	cellDepth int

	// Outside the cells.
	inData, sawData    bool
	inCols, inMerges   bool
	rootSeen, rootDone bool
}

// place says where in the part the reading stands, for a failure.
func (s *sheetRules) place() string {
	switch {
	case s.inCell:
		return "cell " + CellName(s.row.N, s.col)
	case s.rowOpen && s.row.N > 0:
		return fmt.Sprintf("row %d", s.row.N)
	case s.inData:
		return fmt.Sprintf("after row %d", s.prevRow)
	case s.sawData:
		return "after the cells"
	}
	return "before the cells"
}

// open takes an element that starts outside the cells. depth counts it,
// the root being 1.
func (s *sheetRules) open(name []byte, depth int, self bool) error {
	if depth == 1 {
		if s.rootSeen {
			return errors.New("a second root element")
		}
		if string(name) != "worksheet" {
			return fmt.Errorf("the root element is <%s>, not a sheet of cells", name)
		}
		s.rootSeen, s.rootDone = true, self
		return nil
	}
	switch string(name) {
	case "sheetData":
		if depth != 2 || s.sawData {
			return errors.New("<sheetData> out of place")
		}
		s.sawData, s.inData = true, !self
	case "cols":
		s.inCols = !self && depth == 2
	case "mergeCells":
		s.inMerges = !self && depth == 2
	}
	return nil
}

// close takes the end of an element outside the cells. depth is that of
// the element closed.
func (s *sheetRules) close(name []byte, depth int) {
	switch string(name) {
	case "sheetData":
		s.inData = false
	case "cols":
		s.inCols = false
	case "mergeCells":
		s.inMerges = false
	}
	if depth == 1 {
		s.rootDone = true
	}
}

// finish is called at the part's end.
func (s *sheetRules) finish() error {
	switch {
	case s.inData:
		return errors.New("the sheet ends before </sheetData>")
	case !s.rootDone:
		return errors.New("the sheet ends before </worksheet>")
	case !s.sawData:
		return errors.New("the sheet has no <sheetData>")
	}
	return nil
}

// A row is taken in three steps: rowInit, rowAttr for each of its
// attributes that has no prefix, and rowBegin.
func (s *sheetRules) rowInit() {
	s.row.N, s.row.Hidden = s.prevRow+1, false
	s.rowOpen = true // so that a failure names the row
}

func (s *sheetRules) rowAttr(name, val []byte) error {
	switch string(name) {
	case "r":
		v, ok := atoi(val, MaxRow)
		if !ok || v < 1 {
			s.row.N = 0
			return fmt.Errorf("a row numbered %q", clip(val))
		}
		s.row.N = int32(v)
	case "hidden":
		s.row.Hidden = truthy(string(val))
	}
	return nil
}

func (s *sheetRules) rowBegin(self bool) error {
	if s.ctx.Err() != nil {
		return rowErr{context.Cause(s.ctx)}
	}
	n := s.row.N
	if n <= s.prevRow {
		return fmt.Errorf("the row stands after row %d", s.prevRow)
	}
	if n > MaxRow {
		return errors.New("the row is past the last row a sheet can have")
	}
	s.prevRow = n
	s.row.Cells = s.row.Cells[:0]
	s.buf = s.buf[:0]
	s.col = 0
	s.rowOpen = !self
	return nil
}

func (s *sheetRules) endRow() error {
	s.rowOpen = false
	cells := s.row.Cells
	if len(cells) == 0 {
		return nil
	}
	for i := range cells {
		if c := &cells[i]; c.off >= 0 {
			c.Raw = s.buf[c.off : int(c.off)+len(c.Raw) : int(c.off)+len(c.Raw)]
		}
	}
	if err := s.fn(&s.row); err != nil {
		return rowErr{err}
	}
	return nil
}

// A cell is taken as a row is: cellInit, cellAttr for each attribute that
// has no prefix, cellBegin, inCellTag for each tag inside it, and its
// character data appended to buf while collect is set.
func (s *sheetRules) cellInit() {
	s.prevCol = s.col
	s.col++
	s.typ, s.style = 'n', -1
	s.inCell = true // so that a failure names the cell
}

var cellTypes = map[string]byte{"n": 'n', "s": 's', "str": 't', "inlineStr": 'i', "b": 'b', "e": 'e', "d": 'd'}

func (s *sheetRules) cellAttr(name, val []byte) error {
	switch string(name) {
	case "r":
		c, row, ok := parseRef(val)
		if !ok {
			return fmt.Errorf("a cell reference of %q", clip(val))
		}
		s.col = c
		if row != s.row.N {
			return fmt.Errorf("the cell calls itself %s", val)
		}
	case "t":
		typ, ok := cellTypes[string(val)]
		if !ok {
			return fmt.Errorf("a cell type of %q", clip(val))
		}
		s.typ = typ
	case "s":
		v, ok := atoi(val, 1<<30)
		if !ok {
			return fmt.Errorf("a style of %q", clip(val))
		}
		s.style = int32(v)
	}
	return nil
}

func (s *sheetRules) cellBegin(self bool) error {
	if s.col <= s.prevCol {
		return fmt.Errorf("the cell stands after %s", CellName(s.row.N, s.prevCol))
	}
	if s.col > MaxColumn {
		return errors.New("the cell is past the last column a sheet can have")
	}
	if s.style >= 0 && s.b.formats != nil && int(s.style) >= len(s.b.formats) {
		return fmt.Errorf("style %d, where the workbook has %d", s.style, len(s.b.formats))
	}
	if self {
		s.inCell = false
		return nil
	}
	s.hasV, s.hasF, s.hasIS = false, false, false
	s.valOff = len(s.buf)
	s.cellDepth = 0
	return nil
}

// inCellTag takes a tag met between <c> and </c>, by its local name.
func (s *sheetRules) inCellTag(name []byte, end, self bool) error {
	if s.cellDepth == 0 && end {
		if string(name) != "c" {
			return fmt.Errorf("</%s> where </c> should stand", name)
		}
		return s.endCell()
	}
	if end {
		s.cellDepth--
	} else if !self {
		s.cellDepth++
	}
	// Whether a child of the cell itself starts here, or ends here.
	starts := !end && s.cellDepth == 1-b2i(self)
	ends := end && s.cellDepth == 0
	switch string(name) {
	case "v":
		if ends {
			s.collect = false
		}
		if starts {
			if s.hasV {
				return errors.New("a cell with two values")
			}
			s.hasV = true
			// A <v> beside an inline string is not its text.
			s.collect, s.lastCR = s.typ != 'i' && !self, false
		}
	case "f":
		s.hasF = s.hasF || starts
	case "is":
		if ends {
			s.inIS = false
		}
		if starts {
			if s.hasIS {
				return errors.New("a cell with two inline strings")
			}
			s.hasIS = true
			s.inIS = !self && s.typ == 'i'
		}
	case "t":
		if s.inIS {
			s.collect, s.lastCR = !end && !self && s.inPh == 0, false
		}
	case "rPh":
		if s.inIS && end {
			s.inPh--
		} else if s.inIS && !self {
			s.inPh++
		}
	}
	return nil
}

func (s *sheetRules) endCell() error {
	s.inIS, s.collect, s.inPh = false, false, 0
	c := Cell{Col: s.col, Format: general, off: -1}
	if s.style >= 0 && s.b.formats != nil {
		c.Format = s.b.formats[s.style]
	}
	var err error
	switch s.typ {
	case 'i':
		err = s.textValue(&c, s.hasIS)
	case 't':
		err = s.textValue(&c, s.hasV)
	default:
		err = s.plainValue(&c)
	}
	if err != nil {
		return err
	}
	s.inCell = false
	if c.Kind != Blank {
		s.row.Cells = append(s.row.Cells, c)
	}
	return nil
}

// keep makes v, a slice of buf from valOff on, the cell's value.
func (s *sheetRules) keep(c *Cell, kind Kind, v []byte) {
	c.Kind = kind
	c.off = int32(s.valOff)
	c.Raw = v // only its length is used until the row ends
	s.buf = s.buf[:s.valOff+len(v)]
}

// drop leaves the cell with no value: a formula with no saved value if it
// holds a formula, and otherwise a cell that is not there.
func (s *sheetRules) drop(c *Cell) {
	s.buf = s.buf[:s.valOff]
	if s.hasF {
		c.Kind = FormulaNoValue
	}
}

// textValue is the value of an inline string or of a formula's text. A
// formula's text result with no <v> at all was never saved; with an empty
// <v> it is saved, and is empty text.
func (s *sheetRules) textValue(c *Cell, has bool) error {
	if !has {
		s.drop(c)
		return nil
	}
	val := s.buf[s.valOff:]
	if err := checkText(val); err != nil {
		return err
	}
	if hasEscape(val) {
		val = decodeEscapes(val)
	}
	s.keep(c, Text, val)
	return nil
}

func (s *sheetRules) plainValue(c *Cell) error {
	val := trimXMLSpace(s.buf[s.valOff:])
	if len(val) == 0 {
		s.drop(c)
		return nil
	}
	switch s.typ {
	case 's':
		i, ok := atoi(val, 1<<31-1)
		if !ok {
			return &cellError{fmt.Sprintf("a shared string numbered %q", clip(val)), "a shared string with no number"}
		}
		if i >= len(s.b.sst.refs) {
			return fmt.Errorf("shared string %d, where the workbook has %d", i, len(s.b.sst.refs))
		}
		c.Kind = Text
		c.Raw = s.b.sst.get(i)
		s.buf = s.buf[:s.valOff]
	case 'n':
		if !isNumber(val) {
			return &cellError{fmt.Sprintf("a number cell holding %q", clip(val)), "a number cell that holds no number"}
		}
		s.keep(c, Number, moveFront(s.buf, s.valOff, val))
	case 'b':
		switch string(val) {
		case "1", "true":
			s.buf = append(s.buf[:s.valOff], '1')
		case "0", "false":
			s.buf = append(s.buf[:s.valOff], '0')
		default:
			return &cellError{fmt.Sprintf("a boolean cell holding %q", clip(val)), "a boolean cell that holds neither yes nor no"}
		}
		s.keep(c, Boolean, s.buf[s.valOff:])
	default: // 'e' and 'd'
		if err := checkText(val); err != nil {
			return err
		}
		kind := ErrorValue
		if s.typ == 'd' {
			kind = ISODate
		}
		s.keep(c, kind, moveFront(s.buf, s.valOff, val))
	}
	return nil
}

// moveFront copies a trimmed value to where the cell's value began.
func moveFront(buf []byte, off int, v []byte) []byte {
	n := copy(buf[off:], v)
	return buf[off : off+n]
}

// cellError is a cell whose text is not what its type says it is, or cannot
// be read. The text may be a value of a row, and scoot's records hold none
// (file sources spec #394, section 20), so it is worded twice.
type cellError struct {
	// said is the whole of it, and recorded the fault with no text of the
	// cell.
	said, recorded string
}

func (e *cellError) Error() string { return e.said }

// Recorded is the fault as scoot's records keep it. The text is in the run's
// result and its log.
func (e *cellError) Recorded() string {
	return e.recorded + "; its text is in the run's log, and is not kept in scoot's records"
}

// clip shortens a value for a message.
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
// digits with an optional sign, point and exponent. INF, -INF and NaN,
// which no number cell should hold, are refused.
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

// parseRef reads "BC12". It refuses a column past XFD and a row past the
// last, so that neither can overflow however long the reference is.
func parseRef(v []byte) (col, row int32, ok bool) {
	i := 0
	for ; i < len(v); i++ {
		c := v[i] | 0x20
		if c < 'a' || c > 'z' {
			break
		}
		if col = col*26 + int32(c-'a'+1); col > MaxColumn {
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
func parseRange(s string) (Range, error) {
	var clean []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '$' {
			clean = append(clean, s[i])
		}
	}
	a, b := clean, clean
	for i, c := range clean {
		if c == ':' {
			a, b = clean[:i], clean[i+1:]
			break
		}
	}
	c1, r1, ok1 := parseRef(a)
	c2, r2, ok2 := parseRef(b)
	if !ok1 || !ok2 || r2 < r1 || c2 < c1 {
		return Range{}, fmt.Errorf("%q is not a range of cells", s)
	}
	return Range{r1, c1, r2, c2}, nil
}

func (s *sheetRules) mergeRef(ref []byte, has bool) error {
	if !has {
		return errors.New("a merged cell with no ref")
	}
	rg, err := parseRange(string(ref))
	if err != nil {
		return fmt.Errorf("a merged cell: %w", err)
	}
	s.lay.Merged = append(s.lay.Merged, rg)
	return nil
}

func (s *sheetRules) colSpan(min, max, hidden []byte) error {
	if !truthy(string(hidden)) {
		return nil
	}
	lo, ok1 := atoi(min, MaxColumn)
	hi, ok2 := atoi(max, MaxColumn)
	if !ok1 || !ok2 || lo < 1 || hi < lo {
		return fmt.Errorf("a hidden column span from %q to %q", clip(min), clip(max))
	}
	s.lay.HiddenColumns = append(s.lay.HiddenColumns, Columns{int32(lo), int32(hi)})
	return nil
}
