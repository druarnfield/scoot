package binxml

import (
	"encoding/binary"
	"math"
	"math/big"
	"slices"
)

// What the rules of 2.3 and 2.4 bound.
const (
	// lastTimeTicks is the TimeTicks of 23:59:59.999 (2.3.14), which rounds
	// up to a whole day.
	lastTimeTicks = 24 * 60 * 60 * 300
	// lastSmallTimeTicks is the SmallTimeTicks of 23:59.
	lastSmallTimeTicks = 24*60 - 1
	// lastSQLDate is the SqlDate of 9999-12-31 (2.4.1).
	lastSQLDate = 3652058
	// sqlDate1900 is the SqlDate of 1900-1-1, the date of an XSD-TIME2
	// (2.4.2).
	sqlDate1900 = 693595
	// lastYear is the last Year of an XSD-DATE or an XSD-DATETIME, and
	// yearOffset is what the formulas add to a Year (2.3.11, 2.3.12).
	lastYear   = 9999
	yearOffset = 9999
	// maxTimeZone is the SqlTimeZone of +14:00, in minutes (2.4.3).
	maxTimeZone = 14 * 60
)

// value reads the atomic value of a type, whose token was at the byte at
// (2.3, 2.4).
func (s *scanner) value(typ Type, at int) (Value, error) {
	if typ >= XSDTimeOffset && typ <= XSDDate2 && s.version < 2 {
		return Value{}, refuse(at, "an %s, a type of version 2, in a document of version 1", typ)
	}
	what := "an " + typ.String()
	var v any
	var err error
	switch typ {
	case SQLTinyInt:
		v, err = fixed(s, 1, what, func(p []byte) int8 { return int8(p[0]) })
	case XSDByte, SQLBit:
		v, err = fixed(s, 1, what, func(p []byte) uint8 { return p[0] })
	case XSDBoolean:
		v, err = fixed(s, 1, what, func(p []byte) bool { return p[0] != 0 })
	case SQLSmallInt:
		v, err = fixed(s, 2, what, func(p []byte) int16 { return int16(binary.LittleEndian.Uint16(p)) })
	case XSDUnsignedShort:
		v, err = fixed(s, 2, what, binary.LittleEndian.Uint16)
	case SQLInt, SQLSmallMoney:
		v, err = fixed(s, 4, what, func(p []byte) int32 { return int32(binary.LittleEndian.Uint32(p)) })
	case XSDUnsignedInt:
		v, err = fixed(s, 4, what, binary.LittleEndian.Uint32)
	case SQLBigInt, SQLMoney:
		v, err = fixed(s, 8, what, func(p []byte) int64 { return int64(binary.LittleEndian.Uint64(p)) })
	case XSDUnsignedLong:
		v, err = fixed(s, 8, what, binary.LittleEndian.Uint64)
	case SQLReal:
		v, err = fixed(s, 4, what, func(p []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(p)) })
	case SQLFloat:
		v, err = fixed(s, 8, what, func(p []byte) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(p)) })
	case SQLUUID:
		v, err = fixed(s, 16, what, func(p []byte) [16]byte { return [16]byte(p) })
	case SQLDecimal, SQLNumeric, XSDDecimal:
		v, err = s.decimal(what)
	case SQLNVarChar, SQLNText:
		v, err = s.textdata(true, what)
	case SQLNChar:
		v, err = s.textdata(false, what)
	case SQLVarChar, SQLText:
		v, err = s.codePageText(true, what)
	case SQLChar:
		v, err = s.codePageText(false, what)
	case SQLVarBinary, SQLImage:
		v, err = s.blob(true, what)
	case SQLBinary, SQLUDT, XSDBinHex, XSDBase64:
		v, err = s.blob(false, what)
	case SQLDateTime:
		v, err = s.dateTime(what)
	case SQLSmallDateTime:
		v, err = s.smallDateTime(what)
	case XSDDateType:
		v, err = s.xsdDate(what)
	case XSDDateTimeType:
		v, err = s.xsdDateTime(what)
	case XSDTimeType:
		v, err = s.xsdTime(what)
	case XSDDate2:
		v, err = s.sqlDate(what)
	case XSDDateTime2, XSDTime2:
		v, err = s.dateTime2(typ, what)
	case XSDDateTimeOffset, XSDDateOffset, XSDTimeOffset:
		v, err = s.dateTimeOffset(typ, what)
	case XSDQName:
		v, err = s.qname(what)
	default:
		// No byte reaches here that is not in the table of types.
		return Value{}, refuse(at, "%s where a value is read", tokenName(byte(typ)))
	}
	if err != nil {
		return Value{}, err
	}
	return Value{Type: typ, V: v}, nil
}

// fixed reads a value of n bytes.
func fixed[T any](s *scanner, n uint64, what string, read func([]byte) T) (any, error) {
	p, err := s.in.take(n, what)
	if err != nil {
		return nil, err
	}
	return read(p), nil
}

// length reads a length32, or a length64 when long is true.
func (s *scanner) length(long bool, what string) (uint64, error) {
	if long {
		return s.mb64(what)
	}
	return s.mb32(what)
}

