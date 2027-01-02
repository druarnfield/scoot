package bxml

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf16"
)

// Error is a document the reader refused: where, and why.
type Error struct {
	Offset int
	Reason string
}

func (e *Error) Error() string { return fmt.Sprintf("binary XML, byte %d: %s", e.Offset, e.Reason) }

// Decode reads one binary XML document and returns its tree, or refuses it.
//
// It holds a document to the grammar of section 2 and to every rule of
// that section a parser MUST hold it to, and where the section leaves a
// parser a choice it takes the choices the cases are made for: version 0,
// a document type declaration, a nested document, a type of version 2 in a
// document of version 1, text that is not well-formed UTF-16 and a
// namespace declaration whose value is not Unicode text are all refused;
// the root level takes whatever content takes; an attribute has any number
// of values; nothing is converted, joined or added.
func Decode(document []byte) (*Document, error) { return DecodeWrong(document, Wrong{}) }

// Wrong is a set of mistakes, each a way a reader's author might read the
// document differently. DecodeWrong with one of them set is a wrong reader:
// the cases are checked by making sure that each wrong reader fails one.
type Wrong struct {
	Version0          bool // version 0 is read as version 1
	AnyEncoding       bool // the encoding's two bytes are not looked at
	XMLDeclAnywhere   bool // an XML declaration is read after misc too
	AnyStandalone     bool // any standalone byte is read
	EmptyEncodingNull bool // an encoding of no characters is held as none
	MBTruncates       bool // a multi-byte integer's bits past 32 or 64 are dropped
	MBNoLimit         bool // a multi-byte integer may have any number of bytes
	MBMinimal         bool // a multi-byte integer in more bytes than it needs is refused
	MB64As32          bool // an mb64 is read as an mb32: 5 bytes at most
	MB32As64          bool // an mb32 is read as an mb64: 10 bytes at most
	LengthInBytes     bool // a textdata's length counts bytes
	NoUTF16Check      bool // a surrogate without its pair is read, as U+FFFD
	StripBOM          bool // U+FEFF at the start of a text is dropped
	Bool01            bool // XSD-BOOLEAN is 0 or 1 and nothing else
	BoolLowBit        bool // XSD-BOOLEAN is its low bit
	Bit01             bool // SQL-BIT is 0 or 1 and nothing else
	TinyUnsigned      bool // SQL-TINYINT is unsigned
	UnsignedSigned    bool // the unsigned types are read as signed
	BigEndian         bool // integers are big-endian
	MoneyHighFirst    bool // SQL-MONEY is two 4-byte halves, the high one first
	DecimalAnyLength  bool // a decimal's length is not held to 7, 11, 15, 19
	DecimalSignFlip   bool // a decimal's sign byte 1 is negative
	DecimalNoChecks   bool // precision, scale and sign are not checked
	DecimalFits       bool // a decimal's integer must fit its precision
	CodePageApart     bool // a code page text's length does not count the code page
	V2InV1            bool // types of version 2 are read in version 1
	NoV1InV2          bool // XSD-TIME, XSD-DATETIME and XSD-DATE are refused in version 2
	RootXML           bool // the root level is held to the rules of text XML
	OneValue          bool // an attribute with two values is refused
	EmptyValueString  bool // an attribute with no value is given an empty SQL-NVARCHAR
	MetaEndsAttrs     bool // metadata after an element's qname begins its content
	EndAttrsAlone     bool // ENDATTRIBUTES-TOKEN is read after no attribute
	EndAttrsOptional  bool // content may follow an attribute without ENDATTRIBUTES-TOKEN
	NoMetaInValues    bool // metadata after an attribute's qname is refused
	FlushKeeps        bool // FLUSH-DEFINED-NAME-TOKENS is passed over
	FlushNamesOnly    bool // FLUSH-DEFINED-NAME-TOKENS empties the names and keeps the qnames
	FlushQNamesOnly   bool // FLUSH-DEFINED-NAME-TOKENS empties the qnames and keeps the names
	QName0            bool // the qname 0 is read, as three empty names
	FromZero          bool // names and qnames are numbered from 0
	UndefinedEmpty    bool // a name not defined is the empty name
	QNameOrder        bool // a qname definition is prefix, namespace URI, local name
	PITargetQName     bool // a processing instruction's target is a qname's local name
	CDataApart        bool // each chunk of a CDATA section is a section
	CDataMeta         bool // metadata is read between the chunks of a CDATA section
	CDataJoinedCheck  bool // a CDATA section's text is checked once its chunks are joined
	Doctype           bool // a document type declaration is passed over
	Nested            bool // a nested document is passed over
	ExtensionRefused  bool // an extension is refused
	ExtensionText     bool // an extension's length counts UTF-16 characters
	ExtensionFirst    bool // an extension is read before the XML declaration
	JoinText          bool // SQL-NVARCHARs side by side are joined
	DropSpace         bool // a value of white space alone is dropped
	NoNamespaceRules  bool // the namespace rules of 2.1.6 are not held
	NoDeclRules       bool // the rules of 2.1.7 for a declaration's qname and value are not held
	DeclAnyType       bool // a namespace declaration's value may be of any type
	DeclURI           bool // a namespace declaration is given the URI http://www.w3.org/2000/xmlns/
	AddDecls          bool // a declaration is added for a prefix the element does not declare
	NoRangeChecks     bool // the XSD date and time types are not held to their ranges and low bits
	Calendar          bool // a day that its month does not have is refused
	ZoneSignFlip      bool // TimeZoneAdj is given the other sign
	ZoneBalanced      bool // TimeZoneAdj is taken from -870 to 869, the middle of the 29 hours
	Zone14            bool // a TimeZoneAdj past 14 hours is refused
	CDataExtension    bool // an extension is read between the chunks of a CDATA section
	Milliseconds      bool // an SQL-DATETIME's TimeTicks are turned into milliseconds
	NoTicksLimit      bool // SQL-DATETIME and SQL-SMALLDATETIME are not held to a day's ticks
	DaysUnsigned      bool // DateTicks is unsigned
	SQLTime5          bool // a SqlTime always has 5 bytes of value
	SQLTimeDay        bool // a SqlTime past 24:00:00 is refused
	SQLTimeMoves      bool // a SqlTime past 24:00:00 is brought under it and the date moved on
	Time2AnyDate      bool // the date of an XSD-TIME2 is not held to 1900-1-1
	NoV2Ranges        bool // SqlDate and SqlTimeZone are not held to their ranges
	IgnoredChecked    bool // the ignored part of an XSD-DATEOFFSET or XSD-TIMEOFFSET is checked
	UUIDMixed         bool // an SQL-UUID's first three fields are turned about
	SkipUnknown       bool // a byte that is no token is passed over
	StrayEnd          bool // ENDELEMENT-TOKEN at the root level is passed over
	Unclosed          bool // a document may end inside an element
	Depth99           bool // elements nest 99 deep at most
	PrecisionZero     bool // a decimal of precision 0 is refused
	EmptyLocal        bool // an element or attribute with an empty local name is refused
	EmptyTarget       bool // a processing instruction with an empty target is refused
	SameAttribute     bool // two attributes of one qname are refused
	EmptyNameDef      bool // a definition of the empty name is refused
	TrailingPadding   bool // zero bytes after the content are passed over
	LengthInChars     bool // a textdata's length counts characters, a pair of surrogates as one
	XMLChars          bool // a character XML does not allow is refused
	TimeBigEndian     bool // XSD-TIME is big-endian
	DateTimeAnyYear   bool // an XSD-DATETIME may be of any year from -9999 on
	PrefixInherited   bool // a prefix mapped by an ancestor may not be mapped anew
	EmptyPrefixMapped bool // the empty prefix is mapped like any other, by attributes too
	NoValueDecl       bool // a declaration of a prefix with no value is read
	QNameValueRules   bool // the namespace rules are held for the qname of an XSD-QNAME
	DeclNotMapping    bool // a declaration's value is not weighed against the element's qnames
	DeclByEmptyNames  bool // an attribute is a namespace declaration only when its namespace URI and local name are empty
	DeclByXmlnsStart  bool // any prefix that begins "xmlns" makes a namespace declaration
	TicksUnderDay     bool // an SQL-DATETIME of a whole day of ticks is refused
	IgnoredPrecision  bool // the precision of an ignored SqlTime is not held to 7: past it the time has 5 bytes
	Precision39       bool // a decimal of a precision over 38 is read
}

