// Package numshown renders the number as shown: the text a stored number
// makes under its cell's number format, which a text column loads from a
// cell that holds a number (ADRs 0026, 0027 and 0029).
//
// Excel has no single answer for what a cell shows, so scoot picks one
// reading of every number format, the same wherever a pipeline run is:
//
//   - a format is rendered as its code is written, with . and , as the code
//     has them and month names in English;
//   - General shows the stored value in plain digits, at 15 significant
//     digits;
//   - padding (_) and fill (*) show nothing, and the text is trimmed;
//   - a format that says "the system's date" and no more is refused: the
//     built-in formats 14 and 22, which Rules.ShortDate then says how to
//     write, and the tags [$-F800] and [$-F400], which nothing does;
//   - what cannot be shown exactly is refused, never guessed: a fraction, a
//     [DBNum] format, an era year, a month name under a tag that is not
//     English, and a built-in format the viewer's language or currency
//     decides.
//
// A refusal is a *Refused, which names the format and says what of it is
// not shown. Read refuses what the format alone tells, and Show what
// depends on the value.
//
// It is pure: it imports the standard library only, and reads no file.
package numshown

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Viewer says whose settings a refused format is shown by.
type Viewer uint8

const (
	// NoViewer is a refusal of something else.
	NoViewer Viewer = iota
	// ShortDateOfViewer is built-in format 14 or 22: the short date of
	// whoever opens the workbook, which Rules.ShortDate says how to write.
	ShortDateOfViewer
	// SystemTag is the tag [$-F800] or [$-F400]: the system's long date or
	// its time, which nothing says how to write.
	SystemTag
)

// Refused says a number is not shown under its format.
type Refused struct {
	// Format names the format as a message does: its code in quotes, or
	// "built-in format 14".
	Format string
	// Why is what of the format, or of the value under it, is not shown:
	// the same words for every format.
	Why    string
	Viewer Viewer
}

func (e *Refused) Error() string { return "number format " + e.Format + ": " + e.Why }

// Format is a number format, read once. It is safe for several goroutines.
type Format struct {
	id   int
	code string
	// num are the sections a number uses, 0 to 3, and text the one text
	// uses. With no num section a number is shown as General shows it.
	num  []section
	text *section
	// refused is why no number is shown under the format, whatever the
	// number; nil where some are.
	refused *Refused
	viewer  Viewer
	date    bool
	// named says the format is named by its number and not by its code.
	named bool
}

// Rules are what a pipeline says of how numbers are shown.
type Rules struct {
	// Date1904 says the workbook counts its dates from 1904.
	Date1904 bool
	// ShortDate is how built-in formats 14 and 22 are shown; nil refuses
	// them.
	ShortDate *ShortDate
}

// ShortDate is how the system's short date is written, for the built-in
// formats 14 and 22.
type ShortDate struct{ date, stamp *Format }

// NewShortDate reads how the short date is written, as the code of a number
// format that shows a date and no more: dd/mm/yyyy. Built-in format 14 is
// shown under it, and 22 as that date, a space and h:mm.
func NewShortDate(code string) (*ShortDate, error) {
	date := Read(-1, code)
	switch {
	case date.refused != nil:
		return nil, date.refused
	case len(date.num) != 1 || date.text != nil || !date.num[0].date || date.num[0].timeRes != 0:
		return nil, fmt.Errorf("%s is not a date and no more", date)
	}
	return &ShortDate{date: date, stamp: Read(-1, code+" h:mm")}, nil
}

// firstOwn is the first id of a format a workbook defines itself; those
// below it are Excel's.
const firstOwn = 164

// machineID says why Excel shows a built-in format by the settings of
// whoever opens the workbook, whatever code a workbook writes beside it.
func machineID(id int) (why string, date bool) {
	switch {
	case id >= 5 && id <= 8 || id == 42 || id == 44:
		return "Excel shows it with the currency of whoever opens the workbook", false
	case id >= 27 && id <= 36 || id >= 50 && id <= 58:
		return "Excel shows it by the language of whoever opens the workbook", true
	}
	return "", false
}

// Read reads a number format: the id a cell's style gives, and its code,
// the workbook's own or the one every language has for a built-in id, empty
// where there is none. It never fails: a format scoot does not show says so
// from Refusal and from every Show.
func Read(id int, code string) *Format {
	f := &Format{id: id, code: code}
	refuse := func(why string) *Format {
		f.refused = &Refused{Format: f.String(), Why: why, Viewer: f.viewer}
		return f
	}
	if id == 14 || id == 22 {
		f.viewer, f.date, f.named = ShortDateOfViewer, true, true
		return refuse("it is the short date of whoever opens the workbook")
	}
	if why, date := machineID(id); why != "" {
		f.date, f.named = date, true
		return refuse(why)
	}
	if code == "" {
		if f.named = id >= 0 && id < firstOwn; f.named {
			return refuse("it has no code in every language")
		}
		return refuse("its code is empty")
	}
	raws := splitSections(code)
	for _, raw := range raws {
		f.date = f.date || scan(raw).date
	}
	if len(raws) > 4 {
		return refuse("more than four sections")
	}
	secs := make([]section, len(raws))
	for i, raw := range raws {
		why := secs[i].parse(raw)
		if secs[i].systemDate {
			f.viewer = SystemTag
		}
		if why == "" && secs[i].text && i != len(secs)-1 {
			why = "@ in a section that is not the last"
		}
		if why != "" {
			return refuse(why)
		}
	}
	if f.viewer == SystemTag {
		return refuse("it is the long date or the time of whoever opens the workbook")
	}
	if why := f.sections(secs); why != "" {
		return refuse(why)
	}
	return f
}

