package mssql

// Scoot's own decoders of the bytes SQL Server sends for a value (Go drivers
// spec #209, change 6): each takes a value as go-mssqldb's raw row sink
// hands it over, in the layout of [MS-TDS] 2.2.5.5, and gives the value
// scoot stages. None of them is given a NULL.
//
// An error here says what is wrong with a value and never shows it: the
// Decoder adds the column and the row.
//
// Scoot runs with asynchronous preemption off (ADR 0009), so a loop that
// calls no function cannot be stopped by the scheduler or the collector. A
// value arrives by a call, so only a loop inside one value matters, and only
// a long value's can run long: text is decoded a piece at a time, each
// piece a call that is not inlined (ucs2Piece), and a long value's pieces
// go straight into its string (Decoder.longUCS2). Every
// other loop here ends within the 17 bytes of a decimal or the 36
// characters of a uniqueidentifier.

import (
	"encoding/binary"
	"errors"
	"math"
	"math/big"
	"unicode/utf8"
)

// What a decoder refuses.
var (
	errLength  = errors.New("the value is not of a length SQL Server sends for its type")
	errDecimal = errors.New("the number does not fit its column's precision")
	errTime    = errors.New("the time is past the end of its day")
	errDate    = errors.New("the date is past the year 9999")
)

// ---- integers and floats ----

func readInt1(b []byte) (int64, error) {
	if len(b) != 1 {
		return 0, errLength
	}
	return int64(b[0]), nil
}

func readInt2(b []byte) (int64, error) {
	if len(b) != 2 {
		return 0, errLength
	}
	return int64(int16(binary.LittleEndian.Uint16(b))), nil
}

func readInt4(b []byte) (int64, error) {
	if len(b) != 4 {
		return 0, errLength
	}
	return int64(int32(binary.LittleEndian.Uint32(b))), nil
}

func readInt8(b []byte) (int64, error) {
	if len(b) != 8 {
		return 0, errLength
	}
	return int64(binary.LittleEndian.Uint64(b)), nil
}

// float4 is a real. Every real is a double exactly, so the stage's cast back
// to four bytes gives the value that was sent.
func float4(b []byte) (float64, error) {
	if len(b) != 4 {
		return 0, errLength
	}
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(b))), nil
}

func float8(b []byte) (float64, error) {
	if len(b) != 8 {
		return 0, errLength
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b)), nil
}

// ---- exact numbers ----

// money8 is a money as a count of ten-thousandths: the high four bytes come
// first, each half little-endian.
func money8(b []byte) (int64, error) {
	if len(b) != 8 {
		return 0, errLength
	}
	return int64(int32(binary.LittleEndian.Uint32(b)))<<32 | int64(binary.LittleEndian.Uint32(b[4:])), nil
}

// The largest magnitude of a decimal, 10^38, as two halves.
const (
	tenTo38High = 0x4B3B4CA85A86C47A
	tenTo38Low  = 0x098A224000000000
)

// decimal takes apart a decimal or numeric: a sign byte, 1 for a number that
// is not negative, then the count of its smallest units in 4, 8, 12 or 16
// bytes, little-endian.
func decimal(b []byte) (low, high uint64, negative bool, err error) {
	n := len(b) - 1
	if n != 4 && n != 8 && n != 12 && n != 16 {
		return 0, 0, false, errLength
	}
	var w [16]byte
	copy(w[:], b[1:])
	low, high = binary.LittleEndian.Uint64(w[:8]), binary.LittleEndian.Uint64(w[8:])
	if high > tenTo38High || high == tenTo38High && low >= tenTo38Low {
		return 0, 0, false, errDecimal
	}
	return low, high, b[0] == 0, nil
}

// wide is a count that does not fit 64 bits.
func wide(low, high uint64, negative bool) *big.Int {
	v := new(big.Int).SetUint64(high)
	v.Lsh(v, 64).Or(v, new(big.Int).SetUint64(low))
	if negative {
		v.Neg(v)
	}
	return v
}

// ---- dates and times ----

// Microseconds and days: a day's, and the days from the two days SQL Server
// counts from to the one DuckDB counts from.
const (
	microsADay     = 86400e6
	daysTo1970     = 719162 // from 0001-01-01
	daysFrom1900   = 25567  // from 1900-01-01
	lastDay        = 3652058
	ticksADay      = 300 * 86400 // a datetime's time is in 300ths of a second
	smallDayOfMins = 1440
)

var unitsASecond = [...]int64{1, 10, 100, 1000, 10000, 100000, 1000000, 10000000}

// timeBytes is how many bytes a time of this many fractional digits takes.
func timeBytes(scale int) int {
	switch {
	case scale <= 2:
		return 3
	case scale <= 4:
		return 4
	}
	return 5
}

// dayTime is a time of day in microseconds, sent as a count of 10^-scale
// seconds. A seventh digit is cut, not rounded, as the read this replaces
// cut it.
func dayTime(b []byte, scale int) (int64, error) {
	var w [8]byte
	copy(w[:], b)
	units := int64(binary.LittleEndian.Uint64(w[:]))
	if units >= 86400*unitsASecond[scale] {
		return 0, errTime
	}
	if scale == 7 {
		return units / 10, nil
	}
	return units * unitsASecond[6-scale], nil
}