type reader struct {
	p       []byte
	pos     int
	w       Wrong
	version int
	names   []string
	qnames  []QName
	// inherited is what the elements read so far have mapped, for the
	// wrong reader that lets a prefix be mapped once.
	inherited map[string]string
}

type stop struct{ err *Error }

func (r *reader) fail(at int, format string, args ...any) {
	panic(stop{&Error{at, fmt.Sprintf(format, args...)}})
}

func (r *reader) more() bool { return r.pos < len(r.p) }

func (r *reader) need(n int, what string) {
	if n > len(r.p)-r.pos {
		r.fail(len(r.p), "the document ends inside %s", what)
	}
}

func (r *reader) byte(what string) byte {
	r.need(1, what)
	r.pos++
	return r.p[r.pos-1]
}

func (r *reader) take(n int, what string) []byte {
	r.need(n, what)
	r.pos += n
	return r.p[r.pos-n : r.pos]
}

func (r *reader) uint(size int, what string) uint64 {
	p := append([]byte(nil), r.take(size, what)...)
	if r.w.BigEndian {
		for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
			p[i], p[j] = p[j], p[i]
		}
	}
	var n uint64
	for i := size - 1; i >= 0; i-- {
		n = n<<8 | uint64(p[i])
	}
	return n
}

// mb reads a multi-byte integer (2.3.2): an mb32 of at most 5 bytes that
// fits a signed 32-bit integer, or an mb64 of at most 10 bytes that fits a
// signed 64-bit integer.
func (r *reader) mb(wide bool, what string) uint64 {
	if r.w.MB64As32 {
		wide = false
	}
	if r.w.MB32As64 {
		wide = true
	}
	start := r.pos
	most, bits := 5, 31
	if wide {
		most, bits = 10, 63
	}
	n := new(big.Int)
	for i := 0; ; i++ {
		if i == most && !r.w.MBNoLimit {
			r.fail(start, "the multi-byte integer of %s has more than %d bytes (2.3.2)", what, most)
		}
		b := r.byte(what)
		n.Or(n, new(big.Int).Lsh(big.NewInt(int64(b&0x7F)), uint(7*i)))
		if b < 0x80 {
			if r.w.MBMinimal && i > 0 && b == 0 {
				r.fail(start, "the multi-byte integer of %s is in more bytes than it needs", what)
			}
			break
		}
	}
	if r.w.MBTruncates {
		n.And(n, new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(bits+1)), big.NewInt(1)))
		return n.Uint64()
	}
	if n.BitLen() > bits {
		r.fail(start, "the multi-byte integer of %s does not fit a signed %d-bit integer (2.3.2)", what, bits+1)
	}
	return n.Uint64()
}

