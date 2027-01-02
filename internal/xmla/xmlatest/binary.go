package xmlatest

// The fake's binary XML: a text reply written again as the binary XML SSAS
// 2022 sends for it ([MS-BINXML]; spec #581, section 5). Section numbers in
// this file are [MS-BINXML]'s.
//
// What is the document's and what is the server's:
//
//   - A reply is version 1, and opens with an XML declaration.
//   - A name is declared once, before its first use. A rowset's columns are
//     declared before its schema block, and the names of an element that
//     follows a list of attributes inside that list, before its end.
//   - A column's element is its number: C0, C1, and with ten or more
//     columns C00, C01. The schema block's name says the same, and sql:field
//     the real name.
//   - A cell has no xsi:type: its value is sent as the type the attribute
//     says, or as the one its column declares.
//   - Every other value is a string, but for the numbers of an error's
//     Location.
//   - An attribute with no text is left out, though its name is declared,
//     and an element with none has no value.
//
// A reply made so is the server's byte for byte, but for a negative zero,
// which the text prints as 0. Two things are guesses: the bits of a 4-byte NaN
// (appendValue), and the type of the login's token (value, below).
//
// It is made from the text so that a test writes one reply and has both. It
// imports nothing of scoot's, so that it shares no mistake with the decoder.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	// ContentTypeBinary and ContentTypeBinaryCompressed are the TYPE of a
	// binary XML reply, plain and compressed.
	ContentTypeBinary           = "application/sx"
	ContentTypeBinaryCompressed = "application/sx+xpress"
)

// The tokens of section 2 that are not atomic values.
const (
	tokenQNameDef      = 0xEF
	tokenNameDef       = 0xF0
	tokenCDataEnd      = 0xF1
	tokenCData         = 0xF2
	tokenComment       = 0xF3
	tokenPI            = 0xF4
	tokenEndAttributes = 0xF5
	tokenAttribute     = 0xF6
	tokenEndElement    = 0xF7
	tokenElement       = 0xF8
	tokenSubset        = 0xF9
	tokenPublic        = 0xFA
	tokenSystem        = 0xFB
	tokenDoctype       = 0xFC
	tokenEncoding      = 0xFD
	tokenXMLDecl       = 0xFE
)

// The namespaces the writer knows by name.
const (
	nsXML     = "http://www.w3.org/XML/1998/namespace"
	nsSchema  = "http://www.w3.org/2001/XMLSchema"
	nsXSI     = "http://www.w3.org/2001/XMLSchema-instance"
	nsSQL     = "urn:schemas-microsoft-com:xml-sql"
	nsRowset  = "urn:schemas-microsoft-com:xml-analysis:rowset"
	nsEngine  = "http://schemas.microsoft.com/analysisservices/2003/engine"
	nsExt2003 = "http://schemas.microsoft.com/analysisservices/2003/ext"
)

// BinaryOptions say where a binary reply departs from the one SSAS would
// send. The zero value departs nowhere.
type BinaryOptions struct {
	// SendAs says which type a cell is sent as, for a pair of a declared
	// type and a sent one that the server was not seen to send. It is given
	// the column's name, as sql:field has it, and the row, from 1. Zero is
	// the type SSAS sends. A cell with no text has no value, whatever this
	// says.
	SendAs func(column string, row int) BinaryType
	// DeclareAfter puts the declaration of the columns' names after the end of
	// the schema block, right before the token of that number there: 1 is
	// before the first row, and 2 inside it. A name that is used sooner is
	// declared right before its first use, so a number past the reply's end
	// declares every name as late as it can be. Zero is before the schema
	// block, as SSAS does.
	DeclareAfter int
}