// days is a date as microseconds since 1970: three bytes of days since
// 0001-01-01.
func days(b []byte) (int64, error) {
	d := int64(b[0]) | int64(b[1])<<8 | int64(b[2])<<16
	if d > lastDay {
		return 0, errDate
	}
	return (d - daysTo1970) * microsADay, nil
}

func date(b []byte) (int64, error) {
	if len(b) != 3 {
		return 0, errLength
	}
	return days(b)
}

// timeOfDay is a time, as that time on 1970-01-01.
func timeOfDay(b []byte, scale int) (int64, error) {
	if len(b) != timeBytes(scale) {
		return 0, errLength
	}
	return dayTime(b, scale)
}

// datetime2 is the time, then the date.
func datetime2(b []byte, scale int) (int64, error) {
	n := timeBytes(scale)
	if len(b) != n+3 {
		return 0, errLength
	}
	t, err := dayTime(b[:n], scale)
	if err != nil {
		return 0, err
	}
	d, err := days(b[n:])
	return d + t, err
}

// datetimeoffset is a datetime2 in UTC, then the offset it was written at
// in minutes. The instant is the value; the offset is not kept.
func datetimeoffset(b []byte, scale int) (int64, error) {
	if len(b) != timeBytes(scale)+5 {
		return 0, errLength
	}
	return datetime2(b[:len(b)-2], scale)
}

// datetime is the days since 1900-01-01, signed, then the time in 300ths of
// a second. A 300th is cut to microseconds, not rounded, as the read this
// replaces cut it.
func datetime(b []byte) (int64, error) {
	if len(b) != 8 {
		return 0, errLength
	}
	d, ticks := int64(int32(binary.LittleEndian.Uint32(b))), int64(binary.LittleEndian.Uint32(b[4:]))
	if ticks >= ticksADay {
		return 0, errTime
	}
	return (d-daysFrom1900)*microsADay + ticks*10000/3, nil
}

// smalldatetime is the days since 1900-01-01, then the minutes of the day.
func smalldatetime(b []byte) (int64, error) {
	if len(b) != 4 {
		return 0, errLength
	}
	d, minutes := int64(binary.LittleEndian.Uint16(b)), int64(binary.LittleEndian.Uint16(b[2:]))
	if minutes >= smallDayOfMins {
		return 0, errTime
	}
	return (d-daysFrom1900)*microsADay + minutes*60e6, nil
}

// ---- uniqueidentifier ----

const hexDigits = "0123456789abcdef"

// guidOrder is where in a uniqueidentifier's 16 bytes each byte of its text
// is: the first three groups are sent little-endian.
var guidOrder = [16]int{3, 2, 1, 0, 5, 4, 7, 6, 8, 9, 10, 11, 12, 13, 14, 15}

// appendGUID writes a uniqueidentifier as SQL Server and DuckDB print one.
func appendGUID(dst, b []byte) ([]byte, error) {
	if len(b) != 16 {
		return dst, errLength
	}
	for i, at := range guidOrder {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			dst = append(dst, '-')
		}
		dst = append(dst, hexDigits[b[at]>>4], hexDigits[b[at]&0xf])
	}
	return dst, nil
}

// ---- text ----

// pieceBytes is how much text is decoded without a function call
// (see the top of this file). It is even: a piece of UCS-2 ends between two
// code units.
const pieceBytes = 4 << 10

// appendUCS2 appends, as UTF-8, text sent as little-endian UTF-16: nchar,
// nvarchar, ntext and xml. Half a surrogate pair becomes U+FFFD, as the read
// this replaces made it; SQL Server stores one without complaint.
func appendUCS2(dst, b []byte) ([]byte, error) {
	if len(b)%2 != 0 {
		return dst, errLength
	}
	for len(b) > 0 {
		n := min(len(b), pieceBytes)
		var used int
		dst, used = ucs2Piece(dst, b[:n], n == len(b))
		b = b[used:]
	}
	return dst, nil
}

// ucs2Piece decodes a piece of the text and says how much of it it took: a
// pair cut in two by the end of a piece that is not the last is left for the
// next. It is not inlined, so that each piece is a function call.
//
//go:noinline
func ucs2Piece(dst, b []byte, last bool) ([]byte, int) {
	i := 0
	for ; i < len(b); i += 2 {
		r := rune(b[i]) | rune(b[i+1])<<8
		if r < 0x80 {
			dst = append(dst, byte(r))
			continue
		}
		switch {
		case r >= 0xD800 && r <= 0xDBFF:
			if i+3 >= len(b) && !last {
				return dst, i
			}
			low := rune(0)
			if i+3 < len(b) {
				low = rune(b[i+2]) | rune(b[i+3])<<8
			}
			if low < 0xDC00 || low > 0xDFFF {
				r = utf8.RuneError
				break
			}
			r = 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
			i += 2
		case r >= 0xDC00 && r <= 0xDFFF:
			r = utf8.RuneError
		}
		dst = utf8.AppendRune(dst, r)
	}
	return dst, i
}
