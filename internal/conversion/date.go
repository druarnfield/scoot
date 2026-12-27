package conversion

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
			us, rest = micros(rest[1:i]), rest[i:]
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
// every read of scoot's cuts one.
func micros(b []byte) int64 {
	v := int64(0)
	for i := range 6 {
		v *= 10
		if i < len(b) {
			v += int64(b[i] - '0')
		}
	}
	return v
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
