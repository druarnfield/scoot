package conversion_test

// The types a name part may be given (ADR 0024, file sources spec #394,
// section 6; issue #401): text, a whole number or a date with one format.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
)

func TestANamePartsTextIsReadAsItsType(t *testing.T) {
	for _, tc := range []struct{ typ, format, text, want string }{
		// Text lands exactly as matched.
		{"nvarchar(450)", "", "north", "north"},
		{"nvarchar(450)", "", " 007 ", " 007 "},
		{"nvarchar(450)", "", "  ", "  "},
		{"varchar(5)", "", "north", "north"},
		{"nchar(2)", "", "a😀", "fails: is longer than 2 UTF-16 code units"},
		{"nvarchar(4)", "", "north", "fails: is longer than 4 UTF-16 code units"},
		{"nvarchar(max)", "", "north", "north"},

		// A whole number is digits alone, leading zeros allowed.
		{"int", "", "10", "10"},
		{"int", "", "007", "7"},
		{"int", "", "000", "0"},
		{"tinyint", "", "0000000000000000000000000255", "255"},
		{"tinyint", "", "256", "fails: is outside 0 to 255"},
		{"int", "", "2147483648", "fails: is outside -2147483648 to 2147483647"},
		{"bigint", "", "9223372036854775807", "9223372036854775807"},
		{"bigint", "", "99999999999999999999999999999999999999999999", "fails: is outside -9223372036854775808 to 9223372036854775807"},
		{"int", "", "-1", "fails: is not a whole number written as digits alone"},
		{"int", "", "+1", "fails: is not a whole number written as digits alone"},
		{"int", "", " 1", "fails: is not a whole number written as digits alone"},
		{"int", "", "1.0", "fails: is not a whole number written as digits alone"},
		{"int", "", "1E3", "fails: is not a whole number written as digits alone"},
		{"int", "", "٣", "fails: is not a whole number written as digits alone"},

		// A date has one format: no day gives the first of the month, and no
		// month 1 January.
		{"date", "yyyy-MM-dd", "2026-11-03", "2026-11-03"},
		{"date", "yyyyMMdd", "20261103", "2026-11-03"},
		{"date", "yyyy-MM", "2026-11", "2026-11-01"},
		{"date", "yyyyMM", "202611", "2026-11-01"},
		{"date", "yyyy", "2026", "2026-01-01"},
		{"date", "MMM-yy", "nov-26", "2026-11-01"},
		{"date", "MMMM yyyy", "November 2026", "2026-11-01"},
		{"date", "'wk of' d.M.yyyy", "wk of 3.11.2026", "2026-11-03"},
		{"date", "yyyy-MM-dd", "0001-01-01", "0001-01-01"},
		{"date", "yyyy-MM", "2026-11-03", "fails: does not fit the format yyyy-MM"},
		{"date", "yyyyMM", "2026-11", "fails: does not fit the format yyyyMM"},
		{"date", "yyyy-MM", " 2026-11", "fails: does not fit the format yyyy-MM"},
		{"date", "yyyy-MM", "2026-13", "fails: is no date of the calendar, read as yyyy-MM"},
		{"date", "yyyy-MM", "2026-00", "fails: is no date of the calendar, read as yyyy-MM"},
		{"date", "yyyy-MM-dd", "2026-02-29", "fails: is no date of the calendar, read as yyyy-MM-dd"},
		{"date", "yyyy-MM-dd", "2026-11-00", "fails: is no date of the calendar, read as yyyy-MM-dd"},
		{"date", "yyyy", "0000", "fails: is no date of the calendar, read as yyyy"},
	} {
		t.Run(tc.typ+" "+tc.format+" "+tc.text, func(t *testing.T) {
			part, err := conversion.NewNamePart(tc.typ, tc.format)
			if err != nil {
				t.Fatal(err)
			}
			// The same part reads every matching file's name.
			for range 2 {
				got, reason := part.Read(tc.text)
				if reason != "" {
					got = "fails: " + reason
				}
				if got != tc.want {
					t.Errorf("%q is %q, want %q", tc.text, got, tc.want)
				}
			}
		})
	}
}

func TestWhatANamePartsTypeAndFormatMayBe(t *testing.T) {
	for _, tc := range []struct{ typ, format, key, want string }{
		{"decimal(9,2)", "", "type", "decimal(9,2) is not a type a name part takes: it is text (char, varchar, nchar or nvarchar), a whole number (tinyint, smallint, int or bigint) or a date"},
		{"datetime2(3)", "yyyy", "type", "datetime2(3) is not a type a name part takes"},
		{"bit", "", "type", "bit is not a type a name part takes"},
		{"varbinary(8)", "", "type", "varbinary(8) is not a type a name part takes"},
		{"date", "", "type", "a date in a name needs format:, how it is written there, such as yyyy-MM"},
		{"int", "yyyy", "format", "only a name part that is a date takes format, and int is not one"},
		{"nvarchar(20)", "yyyy", "format", "only a name part that is a date takes format, and nvarchar(20) is not one"},
		{"date", "MM", "format", `"MM" holds no year: a date in a name needs one, and may leave out the day, or the day and the month`},
		{"date", "yyyy-dd", "format", `"yyyy-dd" holds a day and no month`},
		{"date", "yyyy-MM-dd HH:mm", "format", `"yyyy-MM-dd HH:mm" holds a time`},
		{"date", "tt yyyy", "format", `"tt yyyy" holds a time`},
		{"date", "ddd yyyy-MM", "format", `"ddd yyyy-MM" holds a weekday's name and no day`},
		{"date", "yyyy-QQ", "format", "holds QQ, which is not among the letters taken"},
		{"date", "Myyyy", "format", "has two runs of digits with nothing between them"},
		{"date", "'x'", "format", "holds no letter of a date"},
	} {
		t.Run(tc.typ+" "+tc.format, func(t *testing.T) {
			problems := conversion.NamePartProblems(tc.typ, tc.format)
			if len(problems) != 1 || problems[0].Key != tc.key || !strings.HasPrefix(problems[0].Message, tc.key+": ") || !strings.Contains(problems[0].Message, tc.want) {
				t.Errorf("the problems are %+v\nwant one of %s: %s", problems, tc.key, tc.want)
			}
			if _, err := conversion.NewNamePart(tc.typ, tc.format); err == nil {
				t.Error("the name part was made all the same")
			}
		})
	}
	if problems := conversion.NamePartProblems("date", "yyyy-MM"); len(problems) != 0 {
		t.Errorf("a date with a format has the problems %+v", problems)
	}
	// A type that is not one is said by whoever reads the declaration.
	if _, err := conversion.NewNamePart("number", ""); err == nil {
		t.Error("a type scoot cannot write was taken")
	}
	// A column's formats still hold a whole date.
	if problems := conversion.Problems(conversion.Spec{Type: "date", Keys: conversion.Keys{Formats: []string{"yyyy-MM"}}}); len(problems) != 1 {
		t.Errorf("formats: [yyyy-MM] on a column has the problems %+v, want one", problems)
	}
}
