// Package binxml decodes a binary XML document, as Microsoft's [MS-BINXML]
// ("SQL Server Binary XML Structure") lays one out, into a tree.
//
// It has two ways in: Decode, the bytes of a document in and the tree or an
// error out, and Reader, which reads a document as it arrives, one item at a
// time, and makes no tree (reader.go). Section numbers in this package are [MS-BINXML]'s, and so are
// the names in capitals (SQL-INT, ELEMENT-TOKEN) and the names of the
// grammar's rules (textdata, qname, content).
//
// # The tree
//
// The tree holds what the document says and not how it says it. An element
// has its name, its attributes and its content; an atomic value has its type,
// by the document's name for it, and its value, decoded. What only carries
// the rest leaves nothing in the tree: a token, a length, a name's or a
// qname's number in its table, the definitions of names and qnames
// (NAMEDEF-TOKEN, QNAMEDEF-TOKEN), FLUSH-DEFINED-NAME-TOKENS, and an
// extension (2.1.10), since the decoder understands none.
//
// Nothing is joined, dropped or converted on the way: two atomic values side
// by side are two values, a value of white space is a value, and a value
// keeps its type.
//
// # Where the document leaves a parser a choice
//
// Where the document says MUST, the document rules: Decode refuses a
// document that breaks the grammar or a rule of section 2, as its parser
// MUST. Where the document leaves a parser a choice that shows in the result,
// Decode takes these:
//
//   - The version (2.1.1) is 1 or 2. Version 0 is refused.
//   - The root level (2.1.5) is not held to the rules of text XML: the
//     document's content is whatever the grammar's content allows, so no
//     element, several elements, atomic values and CDATA sections are all
//     read there.
//   - An attribute (2.1.6) has any number of atomic values, and the tree
//     holds each, in order. An attribute with no value has none in the tree:
//     no empty string is made for it.
//   - A qname is held as it was defined. A namespace declaration (2.1.7) is
//     an attribute like another: its qname has an empty namespace URI and an
//     empty local name, and its prefix is "xmlns" or begins "xmlns:". No
//     declaration is added that the document does not hold.
//   - The value of a namespace declaration is SQL-NVARCHAR, SQL-NCHAR or
//     SQL-NTEXT. Any other type there is refused.
//   - Text (2.3.8) is checked: a textdata that is not well-formed UTF-16, so
//     one that holds a surrogate without its pair, is refused.
//   - XSD-BOOLEAN (2.3.10) is true for every byte but 0. SQL-BIT is the
//     byte, as a number, whatever it is.
//   - A date or a time is held as the numbers the document makes it of, and
//     never as a calendar date. So Decode does not ask whether the day of an
//     XSD-DATE or an XSD-DATETIME is a day of its month (2.3.11, 2.3.12): 31
//     February is read. It does not round an SQL-DATETIME (2.3.14). And it
//     holds the parts of a version 2 date (2.4) as they are stored: moving
//     the date on when the time is past 24:00:00 is left to the tree's
//     reader, as is ignoring a part.
//   - A type of version 2 (2.4) in a document of version 1 is refused.
//   - Binary data (2.3.15 to 2.3.18) is held as bytes, and code page text
//     (2.3.9) as its code page's number and its bytes, not decoded.
//
// # What is refused on purpose
//
// Two things the grammar allows have no place in the tree, and Decode
// refuses a document that holds either: a document type declaration (2.1.3)
// and a nested document (2.1.9).
//
// Section 2 lets a parser set limits. Decode bounds how deep elements nest,
// and the bound is not under 100. It also bounds how long a name is, how
// many names are defined, and their size together.
package binxml

import (
	"fmt"
	"math/big"
)

// Decode reads one binary XML document and returns its tree.
//
// document is the whole document of [MS-BINXML] section 2, from its
// signature to the end of its content, and nothing else.
//
// A document Decode does not read gives no tree and an error that names
// where: an *Error. A document that ends too soon, or that goes on after its
// content can, is such a document.
func Decode(document []byte) (*Document, error) {
	return decode(document)
}