// text reads a textdata or a textdata64 (2.3.8): a length in UTF-16 code
// units and the units, which must be well-formed UTF-16.
func (r *reader) text(wide bool, what string) string {
	n := r.mb(wide, "the length of "+what)
	return r.units(n, what)
}

func (r *reader) units(n uint64, what string) string {
	start := r.pos
	if r.w.LengthInBytes {
		if n%2 != 0 {
			r.fail(start, "a length in bytes that is odd")
		}
		n /= 2
	}
	if r.w.LengthInChars {
		units := uint64(0)
		for c := uint64(0); c < n; c++ {
			at := r.pos + 2*int(units)
			if at+2 > len(r.p) {
				r.fail(len(r.p), "the document ends inside %s", what)
			}
			units++
			if u := binary.LittleEndian.Uint16(r.p[at:]); u >= 0xD800 && u < 0xDC00 {
				units++
			}
		}
		n = units
	}
	if n > uint64(len(r.p)-r.pos)/2 {
		r.fail(len(r.p), "the document ends inside %s", what)
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(r.p[r.pos+2*i:])
	}
	r.pos += 2 * int(n)
	if !r.w.NoUTF16Check {
		for i := 0; i < len(u); i++ {
			switch {
			case u[i] >= 0xD800 && u[i] < 0xDC00:
				if i+1 == len(u) || u[i+1] < 0xDC00 || u[i+1] > 0xDFFF {
					r.fail(start+2*i, "%s is not well-formed UTF-16: a high surrogate without a low one (2.3.8)", what)
				}
				i++
			case u[i] >= 0xDC00 && u[i] <= 0xDFFF:
				r.fail(start+2*i, "%s is not well-formed UTF-16: a low surrogate without a high one (2.3.8)", what)
			}
		}
	}
	if r.w.XMLChars {
		for i, c := range u {
			if c < 0x20 && c != 9 && c != 10 && c != 13 || c >= 0xFFFE {
				r.fail(start+2*i, "%s holds %04X, no character of XML", what, c)
			}
		}
	}
	if r.w.StripBOM && len(u) > 0 && u[0] == 0xFEFF {
		u = u[1:]
	}
	return string(utf16.Decode(u))
}

func (r *reader) blob(wide bool, what string) []byte {
	n := r.mb(wide, "the length of "+what)
	if n > uint64(len(r.p)-r.pos) {
		r.fail(len(r.p), "the document ends inside %s", what)
	}
	return append([]byte{}, r.take(int(n), what)...)
}

func (r *reader) nameRef(what string) (string, int) {
	at := r.pos
	n := r.mb(false, what)
	if r.w.FromZero {
		if n >= uint64(len(r.names)) {
			r.fail(at, "%s: no name is numbered %d", what, n)
		}
		return r.names[n], int(n) + 1
	}
	if n == 0 {
		return "", 0
	}
	if n > uint64(len(r.names)) {
		if r.w.UndefinedEmpty {
			return "", 0
		}
		r.fail(at, "%s: the name %d is not defined (2.2.2)", what, n)
	}
	return r.names[n-1], int(n)
}

func (r *reader) qnameRef(what string) QName {
	at := r.pos
	n := r.mb(false, what)
	if r.w.FromZero {
		n++
	} else if n == 0 {
		if r.w.QName0 {
			return QName{}
		}
		r.fail(at, "%s: the qname 0 is invalid (2.2.4)", what)
	}
	if n > uint64(len(r.qnames)) {
		r.fail(at, "%s: the qname %d is not defined (2.2.4)", what, n)
	}
	return r.qnames[n-1]
}

// metadata reads one item of metadata if tok begins one, and says whether
// it did. The token itself is already read.
func (r *reader) metadata(tok byte) bool {
	at := r.pos - 1
	switch tok {
	case TokNameDef:
		s := r.text(false, "a name")
		if s == "" && r.w.EmptyNameDef {
			r.fail(at, "the empty name is defined")
		}
		r.names = append(r.names, s)
	case TokQNameDef:
		var q [3]string

		for i, what := range []string{"a qname's namespace URI", "a qname's prefix", "a qname's local name"} {
			q[i], _ = r.nameRef(what)
		}
		if r.w.QNameOrder {
			q[0], q[1] = q[1], q[0]
		}
		r.qnames = append(r.qnames, QName{q[0], q[1], q[2]})
	case TokExtn:
		if r.w.ExtensionRefused {
			r.fail(at, "an extension")
		}
		n := r.mb(false, "an extension's length")
		if r.w.ExtensionText {
			n *= 2
		}
		if n > uint64(len(r.p)-r.pos) {
			r.fail(len(r.p), "the document ends inside an extension")
		}
		r.pos += int(n)
	case TokFlush:
		switch {
		case r.w.FlushKeeps:
		case r.w.FlushNamesOnly:
			r.names = nil
		case r.w.FlushQNamesOnly:
			r.qnames = nil
		default:
			r.names, r.qnames = nil, nil
		}
	default:
		return false
	}
	return true
}

