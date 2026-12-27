package conv

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

const (
	dayMillis = 86_400_000
	dayMicros = 86_400_000_000

	// Days since 1970-01-01.
	base1900 = -25569 // serial 0 as every date from 1 March 1900 has it: 1899-12-30
	base1904 = -24107 // 1904-01-01
	firstDay = -719162
	lastDay  = 2932896
)

// moment is a date, a time of day, or both, as read and not yet fitted.
type moment struct {
	days             int64 // since 1970-01-01
	us               int64 // since midnight; a rounded one may be a whole day
	hasDate, hasTime bool
}

// daysOf is a date as days since 1970-01-01. ok is false for a day that never
// was.
func daysOf(y, m, d int) (int64, bool) {
	if y < 1 || y > 9999 || m < 1 || m > 12 || d < 1 || d > 28 && d > monthDays(y, m) {
		return 0, false
	}
	if m <= 2 {
		y, m = y-1, m+12
	}
	return int64(365*y + y/4 - y/100 + y/400 + (153*(m-3)+2)/5 + d - 719469), true
}

func monthDays(y, m int) int {
	switch m {
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// two reads the first two bytes as two digits.
func two(b []byte) (int, bool) {
	if len(b) < 2 {
		return 0, false
	}
	t, u := b[0]-'0', b[1]-'0'
	return int(t)*10 + int(u), t <= 9 && u <= 9
}

// parseISO reads yyyy-MM-dd, HH:mm[:ss[.f]], or the two with a space or a T
// between.
func parseISO(b []byte, m *moment) why {
	if len(b) >= 5 && b[2] == ':' {
		return isoTime(b, m)
	}
	if len(b) < 10 || b[4] != '-' || b[7] != '-' {
		return whyNotDate
	}
	c, ok1 := two(b)
	y, ok2 := two(b[2:])
	mo, ok3 := two(b[5:])
	d, ok4 := two(b[8:])
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return whyNotDate
	}
	if len(b) > 10 && b[10] != ' ' && b[10] != 'T' {
		return whyNotDate
	}
	var ok bool
	if m.days, ok = daysOf(c*100+y, mo, d); !ok {
		return whyNoSuchDay
	}
	m.hasDate = true
	if len(b) == 10 {
		return fits
	}
	return isoTime(b[11:], m)
}

func isoTime(b []byte, m *moment) why {
	h, ok1 := two(b)
	if !ok1 || len(b) < 5 || b[2] != ':' {
		return whyNotDate
	}
	mi, ok2 := two(b[3:])
	if !ok2 {
		return whyNotDate
	}
	s, us := 0, int64(0)
	rest := b[5:]
	if len(rest) >= 3 && rest[0] == ':' {
		var ok bool
		if s, ok = two(rest[1:]); !ok {
			return whyNotDate
		}
		rest = rest[3:]
		if len(rest) > 1 && rest[0] == '.' {
			i := 1
			for i < len(rest) && rest[i]-'0' <= 9 {
				i++
			}
			if i == 1 {
				return whyNotDate
			}
			us, rest = micros(rest[1:i]), rest[i:]
		}
	}
	if len(rest) > 0 {
		if rest[0] == 'Z' || rest[0] == 'z' || rest[0] == '+' || rest[0] == '-' {
			return whyOffset
		}
		return whyNotDate
	}
	if h > 23 || mi > 59 || s > 59 {
		return whyNoSuchTime
	}
	m.us, m.hasTime = int64(h*3600+mi*60+s)*1_000_000+us, true
	return fits
}

// micros is a fraction's digits as microseconds, a seventh digit rounding.
func micros(b []byte) int64 {
	v := int64(0)
	for i := range 6 {
		v *= 10
		if i < len(b) {
			v += int64(b[i] - '0')
		}
	}
	if len(b) > 6 && b[6] >= '5' {
		v++
	}
	return v
}

// serialParts splits a serial's magnitude into days and milliseconds, rounded
// to the nearest millisecond.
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

// serial reads a stored number as a date serial, or as a time of day in a
// time column.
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
			return whyNotTime
		}
		m.us, m.hasTime = days*dayMicros+ms*1000, true
		return fits
	}
	m.days, m.us, m.hasDate, m.hasTime = days, ms*1000, true, true
	switch {
	case days == 0:
		return whySerialZero
	case c.book.Date1904:
		m.days += base1904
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

// isoSerial is an ISO date as the serial Excel would hold.
func (c *Column) isoSerial(m *moment) []byte {
	f := float64(m.us) / dayMicros
	if m.hasDate {
		switch day := m.days - base1900; {
		case c.book.Date1904:
			f += float64(m.days - base1904)
		case day <= 60:
			f += float64(day - 1)
		default:
			f += float64(day)
		}
	}
	return strconv.AppendFloat(nil, f, 'g', 15, 64)
}

// landStoredDate lands a stored number: as a serial, and as its digits under
// every declared format, which must agree.
func (c *Column) landStoredDate(n *num) why {
	var m moment
	w := c.serial(n, &m)
	if len(c.formats) == 0 || n.neg {
		if w != fits {
			return w
		}
		return c.landMoment(&m)
	}
	var found readings
	if w == fits {
		found.add(c, &m)
	}
	var digits []byte
	for _, f := range c.formats {
		if !f.numeric {
			continue
		}
		if digits == nil {
			var ok bool
			if digits, ok = n.plain(c.scratch[:0]); !ok {
				break
			}
		}
		var got moment
		if f.read(digits, &got) == fits {
			found.add(c, &got)
		}
	}
	if found.n == 0 {
		return w
	}
	return found.land(c)
}

// addDateText lands trimmed text: as ISO, and under every declared format,
// which must agree.
func (c *Column) addDateText(b []byte) why {
	var m moment
	w := parseISO(b, &m)
	if len(c.formats) == 0 {
		if w != fits {
			return w
		}
		return c.landMoment(&m)
	}
	var found readings
	if w == fits {
		found.add(c, &m)
	}
	for _, f := range c.formats {
		var got moment
		if fw := f.read(b, &got); fw == fits {
			found.add(c, &got)
		} else if fw != whyNotDate && (w == whyNotDate || w == fits) {
			w = fw // the shape was right and the day was not
		}
	}
	if found.n == 0 {
		return w
	}
	return found.land(c)
}

// readings gathers the ways one value was read. The part a column needs comes
// first: a time is no reading of a date column while a date is one.
type readings struct {
	n         int
	first     moment
	ambiguous bool
}

func (r *readings) add(c *Column, m *moment) {
	usable := m.hasDate != (c.fam == famTime)
	if r.n > 0 {
		if had := r.first.hasDate != (c.fam == famTime); had != usable {
			if had {
				return
			}
			r.n = 0
		}
	}
	if r.n++; r.n == 1 {
		r.first, r.ambiguous = *m, false
		return
	}
	if r.first == *m || r.ambiguous {
		return
	}
	// Two readings are one when they land as one value.
	a, wa := c.fitMoment(&r.first)
	b, wb := c.fitMoment(m)
	r.ambiguous = wa != fits || wb != fits || a != b
}

func (r *readings) land(c *Column) why {
	if r.ambiguous {
		return whyTwoReadings
	}
	return c.landMoment(&r.first)
}

func (c *Column) landMoment(m *moment) why {
	v, w := c.fitMoment(m)
	if w != fits {
		return w
	}
	return c.putInt(v)
}

// fitMoment fits a date or a time to the type: its range, as scoot's check
// before writing has it, and its precision, a tie to the later unit.
func (c *Column) fitMoment(m *moment) (int64, why) {
	if c.fam == famTime {
		if m.hasDate {
			return 0, whyDateInTime
		}
		unit := int64(pow10[6-min(c.typ.n, 6)])
		us := (m.us + unit/2) / unit * unit
		if us >= dayMicros {
			us = dayMicros - unit // as scoot's encoder lands it
		}
		return us, fits
	}
	if !m.hasDate {
		return 0, whyNoDate
	}
	if c.fam == famDate {
		if m.days < firstDay || m.days > lastDay {
			return 0, whyRange
		}
		return m.days, fits
	}
	us := m.days*dayMicros + m.us
	switch c.typ.name {
	case "datetime":
		const first, last = -79257 * dayMicros, (lastDay+1)*dayMicros - 2000 // 1753-01-01, and .998
		if us < first || us > last {
			return 0, whyRange
		}
		ms := roundTo(us, 1000)
		sec := roundDown(ms, 1_000_000)
		ticks := ((ms-sec)*3 + 5000) / 10_000 // 300ths of a second
		return sec + (ticks*20_000+3)/6, fits
	case "smalldatetime":
		const first, last = -25567 * dayMicros, 39969*dayMicros - 30_500_000 // 1900-01-01, and 2079-06-06 23:59:29.5
		if us < first || us >= last {
			return 0, whyRange
		}
		return roundTo(roundTo(us, 1_000_000), 60_000_000), fits
	}
	if us = roundTo(us, int64(pow10[6-c.typ.n])); us >= (lastDay+1)*dayMicros {
		return 0, whyRange
	}
	return us, fits
}

func roundDown(v, unit int64) int64 {
	r := v % unit
	if r < 0 {
		r += unit
	}
	return v - r
}

func roundTo(v, unit int64) int64 { return roundDown(v+unit/2, unit) }

// ---- formats ----

type part struct {
	kind byte // the format's letter, or 0 for a literal
	n    int  // letters written
	text string
}

// format is one entry of formats:, in the letters of T-SQL's FORMAT().
type format struct {
	written string
	parts   []part
	numeric bool // holds nothing but digits and points
}

func parseFormat(s string) (*format, error) {
	f := &format{written: s, numeric: true}
	bad := func(why string, args ...any) (*format, error) {
		return nil, fmt.Errorf("formats: %q: %s", s, fmt.Sprintf(why, args...))
	}
	literal := func(t string) {
		if k := len(f.parts) - 1; k >= 0 && f.parts[k].kind == 0 {
			f.parts[k].text += t
		} else if t != "" {
			f.parts = append(f.parts, part{text: t})
		}
	}
	seen := map[byte]int{}
	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case ch == '\'' || ch == '"':
			end := strings.IndexByte(s[i+1:], ch)
			if end < 0 {
				return bad("a quote is not closed")
			}
			literal(s[i+1 : i+1+end])
			i += end + 2
			continue
		case ch == '\\':
			if i+1 == len(s) {
				return bad("nothing follows the backslash")
			}
			literal(s[i+1 : i+2])
			i += 2
			continue
		case ch == 'T':
			literal("T")
			i++
			continue
		case ch|0x20 < 'a' || ch|0x20 > 'z':
			literal(s[i : i+1])
			i++
			continue
		}
		n := 1
		for i+n < len(s) && s[i+n] == ch {
			n++
		}
		i += n
		ok := false
		switch ch {
		case 'd', 'H', 'h', 'm', 's':
			ok = n <= 2
		case 'M':
			ok = n <= 4
		case 'y':
			ok = n == 2 || n == 4
		case 't':
			ok = n == 2
		case 'f':
			ok = n <= 7
		case 'z', 'K':
			return bad("a time zone offset is not taken")
		}
		if !ok {
			return bad("%s is not among the letters scoot takes: d dd M MM MMM MMMM yy yyyy H HH h hh m mm s ss f to fffffff tt",
				strings.Repeat(string(ch), n))
		}
		if seen[ch] != 0 {
			return bad("%c is given twice", ch)
		}
		seen[ch] = n
		f.parts = append(f.parts, part{kind: ch, n: n})
	}
	hour := seen['H'] + seen['h']
	switch {
	case len(seen) == 0:
		return bad("it holds no letters of a date or a time")
	case (seen['d'] != 0 || seen['M'] != 0 || seen['y'] != 0) && (seen['d'] == 0 || seen['M'] == 0 || seen['y'] == 0):
		return bad("a date needs a day, a month and a year")
	case seen['H'] != 0 && seen['h'] != 0:
		return bad("it has both H and h")
	case (seen['h'] != 0) != (seen['t'] != 0):
		return bad("h and tt need each other; H is the hour of 24")
	case seen['m'] != 0 && hour == 0, seen['s'] != 0 && seen['m'] == 0, seen['f'] != 0 && seen['s'] == 0, hour != 0 && seen['m'] == 0:
		return bad("a time needs its hour and minute, and seconds before a fraction")
	}
	for i, p := range f.parts {
		f.numeric = f.numeric && (p.kind == 0 && strings.Trim(p.text, "0123456789.") == "" || p.digits())
		if p.kind == 0 && i > 0 && f.parts[i-1].isTime() && strings.EqualFold(p.text, "Z") {
			return bad("a time zone offset is not taken")
		}
		if i+1 < len(f.parts) && p.digits() && p.n == 1 && p.kind != 'f' &&
			(f.parts[i+1].digits() || f.parts[i+1].kind == 0 && f.parts[i+1].text[0]-'0' <= 9) {
			return bad("%c takes one or two digits, so digits cannot follow it at once", p.kind)
		}
	}
	return f, nil
}

