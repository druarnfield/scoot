package conversion_test

// The report of the values that do not fit (#399): for each, the key that
// would have made it fit, found by trying it, and a NULL in a column
// declared nullable: false, which the conversion names as it names any
// other value.

import (
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
)

// keyFor is the key a report names for one field that does not fit.
func keyFor(t *testing.T, spec conversion.Spec, field string) string {
	t.Helper()
	c := columnOf(t, spec)
	c.Field([]byte(field), conversion.Place{Record: 1})
	count, first := c.Misfits()
	if count != 1 {
		t.Fatalf("%s %+v: %q left %d misfits", spec.Type, spec.Keys, field, count)
	}
	return first[0].Key
}

func TestAValueThatDoesNotFitIsGivenTheKeyThatWouldMakeItFitFoundByTryingIt(t *testing.T) {
	f := func(formats ...string) keys { return keys{Formats: formats} }
	for _, c := range []struct {
		typ  string
		keys keys
		in   string
		want string
	}{
		{d2, keys{}, "1,204.50", `thousands_mark: ","`}, {d2, keys{}, "1.204,50", `thousands_mark: "." and decimal_mark: ","`},
		{d2, keys{}, "1 204.50", `thousands_mark: " "`}, {d2, keys{}, "1\u00a0204,50", `thousands_mark: " " and decimal_mark: ","`}, {d2, keys{}, "1'204.50", `thousands_mark: "'"`},
		// 1,204 is one thousand and some, or one and a bit: both would make
		// it fit, and the author says which.
		{d2, keys{}, "1,204", `thousands_mark: "," or decimal_mark: ","`}, {d2, keys{}, "12,5", `decimal_mark: ","`},
		{"int", keys{}, "1,204", `thousands_mark: ","`},
		{d2, keys{}, "(9.00)", "negative: [brackets]"}, {d2, keys{}, "5-", "negative: [trailing_minus]"}, {d2, keys{}, "15%", "percent: true"},
		{d2, keys{}, "£124.00", `symbols: ["£"]`}, {d2, keys{}, "124.00 EUR", `symbols: ["EUR"]`}, {d2, keys{}, "$ 5 USD", `symbols: ["$", "USD"]`},
		{d2, keys{}, "(£1,204.50)", `symbols: ["£"] and negative: [brackets] and thousands_mark: ","`}, {d2, keys{}, "-£5.00", `symbols: ["£"]`},
		{d2, keys{Symbols: []string{"£"}}, "(£5)", "negative: [brackets]"}, {d2, keys{ThousandsMark: ","}, "1.204,50", `thousands_mark: "." and decimal_mark: ","`},
		{d2, keys{}, "36:30", "duration: hours or duration: minutes or duration: seconds or duration: days"}, {"int", keys{}, "36:30", "duration: minutes or duration: seconds"},
		// Nothing would make these fit.
		{d2, keys{}, "forty", ""}, {d2, keys{}, "1.2.3", ""}, {"int", keys{}, "1.6", ""}, {"tinyint", keys{}, "256", ""}, {d2, keys{ThousandsMark: ","}, "1,20", ""},
		{"nvarchar(2)", keys{}, "abc", ""}, {"uniqueidentifier", keys{}, "{0f8fad5b-d9cb-469f-a165-70867728950e}", ""},
		// A text a file writes where it has no value.
		{d2, keys{}, "n/a", `null_words: ["n/a"]`}, {"date", keys{}, " - ", `null_words: ["-"]`}, {"bit", keys{}, "N/A", `null_words: ["N/A"]`}, {"int", keys{}, "#DIV/0!", `null_words: ["#DIV/0!"]`},
		// A date that two formats read is given both.
		{"date", keys{}, "03/04/2026", `formats: ["d/M/yyyy"] or formats: ["M/d/yyyy"]`}, {"date", keys{}, "27/12/2026", `formats: ["d/M/yyyy"]`},
		{"date", keys{}, "5 Nov 2026", `formats: ["d MMM yyyy"]`}, {"date", keys{}, "20261227", `formats: ["yyyyMMdd"]`}, {"date", keys{}, "November 5, 2026", `formats: ["MMMM d, yyyy"]`},
		{"datetime2(0)", keys{}, "27/12/2026 2:05 pm", `formats: ["d/M/yyyy h:mm tt"]`}, {"time(0)", keys{}, "9:05", `formats: ["H:mm"]`}, {"time(0)", keys{}, "2:05 PM", `formats: ["h:mm tt"]`},
		{"date", f("d.M.yyyy"), "27/12/2026", `formats: ["d/M/yyyy"]`},
		// One that the declared formats read two ways is not helped by a
		// third, and a day that never was by none.
		{"date", f("d/M/yyyy", "M/d/yyyy"), "03/04/2026", ""}, {"date", keys{}, "31/31/2026", ""}, {"date", keys{}, "2026-02-30", ""},
		{"bit", keys{}, "perhaps", `yes and no, with "perhaps" in one of them`},
	} {
		if got := keyFor(t, conversion.Spec{Type: c.typ, Keys: c.keys}, c.in); got != c.want {
			t.Errorf("%s %+v: %q is given the key\n  %s\nwant\n  %s", c.typ, c.keys, c.in, got, c.want)
		}
	}
}

