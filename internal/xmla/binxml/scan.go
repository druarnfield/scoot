package binxml

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The limits of the decoder, which section 2 lets a parser set.
const (
	// maxNameBytes bounds a name's definition (2.2.1), in the bytes it is
	// stored in: 1 MiB, so 524,288 UTF-16 code units. It is the bound the
	// text reader puts on a tag.
	maxNameBytes = 1 << 20
	// maxDepth bounds how deep elements nest: an element inside 256 open
	// ones is refused.
	maxDepth = 256
	// maxNames bounds how many names and qnames a document defines, the
	// two counted together, between two flushes: both tables are kept
	// until a flush or the document's end, whatever is read meanwhile.
	maxNames = 1 << 16
	// maxNamesBytes bounds the names defined between two flushes, in the
	// bytes the document stores them in, all of them together: 16 MiB.
	// With maxNames it bounds what the two tables hold.
	maxNamesBytes = 16 << 20
)

// The tokens of the grammar that are no atomic type.
const (
	tokFlush         = 0xE9 // FLUSH-DEFINED-NAME-TOKENS
	tokExtn          = 0xEA
	tokEndNest       = 0xEB
	tokNest          = 0xEC
	tokQNameDef      = 0xEF
	tokNameDef       = 0xF0
	tokCDataEnd      = 0xF1
	tokCData         = 0xF2
	tokComment       = 0xF3
	tokPI            = 0xF4
	tokEndAttributes = 0xF5
	tokAttribute     = 0xF6
	tokEndElement    = 0xF7
	tokElement       = 0xF8
	tokSubset        = 0xF9
	tokPublic        = 0xFA
	tokSystem        = 0xFB
	tokDoctypeDecl   = 0xFC
	tokEncoding      = 0xFD
	tokXMLDecl       = 0xFE
)

var tokenNames = map[byte]string{
	tokFlush: "FLUSH-DEFINED-NAME-TOKENS", tokExtn: "EXTN-TOKEN", tokEndNest: "ENDNEST-TOKEN", tokNest: "NEST-TOKEN",
	tokQNameDef: "QNAMEDEF-TOKEN", tokNameDef: "NAMEDEF-TOKEN", tokCDataEnd: "CDATAEND-TOKEN", tokCData: "CDATA-TOKEN",
	tokComment: "COMMENT-TOKEN", tokPI: "PI-TOKEN", tokEndAttributes: "ENDATTRIBUTES-TOKEN",
	tokAttribute: "ATTRIBUTE-TOKEN", tokEndElement: "ENDELEMENT-TOKEN", tokElement: "ELEMENT-TOKEN",
	tokSubset: "SUBSET-TOKEN", tokPublic: "PUBLIC-TOKEN", tokSystem: "SYSTEM-TOKEN",
	tokDoctypeDecl: "DOCTYPEDECL-TOKEN", tokEncoding: "ENCODING-TOKEN", tokXMLDecl: "XMLDECL-TOKEN",
}

// atomic says of each byte whether it is the token of an atomic type.
var atomic = func() (is [256]bool) {
	for typ := range typeNames {
		is[typ] = true
	}
	return is
}()

// tokenName is the grammar's name for a byte where a token is read, or the
// byte in hexadecimal when the grammar has none for it.
func tokenName(b byte) string {
	if name, ok := tokenNames[b]; ok {
		return name
	}
	if name, ok := typeNames[Type(b)]; ok {
		return name
	}
	return fmt.Sprintf("the byte 0x%02X, which is no token of the grammar", b)
}

// kind is what the scanner read.
type kind uint8

const (
	evElement       kind = iota + 1 // an element begins: name
	evAttribute                     // an attribute of the open element begins: name
	evEndAttributes                 // the open element's attributes have ended
	evEndElement                    // the open element ends
	evValue                         // an atomic value, of the attribute or of the content: value
	evCData                         // one chunk of a CDATA section: text
	evCDataEnd                      // the CDATA section has ended
	evComment                       // a comment: text
	evPI                            // a processing instruction: target, text
	evEnd                           // the document has ended
)

// event is one item of a document, in the document's order.
type event struct {
	kind   kind
	name   QName
	value  Value
	text   string
	target string
}

// place is where in the grammar the scanner stands.
type place uint8

