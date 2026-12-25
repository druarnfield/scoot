package source

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Overlap is how far below the watermark an extract starts, in the
// watermark's own unit: that many minutes, hours or days, or that much of a
// number. The zero Overlap is none.
type Overlap struct {
	count int
	// unit is minute, hour or day, and empty for a number.
	unit string
}

// OverlapSyntax is how an overlap is written: a whole number from 1 to
// 999,999, alone or followed by its unit.
const OverlapSyntax = `^[1-9][0-9]{0,5}( (minute|hour|day)s?)?$`

var overlapForm = regexp.MustCompile(OverlapSyntax)

// ParseOverlap reads an overlap as a pipeline file writes it. False says it
// is not written as one is.
func ParseOverlap(written string) (Overlap, bool) {
	if !overlapForm.MatchString(written) {
		return Overlap{}, false
	}
	digits, unit, _ := strings.Cut(written, " ")
	count, err := strconv.Atoi(digits)
	if err != nil {
		return Overlap{}, false
	}
	return Overlap{count: count, unit: strings.TrimSuffix(unit, "s")}, true
}

// String is the overlap as a message shows it: 2 hours, 1 day, 1000.
func (o Overlap) String() string {
	switch {
	case o.unit == "":
		return strconv.Itoa(o.count)
	case o.count == 1:
		return "1 " + o.unit
	}
	return fmt.Sprintf("%d %ss", o.count, o.unit)
}

// Fits reports whether the overlap can be taken off a watermark of a family.
// None can be taken off a rowversion, whose values count nothing an author
// could name.
func (o Overlap) Fits(f Family) bool {
	if o.unit == "" {
		return f == FamilyNumber
	}
	return f == FamilyDatetime
}

// SQLServerLess is a watermark's value less an overlap that fits it, written
// as the value is. It is never below the least value the SQL Server column
// can hold: the filter compares in the column's own type, and a value outside
// it would fail the read.
func SQLServerLess(c Column, value string, o Overlap) string {
	typ := strings.ToLower(c.Type)
	switch {
	case o == Overlap{}:
		return value
	case o.unit == "":
		return numberLess(value, o, sqlServerLeast(typ, c))
	}
	least := year(1)
	switch typ {
	case "datetime":
		least = year(1753)
	case "smalldatetime":
		least = year(1900)
	}
	at := timeLess(value, o, least)
	if typ == "date" {
		// The column holds no time: the read starts at the start of the day.
		at = at.Truncate(24 * time.Hour)
	}
	return at.Format(WatermarkTime)
}

// OracleLess is the same for a column of Oracle.
func OracleLess(c Column, value string, o Overlap) string {
	switch {
	case o == Overlap{}:
		return value
	case o.unit != "":
		return timeLess(value, o, year(1)).Format(WatermarkTime)
	case c.Type == "NUMBER" && !c.Unconstrained:
		// Oracle rounds a number of more digits than it can hold, which
		// could be up.
		precision := c.Precision
		if precision == 0 {
			precision = 38
		}
		return numberLess(value, o, leastOf(precision, c.Scale))
	}
	return numberLess(value, o, nil)
}

// year is the start of a year, in the time zone watermarks have: none.
func year(n int) time.Time { return time.Date(n, time.January, 1, 0, 0, 0, 0, time.UTC) }

// timeLess is a date and time less an overlap, and least where that is
// earlier. The value was checked when the watermark was read.
func timeLess(value string, o Overlap, least time.Time) time.Time {
	at := parseTime(value)
	switch o.unit {
	case "minute":
		at = at.Add(-time.Duration(o.count) * time.Minute)
	case "hour":
		at = at.Add(-time.Duration(o.count) * time.Hour)
	default:
		// 999,999 days are more than a time.Duration can hold.
		at = at.AddDate(0, 0, -o.count)
	}
	if at.Before(least) {
		return least
	}
	return at
}

func parseTime(value string) time.Time {
	at, err := time.Parse(WatermarkTime, value)
	if err != nil {
		panic(fmt.Sprintf("source: %q is not the value of a watermark: %v", value, err))
	}
	return at
}

// numberLess is a number less an overlap, exactly, and least where that is
// lower; a nil least is no limit.
func numberLess(value string, o Overlap, least *number) string {
	n := parseNumber(value)
	n.value.Sub(n.value, new(big.Rat).SetInt64(int64(o.count)))
	if least != nil && n.value.Cmp(least.value) < 0 {
		n = *least
	}
	return n.value.FloatString(n.decimals)
}

// Behind is how far a value is below a watermark, exactly: in seconds for two
// dates and times, and otherwise the difference of two numbers. Both are
// written as a Watermark's value is, and a rowversion has no such distance.
func Behind(f Family, watermark, value string) *big.Rat {
	if f != FamilyDatetime {
		return new(big.Rat).Sub(parseNumber(watermark).value, parseNumber(value).value)
	}
	// Two dates can be further apart than a time.Duration can hold.
	at, from := parseTime(watermark), parseTime(value)
	return big.NewRat((at.Unix()-from.Unix())*1e6+int64(at.Nanosecond()-from.Nanosecond())/1e3, 1e6)
}

// NearsEnd says a row this far below the watermark, as Behind has it, came
// close to the end of the overlap: it is further than three quarters of it.
func (o Overlap) NearsEnd(behind *big.Rat) bool {
	end := int64(o.count) * map[string]int64{"": 1, "minute": 60, "hour": 3600, "day": 86400}[o.unit]
	return behind.Cmp(big.NewRat(3*end, 4)) > 0
}

// number is an exact number and the decimals it is written with.
type number struct {
	value    *big.Rat
	decimals int
}

func parseNumber(text string) number {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(fmt.Sprintf("source: %q is not the value of a watermark", text))
	}
	_, decimals, _ := strings.Cut(text, ".")
	return number{value: value, decimals: len(decimals)}
}

// sqlServerLeast is the least number a SQL Server type can hold.
func sqlServerLeast(typ string, c Column) *number {
	least, found := map[string]string{
		"tinyint": "0", "smallint": "-32768", "int": "-2147483648", "bigint": "-9223372036854775808",
		"money": "-922337203685477.5808", "smallmoney": "-214748.3648",
	}[typ]
	if !found {
		return leastOf(c.Precision, c.Scale)
	}
	n := parseNumber(least)
	return &n
}

// leastOf is the least number of a precision and a scale, which is below
// zero for an Oracle NUMBER of whole hundreds, say.
func leastOf(precision, scale int) *number {
	digits := "-" + strings.Repeat("9", precision) + "e" + strconv.Itoa(-scale)
	n := parseNumber(digits)
	n.decimals = max(scale, 0)
	return &n
}