func (r *reader) document() *Document {
	for i, want := range []byte{0xDF, 0xFF} {
		if b := r.byte("the signature"); b != want {
			r.fail(i, "the document does not start with the signature DF FF (2.1.1)")
		}
	}
	v := r.byte("the header")
	if v == 0 && r.w.Version0 {
		v = 1
	}
	if v != 1 && v != 2 {
		r.fail(2, "the version byte is %d, and 2.1.1 has it 1 or 2", v)
	}
	r.version = int(v)
	enc := r.take(2, "the header")
	if !r.w.AnyEncoding && (enc[0] != 0xB0 || enc[1] != 0x04) {
		r.fail(3, "the encoding is %02X %02X, and 2.1.1 has it B0 04", enc[0], enc[1])
	}
	d := &Document{Version: r.version}
	if r.w.ExtensionFirst {
		for r.more() && r.p[r.pos] == TokExtn {
			r.pos++
			r.metadata(TokExtn)
		}
	}
	if r.more() && r.p[r.pos] == TokXMLDecl {
		r.pos++
		d.XMLDecl = r.xmldecl()
	}
	d.Content = r.content(0, d)
	return d
}

func (r *reader) xmldecl() *XMLDecl {
	x := &XMLDecl{Version: r.text(false, "the XML declaration's version")}
	r.need(1, "the XML declaration")
	if r.p[r.pos] == TokEncoding {
		r.pos++
		e := r.text(false, "the XML declaration's encoding")
		if !(r.w.EmptyEncodingNull && e == "") {
			x.Encoding = &e
		}
	}
	s := r.byte("the XML declaration")
	if s > 2 && !r.w.AnyStandalone {
		r.fail(r.pos-1, "the standalone byte is %d, and 2.1.2 has it 0, 1 or 2", s)
	}
	x.Standalone = s
	return x
}

// content reads the grammar's content: up to the ENDELEMENT-TOKEN of the
// element it is in, or at the root level up to the document's end.
func (r *reader) content(depth int, d *Document) []Node {
	nodes := []Node{}
	elements := 0
	add := func(n Node) {
		if v, ok := n.(Value); ok {
			if s, ok := v.V.(string); ok {
				if r.w.DropSpace && strings.TrimLeft(s, " \t\r\n") == "" {
					return
				}
				if r.w.JoinText && len(nodes) > 0 {
					if last, ok := nodes[len(nodes)-1].(Value); ok && last.Type == v.Type {
						nodes[len(nodes)-1] = Value{v.Type, last.V.(string) + s}
						return
					}
				}
			}
		}
		nodes = append(nodes, n)
	}
	for {
		if !r.more() {
			if depth > 0 && !r.w.Unclosed {
				r.fail(len(r.p), "the document ends inside an element: %d not ended", depth)
			}
			return nodes
		}
		at := r.pos
		tok := r.byte("content")
		switch {
		case IsType(tok):
			if depth == 0 && r.w.RootXML {
				r.fail(at, "an atomic value at the root level")
			}
			add(r.value(Type(tok), at))
		case r.metadata(tok):
		case tok == TokElement:
			elements++
			if depth == 0 && r.w.RootXML && elements > 1 {
				r.fail(at, "a second element at the root level")
			}
			if depth >= 1000 || r.w.Depth99 && depth >= 99 {
				r.fail(at, "elements nest too deep")
			}
			add(r.element(depth))
		case tok == TokEndElement:
			if depth == 0 {
				if r.w.StrayEnd {
					continue
				}
				r.fail(at, "ENDELEMENT-TOKEN where no element is open (2.1.6)")
			}
			return nodes
		case tok == TokCData:
			if depth == 0 && r.w.RootXML {
				r.fail(at, "a CDATA section at the root level")
			}
			for _, c := range r.cdata(at) {
				add(c)
			}
		case tok == TokComment:
			add(Comment{r.text(false, "a comment")})
		case tok == TokPI:
			add(r.pi(at))
		case tok == TokDoctypeDecl && r.w.Doctype && depth == 0:
			r.text(false, "a document type declaration")
			for _, t := range []byte{TokSystem, TokPublic, TokSubset} {
				if r.more() && r.p[r.pos] == t {
					r.pos++
					r.text(false, "a document type declaration")
				}
			}
		case tok == TokDoctypeDecl:
			r.fail(at, "a document type declaration (2.1.3), which this reader refuses on purpose")
		case tok == TokNest && r.w.Nested:
			save := *r
			r.names, r.qnames = nil, nil
			r.pos = at + 1
			if !(len(r.p)-r.pos >= 5) {
				r.fail(len(r.p), "the document ends inside a nested document")
			}
			r.pos += 5
			r.content(0, nil)
			r.names, r.qnames = save.names, save.qnames
		case tok == TokEndNest && r.w.Nested && d == nil && depth == 0:
			return nodes
		case tok == TokNest:
			r.fail(at, "a nested document (2.1.9), which this reader refuses on purpose")
		case tok == TokXMLDecl && r.w.XMLDeclAnywhere && depth == 0 && d != nil && d.XMLDecl == nil:
			d.XMLDecl = r.xmldecl()
		case tok == 0 && r.w.TrailingPadding && depth == 0:
		case r.w.SkipUnknown && !IsToken(tok):
		default:
			r.fail(at, "the byte %02X does not begin an item of content (2)", tok)
		}
	}
}

func (r *reader) pi(at int) PI {
	if r.w.PITargetQName {
		q := r.qnameRef("a processing instruction's target")
		return PI{q.Local, r.text(false, "a processing instruction's data")}
	}
	target, _ := r.nameRef("a processing instruction's target")
	if target == "" && r.w.EmptyTarget {
		r.fail(at, "a processing instruction with an empty target")
	}
	return PI{target, r.text(false, "a processing instruction's data")}
}

