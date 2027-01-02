package bxml

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"unicode/utf16"
)

// Writer writes a binary XML document one token at a time.
//
// It has two layers. The lower one writes bytes and knows nothing of what
// they mean: Raw, MB, MBIn, Units, Text. With it any sequence of bytes can
// be made, the grammar's or not. The upper one has a method for each thing
// of the grammar; such a method writes the thing's bytes through the lower
// layer and adds what the thing stands for to the tree that Tree returns.
// A caller who mixes the layers says by hand, with Expect, what the tree
// is to hold.
//
// The Writer does not hold a caller to the grammar. It keeps the tables of
// names and qnames as 2.2 has a writer keep them, so a caller refers to a
// name by the number its definition returned.
type Writer struct {
	buf []byte

	// Width, when it is not 0, is the number of bytes in which the upper
	// layer writes every multi-byte integer (2.3.2): a number that needs
	// fewer is written with high bytes of zero bits.
	Width int

	names  []string
	qnames []QName

	doc   Document
	open  []*Element // the elements not yet ended
	attr  bool       // the last attribute of the innermost element still takes values
	cdata *string    // the text of the CDATA section not yet ended
}

// Bytes returns the document written so far.
func (w *Writer) Bytes() []byte { return append([]byte(nil), w.buf...) }

// Len returns the number of bytes written so far.
func (w *Writer) Len() int { return len(w.buf) }

// Tree returns the tree of what the upper layer wrote.
func (w *Writer) Tree() *Document { d := w.doc; return &d }

// The lower layer.

// Raw writes bytes as they are.
func (w *Writer) Raw(p ...byte) { w.buf = append(w.buf, p...) }

// MB writes n as a multi-byte integer (2.3.2) in as few bytes as hold it.
func (w *Writer) MB(n uint64) {
	for n >= 0x80 {
		w.buf = append(w.buf, byte(n)|0x80)
		n >>= 7
	}
	w.buf = append(w.buf, byte(n))
}

// MBIn writes n as a multi-byte integer of exactly width bytes: every byte
// but the last has its high bit set. Bits of n that width bytes do not hold
// are dropped.
func (w *Writer) MBIn(n uint64, width int) {
	for i := 0; i < width-1; i++ {
		w.buf = append(w.buf, byte(n)|0x80)
		n >>= 7
	}
	w.buf = append(w.buf, byte(n)&0x7F)
}

// Units writes UTF-16 code units, each little-endian, and no length.
func (w *Writer) Units(units ...uint16) {
	for _, u := range units {
		w.buf = append(w.buf, byte(u), byte(u>>8))
	}
}

// Text writes a textdata: the number of UTF-16 code units of s and then the
// units.
func (w *Writer) Text(s string) {
	u := utf16.Encode([]rune(s))
	w.mb(uint64(len(u)))
	w.Units(u...)
}

// TextUnits writes a textdata of the code units given, well-formed or not.
func (w *Writer) TextUnits(units ...uint16) {
	w.mb(uint64(len(units)))
	w.Units(units...)
}

func (w *Writer) mb(n uint64) {
	if w.Width > 0 {
		w.MBIn(n, w.Width)
	} else {
		w.MB(n)
	}
}

// The upper layer.

// Header writes the signature, the version and the encoding (2.1.1).
func (w *Writer) Header(version byte) {
	w.Raw(0xDF, 0xFF, version, 0xB0, 0x04)
	w.doc.Version = int(version)
}

// XMLDecl writes an XML declaration (2.1.2). With a nil encoding it writes
// no ENCODING-TOKEN.
func (w *Writer) XMLDecl(version string, encoding *string, standalone byte) {
	w.Raw(TokXMLDecl)
	w.Text(version)
	if encoding != nil {
		w.Raw(TokEncoding)
		w.Text(*encoding)
	}
	w.Raw(standalone)
	w.doc.XMLDecl = &XMLDecl{version, encoding, standalone}
}

