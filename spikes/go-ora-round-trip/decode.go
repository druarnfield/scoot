package main

// Scoot's own decoders for the bytes the go-ora copy's raw sink hands over
// (ticket #192). numberDigits, numberScaled, dateMicros and datePrinted
// began as the copies in spikes/read-rate/rawbytes.go (ticket #188); what
// that spike left out is added here. Throwaway, as the rest is.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

var pow10 = [...]int64{1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000, 1000000000,
	10000000000, 100000000000, 1000000000000, 10000000000000, 100000000000000, 1000000000000000,
	10000000000000000, 100000000000000000, 1000000000000000000}

// errInfinity is a NUMBER holding one of Oracle's two infinities, which no
// target type holds.
var errInfinity = errors.New("a NUMBER that is infinity")

// numberDigits is an Oracle NUMBER's base-100 digits and sign, and the
// power of 100 its first digit stands for. A zero has no digits.
func numberDigits(b []byte) (digits []byte, exp int, neg bool, err error) {
	if len(b) == 1 && b[0] == 0x80 {
		return nil, 0, false, nil
	}
	if (len(b) == 1 && b[0] == 0) || (len(b) == 2 && b[0] == 255 && b[1] == 101) {
		return nil, 0, false, fmt.Errorf("%w: %x", errInfinity, b)
	}
	if len(b) < 2 || len(b) > 22 {
		return nil, 0, false, fmt.Errorf("a NUMBER of %d bytes: %x", len(b), b)
	}
	neg = b[0]&0x80 == 0
	digits = b[1:]
	if neg {
		exp = int(^b[0]&0x7F) - 65
		if digits[len(digits)-1] == 102 {
			digits = digits[:len(digits)-1]
		}
	} else {
		exp = int(b[0]&0x7F) - 65
	}
	for _, d := range digits {
		if (neg && (d < 2 || d > 101)) || (!neg && (d < 1 || d > 100)) {
			return nil, 0, false, fmt.Errorf("a NUMBER with a digit out of range: %x", b)
		}
	}
	if len(digits) == 0 || len(digits) > 20 {
		return nil, 0, false, fmt.Errorf("a NUMBER of %d digits: %x", len(digits), b)
	}
	return digits, exp, neg, nil
}

func digit(d byte, neg bool) int64 {
	if neg {
		return 101 - int64(d)
	}
	return int64(d) - 1
}

// numberScaled is a NUMBER times 10^scale as an int64. It fails when the
// value has more decimals than scale or does not fit.
func numberScaled(b []byte, scale int) (int64, error) {
	digits, exp, neg, err := numberDigits(b)
	if err != nil || digits == nil {
		return 0, err
	}
	if len(digits) > 10 {
		return 0, fmt.Errorf("a NUMBER of more than 20 digits where 18 were expected: %x", b)
	}
	var m uint64
	for _, d := range digits {
		m = m*100 + uint64(digit(d, neg))
	}
	// m is the digits as one integer: the value is m * 100^(exp-len+1).
	p := 2*(exp-len(digits)+1) + scale
	switch {
	case p > 18:
		return 0, fmt.Errorf("a NUMBER too large for an int64: %x", b)
	case p > 0:
		if m > uint64(math.MaxInt64)/uint64(pow10[p]) {
			return 0, fmt.Errorf("a NUMBER too large for an int64: %x", b)
		}
		m *= uint64(pow10[p])
	case p < -19:
		return 0, fmt.Errorf("a NUMBER with more than %d decimals: %x", scale, b)
	case p < 0:
		var div uint64
		if -p < 19 {
			div = uint64(pow10[-p])
		} else {
			div = uint64(pow10[18]) * 10
		}
		if m%div != 0 {
			return 0, fmt.Errorf("a NUMBER with more than %d decimals: %x", scale, b)
		}
		m /= div
	}
	if m > math.MaxInt64 {
		return 0, fmt.Errorf("a NUMBER too large for an int64: %x", b)
	}
	if neg {
		return -int64(m), nil
	}
	return int64(m), nil
}

