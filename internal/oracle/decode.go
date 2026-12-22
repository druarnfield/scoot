package oracle

// Scoot's own decoders of the bytes Oracle sends for a value (Go drivers
// spec #209, change 4): each takes a value as go-ora's raw sink hands it
// over and gives the value scoot stages. None of them is given a NULL.
//
// An error here says what is wrong with a value and never shows it: the
// Decoder adds the column and the row.
//
// Scoot runs with asynchronous preemption off (ADR 0009), so a loop that
// calls no function cannot be stopped by the scheduler or the collector.
// A value arrives by a call, so only a loop inside one value matters, and
// only a long value's can run long: UTF-16 text is decoded a piece at a
// time, each piece a call that is not inlined (utf16Piece). Every other
// loop here ends within the 22 bytes of a NUMBER or the 126 digits one can
// print.

import (
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf8"
)

// What a decoder refuses.
var (
	// ErrInfinity is a NUMBER holding one of Oracle's two infinities, which
	// no target type holds.
	ErrInfinity = errors.New("the NUMBER is infinity, which no target type holds")
	// ErrSurrogate is UTF-16 text with half a surrogate pair: no text.
	ErrSurrogate = errors.New("the text holds half a UTF-16 surrogate pair")
	// ErrRegion is a TIMESTAMP WITH TIME ZONE whose time zone is a region
	// name where scoot reads an offset.
	ErrRegion = errors.New("the TIMESTAMP WITH TIME ZONE has a region name for its time zone, where scoot reads only an offset")

	errNumber    = errors.New("the NUMBER is not as Oracle writes one")
	errNumberFit = errors.New("the NUMBER does not fit its column's precision and scale")
	errDate      = errors.New("the date is not as Oracle writes one")
	errZoned     = errors.New("the TIMESTAMP WITH TIME ZONE is not as Oracle writes one")
	errZonedYear = errors.New("the TIMESTAMP WITH TIME ZONE is before year 1")
	errFloat     = errors.New("the binary float is not as Oracle writes one")
	errUTF16     = errors.New("the UTF-16 text has an odd number of bytes")
	errBoolean   = errors.New("the BOOLEAN is not as Oracle writes one")
)

// ---- NUMBER ----

var pow10 = [...]uint64{1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000, 1000000000,
	10000000000, 100000000000, 1000000000000, 10000000000000, 100000000000000, 1000000000000000,
	10000000000000000, 100000000000000000, 1000000000000000000, 10000000000000000000}

// fits10[p] is the most that times 10^p still fits 64 bits with a sign.
var fits10 = func() (fits [len(pow10)]uint64) {
	for p := range fits {
		fits[p] = math.MaxInt64 / pow10[p]
	}
	return fits
}()

// number is a NUMBER taken apart: its base-100 digits as Oracle wrote them,
// the power of 100 the first stands for, and its sign. A zero has no
// digits.
type number struct {
	digits []byte
	exp    int
	neg    bool
}

// digit is the i-th base-100 digit, 0 to 99.
func (n number) digit(i int) uint64 {
	if n.neg {
		return 101 - uint64(n.digits[i])
	}
	return uint64(n.digits[i]) - 1
}

// parseNumber takes a NUMBER apart. A positive one is a byte of exponent
// with the high bit set and then up to twenty digits, each written one
// more than it is; a negative one has the exponent's bits turned over, each
// digit written as 101 less it, and a byte of 102 after fewer than twenty.
func parseNumber(b []byte) (number, error) {
	switch {
	case len(b) == 1 && b[0] == 0x80:
		return number{}, nil
	case len(b) == 1 && b[0] == 0, len(b) == 2 && b[0] == 0xFF && b[1] == 101:
		return number{}, ErrInfinity
	case len(b) < 2 || len(b) > 22:
		return number{}, errNumber
	}
	n := number{digits: b[1:], neg: b[0]&0x80 == 0}
	lo, hi := byte(1), byte(100)
	if n.neg {
		n.exp = int(^b[0]&0x7F) - 65
		if n.digits[len(n.digits)-1] == 102 {
			n.digits = n.digits[:len(n.digits)-1]
		}
		lo, hi = 2, 101
	} else {
		n.exp = int(b[0]&0x7F) - 65
	}
	if len(n.digits) == 0 || len(n.digits) > 20 {
		return number{}, errNumber
	}
	for _, d := range n.digits {
		if d < lo || d > hi {
			return number{}, errNumber
		}
	}
	return n, nil
}

