package numshown

import (
	"math"
	"strings"
)

// parseDate reads one token of a date section and returns its length.
func (s *section) parseDate(raw string) (int, string) {
	if strings.HasPrefix(raw, "AM/PM") {
		s.twelve = true
		s.add(token{kind: kAMPM, n: 2})
		return 5, ""
	}
	if strings.HasPrefix(raw, "A/P") {
		s.twelve = true
		s.add(token{kind: kAMPM, n: 1})
		return 3, ""
	}
	switch {
	case raw[0] == '.' && len(raw) > 1 && raw[1] == '0':
		return s.subseconds(raw)
	case raw[0] == '.' || raw[0] == ',':
		s.lit(raw[:1])
		return 1, ""
	case raw[0] >= 'A' && strings.IndexByte("ymdhs", raw[0]|0x20) >= 0:
		return s.dateLetters(raw)
	case strings.IndexByte("eEgGbB", raw[0]) >= 0:
		return 0, "an era year or a Buddhist year (e, g, b)"
	case strings.IndexByte("0#?", raw[0]) >= 0:
		return 0, "digit placeholder in a date"
	case raw[0] < 0x80 && strings.IndexByte(bareLiterals, raw[0]) < 0:
		return 0, "unquoted character '" + raw[:1] + "'"
	}
	n := 1
	for n < len(raw) && raw[n]&0xC0 == 0x80 { // the rest of a UTF-8 character
		n++
	}
	s.lit(raw[:n])
	return n, ""
}

// subseconds reads the fraction of a second, .0 to .000, at the start of
// raw.
func (s *section) subseconds(raw string) (int, string) {
	n := 1
	for n < len(raw) && raw[n] == '0' {
		n++
	}
	if k := s.lastDate(); k != kSecond && k != kElapsedS || s.has(kSubsec) {
		return 0, "fraction of a second that does not follow s"
	}
	if n-1 > 3 {
		return 0, "more than three digits of a second"
	}
	s.add(token{kind: kSubsec, n: n - 1})
	return n, ""
}

// dateLetters reads a run of one of the letters y, m, d, h and s, whatever
// its case, at the start of raw.
func (s *section) dateLetters(raw string) (int, string) {
	c := raw[0] | 0x20
	n := 1
	for n < len(raw) && raw[n]|0x20 == c {
		n++
	}
	switch {
	case c == 'y' && n <= 4:
		s.add(token{kind: kYear, n: (n + 1) / 2 * 2}) // y shows as yy, yyy as yyyy
	case c == 'm' && n <= 5:
		s.add(token{kind: kMonth, n: n})
	case c == 'd' && n <= 4:
		s.add(token{kind: kDay, n: n})
	case c == 'h' && n <= 2:
		s.add(token{kind: kHour, n: n})
	case c == 's' && n <= 2:
		s.add(token{kind: kSecond, n: n})
	default:
		return 0, "date letters repeated more than Excel allows"
	}
	return n, ""
}

func (s *section) lastDate() kind {
	for i := len(s.toks) - 1; i >= 0; i-- {
		if k := s.toks[i].kind; k >= kYear {
			return k
		}
	}
	return 0
}

// resolveMinutes turns m and mm into minutes after hours or before seconds,
// and works out to what the time is rounded.
func (s *section) resolveMinutes() string {
	prev, afterAMPM := kind(0), false
	for i := range s.toks {
		t := &s.toks[i]
		switch t.kind {
		case kLit, kSubsec:
			continue
		case kAMPM:
			afterAMPM = true
			continue
		case kMonth:
			next := kind(0)
			for _, u := range s.toks[i+1:] {
				if u.kind >= kYear {
					next = u.kind
					break
				}
			}
			if t.n <= 2 {
				switch {
				case next == kSecond || next == kElapsedS:
					t.kind = kMinute
				case prev == kHour || prev == kElapsedH:
					if afterAMPM {
						return "m after h and AM/PM, month or minute"
					}
					t.kind = kMinute
				}
			}
		}
		prev, afterAMPM = t.kind, false
	}
	if s.twelve && !s.has(kHour) {
		return "AM/PM without h"
	}
	if s.twelve && s.has(kElapsedH, kElapsedM, kElapsedS) {
		return "AM/PM with an elapsed time"
	}
	for _, t := range s.toks {
		if t.kind >= kHour && s.timeRes == 0 {
			s.timeRes = 1e6
		}
		if t.kind == kSubsec {
			s.timeRes = [...]int64{0, 1e5, 1e4, 1e3}[t.n]
		}
	}
	return ""
}

