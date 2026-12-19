package xmla

// Rows, and the narrow tokenizer that reads <row> elements (spec #123,
// section 4, "Reading a response").
//
// The tokenizer reads only what a rowset holds after its schema block: row
// elements, each a run of cells that hold text, and then the end tags that
// close the document. The one element it reads inside a cell is the server's
// Error. It reads no comments, CDATA sections, processing instructions or
// other elements inside a cell, and says so when it meets one.
//
// Scoot runs with asynchronous preemption off (ADR 0009), so a loop that
// calls no function cannot be stopped by the scheduler or the collector.
// Every loop here is built around a function call: bytes are searched with
// the bytes package and taken from the buffer a slice at a time, never
// walked one by one.

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"
)

// Rows is the rowset of one statement, read a row at a time as its bytes
// arrive.
type Rows struct {
	c     *Conn
	st    *statement
	br    *bufio.Reader
	cols  []Column
	names [][]byte // the element that carries each column
	row   []Value
	seen  []bool
	open  []string // the elements to close after the rows, innermost last

	n    int // rows read
	done bool
	err  error

	tag, text, plain []byte
}

func newRows(c *Conn, cols []Column, names [][]byte, open []string) *Rows {
	return &Rows{
		c: c, br: c.body, cols: cols, names: names, open: open,
		row: make([]Value, len(cols)), seen: make([]bool, len(cols)),
	}
}

// Columns are the rowset's columns, in the order of its schema block.
func (r *Rows) Columns() []Column { return r.cols }

// Next reads the next row and reports whether there is one. After it returns
// false, Err says whether the rows ended or failed.
func (r *Rows) Next() bool {
	if r.done {
		return false
	}
	// A context that ended while the caller held a row stops the rows here,
	// though more of them are already in the buffer.
	more, err := false, error(nil)
	if !r.st.stopped.Load() {
		more, err = r.next()
	}
	if more {
		return true
	}
	// With no error the response was read to its end, and the connection
	// can be used again unless the context ended first.
	r.done = true
	r.c.rows = nil
	r.err = r.c.end(r.st, err)
	return false
}

// Row is the row Next read, one value for each column. It is valid until the
// next call of Next.
func (r *Rows) Row() []Value { return r.row }

// Err is the error that ended the rows, or nil when they were read to their
// end.
func (r *Rows) Err() error { return r.err }

// Close stops reading. Before the end of the rows it leaves the rest of the
// response unread, so the connection is broken from then on.
func (r *Rows) Close() error {
	if !r.done {
		r.done = true
		r.c.stmt = nil
		r.st.stop()
		r.c.broken = true
		r.c.rows = nil
	}
	return nil
}

// maxTag bounds one tag. A response has no size limit, but a tag is an
// element's name and its attributes.
const maxTag = 1 << 20

const (
	tagStart = iota
	tagEnd
	tagEmpty // <name/>
)

// next reads one row into r.row, or the document's end.
func (r *Rows) next() (bool, error) {
	form, name, _, err := r.nextTag()
	if err != nil {
		return false, err
	}
	if form == tagEnd || string(name) != "row" {
		return false, r.finish(form, name)
	}
	r.n++
	for i := range r.row {
		r.row[i], r.seen[i] = Value{Kind: Null}, false
	}
	at := 0 // the column a cell is looked for first: the one after the last
	for form == tagStart {
		cellForm, name, attrs, err := r.nextTag()
		if err != nil {
			return false, err
		}
		if cellForm == tagEnd {
			if string(name) != "row" {
				return false, responseError("row %d is closed by </%s>", r.n, name)
			}
			break
		}
		i := r.column(name, at)
		if i < 0 {
			return false, responseError("row %d holds an element, %s, that the schema block does not declare", r.n, name)
		}
		if r.seen[i] {
			return false, r.cellError(i, errors.New("the row holds the column twice"))
		}
		r.seen[i], at = true, i+1
		if err := r.cell(i, cellForm, attrs); err != nil {
			return false, err
		}
	}
	return true, nil
}