// NameDef defines a name (2.2.1) and returns its number.
func (w *Writer) NameDef(s string) int {
	w.Raw(TokNameDef)
	w.Text(s)
	w.names = append(w.names, s)
	return len(w.names)
}

// QNameDef defines a qname of three names by their numbers (2.2.3) and
// returns its number.
func (w *Writer) QNameDef(uri, prefix, local int) int {
	w.Raw(TokQNameDef)
	w.mb(uint64(uri))
	w.mb(uint64(prefix))
	w.mb(uint64(local))
	w.qnames = append(w.qnames, QName{w.name(uri), w.name(prefix), w.name(local)})
	return len(w.qnames)
}

// Name returns the number of a name, defining it first if the table does
// not hold it. The empty name is 0 and is never defined.
func (w *Writer) Name(s string) int {
	if s == "" {
		return 0
	}
	for i, n := range w.names {
		if n == s {
			return i + 1
		}
	}
	return w.NameDef(s)
}

// QName returns the number of a qname, defining it and its names first if
// the tables do not hold them.
func (w *Writer) QName(uri, prefix, local string) int {
	for i, q := range w.qnames {
		if q == (QName{uri, prefix, local}) {
			return i + 1
		}
	}
	u, p, l := w.Name(uri), w.Name(prefix), w.Name(local)
	return w.QNameDef(u, p, l)
}

func (w *Writer) name(i int) string {
	if i >= 1 && i <= len(w.names) {
		return w.names[i-1]
	}
	return ""
}

func (w *Writer) qname(i int) QName {
	if i >= 1 && i <= len(w.qnames) {
		return w.qnames[i-1]
	}
	return QName{}
}

// Flush writes FLUSH-DEFINED-NAME-TOKENS and empties both tables (2.2).
func (w *Writer) Flush() {
	w.Raw(TokFlush)
	w.names, w.qnames = nil, nil
}

// Extension writes an extension (2.1.10). It leaves nothing in the tree.
func (w *Writer) Extension(data []byte) {
	w.Raw(TokExtn)
	w.mb(uint64(len(data)))
	w.Raw(data...)
}

// Expect adds a node to the tree where the document now stands, and writes
// nothing: for a caller who wrote the node's bytes through the lower layer.
// A Value goes to the attribute that still takes values, if there is one.
func (w *Writer) Expect(n Node) {
	if v, ok := n.(Value); ok && w.attr {
		e := w.open[len(w.open)-1]
		a := &e.Attributes[len(e.Attributes)-1]
		a.Values = append(a.Values, v)
		return
	}
	if len(w.open) > 0 {
		e := w.open[len(w.open)-1]
		e.Content = append(e.Content, n)
		return
	}
	w.doc.Content = append(w.doc.Content, n)
}

// Element writes ELEMENT-TOKEN and a qname's number (2.1.6).
func (w *Writer) Element(q int) {
	w.Raw(TokElement)
	w.mb(uint64(q))
	e := &Element{Name: w.qname(q)}
	w.attr = false
	w.Expect(e)
	w.open = append(w.open, e)
}

// Attribute writes ATTRIBUTE-TOKEN and a qname's number. The atomic values
// written after it are the attribute's, until EndAttributes.
func (w *Writer) Attribute(q int) {
	w.Raw(TokAttribute)
	w.mb(uint64(q))
	if len(w.open) > 0 {
		e := w.open[len(w.open)-1]
		e.Attributes = append(e.Attributes, Attribute{Name: w.qname(q)})
		w.attr = true
	}
}

// EndAttributes writes ENDATTRIBUTES-TOKEN.
func (w *Writer) EndAttributes() {
	w.Raw(TokEndAttributes)
	w.attr = false
}

// EndElement writes ENDELEMENT-TOKEN.
func (w *Writer) EndElement() {
	w.Raw(TokEndElement)
	w.attr = false
	if len(w.open) > 0 {
		w.open = w.open[:len(w.open)-1]
	}
}

// Comment writes a comment (2.1.4).
func (w *Writer) Comment(s string) {
	w.Raw(TokComment)
	w.Text(s)
	w.Expect(Comment{s})
}