// numberText appends a NUMBER as plain decimal text with no exponent, no
// zero before a whole part and none after the last decimal: 1.5, 0.05,
// -42, 100.
func numberText(dst, b []byte) ([]byte, error) {
	digits, exp, neg, err := numberDigits(b)
	if err != nil {
		return dst, err
	}
	if digits == nil {
		return append(dst, '0'), nil
	}
	if neg {
		dst = append(dst, '-')
	}
	start := len(dst)
	if exp < 0 {
		dst = append(dst, '0', '.')
		for i := exp + 1; i < 0; i++ {
			dst = append(dst, '0', '0')
		}
	}
	point := exp < 0
	for i, d := range digits {
		if exp >= 0 && i == exp+1 {
			dst = append(dst, '.')
			point = true
		}
		v := digit(d, neg)
		dst = append(dst, byte('0'+v/10), byte('0'+v%10))
	}
	for i := len(digits); i <= exp; i++ {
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
	if exp >= 0 && dst[start] == '0' {
		dst = append(dst[:start], dst[start+1:]...)
	}
	return dst, nil
}

func gregorianLeap(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

// dateMicros is Oracle's DATE or TIMESTAMP bytes as microseconds from
// 1970-01-01 on the calendar Oracle prints, which is the proleptic Gregorian
// one from 1582-10-15. Digits past the sixth are cut. ok is false for a
// value a timestamp column cannot hold as printed: a year before 1, or a 29
// February of a year that has none in the Gregorian calendar.
func dateMicros(b []byte) (us int64, ok bool, err error) {
	if len(b) != 7 && len(b) != 11 {
		return 0, false, fmt.Errorf("a date of %d bytes: %x", len(b), b)
	}
	y := (int(b[0])-100)*100 + int(b[1]) - 100
	mo, d := int(b[2]), int(b[3])
	if mo < 1 || mo > 12 || d < 1 || d > 31 || b[4] < 1 || b[4] > 24 || b[5] < 1 || b[5] > 60 || b[6] < 1 || b[6] > 60 {
		return 0, false, fmt.Errorf("a date with a field out of range: %x", b)
	}
	if y < 1 || (mo == 2 && d == 29 && !gregorianLeap(y)) {
		return 0, false, nil
	}
	us = ((civilDays(y, mo, d)*24+int64(b[4])-1)*60+int64(b[5])-1)*60 + int64(b[6]) - 1
	us *= 1_000_000
	if len(b) == 11 {
		us += int64(binary.BigEndian.Uint32(b[7:11]) / 1000)
	}
	return us, true, nil
}

// civilDays is days from 1970-01-01 on the proleptic Gregorian calendar,
// after Howard Hinnant.
func civilDays(y, mo, d int) int64 {
	if mo <= 2 {
		y--
	}
	era := y / 400
	if y < 0 {
		era = (y - 399) / 400
	}
	yoe := y - era*400
	mp := (mo + 9) % 12
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return int64(era*146097+doe) - 719468
}

// datePrinted is the bytes as TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS') prints
// a DATE, and with '.FF9' a timestamp, which sends no fraction bytes when
// its fraction is zero.
func datePrinted(b []byte, timestamp bool) string {
	y := (int(b[0])-100)*100 + int(b[1]) - 100
	sign := " "
	if y < 0 {
		sign, y = "-", -y
	}
	s := fmt.Sprintf("%s%04d-%02d-%02d %02d:%02d:%02d", sign, y, b[2], b[3], b[4]-1, b[5]-1, b[6]-1)
	if timestamp {
		var nanos uint32
		if len(b) >= 11 {
			nanos = binary.BigEndian.Uint32(b[7:11])
		}
		s += fmt.Sprintf(".%09d", nanos)
	}
	return s
}

// errRegion is a TIMESTAMP WITH TIME ZONE whose zone is a region name.
var errRegion = errors.New("a TIMESTAMP WITH TIME ZONE whose time zone is a region name")

// oracleMonthDays is the days of a month on the calendar Oracle prints:
// Julian leap years up to 1582, Gregorian after.
func oracleMonthDays(y, mo int) int {
	switch mo {
	case 4, 6, 9, 11:
		return 30
	case 2:
		if (y <= 1582 && y%4 == 0) || (y > 1582 && gregorianLeap(y)) {
			return 29
		}
		return 28
	}
	return 31
}

// zonedText is a TIMESTAMP WITH TIME ZONE as scoot lands it today: the wall
// clock at the value's own offset, nine digits when the fraction is not
// zero, then the offset.
func zonedText(b []byte) (string, error) {
	if len(b) != 13 {
		return "", fmt.Errorf("a TIMESTAMP WITH TIME ZONE of %d bytes: %x", len(b), b)
	}
	if b[11]&0x80 != 0 {
		return "", fmt.Errorf("%w: %x", errRegion, b)
	}
	y := (int(b[0])-100)*100 + int(b[1]) - 100
	mo, d := int(b[2]), int(b[3])
	if y < 1 {
		return "", fmt.Errorf("a TIMESTAMP WITH TIME ZONE before year 1: %x", b)
	}
	// The seventh bit of the offset's hour says the fields are already the
	// wall clock at that offset, which is how a fetch sends them; without it
	// they are UTC, which is how a block stores them.
	offH, offM := int(b[11]&0x3F)-20, int(b[12])-60
	secs := (int(b[4])-1)*3600 + (int(b[5])-1)*60 + int(b[6]) - 1
	if b[11]&0x40 == 0 {
		secs += offH*3600 + offM*60
	}
	for secs < 0 {
		secs += 86400
		d--
		if y == 1582 && mo == 10 && d == 14 {
			d = 4
		}
		if d < 1 {
			mo--
			if mo < 1 {
				mo, y = 12, y-1
			}
			d = oracleMonthDays(y, mo)
		}
	}
	for secs >= 86400 {
		secs -= 86400
		d++
		if y == 1582 && mo == 10 && d == 5 {
			d = 15
		}
		if d > oracleMonthDays(y, mo) {
			d = 1
			mo++
			if mo > 12 {
				mo, y = 1, y+1
			}
		}
	}
	s := fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", y, mo, d, secs/3600, secs/60%60, secs%60)
	if nanos := binary.BigEndian.Uint32(b[7:11]); nanos != 0 {
		s += fmt.Sprintf(".%09d", nanos)
	}
	sign := '+'
	if offH < 0 || offM < 0 {
		sign, offH, offM = '-', -offH, -offM
	}
	return s + fmt.Sprintf("%c%02d:%02d", sign, offH, offM), nil
}

// binaryFloat and binaryDouble undo Oracle's sortable form of an IEEE value:
// the sign bit flipped for a positive value, every bit for a negative one.
func binaryFloat(b []byte) (float32, error) {
	if len(b) != 4 {
		return 0, fmt.Errorf("a BINARY_FLOAT of %d bytes: %x", len(b), b)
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
		return 0, fmt.Errorf("a BINARY_DOUBLE of %d bytes: %x", len(b), b)
	}
	u := binary.BigEndian.Uint64(b)
	if u&(1<<63) != 0 {
		u &^= 1 << 63
	} else {
		u = ^u
	}
	return math.Float64frombits(u), nil
}

// errSurrogate is UTF-16 text with half a surrogate pair, which today's read
// refuses.
var errSurrogate = errors.New("UTF-16 text with an unpaired surrogate")

// utf16Text is big-endian UTF-16, which is how the national character set
// and every CLOB arrive, as UTF-8.
func utf16Text(b []byte) (string, error) {
	if len(b)%2 != 0 {
		return "", fmt.Errorf("UTF-16 text of %d bytes", len(b))
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i += 2 {
		r := rune(b[i])<<8 | rune(b[i+1])
		switch {
		case r >= 0xD800 && r <= 0xDBFF:
			if i+3 >= len(b) {
				return "", errSurrogate
			}
			lo := rune(b[i+2])<<8 | rune(b[i+3])
			if lo < 0xDC00 || lo > 0xDFFF {
				return "", errSurrogate
			}
			r = 0x10000 + (r-0xD800)<<10 + (lo - 0xDC00)
			i += 2
		case r >= 0xDC00 && r <= 0xDFFF:
			return "", errSurrogate
		}
		out = utf8.AppendRune(out, r)
	}
	return string(out), nil
}