// Binary is a text reply as SSAS would send it in binary XML.
//
// A document that is cut is written as far as it goes, in whole tokens, and
// one that is not XML is returned as it is. A cell whose text its type cannot
// hold, which no server sends, is sent as a string. An error is a cell that
// SendAs gives a type its text does not fit.
func Binary(document string, o BinaryOptions) ([]byte, error) {
	var out bytes.Buffer
	w := NewBinaryWriter(&out, o)
	if _, err := io.WriteString(w, document); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// BinaryWriter takes a text reply and writes it on as binary XML, each token
// as soon as its text is whole, so a reply of any length is never held.
type BinaryWriter struct {
	w   io.Writer
	o   BinaryOptions
	out []byte // tokens not yet written on
	err error

	written  int // the bytes written on
	firstRow int // where among all the bytes the first row's element begins, or 0

	begun, raw bool   // the first text has been seen; it was not XML
	in         []byte // text not yet whole

	names  map[string]int
	qnames map[qname]int
	open   []openElement

	// schema holds the schema block until it ends, since a column's number
	// is as wide as the last one's.
	schema []schemaItem
	// columns are the rowset's, once the schema block has ended, and byName
	// where each element name of the text is among them.
	columns []binaryColumn
	byName  map[string]int
	row     int // rows begun

	attributesOpen bool // an attribute was written, and its list's end was not

	late   bool // the columns' names are still to be declared
	tokens int  // the next token's number since the schema block ended, from 1
}

// qname is a qname's three names (2.2.3).
type qname struct{ uri, prefix, local string }

type attribute struct {
	name  qname
	value string
}

// openElement is an element whose end has not come.
type openElement struct {
	name     qname
	scope    map[string]string // the namespaces in force inside it
	text     []byte            // its text since its last child
	children bool
	cell     *binaryCell
}

// binaryCell is a cell that is being read: what its value is sent as.
type binaryCell struct {
	column string
	sendAs BinaryType // what SendAs said
	usual  BinaryType // what SSAS sends
}

type binaryColumn struct{ name, xsdType, element string }

// schemaItem is the start or the end of an element of the schema block.
type schemaItem struct {
	start      bool
	name       qname
	attributes []attribute
}

// NewBinaryWriter returns a writer that writes to w. Close it at the end of
// the text, also when the text is cut.
func NewBinaryWriter(w io.Writer, o BinaryOptions) *BinaryWriter {
	return &BinaryWriter{w: w, o: o, names: map[string]int{}, qnames: map[qname]int{}, byName: map[string]int{}}
}

// Write takes the next of the text.
func (b *BinaryWriter) Write(text []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	b.in = append(b.in, text...)
	b.tokenize()
	return len(text), b.flush()
}

// Close writes what is left of a document that is cut, but for the end of a
// list of attributes: the names that come before it are not known. It does
// not close the writer below.
func (b *BinaryWriter) Close() error {
	if b.err != nil {
		return b.err
	}
	items := b.schema
	b.schema = nil
	b.writeSchema(items)
	return b.flush()
}

func (b *BinaryWriter) flush() error {
	if len(b.out) > 0 && b.err == nil {
		_, b.err = b.w.Write(b.out)
		b.written += len(b.out)
		b.out = b.out[:0]
	}
	return b.err
}

// tokenize takes the whole tokens from the text that has come.
func (b *BinaryWriter) tokenize() {
	if !b.begun {
		mark := []byte{0xEF, 0xBB, 0xBF}
		text := bytes.TrimLeft(bytes.TrimPrefix(b.in, mark), " \t\r\n")
		if len(text) == 0 || bytes.HasPrefix(mark, b.in) {
			return
		}
		b.begun, b.in = true, text
		if b.raw = text[0] != '<'; !b.raw {
			b.header()
		}
	}
	if b.raw {
		b.out, b.in = append(b.out, b.in...), b.in[:0]
		return
	}
	rest := b.in
	for len(rest) > 0 && b.err == nil {
		n := tokenEnd(rest)
		if n == 0 {
			break
		}
		b.token(string(rest[:n]))
		rest = rest[n:]
	}
	b.in = append(b.in[:0], rest...)
}

// tokenEnd is the length of the token the text begins with, or 0 when its
// end has not come. Character data ends where the next markup begins.
func tokenEnd(text []byte) int {
	if text[0] != '<' {
		return max(bytes.IndexByte(text, '<'), 0)
	}
	for _, kind := range []struct{ start, end string }{{"<!--", "-->"}, {"<![CDATA[", "]]>"}, {"<?", "?>"}} {
		if bytes.HasPrefix(text, []byte(kind.start)) {
			if i := bytes.Index(text[len(kind.start):], []byte(kind.end)); i >= 0 {
				return len(kind.start) + i + len(kind.end)
			}
			return 0
		}
		if bytes.HasPrefix([]byte(kind.start), text) && len(text) > 1 {
			return 0
		}
	}
	quote, depth := byte(0), 0
	for i, c := range text {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c == '>' && depth <= 0:
			return i + 1
		}
	}
	return 0
}

