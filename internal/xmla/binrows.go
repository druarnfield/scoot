package xmla

// The rows of a reply that came as binary XML (the SSAS reader spec #581,
// section 5): the twin of the narrow tokenizer in rows.go, behind the same
// Rows. It reads the reply one item at a time from the decoder's Reader
// (binxml), which holds the bytes to the grammar, and builds no tree. What a
// rowset may hold is decided here, as rows.go decides it of text: rows, each
// a run of cells that hold one value or none, and then the ends of the
// elements the head opened.

import (
	"errors"
	"io"
	"strings"

	"github.com/druarnfield/scoot/internal/xmla/binxml"
)

// binaryRows reads one binary XML reply. A connection keeps one, with its
// buffers, for all its statements.
type binaryRows struct {
	in binxml.Reader

	// held is an item read ahead of its use, and heldErr the error that
	// came in its place.
	held    binxml.Item
	heldErr error
	holds   bool

	// names is the local name of the element that carries each column, and
	// declared what each column's cells must be sent as.
	names    []string
	declared []declared
	// closing is set once an element the head opened has ended: no row
	// follows it.
	closing bool

	texts texts
}

// reset begins a reply.
func (b *binaryRows) reset(message io.Reader) {
	// An extension is refused by name: the decoder would read past it, and
	// what is inside its length, rows among it, would be lost with no
	// error (the owner's ruling of 2 January 2027).
	b.in.RefuseExtensions = true
	b.in.Begin(message)
	b.held, b.heldErr, b.holds = binxml.Item{}, nil, false
	b.names, b.declared, b.closing = nil, nil, false
}

// item reads the next item of the reply. row is the last row read, for the
// error of a reply that ends too soon.
func (b *binaryRows) item(row int) (binxml.Item, error) {
	if b.holds {
		b.holds = false
		return b.held, b.heldErr
	}
	it, err := b.in.Next()
	if err != nil {
		return binxml.Item{}, b.failure(err, row)
	}
	return it, nil
}

// hold puts an item back, for the next call of item.
func (b *binaryRows) hold(it binxml.Item, err error) {
	b.held, b.heldErr, b.holds = it, err, true
}

// failure is the error of the rows for what stopped the decoder. A reply
// that ended inside its document is the Response error a text reply gives
// for the same, and one the decoder refused is a Response error with the
// decoder's words: neither is a lost connection, and neither is retried.
// Anything else came from the layers below, and is left as it is: a socket
// that closed is theirs to name.
func (b *binaryRows) failure(err error, row int) error {
	var refused *binxml.Error
	switch {
	case !errors.As(err, &refused):
		return err
	case b.in.Ended():
		return responseError("the reply ends before its document is closed, after row %d", row)
	}
	return &Error{Kind: Response, text: "the server's binary XML is not read", err: refused}
}

// more is Rows.More: whether another row follows, with none of it read.
func (b *binaryRows) more(r *Rows) bool {
	was := enter(PartBinary)
	it, err := b.element(r, false)
	leave(was)
	b.hold(it, err)
	return err == nil && b.isRow(&it)
}

// isRow says whether an item among the rows begins one. A row is known by
// its name as written, as the text reader knows it: row, under no prefix.
func (b *binaryRows) isRow(it *binxml.Item) bool {
	return it.Kind == binxml.ElementStart && it.Name.Local == "row" && it.Name.Prefix == "" && !b.closing
}

// written is an element's name as a text reply writes it: its prefix, if
// it has one, a colon, and its local name.
func written(name binxml.QName) string {
	if name.Prefix == "" {
		return name.Local
	}
	return name.Prefix + ":" + name.Local
}