func (r *reader) cdata(at int) []Node {
	var nodes []Node
	var u []string
	for {
		if r.w.CDataJoinedCheck {
			save := r.w.NoUTF16Check
			r.w.NoUTF16Check = true
			n := r.mb(false, "the length of a CDATA section")
			if n > uint64(len(r.p)-r.pos)/2 {
				r.fail(len(r.p), "the document ends inside a CDATA section")
			}
			u = append(u, string(r.take(2*int(n), "a CDATA section")))
			r.w.NoUTF16Check = save
		} else {
			u = append(u, r.text(false, "a CDATA section"))
		}
		for {
			tok := r.byte("a CDATA section")
			if tok == TokCData {
				break
			}
			if tok == TokCDataEnd {
				if r.w.CDataJoinedCheck {
					raw := strings.Join(u, "")
					sub := &reader{p: []byte(raw), w: r.w}
					func() {
						defer func() {
							if e := recover(); e != nil {
								r.fail(at, "a CDATA section that is not well-formed UTF-16")
							}
						}()
						nodes = append(nodes, CData{sub.units(uint64(len(raw)/2), "a CDATA section")})
					}()
					return nodes
				}
				if r.w.CDataApart {
					for _, s := range u {
						nodes = append(nodes, CData{s})
					}
					return nodes
				}
				return []Node{CData{strings.Join(u, "")}}
			}
			if (r.w.CDataMeta || r.w.CDataExtension && tok == TokExtn) && r.metadata(tok) {
				continue
			}
			r.fail(r.pos-1, "the byte %02X inside a CDATA section, where 2.1.8 has CDATA-TOKEN or CDATAEND-TOKEN", tok)
		}
	}
}

func (r *reader) isDecl(q QName) bool {
	if r.w.DeclByEmptyNames && (q.URI != "" || q.Local != "") {
		return false
	}
	return q.Prefix == "xmlns" || strings.HasPrefix(q.Prefix, "xmlns:") || r.w.DeclByXmlnsStart && strings.HasPrefix(q.Prefix, "xmlns")
}

// element reads an element from after its ELEMENT-TOKEN to its
// ENDELEMENT-TOKEN.
func (r *reader) element(depth int) *Element {
	start := r.pos - 1
	e := &Element{Attributes: []Attribute{}}
	e.Name = r.qnameRef("an element's name")
	// The attributes. Metadata after the qname may begin an attribute or
	// the content: it means the same in both, so it is read here, and what
	// follows it says which it was.
	inAttr := false
	for {
		r.need(1, "an element")
		at := r.pos
		tok := r.p[r.pos]
		if tok == TokAttribute {
			r.pos++
			e.Attributes = append(e.Attributes, Attribute{Name: r.qnameRef("an attribute's name"), Values: []Value{}})
			inAttr = true
			continue
		}
		if tok == TokNameDef || tok == TokQNameDef || tok == TokExtn || tok == TokFlush {
			if !inAttr && r.w.MetaEndsAttrs {
				break
			}
			if inAttr && r.w.NoMetaInValues {
				r.fail(at, "metadata among an attribute's values")
			}
			r.pos++
			r.metadata(tok)
			continue
		}
		if !inAttr {
			if tok == TokEndAttributes && r.w.EndAttrsAlone {
				r.pos++
			}
			break
		}
		if IsType(tok) {
			r.pos++
			a := &e.Attributes[len(e.Attributes)-1]
			a.Values = append(a.Values, r.value(Type(tok), at))
			continue
		}
		if tok == TokEndAttributes {
			r.pos++
			break
		}
		if r.w.EndAttrsOptional {
			break
		}
		r.fail(at, "the byte %02X among attributes, where 2.1.6 has an attribute, a value, metadata or ENDATTRIBUTES-TOKEN", tok)
	}
	r.rules(e, start)
	if r.w.EmptyValueString {
		for i := range e.Attributes {
			if len(e.Attributes[i].Values) == 0 {
				e.Attributes[i].Values = []Value{{SQLNVarChar, ""}}
			}
		}
	}
	if r.w.AddDecls && e.Name.Prefix != "" && !r.isDecl(e.Name) {
		found := false
		for _, a := range e.Attributes {
			found = found || a.Name.Prefix == "xmlns:"+e.Name.Prefix
		}
		if !found {
			e.Attributes = append(e.Attributes, Attribute{QName{"", "xmlns:" + e.Name.Prefix, ""}, []Value{{SQLNVarChar, e.Name.URI}}})
		}
	}
	if r.w.DeclURI {
		for i := range e.Attributes {
			if r.isDecl(e.Attributes[i].Name) {
				e.Attributes[i].Name.URI = "http://www.w3.org/2000/xmlns/"
			}
		}
	}
	e.Content = r.content(depth+1, nil)
	return e
}