// blob reads a blob, or a blob64 when long is true (2.3.18): a length in
// bytes, and the bytes, which the tree holds a copy of.
func (s *scanner) blob(long bool, what string) ([]byte, error) {
	n, err := s.length(long, what)
	if err != nil {
		return nil, err
	}
	p, err := s.in.take(n, what)
	if err != nil {
		return nil, err
	}
	return slices.Clone(p), nil
}

// codePageText reads a codepagetext, or a codepagetext64 when long is true
// (2.3.9): a length in bytes, which counts the code page's four, the code
// page's number and the string's bytes.
func (s *scanner) codePageText(long bool, what string) (CodePageText, error) {
	at := s.in.offset()
	n, err := s.length(long, what)
	if err != nil {
		return CodePageText{}, err
	}
	if n < 4 {
		return CodePageText{}, refuse(at, "%s of %d bytes: its length counts the 4 bytes of its code page", what, n)
	}
	p, err := s.in.take(n, what)
	if err != nil {
		return CodePageText{}, err
	}
	return CodePageText{CodePage: binary.LittleEndian.Uint32(p), Bytes: slices.Clone(p[4:])}, nil
}

// decimal reads a decimal (2.3.5).
func (s *scanner) decimal(what string) (Decimal, error) {
	at := s.in.offset()
	n, err := s.mb32(what)
	if err != nil {
		return Decimal{}, err
	}
	if n != 7 && n != 11 && n != 15 && n != 19 {
		return Decimal{}, refuse(at, "%s of length %d: a decimal's length is 7, 11, 15 or 19", what, n)
	}
	at = s.in.offset()
	p, err := s.in.take(n, what)
	if err != nil {
		return Decimal{}, err
	}
	d := Decimal{Precision: p[0], Scale: p[1], Negative: p[2] == 0}
	switch {
	case d.Precision > 38:
		return Decimal{}, refuse(at, "%s of precision %d: a decimal's precision is 38 at most", what, d.Precision)
	case d.Scale > d.Precision:
		return Decimal{}, refuse(at+1, "%s of scale %d and precision %d: a decimal's scale is its precision at most", what, d.Scale, d.Precision)
	case p[2] > 1:
		return Decimal{}, refuse(at+2, "%s whose sign is %d: a decimal's sign is 0 or 1", what, p[2])
	}
	// The integer is stored least significant byte first, and big.Int
	// takes it most significant first.
	var most [16]byte
	digits := most[:len(p)-3]
	for i, b := range p[3:] {
		digits[len(digits)-1-i] = b
	}
	d.Value = new(big.Int).SetBytes(digits)
	return d, nil
}

// dateTime reads the DateTime of an SQL-DATETIME (2.3.14).
func (s *scanner) dateTime(what string) (DateTime, error) {
	at := s.in.offset()
	p, err := s.in.take(8, what)
	if err != nil {
		return DateTime{}, err
	}
	d := DateTime{DayTicks: int32(binary.LittleEndian.Uint32(p)), TimeTicks: binary.LittleEndian.Uint32(p[4:])}
	if d.TimeTicks > lastTimeTicks {
		return DateTime{}, refuse(at+4, "%s whose TimeTicks is %d: a day has %d", what, d.TimeTicks, lastTimeTicks)
	}
	return d, nil
}

// smallDateTime reads the SmallDateTime of an SQL-SMALLDATETIME (2.3.14).
func (s *scanner) smallDateTime(what string) (SmallDateTime, error) {
	at := s.in.offset()
	p, err := s.in.take(4, what)
	if err != nil {
		return SmallDateTime{}, err
	}
	d := SmallDateTime{DayTicks: binary.LittleEndian.Uint16(p), TimeTicks: binary.LittleEndian.Uint16(p[2:])}
	if d.TimeTicks > lastSmallTimeTicks {
		return SmallDateTime{}, refuse(at+2, "%s whose SmallTimeTicks is %d: a day has %d minutes", what, d.TimeTicks, lastSmallTimeTicks+1)
	}
	return d, nil
}

// packed reads the 8-byte integer of an XSD-DATE, an XSD-DATETIME or an
// XSD-TIME, whose lower two bits say which it is (2.3.11 to 2.3.13), and
// returns the rest of it.
func (s *scanner) packed(low uint64, what string) (rest uint64, at int, err error) {
	at = s.in.offset()
	p, err := s.in.take(8, what)
	if err != nil {
		return 0, at, err
	}
	v := binary.LittleEndian.Uint64(p)
	if v&3 != low {
		return 0, at, refuse(at, "%s whose lower two bits are %d: they are %d", what, v&3, low)
	}
	return v >> 2, at, nil
}

// split takes the part of v under n off it: the formulas of 2.3.11 to
// 2.3.13 are read from their innermost term outwards.
func split(v *uint64, n uint64) int {
	part := *v % n
	*v /= n
	return int(part)
}