func TestTheReportNamesTheKeyAfterTheReason(t *testing.T) {
	c := columnOf(t, conversion.Spec{Type: d2})
	c.From("orders.csv")
	c.Field([]byte("(9.00)"), conversion.Place{Record: 3})
	c.Field([]byte("forty"), conversion.Place{Record: 4})
	want := `net: 2 values do not fit decimal(18,2). orders.csv, record 3: "(9.00)" is in brackets; declare negative: [brackets]. ` +
		`orders.csv, record 4: "forty" is not a number written as digits, with a sign before them, one point and an exponent at most.`
	if got := c.Report("net"); got != want {
		t.Errorf("the report is\n%s\nwant\n%s", got, want)
	}
}

// The checks before writing follow the conversion (ADR 0026): a NULL in a
// column declared nullable: false is named by its data file and its record.
func TestANULLInAColumnDeclaredNotNullableDoesNotFitAndIsNamedAsAnyOtherValueIs(t *testing.T) {
	c := columnOf(t, conversion.Spec{Type: "int", NotNull: true, Block: conversion.Block{NullWords: []string{"n/a"}}})
	c.From("orders.csv")
	c.Field([]byte("5"), conversion.Place{Record: 1})
	c.Absent(conversion.Place{Record: 2})
	c.Field([]byte(""), conversion.Place{Record: 3})
	c.Field([]byte("  "), conversion.Place{Record: 4})
	c.Field([]byte("N/A"), conversion.Place{Record: 5})
	if c.Len() != 5 || at(c, 0) != "5" || !c.IsNull(1) || !c.IsNull(2) || !c.IsNull(3) || !c.IsNull(4) {
		t.Fatalf("the column holds %d rows, the first %s", c.Len(), at(c, 0))
	}
	want := `units: 4 values do not fit int. orders.csv, record 2: there is no value, and the column is declared nullable: false. ` +
		`orders.csv, record 3: "" holds no value, and the column is declared nullable: false. ` +
		`orders.csv, record 4: "  " holds no value, and the column is declared nullable: false. ` +
		`orders.csv, record 5: "N/A" is a null word, and the column is declared nullable: false.`
	if got := c.Report("units"); got != want {
		t.Errorf("the report is\n%s\nwant\n%s", got, want)
	}

	// A text column holds empty text, which is a value.
	text := columnOf(t, conversion.Spec{Type: "nvarchar(5)", NotNull: true})
	text.Field([]byte(""), conversion.Place{Record: 1})
	text.Absent(conversion.Place{Record: 2})
	if count, first := text.Misfits(); count != 1 || first[0].Place.Record != 2 || !first[0].Absent {
		t.Errorf("a text column that is not nullable left %d misfits, %+v", count, first)
	}

	// A column that is nullable takes each as NULL.
	nullable := columnOf(t, conversion.Spec{Type: "int"})
	nullable.Absent(conversion.Place{Record: 1})
	nullable.Field([]byte(" "), conversion.Place{Record: 2})
	if count, _ := nullable.Misfits(); count != 0 || !nullable.IsNull(0) || !nullable.IsNull(1) {
		t.Errorf("a nullable column left %d misfits", count)
	}

	// A null word is no help to a column that takes no NULL.
	if got := keyFor(t, conversion.Spec{Type: "int", NotNull: true}, "n/a"); got != "" {
		t.Errorf("a column that is not nullable is given the key %s for n/a", got)
	}
}

// Each converting goroutine has its own copy of a column (#430): the keys
// reach each copy, and so does what did not fit under them.
func TestAnotherColumnReadsByTheSameKeys(t *testing.T) {
	first := columnOf(t, conversion.Spec{
		Type: d2, NotNull: true,
		Keys:  keys{Symbols: []string{"£"}, Negative: []string{"brackets"}},
		Block: conversion.Block{DecimalMark: ",", ThousandsMark: ".", NullWords: []string{"-"}},
	})
	other := first.Another()
	other.From("orders.csv")
	other.Field([]byte("(£1.204,50)"), conversion.Place{Record: 1})
	other.Field([]byte("-"), conversion.Place{Record: 2})
	other.Field([]byte("1,204.50"), conversion.Place{Record: 3})
	if at(other, 0) != "-1204.50" {
		t.Errorf("the copy read the first value as %s", at(other, 0))
	}
	first.AddMisfits(other.TakeMisfits())
	want := `net: 2 values do not fit decimal(18,2). orders.csv, record 2: "-" is a null word, and the column is declared nullable: false. ` +
		`orders.csv, record 3: "1,204.50" is not a number as the keys of its column take one; declare thousands_mark: "," and decimal_mark: ".".`
	if got := first.Report("net"); got != want {
		t.Errorf("the report is\n%s\nwant\n%s", got, want)
	}

	dates := columnOf(t, conversion.Spec{Type: "date", Keys: keys{Formats: []string{"d/M/yyyy"}}}).Another()
	dates.Field([]byte("3/4/2026"), conversion.Place{Record: 1})
	words := columnOf(t, conversion.Spec{Type: "bit", Keys: keys{Yes: []string{"ja"}, No: []string{"nein"}}}).Another()
	words.Field([]byte("JA"), conversion.Place{Record: 1})
	hours := columnOf(t, conversion.Spec{Type: d2, Keys: keys{Duration: "hours"}}).Another()
	hours.Field([]byte("36:30"), conversion.Place{Record: 1})
	if at(dates, 0) != "2026-04-03" || at(words, 0) != "true" || at(hours, 0) != "36.50" {
		t.Errorf("the copies read %s, %s and %s", at(dates, 0), at(words, 0), at(hours, 0))
	}
}
