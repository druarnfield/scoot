// Package numfmt renders a stored number as Excel shows it under a cell's
// number format. Prototype for issue #381; en-US reading throughout.
//
// The rule of the package is never to guess: a construct that is not
// implemented exactly is refused with a *RefusedError that names it, by Parse
// where the code alone tells, by Render where it depends on the value.
package numfmt

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// RefusedError says that a format code, or a value under it, is not rendered.
type RefusedError struct {
	Code      string // the format code
	Construct string // what is refused, the same words for every code
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("number format %q: %s", e.Code, e.Construct)
}

// builtin is the table of ECMA-376 Part 1, 18.8.30, for all languages. The ids
// it does not list for all languages (5-8, 23-36, 41-44, 50-81) are left out:
// what they show depends on the language or currency of the viewer.
var builtin = map[int]string{
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00",
	9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	14: "mm-dd-yy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy",
	18: "h:mm AM/PM", 19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss", 22: "m/d/yy h:mm",
	37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)",
	39: "#,##0.00;(#,##0.00)", 40: "#,##0.00;[Red](#,##0.00)",
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@",
}

// viewerBuiltin holds the built-in codes that Excel replaces by the viewer's
// regional settings, as ECMA-376 writes them and as an en-US Excel shows them.
// Only the code reaches Parse, so a custom format spelled the same is flagged too.
var viewerBuiltin = map[string]bool{
	builtin[14]: true, builtin[22]: true, "m/d/yyyy": true, "m/d/yyyy h:mm": true,
	builtin[37]: true, builtin[38]: true, builtin[39]: true, builtin[40]: true,
}

// Builtin returns the format code of a built-in numFmtId, per ECMA-376 18.8.30.
func Builtin(id int) (code string, ok bool) {
	code, ok = builtin[id]
	return code, ok
}

// IsDate reports whether a format code shows a number as a date or time.
func IsDate(code string) bool {
	for _, raw := range splitSections(code) {
		if scan(raw).date {
			return true
		}
	}
	return false
}

type kind uint8