const (
	dayMicros = 86400 * 1e6
	// Serials at and above this are past 31 December 9999.
	endSerial1900 = 2958466
	to1904        = 1462
)

var (
	months = [...]string{"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December"}
	weekdays = [...]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
)

// showDate appends a serial as the section shows it, or says why it is not
// shown.
func (s *section) showDate(dst []byte, v float64, date1904 bool) ([]byte, string) {
	end := int64(endSerial1900)
	if date1904 {
		end -= to1904
	}
	if v < 0 {
		return dst, "negative number as a date or time (Excel shows ########)"
	}
	if v >= float64(end) {
		return dst, "number past 31 December 9999 as a date or time (Excel shows ########)"
	}
	whole := math.Floor(v)
	day := int64(whole)
	// The time is taken to the microsecond, then to what the format shows,
	// halves up; hours and minutes are cut from it, never rounded. A date
	// alone is not rounded.
	us := int64(math.Round((v - whole) * dayMicros))
	if s.timeRes > 0 {
		us = (us + s.timeRes/2) / s.timeRes * s.timeRes
	}
	if us >= dayMicros {
		us -= dayMicros
		day++
	}
	year, month, mday, wday := civil(day, date1904)
	sec := us / 1e6
	total := day*86400 + sec
	hour := sec / 3600
	for i := range s.toks {
		t := &s.toks[i]
		switch t.kind {
		case kLit:
			dst = append(dst, t.s...)
		case kYear:
			if t.n == 2 {
				dst = pad(dst, year%100, 2)
			} else {
				dst = pad(dst, year, 4)
			}
		case kMonth:
			switch name := months[month-1]; t.n {
			case 3:
				dst = append(dst, name[:3]...)
			case 4:
				dst = append(dst, name...)
			case 5:
				dst = append(dst, name[0])
			default:
				dst = pad(dst, month, t.n)
			}
		case kDay:
			switch t.n {
			case 3:
				dst = append(dst, weekdays[wday][:3]...)
			case 4:
				dst = append(dst, weekdays[wday]...)
			default:
				dst = pad(dst, mday, t.n)
			}
		case kHour:
			h := hour
			if s.twelve {
				h = (h+11)%12 + 1
			}
			dst = pad(dst, h, t.n)
		case kMinute:
			dst = pad(dst, sec/60%60, t.n)
		case kSecond:
			dst = pad(dst, sec%60, t.n)
		case kSubsec:
			dst = append(dst, '.')
			dst = pad(dst, us%1e6/[...]int64{0, 1e5, 1e4, 1e3}[t.n], t.n)
		case kAMPM:
			half := "AM"
			if hour >= 12 {
				half = "PM"
			}
			dst = append(dst, half[:t.n]...)
		case kElapsedH:
			dst = pad(dst, total/3600, t.n)
		case kElapsedM:
			dst = pad(dst, total/60, t.n)
		case kElapsedS:
			dst = pad(dst, total, t.n)
		}
	}
	return dst, ""
}

// civil gives the date of a serial day as Excel has it: in the 1900 system day
// 60 is 29 February 1900, which never was, day 0 is 0 January 1900, and the
// weekdays before March 1900 are the ones Excel shows, a day off the real ones.
func civil(day int64, date1904 bool) (year, month, mday, wday int64) {
	if date1904 {
		wday = (day + 5) % 7
		day += to1904
	} else {
		wday = (day + 6) % 7
		switch {
		case day == 0:
			return 1900, 1, 0, wday
		case day == 60:
			return 1900, 2, 29, wday
		case day < 60:
			day++
		}
	}
	// Days to a civil date, counting years from March (Hinnant).
	z := day - 25569 + 719468
	era := z / 146097
	doe := z % 146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	mday = doy - (153*mp+2)/5 + 1
	month = mp + 3
	if month > 12 {
		month -= 12
	}
	year = yoe + era*400
	if month <= 2 {
		year++
	}
	return year, month, mday, wday
}

func pad(dst []byte, v int64, width int) []byte {
	var b [20]byte
	i := len(b)
	for v > 0 || i == len(b) {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	for len(b)-i < width {
		i--
		b[i] = '0'
	}
	return append(dst, b[i:]...)
}