// PI writes a processing instruction: the number of the name that is its
// target, and its data (2.1.4).
func (w *Writer) PI(name int, data string) {
	w.Raw(TokPI)
	w.mb(uint64(name))
	w.Text(data)
	w.Expect(PI{w.name(name), data})
}

// CData writes one chunk of a CDATA section: CDATA-TOKEN and its textdata
// (2.1.8). The section is in the tree once CDataEnd is written.
func (w *Writer) CData(s string) {
	w.Raw(TokCData)
	w.Text(s)
	if w.cdata == nil {
		w.cdata = new(string)
	}
	*w.cdata += s
}

// CDataEnd writes CDATAEND-TOKEN.
func (w *Writer) CDataEnd() {
	w.Raw(TokCDataEnd)
	if w.cdata != nil {
		w.Expect(CData{*w.cdata})
		w.cdata = nil
	}
}

// Atom writes an atomic value whose bytes after the token are given, and
// adds to the tree the value they are said to stand for.
func (w *Writer) Atom(t Type, payload []byte, v any) {
	w.Raw(byte(t))
	w.Raw(payload...)
	w.Expect(Value{t, v})
}

func le(n uint64, size int) []byte {
	p := make([]byte, 8)
	binary.LittleEndian.PutUint64(p, n)
	return p[:size]
}

// Int writes a value of a signed integral type, of SQL-MONEY or of
// SQL-SMALLMONEY: the integer, little-endian, in the type's size.
func (w *Writer) Int(t Type, n int64) {
	size := map[Type]int{SQLTinyInt: 1, SQLSmallInt: 2, SQLInt: 4, SQLBigInt: 8, SQLMoney: 8, SQLSmallMoney: 4}[t]
	if size == 0 {
		panic("bxml: Int of " + t.String())
	}
	w.Atom(t, le(uint64(n), size), n)
}

// Uint writes a value of an unsigned integral type, of SQL-BIT or of
// XSD-DATE2.
func (w *Writer) Uint(t Type, n uint64) {
	size := map[Type]int{XSDByte: 1, XSDUnsignedShort: 2, XSDUnsignedInt: 4, XSDUnsignedLong: 8, SQLBit: 1, XSDDate2: 3}[t]
	if size == 0 {
		panic("bxml: Uint of " + t.String())
	}
	w.Atom(t, le(n, size), n)
}

// Bool writes an XSD-BOOLEAN of the byte given.
func (w *Writer) Bool(b byte) { w.Atom(XSDBoolean, []byte{b}, b != 0) }

// Real writes an SQL-REAL from the 32 bits of its value (2.3.3).
func (w *Writer) Real(bits uint32) {
	w.Atom(SQLReal, le(uint64(bits), 4), math.Float32frombits(bits))
}

// Float writes an SQL-FLOAT from the 64 bits of its value (2.3.4).
func (w *Writer) Float(bits uint64) {
	w.Atom(SQLFloat, le(bits, 8), math.Float64frombits(bits))
}

// Decimal writes a decimal number (2.3.5) with its integer in size bytes:
// 4, 8, 12 or 16.
func (w *Writer) Decimal(t Type, d Decimal, size int) {
	w.Raw(byte(t))
	w.mb(uint64(3 + size))
	sign := byte(1)
	if d.Negative {
		sign = 0
	}
	w.Raw(d.Precision, d.Scale, sign)
	be := d.Value.Bytes()
	if len(be) > size {
		panic("bxml: a decimal's integer does not fit its size")
	}
	p := make([]byte, size)
	for i, c := range be {
		p[len(be)-1-i] = c
	}
	w.Raw(p...)
	w.Expect(Value{t, d})
}

// Dec makes a Decimal from the digits of its integer.
func Dec(precision, scale uint8, negative bool, digits string) Decimal {
	n, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		panic("bxml: not digits: " + digits)
	}
	return Decimal{precision, scale, negative, n}
}