const (
	// inContent: the document's content or an element's.
	inContent place = iota
	// inOpening: after ELEMENT-TOKEN and its qname, with nothing but
	// metadata since. An attribute may begin; anything else is content.
	inOpening
	// inAttribute: after ATTRIBUTE-TOKEN and its qname. Atomic values,
	// metadata, another attribute or ENDATTRIBUTES-TOKEN.
	inAttribute
	// inCData: after a chunk of a CDATA section. Another chunk or
	// CDATAEND-TOKEN, and nothing else.
	inCData
)

// scanner reads a document one item at a time: next gives the next element,
// attribute, value, comment or the like, and holds the document to the
// grammar and the rules of section 2 as it goes. It keeps the two tables of
// names, how deep it is and where in the grammar, and nothing of what it
// has handed over: what it needs is in proportion to the names defined,
// which maxNames bounds in number and maxNamesBytes in size, and not to the
// document.
//
// It is what a reader of a reply as it arrives would stand on, in place of
// the tree (the SSAS reader spec #581, section 5).
//
// Its first error is its last word: header and next give that same error to
// every later call and read no more of the document. A value's bytes are
// taken before its rule is held, so a scanner that read on after a refusal
// would hand over an element with no value.
type scanner struct {
	in      input
	err     error // the first error, which every later call returns
	version int
	xmlDecl *XMLDecl

	names     []string
	qnames    []QName
	nameBytes int // the names since the last flush, in the bytes the document stores them in
	depth     int
	place     place

	// The open element's attributes, for the rules of 2.1.6 and 2.1.7.
	element  QName             // the element whose attributes are read
	prefixes map[string]string // each prefix the element maps, to its namespace
	attr     attribute         // the attribute being read
}

// attribute is what the rules need of the attribute being read.
type attribute struct {
	at        int // the ATTRIBUTE-TOKEN
	name      QName
	namespace bool   // it is a namespace declaration
	values    int    // how many atomic values it has
	text      string // a namespace declaration's value
}

// header reads the signature, the version, the encoding and the XML
// declaration if there is one (2.1.1, 2.1.2).
func (s *scanner) header() error {
	if s.err == nil {
		s.err = s.readHeader()
	}
	return s.err
}

func (s *scanner) readHeader() error {
	for i, want := range [2]byte{0xDF, 0xFF} {
		b, err := s.in.byte("the signature")
		if err != nil {
			return err
		}
		if b != want {
			return refuse(0, "the signature is not DF FF: byte %d is %02X", i, b)
		}
	}
	at := s.in.offset()
	v, err := s.in.byte("the header")
	if err != nil {
		return err
	}
	if v != 1 && v != 2 {
		return refuse(at, "version %d: a document is of version 1 or 2", v)
	}
	s.version = int(v)
	at = s.in.offset()
	for _, want := range [2]byte{0xB0, 0x04} {
		b, err := s.in.byte("the header")
		if err != nil {
			return err
		}
		if b != want {
			return refuse(at, "the encoding is not B0 04, UTF-16")
		}
	}
	if b, ok := s.in.peek(); !ok || b != tokXMLDecl {
		return nil
	}
	_, _ = s.in.byte("")
	decl := &XMLDecl{}
	if decl.Version, err = s.textdata(false, "the XML declaration"); err != nil {
		return err
	}
	if b, ok := s.in.peek(); ok && b == tokEncoding {
		_, _ = s.in.byte("")
		encoding, err := s.textdata(false, "the XML declaration's encoding")
		if err != nil {
			return err
		}
		decl.Encoding = &encoding
	}
	at = s.in.offset()
	standalone, err := s.in.byte("the XML declaration")
	if err != nil {
		return err
	}
	if standalone > 2 {
		return refuse(at, "the standalone byte of the XML declaration is %d: it is 0, 1 or 2", standalone)
	}
	decl.Standalone = Standalone(standalone)
	s.xmlDecl = decl
	return nil
}

// next reads up to the next item and returns it.
func (s *scanner) next() (event, error) {
	if s.err != nil {
		return event{}, s.err
	}
	ev, err := s.read()
	s.err = err
	return ev, err
}

