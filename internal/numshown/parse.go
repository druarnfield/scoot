package numshown

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type kind uint8

const (
	kLit      kind = iota // s
	kInt                  // one integer digit placeholder, ph
	kPoint                // the decimal point
	kFrac                 // one fraction digit placeholder, ph
	kExp                  // exponent: n digits, ph '+' or '-'
	kGeneral              // General
	kText                 // @
	kYear                 // n 2 or 4
	kMonth                // n 1..5
	kDay                  // n 1..4
	kHour                 // n 1..2
	kMinute               // n 1..2
	kSecond               // n 1..2
	kSubsec               // .0 to .000, n digits
	kAMPM                 // n 1 (A/P) or 2 (AM/PM)
	kElapsedH             // [h], n digits at least
	kElapsedM             // [m]
	kElapsedS             // [s]
)

type token struct {
	kind kind
	ph   byte
	n    int
	s    string
}

type condition struct {
	op  string
	val float64
}

// section is one of a format's parts between semicolons.
type section struct {
	toks    []token
	cond    *condition
	date    bool
	digits  bool // has a digit placeholder
	general bool
	text    bool // has @
	// padded says the section starts with the padding of _.
	padded bool
	nInt   int
	nFrac  int
	scale  int // power of ten the value is multiplied by
	group  bool
	exp    bool
	// point says the decimal point has been read.
	point      bool
	timeRes    int64 // microseconds shown times are rounded to; 0 when no time is shown
	twelve     bool  // AM/PM
	langs      []uint32
	systemDate bool
}

// splitSections cuts a code at the semicolons that are not quoted or escaped.
func splitSections(code string) []string {
	var out []string
	start := 0
	for i := 0; i < len(code); i++ {
		switch code[i] {
		case ';':
			out = append(out, code[start:i])
			start = i + 1
		default:
			i = skip(code, i) - 1
		}
	}
	return append(out, code[start:])
}

// skip returns the index after the unit at i: a quoted run, an escaped or
// padding character with its operand, a bracketed run, or one byte.
func skip(s string, i int) int {
	end := func(c string) int {
		if j := strings.Index(s[i+1:], c); j >= 0 {
			return i + 1 + j + 1
		}
		return len(s)
	}
	switch s[i] {
	case '"':
		return end(`"`)
	case '[':
		return end("]")
	case '\\', '_', '*':
		_, n := utf8.DecodeRuneInString(s[i+1:])
		return i + 1 + n
	}
	return i + 1
}

type found struct{ date, digits, general, slash bool }

// scan says what a section shows, from its letters outside quotes.
func scan(raw string) (r found) {
	for i := 0; i < len(raw); i = skip(raw, i) {
		if hasFold(raw[i:], "General") {
			r.general = true
			i += len("General") - 1
			continue
		}
		switch raw[i] {
		case '0', '#', '?':
			r.digits = true
		case '/':
			r.slash = true
		case 'y', 'Y', 'm', 'M', 'd', 'D', 'h', 'H', 's', 'S':
			r.date = true
		case 'A', 'a':
			if hasFold(raw[i:], "A/P") {
				r.date = true
			}
		case '[':
			if k, _ := elapsed(raw[i+1 : max(i+1, skip(raw, i)-1)]); k != 0 {
				r.date = true
			}
		}
	}
	return r
}

func elapsed(body string) (kind, int) {
	switch strings.ToLower(body) {
	case "h", "hh":
		return kElapsedH, len(body)
	case "m", "mm":
		return kElapsedM, len(body)
	case "s", "ss":
		return kElapsedS, len(body)
	}
	return 0, 0
}

// parse fills the section; it returns what of it is not shown, or "".
func (s *section) parse(raw string) string {
	what := scan(raw)
	switch {
	case what.date && what.general:
		return "General together with a date"
	case what.digits && what.general:
		return "General together with digit placeholders"
	case what.digits && !what.date && what.slash:
		return "a fraction (?/?)"
	}
	s.date, s.general, s.digits = what.date, what.general, what.digits && !what.date
	s.padded = strings.HasPrefix(raw, "_")
	for i := 0; i < len(raw); {
		next, why := s.unit(raw, i)
		if why != "" {
			return why
		}
		i = next
	}
	return s.check(raw)
}