// Error is a document that Decode refused.
type Error struct {
	// Offset is where: the number of bytes from the start of the document
	// to the token, the length or the value that was refused. For a
	// document that ends too soon it is the document's length.
	Offset int
	// Reason says what was met there, for a person to read.
	Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("binary XML, byte %d: %s", e.Offset, e.Reason)
}

// Document is a binary XML document (2.1.1).
type Document struct {
	// Version is the document's version, 1 or 2.
	Version int
	// XMLDecl is the XML declaration (2.1.2), or nil when the document has
	// none.
	XMLDecl *XMLDecl
	// Content is everything after the header, in the document's order: the
	// comments and processing instructions the grammar calls misc, and then
	// the document's content.
	Content []Node
}

// XMLDecl is an XML declaration (2.1.2).
type XMLDecl struct {
	// Version is the first textdata: the content of the version attribute.
	Version string
	// Encoding is the textdata after ENCODING-TOKEN, or nil when the
	// declaration has no ENCODING-TOKEN.
	Encoding *string
	// Standalone is the standalone byte.
	Standalone Standalone
}

// Standalone is the standalone byte of an XML declaration (2.1.2).
type Standalone uint8

const (
	StandaloneUnspecified Standalone = 0 // the attribute was not specified
	StandaloneYes         Standalone = 1
	StandaloneNo          Standalone = 2
)

// QName is a qname as its definition gave it (2.2.3): three names. A name
// whose number is 0 is the empty string.
type QName struct {
	URI    string // the namespace URI
	Prefix string
	Local  string // the local name
}

// Node is one item of content (2.1.5): a *Element, a Value, a CData, a
// Comment or a PI.
type Node interface{ node() }

// Element is an element (2.1.6).
type Element struct {
	Name QName
	// Attributes are the element's attributes in the document's order,
	// namespace declarations among them.
	Attributes []Attribute
	Content    []Node
}

// Attribute is an attribute (2.1.6).
type Attribute struct {
	Name QName
	// Values are the atomic values after the attribute's qname, in order:
	// none, one or several.
	Values []Value
}

// CData is a CDATA section (2.1.8): the text of its chunks, joined in
// order.
type CData struct{ Text string }

// Comment is a comment (2.1.4).
type Comment struct{ Text string }

// PI is a processing instruction (2.1.4).
type PI struct {
	Target string // the name
	Data   string // the textdata
}

func (*Element) node() {}
func (Value) node()    {}
func (CData) node()    {}
func (Comment) node()  {}
func (PI) node()       {}

// Value is an atomic value (2.3, 2.4): its type, and the value decoded.
//
// The Go type of V is set by Type:
//
//	SQL-TINYINT                               int8
//	SQL-SMALLINT                              int16
//	SQL-INT                                   int32
//	SQL-BIGINT                                int64
//	XSD-BYTE                                  uint8
//	XSD-UNSIGNEDSHORT                         uint16
//	XSD-UNSIGNEDINT                           uint32
//	XSD-UNSIGNEDLONG                          uint64
//	SQL-BIT                                   uint8, the byte
//	XSD-BOOLEAN                               bool
//	SQL-REAL                                  float32
//	SQL-FLOAT                                 float64
//	SQL-MONEY                                 int64, the stored integer: the money times 10,000
//	SQL-SMALLMONEY                            int32, the stored integer: the money times 10,000
//	SQL-DECIMAL, SQL-NUMERIC, XSD-DECIMAL     Decimal
//	SQL-NVARCHAR, SQL-NCHAR, SQL-NTEXT        string
//	SQL-CHAR, SQL-VARCHAR, SQL-TEXT           CodePageText
//	SQL-VARBINARY, SQL-BINARY, SQL-IMAGE,
//	SQL-UDT, XSD-BINHEX, XSD-BASE64           []byte
//	SQL-UUID                                  [16]byte, in the order stored
//	SQL-DATETIME                              DateTime
//	SQL-SMALLDATETIME                         SmallDateTime
//	XSD-DATE                                  XSDDate
//	XSD-DATETIME                              XSDDateTime
//	XSD-TIME                                  XSDTime
//	XSD-DATE2                                 uint32, the SqlDate
//	XSD-DATETIME2, XSD-TIME2                  DateTime2
//	XSD-DATETIMEOFFSET, XSD-DATEOFFSET,
//	XSD-TIMEOFFSET                            DateTimeOffset
//	XSD-QNAME                                 QName
type Value struct {
	Type Type
	V    any
}

