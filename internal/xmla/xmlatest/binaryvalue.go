package xmlatest

// The atomic values of the fake's binary XML ([MS-BINXML] 2.3).

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// BinaryType is a type a value is sent as: the byte of its token.
type BinaryType byte

// The types SSAS 2022 was seen to send (spec #581, section 5; the last of
// them in its own rowsets alone), and below them some it was not. SQLBinary
// is among the first by guess: see BinaryWriter.value.
const (
	SQLSmallInt      BinaryType = 0x01
	SQLInt           BinaryType = 0x02
	SQLReal          BinaryType = 0x03
	SQLFloat         BinaryType = 0x04
	SQLMoney         BinaryType = 0x05
	SQLBigInt        BinaryType = 0x08
	SQLBinary        BinaryType = 0x0C
	SQLNChar         BinaryType = 0x0E
	SQLNVarChar      BinaryType = 0x11
	SQLDateTime      BinaryType = 0x12
	XSDBoolean       BinaryType = 0x86
	XSDByte          BinaryType = 0x88
	XSDUnsignedShort BinaryType = 0x89
	XSDUnsignedInt   BinaryType = 0x8A
	XSDUnsignedLong  BinaryType = 0x8B

	SQLBit     BinaryType = 0x06
	SQLTinyInt BinaryType = 0x07
	SQLDecimal BinaryType = 0x0A
)

var binaryTypeNames = map[BinaryType]string{
	SQLSmallInt: "SQL-SMALLINT", SQLInt: "SQL-INT", SQLReal: "SQL-REAL", SQLFloat: "SQL-FLOAT", SQLMoney: "SQL-MONEY",
	SQLBigInt: "SQL-BIGINT", SQLBinary: "SQL-BINARY", SQLNChar: "SQL-NCHAR", SQLNVarChar: "SQL-NVARCHAR",
	SQLDateTime: "SQL-DATETIME", XSDBoolean: "XSD-BOOLEAN", XSDByte: "XSD-BYTE", XSDUnsignedShort: "XSD-UNSIGNEDSHORT",
	XSDUnsignedInt: "XSD-UNSIGNEDINT",
	SQLBit:         "SQL-BIT", SQLTinyInt: "SQL-TINYINT", SQLDecimal: "SQL-DECIMAL", XSDUnsignedLong: "XSD-UNSIGNEDLONG",
}

// String is the document's name for the type.
func (t BinaryType) String() string {
	if name, ok := binaryTypeNames[t]; ok {
		return name
	}
	return fmt.Sprintf("0x%02X", byte(t))
}

// sentAs is the type SSAS sends a value as whose declared type, or whose
// xsi:type, is the given one. xsd:double is the 8-byte number and xsd:float
// the 4-byte one, which Microsoft's table has the other way round. No
// statement was seen to return an xsd:unsignedLong: the server's own rowsets
// do, and sent it as this but for one column, which was SQL-BIGINT (#578). A
// type that was seen in neither is sent as a string.
func sentAs(xsdType string) BinaryType {
	switch xsdType {
	case "xsd:long":
		return SQLBigInt
	case "xsd:int":
		return SQLInt
	case "xsd:short":
		return SQLSmallInt
	case "xsd:unsignedByte":
		return XSDByte
	case "xsd:unsignedShort":
		return XSDUnsignedShort
	case "xsd:unsignedInt":
		return XSDUnsignedInt
	case "xsd:unsignedLong":
		return XSDUnsignedLong
	case "xsd:double":
		return SQLFloat
	case "xsd:float":
		return SQLReal
	case "xsd:decimal":
		return SQLMoney
	case "xsd:dateTime":
		return SQLDateTime
	case "xsd:boolean":
		return XSDBoolean
	}
	return SQLNVarChar
}

// appendValueOrString appends the text as the type, or as a string when the
// type cannot hold it.
func appendValueOrString(out []byte, t BinaryType, text string) []byte {
	if with, ok := appendValue(out, t, text); ok {
		return with
	}
	out, _ = appendValue(out, SQLNVarChar, text)
	return out
}

// integerTypes are the whole numbers: how many bytes each has, and whether
// it has a sign (2.3.1).
var integerTypes = map[BinaryType]struct {
	bytes  int
	signed bool
}{
	SQLTinyInt: {1, true}, SQLSmallInt: {2, true}, SQLInt: {4, true}, SQLBigInt: {8, true},
	XSDByte: {1, false}, XSDUnsignedShort: {2, false}, XSDUnsignedInt: {4, false}, XSDUnsignedLong: {8, false},
}