const (
	kLit      kind = iota // s
	kPad                  // the space of _x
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

type section struct {
	toks       []token
	cond       *condition
	date       bool
	digits     bool // has a digit placeholder
	general    bool
	text       bool // has @
	nInt       int
	nFrac      int
	scale      int // power of ten the value is multiplied by
	group      bool
	exp        bool
	timeRes    int64 // microseconds shown times are rounded to; 0 when no time is shown
	twelve     bool  // AM/PM
	langs      []uint32
	systemDate bool
}

// Format is a parsed format code. It is safe for concurrent use.
type Format struct {
	code   string
	num    []section // sections that numbers use, 0 to 3
	text   *section  // the section text uses, nil when text is shown as it is
	locale bool
}

// LocaleDependent reports whether Excel shows the format by the regional
// settings of whoever opens the workbook, so that the en-US reading rendered
// here is one of several right ones.
func (f *Format) LocaleDependent() bool { return f.locale }

// Parse compiles a format code once.
func Parse(code string) (*Format, error) {
	refuse := func(c string) (*Format, error) { return nil, &RefusedError{code, c} }
	if code == "" {
		return refuse("empty format code")
	}
	raws := splitSections(code)
	if len(raws) > 4 {
		return refuse("more than four sections")
	}
	f := &Format{code: code, locale: viewerBuiltin[code]}
	secs := make([]section, len(raws))
	for i, raw := range raws {
		if c := secs[i].parse(raw); c != "" {
			return refuse(c)
		}
		if secs[i].systemDate {
			f.locale = true
		}
		if secs[i].text && i != len(secs)-1 {
			return refuse("@ in a section that is not the last")
		}
	}
	last := &secs[len(secs)-1]
	if len(secs) == 4 || last.text {
		if last.digits || last.date || last.cond != nil {
			return refuse("a number, date or condition in the text section")
		}
		for i := range last.toks { // General shows a text as it is
			if last.toks[i].kind == kGeneral {
				last.toks[i].kind = kText
			}
		}
		f.text, secs = last, secs[:len(secs)-1]
	}
	f.num = secs
	switch {
	case len(secs) == 3 && secs[2].cond != nil:
		return refuse("condition on the third section")
	case len(secs) > 1 && secs[0].cond == nil && secs[1].cond != nil:
		return refuse("condition on the second section only")
	case len(secs) == 3 && secs[0].cond != nil && secs[1].cond == nil:
		return refuse("condition on the first of three sections only")
	}
	return f, nil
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

func hasFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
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

// parse fills the section; it returns what it refuses, or "".
func (s *section) parse(raw string) string {
	what := scan(raw)
	if what.date && what.general {
		return "General together with a date"
	}
	if what.digits && what.general {
		return "General together with digit placeholders"
	}
	if what.digits && !what.date && what.slash {
		return "fraction (?/?)"
	}
	s.date, s.general, s.digits = what.date, what.general, what.digits && !what.date
	point := false
	for i := 0; i < len(raw); {
		next := skip(raw, i)
		c := raw[i]
		switch {
		case c == '"':
			if next-i < 2 || raw[next-1] != '"' {
				return "quote that is not closed"
			}
			s.lit(raw[i+1 : next-1])
		case c == '\\' || c == '_' || c == '*':
			if next == i+1 {
				return fmt.Sprintf("%c with nothing after it", c)
			}
			if c == '\\' {
				s.lit(raw[i+1 : next])
			} else if c == '_' {
				s.add(token{kind: kPad})
			} // the fill of * takes no width: TEXT() and a saved CSV drop it
		case c == '[':
			if raw[next-1] != ']' {
				return "bracket that is not closed"
			}
			if r := s.bracket(raw[i+1 : next-1]); r != "" {
				return r
			}
		case hasFold(raw[i:], "General"):
			if len(s.toks) > 0 && s.has(kGeneral) {
				return "General twice"
			}
			s.add(token{kind: kGeneral})
			next = i + len("General")
		case c == '@':
			s.text = true
			s.add(token{kind: kText})
		case s.date:
			n, r := s.parseDate(raw[i:])
			if r != "" {
				return r
			}
			next = i + n
		case c == '0' || c == '#' || c == '?':
			if s.exp {
				return "digit placeholder after the exponent"
			}
			if point {
				s.nFrac++
				s.add(token{kind: kFrac, ph: c})
			} else {
				s.nInt++
				s.add(token{kind: kInt, ph: c})
			}
		case c == '.' && s.digits:
			if point || s.exp {
				return "second decimal point"
			}
			point = true
			s.add(token{kind: kPoint})
		case c == ',' && s.digits:
			for next < len(raw) && raw[next] == ',' {
				next++
			}
			if i == 0 || !strings.ContainsRune("0#?", rune(raw[i-1])) || len(s.toks) == 0 ||
				s.toks[len(s.toks)-1].kind != kInt && s.toks[len(s.toks)-1].kind != kFrac {
				return "comma that does not follow a digit placeholder"
			}
			if next < len(raw) && strings.IndexByte("0#?", raw[next]) >= 0 {
				if point || next-i > 1 {
					return "comma among the fraction digits, or two in a row"
				}
				s.group = true
			} else {
				if s.scale != 0 {
					return "scaling commas in two places"
				}
				s.scale -= 3 * (next - i)
				rest := raw[next:]
				if r := scan(rest); r.digits && rest[0] != '.' {
					return "digit placeholder after a scaling comma"
				}
			}
		case c == '%':
			s.lit("%")
		case c == 'E' && s.digits && i+1 < len(raw) && (raw[i+1] == '+' || raw[i+1] == '-'):
			for next = i + 2; next < len(raw) && raw[next] == '0'; next++ {
			}
			if s.exp || next == i+2 {
				return "exponent without a 0 placeholder"
			}
			s.exp = true
			s.add(token{kind: kExp, ph: raw[i+1], n: next - i - 2})
		default:
			r, n := utf8.DecodeRuneInString(raw[i:])
			if r == utf8.RuneError {
				return "bytes that are not UTF-8"
			}
			if r < utf8.RuneSelf && !strings.ContainsRune(bareLiterals, r) {
				return fmt.Sprintf("unquoted character %q", r)
			}
			s.lit(raw[i : i+n])
			next = i + n
		}
		i = next
	}
	return s.check(raw)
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
	}
	if s.date {
		if r := s.resolveMinutes(); r != "" {
			return r
		}
	}
	return s.checkLanguage()
}

// bracket takes a colour, a condition, an elapsed time or a currency and
// locale tag.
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
	if body != "" && strings.IndexByte("<>=", body[0]) >= 0 {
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
	if body != "" && body[0] == '$' {
		text, tag, tagged := strings.Cut(body[1:], "-")
		s.lit(text)
		if tagged {
			return s.localeTag(tag)
		}
		return ""
	}
	if strings.HasPrefix(low, "dbnum") {
		return "[DBNum] (numbers in East Asian numerals)"
	}
	return "bracket [" + body + "]"
}

const (
	langSystemDate = 0xF800
	langSystemTime = 0xF400
)

// localeTag reads what follows the hyphen of [$-409]: hexadecimal, the digits
// shown in the top byte, the calendar in the next, then a Windows language id.
func (s *section) localeTag(tag string) string {
	switch low := strings.ToLower(tag); {
	case low == "x-sysdate":
		tag = "F800"
	case low == "x-systime":
		tag = "F400"
	case low == "en-us":
		tag = "409"
	}
	v, err := strconv.ParseUint(tag, 16, 32)
	if err != nil {
		return "locale tag [$-" + tag + "]"
	}
	if v>>24 > 1 {
		return "locale tag that asks for other digits than 0-9"
	}
	if id := v & 0xFFFF; id == langSystemDate || id == langSystemTime {
		s.systemDate = true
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
			return "locale tag that may ask for another calendar"
		}
		for _, t := range s.toks {
			named := t.kind == kMonth && t.n > 2 || t.kind == kDay && t.n > 2
			if named && id&0x3FF != 0x09 || t.kind == kAMPM && id != 0x0409 {
				return "month, day or AM/PM names in a language other than English"
			}
		}
	}
	return ""
}