// numberUnits is a NUMBER as a count of units of 10^-scale: the integer a
// NUMBER(p,s) of at most 18 digits is staged as. It refuses a value with
// more decimals than the scale, and one that does not fit 64 bits.
func numberUnits(b []byte, scale int) (int64, error) {
	// Nearly every value is this: at most nine base-100 digits, which fit
	// 64 bits whatever they are, read in one pass. Anything else, and
	// anything not as Oracle writes a NUMBER, is left to the general
	// reading below, which says what is wrong with it.
	if len(b) >= 2 && len(b) <= 10 {
		var m uint64
		var exp int
		digits, neg, plain := b[1:], b[0]&0x80 == 0, true
		if neg {
			exp = int(^b[0]&0x7F) - 65
			if digits[len(digits)-1] == 102 {
				digits = digits[:len(digits)-1]
			}
			for _, d := range digits {
				v := 101 - uint64(d) // wraps past 99 for a byte that is no digit
				plain = plain && v <= 99
				m = m*100 + v
			}
		} else {
			exp = int(b[0]&0x7F) - 65
			for _, d := range digits {
				v := uint64(d) - 1
				plain = plain && v <= 99
				m = m*100 + v
			}
		}
		if p := 2*(exp-len(digits)+1) + scale; plain && len(digits) > 0 && p >= 0 && p <= 19 && m <= fits10[p] {
			m *= pow10[p]
			if neg {
				return -int64(m), nil
			}
			return int64(m), nil
		}
	}
	return numberUnitsOfAny(b, scale)
}

func numberUnitsOfAny(b []byte, scale int) (int64, error) {
	n, err := parseNumber(b)
	if err != nil || n.digits == nil {
		return 0, err
	}
	if len(n.digits) > 10 {
		return 0, errNumberFit
	}
	var m uint64
	for i := range n.digits {
		m = m*100 + n.digit(i)
	}
	// m is the digits as one integer, and the value m * 100^(exp-len+1).
	p := 2*(n.exp-len(n.digits)+1) + scale
	switch {
	case p > 19 || p < -19:
		return 0, errNumberFit
	case p > 0:
		if m > math.MaxInt64/pow10[p] {
			return 0, errNumberFit
		}
		m *= pow10[p]
	case p < 0:
		if m%pow10[-p] != 0 {
			return 0, errNumberFit
		}
		m /= pow10[-p]
	}
	if m > math.MaxInt64 {
		return 0, errNumberFit
	}
	if n.neg {
		return -int64(m), nil
	}
	return int64(m), nil
}

// appendNumber appends a NUMBER as exact decimal text, the text scoot
// stages for a FLOAT and casts for a NUMBER of more than 18 digits or of no
// declared size: no exponent, a zero before a point with nothing else
// before it, and no zero that says nothing. 1.5, 0.05, -42, 100.
func appendNumber(dst, b []byte) ([]byte, error) {
	n, err := parseNumber(b)
	if err != nil {
		return dst, err
	}
	if n.digits == nil {
		return append(dst, '0'), nil
	}
	if n.neg {
		dst = append(dst, '-')
	}
	start := len(dst)
	point := n.exp < 0
	if point {
		dst = append(dst, '0', '.')
		for i := n.exp + 1; i < 0; i++ {
			dst = append(dst, '0', '0')
		}
	}
	for i := range n.digits {
		if n.exp >= 0 && i == n.exp+1 {
			dst = append(dst, '.')
			point = true
		}
		v := n.digit(i)
		dst = append(dst, byte('0'+v/10), byte('0'+v%10))
	}
	for i := len(n.digits); i <= n.exp; i++ {
		dst = append(dst, '0', '0')
	}
	if point {
		for dst[len(dst)-1] == '0' {
			dst = dst[:len(dst)-1]
		}
		if dst[len(dst)-1] == '.' {
			dst = dst[:len(dst)-1]
		}
	}
	// The first digit of a whole part is written in two figures.
	if n.exp >= 0 && dst[start] == '0' {
		dst = append(dst[:start], dst[start+1:]...)
	}
	return dst, nil
}

// ---- DATE and TIMESTAMP ----

// date is the fields of a DATE or a TIMESTAMP as Oracle prints them. The
// bytes are the century and the year of it, each 100 more than it is, the
// month, the day, and the hour, minute and second each one more than it
// is; a timestamp with a fraction has four bytes more, its nanoseconds.
type date struct {
	year, month, day     int
	hour, minute, second int
	nanos                uint32
}

func parseDate(b []byte) (date, error) {
	if len(b) != 7 && len(b) != 11 {
		return date{}, errDate
	}
	d := date{
		year: (int(b[0])-100)*100 + int(b[1]) - 100, month: int(b[2]), day: int(b[3]),
		hour: int(b[4]) - 1, minute: int(b[5]) - 1, second: int(b[6]) - 1,
	}
	if len(b) == 11 {
		d.nanos = binary.BigEndian.Uint32(b[7:])
	}
	if d.year == 0 || d.year < -4712 || d.year > 9999 || d.month < 1 || d.month > 12 || d.day < 1 || d.day > 31 ||
		d.hour < 0 || d.hour > 23 || d.minute < 0 || d.minute > 59 || d.second < 0 || d.second > 59 || d.nanos > 999_999_999 {
		return date{}, errDate
	}
	return d, nil
}

