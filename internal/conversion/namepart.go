package conversion

import (
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
)

// NamePart reads the text of one name part of a file pattern, or of a sheet
// pattern, as the type its column has (ADR 0024): text, which lands exactly
// as matched; a whole number, of digits alone; or a date with one format.
// It is a stricter reader than a column's: nothing is trimmed, no null word
// is matched, and no key of the format's block holds for it. It is not safe
// for two goroutines.
type NamePart struct {
	column *Column
	// written is the date's format as the pipeline gives it, and format what
	// it says; empty and nil for any other type.
	written string
	format  *format
}

// NamePartProblems are the faults of a name part's type and format. It is
// empty for a type scoot cannot write at all, which NewNamePart refuses.
func NamePartProblems(typ, format string) []Problem {
	c, err := typed(typ)
	if err != nil {
		// binary and varbinary are types, and in no family.
		if t, err := definition.ParseWritableType(typ); err == nil {
			return []Problem{notOfANamePart(t.String())}
		}
		return nil
	}
	var p problems
	switch {
	case c.fam != famText && c.fam != famInt && c.fam != famDate:
		return []Problem{notOfANamePart(c.typ.String())}
	case c.fam == famDate && format == "":
		p.add("type", -1, "a date in a name needs format:, how it is written there, such as yyyy-MM")
	case c.fam == famDate:
		if _, err := parseFormatOf(format, lacksInName); err != nil {
			p.add("format", -1, "%v", err)
		}
	case format != "":
		p.add("format", -1, "only a name part that is a date takes format, and %s is not one", c.typ)
	}
	return p
}

// NewNamePart makes the reader of a name part. The error is of a type scoot
// cannot write, or the first of NamePartProblems.
func NewNamePart(typ, format string) (*NamePart, error) {
	if problems := NamePartProblems(typ, format); len(problems) > 0 {
		return nil, problems[0]
	}
	c, err := typed(typ)
	if err != nil {
		return nil, err
	}
	part := &NamePart{column: c, written: format}
	if c.fam == famDate {
		part.format, _ = parseFormatOf(format, lacksInName) // it has no problem
	}
	return part, nil
}

// Type is the part's type, as scoot spells it.
func (p *NamePart) Type() string { return p.column.Type() }

// Read reads the text of the part in one name. value is what it stands for,
// written as DuckDB casts text to the type: the text itself, digits without
// leading zeros, or yyyy-MM-dd. reason is empty where the text fits, and
// otherwise says why it does not, as the rest of a sentence that starts with
// the text.
func (p *NamePart) Read(text string) (value, reason string) {
	c := p.column
	c.NextBatch()
	switch c.fam {
	case famText:
		if w := c.landText([]byte(text)); w != fits {
			return "", c.reason(w)
		}
		return text, ""
	case famInt:
		return p.number(text)
	}
	return p.date(text)
}

func (p *NamePart) number(text string) (value, reason string) {
	for i := range len(text) {
		if text[i]-'0' > 9 {
			return "", "is not a whole number written as digits alone"
		}
	}
	digits := strings.TrimLeft(text, "0")
	if len(digits) == 0 {
		return "0", ""
	}
	// A bigint has 19 digits, so more are of no integer type.
	if len(digits) > 19 {
		return "", p.column.reason(whyRange)
	}
	if w := p.column.addText([]byte(digits), false); w != fits {
		return "", p.column.reason(w)
	}
	return digits, ""
}

func (p *NamePart) date(text string) (value, reason string) {
	var m moment
	switch p.format.read([]byte(text), &m) {
	case fits:
		return time.Unix(m.days*86_400, 0).UTC().Format(time.DateOnly), ""
	case whyWrongWeekday:
		return "", reasons[whyWrongWeekday]
	case whyNoSuchDay:
		return "", "is no date of the calendar, read as " + p.written
	}
	return "", "does not fit the format " + p.written
}

// lacksInName says what a name part's format holds too much or too little
// of, or nothing: a date that may leave out its day, or its day and month,
// and no time.
func lacksInName(seen map[byte]int) string {
	switch {
	case seen['H']+seen['h']+seen['m']+seen['s']+seen['f']+seen['t'] != 0:
		return "holds a time, and a name part is a date alone"
	case len(seen) == 0:
		return "holds no letter of a date"
	case seen['y'] == 0:
		return "holds no year: a date in a name needs one, and may leave out the day, or the day and the month"
	case seen['w'] != 0 && seen['d'] == 0:
		return "holds a weekday's name and no day"
	case seen['d'] != 0 && seen['M'] == 0:
		return "holds a day and no month"
	}
	return ""
}

// notOfANamePart is the problem of a type a column may have and a name part
// may not.
func notOfANamePart(typ string) Problem {
	return Problem{Key: "type", Item: -1, Message: "type: " + typ + " is not a type a name part takes: " +
		"it is text (char, varchar, nchar or nvarchar), a whole number (tinyint, smallint, int or bigint) or a date"}
}
