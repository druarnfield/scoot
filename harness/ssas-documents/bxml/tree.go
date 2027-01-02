// Package bxml writes and reads binary XML as [MS-BINXML] ("SQL Server
// Binary XML Structure") lays it out. Section numbers are that document's.
//
// Writer writes a document one token at a time and keeps, beside the bytes,
// the tree that the tokens stand for. It can also write what the grammar
// does not allow. Decode is a reader made from the document alone: it turns
// bytes into a tree or refuses them. The two share the tree's types and
// nothing else, so that each is a check of the other.
package bxml

import (
	"math/big"
)

// Document is the tree of a binary XML document (2.1.1).
type Document struct {
	Version int      // 1 or 2
	XMLDecl *XMLDecl // nil when the document has no XML declaration
	Content []Node   // everything after the header, in the document's order
}

// XMLDecl is an XML declaration (2.1.2).
type XMLDecl struct {
	Version    string
	Encoding   *string // nil when there is no ENCODING-TOKEN
	Standalone byte    // 0 not specified, 1 yes, 2 no
}

// QName is a qname as its definition gave it (2.2.3).
type QName struct {
	URI, Prefix, Local string
}

// Node is one item of content: *Element, Value, CData, Comment or PI.
type Node interface{ node() }

// Element is an element (2.1.6).
type Element struct {
	Name       QName
	Attributes []Attribute
	Content    []Node
}

// Attribute is an attribute (2.1.6) and the atomic values after its qname.
type Attribute struct {
	Name   QName
	Values []Value
}

// CData is a CDATA section (2.1.8), its chunks joined.
type CData struct{ Text string }

// Comment is a comment (2.1.4).
type Comment struct{ Text string }

// PI is a processing instruction (2.1.4).
type PI struct{ Target, Data string }

func (*Element) node() {}
func (Value) node()    {}
func (CData) node()    {}
func (Comment) node()  {}
func (PI) node()       {}

// Value is an atomic value (2.3, 2.4). The Go type of V is set by Type:
//
//	SQL-TINYINT, SQL-SMALLINT, SQL-INT, SQL-BIGINT,
//	SQL-MONEY, SQL-SMALLMONEY                        int64
//	XSD-BYTE, XSD-UNSIGNEDSHORT, XSD-UNSIGNEDINT,
//	XSD-UNSIGNEDLONG, SQL-BIT, XSD-DATE2             uint64
//	XSD-BOOLEAN                                      bool
//	SQL-REAL                                         float32
//	SQL-FLOAT                                        float64
//	SQL-DECIMAL, SQL-NUMERIC, XSD-DECIMAL            Decimal
//	SQL-NVARCHAR, SQL-NCHAR, SQL-NTEXT               string
//	SQL-CHAR, SQL-VARCHAR, SQL-TEXT                  CodePageText
//	the six binary types and SQL-UUID                []byte
//	SQL-DATETIME                                     DateTime
//	SQL-SMALLDATETIME                                SmallDateTime
//	XSD-DATE                                         DateParts
//	XSD-DATETIME                                     DateTimeParts
//	XSD-TIME                                         TimeParts
//	XSD-DATETIME2, XSD-TIME2                         DateTime2
//	XSD-DATETIMEOFFSET, XSD-DATEOFFSET,
//	XSD-TIMEOFFSET                                   DateTimeOffset
//	XSD-QNAME                                        QName
type Value struct {
	Type Type
	V    any
}

// Decimal is the decimal number of 2.3.5.
type Decimal struct {
	Precision, Scale uint8
	Negative         bool     // the sign byte is 0
	Value            *big.Int // the stored integer
}

// CodePageText is the code page encoded text of 2.3.9, not decoded.
type CodePageText struct {
	CodePage uint32
	Bytes    []byte
}

// DateTime is the DateTime of 2.3.14.
type DateTime struct {
	DayTicks  int32
	TimeTicks uint32
}

// SmallDateTime is the SmallDateTime of 2.3.14.
type SmallDateTime struct {
	DayTicks, TimeTicks uint16
}

// DateParts is the XSD Date of 2.3.11 by the names of its formula.
type DateParts struct {
	Year, Month, Day, TimeZoneAdj int
}

// DateTimeParts is the XSD DateTime of 2.3.12 by the names of its formula.
type DateTimeParts struct {
	Year, Month, Day, Hour, Minutes, Seconds, Milliseconds int
}

// TimeParts is the XSD Time of 2.3.13 by the names of its formula.
type TimeParts struct {
	Hour, Minutes, Seconds, Milliseconds int
}

// DateTime2 is the SqlDateTime2 of 2.4.2 as stored.
type DateTime2 struct {
	Precision uint8
	Time      uint64
	Date      uint32
}