func gregorianLeap(year int) bool { return year%4 == 0 && (year%100 != 0 || year%400 == 0) }

// loadable says whether the date Oracle prints is one a timestamp can
// hold: not a year before 1, and not a 29 February of a year that has one
// in the Julian calendar alone, which are the twelve century years from
// 100 to 1500 that 400 does not divide.
func (d date) loadable() bool {
	return d.year >= 1 && !(d.month == 2 && d.day == 29 && !gregorianLeap(d.year))
}

// micros is the printed fields as microseconds from 1970-01-01 00:00:00,
// the fields read on the calendar DuckDB and SQL Server use, so that the
// timestamp prints as Oracle printed the date. Digits of the second past
// the sixth are cut.
func (d date) micros() int64 {
	seconds := ((civilDays(d.year, d.month, d.day)*24+int64(d.hour))*60+int64(d.minute))*60 + int64(d.second)
	return seconds*1_000_000 + int64(d.nanos/1000)
}

// civilDays is the days from 1970-01-01 to a date of the proleptic
// Gregorian calendar (Howard Hinnant's days_from_civil).
func civilDays(year, month, day int) int64 {
	if month <= 2 {
		year--
	}
	era := year / 400
	if year < 0 {
		era = (year - 399) / 400
	}
	yearOfEra := year - era*400
	dayOfYear := (153*((month+9)%12)+2)/5 + day - 1
	dayOfEra := yearOfEra*365 + yearOfEra/4 - yearOfEra/100 + dayOfYear
	return int64(era)*146097 + int64(dayOfEra) - 719468
}

// appendPrinted appends the date as the check before writing shows one the
// target cannot hold: Oracle's fields with a signed year, the second's six
// digits when they are not zero.
func (d date) appendPrinted(dst []byte) []byte {
	year := d.year
	if year < 0 {
		dst = append(dst, '-')
		year = -year
	}
	dst = appendDigits(dst, year, 4)
	dst = append(dst, '-')
	dst = appendDigits(dst, d.month, 2)
	dst = append(dst, '-')
	dst = appendDigits(dst, d.day, 2)
	dst = append(dst, ' ')
	dst = appendClock(dst, d.hour*3600+d.minute*60+d.second)
	if us := int(d.nanos / 1000); us != 0 {
		dst = append(dst, '.')
		dst = appendDigits(dst, us, 6)
	}
	return dst
}

// appendDigits appends v in exactly n figures.
func appendDigits(dst []byte, v, n int) []byte {
	for i := n - 1; i >= 0; i-- {
		dst = append(dst, byte('0'+v/int(pow10[i])%10))
	}
	return dst
}

// appendClock appends a second of the day as HH:MM:SS.
func appendClock(dst []byte, second int) []byte {
	dst = appendDigits(dst, second/3600, 2)
	dst = append(dst, ':')
	dst = appendDigits(dst, second/60%60, 2)
	dst = append(dst, ':')
	return appendDigits(dst, second%60, 2)
}

// ---- TIMESTAMP WITH TIME ZONE ----

// oracleMonthDays is the days of a month on the calendar Oracle prints:
// the Julian leap years up to 1582, the Gregorian ones after.
func oracleMonthDays(year, month int) int {
	switch month {
	case 4, 6, 9, 11:
		return 30
	case 2:
		if (year <= 1582 && year%4 == 0) || (year > 1582 && gregorianLeap(year)) {
			return 29
		}
		return 28
	}
	return 31
}

