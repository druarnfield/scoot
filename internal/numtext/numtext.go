// Package numtext writes a number as the text of a message or a table
// shows it.
package numtext

import (
	"regexp"
	"strconv"
	"strings"
)

// Grouped is a number with its digits in threes: 1,204,000.
func Grouped[N ~int | ~int64](n N) string {
	digits := strconv.FormatInt(int64(n), 10)
	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return sign + b.String()
}

// Count is a number and its noun, the digits in threes: 1 row, 1,204 rows.
func Count[N ~int | ~int64](n N, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return Grouped(n) + " " + noun + "s"
}

var moment = regexp.MustCompile(`^(\d{4}-\d\d-\d\d \d\d:\d\d)(:\d\d)\.(\d{6})$`)

// Watermark is a watermark's value as a message shows it: a date and time
// without the seconds and decimals that are zero, and a number or a rowversion
// as it is.
func Watermark(value string) string {
	m := moment.FindStringSubmatch(value)
	if m == nil {
		return value
	}
	switch decimals := strings.TrimRight(m[3], "0"); {
	case decimals != "":
		return m[1] + m[2] + "." + decimals
	case m[2] != ":00":
		return m[1] + m[2]
	}
	return m[1]
}