func (s *scanner) read() (event, error) {
	for {
		if !s.in.more() {
			return s.end()
		}
		at := s.in.offset()
		b, _ := s.in.byte("")
		if s.place == inCData {
			return s.afterCData(b, at)
		}
		if metadata, err := s.metadata(b, at); err != nil {
			return event{}, err
		} else if metadata {
			continue
		}
		if s.place == inAttribute {
			return s.afterAttribute(b, at)
		}
		if s.place == inOpening && b == tokAttribute {
			return s.attribute(at)
		}
		s.place = inContent
		return s.content(b, at)
	}
}

// metadata reads what the grammar calls metadata, which leaves nothing
// behind but the two tables: the definition of a name or a qname, a flush
// and an extension. It says whether the token b, at the byte at, was one.
// The two tokens the decoder refuses on purpose are refused here, wherever
// they stand.
func (s *scanner) metadata(b byte, at int) (bool, error) {
	switch b {
	case tokNameDef, tokQNameDef:
		// The definition past the bound is refused at its token, before
		// any of it is read.
		if len(s.names)+len(s.qnames) >= maxNames {
			return false, refuse(at, "%s after %d definitions: at most %d names and qnames together are defined between two flushes", tokenName(b), maxNames, maxNames)
		}
		if b == tokNameDef {
			return true, s.nameDef()
		}
		return true, s.qnameDef()
	case tokFlush:
		// 2.2: both tables are emptied. What was read of them is held by
		// value, so nothing read is lost.
		// The scanner lets go of them: a table emptied in place would keep
		// every old name reachable.
		s.names, s.qnames, s.nameBytes = nil, nil, 0
		return true, nil
	case tokExtn:
		return true, s.extension()
	case tokDoctypeDecl:
		return false, refuse(at, "DOCTYPEDECL-TOKEN: a document type declaration is not read")
	case tokNest:
		return false, refuse(at, "NEST-TOKEN: a nested document is not read")
	}
	return false, nil
}

// afterCData reads the token b after a chunk of a CDATA section (2.1.8).
func (s *scanner) afterCData(b byte, at int) (event, error) {
	switch b {
	case tokCData:
		return s.cdata()
	case tokCDataEnd:
		s.place = inContent
		return event{kind: evCDataEnd}, nil
	}
	return event{}, refuse(at, "%s inside a CDATA section, which CDATAEND-TOKEN ends", tokenName(b))
}

// afterAttribute reads the token b after an attribute's qname or one of its
// values (2.1.6).
func (s *scanner) afterAttribute(b byte, at int) (event, error) {
	switch {
	case atomic[b]:
		return s.attributeValue(Type(b), at)
	case b == tokAttribute:
		if err := s.endAttribute(); err != nil {
			return event{}, err
		}
		return s.attribute(at)
	case b == tokEndAttributes:
		if err := s.endAttribute(); err != nil {
			return event{}, err
		}
		s.place = inContent
		return event{kind: evEndAttributes}, nil
	}
	return event{}, refuse(at, "%s inside an element's attributes, which ENDATTRIBUTES-TOKEN ends", tokenName(b))
}

// content reads the token b where the grammar has content (2.1.5).
func (s *scanner) content(b byte, at int) (event, error) {
	switch b {
	case tokElement:
		return s.startElement(at)
	case tokEndElement:
		if s.depth == 0 {
			return event{}, refuse(at, "ENDELEMENT-TOKEN with no element open")
		}
		s.depth--
		return event{kind: evEndElement}, nil
	case tokCData:
		return s.cdata()
	case tokComment:
		text, err := s.textdata(false, "a comment")
		if err != nil {
			return event{}, err
		}
		return event{kind: evComment, text: text}, nil
	case tokPI:
		return s.pi()
	case tokAttribute:
		return event{}, refuse(at, "ATTRIBUTE-TOKEN where content is read: an attribute comes after its element's qname and before the element's content")
	case tokEndAttributes:
		return event{}, refuse(at, "ENDATTRIBUTES-TOKEN with no attribute before it")
	case tokCDataEnd:
		return event{}, refuse(at, "CDATAEND-TOKEN with no CDATA section open")
	case tokXMLDecl:
		return event{}, refuse(at, "XMLDECL-TOKEN after the document's start: an XML declaration comes first or not at all")
	}
	if !atomic[b] {
		return event{}, refuse(at, "%s where content is read", tokenName(b))
	}
	v, err := s.value(Type(b), at)
	if err != nil {
		return event{}, err
	}
	return event{kind: evValue, value: v}, nil
}