func (p part) digits() bool { return p.kind != 0 && p.kind != 't' && !(p.kind == 'M' && p.n > 2) }
func (p part) isTime() bool { return strings.IndexByte("Hhmsft", p.kind) >= 0 }

var months = [12]string{"january", "february", "march", "april", "may", "june", "july",
	"august", "september", "october", "november", "december"}

// read reads the whole of b. whyNotDate is text of another shape.
func (f *format) read(b []byte, m *moment) why {
	var y, mo, d, h, mi, s int
	var frac int64
	pm := -1
	hasDate, hasTime := false, false
	for i := range f.parts {
		p := &f.parts[i]
		if p.kind == 0 {
			if len(b) < len(p.text) || string(b[:len(p.text)]) != p.text {
				return whyNotDate
			}
			b = b[len(p.text):]
			continue
		}
		v, used := 0, 0
		switch {
		case p.kind == 't':
			if len(b) < 2 || b[1]|0x20 != 'm' || b[0]|0x20 != 'a' && b[0]|0x20 != 'p' {
				return whyNotDate
			}
			if pm = 0; b[0]|0x20 == 'p' {
				pm = 12
			}
			b = b[2:]
			continue
		case p.kind == 'M' && p.n > 2:
			if v, used = monthName(b, p.n == 4); used == 0 {
				return whyNotDate
			}
		default:
			least, most := p.n, p.n
			if p.n == 1 && p.kind != 'f' {
				most = 2
			}
			for used < most && used < len(b) && b[used]-'0' <= 9 {
				v = v*10 + int(b[used]-'0')
				used++
			}
			if used < least {
				return whyNotDate
			}
		}
		switch p.kind {
		case 'y':
			if y = v; p.n == 2 {
				if y += 1900; v < 50 {
					y += 100
				}
			}
			hasDate = true
		case 'M':
			mo = v
		case 'd':
			d = v
		case 'H', 'h':
			h, hasTime = v, true
		case 'm':
			mi = v
		case 's':
			s = v
		case 'f':
			frac = micros(b[:used])
		}
		b = b[used:]
	}
	if len(b) > 0 {
		return whyNotDate
	}
	if pm >= 0 {
		if h < 1 || h > 12 {
			return whyNoSuchTime
		}
		h = h%12 + pm
	}
	if h > 23 || mi > 59 || s > 59 {
		return whyNoSuchTime
	}
	m.hasDate, m.hasTime, m.us = hasDate, hasTime, int64(h*3600+mi*60+s)*1_000_000+frac
	if hasDate {
		var ok bool
		if m.days, ok = daysOf(y, mo, d); !ok {
			return whyNoSuchDay
		}
	}
	return fits
}

func monthName(b []byte, full bool) (month, used int) {
	for i, name := range months {
		if !full {
			name = name[:3]
		}
		if len(b) < len(name) {
			continue
		}
		j := 0
		for j < len(name) && b[j]|0x20 == name[j] {
			j++
		}
		if j == len(name) {
			return i + 1, j
		}
	}
	return 0, 0
}
