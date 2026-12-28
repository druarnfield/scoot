package conversion

import (
	"bytes"
	"math/bits"
	"strconv"

	"github.com/druarnfield/scoot/internal/numshown"
)

// The stored value of a workbook's cell (ADR 0026). A cell of text is read by
// the rules of text, the same ones a CSV field is read by, and lands trimmed.
// A stored number, a boolean, an error, a strict workbook's date and a
// formula with no saved value each have rules of their own here, which end,
// as text's do, in the functions that land a value.

// Kind is what a cell holds.
type Kind uint8

const (
	// Text is a cell of text, empty text included.
	Text Kind = iota
	// Number is a stored number, as the workbook writes it: a date, a time
	// and a duration are stored numbers too.
	Number
	// Boolean holds 1 or 0.
	Boolean
	// Error is an error cell: its text is the error, as #N/A is.
	Error
	// ISODate is the date cell of a strict Open XML workbook, which holds
	// ISO text.
	ISODate
	// NoSavedValue is a formula that was never calculated.
	NoSavedValue
)

// Stored is one cell's stored value.
type Stored struct {
	Kind Kind
	// Raw is the value as the workbook holds it. Nothing of it is kept.
	Raw []byte
	// Elapsed says a number cell's number format is a time format (h, m, s
	// or [h], and no day or year): its number is a stored duration.
	Elapsed bool
	// Format is the number format of a cell that holds a number or a strict
	// workbook's date, under which a text column loads it as shown (ADR
	// 0029). Nil is General.
	Format *numshown.Format
}

// Dates1904 says which date system the workbook that follows counts its
// dates in: from 1904 when on, and from 1900 otherwise.
func (c *Column) Dates1904(on bool) { c.date1904 = on }

// Cell appends one cell that is there. A cell that is not there is Absent.
func (c *Column) Cell(v Stored, at Place) {
	held := text{raw: v.Raw, kind: v.Kind}
	if v.Kind == Boolean {
		held.raw = shownBool(v.Raw)
	}
	c.settle(c.addStored(v), held, at)
}

// addStored appends a cell's value when it fits and nothing when it does
// not. A null word is matched before anything else: text, a boolean and an
// error as shown, and a stored number by its plain digits.
func (c *Column) addStored(v Stored) why {
	switch v.Kind {
	case Text:
		return c.addText(v.Raw, false)
	case NoSavedValue:
		return whyNoSavedValue
	case Error:
		if matches(c.nulls, trimmed(v.Raw)) {
			return isNullWord
		}
		return whyErrorCell
	case Boolean:
		return c.addBool(v.Raw)
	case ISODate:
		return c.addISODate(v)
	}
	var n num
	if !parseStored(v.Raw, &n) {
		return whyStoredNotNumber
	}
	return c.addNumber(&n, v)
}

func shownBool(raw []byte) []byte {
	if len(raw) == 1 && raw[0] == '1' {
		return []byte("TRUE")
	}
	return []byte("FALSE")
}

// addBool appends a boolean cell, which fits bit and text only.
func (c *Column) addBool(raw []byte) why {
	shown := shownBool(raw)
	if matches(c.nulls, shown) {
		return isNullWord
	}
	switch c.fam {
	case famBit:
		return c.putBool(shown[0] == 'T')
	case famText:
		return c.landText(shown)
	}
	return whyBoolCell
}

// addISODate appends a strict workbook's date cell: a date or a time column
// takes its text, and a number column the serial the same cell holds when
// the workbook is saved the usual way.
func (c *Column) addISODate(v Stored) why {
	var m moment
	if w := parseISO(trimmed(v.Raw), &m); w != fits {
		return w
	}
	// A stored date and time is rounded to the millisecond, as a serial is.
	m.us = (m.us + 500) / 1000 * 1000
	if m.us == dayMicros && m.hasDate {
		m.days, m.us = m.days+1, 0
	}
	switch c.fam {
	case famDate, famStamp, famTime:
		return c.landMoment(&m)
	case famUUID:
		return whyNotUUID
	case famBit:
		return whyDateCell
	}
	serial := float64(m.us) / dayMicros
	if m.hasDate {
		switch day := m.days - base1900; {
		case c.date1904:
			serial += float64(m.days - base1904)
		case day <= 60:
			serial += float64(day - 1)
		default:
			serial += float64(day)
		}
	}
	if c.fam == famText {
		// A text column loads the date as its cell shows it: the serial
		// the same cell holds when the workbook is saved the usual way,
		// under the cell's number format.
		return c.landShown(serial, v.Format)
	}
	var n num
	if !parseStored(strconv.AppendFloat(c.scratch[:0], serial, 'g', 15, 64), &n) {
		return whyStoredNotNumber
	}
	return c.addNumber(&n, Stored{})
}