// column finds the column an element carries, looking from column at on,
// since a row's cells come in the schema's order.
func (r *Rows) column(name []byte, at int) int {
	for k := range r.names {
		i := (at + k) % len(r.names)
		if bytes.Equal(r.names[i], name) {
			return i
		}
	}
	return -1
}

// cell reads the rest of one cell, whose start tag was just read, into
// r.row[i].
func (r *Rows) cell(i int, form int, attrs []byte) error {
	null, own := false, []byte(nil)
	if len(attrs) > 0 {
		var err error
		if null, own, err = cellAttributes(attrs); err != nil {
			return r.cellError(i, err)
		}
	}
	// The column's declared type decides how the cell is read, and an xsi:type
	// on the cell itself is not looked at. A column that declares none is read
	// cell by cell, by each one's own type. The attributes are valid only until
	// the next read.
	kind := r.cols[i].Type
	undeclared := kind == None
	if undeclared {
		kind = cellKind(own)
	}
	text := []byte(nil)
	if form == tagStart {
		if err := r.readText(); err != nil {
			return r.ended(err)
		}
		endForm, name, _, err := r.readTag()
		if err != nil {
			return err
		}
		if endForm != tagEnd {
			if string(localName(name)) == "Error" {
				return r.cellFailure(i, endForm, name)
			}
			return r.cellError(i, errors.New("the cell holds an element, "+string(name)+", where only text is read"))
		}
		if !bytes.Equal(name, r.names[i]) {
			return r.cellError(i, errors.New("the cell is closed by </"+string(name)+">"))
		}
		if text, err = r.unescape(r.text); err != nil {
			return r.cellError(i, err)
		}
	}
	if null {
		return nil // the row was filled with nulls
	}
	printed := string(text)
	v, err := parseValue(kind, printed)
	if err != nil {
		return r.cellError(i, err)
	}
	if undeclared {
		v.Text = printed
	}
	r.row[i] = v
	return nil
}

// cellError is a Response error about one cell. It names the column and the
// row and never holds the cell's value.
func (r *Rows) cellError(i int, err error) *Error {
	return &Error{
		Kind: Response, Column: r.cols[i].Name, Row: r.n, err: err,
		text: "row " + strconv.Itoa(r.n) + ", column " + strconv.Quote(r.cols[i].Name),
	}
}

// cellFailure reads an Error element, whose first tag was just read, out of a
// cell: SSAS Tabular puts one where an MDX cell raised an error. It is the
// statement's failure, with the server's code and message as written. The rest
// of the response is left unread.
//
// A Multidimensional server leaves such a cell out of the row instead. It
// reads as a Null, and nothing on the wire says so (spec #123, section 5,
// "Documented limit").
func (r *Rows) cellFailure(i int, form int, name []byte) error {
	failure := r.cellError(i, errors.New("the server gave an error in place of the cell's value"))
	failure.Kind = Statement
	if form == tagEmpty {
		return failure
	}
	open := []string{string(name)} // the elements open inside the cell, innermost last
	for len(open) > 0 {
		if err := r.readText(); err != nil {
			return r.ended(err)
		}
		form, name, _, err := r.readTag()
		if err != nil {
			return err
		}
		if form == tagStart {
			open = append(open, string(name))
		}
		if form != tagEnd {
			continue
		}
		last := len(open) - 1
		if string(name) != open[last] {
			return r.cellError(i, errors.New("the cell's "+open[last]+" element is closed by </"+string(name)+">"))
		}
		if last == 1 { // a child of the Error itself
			text, err := r.unescape(r.text)
			if err != nil {
				return r.cellError(i, err)
			}
			switch string(localName(name)) {
			case "ErrorCode":
				failure.Code = string(bytes.TrimSpace(text))
			case "Description":
				failure.Message = string(text)
			}
		}
		open = open[:last]
	}
	if failure.Message != "" {
		failure.err = errors.New(failure.Message)
	}
	return failure
}

// localName is an element's name without its prefix.
func localName(name []byte) []byte { return name[bytes.IndexByte(name, ':')+1:] }