// unit reads the unit of a section that starts at i, and returns where the
// next one starts, or what is not shown.
func (s *section) unit(raw string, i int) (next int, why string) {
	next = skip(raw, i)
	c := raw[i]
	switch {
	case c == '"':
		if next-i < 2 || raw[next-1] != '"' {
			return 0, "quote that is not closed"
		}
		s.lit(raw[i+1 : next-1])
	case c == '\\' || c == '_' || c == '*':
		if next == i+1 {
			return 0, fmt.Sprintf("%c with nothing after it", c)
		}
		if c == '\\' {
			s.lit(raw[i+1 : next])
		} // the padding of _ and the fill of * show nothing (ADR 0029)
	case c == '[':
		if raw[next-1] != ']' || next-i < 2 {
			return 0, "bracket that is not closed"
		}
		return next, s.bracket(raw[i+1 : next-1])
	case hasFold(raw[i:], "General"):
		if s.has(kGeneral) {
			return 0, "General twice"
		}
		s.add(token{kind: kGeneral})
		next = i + len("General")
	case c == '@':
		s.text = true
		s.add(token{kind: kText})
	case s.date:
		n, why := s.parseDate(raw[i:])
		return i + n, why
	default:
		return s.numberUnit(raw, i)
	}
	return next, ""
}

// numberUnit reads a unit of a section that shows a number: a digit
// placeholder, the point, a comma, a percent sign, an exponent, or a
// character that stands for itself.
func (s *section) numberUnit(raw string, i int) (next int, why string) {
	next = i + 1
	c := raw[i]
	switch {
	case c == '0' || c == '#' || c == '?':
		switch {
		case s.exp:
			return 0, "digit placeholder after the exponent"
		case s.point:
			s.nFrac++
			s.add(token{kind: kFrac, ph: c})
		default:
			s.nInt++
			s.add(token{kind: kInt, ph: c})
		}
	case c == '.' && s.digits:
		if s.point || s.exp {
			return 0, "second decimal point"
		}
		s.point = true
		s.add(token{kind: kPoint})
	case c == ',' && s.digits:
		return s.comma(raw, i)
	case c == '%':
		s.lit("%")
	case c == 'E' && s.digits && i+1 < len(raw) && (raw[i+1] == '+' || raw[i+1] == '-'):
		for next = i + 2; next < len(raw) && raw[next] == '0'; next++ {
		}
		if s.exp || next == i+2 {
			return 0, "exponent without a 0 placeholder"
		}
		s.exp = true
		s.add(token{kind: kExp, ph: raw[i+1], n: next - i - 2})
	default:
		r, n := utf8.DecodeRuneInString(raw[i:])
		if r == utf8.RuneError {
			return 0, "bytes that are not UTF-8"
		}
		if r < utf8.RuneSelf && !strings.ContainsRune(bareLiterals, r) {
			return 0, fmt.Sprintf("unquoted character %q", r)
		}
		s.lit(raw[i : i+n])
		next = i + n
	}
	return next, ""
}

// comma reads the commas at i: between digit placeholders they group the
// digits in threes, and after the last they each divide by a thousand.
func (s *section) comma(raw string, i int) (next int, why string) {
	for next = i + 1; next < len(raw) && raw[next] == ','; next++ {
	}
	if i == 0 || !strings.ContainsRune("0#?", rune(raw[i-1])) || len(s.toks) == 0 ||
		s.toks[len(s.toks)-1].kind != kInt && s.toks[len(s.toks)-1].kind != kFrac {
		return 0, "comma that does not follow a digit placeholder"
	}
	if next < len(raw) && strings.IndexByte("0#?", raw[next]) >= 0 {
		if s.point || next-i > 1 {
			return 0, "comma among the fraction digits, or two in a row"
		}
		s.group = true
		return next, ""
	}
	if s.scale != 0 {
		return 0, "scaling commas in two places"
	}
	s.scale -= 3 * (next - i)
	if rest := raw[next:]; scan(rest).digits && rest[0] != '.' {
		return 0, "digit placeholder after a scaling comma"
	}
	return next, ""
}

// bareLiterals are the characters ECMA-376 18.8.31 shows without quotes.
const bareLiterals = "$-+/():!^&'~{}<>= "

func (s *section) add(t token) { s.toks = append(s.toks, t) }

func (s *section) lit(text string) {
	if n := len(s.toks); n > 0 && s.toks[n-1].kind == kLit {
		s.toks[n-1].s += text
	} else if text != "" {
		s.add(token{kind: kLit, s: text})
	}
}

func (s *section) has(kinds ...kind) bool {
	for _, t := range s.toks {
		for _, k := range kinds {
			if t.kind == k {
				return true
			}
		}
	}
	return false
}

// check is what can only be judged once the whole section is known.
func (s *section) check(raw string) string {
	if s.text && (s.digits || s.date || s.general) {
		return "@ together with a number or date"
	}
	if s.digits {
		if why := s.checkDigits(raw); why != "" {
			return why
		}
	}
	if s.date {
		if why := s.resolveMinutes(); why != "" {
			return why
		}
	}
	return s.checkLanguage()
}

