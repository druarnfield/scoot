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
	// isNull is text that holds no value, and isNullWord a null word.
	isNull
	isNullWord
	whyNotNumber
	whyNotWhole
	whyRange
	whyGroups
	whyBrackets
	whyTrailing
	whyPercent
	whyTwoSigns
	whyNotDuration
	whyTwoReadings
	whyWrongWeekday
	whyNotUUID
	whyAbsent
	whyEmpty
	whyNullWord
	whyNotDate
	whyNoSuchDay
	whyNoSuchTime
	whyOffset
	whyNoDate
	whyDateInTime
	whyNotYesNo
	whyTooLong
	whySerialZero
	whySerial60
	whySerialNegative
	whySerialPast
	whyNotTimeOfDay
	whyNoSerials
	whyNoSerialsNoFormat
	whyNotOneOrZero
	whyBoolCell
	whyDateCell
	whyShortDate
	whySystemTag
	whyNotShown
	whyErrorCell
	whyNoSavedValue
	whyNotElapsed
	whyTooManyDigits
	whyStoredNotNumber
)

// notNullable ends the reason of a NULL in a column that takes none.
const notNullable = "and the column is declared nullable: false"

var reasons = [...]string{
	whyNotNumber:    "is not a number written as digits, with a sign before them, one point and an exponent at most",
	whyNotWhole:     "is not a whole number",
	whyGroups:       "has thousands marks that are not between groups of three digits",
	whyBrackets:     "is in brackets",
	whyTrailing:     "has its minus sign at the end",
	whyPercent:      "has a percent sign",
	whyTwoSigns:     "is marked negative twice",
	whyNotDuration:  "is not a duration written as h:mm or h:mm:ss",
	whyTwoReadings:  "can be read as two different dates or times, and the order of formats never decides",
	whyWrongWeekday: "names a weekday that its date is not",
	whyNotUUID:      "is not in the form 8-4-4-4-12, as 0f8fad5b-d9cb-469f-a165-70867728950e is, without braces",
	whyAbsent:       "there is no value, " + notNullable,
	whyEmpty:        "holds no value, " + notNullable,
	whyNullWord:     "is a null word, " + notNullable,
	whyNotDate:      "is not ISO text, as 2026-12-27, 2026-12-27 14:05:00 and 14:05 are",
	whyNoSuchDay:    "names a day that never was",
	whyNoSuchTime:   "names a time that never was",
	whyOffset:       "has a time zone offset, which scoot does not take",
	whyNoDate:       "has a time and no date",
	whyDateInTime:   "has a date, which a time column does not take",
	whyNotYesNo:     "is not a yes or a no: true, false, yes, no, y, n, 1 or 0",

	whySerialZero:        "is stored as day 0, which is no date",
	whySerial60:          "is stored as day 60, which Excel has as 29 February 1900, a day that never was",
	whySerialNegative:    "is stored as a negative number, which is no date and no time",
	whySerialPast:        "is stored as a day after 9999-12-31",
	whyNotTimeOfDay:      "is stored as a number of 1 or more, which is a day or longer and no time of day",
	whyNoSerials:         "is a stored number, and the column declares serials: false, so no stored number in it is a date",
	whyNoSerialsNoFormat: "is a stored number that fits none of the formats declared, and the column declares serials: false",
	whyNotOneOrZero:      "is stored as a number other than 1 or 0",
	whyBoolCell:          "is a boolean cell, which fits bit and text only",
	whyDateCell:          "is a date cell, which a bit column does not take",
	whyErrorCell:         "is an error cell",
	whyNoSavedValue:      "the cell's formula has no saved value: open the workbook in Excel and save it",
	whyNotElapsed:        "is a stored number in a cell whose number format is no time format, so it is no stored duration: where hours are typed as plain numbers, declare a number column with no duration",
	whyTooManyDigits:     "is a stored number of 16 digits or more, which a cell does not hold exactly: a number that long must be stored as text",
	whyStoredNotNumber:   "is stored as a number and is not one",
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
		if c.durUnit != 0 && c.fam == famFloat {
			return "is longer than a duration scoot reads"
		}
		return "is outside " + c.bounds()
	case whyNotNumber:
		if c.num.keyed {
			return "is not a number as the keys of its column take one"
		}
	case whyNotDate:
		if len(c.formats) > 0 {
			return "is not ISO text and fits none of the formats declared"
		}
	case whyShortDate, whySystemTag, whyNotShown:
		return c.notShown(w)
	case whyNotYesNo:
		if c.keys.Yes != nil {
			return "is not one of the words declared for yes and for no"
		}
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

// Misfit is one value that did not fit its column's type.
type Misfit struct {
	// File is the data file's name, and Place where the value is in it.
	File  string
	Place Place
	// Value is the value as the file holds it, cut at 60 characters. Absent
	// says there was none at all.
	Value  string
	Absent bool
	// Reason says why it does not fit, as the rest of a sentence that
	// starts with the value: "is not a number".
	Reason string
	// Key is the key that would have made it fit, as a pipeline file writes
	// it, found by trying it; empty where none was found. Where more than
	// one would, they are joined with "or". Misfits and Report fill it.
	Key string

	// What trying a key needs: the whole value, how it lands, and why it
	// did not fit. tried says Key is worked out.
	raw    string
	spaced bool
	kind   Kind
	why    why
	tried  bool
}

// Shown is a value as a Misfit keeps it.
func Shown(raw string) string {
	s := strings.ToValidUTF8(raw, "\uFFFD")
	if utf8.RuneCountInString(s) > shownLength {
		s = string([]rune(s)[:shownLength]) + "..."
	}
	return s
}

func (c *Column) fail(v text, at Place, w why) {
	c.failed++
	if len(c.failures) >= Kept {
		return
	}
	c.failures = append(c.failures, Misfit{
		File: c.file, Place: at, Value: Shown(string(v.raw)), Absent: v.absent || v.kind == NoSavedValue, Reason: c.reason(w),
		raw: string(v.raw), spaced: v.spaced, kind: v.kind, why: w,
	})
}

// String is the misfit in the words of a report, without its place: the
// value, why it does not fit, and the key that would have made it.
func (m Misfit) String() string {
	said := m.Reason
	if !m.Absent {
		said = strconv.Quote(m.Value) + " " + said
	}
	if m.Key != "" {
		said += "; declare " + m.Key
	}
	return said
}

// Report says of a column, by the name its pipeline gives it, how many of
// its values did not fit its type, and the first of them. It is empty for a
// column whose every value fitted.
func (c *Column) Report(name string) string {
	count, first := c.Misfits()
	return Report(name, c.Type(), Misfits{Count: count, First: first})
}

// Report says of a column of a declared type how many of its values did not
// fit, and the first of them: each by its data file and its place there,
// with the value, why, and the key that would have made it fit. It is empty
// when there is none.
func Report(name, typ string, m Misfits) string {
	return report(name, typ, m, func(f Misfit) string { return ": " + f.String() })
}

// Places is Report without the values: how many did not fit, and the data
// file and place of each of the first, with nothing a cell held.
func Places(name, typ string, m Misfits) string {
	return report(name, typ, m, func(Misfit) string { return "" })
}

func report(name, typ string, m Misfits, said func(Misfit) string) string {
	if m.Count == 0 {
		return ""
	}
	var b strings.Builder
	if m.Count == 1 {
		fmt.Fprintf(&b, "%s: 1 value does not fit %s.", name, typ)
	} else {
		fmt.Fprintf(&b, "%s: %d values do not fit %s.", name, m.Count, typ)
	}
	for _, f := range m.First {
		fmt.Fprintf(&b, " %s, %s%s.", f.File, f.Place, said(f))
	}
	if more := m.Count - int64(len(m.First)); more > 0 {
		fmt.Fprintf(&b, " And %d more.", more)
	}
	return b.String()
}
