package conversion

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// why is the reason a value did not land. It is worded only for the values
// that are kept.
type why uint8

const (
	fits why = iota
	isNull
	whyNotNumber
	whyNotWhole
	whyRange
	whyNotDate
	whyNoSuchDay
	whyNoSuchTime
	whyOffset
	whyNoDate
	whyDateInTime
	whyNotYesNo
	whyTooLong
)

var reasons = [...]string{
	whyNotNumber:  "is not a number written as digits, with a sign before them, one point and an exponent at most",
	whyNotWhole:   "is not a whole number",
	whyNotDate:    "is not ISO text, as 2026-12-27, 2026-12-27 14:05:00 and 14:05 are",
	whyNoSuchDay:  "names a day that never was",
	whyNoSuchTime: "names a time that never was",
	whyOffset:     "has a time zone offset, which scoot does not take",
	whyNoDate:     "has a time and no date",
	whyDateInTime: "has a date, which a time column does not take",
	whyNotYesNo:   "is not a yes or a no: true, false, yes, no, y, n, 1 or 0",
}

func (c *Column) reason(w why) string {
	switch w {
	case whyTooLong:
		unit := "characters"
		if c.wideUnits {
			unit = "UTF-16 code units"
		}
		return fmt.Sprintf("is longer than %d %s", c.length, unit)
	case whyRange:
		return "is outside " + c.bounds()
	}
	return reasons[w]
}

func (c *Column) bounds() string {
	switch c.typ.Name {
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
		precision, scale, _ := c.typ.PrecisionScale()
		return fmt.Sprintf("the %d digits before the point that %s holds", precision-scale, c.typ)
	case "datetime":
		return "1753-01-01 to 9999-12-31"
	case "smalldatetime":
		return "1900-01-01 to 2079-06-06"
	case "date", "datetime2":
		return "0001-01-01 to 9999-12-31"
	}
	return "what " + c.typ.String() + " holds"
}

// shownLength is how much of a value that did not fit is kept.
const shownLength = 60

func (c *Column) fail(raw []byte, at Place, w why) {
	c.failed++
	if len(c.failures) >= Kept {
		return
	}
	s := strings.ToValidUTF8(string(raw), "\uFFFD")
	if utf8.RuneCountInString(s) > shownLength {
		s = string([]rune(s)[:shownLength]) + "..."
	}
	c.failures = append(c.failures, Misfit{File: c.file, Place: at, Value: s, Reason: c.reason(w)})
}

// Report says of a column, by the name its pipeline gives it, how many of
// its values did not fit its type, and the first of them: each by its data
// file and its place there, with the value and why. It is empty for a column
// whose every value fitted.
func (c *Column) Report(name string) string {
	if c.failed == 0 {
		return ""
	}
	var b strings.Builder
	if c.failed == 1 {
		fmt.Fprintf(&b, "%s: 1 value does not fit %s.", name, c.typ)
	} else {
		fmt.Fprintf(&b, "%s: %d values do not fit %s.", name, c.failed, c.typ)
	}
	for i, m := range c.failures {
		sep := " "
		if i > 0 {
			sep = "; "
		}
		fmt.Fprintf(&b, "%s%s, %s: %s %s", sep, m.File, m.Place, strconv.Quote(m.Value), m.Reason)
	}
	if more := c.failed - int64(len(c.failures)); more > 0 {
		fmt.Fprintf(&b, "; and %d more", more)
	}
	b.WriteString(".")
	return b.String()
}