// Decimal is the decimal number of 2.3.5.
type Decimal struct {
	Precision uint8
	Scale     uint8
	// Negative is true when the sign byte is 0.
	Negative bool
	// Value is the stored integer, which is never negative: the number
	// without its sign, times ten to the power of Scale.
	Value *big.Int
}

// CodePageText is the code page encoded text of 2.3.9.
type CodePageText struct {
	CodePage uint32
	// Bytes are the string's bytes after the code page number, as stored.
	Bytes []byte
}

// DateTime is the DateTime of 2.3.14.
type DateTime struct {
	DayTicks  int32  // DateTicks: days since 1900-1-1
	TimeTicks uint32 // TimeTicks
}

// SmallDateTime is the SmallDateTime of 2.3.14.
type SmallDateTime struct {
	DayTicks  uint16 // SmallDateTicks: days since 1900-1-1
	TimeTicks uint16 // SmallTimeTicks: minutes
}

// XSDDate is the XSD Date of 2.3.11, by the names of its formula.
type XSDDate struct {
	Year, Month, Day int
	// TimeZoneAdj is the formula's TimeZoneAdj, in minutes, with its sign.
	TimeZoneAdj int
}

// XSDDateTime is the XSD DateTime of 2.3.12, by the names of its formula.
type XSDDateTime struct {
	Year, Month, Day                     int
	Hour, Minutes, Seconds, Milliseconds int
}

// XSDTime is the XSD Time of 2.3.13, by the names of its formula.
type XSDTime struct {
	Hour, Minutes, Seconds, Milliseconds int
}

// DateTime2 is the SqlDateTime2 of 2.4.2, as stored.
type DateTime2 struct {
	Precision uint8  // the first byte of the SqlTime
	Time      uint64 // the integer of the SqlTime
	Date      uint32 // the SqlDate: days since 0001-1-1
}

// DateTimeOffset is the SqlDateTimeOffset of 2.4.3, as stored. In an
// XSD-DATEOFFSET the document has the SqlTime ignored, and Precision and
// Time are 0; in an XSD-TIMEOFFSET it has the SqlDate ignored, and Date is
// 0.
type DateTimeOffset struct {
	Precision uint8
	Time      uint64
	Date      uint32
	TimeZone  int16 // the SqlTimeZone, in minutes
}

// Type is the type of an atomic value: the byte the grammar gives its
// token.
type Type uint8