// addNumber appends a stored number, already rounded to 15 significant
// digits. v is its cell.
func (c *Column) addNumber(n *num, v Stored) why {
	digits, plain := n.plain(c.scratch[:0])
	if plain && matches(c.nulls, digits) {
		return isNullWord
	}
	switch c.fam {
	case famText:
		// The null word was matched against the stored digits, and never
		// is against the number as shown (ADR 0026).
		return c.landShown(n.float(), v.Format)
	case famUUID:
		return whyNotUUID
	case famBit:
		return c.landStoredBit(n, digits, plain)
	case famDate, famStamp, famTime:
		return c.landStoredDate(n)
	}
	if c.durUnit != 0 {
		if !v.Elapsed {
			return whyNotElapsed
		}
		days, ms, w := serialParts(n)
		if w != fits {
			return whyRange
		}
		return c.landDuration((days*dayMillis+ms)*1000, n.neg)
	}
	if c.fam == famFloat {
		return c.landFloat(n)
	}
	// A cell holds 15 digits: a longer number was changed when it was typed.
	if n.lo != 0 && int(n.exp)+len(strconv.AppendUint(c.scratch[:0], n.lo, 10)) > 15 {
		return whyTooManyDigits
	}
	return c.landNumber(n)
}

// landStoredBit lands a stored number in a bit column: 1 or 0 and nothing
// else, or, where yes and no are declared, whichever list holds its digits.
func (c *Column) landStoredBit(n *num, digits []byte, plain bool) why {
	if c.keys.Yes != nil {
		switch {
		case plain && matches(c.yes, digits):
			return c.putBool(true)
		case plain && matches(c.no, digits):
			return c.putBool(false)
		}
		return whyNotYesNo
	}
	switch {
	case n.lo == 0:
		return c.putBool(false)
	case plain && len(digits) == 1 && digits[0] == '1':
		return c.putBool(true)
	}
	return whyNotOneOrZero
}