// finish reads what follows the last row: the end tags of the elements the
// head of the response opened, and then the end of the message.
func (r *Rows) finish(form int, name []byte) error {
	for {
		if form != tagEnd {
			return responseError("an element, %s, follows the rows; only rows are read", name)
		}
		last := len(r.open) - 1
		if last < 0 {
			return responseError("the reply closes an element, %s, it did not open", name)
		}
		if string(localName(name)) != r.open[last] {
			return responseError("the reply closes %s with </%s>", r.open[last], name)
		}
		r.open = r.open[:last]
		if last == 0 {
			break
		}
		var err error
		if form, name, _, err = r.nextTag(); err != nil {
			return err
		}
	}
	// The message is read to its end, so the next one starts clean.
	err := r.readText()
	if err == nil {
		return responseError("the reply carries on after its document has closed")
	}
	if err != io.EOF {
		return err
	}
	if !onlySpace(r.text) {
		return responseError("text follows the reply's document")
	}
	return nil
}

// nextTag skips the white space between elements and reads the tag after
// it.
func (r *Rows) nextTag() (form int, name, attrs []byte, err error) {
	if err := r.readText(); err != nil {
		return 0, nil, nil, r.ended(err)
	}
	if !onlySpace(r.text) {
		return 0, nil, nil, responseError("text between the elements of row %d", r.n)
	}
	return r.readTag()
}

// ended turns the end of the message inside the document into a Response
// error and leaves an error from the layers below as it is.
func (r *Rows) ended(err error) error {
	if err == io.EOF {
		return responseError("the reply ends before its document is closed, after row %d", r.n)
	}
	return err
}

// readText reads text up to the next '<', which it leaves unread, into
// r.text. The text may be any length.
func (r *Rows) readText() error {
	r.text = r.text[:0]
	for {
		chunk, err := r.br.ReadSlice('<')
		switch err {
		case nil:
			r.text = append(r.text, chunk[:len(chunk)-1]...)
			return r.br.UnreadByte()
		case bufio.ErrBufferFull:
			r.text = append(r.text, chunk...)
		default:
			r.text = append(r.text, chunk...)
			return err
		}
	}
}

// readTag reads one tag, from its '<' through its '>', and returns its form,
// its name and its attributes as written. They are valid until the next
// read.
func (r *Rows) readTag() (form int, name, attrs []byte, err error) {
	r.tag = r.tag[:0]
	quote := byte(0)
	for {
		chunk, err := r.br.ReadSlice('>')
		if err != nil && err != bufio.ErrBufferFull {
			return 0, nil, nil, r.ended(err)
		}
		r.tag = append(r.tag, chunk...)
		if len(r.tag) > maxTag {
			return 0, nil, nil, responseError("a tag in row %d is longer than %d bytes", r.n, maxTag)
		}
		// A '>' inside a quoted attribute value does not end the tag.
		if quote = quoteAfter(chunk, quote); quote == 0 && err == nil {
			break
		}
	}
	body := r.tag[1 : len(r.tag)-1]
	switch {
	case len(body) > 0 && (body[0] == '!' || body[0] == '?'):
		return 0, nil, nil, responseError("the rows hold a comment, a CDATA section or a processing instruction, which are not read")
	case len(body) > 0 && body[0] == '/':
		form, body = tagEnd, body[1:]
	case len(body) > 0 && body[len(body)-1] == '/':
		form, body = tagEmpty, body[:len(body)-1]
	}
	name = body
	if i := bytes.IndexAny(body, " \t\r\n"); i >= 0 {
		name, attrs = body[:i], bytes.TrimLeft(body[i:], " \t\r\n")
	}
	if len(name) == 0 || form == tagEnd && len(attrs) > 0 {
		return 0, nil, nil, responseError("a tag in row %d is not well formed", r.n)
	}
	return form, name, attrs, nil
}

