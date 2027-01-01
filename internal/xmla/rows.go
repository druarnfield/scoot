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
// Bytes are searched with the bytes package and taken from the buffer a slice
// at a time. The one loop that walks them (wellformed.go) goes a few KiB to a
// call: scoot once ran with Go's asynchronous preemption off (ADR 0009), and
// a loop that called nothing could not then be stopped. No loop needs that
// now.

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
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

	// report is what Exception and Messages elements among the rows said.
	report report

	// ahead is the tag More read, which next takes in place of reading one.
	ahead *aheadTag

	n    int // rows read
	done bool
	err  error

	tag, text, plain []byte

	// bin, when set, is the throwaway binary reader the rows come from
	// (ticket #578): Next, More and Row go to it.
	bin       *binRows
	binPeeked bool
	binMore   bool
	binErr    error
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
	if r.c.closed {
		// The connection was closed under the rows. Nothing more is read,
		// and the context did not end.
		r.done = true
		r.err = ErrClosed
		return false
	}
	// A context that ended while the caller held a row stops the rows here,
	// though more of them are already in the buffer.
	more, err := false, error(nil)
	if !r.st.stopped.Load() && r.bin != nil {
		if r.binPeeked {
			more, err, r.binPeeked = r.binMore, r.binErr, false
		} else {
			more, err = r.bin.Next()
		}
	} else if !r.st.stopped.Load() {
		more, err = r.next()
		if err == errReported {
			err = r.report.failure(r.rest())
		}
	}
	if more {
		return true
	}
	// The rows have ended, read to their end or failed. end decides the
	// error and whether the connection can be used again: not when the
	// context ended first.
	r.done = true
	r.c.rows = nil
	r.err = r.c.end(r.st, err)
	return false
}

// aheadTag is what nextElement returned to More. The name is valid because
// nothing is read between More and Next.
type aheadTag struct {
	form int
	name []byte
	err  error
}

// More reports whether another row follows, and reads none of it. It is false
// when the rows have ended or failed: Next then says so, and Err which.
func (r *Rows) More() bool {
	if r.done || r.c.closed {
		return false
	}
	if r.bin != nil {
		// The binary reader has no tag to look at: the next row is read now
		// and handed over by Next. No caller holds a row across More.
		if !r.binPeeked {
			r.binMore, r.binErr = r.bin.Next()
			r.binPeeked = true
		}
		return r.binMore && r.binErr == nil
	}
	if r.ahead == nil {
		form, name, _, err := r.nextElement(false)
		r.ahead = &aheadTag{form: form, name: name, err: err}
	}
	return r.ahead.err == nil && isRow(r.ahead.form, r.ahead.name)
}

// isRow says whether a tag among the rows begins one.
func isRow(form int, name []byte) bool { return form != tagEnd && string(name) == "row" }

