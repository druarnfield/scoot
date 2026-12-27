package conv

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"scoot-prototype/workbookreader/cell"
)

// why is the reason a value did not land. It is worded only for the failures
// that are kept.
type why uint8

const (
	fits why = iota
	isNull
	whyNotNumber
	whyNotWhole
	whyRange
	whyGroups
	whyBrackets
	whyTrailing
	whyPercent
	whyTwoSigns
	whyNotDuration
	whyNotDate
	whyNoSuchDay
	whyNoSuchTime
	whyOffset
	whyNoDate
	whyDateInTime
	whyTwoReadings
	whySerialZero
	whySerial60
	whySerialNegative
	whySerialPast
	whyNotTime
	whyNotYesNo
	whyNotOneOrZero
	whyBitReversed
	whyNotBool
	whyBool
	whyISODate
	whyErrorCell
	whyNoSavedValue
	whyTooLong
	whyOnlySpaces
	whyCannotShow
)

var reasons = [...]string{
	whyNotNumber:      "it is not a number",
	whyNotWhole:       "it is not a whole number",
	whyGroups:         "its thousands marks are not in groups of three",
	whyBrackets:       "it is in brackets",
	whyTrailing:       "its minus sign is at the end",
	whyPercent:        "it has a percent sign",
	whyTwoSigns:       "it is marked negative twice",
	whyNotDuration:    "it is not h:mm or h:mm:ss",
	whyNoSuchDay:      "there is no such day",
	whyNoSuchTime:     "there is no such time",
	whyOffset:         "it has a time zone offset",
	whyNoDate:         "it has a time and no date",
	whyDateInTime:     "it has a date, which a time column does not take",
	whyTwoReadings:    "it can be read as two different dates or times",
	whySerialZero:     "it is stored as day 0, which is not a date",
	whySerial60:       "it is stored as day 60, which Excel has as 29 February 1900, a day that never was",
	whySerialNegative: "it is stored as a negative number, which is not a date or a time",
	whySerialPast:     "it is stored as a number past 9999-12-31",
	whyNotTime:        "it is stored as a number of 1 or more, which is a day or longer",
	whyNotYesNo:       "it is not a yes or a no",
	whyNotOneOrZero:   "it is stored as a number other than 1 or 0",
	whyBitReversed:    "it is stored as a number that the lists of yes and no words give the other meaning",
	whyNotBool:        "the workbook has a boolean cell that is not 1 or 0",
	whyBool:           "it is a boolean cell",
	whyISODate:        "it is a date cell",
	whyErrorCell:      "it is an error cell",
	whyNoSavedValue:   "its formula has no saved value",
	whyOnlySpaces:     "it holds only spaces",
	whyCannotShow:     "scoot cannot show it as Excel does",
}

func (c *Column) reason(v cell.Value, w why) string {
	switch w {
	case whyTooLong:
		unit := "characters"
		if c.typ.name[0] == 'n' {
			unit = "UTF-16 code units"
		}
		return fmt.Sprintf("it is longer than %d %s", c.typ.n, unit)
	case whyRange:
		return "it is outside " + c.bounds()
	case whyNotDate:
		if len(c.formats) > 0 {
			return "it is not ISO text and fits none of the formats declared"
		}
		return "it is not ISO text"
	case whyNotNumber:
		b := bytes.TrimLeft(bytes.TrimSpace(v.Raw), "(+-")
		for _, s := range c.num.symbols {
			if bytes.HasPrefix(b, s) && len(b) > len(s) {
				return fmt.Sprintf("the symbol %s is not at either end of it", s)
			}
		}
	}
	return reasons[w]
}

