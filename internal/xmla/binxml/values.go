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

// An atomic value is read in two steps. The scanner takes its stored bytes
// and holds them to the type's rules, and makes nothing of them: that is
// all a Reader's caller is given, and it costs no memory. Decode then makes
// of the bytes the Go value the table of Value gives the type (boxed,
// below).

// shape is how the stored bytes of a type are laid out.
type shape uint8

const (
	shapeNone      shape = iota
	shapeFixed           // a number of bytes the type sets
	shapeText            // a length in UTF-16 code units, and the units
	shapeCodePage        // a length in bytes, a code page's number and the string's bytes
	shapeBytes           // a length in bytes, and the bytes
	decimal              // 2.3.5
	dateTime             // 2.3.14
	smallDateTime        // 2.3.14
	packedDate           // 2.3.11
	packedDateTime       // 2.3.12
	packedTime           // 2.3.13
	sqlDate              // 2.4.1
	dateTime2            // 2.4.2
	dateTimeOffset       // 2.4.3
	qnameValue           // 2.3.19: a qname's number
)

// layout is how one atomic type is stored.
type layout struct {
	shape shape
	size  uint64 // of a shapeFixed type: its bytes
	long  bool   // its length is a length64
	what  string // the value as a refusal names it: "an SQL-INT"
}

// layouts has the layout of each atomic type, by the type's byte.
var layouts = func() (all [256]layout) {
	set := func(l layout, types ...Type) {
		for _, typ := range types {
			l.what = "an " + typ.String()
			all[typ] = l
		}
	}
	set(layout{shape: shapeFixed, size: 1}, SQLTinyInt, XSDByte, SQLBit, XSDBoolean)
	set(layout{shape: shapeFixed, size: 2}, SQLSmallInt, XSDUnsignedShort)
	set(layout{shape: shapeFixed, size: 4}, SQLInt, SQLSmallMoney, XSDUnsignedInt, SQLReal)
	set(layout{shape: shapeFixed, size: 8}, SQLBigInt, SQLMoney, XSDUnsignedLong, SQLFloat)
	set(layout{shape: shapeFixed, size: 16}, SQLUUID)
	set(layout{shape: decimal}, SQLDecimal, SQLNumeric, XSDDecimal)
	set(layout{shape: shapeText, long: true}, SQLNVarChar, SQLNText)
	set(layout{shape: shapeText}, SQLNChar)
	set(layout{shape: shapeCodePage, long: true}, SQLVarChar, SQLText)
	set(layout{shape: shapeCodePage}, SQLChar)
	set(layout{shape: shapeBytes, long: true}, SQLVarBinary, SQLImage)
	set(layout{shape: shapeBytes}, SQLBinary, SQLUDT, XSDBinHex, XSDBase64)
	set(layout{shape: dateTime}, SQLDateTime)
	set(layout{shape: smallDateTime}, SQLSmallDateTime)
	set(layout{shape: packedDate}, XSDDateType)
	set(layout{shape: packedDateTime}, XSDDateTimeType)
	set(layout{shape: packedTime}, XSDTimeType)
	set(layout{shape: sqlDate}, XSDDate2)
	set(layout{shape: dateTime2}, XSDDateTime2, XSDTime2)
	set(layout{shape: dateTimeOffset}, XSDDateTimeOffset, XSDDateOffset, XSDTimeOffset)
	set(layout{shape: qnameValue}, XSDQName)
	return all
}()