// Row is the row Next read, one value for each column. It is valid until the
// next call of Next.
func (r *Rows) Row() []Value {
	if r.bin != nil {
		return r.bin.row
	}
	return r.row
}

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
	var (
		form int
		name []byte
		err  error
	)
	if r.ahead != nil {
		form, name, err, r.ahead = r.ahead.form, r.ahead.name, r.ahead.err, nil
	} else {
		form, name, _, err = r.nextElement(false)
	}
	if err != nil {
		return false, err
	}
	if !isRow(form, name) {
		return false, r.finish(form, name)
	}
	r.n++
	for i := range r.row {
		r.row[i], r.seen[i] = Value{Kind: Null}, false
	}
	at := 0 // the column a cell is looked for first: the one after the last
	for form == tagStart {
		cellForm, name, attrs, err := r.nextElement(true)
		if err != nil {
			if err == errReported {
				r.open = append(r.open, "row")
			}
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
	// #551's ruling, under its switch: a 4-byte real lands as the real.
	real := rulings && (string(own) == "xsd:float" || !undeclared && r.cols[i].XSDType == "xsd:float")
	text := []byte(nil)
	if form == tagStart {
		if err := r.readText(); err != nil {
			return r.ended(err)
		}
		endForm, name, _, err := r.readTag()
		if err != nil {
			return err
		}
		if endForm != tagEnd && string(localName(name)) == "Error" {
			return r.reportedInCell(i)
		}
		if endForm != tagEnd && isReportTag(name) {
			if err := r.readReport(); err != nil {
				return err
			}
			if r.report.failed() {
				r.open = append(r.open, "row", string(localName(r.names[i])))
				return errReported
			}
			return r.cellError(i, errors.New("the cell holds messages, where only text is read"))
		}
		if endForm != tagEnd {
			return r.cellError(i, errors.New("the cell holds an element, "+string(name)+", where only text is read"))
		}
		if !bytes.Equal(name, r.names[i]) {
			return r.cellError(i, errors.New("the cell is closed by </"+string(name)+">"))
		}
		if err = checkText(r.text); err != nil {
			return r.cellError(i, err)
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
	if string(own) == "xsd:float" || !undeclared && r.cols[i].XSDType == "xsd:float" {
		rulingCells["a 4-byte real, text"]++
	}
	if real && v.Kind == Float {
		if f, err := strconv.ParseFloat(strings.TrimSpace(printed), 32); err == nil {
			v.Float = f
		}
	}
	if undeclared || keepPrinted {
		v.Text = printed
	}
	r.row[i] = v
	return nil
}

// cellError is a Response error about one cell. It names the column and the
// row and never holds the cell's value.
func (r *Rows) cellError(i int, err error) error {
	return &Error{
		Kind: Response, Column: r.cols[i].Name, Row: r.n, err: err,
		text: r.place(i),
	}
}

// place names the cell of column i in the row being read.
func (r *Rows) place(i int) string {
	return "row " + strconv.Itoa(r.n) + ", column " + strconv.Quote(r.cols[i].Name)
}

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
		// The head of the response does not keep its prefixes, so a closing
		// tag's is only checked to be a name.
		if string(localName(name)) != r.open[last] || !asciiName(name) {
			return responseError("the reply closes %s with </%s>", r.open[last], name)
		}
		r.open = r.open[:last]
		if last == 0 {
			break
		}
		var err error
		if form, name, _, err = r.nextElement(false); err != nil {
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

// errReported says the server has just reported an error among the rows. It
// never leaves Next, which puts the report in its place.
var errReported = errors.New("xmla: the server reported an error")

// nextElement is nextTag past any Exception, Messages and Fault elements,
// which it reads into r.report. It returns errReported after the first that says the
// statement failed. In a row, a column may have the name of either.
func (r *Rows) nextElement(inRow bool) (form int, name, attrs []byte, err error) {
	for {
		form, name, attrs, err = r.nextTag()
		if err != nil || form == tagEnd || !isReportTag(name) || inRow && r.column(name, 0) >= 0 {
			return form, name, attrs, err
		}
		failed := r.report.failed()
		if err := r.readReport(); err != nil {
			return 0, nil, nil, err
		}
		if !failed && r.report.failed() {
			return 0, nil, nil, errReported
		}
	}
}

// rest reads a reply to its end after the server has reported an error in
// it. Rows after the report are not read.
func (r *Rows) rest() error {
	form, name, _, err := r.nextElement(false)
	if err != nil {
		return err
	}
	return r.finish(form, name)
}

// localName is a tag's name without its namespace prefix.
func localName(name []byte) []byte { return name[bytes.IndexByte(name, ':')+1:] }

func isReportTag(name []byte) bool {
	local := string(localName(name))
	return local == "Exception" || local == "Messages" || local == "Fault"
}

// decoder is an XML decoder at the element whose start tag was just read,
// and that tag. It reads no further than the token it returns, so the row
// reader can carry on after the element's end.
func (r *Rows) decoder() (*xml.Decoder, *xml.StartElement, error) {
	dec := xml.NewDecoder(&afterTag{tag: bytes.Clone(r.tag), br: r.br})
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, xmlError(err)
	}
	start, ok := tok.(xml.StartElement)
	if !ok {
		return nil, nil, responseError("a tag in row %d is not well formed", r.n)
	}
	return dec, &start, nil
}

// afterTag reads a tag that was already taken from br, and then br. It is an
// io.ByteReader, which is what keeps the decoder from reading ahead.
type afterTag struct {
	tag []byte
	br  *bufio.Reader
}

func (a *afterTag) ReadByte() (byte, error) {
	if len(a.tag) > 0 {
		b := a.tag[0]
		a.tag = a.tag[1:]
		return b, nil
	}
	return a.br.ReadByte()
}

func (a *afterTag) Read(p []byte) (int, error) {
	if len(a.tag) > 0 {
		n := copy(p, a.tag)
		a.tag = a.tag[n:]
		return n, nil
	}
	return a.br.Read(p)
}

// readReport reads the Exception, Messages or Fault element whose start tag
// was just read.
func (r *Rows) readReport() error {
	dec, start, err := r.decoder()
	if err != nil {
		return err
	}
	return r.report.read(dec, start)
}

// reportedInCell is the error for a cell that holds an Error element, whose
// start tag was just read, in place of its value: SSAS Tabular puts one where
// an MDX cell raised an error. The rest of the reply is left unread, which
// breaks the connection.
//
// A Multidimensional server leaves such a cell out of the row instead. It
// reads as a Null, and nothing on the wire says so (spec #123, section 5,
// "Documented limit").
func (r *Rows) reportedInCell(i int) error {
	dec, start, err := r.decoder()
	if err != nil {
		return err
	}
	var se serverError
	if err := dec.DecodeElement(&se, start); err != nil {
		return xmlError(err)
	}
	e := statementError(r.place(i)+": the server failed the cell", []serverError{se})
	e.Column, e.Row = r.cols[i].Name, r.n
	return e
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
	if len(attrs) > 0 {
		if err := checkAttributes(attrs); err != nil {
			return 0, nil, nil, responseError("a tag in row %d: %v", r.n, err)
		}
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