// rules holds an element's name and attributes to the rules of 2.1.6 and
// 2.1.7 that a parser MUST hold them to.
func (r *reader) rules(e *Element, at int) {
	if r.w.EmptyLocal && e.Name.Local == "" {
		r.fail(at, "an element with an empty local name")
	}
	if r.w.OneValue {
		for _, a := range e.Attributes {
			if len(a.Values) > 1 {
				r.fail(at, "an attribute with more than one value")
			}
		}
	}
	if r.w.SameAttribute {
		seen := map[QName]bool{}
		for _, a := range e.Attributes {
			if seen[a.Name] {
				r.fail(at, "two attributes of one qname")
			}
			seen[a.Name] = true
		}
	}
	mapped := map[string]string{}
	bind := func(prefix, uri string) {
		if r.w.NoNamespaceRules {
			return
		}
		if old, ok := mapped[prefix]; ok && old != uri {
			r.fail(at, "the prefix %q is mapped to two namespaces within one element, %q and %q (2.1.6)", prefix, old, uri)
		}
		mapped[prefix] = uri
	}
	use := func(q QName, attribute bool) {
		if r.w.NoNamespaceRules {
			return
		}
		if q.Prefix != "" && q.URI == "" {
			r.fail(at, "the prefix %q is mapped to an empty namespace (2.1.6)", q.Prefix)
		}
		if attribute && q.Prefix == "" && q.URI != "" {
			r.fail(at, "an empty prefix is mapped to the namespace %q on an attribute (2.1.6)", q.URI)
		}
		if q.Prefix != "" || r.w.EmptyPrefixMapped {
			bind(q.Prefix, q.URI)
		}
	}
	if r.w.PrefixInherited {
		for p, u := range r.inherited {
			mapped[p] = u
		}
		defer func() { r.inherited = mapped }()
	}
	if !r.isDecl(e.Name) {
		use(e.Name, false)
	}
	for _, a := range e.Attributes {
		if r.w.EmptyLocal && a.Name.Local == "" && !r.isDecl(a.Name) {
			r.fail(at, "an attribute with an empty local name")
		}
		if !r.isDecl(a.Name) {
			use(a.Name, true)
			continue
		}
		if r.w.NoDeclRules {
			continue
		}
		if a.Name.URI != "" || a.Name.Local != "" {
			r.fail(at, "the namespace declaration %q has a namespace URI or a local name, and 2.1.7 has both 0", a.Name.Prefix)
		}
		if len(a.Values) > 1 {
			r.fail(at, "the namespace declaration %q has %d atomic values, and 2.1.7 has zero or one", a.Name.Prefix, len(a.Values))
		}
		value := ""
		for _, v := range a.Values {
			s, ok := v.V.(string)
			if !ok {
				if !r.w.DeclAnyType {
					r.fail(at, "the value of the namespace declaration %q is %v: not SQL-NVARCHAR, SQL-NCHAR or SQL-NTEXT (2.1.7)", a.Name.Prefix, v.Type)
				}
				s = "?"
			}
			value = s
		}
		if a.Name.Prefix != "xmlns" {
			if value == "" {
				if len(a.Values) == 0 && r.w.NoValueDecl {
					continue
				}
				if !r.w.NoNamespaceRules {
					r.fail(at, "the namespace declaration %q maps a non-empty prefix to an empty namespace URI (2.1.7)", a.Name.Prefix)
				}
				continue
			}
			if _, isText := a.Values[0].V.(string); isText && !r.w.DeclNotMapping {
				bind(strings.TrimPrefix(a.Name.Prefix, "xmlns:"), value)
			}
		}
	}
}