// String writes a value of SQL-NVARCHAR, SQL-NCHAR or SQL-NTEXT (2.3.8).
func (w *Writer) String(t Type, s string) {
	w.Raw(byte(t))
	w.Text(s)
	w.Expect(Value{t, s})
}

// CodePage writes a value of SQL-CHAR, SQL-VARCHAR or SQL-TEXT (2.3.9): a
// length that counts the code page's 4 bytes, the code page and the bytes.
func (w *Writer) CodePage(t Type, codepage uint32, p []byte) {
	w.Raw(byte(t))
	w.mb(uint64(4 + len(p)))
	w.Raw(le(uint64(codepage), 4)...)
	w.Raw(p...)
	w.Expect(Value{t, CodePageText{codepage, append([]byte{}, p...)}})
}

// Binary writes a value of one of the six binary types (2.3.16 to 2.3.18):
// a length and the bytes.
func (w *Writer) Binary(t Type, p []byte) {
	w.Raw(byte(t))
	w.mb(uint64(len(p)))
	w.Raw(p...)
	w.Expect(Value{t, append([]byte{}, p...)})
}

// UUID writes an SQL-UUID of 16 bytes (2.3.15).
func (w *Writer) UUID(p [16]byte) { w.Atom(SQLUUID, p[:], append([]byte{}, p[:]...)) }

// DateTime writes an SQL-DATETIME (2.3.14).
func (w *Writer) DateTime(d DateTime) {
	w.Atom(SQLDateTime, append(le(uint64(uint32(d.DayTicks)), 4), le(uint64(d.TimeTicks), 4)...), d)
}

// SmallDateTime writes an SQL-SMALLDATETIME (2.3.14).
func (w *Writer) SmallDateTime(d SmallDateTime) {
	w.Atom(SQLSmallDateTime, append(le(uint64(d.DayTicks), 2), le(uint64(d.TimeTicks), 2)...), d)
}

// XSDDateValue is the integer the formula of 2.3.11 gives.
func XSDDateValue(d DateParts) int64 {
	dmy := int64(d.Day) - 1 + 31*(int64(d.Month)-1+12*(int64(d.Year)+9999))
	return 1 + 4*((60*14+int64(d.TimeZoneAdj))+(60*29*dmy))
}

// XSDDateTimeValue is the integer the formula of 2.3.12 gives.
func XSDDateTimeValue(d DateTimeParts) int64 {
	return 2 + 4*(int64(d.Milliseconds)+1000*(int64(d.Seconds)+60*(int64(d.Minutes)+60*(int64(d.Hour)+24*(int64(d.Day)-1+31*(int64(d.Month)-1+12*(int64(d.Year)+9999)))))))
}

// XSDTimeValue is the integer the formula of 2.3.13 gives.
func XSDTimeValue(d TimeParts) int64 {
	return 4 * (int64(d.Milliseconds) + 1000*(int64(d.Seconds)+60*(int64(d.Minutes)+60*int64(d.Hour))))
}

// Date writes an XSD-DATE by the formula of 2.3.11.
func (w *Writer) Date(d DateParts) { w.Atom(XSDDate, le(uint64(XSDDateValue(d)), 8), d) }

// DateTimeX writes an XSD-DATETIME by the formula of 2.3.12.
func (w *Writer) DateTimeX(d DateTimeParts) {
	w.Atom(XSDDateTime, le(uint64(XSDDateTimeValue(d)), 8), d)
}

// Time writes an XSD-TIME by the formula of 2.3.13.
func (w *Writer) Time(d TimeParts) { w.Atom(XSDTime, le(uint64(XSDTimeValue(d)), 8), d) }

// SQLTime returns the bytes of a SqlTime (2.4.2): the precision, and the
// integer in the 3, 4 or 5 bytes the precision gives it. A precision over 7
// is given 5 bytes.
func SQLTime(precision uint8, time uint64) []byte {
	size := 5
	switch {
	case precision <= 2:
		size = 3
	case precision <= 4:
		size = 4
	}
	return append([]byte{precision}, le(time, size)...)
}