// appendValue appends the text as an atomic value of the type, its token
// first. It reports false, and appends nothing, when the type does not hold
// the text's value: a number out of range, a currency of more than four
// places, a time between two ticks. A real is the nearest to its text.
func appendValue(out []byte, t BinaryType, text string) ([]byte, bool) {
	with := append(out, byte(t))
	trimmed := strings.TrimSpace(text)
	if i, ok := integerTypes[t]; ok {
		var n uint64
		var err error
		if i.signed {
			var s int64
			s, err = strconv.ParseInt(trimmed, 10, 8*i.bytes)
			n = uint64(s)
		} else {
			n, err = strconv.ParseUint(trimmed, 10, 8*i.bytes)
		}
		if err != nil {
			return out, false
		}
		return append(with, binary.LittleEndian.AppendUint64(nil, n)[:i.bytes]...), true
	}
	switch t {
	case SQLNVarChar, SQLNChar:
		return appendText(with, text), true
	case SQLReal:
		// A NaN is Go's: no reply was seen that shows the server's bits for a
		// 4-byte one.
		f, ok := number(trimmed, 32)
		return binary.LittleEndian.AppendUint32(with, math.Float32bits(float32(f))), ok
	case SQLFloat:
		f, ok := number(trimmed, 64)
		bits := math.Float64bits(f)
		if math.IsNaN(f) {
			bits = serverNaN
		}
		return binary.LittleEndian.AppendUint64(with, bits), ok
	case SQLMoney:
		units, places, ok := scaled(trimmed)
		if !ok || places > 4 {
			return out, false
		}
		units.Mul(units, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(4-places)), nil))
		if !units.IsInt64() {
			return out, false
		}
		return binary.LittleEndian.AppendUint64(with, uint64(units.Int64())), true
	case SQLDecimal:
		return appendDecimal(out, with, trimmed)
	case SQLDateTime:
		days, ticks, ok := dateTicks(trimmed)
		return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(with, uint32(days)), ticks), ok
	case XSDBoolean, SQLBit:
		switch trimmed {
		case "true", "1":
			return append(with, 1), true
		case "false", "0":
			return append(with, 0), true
		}
	case SQLBinary:
		data, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
		if err == nil {
			return append(appendMB32(with, len(data)), data...), true
		}
	}
	return out, false
}

// serverNaN is the bits of the NaN that SSAS 2022 sent for 0 / 0, the reply
// tabular-dax-nan of ../testdata/binary. Go's own is another.
const serverNaN = 0xFFF8000000000000

// number reads an xsd:double or an xsd:float.
func number(text string, bits int) (float64, bool) {
	switch text {
	case "INF":
		return math.Inf(1), true
	case "-INF":
		return math.Inf(-1), true
	case "NaN":
		return math.NaN(), true
	}
	if strings.ContainsAny(text, "xXpPiInN_") {
		return 0, false
	}
	f, err := strconv.ParseFloat(text, bits)
	return f, err == nil
}

// scaled reads a decimal as a whole number and how many of its digits are
// places, zeros at the end not among them.
func scaled(text string) (units *big.Int, places int, ok bool) {
	whole, fraction, _ := strings.Cut(text, ".")
	fraction = strings.TrimRight(fraction, "0")
	if strings.ContainsAny(text, "_") || strings.Trim(text, "+-.") == "" {
		return nil, 0, false
	}
	units, ok = new(big.Int).SetString(whole+fraction, 10)
	return units, len(fraction), ok
}

// appendDecimal appends a decimal number (2.3.5) in the shortest of its four
// lengths.
func appendDecimal(out, with []byte, text string) ([]byte, bool) {
	units, places, ok := scaled(text)
	if !ok || places > 38 {
		return out, false
	}
	size := (units.BitLen() + 31) / 32 * 4
	if size > 16 {
		return out, false
	}
	size = max(size, 4)
	sign := byte(1)
	if units.Sign() < 0 {
		sign = 0
	}
	with = append(appendMB32(with, 3+size), 38, byte(places), sign)
	value := units.FillBytes(make([]byte, size))
	for i := size - 1; i >= 0; i-- {
		with = append(with, value[i])
	}
	return with, true
}

// dateTicks is a date and a time as days since 1900 and ticks of 1/300 of a
// second (2.3.14). The text must be one the server prints for a tick, which
// is the tick rounded to the microsecond.
func dateTicks(text string) (days int32, ticks uint32, ok bool) {
	t, err := time.Parse("2006-01-02T15:04:05", text)
	if err != nil {
		return 0, 0, false
	}
	const day = 24 * 60 * 60
	since := t.Unix() - time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	days = int32((since - int64(t.Hour()*3600+t.Minute()*60+t.Second())) / day)
	part := (t.Nanosecond()*3 + 5_000_000) / 10_000_000
	if (part*10_000+1)/3*1000 != t.Nanosecond() {
		return 0, 0, false
	}
	return days, uint32((t.Hour()*3600+t.Minute()*60+t.Second())*300 + part), true
}