// parseStored reads a number as a workbook's XML writes it, rounded to 15
// significant digits, half away from zero, on the digits as written. It
// fills n, which is zero.
func parseStored(b []byte, n *num) bool {
	i := 0
	if len(b) > 0 && (b[0] == '-' || b[0] == '+') {
		n.neg = b[0] == '-'
		i++
	}
	var m uint64
	sig, exp, digits, up := 0, 0, 0, false
	point := false
	for ; i < len(b); i++ {
		d := b[i] - '0'
		if d > 9 {
			if b[i] == '.' && !point {
				point = true
				continue
			}
			break
		}
		digits++
		if sig < 15 {
			m = m*10 + uint64(d)
			if m != 0 {
				sig++
			}
			if point {
				exp--
			}
			continue
		}
		if sig == 15 {
			up = d >= 5
			sig++
		}
		if !point {
			exp++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(b) {
		e, ok := exponent(b[i:])
		if !ok {
			return false
		}
		exp += e
	}
	if up {
		m++
	}
	if m == 0 {
		exp, n.neg = 0, false
	}
	if exp > 400 || exp < -400 {
		return false
	}
	n.lo, n.exp = m, int32(exp)
	return true
}

// plain appends a stored number with its sign, its point where it stands and
// no exponent: the digits a null word is matched against. ok is false for a
// number too long to be written so.
func (n *num) plain(b []byte) (_ []byte, ok bool) {
	if n.exp > 20 || n.exp < -20 {
		return b, false
	}
	exp, m := int(n.exp), n.lo
	for ; exp < 0 && m%10 == 0; exp++ {
		m /= 10
	}
	if n.neg {
		b = append(b, '-')
	}
	start := len(b)
	b = strconv.AppendUint(b, m, 10)
	for ; exp > 0; exp-- {
		b = append(b, '0')
	}
	if exp < 0 {
		for len(b)-start <= -exp {
			b = append(b, 0)
			copy(b[start+1:], b[start:])
			b[start] = '0'
		}
		at := len(b) + exp
		b = append(b, 0)
		copy(b[at+1:], b[at:])
		b[at] = '.'
	}
	return b, true
}

const (
	dayMillis = 86_400_000
	// Days since 1970-01-01.
	base1900 = -25569 // serial 0 as every date from 1 March 1900 has it: 1899-12-30
	base1904 = -24107 // 1904-01-01
)

// serialParts splits a serial's magnitude into days and milliseconds,
// rounded to the nearest millisecond.
func serialParts(n *num) (days, ms int64, w why) {
	m := n.lo
	if m == 0 {
		return 0, 0, fits
	}
	if n.exp >= 0 {
		if n.exp > 9 || m > 1_000_000_000 || m*pow10[n.exp] > 1_000_000_000 {
			return 0, 0, whyRange
		}
		return int64(m * pow10[n.exp]), 0, fits
	}
	k := -n.exp
	if k > 38 {
		return 0, 0, fits
	}
	if k > 19 {
		m, k = m/pow10[k-19], 19 // what goes is under 1e-11 of a millisecond
	}
	p := pow10[k]
	day := m / p
	if day > 1_000_000_000 {
		return 0, 0, whyRange
	}
	rem := m - day*p
	if rem == 0 {
		return int64(day), 0, fits
	}
	hi, lo := bits.Mul64(rem, dayMillis)
	lo, carry := bits.Add64(lo, p/2, 0)
	q, _ := bits.Div64(hi+carry, lo, p)
	if q == dayMillis {
		return int64(day) + 1, 0, fits
	}
	return int64(day), int64(q), fits
}

// serial reads a stored number as a date serial in the workbook's date
// system, or as a time of day in a time column.
func (c *Column) serial(n *num, m *moment) why {
	if n.neg {
		return whySerialNegative
	}
	days, ms, w := serialParts(n)
	if w != fits {
		return whySerialPast
	}
	if c.fam == famTime {
		// 0.9999999999 is before midnight and rounds to it: it is a time
		// still, and lands as the last one the type holds.
		if days >= 1 && !(days == 1 && ms == 0 && n.below1()) {
			return whyNotTimeOfDay
		}
		m.us, m.hasTime = days*dayMicros+ms*1000, true
		return fits
	}
	m.days, m.us, m.hasDate, m.hasTime = days, ms*1000, true, true
	switch {
	case c.date1904:
		m.days += base1904
	case days == 0:
		return whySerialZero
	case days == 60:
		return whySerial60
	case days < 60:
		m.days += base1900 + 1
	default:
		m.days += base1900
	}
	if m.days > lastDay {
		return whySerialPast
	}
	return fits
}

func (n *num) below1() bool {
	return n.exp < -19 || n.exp < 0 && n.lo < pow10[-n.exp]
}

// landStoredDate lands a stored number in a date or a time column: as a
// serial, unless the column declares serials: false, and as its digits under
// every declared format of digits alone. Each that reads it must land the
// same value.
func (c *Column) landStoredDate(n *num) why {
	var found readings
	w := whyNoSerials
	if !c.noSerials {
		var m moment
		if w = c.serial(n, &m); w == fits {
			found.add(c, &m)
		}
	} else if len(c.formats) > 0 {
		w = whyNoSerialsNoFormat
	}
	if !n.neg && n.exp >= 0 && n.exp <= 20 {
		var buf [48]byte
		digits, _ := n.plain(buf[:0])
		for _, f := range c.formats {
			if !f.numeric {
				continue
			}
			// The leading zeros Excel dropped, up to the format's width.
			padded := digits
			if lack := f.width - len(digits); lack > 0 {
				padded = append(bytes.Repeat([]byte{'0'}, lack), digits...)
			}
			var got moment
			if f.read(padded, &got) == fits {
				found.add(c, &got)
			}
		}
	}
	switch {
	case found.n == 0:
		return w
	case found.ambiguous:
		return whyTwoReadings
	}
	return c.landMoment(&found.first)
}