// token takes one token of the text.
func (b *BinaryWriter) token(text string) {
	switch {
	case text[0] != '<':
		if n := len(b.open); n > 0 {
			b.open[n-1].text = append(b.open[n-1].text, unescape(text)...)
		}
	case strings.HasPrefix(text, "<?xml ") && len(b.open) == 0:
		// The binary declaration is already written.
	case strings.HasPrefix(text, "<?"):
		b.textBefore()
		target, data, _ := strings.Cut(text[2:len(text)-2], " ")
		b.before()
		n := b.nameNumber(target)
		b.out = appendText(appendMB32(append(b.out, tokenPI), n), data)
	case strings.HasPrefix(text, "<!--"):
		b.textBefore()
		b.before()
		b.out = appendText(append(b.out, tokenComment), text[4:len(text)-3])
	case strings.HasPrefix(text, "<![CDATA["):
		b.textBefore()
		b.before()
		b.out = append(appendText(append(b.out, tokenCData), text[9:len(text)-3]), tokenCDataEnd)
	case strings.HasPrefix(text, "<!"):
		b.doctype(text)
	case strings.HasPrefix(text, "</"):
		b.end()
	default:
		b.start(text)
	}
}

// header writes the document's first bytes and its XML declaration (2.1.1,
// 2.1.2), which says nothing of standalone.
func (b *BinaryWriter) header() {
	b.out = append(b.out, 0xDF, 0xFF, 1, 0xB0, 0x04)
	b.out = appendText(append(b.out, tokenXMLDecl), "1.0")
	b.out = appendText(append(b.out, tokenEncoding), "UTF-16")
	b.out = append(b.out, 0)
}

var doctypeForm = regexp.MustCompile(`(?s)^<!DOCTYPE\s+([^\s\[>]+)\s*(?:SYSTEM\s+("[^"]*"|'[^']*')|PUBLIC\s+("[^"]*"|'[^']*')\s*("[^"]*"|'[^']*')?)?\s*(?:\[(.*)\])?\s*>$`)

// doctype writes a document type declaration (2.1.3). No server sends one.
func (b *BinaryWriter) doctype(text string) {
	m := doctypeForm.FindStringSubmatch(text)
	if m == nil {
		b.err = errors.New("xmlatest: markup that is not XML cannot be written as binary XML")
		return
	}
	b.out = appendText(append(b.out, tokenDoctype), m[1])
	for _, part := range []struct {
		token byte
		text  string
	}{{tokenSystem, unquote(m[2] + m[4])}, {tokenPublic, unquote(m[3])}, {tokenSubset, m[5]}} {
		if part.text != "" {
			b.out = appendText(append(b.out, part.token), part.text)
		}
	}
}

func unquote(s string) string { return strings.Trim(s, `"'`) }

var attributeForm = regexp.MustCompile(`([^\s=]+)\s*=\s*("[^"]*"|'[^']*')`)

// start takes a start tag, or an empty element's tag.
func (b *BinaryWriter) start(text string) {
	empty := strings.HasSuffix(text, "/>")
	body := strings.TrimSuffix(strings.TrimSuffix(text[1:], ">"), "/")
	tag, rest := body, ""
	if i := strings.IndexAny(body, " \t\r\n"); i >= 0 {
		tag, rest = body[:i], body[i:]
	}
	b.textBefore()

	var outer map[string]string
	if n := len(b.open); n > 0 {
		b.open[n-1].children = true
		outer = b.open[n-1].scope
	}
	found := attributeForm.FindAllStringSubmatch(rest, -1)
	scope, own := outer, false
	for _, m := range found {
		if prefix, ok := declares(m[1]); ok {
			if !own {
				scope, own = maps.Clone(outer), true
				if scope == nil {
					scope = map[string]string{}
				}
			}
			scope[prefix] = unescape(m[2][1 : len(m[2])-1])
		}
	}
	e := openElement{name: resolve(tag, scope, true), scope: scope}
	var attributes []attribute
	for _, m := range found {
		name := resolve(m[1], scope, false)
		if _, ok := declares(m[1]); ok {
			name = qname{prefix: m[1]} // 2.1.7
		}
		attributes = append(attributes, attribute{name, unescape(m[2][1 : len(m[2])-1])})
	}

	if b.schema != nil || e.name.uri == nsSchema && e.name.local == "schema" {
		if b.schema == nil {
			// A rowset begins. Its columns are its own, and so is the place
			// their names are declared at.
			b.columns, b.byName, b.late = nil, map[string]int{}, false
		}
		b.schema = append(b.schema, schemaItem{true, e.name, attributes})
		b.open = append(b.open, e)
		if empty {
			b.end()
		}
		return
	}

	inRoot := len(b.open) > 0 && b.open[len(b.open)-1].name == qname{uri: nsRowset, local: "root"}
	inRow := len(b.open) > 1 && b.open[len(b.open)-2].name == qname{uri: nsRowset, local: "root"} && b.open[len(b.open)-1].name.local == "row"
	switch {
	case inRoot && e.name.local == "row":
		b.row++
	case inRow:
		attributes = b.cell(&e, attributes)
	}
	b.writeStart(e.name, attributes)
	b.open = append(b.open, e)
	if empty {
		b.end()
	}
}