func (c *Column) bounds() string {
	switch c.typ.name {
	case "tinyint":
		return "0 to 255"
	case "smallint":
		return "-32768 to 32767"
	case "int":
		return "-2147483648 to 2147483647"
	case "bigint":
		return "-9223372036854775808 to 9223372036854775807"
	case "money":
		return "-922337203685477.5808 to 922337203685477.5807"
	case "smallmoney":
		return "-214748.3648 to 214748.3647"
	case "decimal", "numeric":
		return fmt.Sprintf("the %d digits before the point that %s holds", c.typ.n-c.typ.scale, c.typ)
	case "datetime":
		return "1753-01-01 to 9999-12-31"
	case "smalldatetime":
		return "1900-01-01 to 2079-06-06"
	case "date", "datetime2":
		return "0001-01-01 to 9999-12-31"
	}
	return "what " + c.typ.String() + " holds"
}

const shownLength = 60

func (c *Column) fail(v cell.Value, row int32, w why) {
	c.Failed++
	if len(c.Failures) >= Kept {
		return
	}
	s := string(v.Raw)
	if utf8.RuneCountInString(s) > shownLength {
		s = string([]rune(s)[:shownLength]) + "..."
	}
	c.Failures = append(c.Failures, Failure{Row: row, Value: s, Reason: c.reason(v, w), Key: c.key(v, w)})
}

// ---- the key that would have made it fit ----

// fitsWith tries the value again under a changed declaration, so a key is
// named only when it works.
func (c *Column) fitsWith(v cell.Value, change func(*Spec)) bool {
	s := c.spec
	s.Negative, s.Symbols, s.Formats = slices.Clone(s.Negative), slices.Clone(s.Symbols), slices.Clone(s.Formats)
	change(&s)
	try, err := NewColumn(s, c.book)
	return err == nil && try.add(v) == fits
}

func (c *Column) key(v cell.Value, w why) string {
	switch w {
	case whyNoSavedValue, whyTooLong, whyTwoReadings, whyNotBool, whyBool, whyISODate, whyOnlySpaces, whyCannotShow, whyBitReversed:
		return ""
	case whyErrorCell:
		return fmt.Sprintf("null_words: [%q]", v.Raw)
	case whySerialZero:
		// What a lookup of an empty cell leaves, shown as 00/01/1900.
		if s, w := c.shown(v); w == fits && strings.TrimSpace(s) != "" {
			return fmt.Sprintf("null_words: [%q]", strings.TrimSpace(s))
		}
	}
	text := strings.TrimSpace(string(v.Raw))
	if v.Kind == cell.Text && slices.Contains([]string{"-", "--", "–", "—", "?", "n/a", "na", "null", "nil", "none", "nan", "tbc", "tbd", "#n/a", "#ref!", "#value!", "#div/0!", "#name?", "#num!", "#null!"}, strings.ToLower(text)) {
		return fmt.Sprintf("null_words: [%q]", text)
	}
	switch c.fam {
	case famDate, famStamp, famTime:
		return c.formatKey(v)
	case famBit:
		if v.Kind == cell.Text {
			return fmt.Sprintf("yes: or no:, with %q in the list", text)
		}
	case famInt, famDecimal, famFloat:
		if v.Kind == cell.Text {
			return c.numberKey(v, text)
		}
	}
	return ""
}