// value reads the atomic value of a type, whose token was at the byte at
// (2.3, 2.4): its stored bytes, held to the type's rules.
func (s *scanner) value(typ Type, at int) (Item, error) {
	if typ >= XSDTimeOffset && typ <= XSDDate2 && s.version < 2 {
		return Item{}, refuse(at, "an %s, a type of version 2, in a document of version 1", typ)
	}
	l := &layouts[typ]
	item := Item{Kind: AtomicValue, Type: typ}
	var err error
	switch l.shape {
	case shapeFixed:
		item.Raw, err = s.in.take(l.size, l.what)
	case shapeText:
		var n uint64
		if n, err = s.length(l.long, l.what); err == nil {
			item.Raw, err = s.units(n, l.what)
		}
	case shapeBytes:
		var n uint64
		if n, err = s.length(l.long, l.what); err == nil {
			item.Raw, err = s.in.take(n, l.what)
		}
	case shapeCodePage:
		item.Raw, err = s.codePageText(l.long, l.what)
	case decimal:
		item.Raw, err = s.decimal(l.what)
	case dateTime:
		item.Raw, err = s.dateTime(l.what)
	case smallDateTime:
		item.Raw, err = s.smallDateTime(l.what)
	case packedDate, packedDateTime, packedTime:
		item.Raw, err = s.packed(l.shape, l.what)
	case sqlDate:
		item.Raw, err = s.sqlDate(l.what)
	case dateTime2, dateTimeOffset:
		item.Raw, err = s.dateTime2(typ, l.what)
	case qnameValue:
		item.Name, err = s.qname(l.what)
	default:
		// No byte reaches here that is not in the table of types.
		err = refuse(at, "%s where a value is read", tokenName(byte(typ)))
	}
	if err != nil {
		return Item{}, err
	}
	return item, nil
}

// length reads a length32, or a length64 when long is true.
func (s *scanner) length(long bool, what string) (uint64, error) {
	if long {
		return s.mb64(what)
	}
	return s.mb32(what)
}

// codePageText reads a codepagetext, or a codepagetext64 when long is true
// (2.3.9): a length in bytes, which counts the code page's four, the code
// page's number and the string's bytes.
func (s *scanner) codePageText(long bool, what string) ([]byte, error) {
	at := s.in.offset()
	n, err := s.length(long, what)
	if err != nil {
		return nil, err
	}
	if n < 4 {
		return nil, refuse(at, "%s of %d bytes: its length counts the 4 bytes of its code page", what, n)
	}
	return s.in.take(n, what)
}

// decimal reads a decimal (2.3.5): its precision, scale and sign, and its
// integer.
func (s *scanner) decimal(what string) ([]byte, error) {
	at := s.in.offset()
	n, err := s.mb32(what)
	if err != nil {
		return nil, err
	}
	if n != 7 && n != 11 && n != 15 && n != 19 {
		return nil, refuse(at, "%s of length %d: a decimal's length is 7, 11, 15 or 19", what, n)
	}
	at = s.in.offset()
	p, err := s.in.take(n, what)
	if err != nil {
		return nil, err
	}
	switch precision, scale := p[0], p[1]; {
	case precision > 38:
		return nil, refuse(at, "%s of precision %d: a decimal's precision is 38 at most", what, precision)
	case scale > precision:
		return nil, refuse(at+1, "%s of scale %d and precision %d: a decimal's scale is its precision at most", what, scale, precision)
	case p[2] > 1:
		return nil, refuse(at+2, "%s whose sign is %d: a decimal's sign is 0 or 1", what, p[2])
	}
	return p, nil
}

// dateTime reads the DateTime of an SQL-DATETIME (2.3.14).
func (s *scanner) dateTime(what string) ([]byte, error) {
	at := s.in.offset()
	p, err := s.in.take(8, what)
	if err != nil {
		return nil, err
	}
	if ticks := binary.LittleEndian.Uint32(p[4:]); ticks > lastTimeTicks {
		return nil, refuse(at+4, "%s whose TimeTicks is %d: a day has %d", what, ticks, lastTimeTicks)
	}
	return p, nil
}

// smallDateTime reads the SmallDateTime of an SQL-SMALLDATETIME (2.3.14).
func (s *scanner) smallDateTime(what string) ([]byte, error) {
	at := s.in.offset()
	p, err := s.in.take(4, what)
	if err != nil {
		return nil, err
	}
	if ticks := binary.LittleEndian.Uint16(p[2:]); ticks > lastSmallTimeTicks {
		return nil, refuse(at+2, "%s whose SmallTimeTicks is %d: a day has %d minutes", what, ticks, lastSmallTimeTicks+1)
	}
	return p, nil
}

