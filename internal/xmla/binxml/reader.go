package binxml

import (
	"io"
	"unicode/utf8"
)

// Reader reads a binary XML document as it arrives, one item at a time, and
// builds no tree: it is what reads a reply's rows (the SSAS reader spec
// #581, section 5). It holds the document to everything Decode holds it to,
// the grammar, the rules of section 2 and the limits, and takes every choice
// Decode takes, since both stand on one scanner, but for the one its caller
// may ask it to take otherwise: RefuseExtensions.
//
// What it keeps is the two tables of names and a buffer of the bytes not yet
// read, which grows with the bytes that have arrived and never with a
// length the document gives. Reading an item allocates nothing, but for a
// comment, a processing instruction, a CDATA section and a namespace
// declaration, whose text it makes.
//
// The zero value is a Reader with no source: Begin gives it one.
type Reader struct {
	// RefuseExtensions has the Reader refuse an extension (2.1.10) by name,
	// at its token, in the documents begun after it is set. The documents
	// have a parser read past one, which Decode does, and so does a Reader
	// that is not told: what is inside an extension's length is then never
	// looked at. A reader of rows sets it, since an extension among the rows
	// could hold rows, and they would be lost with no error (the owner's
	// ruling of 2 January 2027).
	RefuseExtensions bool

	s      scanner
	headed bool // the header has been read
}

// Begin begins a new document, read from src. The Reader keeps its buffer.
// src's end, io.EOF, is the document's.
func (r *Reader) Begin(src io.Reader) {
	r.s = scanner{
		in: input{doc: r.s.in.doc[:0], src: src}, names: r.s.names[:0], qnames: r.s.qnames[:0], prefixes: r.s.prefixes,
		refuseExtensions: r.RefuseExtensions,
	}
	r.headed = false
}

// Next reads up to the next item of the document and returns it. The item
// after the last is End.
//
// An error is the Reader's last word: every later call gives the same one.
// It is an *Error when the document was refused, or ended too soon, which
// Ended tells apart; any other error is the source's own, as it came.
func (r *Reader) Next() (Item, error) {
	if !r.headed {
		r.headed = true
		if err := r.s.header(); err != nil {
			return Item{}, err
		}
	}
	return r.s.next()
}

// Ended says whether the document ended too soon: its source came to its
// end inside the document. The error Next gave is then an *Error whose
// Offset is the document's length. It is false of a document that was
// refused for what it holds, and of a source that failed.
func (r *Reader) Ended() bool { return r.s.in.cut }

// Version is the document's version, 1 or 2, once the first item is read.
func (r *Reader) Version() int { return r.s.version }

// XMLDecl is the document's XML declaration, once the first item is read,
// or nil when it has none.
func (r *Reader) XMLDecl() *XMLDecl { return r.s.xmlDecl }

// ItemKind is what an Item is.
type ItemKind uint8

const (
	// ElementStart: an element begins. Name is its qname.
	ElementStart ItemKind = iota + 1
	// AttributeStart: an attribute of the open element begins. Name is its
	// qname, and the AtomicValue items up to the next AttributeStart or
	// AttributesEnd are its values.
	AttributeStart
	// AttributesEnd: the open element's attributes have ended. An element
	// with no attribute has none.
	AttributesEnd
	// ElementEnd: the open element ends.
	ElementEnd
	// AtomicValue: an atomic value, of the attribute being read or of the
	// content. Type is its type and Raw its stored bytes; of an XSD-QNAME,
	// Name is the qname and Raw is nil.
	AtomicValue
	// CDataChunk: one chunk of a CDATA section. Text is its text.
	CDataChunk
	// CDataEnd: the CDATA section has ended.
	CDataEnd
	// CommentItem: a comment. Text is its text.
	CommentItem
	// PIItem: a processing instruction. Target is its name and Text its
	// data.
	PIItem
	// End: the document has ended.
	End
)

// Item is one item of a document, in the document's order.
type Item struct {
	Kind ItemKind
	Name QName
	Type Type
	// Raw is an atomic value as the document stores it, after its token and
	// without the length a type of any length begins with, held to the
	// type's rules (2.3, 2.4): the little-endian bytes of a number, the
	// UTF-16 code units of a text, which are well-formed, a decimal's
	// precision, scale, sign and integer. The bytes are the Reader's: they
	// are not to be changed, and are valid until the next call of Next.
	Raw    []byte
	Text   string
	Target string
}

// AppendText appends to dst, as UTF-8, the text of an SQL-NVARCHAR, an
// SQL-NCHAR or an SQL-NTEXT whose stored bytes are raw, and returns the
// longer slice. The text has at most three bytes for every two of raw.
func AppendText(dst, raw []byte) []byte {
	for i := 0; i+1 < len(raw); i += 2 {
		c := rune(raw[i]) | rune(raw[i+1])<<8
		switch {
		case c < utf8.RuneSelf:
			dst = append(dst, byte(c))
			continue
		case c >= 0xD800 && c < 0xDC00 && i+3 < len(raw):
			// The Reader has held the text to well-formed UTF-16, so a
			// high surrogate has its pair.
			d := rune(raw[i+2]) | rune(raw[i+3])<<8
			c = 0x10000 + (c-0xD800)<<10 + (d - 0xDC00)
			i += 2
		}
		dst = utf8.AppendRune(dst, c)
	}
	return dst
}