// element reads the next item among the rows, or in one, past any
// Exception, Messages and Fault elements, which it reads into r.report. It
// returns errReported after the first that says the statement failed. In a
// row, a column may have the name of any of them.
func (b *binaryRows) element(r *Rows, inRow bool) (binxml.Item, error) {
	for {
		it, err := b.item(r.n)
		if err != nil || it.Kind != binxml.ElementStart || !isReportName(it.Name.Local) || inRow && it.Name.Prefix == "" && b.column(it.Name.Local, 0) >= 0 {
			return it, err
		}
		failed := r.report.failed()
		if err := b.readReport(&r.report, it.Name, r.n); err != nil {
			return binxml.Item{}, err
		}
		if !failed && r.report.failed() {
			return binxml.Item{}, errReported
		}
	}
}

// next reads one row into r.row, or the document's end. In a build that
// measures, the read is in the part of the binary tokens meanwhile
// (PartBinary), and in the part of the values where a cell's value is made.
func (b *binaryRows) next(r *Rows) (bool, error) {
	was := enter(PartBinary)
	more, err := b.readRow(r)
	leave(was)
	return more, err
}

// readRow is next, less its mark.
func (b *binaryRows) readRow(r *Rows) (bool, error) {
	it, err := b.element(r, false)
	if err != nil {
		return false, err
	}
	if !b.isRow(&it) {
		return false, b.finish(r, it)
	}
	r.n++
	for i := range r.row {
		r.row[i], r.seen[i] = Value{Kind: Null}, false
	}
	at := 0 // the column a cell is looked for first: the one after the last
	for {
		if it, err = b.element(r, true); err != nil {
			return false, err
		}
		switch it.Kind {
		case binxml.ElementEnd:
			return true, nil
		case binxml.ElementStart:
		case binxml.AttributeStart:
			// A row's own attributes say nothing of its cells.
			b.hold(it, nil)
			if err := b.attributes(r.n, nil); err != nil {
				return false, err
			}
			continue
		default:
			return false, b.misplaced(&it, r.n)
		}
		// A cell is known by its name as written too: under a prefix it
		// is no column's.
		i := -1
		if it.Name.Prefix == "" {
			i = b.column(it.Name.Local, at)
		}
		if i < 0 {
			return false, responseError("row %d holds an element, %s, that the schema block does not declare", r.n, written(it.Name))
		}
		if r.seen[i] {
			return false, r.cellError(i, errors.New("the row holds the column twice"))
		}
		r.seen[i], at = true, i+1
		if err := b.cell(r, i); err != nil {
			return false, err
		}
	}
}

// misplaced is the error for an item among the rows, or between a row's
// cells, that is neither an element nor an end.
func (b *binaryRows) misplaced(it *binxml.Item, row int) error {
	if it.Kind == binxml.AtomicValue {
		return responseError("a value between the elements of row %d", row)
	}
	return responseError("the rows hold a comment, a CDATA section or a processing instruction, which are not read")
}

// column finds the column an element carries, looking from column at on,
// since a row's cells come in the schema's order.
func (b *binaryRows) column(name string, at int) int {
	for k := range b.names {
		i := (at + k) % len(b.names)
		if b.names[i] == name {
			return i
		}
	}
	return -1
}

// cell reads the rest of one cell, whose start was just read, into
// r.row[i]: its value, or none, and its end.
func (b *binaryRows) cell(r *Rows, i int) error {
	null, valued := false, false
	for {
		it, err := b.item(r.n)
		if err != nil {
			// A refusal of the decoder's inside a cell names the cell too.
			var e *Error
			if errors.As(err, &e) && errors.As(e.err, new(*binxml.Error)) {
				return r.cellError(i, e.err)
			}
			return err
		}
		switch it.Kind {
		case binxml.ElementEnd:
			switch {
			case null:
				r.row[i] = Value{Kind: Null}
			case !valued:
				return b.empty(r, i)
			}
			return nil
		case binxml.AttributeStart:
			b.hold(it, nil)
			if err := b.attributes(r.n, func(name binxml.QName, value string) {
				if name.Local == "nil" && name.URI == nsXSI {
					null = value == "true" || value == "1"
				}
			}); err != nil {
				return err
			}
		case binxml.AtomicValue:
			if valued {
				return r.cellError(i, errors.New("the cell holds two values, where one is read"))
			}
			valued = true
			was := enter(PartValue)
			err := b.value(r, i, &it)
			leave(was)
			if err != nil {
				return err
			}
		case binxml.ElementStart:
			return b.elementInCell(r, i, it.Name)
		default:
			return r.cellError(i, errors.New("the cell holds a comment, a CDATA section or a processing instruction, which are not read"))
		}
	}
}