func (c *Column) numberKey(v cell.Value, text string) string {
	if strings.Contains(text, ":") {
		var units []string
		for _, unit := range []string{"hours", "minutes", "seconds", "days"} {
			if c.fitsWith(v, func(s *Spec) { s.Duration, s.Percent = unit, false }) {
				units = append(units, "duration: "+unit)
			}
		}
		return strings.Join(units, " or ")
	}

	// What the text shows it needs, whatever its marks are.
	var needs []string
	var changes []func(*Spec)
	need := func(key string, change func(*Spec)) {
		needs, changes = append(needs, key), append(changes, change)
	}
	core := text
	for range 2 { // one at either end
		if sym := c.undeclaredSymbol(core); sym != "" {
			need(fmt.Sprintf("symbols: [%q]", sym), func(s *Spec) { s.Symbols = append(s.Symbols, sym) })
			core = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(core, sym), sym))
		}
	}
	if strings.Contains(core, "(") && !c.num.brackets {
		need("negative: [brackets]", func(s *Spec) { s.Negative = append(s.Negative, "brackets") })
	}
	if len(core) > 1 && strings.HasSuffix(core, "-") && !c.num.trailing {
		need("negative: [trailing_minus]", func(s *Spec) { s.Negative = append(s.Negative, "trailing_minus") })
	}
	if strings.Contains(core, "%") && !c.spec.Percent {
		need("percent: true", func(s *Spec) { s.Percent = true })
	}

	type marks struct{ decimal, thousands string }
	now := marks{string(c.num.decimal), string(c.num.thousands)}
	present := []string{}
	for _, m := range []string{",", ".", " ", "\u00a0", "\u202f", "'", "’"} {
		if strings.Contains(core, m) {
			present = append(present, m)
		}
	}
	one, both := []marks{}, []marks{}
	for _, m := range present {
		one = append(one, marks{now.decimal, m})
		if m == "," || m == "." {
			one = append(one, marks{m, now.thousands})
			for _, t := range present {
				both = append(both, marks{m, t})
			}
		}
	}
	for _, tries := range [][]marks{{now}, one, both} {
		var keys []string
		for _, m := range tries {
			if !c.fitsWith(v, func(s *Spec) {
				for _, change := range changes {
					change(s)
				}
				s.DecimalMark, s.ThousandsMark = m.decimal, m.thousands
			}) {
				continue
			}
			all := slices.Clone(needs)
			if m.thousands != now.thousands {
				all = append(all, fmt.Sprintf("thousands_mark: %q", m.thousands))
			}
			if m.decimal != now.decimal {
				all = append(all, fmt.Sprintf("decimal_mark: %q", m.decimal))
			}
			if key := strings.Join(all, " and "); key != "" && !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
		if len(keys) > 0 {
			return strings.Join(keys, " or ")
		}
	}
	return ""
}

// undeclaredSymbol is a currency sign or up to three letters at one end.
func (c *Column) undeclaredSymbol(text string) string {
	symbol := func(r rune) bool { return unicode.Is(unicode.Sc, r) || unicode.IsLetter(r) }
	head := text[:len(text)-len(strings.TrimLeftFunc(text, symbol))]
	tail := text[len(strings.TrimRightFunc(text, symbol)):]
	for _, s := range []string{head, tail} {
		if n := utf8.RuneCountInString(s); n > 0 && n <= 3 && !slices.Contains(c.spec.Symbols, s) {
			return s
		}
	}
	return ""
}

var (
	dateFormats = []string{"d/M/yyyy", "M/d/yyyy", "d-M-yyyy", "M-d-yyyy", "d.M.yyyy", "yyyy/M/d", "yyyy-M-d", "yyyy.M.d",
		"d/M/yy", "M/d/yy", "d-M-yy", "d.M.yy", "d MMM yyyy", "d-MMM-yyyy", "d MMM yy", "d-MMM-yy", "d MMMM yyyy",
		"MMM d, yyyy", "MMMM d, yyyy", "yyyyMMdd"}
	timeFormats = []string{"H:mm", "H:mm:ss", "h:mm tt", "h:mm:ss tt", "h:mmtt", "HHmm", "HHmmss"}
)

func (c *Column) formatKey(v cell.Value) string {
	try := timeFormats
	if c.fam != famTime {
		try = slices.Clone(dateFormats)
		for _, d := range dateFormats {
			for _, t := range timeFormats {
				try = append(try, d+" "+t)
			}
		}
	}
	var keys []string
	for _, f := range try {
		if c.fitsWith(v, func(s *Spec) { s.Formats = append(s.Formats, f) }) {
			keys = append(keys, fmt.Sprintf("formats: [%q]", f))
		}
	}
	return strings.Join(keys, " or ")
}