// appendZoned appends a TIMESTAMP WITH TIME ZONE as scoot lands one: the
// wall clock at the value's own offset as Oracle prints it, the second's
// nine digits when they are not zero, and the offset.
// 2020-01-02 03:04:05.123456000+05:00.
//
// The value is a timestamp's eleven bytes and two of time zone. The high
// bit of the first of the two says they name a region, which is refused.
// Otherwise they are the offset's hours, 20 more than they are, and its
// minutes, 60 more. The next bit says the fields are already the wall clock
// at that offset, which is how release 21 sends a fetch; without it they
// are UTC, and the offset is added here.
func appendZoned(dst, b []byte) ([]byte, error) {
	if len(b) != 13 {
		return dst, errZoned
	}
	if b[11]&0x80 != 0 {
		return dst, ErrRegion
	}
	d, err := parseDate(b[:11])
	if err != nil {
		return dst, errZoned
	}
	if d.year < 1 {
		return dst, errZonedYear
	}
	offset := (int(b[11]&0x3F)-20)*60 + int(b[12]) - 60
	if offset < -15*60 || offset > 15*60 {
		return dst, errZoned
	}
	second := d.hour*3600 + d.minute*60 + d.second
	if b[11]&0x40 == 0 {
		second += offset * 60
	}
	// At most a day either way. The day after 1582-10-04 is 1582-10-15.
	if second < 0 {
		second += 86400
		d.day--
		if d.year == 1582 && d.month == 10 && d.day == 14 {
			d.day = 4
		}
		if d.day < 1 {
			if d.month--; d.month < 1 {
				d.month, d.year = 12, d.year-1
			}
			d.day = oracleMonthDays(d.year, d.month)
		}
		if d.year < 1 {
			return dst, errZonedYear
		}
	} else if second >= 86400 {
		second -= 86400
		d.day++
		if d.year == 1582 && d.month == 10 && d.day == 5 {
			d.day = 15
		}
		if d.day > oracleMonthDays(d.year, d.month) {
			d.day = 1
			if d.month++; d.month > 12 {
				d.month, d.year = 1, d.year+1
			}
		}
	}
	dst = appendDigits(dst, d.year, 4)
	dst = append(dst, '-')
	dst = appendDigits(dst, d.month, 2)
	dst = append(dst, '-')
	dst = appendDigits(dst, d.day, 2)
	dst = append(dst, ' ')
	dst = appendClock(dst, second)
	if d.nanos != 0 {
		dst = append(dst, '.')
		dst = appendDigits(dst, int(d.nanos), 9)
	}
	sign := byte('+')
	if offset < 0 {
		sign, offset = '-', -offset
	}
	dst = append(dst, sign)
	dst = appendDigits(dst, offset/60, 2)
	dst = append(dst, ':')
	return appendDigits(dst, offset%60, 2), nil
}

// ---- BINARY_FLOAT and BINARY_DOUBLE ----

// Oracle sends an IEEE value so that its bytes sort as its values do: the
// sign bit turned over for a positive value, every bit for a negative one.

func binaryFloat(b []byte) (float32, error) {
	if len(b) != 4 {
		return 0, errFloat
	}
	u := binary.BigEndian.Uint32(b)
	if u&(1<<31) != 0 {
		u &^= 1 << 31
	} else {
		u = ^u
	}
	return math.Float32frombits(u), nil
}

func binaryDouble(b []byte) (float64, error) {
	if len(b) != 8 {
		return 0, errFloat
	}
	u := binary.BigEndian.Uint64(b)
	if u&(1<<63) != 0 {
		u &^= 1 << 63
	} else {
		u = ^u
	}
	return math.Float64frombits(u), nil
}

// ---- UTF-16 ----

// utf16PieceBytes is how much UTF-16 text is decoded without a function
// call (see the top of this file).
const utf16PieceBytes = 4 << 10

// utf16Text is big-endian UTF-16, which is how the national character set
// and every CLOB arrive, as a string. Half a surrogate pair is refused, as
// the read it replaces refused it: go-ora's own converter would put U+FFFD
// in its place.
func utf16Text(b []byte) (string, error) {
	if len(b)%2 != 0 {
		return "", errUTF16
	}
	// Most text is a byte a character; append grows it for the rest.
	out := make([]byte, 0, len(b)/2+8)
	for len(b) > 0 {
		n := min(len(b), utf16PieceBytes)
		var used int
		var err error
		if out, used, err = utf16Piece(out, b[:n], n == len(b)); err != nil {
			return "", err
		}
		b = b[used:]
	}
	return string(out), nil
}

// utf16Piece decodes a piece of UTF-16 text and says how much of it it
// took: a pair cut in two by the end of a piece that is not the last is
// left for the next. It is not inlined, so that each piece is a function
// call.
//
//go:noinline
func utf16Piece(dst, b []byte, last bool) ([]byte, int, error) {
	i := 0
	for ; i < len(b); i += 2 {
		r := rune(b[i])<<8 | rune(b[i+1])
		switch {
		case r >= 0xD800 && r <= 0xDBFF:
			if i+3 >= len(b) {
				if last {
					return dst, i, ErrSurrogate
				}
				return dst, i, nil
			}
			low := rune(b[i+2])<<8 | rune(b[i+3])
			if low < 0xDC00 || low > 0xDFFF {
				return dst, i, ErrSurrogate
			}
			r = 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
			i += 2
		case r >= 0xDC00 && r <= 0xDFFF:
			return dst, i, ErrSurrogate
		}
		dst = utf8.AppendRune(dst, r)
	}
	return dst, i, nil
}