func (s *section) checkDigits(raw string) string {
	percents := 0
	for i := 0; i < len(raw); i = skip(raw, i) {
		if raw[i] == '%' {
			percents++
		}
	}
	if s.exp {
		if percents > 0 || s.scale != 0 || s.group {
			return "exponent together with %, scaling or grouping"
		}
		// One 0, or #s and then one 0: the exponent is a multiple of their count.
		k := 0
		for _, t := range s.toks {
			if t.kind == kInt {
				if k++; (t.ph == '0') != (k == s.nInt) {
					return "exponent whose integer part is not #...#0"
				}
			}
		}
		if k == 0 {
			return "exponent whose integer part is not #...#0"
		}
	}
	s.scale += 2 * percents
	if s.group {
		for _, t := range s.toks {
			if t.kind == kInt && t.ph == '?' {
				return "? together with grouping"
			}
		}
	}
	return ""
}

// bracket takes a colour, a condition, an elapsed time or a currency and
// language tag.
func (s *section) bracket(body string) string {
	low := strings.ToLower(body)
	switch low {
	case "black", "blue", "cyan", "green", "magenta", "red", "white", "yellow":
		return ""
	}
	if rest, ok := strings.CutPrefix(low, "color"); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil && n >= 1 && n <= 56 {
			return ""
		}
	}
	if k, n := elapsed(body); k != 0 {
		if s.has(kElapsedH, kElapsedM, kElapsedS) {
			return "two elapsed times"
		}
		s.add(token{kind: k, n: n})
		return ""
	}
	switch {
	case body != "" && strings.IndexByte("<>=", body[0]) >= 0:
		return s.condition(body)
	case body != "" && body[0] == '$':
		text, tag, tagged := strings.Cut(body[1:], "-")
		s.lit(text)
		if tagged {
			return s.languageTag(tag)
		}
		return ""
	case strings.HasPrefix(low, "dbnum"):
		return "[DBNum], numbers in East Asian numerals"
	}
	return "the bracket [" + body + "]"
}

func (s *section) condition(body string) string {
	n := 1
	for n < len(body) && strings.IndexByte("<>=", body[n]) >= 0 {
		n++
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(body[n:]), 64)
	switch body[:n] {
	case "<", ">", "=", "<=", ">=", "<>":
	default:
		err = strconv.ErrSyntax
	}
	if err != nil || s.cond != nil {
		return "condition that does not read"
	}
	s.cond = &condition{body[:n], v}
	return ""
}

const (
	langSystemDate = 0xF800
	langSystemTime = 0xF400
	// english is the primary language id of English, whatever its country.
	english = 0x09
)

// languageTag reads what follows the hyphen of [$-409]: hexadecimal, the
// digits shown in the top byte, the calendar in the next, then a Windows
// language id.
func (s *section) languageTag(tag string) string {
	written := tag
	switch low := strings.ToLower(tag); low {
	case "x-sysdate":
		tag = "F800"
	case "x-systime":
		tag = "F400"
	case "en-us":
		tag = "409"
	}
	v, err := strconv.ParseUint(tag, 16, 32)
	if err != nil {
		return "the language tag [$-" + written + "]"
	}
	if id := v & 0xFFFF; id == langSystemDate || id == langSystemTime {
		s.systemDate = true
	}
	if v>>24 > 1 {
		return "language tag that asks for other digits than 0-9"
	}
	s.langs = append(s.langs, uint32(v))
	return ""
}

// gregorian are the primary language ids whose dates written in digits are
// Gregorian dates in 0-9. The rest (Arabic, Hebrew, Thai, Persian, ...) may be
// shown in a calendar of their own.
var gregorian = map[uint32]bool{
	0x02: true, 0x03: true, 0x04: true, 0x05: true, 0x06: true, 0x07: true, 0x08: true, 0x09: true,
	0x0A: true, 0x0B: true, 0x0C: true, 0x0E: true, 0x0F: true, 0x10: true, 0x11: true, 0x12: true,
	0x13: true, 0x14: true, 0x15: true, 0x16: true, 0x18: true, 0x19: true, 0x1A: true, 0x1B: true,
	0x1D: true, 0x1F: true, 0x22: true, 0x24: true, 0x25: true, 0x26: true, 0x27: true,
}

func (s *section) checkLanguage() string {
	if !s.date {
		return ""
	}
	for _, v := range s.langs {
		id := v & 0xFFFF
		if id == langSystemDate || id == langSystemTime || id == 0 {
			continue
		}
		if cal := v >> 16 & 0xFF; cal > 1 || !gregorian[id&0x3FF] {
			return "language tag that may ask for another calendar"
		}
		if id&0x3FF == english {
			continue
		}
		for _, t := range s.toks {
			if (t.kind == kMonth || t.kind == kDay) && t.n > 2 || t.kind == kAMPM {
				return "month, weekday or AM/PM names in a language other than English"
			}
		}
	}
	return ""
}
