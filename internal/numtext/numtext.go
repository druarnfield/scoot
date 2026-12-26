// Package numtext writes a number as the text of a message or a table
// shows it.
package numtext

import (
	"fmt"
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

// Behind is how far below a watermark a row was, as a message shows it. That
// is in seconds where the watermark's value is a date and time, and reads as
// a time: 20h0m, 5m, 0.003s. Part of a second is left out from a minute on.
// Otherwise it is the number it is.
func Behind(by float64, watermark string) string {
	written := strconv.FormatFloat(by, 'f', -1, 64)
	if !moment.MatchString(watermark) {
		return written
	}
	if by < 60 {
		return written + "s"
	}
	whole := int64(by)
	text := fmt.Sprintf("%dm", whole/60%60)
	if hours := whole / 3600; hours > 0 {
		text = fmt.Sprintf("%dh%s", hours, text)
	}
	if seconds := whole % 60; seconds > 0 {
		text += fmt.Sprintf("%ds", seconds)
	}
	return text
}