// pi reads a processing instruction after PI-TOKEN (2.1.4).
func (s *scanner) pi() (event, error) {
	target, err := s.name("a processing instruction's target")
	if err != nil {
		return event{}, err
	}
	text, err := s.textdata(false, "a processing instruction")
	if err != nil {
		return event{}, err
	}
	return event{kind: evPI, target: target, text: text}, nil
}

// end is the end of the bytes: the end of the document when nothing is
// open.
func (s *scanner) end() (event, error) {
	switch {
	case s.place == inCData:
		return event{}, s.in.ended("a CDATA section")
	case s.place == inAttribute:
		return event{}, s.in.ended("an element's attributes")
	case s.depth > 0:
		return event{}, s.in.ended(fmt.Sprintf("an element: %d are open", s.depth))
	}
	return event{kind: evEnd}, nil
}

// startElement reads an element's qname after ELEMENT-TOKEN, which was at
// the byte at (2.1.6).
func (s *scanner) startElement(at int) (event, error) {
	name, err := s.qname("an element's name")
	if err != nil {
		return event{}, err
	}
	if name.Prefix != "" && name.URI == "" {
		return event{}, refuse(at, "an element's prefix %s is mapped to the empty namespace", quotePrefix(name.Prefix))
	}
	if s.depth == maxDepth {
		return event{}, refuse(at, "an element inside %d open ones: elements nest %d deep at most", maxDepth, maxDepth)
	}
	s.depth++
	s.element = name
	s.place = inOpening
	return event{kind: evElement, name: name}, nil
}

// cdata reads one chunk of a CDATA section after CDATA-TOKEN (2.1.8).
func (s *scanner) cdata() (event, error) {
	text, err := s.textdata(false, "a CDATA section")
	if err != nil {
		return event{}, err
	}
	s.place = inCData
	return event{kind: evCData, text: text}, nil
}

// isNamespaceDeclaration says whether an attribute's qname is a namespace
// declaration's (2.1.7): its prefix is "xmlns" or begins "xmlns:".
func isNamespaceDeclaration(q QName) bool {
	return q.Prefix == "xmlns" || strings.HasPrefix(q.Prefix, "xmlns:")
}

// attribute reads an attribute's qname after ATTRIBUTE-TOKEN, which was at
// the byte at, and holds it to the rules of 2.1.6 and 2.1.7.
func (s *scanner) attribute(at int) (event, error) {
	name, err := s.qname("an attribute's name")
	if err != nil {
		return event{}, err
	}
	if s.place == inOpening {
		// The element's first attribute. The map is made again after an
		// element that filled it, since emptying a large one costs its
		// size every time.
		if s.prefixes == nil || len(s.prefixes) > 64 {
			s.prefixes = map[string]string{}
		} else {
			clear(s.prefixes)
		}
		if s.element.Prefix != "" || s.element.URI != "" {
			s.prefixes[s.element.Prefix] = s.element.URI
		}
	}
	s.attr = attribute{at: at, name: name}
	switch {
	case isNamespaceDeclaration(name):
		s.attr.namespace = true
		if name.Local != "" {
			return event{}, refuse(at, "a namespace declaration with a local name: its prefix is %s, and its local name is empty", quotePrefix(name.Prefix))
		}
		if name.URI != "" {
			return event{}, refuse(at, "a namespace declaration with a namespace URI: its prefix is %s, and its namespace URI is empty", quotePrefix(name.Prefix))
		}
	case name.Prefix == "":
		if name.URI != "" {
			return event{}, refuse(at, "an attribute with no prefix is in a namespace")
		}
	case name.URI == "":
		return event{}, refuse(at, "an attribute's prefix %s is mapped to the empty namespace", quotePrefix(name.Prefix))
	default:
		if err := s.mapPrefix(at, name.Prefix, name.URI); err != nil {
			return event{}, err
		}
	}
	s.place = inAttribute
	return event{kind: evAttribute, name: name}, nil
}