// empty reads a cell with no value: the empty string in a column of
// strings and in one that declares no type, as an empty element is in text,
// and in any other column what the text reader makes of no text.
func (b *binaryRows) empty(r *Rows, i int) error {
	kind, real := r.cols[i].Type, isReal(r.cols[i].XSDType)
	if kind == None {
		kind = String
	}
	v, err := parseValue(kind, real, "")
	if err != nil {
		return r.cellError(i, err)
	}
	r.row[i] = v
	return nil
}

// attributes reads the attributes of the element whose start, or whose
// first attribute's start, was just read, through their end, and calls have
// with each one's name and its value as text. An element with no attribute
// has none, and nothing is read.
func (b *binaryRows) attributes(row int, have func(name binxml.QName, value string)) error {
	it, err := b.item(row)
	if err != nil {
		return err
	}
	if it.Kind != binxml.AttributeStart {
		b.hold(it, nil)
		return nil
	}
	for {
		name, value := it.Name, ""
		for {
			if it, err = b.item(row); err != nil {
				return err
			}
			if it.Kind != binxml.AtomicValue {
				break
			}
			if have != nil {
				value += valueText(&it)
			}
		}
		if have != nil {
			have(name, value)
		}
		if it.Kind == binxml.AttributesEnd {
			return nil
		}
		// The decoder gives nothing else here but the next attribute.
	}
}

// finish reads what follows the last row: the ends of the elements the head
// of the response opened, and then the end of the document, which is the
// end of the message. The decoder holds the ends to the elements that are
// open.
func (b *binaryRows) finish(r *Rows, it binxml.Item) error {
	for {
		switch it.Kind {
		case binxml.End:
			return nil
		case binxml.ElementEnd:
			b.closing = true
		case binxml.ElementStart:
			return responseError("an element, %s, follows the rows; only rows are read", written(it.Name))
		case binxml.AtomicValue:
			return responseError("a value follows the rows; only rows are read")
		default:
			return b.misplaced(&it, r.n)
		}
		var err error
		if it, err = b.element(r, false); err != nil {
			return err
		}
	}
}

// rest reads a reply to its end after the server has reported an error in
// it. Rows after the report are not read.
func (b *binaryRows) rest(r *Rows) error {
	return b.readRest(&r.report, r.n)
}

// texts makes the strings of a reply's cells. A string a caller is handed
// must stay as it is for as long as the caller keeps it, so each is cut
// from a block that is written once and never again: a cell costs no
// allocation of its own, and a block is let go when the strings cut from it
// are.
type texts struct {
	block   strings.Builder // the block being filled: what is written to it is never changed
	scratch []byte
}

// textsBlock is the size of a block, and a string of a quarter of it or more
// is made by itself.
const textsBlock = 32 << 10

// utf16 is the string of UTF-16 code units as a binary reply stores them.
func (t *texts) utf16(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	t.scratch = binxml.AppendText(t.scratch[:0], raw)
	return t.keep(t.scratch)
}

// keep is a string of p's bytes.
func (t *texts) keep(p []byte) string {
	if len(p) >= textsBlock/4 {
		return string(p)
	}
	if t.block.Cap()-t.block.Len() < len(p) {
		t.block.Reset()
		t.block.Grow(textsBlock)
	}
	start := t.block.Len()
	t.block.Write(p)
	return t.block.String()[start:]
}