// DateTime2 writes an XSD-DATETIME2 or an XSD-TIME2 (2.4.2).
func (w *Writer) DateTime2(t Type, d DateTime2) {
	if t != XSDDateTime2 && t != XSDTime2 {
		panic("bxml: DateTime2 of " + t.String())
	}
	w.Atom(t, append(SQLTime(d.Precision, d.Time), le(uint64(d.Date), 3)...), d)
}

// DateTimeOffset writes an XSD-DATETIMEOFFSET, an XSD-DATEOFFSET or an
// XSD-TIMEOFFSET (2.4.3), with every part as given, the ignored one too.
func (w *Writer) DateTimeOffset(t Type, d DateTimeOffset) {
	if t != XSDDateTimeOffset && t != XSDDateOffset && t != XSDTimeOffset {
		panic("bxml: DateTimeOffset of " + t.String())
	}
	p := append(SQLTime(d.Precision, d.Time), le(uint64(d.Date), 3)...)
	w.Atom(t, append(p, le(uint64(uint16(d.TimeZone)), 2)...), d)
}

// QNameValue writes an XSD-QNAME: the number of a qname (2.3.19).
func (w *Writer) QNameValue(q int) {
	w.Raw(byte(XSDQName))
	w.mb(uint64(q))
	w.Expect(Value{XSDQName, w.qname(q)})
}

// Sample writes one plain value of the type given, the same on every call:
// for a case that needs a value of each type and is not about the value.
// An XSD-QNAME is the qname numbered q.
func (w *Writer) Sample(t Type, q int) {
	switch t {
	case SQLTinyInt, SQLSmallInt, SQLInt, SQLBigInt, SQLMoney, SQLSmallMoney:
		w.Int(t, -2)
	case XSDByte, XSDUnsignedShort, XSDUnsignedInt, XSDUnsignedLong, SQLBit:
		w.Uint(t, 1)
	case XSDDate2:
		w.Uint(t, 730000)
	case XSDBoolean:
		w.Bool(1)
	case SQLReal:
		w.Real(math.Float32bits(1.5))
	case SQLFloat:
		w.Float(math.Float64bits(-2.5))
	case SQLDecimal, SQLNumeric, XSDDecimal:
		w.Decimal(t, Dec(6, 4, false, "200030"), 4)
	case SQLNVarChar, SQLNChar, SQLNText:
		w.String(t, "a b")
	case SQLChar, SQLVarChar, SQLText:
		w.CodePage(t, 1252, []byte{0xE9})
	case SQLVarBinary, SQLBinary, SQLImage, SQLUDT, XSDBinHex, XSDBase64:
		w.Binary(t, []byte{0x42, 0xAC, 0xEF})
	case SQLUUID:
		w.UUID([16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15})
	case SQLDateTime:
		w.DateTime(DateTime{45000, 1080000})
	case SQLSmallDateTime:
		w.SmallDateTime(SmallDateTime{45000, 60})
	case XSDDate:
		w.Date(DateParts{2003, 11, 9, 270})
	case XSDDateTime:
		w.DateTimeX(DateTimeParts{2003, 11, 9, 23, 59, 58, 999})
	case XSDTime:
		w.Time(TimeParts{23, 59, 58, 999})
	case XSDDateTime2:
		w.DateTime2(t, DateTime2{7, 863999999999, 730000})
	case XSDTime2:
		w.DateTime2(t, DateTime2{3, 86399999, 693595})
	case XSDDateTimeOffset, XSDDateOffset, XSDTimeOffset:
		w.DateTimeOffset(t, DateTimeOffset{3, 86399999, 730000, -300})
	case XSDQName:
		w.QNameValue(q)
	default:
		panic(fmt.Sprintf("bxml: no sample of %v", t))
	}
}

// SetVersion sets the version the tree has, and writes nothing: for a
// caller who wrote the header through the lower layer.
func (w *Writer) SetVersion(version int) { w.doc.Version = version }