func (r *reader) value(t Type, at int) Value {
	what := "a value of " + t.String()
	if t.Version2() && r.version == 1 && !r.w.V2InV1 {
		r.fail(at, "%v, a type of version 2, in a document of version 1 (2.4)", t)
	}
	if r.w.NoV1InV2 && r.version == 2 && (t == XSDTime || t == XSDDateTime || t == XSDDate) {
		r.fail(at, "%v in a document of version 2", t)
	}
	signed := func(size int) int64 {
		n := r.uint(size, what)
		shift := uint(64 - 8*size)
		return int64(n<<shift) >> shift
	}
	var v any
	switch t {
	case SQLTinyInt:
		if r.w.TinyUnsigned {
			v = int64(r.uint(1, what))
		} else {
			v = signed(1)
		}
	case SQLSmallInt:
		v = signed(2)
	case SQLInt, SQLSmallMoney:
		v = signed(4)
	case SQLBigInt:
		v = signed(8)
	case SQLMoney:
		if r.w.MoneyHighFirst {
			hi, lo := r.uint(4, what), r.uint(4, what)
			v = int64(hi<<32 | lo)
		} else {
			v = signed(8)
		}
	case XSDByte, XSDUnsignedShort, XSDUnsignedInt, XSDUnsignedLong:
		size := map[Type]int{XSDByte: 1, XSDUnsignedShort: 2, XSDUnsignedInt: 4, XSDUnsignedLong: 8}[t]
		if r.w.UnsignedSigned {
			v = uint64(signed(size))
		} else {
			v = r.uint(size, what)
		}
	case SQLBit:
		b := r.byte(what)
		if b > 1 && r.w.Bit01 {
			r.fail(at+1, "an SQL-BIT of %d", b)
		}
		v = uint64(b)
	case XSDBoolean:
		b := r.byte(what)
		if b > 1 && r.w.Bool01 {
			r.fail(at+1, "an XSD-BOOLEAN of %d", b)
		}
		v = b != 0
		if r.w.BoolLowBit {
			v = b&1 != 0
		}
	case SQLReal:
		v = math.Float32frombits(uint32(r.uint(4, what)))
	case SQLFloat:
		v = math.Float64frombits(r.uint(8, what))
	case SQLDecimal, SQLNumeric, XSDDecimal:
		v = r.decimal(at, what)
	case SQLNVarChar, SQLNText:
		v = r.text(true, what)
	case SQLNChar:
		v = r.text(false, what)
	case SQLChar, SQLVarChar, SQLText:
		n := r.mb(t != SQLChar, "the length of "+what)
		if r.w.CodePageApart {
			n += 4
		}
		if n < 4 {
			r.fail(at+1, "the length of %s is %d, and 2.3.9 has it count the 4 bytes of the code page", what, n)
		}
		if n > uint64(len(r.p)-r.pos) {
			r.fail(len(r.p), "the document ends inside %s", what)
		}
		cp := uint32(r.uint(4, what))
		v = CodePageText{cp, append([]byte{}, r.take(int(n)-4, what)...)}
	case SQLVarBinary, SQLImage:
		v = r.blob(true, what)
	case SQLBinary, SQLUDT, XSDBinHex, XSDBase64:
		v = r.blob(false, what)
	case SQLUUID:
		p := append([]byte{}, r.take(16, what)...)
		if r.w.UUIDMixed {
			p[0], p[1], p[2], p[3] = p[3], p[2], p[1], p[0]
			p[4], p[5] = p[5], p[4]
			p[6], p[7] = p[7], p[6]
		}
		v = p
	case SQLDateTime:
		d := DateTime{int32(r.uint(4, what)), uint32(r.uint(4, what))}
		if r.w.DaysUnsigned && d.DayTicks < 0 {
			r.fail(at+1, "days that do not fit")
		}
		// 23:59:59.999 is 25,920,000 ticks by the formula of 2.3.14, and
		// no time of the ranges the section sets gives more.
		if d.TimeTicks > 25920000 && !r.w.NoTicksLimit || d.TimeTicks == 25920000 && r.w.TicksUnderDay {
			r.fail(at+5, "TimeTicks is %d, and no time of 2.3.14's ranges is past 25920000", d.TimeTicks)
		}
		if r.w.Milliseconds {
			d.TimeTicks = uint32((uint64(d.TimeTicks)*10 + 1) / 3)
		}
		v = d
	case SQLSmallDateTime:
		d := SmallDateTime{uint16(r.uint(2, what)), uint16(r.uint(2, what))}
		if d.TimeTicks > 23*60+59 && !r.w.NoTicksLimit {
			r.fail(at+3, "SmallTimeTicks is %d, and no time of 2.3.14's ranges is past 1439", d.TimeTicks)
		}
		v = d
	case XSDDate:
		n := int64(r.uint(8, what))
		if r.w.NoRangeChecks {
			n = n&^3 | 1
		}
		if n&3 != 1 {
			r.fail(at+1, "the lower two bits of an XSD-DATE are %d, and 2.3.11 has them 1", n&3)
		}
		q := (n - 1) >> 2
		if q < 0 && !r.w.NoRangeChecks {
			r.fail(at+1, "an XSD-DATE before the year -9999 (2.3.11)")
		}
		dmy, tz := floorDiv(q, 1740), floorMod(q, 1740)-840
		if r.w.ZoneBalanced {
			dmy, tz = floorDiv(q+30, 1740), floorMod(q+30, 1740)-870
		}
		if r.w.Zone14 && tz > 840 {
			r.fail(at+1, "a TimeZoneAdj of %d, past 14 hours", tz)
		}
		if r.w.ZoneSignFlip {
			tz = -tz
		}
		d := DateParts{int(floorDiv(dmy, 372)) - 9999, int(floorMod(dmy, 372)/31) + 1, int(floorMod(dmy, 31)) + 1, int(tz)}
		if d.Year > 9999 && !r.w.NoRangeChecks {
			r.fail(at+1, "the year of an XSD-DATE is %d, and 2.3.11 has it at most 9999", d.Year)
		}
		r.calendar(at, d.Year, d.Month, d.Day)
		v = d
	case XSDDateTime:
		n := int64(r.uint(8, what))
		if r.w.NoRangeChecks {
			n = n&^3 | 2
		}
		if n&3 != 2 {
			r.fail(at+1, "the lower two bits of an XSD-DATETIME are %d, and 2.3.12 has them 2", n&3)
		}
		q := (n - 2) >> 2
		if q < 0 && !r.w.NoRangeChecks {
			r.fail(at+1, "an XSD-DATETIME before the year -9999 (2.3.12)")
		}
		ms, q := floorMod(q, 1000), floorDiv(q, 1000)
		s, q := floorMod(q, 60), floorDiv(q, 60)
		mi, q := floorMod(q, 60), floorDiv(q, 60)
		h, dmy := floorMod(q, 24), floorDiv(q, 24)
		d := DateTimeParts{int(floorDiv(dmy, 372)) - 9999, int(floorMod(dmy, 372)/31) + 1, int(floorMod(dmy, 31)) + 1, int(h), int(mi), int(s), int(ms)}
		if d.Year > 9999 && !r.w.NoRangeChecks && !r.w.DateTimeAnyYear {
			r.fail(at+1, "the year of an XSD-DATETIME is %d, and 2.3.12 supports years to 9999", d.Year)
		}
		r.calendar(at, d.Year, d.Month, d.Day)
		v = d
	case XSDTime:
		save := r.w.BigEndian
		r.w.BigEndian = save || r.w.TimeBigEndian
		n := int64(r.uint(8, what))
		r.w.BigEndian = save
		if r.w.NoRangeChecks {
			n = n &^ 3
		}
		if n&3 != 0 {
			r.fail(at+1, "the lower two bits of an XSD-TIME are %d, and 2.3.13 has them 0", n&3)
		}
		q := n >> 2
		if (q < 0 || q >= 24*60*60*1000) && !r.w.NoRangeChecks {
			r.fail(at+1, "an XSD-TIME outside a day: 2.3.13 has Hour from 0 to 23")
		}
		v = TimeParts{int(q / 3600000), int(q / 60000 % 60), int(q / 1000 % 60), int(q % 1000)}
	case XSDDate2:
		v = uint64(r.sqldate(what, false))
	case XSDDateTime2, XSDTime2:
		p, tm := r.sqltime(what, false)
		date := r.sqldate(what, false)
		if t == XSDTime2 && date != 693595 && !r.w.Time2AnyDate {
			r.fail(r.pos-3, "the date of an XSD-TIME2 is %d, and 2.4.2 has it 1900-1-1, which is 693595", date)
		}
		day := uint64(86400)
		for i := uint8(0); i < p; i++ {
			day *= 10
		}
		if r.w.SQLTimeDay && tm >= day {
			r.fail(at+1, "a SqlTime past 24:00:00")
		}
		if r.w.SQLTimeMoves {
			date += uint32(tm / day)
			tm %= day
		}
		v = DateTime2{p, tm, date}
	case XSDDateTimeOffset, XSDDateOffset, XSDTimeOffset:
		p, tm := r.sqltime(what, t == XSDDateOffset && r.w.IgnoredPrecision)
		date := r.sqldate(what, t == XSDTimeOffset && !r.w.IgnoredChecked)
		zat := r.pos
		zone := int16(r.uint(2, what))
		if (zone < -840 || zone > 840) && !r.w.NoV2Ranges {
			r.fail(zat, "a SqlTimeZone of %d minutes, and 2.4.3 has it within 14 hours", zone)
		}
		d := DateTimeOffset{p, tm, date, zone}
		if t == XSDDateOffset {
			d.Precision, d.Time = 0, 0
		}
		if t == XSDTimeOffset {
			d.Date = 0
		}
		v = d
	case XSDQName:
		q := r.qnameRef("an XSD-QNAME")
		if r.w.QNameValueRules && q.Prefix != "" && q.URI == "" {
			r.fail(at, "the prefix %q of an XSD-QNAME is mapped to an empty namespace", q.Prefix)
		}
		v = q
	default:
		r.fail(at, "no type %v", t)
	}
	return Value{t, v}
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func floorMod(a, b int64) int64 { return a - b*floorDiv(a, b) }

func (r *reader) calendar(at, year, month, day int) {
	if !r.w.Calendar {
		return
	}
	days := []int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}[month-1]
	if month == 2 && year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		days = 29
	}
	if day > days {
		r.fail(at+1, "day %d of month %d", day, month)
	}
}