// quoteAfter follows quoted attribute values through b. It is given the
// quote that was open before b, or 0, and returns the one open after it.
func quoteAfter(b []byte, quote byte) byte {
	for len(b) > 0 {
		if quote != 0 {
			i := bytes.IndexByte(b, quote)
			if i < 0 {
				return quote
			}
			b, quote = b[i+1:], 0
			continue
		}
		i := bytes.IndexAny(b, `"'`)
		if i < 0 {
			return 0
		}
		quote, b = b[i], b[i+1:]
	}
	return quote
}

func onlySpace(b []byte) bool {
	return len(b) == 0 || len(bytes.TrimLeft(b, " \t\r\n")) == 0
}

// cellAttributes reads a cell's start tag for the two attributes SSAS puts on
// one: whether xsi:nil is true, and xsi:type as written, or nothing. Every
// other attribute is passed over.
func cellAttributes(attrs []byte) (null bool, xsiType []byte, err error) {
	for {
		attrs = bytes.TrimLeft(attrs, " \t\r\n")
		if len(attrs) == 0 {
			return null, xsiType, nil
		}
		eq := bytes.IndexByte(attrs, '=')
		if eq < 0 {
			return false, nil, errors.New("an attribute of the cell is not well formed")
		}
		name := bytes.TrimRight(attrs[:eq], " \t\r\n")
		rest := bytes.TrimLeft(attrs[eq+1:], " \t\r\n")
		if len(name) == 0 || len(rest) == 0 || rest[0] != '"' && rest[0] != '\'' {
			return false, nil, errors.New("an attribute of the cell is not well formed")
		}
		end := bytes.IndexByte(rest[1:], rest[0])
		if end < 0 {
			return false, nil, errors.New("an attribute of the cell is not well formed")
		}
		value := rest[1 : 1+end]
		switch string(name) {
		case "xsi:nil":
			null = string(value) == "true" || string(value) == "1"
		case "xsi:type":
			xsiType = value
		}
		attrs = rest[end+2:]
	}
}

// unescape returns text with its character and entity references replaced
// and its line ends made "\n", as an XML parser gives it. Text with neither
// is returned as it is.
func (r *Rows) unescape(text []byte) ([]byte, error) {
	if bytes.IndexByte(text, '&') < 0 && bytes.IndexByte(text, '\r') < 0 {
		return text, nil
	}
	out := r.plain[:0]
	for {
		i := bytes.IndexAny(text, "&\r")
		if i < 0 {
			out = append(out, text...)
			break
		}
		out = append(out, text[:i]...)
		if text[i] == '\r' {
			out = append(out, '\n')
			text = text[i+1:]
			if len(text) > 0 && text[0] == '\n' {
				text = text[1:]
			}
			continue
		}
		end := bytes.IndexByte(text[i:], ';')
		if end < 0 {
			return nil, errors.New("the cell holds a reference that is not closed")
		}
		var ok bool
		if out, ok = appendReference(out, text[i+1:i+end]); !ok {
			return nil, errors.New("the cell holds a reference that is not read")
		}
		text = text[i+end+1:]
	}
	r.plain = out
	return out, nil
}

// appendReference appends what the reference between '&' and ';' stands
// for: one of XML's five entities or a character by number.
func appendReference(out []byte, ref []byte) ([]byte, bool) {
	switch string(ref) {
	case "lt":
		return append(out, '<'), true
	case "gt":
		return append(out, '>'), true
	case "amp":
		return append(out, '&'), true
	case "quot":
		return append(out, '"'), true
	case "apos":
		return append(out, '\''), true
	}
	if len(ref) < 2 || ref[0] != '#' {
		return out, false
	}
	digits, base := string(ref[1:]), 10
	if digits[0] == 'x' {
		digits, base = digits[1:], 16
	}
	n, err := strconv.ParseUint(digits, base, 32)
	// The characters XML allows (XML 1.0, production 2).
	allowed := n == 0x9 || n == 0xA || n == 0xD || n >= 0x20 && n <= 0xD7FF ||
		n >= 0xE000 && n <= 0xFFFD || n >= 0x10000 && n <= 0x10FFFF
	if err != nil || !allowed || digits[0] == '+' || digits[0] == '-' {
		return out, false
	}
	return utf8.AppendRune(out, rune(n)), true
}