// packed reads the 8-byte integer of an XSD-DATE, an XSD-DATETIME or an
// XSD-TIME, whose lower two bits say which it is (2.3.11 to 2.3.13).
func (s *scanner) packed(of shape, what string) ([]byte, error) {
	at := s.in.offset()
	p, err := s.in.take(8, what)
	if err != nil {
		return nil, err
	}
	low := uint64(0) // an XSD-TIME
	switch of {
	case packedDate:
		low = 1
	case packedDateTime:
		low = 2
	}
	v := binary.LittleEndian.Uint64(p)
	if v&3 != low {
		return nil, refuse(at, "%s whose lower two bits are %d: they are %d", what, v&3, low)
	}
	v >>= 2
	switch of {
	case packedDate:
		split(&v, 60*29)
		_, _, _, err = dayMonthYear(v, at, what)
	case packedDateTime:
		split(&v, 1000*60*60*24)
		_, _, _, err = dayMonthYear(v, at, what)
	case packedTime:
		if v/(1000*60*60) > 23 {
			err = refuse(at, "%s past the hour 23", what)
		}
	}
	if err != nil {
		return nil, err
	}
	return p, nil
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

// sqlDate reads a SqlDate (2.4.1): three bytes, and no day past
// 9999-12-31.
func (s *scanner) sqlDate(what string) ([]byte, error) {
	at := s.in.offset()
	p, err := s.in.take(3, what)
	if err != nil {
		return nil, err
	}
	if date := uint24(p); date > lastSQLDate {
		return nil, refuse(at, "%s whose SqlDate is %d, a day past 9999-12-31", what, date)
	}
	return p, nil
}

func uint24(p []byte) uint32 { return uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 }

// sqlTimeBytes is how many bytes the integer of a SqlTime has, by its
// precision (2.4.2).
var sqlTimeBytes = [8]uint64{3, 3, 3, 4, 4, 5, 5, 5}

// dateTime2 reads the SqlDateTime2 of an XSD-DATETIME2 or an XSD-TIME2
// (2.4.2), or the SqlDateTimeOffset of an XSD-DATETIMEOFFSET, an
// XSD-DATEOFFSET or an XSD-TIMEOFFSET (2.4.3): a SqlTime, which is its
// precision and its integer, a SqlDate, and in the second a SqlTimeZone.
// Each part is held to its rule before the next is asked for, so the bytes
// are looked at ahead and taken together.
func (s *scanner) dateTime2(typ Type, what string) ([]byte, error) {
	at := s.in.offset()
	p, err := s.in.ahead(1, what)
	if err != nil {
		return nil, err
	}
	precision := p[0]
	if precision > 7 {
		return nil, refuse(at, "%s whose SqlTime is of precision %d: a precision is 0 to 7", what, precision)
	}
	n := 1 + sqlTimeBytes[precision]
	if _, err = s.in.ahead(n, what); err != nil {
		return nil, err
	}
	if p, err = s.in.ahead(n+3, what); err != nil {
		return nil, err
	}
	// The date an XSD-TIMEOFFSET has ignored is held to no rule.
	date := uint24(p[n:])
	switch {
	case typ != XSDTimeOffset && date > lastSQLDate:
		return nil, refuse(at+int(n), "%s whose SqlDate is %d, a day past 9999-12-31", what, date)
	case typ == XSDTime2 && date != sqlDate1900:
		return nil, refuse(at+int(n), "%s whose SqlDate is %d: the date of an XSD-TIME2 is 1900-1-1, which is %d", what, date, sqlDate1900)
	}
	n += 3
	if typ == XSDDateTime2 || typ == XSDTime2 {
		return s.in.take(n, what)
	}
	if p, err = s.in.ahead(n+2, what); err != nil {
		return nil, err
	}
	if zone := int16(binary.LittleEndian.Uint16(p[n:])); zone > maxTimeZone || zone < -maxTimeZone {
		return nil, refuse(at+int(n), "%s whose SqlTimeZone is %d minutes: it is within -14:00 and +14:00", what, zone)
	}
	return s.in.take(n+2, what)
}

// boxed is an atomic value as the tree holds it: the Go value the table of
// Value gives its type, made of the stored bytes the scanner took. The tree
// shares nothing with the document, so what is of any length is copied.
func boxed(item *Item) Value {
	le := binary.LittleEndian
	p := item.Raw
	var v any
	switch item.Type {
	case SQLTinyInt:
		v = int8(p[0])
	case XSDByte, SQLBit:
		v = p[0]
	case XSDBoolean:
		v = p[0] != 0
	case SQLSmallInt:
		v = int16(le.Uint16(p))
	case XSDUnsignedShort:
		v = le.Uint16(p)
	case SQLInt, SQLSmallMoney:
		v = int32(le.Uint32(p))
	case XSDUnsignedInt:
		v = le.Uint32(p)
	case SQLBigInt, SQLMoney:
		v = int64(le.Uint64(p))
	case XSDUnsignedLong:
		v = le.Uint64(p)
	case SQLReal:
		v = math.Float32frombits(le.Uint32(p))
	case SQLFloat:
		v = math.Float64frombits(le.Uint64(p))
	case SQLUUID:
		v = [16]byte(p)
	case SQLDecimal, SQLNumeric, XSDDecimal:
		d := Decimal{Precision: p[0], Scale: p[1], Negative: p[2] == 0}
		// The integer is stored least significant byte first, and big.Int
		// takes it most significant first.
		var most [16]byte
		digits := most[:len(p)-3]
		for i, b := range p[3:] {
			digits[len(digits)-1-i] = b
		}
		d.Value = new(big.Int).SetBytes(digits)
		v = d
	case SQLNVarChar, SQLNText, SQLNChar:
		v, _ = utf16Text(p)
	case SQLVarChar, SQLText, SQLChar:
		v = CodePageText{CodePage: le.Uint32(p), Bytes: slices.Clone(p[4:])}
	case SQLVarBinary, SQLImage, SQLBinary, SQLUDT, XSDBinHex, XSDBase64:
		v = slices.Clone(p)
	case SQLDateTime:
		v = DateTime{DayTicks: int32(le.Uint32(p)), TimeTicks: le.Uint32(p[4:])}
	case SQLSmallDateTime:
		v = SmallDateTime{DayTicks: le.Uint16(p), TimeTicks: le.Uint16(p[2:])}
	case XSDDateType:
		rest := le.Uint64(p) >> 2
		d := XSDDate{TimeZoneAdj: split(&rest, 60*29) - 60*14}
		d.Day, d.Month, d.Year, _ = dayMonthYear(rest, 0, "")
		v = d
	case XSDDateTimeType:
		rest := le.Uint64(p) >> 2
		d := XSDDateTime{Milliseconds: split(&rest, 1000), Seconds: split(&rest, 60), Minutes: split(&rest, 60), Hour: split(&rest, 24)}
		d.Day, d.Month, d.Year, _ = dayMonthYear(rest, 0, "")
		v = d
	case XSDTimeType:
		rest := le.Uint64(p) >> 2
		d := XSDTime{Milliseconds: split(&rest, 1000), Seconds: split(&rest, 60), Minutes: split(&rest, 60)}
		d.Hour = int(rest)
		v = d
	case XSDDate2:
		v = uint24(p)
	case XSDDateTime2, XSDTime2:
		precision, time := sqlTime(p)
		v = DateTime2{Precision: precision, Time: time, Date: uint24(p[len(p)-3:])}
	case XSDDateTimeOffset, XSDDateOffset, XSDTimeOffset:
		d := DateTimeOffset{TimeZone: int16(le.Uint16(p[len(p)-2:]))}
		// The part the type has ignored is left 0.
		if item.Type != XSDDateOffset {
			d.Precision, d.Time = sqlTime(p)
		}
		if item.Type != XSDTimeOffset {
			d.Date = uint24(p[len(p)-5:])
		}
		v = d
	case XSDQName:
		v = item.Name
	}
	return Value{Type: item.Type, V: v}
}

// sqlTime is the SqlTime a stored date of version 2 begins with: its
// precision, and its integer.
func sqlTime(p []byte) (precision uint8, time uint64) {
	precision = p[0]
	for i, b := range p[1 : 1+sqlTimeBytes[precision]] {
		time |= uint64(b) << (8 * i)
	}
	return precision, time
}