// attributeValue reads an atomic value of the attribute being read, whose
// token was at the byte at.
func (s *scanner) attributeValue(typ Type, at int) (event, error) {
	if s.attr.namespace {
		if s.attr.values == 1 {
			return event{}, refuse(at, "a namespace declaration with more than one atomic value")
		}
		if typ != SQLNVarChar && typ != SQLNChar && typ != SQLNText {
			return event{}, refuse(at, "a namespace declaration's value is an %s: it is an SQL-NVARCHAR, an SQL-NCHAR or an SQL-NTEXT", typ)
		}
	}
	v, err := s.value(typ, at)
	if err != nil {
		return event{}, err
	}
	s.attr.values++
	if s.attr.namespace {
		s.attr.text = v.V.(string)
	}
	return event{kind: evValue, value: v}, nil
}

// endAttribute is the end of the attribute being read: a namespace
// declaration now has its value, and maps its prefix.
func (s *scanner) endAttribute() error {
	a := &s.attr
	if !a.namespace {
		return nil
	}
	if a.name.Prefix == "xmlns" {
		return s.mapPrefix(a.at, "", a.text)
	}
	prefix := strings.TrimPrefix(a.name.Prefix, "xmlns:")
	if prefix == "" {
		return nil
	}
	if a.text == "" {
		return refuse(a.at, "a namespace declaration maps the prefix %s to the empty namespace", quotePrefix(prefix))
	}
	return s.mapPrefix(a.at, prefix, a.text)
}

// mapPrefix holds the open element to one namespace a prefix (2.1.6). at is
// the attribute that maps it.
func (s *scanner) mapPrefix(at int, prefix, uri string) error {
	if have, ok := s.prefixes[prefix]; ok && have != uri {
		return refuse(at, "the prefix %s is mapped to two namespaces within one element", quotePrefix(prefix))
	}
	s.prefixes[prefix] = uri
	return nil
}

// extension reads past an extension after EXTN-TOKEN (2.1.10): the decoder
// understands none.
func (s *scanner) extension() error {
	n, err := s.mb32("an extension")
	if err != nil {
		return err
	}
	_, err = s.in.take(n, "an extension")
	return err
}

// nameDef reads a name's definition after NAMEDEF-TOKEN (2.2.1).
func (s *scanner) nameDef() error {
	const what = "a name's definition"
	at := s.in.offset()
	n, err := s.mb32(what)
	if err != nil {
		return err
	}
	if 2*n > maxNameBytes {
		return refuse(at, "a name of %d UTF-16 code units: a name is at most 1 MiB, which is %d", n, maxNameBytes/2)
	}
	// n is 524,288 at most here. The name that would take the names past
	// their bound together is refused by its length, before its text.
	if s.nameBytes+2*int(n) > maxNamesBytes {
		return refuse(at, "a name of %d UTF-16 code units after %d bytes of names: the names defined between two flushes are at most 16 MiB together, which is %d bytes", n, s.nameBytes, maxNamesBytes)
	}
	name, err := s.text(n, what)
	if err != nil {
		return err
	}
	s.names = append(s.names, name)
	s.nameBytes += 2 * int(n)
	return nil
}

// qnameDef reads a qname's definition after QNAMEDEF-TOKEN (2.2.3).
func (s *scanner) qnameDef() error {
	var q QName
	var err error
	if q.URI, err = s.name("a qname's namespace URI"); err != nil {
		return err
	}
	if q.Prefix, err = s.name("a qname's prefix"); err != nil {
		return err
	}
	if q.Local, err = s.name("a qname's local name"); err != nil {
		return err
	}
	s.qnames = append(s.qnames, q)
	return nil
}

// name reads a name's number and returns the name (2.2.2). 0 is the empty
// name.
func (s *scanner) name(what string) (string, error) {
	at := s.in.offset()
	i, err := s.mb32(what)
	if err != nil {
		return "", err
	}
	if i > uint64(len(s.names)) {
		return "", refuse(at, "%s is name %d, and %d are defined", what, i, len(s.names))
	}
	if i == 0 {
		return "", nil
	}
	return s.names[i-1], nil
}

// qname reads a qname's number and returns the qname (2.2.4). 0 is none.
func (s *scanner) qname(what string) (QName, error) {
	at := s.in.offset()
	i, err := s.mb32(what)
	if err != nil {
		return QName{}, err
	}
	if i == 0 {
		return QName{}, refuse(at, "%s is qname 0, and a qname's number is 1 or more", what)
	}
	if i > uint64(len(s.qnames)) {
		return QName{}, refuse(at, "%s is qname %d, and %d are defined", what, i, len(s.qnames))
	}
	return s.qnames[i-1], nil
}