// cell makes an element of a row the cell it is: numbered, without its
// xsi:type, and with the type its value is sent as.
func (b *BinaryWriter) cell(e *openElement, attributes []attribute) []attribute {
	cell := &binaryCell{column: e.name.local}
	xsdType := ""
	if i, ok := b.byName[e.name.local]; ok {
		cell.column, xsdType, e.name.local = b.columns[i].name, b.columns[i].xsdType, b.columns[i].element
	}
	var kept []attribute
	for _, a := range attributes {
		if a.name.uri == nsXSI && a.name.local == "type" {
			xsdType = a.value
			continue
		}
		kept = append(kept, a)
	}
	cell.usual = sentAs(xsdType)
	if b.o.SendAs != nil {
		cell.sendAs = b.o.SendAs(cell.column, b.row)
	}
	e.cell = cell
	return kept
}

// end takes an end tag.
func (b *BinaryWriter) end() {
	n := len(b.open)
	if n == 0 {
		b.before()
		b.out = append(b.out, tokenEndElement)
		return
	}
	e := b.open[n-1]
	if b.schema != nil {
		b.open = b.open[:n-1]
		b.schema = append(b.schema, schemaItem{name: e.name})
		if e.name.local == "schema" {
			items := b.schema
			b.schema = nil
			b.writeSchema(items)
			b.late, b.tokens = b.o.DeclareAfter > 0, 1
		}
		return
	}
	if e.children {
		b.textBefore()
	} else if len(e.text) > 0 {
		b.value(&e)
	}
	b.open = b.open[:n-1]
	b.before()
	b.out = append(b.out, tokenEndElement)
}

// value writes the whole text of an element that has no child.
func (b *BinaryWriter) value(e *openElement) {
	text := string(e.text)
	b.before()
	switch {
	case e.cell != nil && e.cell.sendAs != 0:
		out, ok := appendValue(b.out, e.cell.sendAs, text)
		if !ok {
			b.err = fmt.Errorf("xmlatest: the cell of %s in row %d cannot be sent as %s", e.cell.column, b.row, e.cell.sendAs)
			return
		}
		b.out = out
	case e.cell != nil:
		b.out = appendValueOrString(b.out, e.cell.usual, text)
	case e.name.uri == nsEngine && errorNumbers[e.name.local]:
		b.out = appendValueOrString(b.out, SQLInt, text)
	case e.name.uri == nsExt2003 && e.name.local == "SspiHandshake":
		// A guess: no server was seen to send the login's token in binary XML,
		// which the client never asks for on the login.
		b.out = appendValueOrString(b.out, SQLBinary, text)
	default:
		b.out = appendValueOrString(b.out, SQLNVarChar, text)
	}
}

// errorNumbers are the elements of an error's Location that hold a number.
var errorNumbers = map[string]bool{"Line": true, "Column": true, "LineOffset": true, "TextLength": true}

// textBefore writes the text that stands before a child, a comment or the
// like, or after the last child. White space there only lays the document
// out, and is dropped.
func (b *BinaryWriter) textBefore() {
	n := len(b.open)
	if n == 0 {
		return
	}
	e := &b.open[n-1]
	if text := string(e.text); strings.TrimSpace(text) != "" && b.schema == nil {
		b.before()
		b.out = appendValueOrString(b.out, SQLNVarChar, text)
	}
	e.text = e.text[:0]
}

// writeSchema writes the schema block, with each column numbered.
func (b *BinaryWriter) writeSchema(items []schemaItem) {
	field := func(item schemaItem) (at int, column binaryColumn, ok bool) {
		for i, a := range item.attributes {
			switch {
			case a.name.uri == nsSQL && a.name.local == "field":
				column.name, ok = a.value, true
			case a.name == qname{local: "name"}:
				at, column.element = i, a.value
			case a.name == qname{local: "type"}:
				column.xsdType = a.value
			}
		}
		return at, column, ok && column.element != ""
	}
	columns := 0
	for _, item := range items {
		if _, _, ok := field(item); ok {
			columns++
		}
	}
	width := len(strconv.Itoa(columns))
	for _, item := range items {
		if at, column, ok := field(item); ok {
			element := fmt.Sprintf("C%0*d", width, len(b.columns))
			if _, taken := b.byName[column.element]; !taken {
				b.byName[column.element] = len(b.columns)
			}
			column.element, item.attributes[at].value = element, element
			b.columns = append(b.columns, column)
		}
	}
	if b.o.DeclareAfter <= 0 {
		b.declareColumns()
	}
	for _, item := range items {
		if !item.start {
			b.before()
			b.out = append(b.out, tokenEndElement)
			continue
		}
		b.writeStart(item.name, item.attributes)
	}
}

