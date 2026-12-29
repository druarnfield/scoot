package conversion

import (
	"fmt"
	"strings"
)

const (
	dayMicros = 86_400_000_000

	// Days since 1970-01-01: 0001-01-01 and 9999-12-31.
	firstDay = -719162
	lastDay  = 2932896
)

// moment is a date, a time of day, or both, as read and not yet fitted.
type moment struct {
	days             int64 // since 1970-01-01
	us               int64 // since midnight; a rounded one may be a whole day
	hasDate, hasTime bool
	// cut says a seventh digit of the second's fraction, which us does not
	// hold, was not 0.
	cut bool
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
// between. A closing Z is allowed and changes nothing: the time lands as
// written. A time zone offset is refused.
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
			if i == 1 || i > 8 {
				return whyNotDate // no digit, or more than seven
			}
			us, m.cut = micros(rest[1:i])
			rest = rest[i:]
		}
	}
	if len(rest) == 1 && rest[0] == 'Z' {
		rest = nil
	}
	if len(rest) > 0 {
		if rest[0] == '+' || rest[0] == '-' {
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

// micros is a fraction's digits as microseconds, a seventh digit cut, as
// every read of scoot's cuts one. cut says that digit was not 0.
func micros(b []byte) (us int64, cut bool) {
	v := int64(0)
	for i := range 6 {
		v *= 10
		if i < len(b) {
			v += int64(b[i] - '0')
		}
	}
	return v, len(b) > 6 && b[6] != '0'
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
		unit := int64(pow10[6-c.fraction])
		us := (m.us + unit/2) / unit * unit
		if us >= dayMicros {
			us = dayMicros - unit // as scoot's encoder lands it
		}
		return us, fits
	}
	if !m.hasDate {
		return 0, whyNoDate
	}
	if c.fam == famDate { // which drops a time
		if m.days < firstDay || m.days > lastDay {
			return 0, whyRange
		}
		return m.days, fits
	}
	us := m.days*dayMicros + m.us
	switch c.typ.Name {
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
	if us = roundTo(us, int64(pow10[6-c.fraction])); us >= (lastDay+1)*dayMicros {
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

// addMoment lands trimmed text of a date or a time: as ISO text, and under
// every declared format. Each that reads it must land the same value: the
// order of the list never decides.
func (c *Column) addMoment(b []byte) why {
	m, w := c.readMoment(b)
	if w != fits {
		return w
	}
	return c.landMoment(&m)
}

// readMoment reads trimmed text as the one date or time it says.
func (c *Column) readMoment(b []byte) (m moment, w why) {
	w = parseISO(b, &m)
	if len(c.formats) == 0 {
		return m, w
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
		return m, w
	}
	if found.ambiguous {
		return m, whyTwoReadings
	}
	return found.first, fits
}

// readings gathers the ways one value was read. The part a column needs
// comes first: a time is no reading of a date column while a date is one.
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
	// Two readings are one when they land as one value. A reading outside
	// the type's range still counts.
	a, wa := c.fitMoment(&r.first)
	b, wb := c.fitMoment(m)
	r.ambiguous = wa != fits || wb != fits || a != b
}

// part is one piece of a format: a run of one letter, or text that stands
// for itself.
type part struct {
	// kind is the format's letter, 'w' for a weekday's name (ddd, dddd), or
	// 0 for text.
	kind byte
	// n is how many letters were written.
	n    int
	text string
}

// format is one entry of formats, in the letters of T-SQL's FORMAT().
type format struct {
	parts            []part
	hasDate, hasTime bool
	// numeric says every part is digits, so a stored number's digits may be
	// read under the format, and width is how many digits it reads: 0 where
	// a part takes one digit or two.
	numeric bool
	width   int
}

// The letters a format takes.
const formatLetters = "d dd ddd dddd M MM MMM MMMM yy yyyy H HH h hh m mm s ss tt and f to fffffff"

// parseFormat reads one entry of formats. Its error says what is wrong with
// it, and starts with the format.
func parseFormat(s string) (*format, error) { return parseFormatOf(s, incomplete) }

// parseFormatOf reads a format whose letters lacks says nothing against:
// given how many of each letter there are, it says what they lack.
func parseFormatOf(s string, lacks func(seen map[byte]int) string) (*format, error) {
	f := &format{}
	bad := func(why string, args ...any) (*format, error) {
		return nil, fmt.Errorf("%q %s", s, fmt.Sprintf(why, args...))
	}
	seen := map[byte]int{}
	for i := 0; i < len(s); {
		text, used, fault := literal(s[i:])
		if fault != "" {
			return bad("%s", fault)
		}
		if used > 0 {
			if k := len(f.parts) - 1; k >= 0 && f.parts[k].kind == 0 {
				f.parts[k].text += text
			} else if text != "" {
				f.parts = append(f.parts, part{text: text})
			}
			i += used
			continue
		}
		ch, n := s[i], 1
		for i+n < len(s) && s[i+n] == ch {
			n++
		}
		i += n
		kind, fault := letters(ch, n)
		if fault != "" {
			return bad("%s", fault)
		}
		if seen[kind] != 0 {
			return bad("gives %s twice", letterName(kind))
		}
		seen[kind] = n
		f.parts = append(f.parts, part{kind: kind, n: n})
	}
	if fault := lacks(seen); fault != "" {
		return bad("%s", fault)
	}
	f.hasDate, f.hasTime = seen['y'] != 0, seen['H']+seen['h'] != 0
	f.numeric = true
	fixed := true
	for _, p := range f.parts {
		f.numeric = f.numeric && p.digits()
		fixed = fixed && (p.n > 1 || p.kind == 'f')
		f.width += p.n
	}
	if !f.numeric || !fixed {
		f.width = 0
	}
	for i, p := range f.parts {
		if i+1 == len(f.parts) || !p.digits() || p.n != 1 || p.kind == 'f' {
			continue
		}
		// One letter takes one digit or two, so what follows it must not be
		// a digit.
		if next := f.parts[i+1]; next.digits() || next.kind == 0 && next.text[0]-'0' <= 9 {
			return bad("has two runs of digits with nothing between them, the first of one digit or two (%c): write %c%c, or put something between them", p.kind, p.kind, p.kind)
		}
	}
	return f, nil
}

// literal reads text that stands for itself at the start of a format: text
// in quotes, a character after a backslash, a T, or anything that is no
// letter. used is how much of the format it is, 0 where a letter starts.
func literal(s string) (text string, used int, fault string) {
	switch ch := s[0]; {
	case ch == '\'' || ch == '"':
		end := strings.IndexByte(s[1:], ch)
		if end < 0 {
			return "", 0, "has a quote that is not closed"
		}
		return s[1 : 1+end], end + 2, ""
	case ch == '\\':
		if len(s) == 1 {
			return "", 0, "ends with a backslash, which nothing follows"
		}
		return s[1:2], 2, ""
	case ch == 'T', ch|0x20 < 'a' || ch|0x20 > 'z':
		return s[:1], 1, ""
	}
	return "", 0, ""
}

// letters is the kind of part a run of one letter is, or what is wrong with
// it.
func letters(ch byte, n int) (kind byte, fault string) {
	written := strings.Repeat(string(ch), n)
	kind, ok := ch, false
	switch ch {
	case 'd':
		if ok = n <= 4; n > 2 {
			kind = 'w'
		}
	case 'H', 'h', 'm', 's':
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
		return 0, fmt.Sprintf("holds a time zone offset (%s), which scoot does not take", written)
	}
	if !ok {
		return 0, fmt.Sprintf("holds %s, which is not among the letters taken: %s; other text goes in quotes", written, formatLetters)
	}
	return kind, ""
}

// incomplete says what a format's letters lack to be a date, a time or
// both, or nothing.
func incomplete(seen map[byte]int) string {
	hour := seen['H'] + seen['h']
	switch {
	case len(seen) == 0:
		return "holds no letter of a date or a time"
	case (seen['d'] != 0 || seen['M'] != 0 || seen['y'] != 0 || seen['w'] != 0) && (seen['d'] == 0 || seen['M'] == 0 || seen['y'] == 0):
		return "holds part of a date, and a date needs a day (d or dd), a month and a year: scoot invents none"
	case seen['H'] != 0 && seen['h'] != 0:
		return "has both H, the hour of 24, and h, the hour of 12"
	case (seen['h'] != 0) != (seen['t'] != 0):
		return "needs h and tt together: h is the hour of 12, and H the hour of 24"
	case seen['m'] != 0 && hour == 0, seen['s'] != 0 && seen['m'] == 0, seen['f'] != 0 && seen['s'] == 0, hour != 0 && seen['m'] == 0:
		return "holds part of a time, and a time needs its hour and its minute, and seconds before a fraction of one"
	}
	return ""
}

// letterName is a letter as a message names it.
func letterName(kind byte) string {
	if kind == 'w' {
		return "the weekday's name"
	}
	return string(kind)
}

// digits says the part is read as digits.
func (p part) digits() bool {
	return p.kind != 0 && p.kind != 't' && p.kind != 'w' && !(p.kind == 'M' && p.n > 2)
}

var (
	months   = [12]string{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"}
	weekdays = [7]string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}
)

// read is what a format's parts took from one value.
type read struct {
	y, mo, d, h, mi, s int
	frac               int64
	cut                bool
	// pm is 12 after noon, 0 before it and -1 where the format has no tt;
	// weekday is the weekday named, from Sunday as 0, or -1.
	pm, weekday int
}

// read reads the whole of b under the format. whyNotDate is text of another
// shape. Where the format has no day it is the first of the month, and
// where it has no month 1 January: only a name part's may lack either.
func (f *format) read(b []byte, m *moment) why {
	got := read{mo: 1, d: 1, pm: -1, weekday: -1}
	for i := range f.parts {
		used := f.parts[i].take(b, &got)
		if used < 0 {
			return whyNotDate
		}
		b = b[used:]
	}
	if len(b) > 0 {
		return whyNotDate
	}
	if got.pm >= 0 {
		if got.h < 1 || got.h > 12 {
			return whyNoSuchTime
		}
		got.h = got.h%12 + got.pm
	}
	if got.h > 23 || got.mi > 59 || got.s > 59 {
		return whyNoSuchTime
	}
	m.hasDate, m.hasTime, m.us = f.hasDate, f.hasTime, int64(got.h*3600+got.mi*60+got.s)*1_000_000+got.frac
	m.cut = got.cut
	if f.hasDate {
		var ok bool
		if m.days, ok = daysOf(got.y, got.mo, got.d); !ok {
			return whyNoSuchDay
		}
		// 1970-01-01 was a Thursday.
		if got.weekday >= 0 && int(((m.days+4)%7+7)%7) != got.weekday {
			return whyWrongWeekday
		}
	}
	return fits
}

// take reads the part at the start of b into got, and gives how much of b
// it is; -1 where b does not start with it.
func (p *part) take(b []byte, got *read) int {
	switch {
	case p.kind == 0:
		if len(b) < len(p.text) || string(b[:len(p.text)]) != p.text {
			return -1
		}
		return len(p.text)
	case p.kind == 't':
		if len(b) < 2 || b[1]|0x20 != 'm' || b[0]|0x20 != 'a' && b[0]|0x20 != 'p' {
			return -1
		}
		if got.pm = 0; b[0]|0x20 == 'p' {
			got.pm = 12
		}
		return 2
	case p.kind == 'w':
		at, used := named(weekdays[:], b, p.n == 4)
		if used == 0 {
			return -1
		}
		got.weekday = at
		return used
	case p.kind == 'M' && p.n > 2:
		at, used := named(months[:], b, p.n == 4)
		if used == 0 {
			return -1
		}
		got.mo = at + 1
		return used
	}
	// Digits: exactly as many as the letters, or one or two for one letter.
	most := p.n
	if p.n == 1 && p.kind != 'f' {
		most = 2
	}
	v, used := 0, 0
	for used < most && used < len(b) && b[used]-'0' <= 9 {
		v = v*10 + int(b[used]-'0')
		used++
	}
	if used < p.n {
		return -1
	}
	switch p.kind {
	case 'y':
		if got.y = v; p.n == 2 {
			// SQL Server's default: 00 to 49 are 20xx, 50 to 99 are 19xx.
			if got.y += 1900; v < 50 {
				got.y += 100
			}
		}
	case 'M':
		got.mo = v
	case 'd':
		got.d = v
	case 'H', 'h':
		got.h = v
	case 'm':
		got.mi = v
	case 's':
		got.s = v
	case 'f':
		got.frac, got.cut = micros(b[:used])
	}
	return used
}

// named finds a month's or a weekday's English name at the start of b,
// whatever its case: the whole name, or its first three letters alone. It
// gives the name's place in the list and how much of b it is, 0 for none.
func named(names []string, b []byte, full bool) (at, used int) {
	for i, name := range names {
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
			return i, j
		}
	}
	return 0, 0
}
