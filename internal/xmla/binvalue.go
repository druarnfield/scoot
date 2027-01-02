package xmla

// The values of a binary XML reply (the SSAS reader spec #581, sections 5
// and 6). A value arrives with a type of its own, where a text reply has
// only the column's declared type or the cell's xsi:type, so what is read is
// decided by a pair: the column's declared type, and the type the cell was
// sent as. The reader has an entry for each pair a statement was seen to
// return and for no other. A pair with no entry fails the read by name: it
// is never guessed at, and never read again as text.
//
// The value handed on is the one the text reader hands on for the same
// cell: negative zero is 0, a NaN is Go's one NaN, a 4-byte real is the
// real itself, widened, and a date is the server's tick of 1/300 s rounded
// to the microsecond (ADR 0030).

import (
	"encoding/binary"
	"math"
	"strconv"
	"time"

	"github.com/druarnfield/scoot/internal/xmla/binxml"
)

// declared is what a column declares, as far as the pairs tell it apart.
type declared uint8

const (
	// declaresOther: a type with no entry at all, whatever it is sent as.
	declaresOther declared = iota
	// declaresNone: no type. An MDX measure: each cell has its own.
	declaresNone
	declaresLong
	declaresInt
	declaresShort
	declaresUnsignedByte
	declaresUnsignedShort
	declaresUnsignedInt
	declaresDouble
	declaresFloat
	declaresDecimal
	declaresDateTime
	declaresBoolean
	declaresString
)

// declaredOf is what a declared type, as the schema block writes it, is
// among the pairs.
func declaredOf(xsdType string) declared {
	switch xsdType {
	case "":
		return declaresNone
	case "xsd:long":
		return declaresLong
	case "xsd:int":
		return declaresInt
	case "xsd:short":
		return declaresShort
	case "xsd:unsignedByte":
		return declaresUnsignedByte
	case "xsd:unsignedShort":
		return declaresUnsignedShort
	case "xsd:unsignedInt":
		return declaresUnsignedInt
	case "xsd:double":
		return declaresDouble
	case xsdFloat:
		return declaresFloat
	case "xsd:decimal":
		return declaresDecimal
	case "xsd:dateTime":
		return declaresDateTime
	case "xsd:boolean":
		return declaresBoolean
	case "xsd:string":
		return declaresString
	}
	return declaresOther
}

// sentAs is the one type a cell of a column that declares each type is read
// from: the table of the spec's section 5. A pair is exact. A column of
// strings has this one entry until a typed value in one is read (#598).
var sentAs = [...]binxml.Type{
	declaresLong:          binxml.SQLBigInt,
	declaresInt:           binxml.SQLInt,
	declaresShort:         binxml.SQLSmallInt,
	declaresUnsignedByte:  binxml.XSDByte,
	declaresUnsignedShort: binxml.XSDUnsignedShort,
	declaresUnsignedInt:   binxml.XSDUnsignedInt,
	declaresDouble:        binxml.SQLFloat,
	declaresFloat:         binxml.SQLReal,
	declaresDecimal:       binxml.SQLMoney,
	declaresDateTime:      binxml.SQLDateTime,
	declaresBoolean:       binxml.XSDBoolean,
	declaresString:        binxml.SQLNVarChar,
}

// ownType says of each type whether a cell of a column that declares no
// type is read from it: the value's own type is then the cell's, and it is
// any of the types of the table.
var ownType = func() (is [256]bool) {
	for _, typ := range sentAs {
		if typ != 0 {
			is[typ] = true
		}
	}
	return is
}()

// value reads a cell's value, as its stored bytes, into r.row[i]. It reads
// nothing more of the reply: the bytes are the decoder's until then.
func (b *binaryRows) value(r *Rows, i int, it *binxml.Item) error {
	if d := b.declared[i]; d == declaresNone && !ownType[it.Type] || d != declaresNone && (d == declaresOther || sentAs[d] != it.Type) {
		return r.noEntry(i, it.Type)
	}
	le, raw := binary.LittleEndian, it.Raw
	v := &r.row[i]
	switch it.Type {
	case binxml.SQLBigInt:
		*v = Value{Kind: Int, Int: int64(le.Uint64(raw))}
	case binxml.SQLInt:
		*v = Value{Kind: Int, Int: int64(int32(le.Uint32(raw)))}
	case binxml.SQLSmallInt:
		*v = Value{Kind: Int, Int: int64(int16(le.Uint16(raw)))}
	case binxml.XSDByte:
		*v = Value{Kind: Int, Int: int64(raw[0])}
	case binxml.XSDUnsignedShort:
		*v = Value{Kind: Int, Int: int64(le.Uint16(raw))}
	case binxml.XSDUnsignedInt:
		*v = Value{Kind: Int, Int: int64(le.Uint32(raw))}
	case binxml.SQLFloat:
		*v = Value{Kind: Float, Float: ruledFloat(math.Float64frombits(le.Uint64(raw)))}
	case binxml.SQLReal:
		*v = Value{Kind: Float, Float: ruledFloat(float64(math.Float32frombits(le.Uint32(raw))))}
	case binxml.SQLMoney:
		b.texts.scratch = appendMoney(b.texts.scratch[:0], int64(le.Uint64(raw)))
		*v = Value{Kind: Decimal, Str: b.texts.keep(b.texts.scratch)}
	case binxml.SQLDateTime:
		t, ok := dateTime(int32(le.Uint32(raw)), le.Uint32(raw[4:]))
		if !ok {
			return r.cellError(i, errOutsideYears)
		}
		*v = Value{Kind: Time, Time: t}
	case binxml.XSDBoolean:
		*v = Value{Kind: Bool, Bool: raw[0] != 0}
	case binxml.SQLNVarChar:
		*v = Value{Kind: String, Str: b.texts.utf16(raw)}
	}
	return nil
}