// dayMonthYear takes a formula's Day, Month and Year off v, which holds
// nothing else after them.
func dayMonthYear(v uint64, at int, what string) (day, month, year int, err error) {
	day = split(&v, 31) + 1
	month = split(&v, 12) + 1
	if v > lastYear+yearOffset {
		return 0, 0, 0, refuse(at, "%s past the year %d", what, lastYear)
	}
	return day, month, int(v) - yearOffset, nil
}

// xsdDate reads an XSD-DATE (2.3.11).
func (s *scanner) xsdDate(what string) (XSDDate, error) {
	v, at, err := s.packed(1, what)
	if err != nil {
		return XSDDate{}, err
	}
	d := XSDDate{TimeZoneAdj: split(&v, 60*29) - 60*14}
	if d.Day, d.Month, d.Year, err = dayMonthYear(v, at, what); err != nil {
		return XSDDate{}, err
	}
	return d, nil
}

// xsdDateTime reads an XSD-DATETIME (2.3.12).
func (s *scanner) xsdDateTime(what string) (XSDDateTime, error) {
	v, at, err := s.packed(2, what)
	if err != nil {
		return XSDDateTime{}, err
	}
	d := XSDDateTime{Milliseconds: split(&v, 1000), Seconds: split(&v, 60), Minutes: split(&v, 60), Hour: split(&v, 24)}
	if d.Day, d.Month, d.Year, err = dayMonthYear(v, at, what); err != nil {
		return XSDDateTime{}, err
	}
	return d, nil
}

// xsdTime reads an XSD-TIME (2.3.13).
func (s *scanner) xsdTime(what string) (XSDTime, error) {
	v, at, err := s.packed(0, what)
	if err != nil {
		return XSDTime{}, err
	}
	d := XSDTime{Milliseconds: split(&v, 1000), Seconds: split(&v, 60), Minutes: split(&v, 60)}
	if v > 23 {
		return XSDTime{}, refuse(at, "%s past the hour 23", what)
	}
	d.Hour = int(v)
	return d, nil
}

// sqlDate reads a SqlDate (2.4.1): three bytes, and no day past
// 9999-12-31.
func (s *scanner) sqlDate(what string) (uint32, error) {
	at := s.in.offset()
	p, err := s.in.take(3, what)
	if err != nil {
		return 0, err
	}
	date := uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16
	if date > lastSQLDate {
		return 0, refuse(at, "%s whose SqlDate is %d, a day past 9999-12-31", what, date)
	}
	return date, nil
}

// sqlTime reads a SqlTime (2.4.2): the precision, and the integer in the
// three to five bytes the precision gives it.
func (s *scanner) sqlTime(what string) (precision uint8, time uint64, err error) {
	at := s.in.offset()
	precision, err = s.in.byte(what)
	if err != nil {
		return 0, 0, err
	}
	if precision > 7 {
		return 0, 0, refuse(at, "%s whose SqlTime is of precision %d: a precision is 0 to 7", what, precision)
	}
	p, err := s.in.take([8]uint64{3, 3, 3, 4, 4, 5, 5, 5}[precision], what)
	if err != nil {
		return 0, 0, err
	}
	for i, b := range p {
		time |= uint64(b) << (8 * i)
	}
	return precision, time, nil
}

// dateTime2 reads the SqlDateTime2 of an XSD-DATETIME2 or an XSD-TIME2
// (2.4.2).
func (s *scanner) dateTime2(typ Type, what string) (DateTime2, error) {
	var d DateTime2
	var err error
	if d.Precision, d.Time, err = s.sqlTime(what); err != nil {
		return DateTime2{}, err
	}
	at := s.in.offset()
	if d.Date, err = s.sqlDate(what); err != nil {
		return DateTime2{}, err
	}
	if typ == XSDTime2 && d.Date != sqlDate1900 {
		return DateTime2{}, refuse(at, "%s whose SqlDate is %d: the date of an XSD-TIME2 is 1900-1-1, which is %d", what, d.Date, sqlDate1900)
	}
	return d, nil
}

// dateTimeOffset reads the SqlDateTimeOffset of an XSD-DATETIMEOFFSET, an
// XSD-DATEOFFSET or an XSD-TIMEOFFSET (2.4.3). The part the type has
// ignored is read past and left 0.
func (s *scanner) dateTimeOffset(typ Type, what string) (DateTimeOffset, error) {
	var d DateTimeOffset
	var err error
	if d.Precision, d.Time, err = s.sqlTime(what); err != nil {
		return DateTimeOffset{}, err
	}
	if typ == XSDTimeOffset {
		_, err = s.in.take(3, what)
	} else {
		d.Date, err = s.sqlDate(what)
	}
	if err != nil {
		return DateTimeOffset{}, err
	}
	if typ == XSDDateOffset {
		d.Precision, d.Time = 0, 0
	}
	at := s.in.offset()
	p, err := s.in.take(2, what)
	if err != nil {
		return DateTimeOffset{}, err
	}
	d.TimeZone = int16(binary.LittleEndian.Uint16(p))
	if d.TimeZone > maxTimeZone || d.TimeZone < -maxTimeZone {
		return DateTimeOffset{}, refuse(at, "%s whose SqlTimeZone is %d minutes: it is within -14:00 and +14:00", what, d.TimeZone)
	}
	return d, nil
}