// The atomic types of versions 1 and 2, by the grammar's names.
const (
	SQLSmallInt       Type = 0x01
	SQLInt            Type = 0x02
	SQLReal           Type = 0x03
	SQLFloat          Type = 0x04
	SQLMoney          Type = 0x05
	SQLBit            Type = 0x06
	SQLTinyInt        Type = 0x07
	SQLBigInt         Type = 0x08
	SQLUUID           Type = 0x09
	SQLDecimal        Type = 0x0A
	SQLNumeric        Type = 0x0B
	SQLBinary         Type = 0x0C
	SQLChar           Type = 0x0D
	SQLNChar          Type = 0x0E
	SQLVarBinary      Type = 0x0F
	SQLVarChar        Type = 0x10
	SQLNVarChar       Type = 0x11
	SQLDateTime       Type = 0x12
	SQLSmallDateTime  Type = 0x13
	SQLSmallMoney     Type = 0x14
	SQLText           Type = 0x16
	SQLImage          Type = 0x17
	SQLNText          Type = 0x18
	SQLUDT            Type = 0x1B
	XSDTimeOffset     Type = 0x7A
	XSDDateTimeOffset Type = 0x7B
	XSDDateOffset     Type = 0x7C
	XSDTime2          Type = 0x7D
	XSDDateTime2      Type = 0x7E
	XSDDate2          Type = 0x7F
	XSDTimeType       Type = 0x81
	XSDDateTimeType   Type = 0x82
	XSDDateType       Type = 0x83
	XSDBinHex         Type = 0x84
	XSDBase64         Type = 0x85
	XSDBoolean        Type = 0x86
	XSDDecimal        Type = 0x87
	XSDByte           Type = 0x88
	XSDUnsignedShort  Type = 0x89
	XSDUnsignedInt    Type = 0x8A
	XSDUnsignedLong   Type = 0x8B
	XSDQName          Type = 0x8C
)

var typeNames = map[Type]string{
	SQLSmallInt: "SQL-SMALLINT", SQLInt: "SQL-INT", SQLReal: "SQL-REAL", SQLFloat: "SQL-FLOAT", SQLMoney: "SQL-MONEY",
	SQLBit: "SQL-BIT", SQLTinyInt: "SQL-TINYINT", SQLBigInt: "SQL-BIGINT", SQLUUID: "SQL-UUID", SQLDecimal: "SQL-DECIMAL",
	SQLNumeric: "SQL-NUMERIC", SQLBinary: "SQL-BINARY", SQLChar: "SQL-CHAR", SQLNChar: "SQL-NCHAR",
	SQLVarBinary: "SQL-VARBINARY", SQLVarChar: "SQL-VARCHAR", SQLNVarChar: "SQL-NVARCHAR", SQLDateTime: "SQL-DATETIME",
	SQLSmallDateTime: "SQL-SMALLDATETIME", SQLSmallMoney: "SQL-SMALLMONEY", SQLText: "SQL-TEXT", SQLImage: "SQL-IMAGE",
	SQLNText: "SQL-NTEXT", SQLUDT: "SQL-UDT", XSDTimeOffset: "XSD-TIMEOFFSET", XSDDateTimeOffset: "XSD-DATETIMEOFFSET",
	XSDDateOffset: "XSD-DATEOFFSET", XSDTime2: "XSD-TIME2", XSDDateTime2: "XSD-DATETIME2", XSDDate2: "XSD-DATE2",
	XSDTimeType: "XSD-TIME", XSDDateTimeType: "XSD-DATETIME", XSDDateType: "XSD-DATE", XSDBinHex: "XSD-BINHEX",
	XSDBase64: "XSD-BASE64", XSDBoolean: "XSD-BOOLEAN", XSDDecimal: "XSD-DECIMAL", XSDByte: "XSD-BYTE",
	XSDUnsignedShort: "XSD-UNSIGNEDSHORT", XSDUnsignedInt: "XSD-UNSIGNEDINT", XSDUnsignedLong: "XSD-UNSIGNEDLONG",
	XSDQName: "XSD-QNAME",
}

// String is the grammar's name for the type: SQL-INT, XSD-BOOLEAN. A byte
// that is no atomic type is shown in hexadecimal.
func (t Type) String() string {
	if name, ok := typeNames[t]; ok {
		return name
	}
	return fmt.Sprintf("0x%02X", uint8(t))
}

// Types returns every atomic type of versions 1 and 2, in the order of
// their bytes.
func Types() []Type {
	types := make([]Type, 0, len(typeNames))
	for b := range 256 {
		if _, ok := typeNames[Type(b)]; ok {
			types = append(types, Type(b))
		}
	}
	return types
}