// declareColumns declares the name of every column.
func (b *BinaryWriter) declareColumns() {
	b.late = false
	for _, c := range b.columns {
		b.qnameNumber(qname{nsRowset, "", c.element})
	}
}

// before is called before each token that is not a declaration. A list of
// attributes ends here, right before the token that follows it, because the
// server declares the names of the next element inside the list.
func (b *BinaryWriter) before() {
	if b.attributesOpen {
		b.attributesOpen = false
		b.before()
		b.out = append(b.out, tokenEndAttributes)
	}
	if !b.late {
		return
	}
	if b.tokens == b.o.DeclareAfter {
		b.declareColumns()
	}
	b.tokens++
}

// writeStart writes an element's start and its attributes (2.1.6).
func (b *BinaryWriter) writeStart(name qname, attributes []attribute) {
	n := b.qnameNumber(name)
	b.before()
	if b.row == 1 && b.firstRow == 0 {
		b.firstRow = b.written + len(b.out)
	}
	b.out = appendMB32(append(b.out, tokenElement), n)
	open := false
	for _, a := range attributes {
		n := b.qnameNumber(a.name)
		if a.value == "" && a.name.prefix != "xmlns" {
			continue
		}
		b.before()
		b.out = appendMB32(append(b.out, tokenAttribute), n)
		b.before()
		b.out = appendText(append(b.out, byte(SQLNChar)), a.value)
		open = true
	}
	b.attributesOpen = open
}

// nameNumber is a name's number, which it is given here if it has none
// (2.2.1).
func (b *BinaryWriter) nameNumber(name string) int {
	if name == "" {
		return 0
	}
	n, ok := b.names[name]
	if !ok {
		n = len(b.names) + 1
		b.names[name] = n
		b.out = appendText(append(b.out, tokenNameDef), name)
	}
	return n
}

// qnameNumber is the same for a qname (2.2.3).
func (b *BinaryWriter) qnameNumber(q qname) int {
	n, ok := b.qnames[q]
	if !ok {
		uri, prefix, local := b.nameNumber(q.uri), b.nameNumber(q.prefix), b.nameNumber(q.local)
		b.out = append(b.out, tokenQNameDef)
		b.out = appendMB32(appendMB32(appendMB32(b.out, uri), prefix), local)
		n = len(b.qnames) + 1
		b.qnames[q] = n
	}
	return n
}

// declares reports whether an attribute's name declares a namespace, and for
// which prefix.
func declares(name string) (prefix string, ok bool) {
	if name == "xmlns" {
		return "", true
	}
	return strings.CutPrefix(name, "xmlns:")
}

// resolve is a name of the text as a qname. Only an element without a prefix
// is in the default namespace.
func resolve(name string, scope map[string]string, element bool) qname {
	prefix, local, ok := strings.Cut(name, ":")
	if !ok {
		prefix, local = "", name
		if !element {
			return qname{local: local}
		}
	}
	if prefix == "xml" {
		return qname{nsXML, prefix, local}
	}
	return qname{scope[prefix], prefix, local}
}

var referenceForm = regexp.MustCompile(`&(#[0-9]+|#x[0-9a-fA-F]+|[a-z]+);`)

// unescape reads character data, and a reference to any character, also one
// XML does not allow: binary XML carries it. A reference that is none is left
// as it is.
func unescape(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if !strings.Contains(text, "&") {
		return text
	}
	return referenceForm.ReplaceAllStringFunc(text, func(reference string) string {
		name := reference[1 : len(reference)-1]
		switch name {
		case "amp":
			return "&"
		case "lt":
			return "<"
		case "gt":
			return ">"
		case "quot":
			return `"`
		case "apos":
			return "'"
		}
		digits, base := strings.TrimPrefix(name, "#"), 10
		if hex, ok := strings.CutPrefix(digits, "x"); ok {
			digits, base = hex, 16
		}
		n, err := strconv.ParseUint(digits, base, 32)
		if err != nil || n > utf8.MaxRune {
			return reference
		}
		return string(rune(n))
	})
}

// appendMB32 appends a multi-byte integer (2.3.2).
func appendMB32(out []byte, n int) []byte {
	for ; n >= 0x80; n >>= 7 {
		out = append(out, byte(n)|0x80)
	}
	return append(out, byte(n))
}

// appendText appends a textdata (2.3.8).
func appendText(out []byte, text string) []byte {
	units := utf16.Encode([]rune(text))
	out = appendMB32(out, len(units))
	for _, u := range units {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}