// sections sorts a format's sections into those of a number and that of
// text, and says what of their conditions is not shown.
func (f *Format) sections(secs []section) string {
	last := &secs[len(secs)-1]
	if len(secs) == 4 || last.text {
		if last.digits || last.date || last.cond != nil {
			return "a number, date or condition in the text section"
		}
		f.text, secs = last, secs[:len(secs)-1]
	}
	f.num = secs
	switch {
	case len(secs) == 3 && secs[2].cond != nil:
		return "condition on the third section"
	case len(secs) > 1 && secs[0].cond == nil && secs[1].cond != nil:
		return "condition on the second section only"
	case len(secs) == 3 && secs[0].cond != nil && secs[1].cond == nil:
		return "condition on the first of three sections only"
	}
	return ""
}

// String names the format as a message does: its code in quotes, or its
// number where Excel shows it by that and not by a code.
func (f *Format) String() string {
	if f.named {
		return "built-in format " + strconv.Itoa(f.id)
	}
	return strconv.Quote(f.code)
}

// IsDate says the format shows a number as a date or a time.
func (f *Format) IsDate() bool { return f.date }

// ByViewer says the format is "the system's date" and no more: built-in 14
// or 22, or a tag of the system's long date or time.
func (f *Format) ByViewer() bool { return f.viewer != NoViewer }

// Refusal is why no number is shown under the format, a *Refused; nil
// where some are. Built-in formats 14 and 22 are refused here whatever a
// pipeline's short date.
func (f *Format) Refusal() error {
	if f.refused == nil {
		return nil
	}
	return f.refused
}

// Show appends a stored number as the format shows it, trimmed. On a
// refusal, a *Refused, dst is returned as it was.
func (f *Format) Show(dst []byte, v float64, r Rules) ([]byte, error) {
	if f.viewer == ShortDateOfViewer && r.ShortDate != nil {
		if f.id == 22 {
			return r.ShortDate.stamp.Show(dst, v, r)
		}
		return r.ShortDate.date.Show(dst, v, r)
	}
	if f.refused != nil {
		return dst, f.refused
	}
	refuse := func(why string) ([]byte, error) {
		return dst, &Refused{Format: f.String(), Why: why}
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return refuse("not a finite number")
	}
	if v == 0 {
		v = 0 // no negative zero
	}
	if len(f.num) == 0 { // a text format: a number shows as General
		return General(dst, v), nil
	}
	s, dropSign, why := f.choose(v)
	if why != "" {
		return refuse(why)
	}
	start := len(dst)
	out := dst
	switch {
	case s.date:
		out, why = s.showDate(out, v, r.Date1904)
	case v < 0 && !dropSign:
		// The sign goes before everything the section shows, its text too,
		// and stays when the digits round to zero.
		switch {
		case !s.digits && !s.general:
			why = "negative number under a single section of text alone"
		case s.padded:
			why = "negative number under a single section that starts with _"
		default:
			out = s.showNumber(append(out, '-'), -v)
		}
	default:
		out = s.showNumber(out, math.Abs(v))
	}
	if why != "" {
		return refuse(why)
	}
	return trim(out, start), nil
}

// trim takes the spaces from either end of what stands in b from start on.
func trim(b []byte, start int) []byte {
	for len(b) > start && b[len(b)-1] == ' ' {
		b = b[:len(b)-1]
	}
	lead := start
	for lead < len(b) && b[lead] == ' ' {
		lead++
	}
	return append(b[:start], b[lead:]...)
}

func (c *condition) holds(v float64) bool {
	switch c.op {
	case "<":
		return v < c.val
	case "<=":
		return v <= c.val
	case ">":
		return v > c.val
	case ">=":
		return v >= c.val
	case "=":
		return v == c.val
	}
	return v != c.val
}

// choose picks the section a number uses, and whether the section stands for
// the sign, so that the number is shown without one.
func (f *Format) choose(v float64) (s *section, dropSign bool, refused string) {
	first := &f.num[0]
	if first.cond == nil { // then no section has a condition
		switch {
		case len(f.num) == 1 || v > 0 || v == 0 && len(f.num) == 2:
			return first, false, ""
		case v == 0:
			return &f.num[2], false, ""
		case len(f.num) == 2 && len(f.num[1].toks) == 0:
			return nil, false, "negative number under an empty second section of two"
		}
		return &f.num[1], true, ""
	}
	c := first.cond
	if c.holds(v) {
		if v >= 0 {
			return first, false, ""
		}
		// Sources agree that the sign is dropped when only negative numbers
		// can meet the condition, and disagree otherwise. At the limit of a <=
		// or = the record of Excel's own output has the sign kept.
		if (c.op == "<" || c.op == "<=") && c.val <= 0 && v != c.val {
			return first, true, ""
		}
		return nil, false, "sign of a negative number under a condition"
	}
	if len(f.num) == 1 {
		return nil, false, "number that no section's condition takes"
	}
	second := &f.num[1]
	if second.cond == nil || second.cond.holds(v) {
		if v >= 0 {
			return second, false, ""
		}
		if (c.op == ">" || c.op == ">=") && c.val == 0 {
			return second, true, ""
		}
		return nil, false, "sign of a negative number under a condition"
	}
	if len(f.num) == 2 {
		return nil, false, "number that no section's condition takes"
	}
	return &f.num[2], false, ""
}

// AsRefused is the refusal an error of Show or of Refusal is.
func AsRefused(err error) (*Refused, bool) {
	var r *Refused
	ok := errors.As(err, &r)
	return r, ok
}

func hasFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}