// sqltime reads a SqlTime (2.4.2): a precision from 0 to 7 and an integer
// of 3, 4 or 5 bytes.
func (r *reader) sqltime(what string, any bool) (uint8, uint64) {
	at := r.pos
	p := r.byte(what)
	if p > 7 && !any {
		r.fail(at, "a SqlTime's precision is %d, and 2.4.2 has it from 0 to 7", p)
	}
	size := 5
	switch {
	case r.w.SQLTime5:
	case p <= 2:
		size = 3
	case p <= 4:
		size = 4
	}
	return p, r.uint(size, what)
}

// sqldate reads a SqlDate (2.4.1): days since 0001-1-1, to 9999-12-31,
// which is day 3,652,058.
func (r *reader) sqldate(what string, ignored bool) uint32 {
	at := r.pos
	n := uint32(r.uint(3, what))
	if n > 3652058 && !ignored && !r.w.NoV2Ranges {
		r.fail(at, "a SqlDate of %d days, and 2.4.1 has it end at 9999-12-31, which is 3652058", n)
	}
	return n
}

func (r *reader) decimal(at int, what string) Decimal {
	n := r.mb(false, "the length of "+what)
	ok := n == 7 || n == 11 || n == 15 || n == 19
	if r.w.DecimalAnyLength {
		ok = n >= 3
	}
	if !ok {
		r.fail(at+1, "the length of %s is %d, and 2.3.5 has it 7, 11, 15 or 19", what, n)
	}
	if n > uint64(len(r.p)-r.pos) {
		r.fail(len(r.p), "the document ends inside %s", what)
	}
	p := r.take(int(n), what)
	d := Decimal{Precision: p[0], Scale: p[1], Negative: p[2] == 0}
	if r.w.DecimalSignFlip {
		d.Negative = !d.Negative
	}
	if !r.w.DecimalNoChecks {
		switch {
		case d.Precision > 38 && !r.w.Precision39:
			r.fail(r.pos-int(n), "a decimal's precision is %d, and 2.3.5 has it at most 38", d.Precision)
		case d.Scale > d.Precision:
			r.fail(r.pos-int(n)+1, "a decimal's scale is %d and its precision %d (2.3.5)", d.Scale, d.Precision)
		case p[2] > 1:
			r.fail(r.pos-int(n)+2, "a decimal's sign byte is %d, and 2.3.5 has it 0 or 1", p[2])
		}
	}
	if r.w.PrecisionZero && d.Precision == 0 {
		r.fail(at, "a decimal of precision 0")
	}
	be := make([]byte, 0, len(p)-3)
	for i := len(p) - 1; i >= 3; i-- {
		be = append(be, p[i])
	}
	if r.w.BigEndian {
		be = append([]byte{}, p[3:]...)
	}
	d.Value = new(big.Int).SetBytes(be)
	if r.w.DecimalFits && len(d.Value.String()) > int(d.Precision) && d.Value.Sign() != 0 {
		r.fail(at, "a decimal of more digits than its precision")
	}
	return d
}

// DecodeWrong reads a document as Decode does, but for the mistakes set.
func DecodeWrong(document []byte, w Wrong) (d *Document, err error) {
	r := &reader{p: document, w: w}
	defer func() {
		if e := recover(); e != nil {
			s, ok := e.(stop)
			if !ok {
				panic(e)
			}
			d, err = nil, s.err
		}
	}()
	return r.document(), nil
}