// mb32 reads a multi-byte integer of at most five bytes that fits a signed
// 32 bits (2.3.2).
func (s *scanner) mb32(what string) (uint64, error) {
	at := s.in.offset()
	var v uint64
	for shift := 0; shift < 35; shift += 7 {
		b, err := s.in.byte(what)
		if err != nil {
			return 0, err
		}
		v |= uint64(b&0x7F) << shift
		if b < 0x80 {
			if v > math.MaxInt32 {
				return 0, refuse(at, "a multi-byte integer of %s does not fit a signed 32 bits", what)
			}
			return v, nil
		}
	}
	return 0, refuse(at, "a multi-byte integer of %s is longer than 5 bytes", what)
}

// mb64 reads a multi-byte integer of at most ten bytes that fits a signed
// 64 bits (2.3.2).
func (s *scanner) mb64(what string) (uint64, error) {
	at := s.in.offset()
	var v uint64
	for shift := 0; shift < 70; shift += 7 {
		b, err := s.in.byte(what)
		if err != nil {
			return 0, err
		}
		if shift == 63 && b&0x7F != 0 {
			// The tenth byte holds bit 63 and up.
			if b >= 0x80 {
				break
			}
			return 0, refuse(at, "a multi-byte integer of %s does not fit a signed 64 bits", what)
		}
		v |= uint64(b&0x7F) << shift
		if b < 0x80 {
			return v, nil
		}
	}
	return 0, refuse(at, "a multi-byte integer of %s is longer than 10 bytes", what)
}

// textdata reads a textdata, or a textdata64 when long is true (2.3.8): a
// length in UTF-16 code units, and the units, which must be well-formed
// UTF-16.
func (s *scanner) textdata(long bool, what string) (string, error) {
	read := s.mb32
	if long {
		read = s.mb64
	}
	n, err := read(what)
	if err != nil {
		return "", err
	}
	return s.text(n, what)
}

// text reads n UTF-16 code units of what.
func (s *scanner) text(n uint64, what string) (string, error) {
	if n > math.MaxUint64/2 {
		return "", s.in.ended(what)
	}
	at := s.in.offset()
	p, err := s.in.take(2*n, what)
	if err != nil {
		return "", err
	}
	text, bad := utf16Text(p)
	if bad >= 0 {
		return "", refuse(at+bad, "%s is not well-formed UTF-16: a surrogate without its pair", what)
	}
	return text, nil
}

// utf16Text is the text of UTF-16LE code units, which are the document's
// own bytes. When they are not well-formed it returns where: the first byte
// of the surrogate that has no pair. Otherwise -1.
func utf16Text(p []byte) (string, int) {
	var b strings.Builder
	// A code unit is one to three bytes of UTF-8: what is made is in
	// proportion to the bytes that are there.
	b.Grow(len(p) / 2)
	for i := 0; i < len(p); i += 2 {
		c := rune(p[i]) | rune(p[i+1])<<8
		switch {
		case c < utf8.RuneSelf:
			b.WriteByte(byte(c))
			continue
		case c >= 0xD800 && c < 0xDC00:
			if i+3 >= len(p) {
				return "", i
			}
			d := rune(p[i+2]) | rune(p[i+3])<<8
			if d < 0xDC00 || d >= 0xE000 {
				return "", i
			}
			c = 0x10000 + (c-0xD800)<<10 + (d - 0xDC00)
			i += 2
		case c >= 0xDC00 && c < 0xE000:
			return "", i
		}
		b.WriteRune(c)
	}
	return b.String(), -1
}

// quotedPrefixRunes is how many characters of a prefix a refusal quotes.
const quotedPrefixRunes = 32

// quotePrefix is a prefix as a refusal names it: quoted as Go quotes a
// string, so no control character reaches the words. A prefix is a name and
// may be 1 MiB, so of a long one the start is quoted and its length said.
func quotePrefix(prefix string) string {
	runes := 0
	for i := range prefix {
		if runes == quotedPrefixRunes {
			return fmt.Sprintf("%q (the first %d of its %d characters)", prefix[:i], quotedPrefixRunes, utf8.RuneCountInString(prefix))
		}
		runes++
	}
	return strconv.Quote(prefix)
}