// DateTimeOffset is the SqlDateTimeOffset of 2.4.3 as stored. The tree of
// an XSD-DATEOFFSET has no Precision and Time, and that of an
// XSD-TIMEOFFSET no Date: JSON leaves them out, whatever these fields hold.
type DateTimeOffset struct {
	Precision uint8
	Time      uint64
	Date      uint32
	TimeZone  int16
}

// Type is the type of an atomic value: the byte of its token.
type Type uint8

// The atomic types of the grammar.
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
	XSDTime           Type = 0x81
	XSDDateTime       Type = 0x82
	XSDDate           Type = 0x83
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

// The tokens of the grammar that are not atomic types.
const (
	TokFlush         = 0xE9
	TokExtn          = 0xEA
	TokEndNest       = 0xEB
	TokNest          = 0xEC
	TokQNameDef      = 0xEF
	TokNameDef       = 0xF0
	TokCDataEnd      = 0xF1
	TokCData         = 0xF2
	TokComment       = 0xF3
	TokPI            = 0xF4
	TokEndAttributes = 0xF5
	TokAttribute     = 0xF6
	TokEndElement    = 0xF7
	TokElement       = 0xF8
	TokSubset        = 0xF9
	TokPublic        = 0xFA
	TokSystem        = 0xFB
	TokDoctypeDecl   = 0xFC
	TokEncoding      = 0xFD
	TokXMLDecl       = 0xFE
)

var typeNames = map[Type]string{
	SQLSmallInt: "SQL-SMALLINT", SQLInt: "SQL-INT", SQLReal: "SQL-REAL", SQLFloat: "SQL-FLOAT", SQLMoney: "SQL-MONEY",
	SQLBit: "SQL-BIT", SQLTinyInt: "SQL-TINYINT", SQLBigInt: "SQL-BIGINT", SQLUUID: "SQL-UUID", SQLDecimal: "SQL-DECIMAL",
	SQLNumeric: "SQL-NUMERIC", SQLBinary: "SQL-BINARY", SQLChar: "SQL-CHAR", SQLNChar: "SQL-NCHAR",
	SQLVarBinary: "SQL-VARBINARY", SQLVarChar: "SQL-VARCHAR", SQLNVarChar: "SQL-NVARCHAR", SQLDateTime: "SQL-DATETIME",
	SQLSmallDateTime: "SQL-SMALLDATETIME", SQLSmallMoney: "SQL-SMALLMONEY", SQLText: "SQL-TEXT", SQLImage: "SQL-IMAGE",
	SQLNText: "SQL-NTEXT", SQLUDT: "SQL-UDT", XSDTimeOffset: "XSD-TIMEOFFSET", XSDDateTimeOffset: "XSD-DATETIMEOFFSET",
	XSDDateOffset: "XSD-DATEOFFSET", XSDTime2: "XSD-TIME2", XSDDateTime2: "XSD-DATETIME2", XSDDate2: "XSD-DATE2",
	XSDTime: "XSD-TIME", XSDDateTime: "XSD-DATETIME", XSDDate: "XSD-DATE", XSDBinHex: "XSD-BINHEX",
	XSDBase64: "XSD-BASE64", XSDBoolean: "XSD-BOOLEAN", XSDDecimal: "XSD-DECIMAL", XSDByte: "XSD-BYTE",
	XSDUnsignedShort: "XSD-UNSIGNEDSHORT", XSDUnsignedInt: "XSD-UNSIGNEDINT", XSDUnsignedLong: "XSD-UNSIGNEDLONG",
	XSDQName: "XSD-QNAME",
}

// String is the grammar's name for the type.
func (t Type) String() string {
	if n, ok := typeNames[t]; ok {
		return n
	}
	return "0x" + string("0123456789ABCDEF"[t>>4]) + string("0123456789ABCDEF"[t&15])
}

// IsType says whether b is the token of an atomic type.
func IsType(b byte) bool { _, ok := typeNames[Type(b)]; return ok }

// Types returns every atomic type in the order of the bytes.
func Types() []Type {
	var ts []Type
	for b := 0; b < 256; b++ {
		if IsType(byte(b)) {
			ts = append(ts, Type(b))
		}
	}
	return ts
}

// Version2 says whether t is one of the types of 2.4.
func (t Type) Version2() bool { return t >= XSDTimeOffset && t <= XSDDate2 }

// IsToken says whether b is a byte the grammar gives a meaning: an atomic
// type or one of the other tokens.
func IsToken(b byte) bool {
	return IsType(b) || b >= TokFlush && b <= TokNest || b >= TokQNameDef && b <= TokXMLDecl
}
