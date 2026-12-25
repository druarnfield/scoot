package source

import (
	"cmp"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	givenTime = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}( [0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]{1,6})?)?)?$`)
	// decimalRead is the decimal an Oracle query's column is read as.
	decimalRead = regexp.MustCompile(`^DECIMAL\(([0-9]+),([0-9]+)\)$`)
)

// GivenValue reads a value someone gives a read to start from: a number, a
// date and time or a rowversion written as a message shows a watermark, or in
// full as a record holds it, and a date alone. It returns the value as a
// Watermark holds one. False says it is not written so, or that a column of
// this type holds no such value: it is never rounded to one that it does.
func GivenValue(c Column, f Family, written string) (string, bool) {
	switch f {
	case FamilyNumber:
		if !numberValue.MatchString(written) {
			return "", false
		}
		c = numberColumn(c)
		value, ok := new(big.Rat).SetString(written)
		if !ok || !new(big.Rat).Mul(value, powerOfTen(c.Scale)).IsInt() || !HoldsWatermark(c, written) {
			return "", false
		}
		return value.FloatString(max(c.Scale, 0)), true
	case FamilyDatetime:
		if !givenTime.MatchString(written) {
			return "", false
		}
		layout := WatermarkTime[:len("2006-01-02 15:04:05")]
		// Decimals after the seconds are read without being in the layout.
		at, err := time.Parse(layout[:min(len(written), len(layout))], written)
		if err != nil || at.Before(year(1)) {
			return "", false
		}
		value := at.Format(WatermarkTime)
		return value, cutToColumn(c, value) == value && HoldsWatermark(c, value)
	case FamilyRowversion:
		return written, rowversionValue.MatchString(written)
	}
	return "", false
}

// GivenForm is what GivenValue takes for a column, in words.
func GivenForm(c Column, f Family) string {
	switch f {
	case FamilyNumber:
		switch scale := numberColumn(c).Scale; {
		case scale < 0:
			return fmt.Sprintf("a whole number that ends in %d zeros", -scale)
		case scale > 0:
			return fmt.Sprintf("a number with at most %d decimals", scale)
		}
		return "a whole number"
	case FamilyRowversion:
		return "16 hexadecimal digits"
	}
	switch digits := timeDigits(c); {
	case digits == wholeDays:
		return "a date with no time"
	case digits == wholeMinutes:
		return "a date and time in whole minutes"
	case digits == 0:
		return "a date and time in whole seconds"
	case digits < 6 || strings.EqualFold(c.Type, "datetime2"):
		return fmt.Sprintf("a date and time with at most %d decimals of a second", digits)
	}
	return "a date and time"
}

// Past says that one value of a family comes after another. Both are written
// as a Watermark's value is.
func Past(f Family, value, other string) bool {
	if f == FamilyNumber {
		return parseNumber(value).value.Cmp(parseNumber(other).value) > 0
	}
	return value > other
}

// numberColumn is a number's column as the decimal its values are exact in,
// with its scale. A whole number and a money keep their type, which has a
// range of its own.
func numberColumn(c Column) Column {
	switch typ := strings.ToLower(c.Type); {
	case c.Unconstrained:
		return Column{Type: "decimal", Precision: 38, Scale: 10}
	case typ == "money", typ == "smallmoney":
		return Column{Type: typ, Scale: 4}
	}
	if parts := decimalRead.FindStringSubmatch(c.Type); parts != nil {
		precision, _ := strconv.Atoi(parts[1])
		scale, _ := strconv.Atoi(parts[2])
		return Column{Type: "decimal", Precision: precision, Scale: scale}
	}
	// No value is read with more than 38 decimals.
	return Column{Type: c.Type, Precision: cmp.Or(c.Precision, 38), Scale: min(c.Scale, 38)}
}

// Coarser than a second, in place of a count of decimals.
const (
	wholeDays    = -2
	wholeMinutes = -1
)

// timeDigits is how many decimals of a second a column of dates holds, of the
// six a watermark is written with. Oracle's type names are in capitals, and
// its DATE has a time.
func timeDigits(c Column) int {
	switch c.Type {
	case "DATE":
		return 0
	case "date":
		return wholeDays
	case "smalldatetime":
		return wholeMinutes
	case "datetime2":
		return min(c.Scale, 6)
	}
	if digits, _, ok := OracleTimestamp(c.Type); ok {
		return min(digits, 6)
	}
	// A datetime's 300ths, and a query's column, which does not say.
	return 6
}

// cutToColumn is a date and time cut down to what a column of its type holds.
func cutToColumn(c Column, value string) string {
	switch digits := timeDigits(c); digits {
	case wholeDays:
		return value[:len("2006-01-02")] + " 00:00:00.000000"
	case wholeMinutes:
		return value[:len("2006-01-02 15:04")] + ":00.000000"
	default:
		return cutTime(value, digits)
	}
}