// ruledFloat is a number as both readers hand it on: negative zero is 0,
// and a NaN is Go's one NaN whatever bits the server sent.
func ruledFloat(f float64) float64 {
	if rulingsOff {
		return f
	}
	switch {
	case f == 0:
		return 0
	case f != f:
		return math.NaN()
	}
	return f
}

// appendMoney appends an SQL-MONEY, a count of ten-thousandths, as the text
// reply prints an xsd:decimal: every digit before the point, and after it
// the places that are not trailing zeros (1234.5678, 1.5, 2).
func appendMoney(dst []byte, units int64) []byte {
	u := uint64(units)
	if units < 0 {
		dst = append(dst, '-')
		u = -u
	}
	dst = strconv.AppendUint(dst, u/10000, 10)
	places := u % 10000
	if places == 0 {
		return dst
	}
	digits := [4]byte{byte('0' + places/1000), byte('0' + places/100%10), byte('0' + places/10%10), byte('0' + places%10)}
	n := 4
	for digits[n-1] == '0' {
		n--
	}
	return append(append(dst, '.'), digits[:n]...)
}

// errOutsideYears is a date no text reply prints: an xsd:dateTime has four
// digits of year.
var errOutsideYears = errorString("the date is outside the years 1 to 9999")

type errorString string

func (e errorString) Error() string { return string(e) }

const (
	// An SQL-DATETIME counts days from 1900-01-01 and, in the day, ticks of
	// 1/300 s ([MS-BINXML] 2.3.14).
	ticksASecond = 300
	day1900      = -2208988800  // 1900-01-01T00:00:00 in seconds since 1970
	firstSecond  = -62135596800 // 0001-01-01T00:00:00
	lastSecond   = 253402300799 // 9999-12-31T23:59:59
)

// dateTime is an SQL-DATETIME as the text reply prints it: the wall clock,
// held as UTC, with the tick rounded to the microsecond (one tick is
// .003333, two are .006667). The ticks of a whole day, which the decoder
// reads, are the next day's midnight. It reports false for a date outside
// the years 1 to 9999.
func dateTime(days int32, ticks uint32) (time.Time, bool) {
	seconds := day1900 + int64(days)*86400 + int64(ticks/ticksASecond)
	if seconds < firstSecond || seconds > lastSecond {
		return time.Time{}, false
	}
	micros := (int64(ticks%ticksASecond)*10000 + 1) / 3
	return time.Unix(seconds, micros*1000).UTC(), true
}

// noEntry is the refusal of a cell of a type pair the reader has no entry
// for: a Response error, as a cell that does not fit is, so that it is never
// retried and never worded as a lost connection. It names the column, what
// it declares and what the cell was sent as, and the way out, and never
// holds the cell's value. The words are fixed, and are section 10's exactly
// (spec #581; the owner's ruling of 2 January 2027): the column's name as it
// is, and no row in the words. The row is the error's Row.
func (r *Rows) noEntry(i int, sent binxml.Type) error {
	declares := "is declared `" + r.cols[i].XSDType + "`"
	if r.cols[i].XSDType == "" {
		declares = "declares no type"
	}
	return &Error{
		Kind: Response, Column: r.cols[i].Name, Row: r.n,
		text: "column " + r.cols[i].Name + " " + declares +
			" and a cell of it was sent as `" + sent.String() + "`, which scoot does not read from binary XML: " +
			"set `response_encoding: text` on the source to read it as text",
	}
}

// valueText is an atomic value as text, for an attribute and for what a
// server's error says: a string as it is, a whole number in decimal, a
// boolean as true or false. A value of any other type has no text here.
func valueText(it *binxml.Item) string {
	le, raw := binary.LittleEndian, it.Raw
	switch it.Type {
	case binxml.SQLNVarChar, binxml.SQLNChar, binxml.SQLNText:
		return string(binxml.AppendText(nil, raw))
	case binxml.SQLBigInt:
		return strconv.FormatInt(int64(le.Uint64(raw)), 10)
	case binxml.SQLInt:
		return strconv.FormatInt(int64(int32(le.Uint32(raw))), 10)
	case binxml.SQLSmallInt:
		return strconv.FormatInt(int64(int16(le.Uint16(raw))), 10)
	case binxml.SQLTinyInt:
		return strconv.FormatInt(int64(int8(raw[0])), 10)
	case binxml.XSDByte:
		return strconv.FormatUint(uint64(raw[0]), 10)
	case binxml.XSDUnsignedShort:
		return strconv.FormatUint(uint64(le.Uint16(raw)), 10)
	case binxml.XSDUnsignedInt:
		return strconv.FormatUint(uint64(le.Uint32(raw)), 10)
	case binxml.XSDUnsignedLong:
		return strconv.FormatUint(le.Uint64(raw), 10)
	case binxml.XSDBoolean:
		return strconv.FormatBool(raw[0] != 0)
	}
	return ""
}
