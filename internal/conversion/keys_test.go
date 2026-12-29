package conversion_test

// The conversion's keys as a table of cases (#399): a value, a type, the
// keys, and the result or the reason, for every rule and consequence of ADR
// 0026 that applies to a value that arrives as text.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
)

type keys = conversion.Keys

// keyed is one case: text under a type and its keys.
type keyed struct {
	typ  string
	keys keys
	in   string
	want string
}

func columnOf(t testing.TB, spec conversion.Spec) *conversion.Column {
	t.Helper()
	c, err := conversion.NewColumn(spec)
	if err != nil {
		t.Fatalf("NewColumn(%+v): %v", spec, err)
	}
	return c
}

// landed gives what one field becomes under a declaration: its value, NULL,
// or its reason.
func landed(t testing.TB, spec conversion.Spec, field string) string {
	t.Helper()
	c := columnOf(t, spec)
	c.From("orders.csv")
	c.Field([]byte(field), conversion.Place{Record: 7})
	count, first := c.Misfits()
	if count == 0 {
		return at(c, 0)
	}
	if !c.IsNull(0) || count != 1 || len(first) != 1 {
		t.Fatalf("a value that does not fit left %d misfits, %+v, and the row %s", count, first, at(c, 0))
	}
	return "fails: " + first[0].Reason
}

// same says a result is the one wanted: a value whole, a reason by how it
// starts.
func same(got, want string) bool {
	if strings.HasPrefix(want, "fails") {
		return strings.HasPrefix(got, want)
	}
	return got == want
}

func runKeyed(t *testing.T, cases []keyed) {
	t.Helper()
	for _, c := range cases {
		if got := landed(t, conversion.Spec{Type: c.typ, Keys: c.keys}, c.in); !same(got, c.want) {
			t.Errorf("%s %+v: %q is %s, want %s", c.typ, c.keys, c.in, got, c.want)
		}
	}
}

const (
	d2          = "decimal(18,2)"
	keyedNumber = "fails: is not a number as the keys of its column take one"
	badGroups   = "fails: has thousands marks that are not between groups of three digits"
	inBrackets  = "fails: is in brackets"
	minusAtEnd  = "fails: has its minus sign at the end"
	hasPercent  = "fails: has a percent sign"
	twoSigns    = "fails: is marked negative twice"
	twoReadings = "fails: can be read as two different dates or times, and the order of formats never decides"
	noFormat    = "fails: is not ISO text and fits none of the formats declared"
)

func TestAPointMayStandAtEitherEndOfANumberAndASpaceBetweenItsSignAndItsDigits(t *testing.T) {
	run(t, []check{
		{d2, ".5", "0.50"}, {d2, "5.", "5.00"}, {d2, "-.5", "-0.50"}, {d2, "- 5", "-5.00"}, {d2, "+\u00a05", "5.00"},
		{d2, "1 2", notNumber}, {d2, "1 .5", notNumber}, {d2, "1. 5", notNumber}, {d2, "1 E3", notNumber}, {d2, ".", notNumber}, {d2, ".E3", notNumber},
	})
}

func TestWithNoKeyAPieceThatNeedsOneFailsAndTheReasonSaysWhichPiece(t *testing.T) {
	run(t, []check{
		{d2, "(9.00)", inBrackets}, {d2, "5-", minusAtEnd}, {d2, "15%", hasPercent}, {d2, "( 9 )", inBrackets},
		{d2, "1,200", notNumber}, {d2, "£124.00", notNumber}, {d2, "(9.00", notNumber}, {d2, "9.00)", notNumber}, {d2, "1 200", notNumber},
	})
}

func TestADecimalMarkAndAThousandsMark(t *testing.T) {
	comma, both, swiss, spaced := keys{ThousandsMark: ","}, keys{DecimalMark: ",", ThousandsMark: "."}, keys{ThousandsMark: "'"}, keys{DecimalMark: ",", ThousandsMark: " "}
	runKeyed(t, []keyed{
		{d2, comma, "1,204.50", "1204.50"}, {d2, comma, "1,234,567", "1234567.00"}, {d2, comma, "12", "12.00"}, {d2, comma, "1204.50", "1204.50"},
		{d2, comma, "-1,204.5", "-1204.50"}, {"int", comma, "999,999", "999999"}, {"float", comma, "1,000.5E2", "100050"},
		// Groups of three only, and grouped digits do not start with a 0.
		{d2, comma, "1,20", badGroups}, {d2, comma, "12,34,567", badGroups}, {d2, comma, "1234,567", badGroups}, {d2, comma, "1,2345", badGroups},
		{d2, comma, "0,123", badGroups}, {d2, comma, "1,,234", badGroups}, {d2, comma, "1,234,", badGroups}, {d2, comma, ",123", keyedNumber},
		{d2, comma, "1.234,5", keyedNumber}, {d2, comma, "1.5,000", keyedNumber},
		{d2, both, "1.204,50", "1204.50"}, {d2, both, "1204,5", "1204.50"}, {d2, both, ",5", "0.50"}, {d2, both, "1,204.50", keyedNumber}, {d2, both, "1.2", badGroups},
		{d2, keys{DecimalMark: ","}, "1,5", "1.50"}, {d2, keys{DecimalMark: ","}, "1.5", keyedNumber}, {d2, keys{DecimalMark: ","}, "1.204,50", keyedNumber},
		{d2, swiss, "1'204.50", "1204.50"}, {d2, keys{ThousandsMark: "’"}, "1’204.50", "1204.50"},
		// A space as the mark is the no-break and the narrow no-break space
		// too.
		{d2, spaced, "1 204,50", "1204.50"}, {d2, spaced, "1\u00a0204,50", "1204.50"}, {d2, spaced, "1\u202f204\u00a0567,5", "1204567.50"},
		{d2, spaced, " 1 204 ", "1204.00"}, {d2, spaced, "1  204", badGroups}, {d2, spaced, "12 34", badGroups},
	})
}

func TestANegativeInBracketsOrWithItsMinusAtTheEnd(t *testing.T) {
	brackets, trailing, either := keys{Negative: []string{"brackets"}}, keys{Negative: []string{"trailing_minus"}}, keys{Negative: []string{"brackets", "trailing_minus"}}
	runKeyed(t, []keyed{
		{d2, brackets, "(9.00)", "-9.00"}, {d2, brackets, "( 5.00 )", "-5.00"}, {d2, brackets, "9.00", "9.00"}, {d2, brackets, "-9.00", "-9.00"},
		{d2, brackets, "(0)", "0.00"}, {d2, brackets, "5-", minusAtEnd}, {d2, brackets, "(-9)", twoSigns}, {d2, brackets, "-(9)", twoSigns},
		{d2, brackets, "((9))", keyedNumber}, {d2, brackets, "(9", keyedNumber}, {d2, brackets, "()", keyedNumber},
		{d2, trailing, "5-", "-5.00"}, {d2, trailing, "5 -", "-5.00"}, {d2, trailing, "1.5E3-", "-1500.00"}, {d2, trailing, "-5-", twoSigns}, {d2, trailing, "5--", keyedNumber},
		{d2, trailing, "(5)", inBrackets}, {d2, either, "(5)", "-5.00"}, {d2, either, "5-", "-5.00"}, {d2, either, "(5-)", twoSigns},
		{"tinyint", brackets, "(1)", "fails: is outside 0 to 255"},
	})
}

func TestASymbolIsRemovedFromEitherEndInsideOrOutsideTheSignOrTheBrackets(t *testing.T) {
	pound := keys{Symbols: []string{"£"}, Negative: []string{"brackets"}}
	several := keys{Symbols: []string{"$", "US$", "kr", "EUR"}}
	runKeyed(t, []keyed{
		{d2, pound, "£124.00", "124.00"}, {d2, pound, "-£5.00", "-5.00"}, {d2, pound, "£-5.00", "-5.00"}, {d2, pound, "(£5.00)", "-5.00"}, {d2, pound, "£(5.00)", "-5.00"},
		{d2, pound, "£ 124.00", "124.00"}, {d2, pound, "124.00£", "124.00"}, {d2, pound, "124.00 £", "124.00"}, {d2, pound, "124.00", "124.00"},
		// One from each end, and none from the middle. One not declared is
		// never removed.
		{d2, pound, "££5", keyedNumber}, {d2, pound, "1£5", keyedNumber}, {d2, pound, "£", keyedNumber}, {d2, pound, "$5", keyedNumber}, {d2, pound, "€5", keyedNumber},
		{d2, several, "US$5", "5.00"}, {d2, several, "$5", "5.00"}, {d2, several, "5 kr", "5.00"}, {d2, several, "-5,00 kr", keyedNumber},
		{d2, several, "EUR 12.5", "12.50"}, {d2, several, "$ 5 EUR", "5.00"}, {d2, several, "eur 5", keyedNumber},
	})
}

func TestPercentTakes15PercentAs015AndStillTakes015(t *testing.T) {
	percent := keys{Percent: true}
	runKeyed(t, []keyed{
		{"decimal(9,4)", percent, "15%", "0.1500"}, {"decimal(9,4)", percent, "0.15", "0.1500"}, {"decimal(9,4)", percent, "15 %", "0.1500"},
		{"decimal(9,4)", percent, "-2.5%", "-0.0250"}, {"float", percent, "15%", "0.15"}, {"int", percent, "200%", "2"}, {"int", percent, "15%", notWhole},
		{"decimal(9,4)", percent, "15%%", keyedNumber}, {"decimal(9,4)", percent, "%", keyedNumber}, {"decimal(9,4)", percent, "%15", keyedNumber},
		{"decimal(9,4)", keys{Percent: true, Negative: []string{"brackets"}}, "(15%)", "-0.1500"},
	})
}

func TestADateOrTimeTakesFormatsInTheLettersOfFORMAT(t *testing.T) {
	f := func(formats ...string) keys { return keys{Formats: formats} }
	const noDay, noTime = "fails: names a day that never was", "fails: names a time that never was"
	runKeyed(t, []keyed{
		{"date", f("d/M/yyyy"), "3/4/2026", "2026-04-03"}, {"date", f("d/M/yyyy"), "03/04/2026", "2026-04-03"}, {"date", f("dd/MM/yyyy"), "03/04/2026", "2026-04-03"},
		// The doubled letters take exactly two digits.
		{"date", f("dd/MM/yyyy"), "3/4/2026", noFormat}, {"date", f("d/M/yyyy"), "003/4/2026", noFormat}, {"date", f("d/M/yyyy"), "3/4/26", noFormat},
		{"date", f("M/d/yyyy"), "3/4/2026", "2026-03-04"}, {"date", f("yyyyMMdd"), "20261227", "2026-12-27"}, {"date", f("d.M.yyyy"), "27.12.2026", "2026-12-27"},
		// yy is SQL Server's default: 00 to 49 are 20xx, 50 to 99 are 19xx.
		{"date", f("d/M/yy"), "3/1/26", "2026-01-03"}, {"date", f("d/M/yy"), "3/1/49", "2049-01-03"}, {"date", f("d/M/yy"), "3/1/50", "1950-01-03"}, {"date", f("d/M/yy"), "3/1/99", "1999-01-03"},
		// Month names are English and ignore case; MMM is the three letters
		// only.
		{"date", f("d MMM yyyy"), "5 Nov 2026", "2026-11-05"}, {"date", f("d MMM yyyy"), "5 NOV 2026", "2026-11-05"}, {"date", f("d MMM yyyy"), "5 Sept 2026", noFormat},
		{"date", f("d MMM yyyy"), "5 nov. 2026", noFormat}, {"date", f("d MMMM yyyy"), "5 november 2026", "2026-11-05"}, {"date", f("d MMMM yyyy"), "5 May 2026", "2026-05-05"},
		{"date", f("d MMMM yyyy"), "5 Nov 2026", noFormat}, {"date", f("MMMM d, yyyy"), "November 5, 2026", "2026-11-05"}, {"date", f("d MMM yyyy"), "5 Okt 2026", noFormat},
		// A weekday's name must agree with the date.
		{"date", f("dddd, d MMMM yyyy"), "Sunday, 27 December 2026", "2026-12-27"}, {"date", f("dddd, d MMMM yyyy"), "Monday, 27 December 2026", "fails: names a weekday that its date is not"},
		{"date", f("ddd d MMM yyyy"), "sun 27 Dec 2026", "2026-12-27"}, {"date", f("ddd d MMM yyyy"), "Thu 1 Jan 1970", "1970-01-01"}, {"date", f("ddd d MMM yyyy"), "Mon 1 Jan 0001", "0001-01-01"},
		{"date", f("ddd d MMM yyyy"), "Sunday 27 Dec 2026", noFormat},
		// A day that never was, in the right shape.
		{"date", f("d/M/yyyy"), "31/4/2026", noDay}, {"date", f("d/M/yyyy"), "29/2/2026", noDay}, {"date", f("d/M/yyyy"), "29/2/2028", "2028-02-29"}, {"date", f("d/M/yyyy"), "1/13/2026", noDay},
		{"datetime2(0)", f("d/M/yyyy HH:mm:ss"), "27/12/2026 14:05:09", "2026-12-27 14:05:09"}, {"datetime2(0)", f("d/M/yyyy H:mm"), "27/12/2026 9:05", "2026-12-27 09:05:00"},
		{"datetime2(0)", f("d/M/yyyy H:mm"), "27/12/2026 24:05", noTime}, {"datetime2(0)", f("d/M/yyyy"), "27/12/2026", "2026-12-27 00:00:00"},
		{"datetime2(0)", f("d/M/yyyy h:mm tt"), "27/12/2026 2:05 pm", "2026-12-27 14:05:00"}, {"datetime2(0)", f("d/M/yyyy h:mm tt"), "27/12/2026 12:05 AM", "2026-12-27 00:05:00"},
		{"datetime2(0)", f("d/M/yyyy h:mm tt"), "27/12/2026 12:05 PM", "2026-12-27 12:05:00"}, {"datetime2(0)", f("d/M/yyyy h:mm tt"), "27/12/2026 13:05 PM", noTime},
		{"datetime2(0)", f("d/M/yyyy h:mm tt"), "27/12/2026 0:05 AM", noTime}, {"datetime2(0)", f("d/M/yyyy hh:mmtt"), "27/12/2026 02:05pm", "2026-12-27 14:05:00"},
		{"datetime2(3)", f("d/M/yyyy HH:mm:ss.fff"), "27/12/2026 14:05:09.125", "2026-12-27 14:05:09.125"}, {"datetime2(3)", f("d/M/yyyy HH:mm:ss.fff"), "27/12/2026 14:05:09.12", noFormat},
		{"datetime2(6)", f("yyyyMMdd'T'HHmmss.fffffff"), "20261227T140509.1234567", "2026-12-27 14:05:09.123456"},
		{"datetime2(0)", f(`yyyy-MM-dd "at" HH\hmm`), "2026-12-27 at 14h05", "2026-12-27 14:05:00"},
		{"time(0)", f("H:mm"), "9:05", "09:05:00"}, {"time(0)", f("h:mm tt"), "2:05 PM", "14:05:00"}, {"time(0)", f("HHmm"), "1405", "14:05:00"}, {"time(0)", f("H.mm"), "9:05", noFormat},
		// A date column drops a time that a format reads.
		{"date", f("d/M/yyyy HH:mm"), "27/12/2026 14:05", "2026-12-27"},
		// The spaces around the value are ignored; those inside are the
		// format's.
		{"date", f("d/M/yyyy"), " 3/4/2026\u00a0", "2026-04-03"}, {"date", f("d MMM yyyy"), "5  Nov 2026", noFormat},
		{"date", f("d/M/yyyy"), "3/4/2026 +01:00", noFormat},
	})
}

func TestAValueThatFitsTwoFormatsWithDifferentResultsFailsAndISOTextCounts(t *testing.T) {
	f := func(formats ...string) keys { return keys{Formats: formats} }
	runKeyed(t, []keyed{
		{"date", f("d/M/yyyy", "M/d/yyyy"), "03/04/2026", twoReadings}, {"date", f("M/d/yyyy", "d/M/yyyy"), "03/04/2026", twoReadings},
		// Only one of the two reads it, or both read it the same.
		{"date", f("d/M/yyyy", "M/d/yyyy"), "27/12/2026", "2026-12-27"}, {"date", f("d/M/yyyy", "M/d/yyyy"), "12/27/2026", "2026-12-27"}, {"date", f("d/M/yyyy", "M/d/yyyy"), "04/04/2026", "2026-04-04"},
		{"date", f("d/M/yyyy", "dd/MM/yyyy"), "03/04/2026", "2026-04-03"},
		// ISO text is taken beside the formats, and counts.
		{"date", f("d/M/yyyy"), "2026-12-27", "2026-12-27"}, {"datetime2(0)", f("d/M/yyyy"), "2026-12-27T14:05:00Z", "2026-12-27 14:05:00"},
		{"date", f("yyyy-dd-MM"), "2026-04-03", twoReadings}, {"date", f("yyyy-dd-MM"), "2026-27-12", "2026-12-27"}, {"date", f("yyyy-dd-MM"), "2026-12-27", "2026-12-27"},
		// Two readings that land as one value are one: a date column drops
		// the time they differ by.
		{"date", f("d/M/yyyy HH:mm", "d/M/yyyy mm:HH"), "27/12/2026 10:05", "2026-12-27"},
		{"datetime2(0)", f("d/M/yyyy HH:mm", "d/M/yyyy mm:HH"), "27/12/2026 10:05", twoReadings},
		{"datetime2(0)", f("d/M/yyyy H:mm", "M/d/yyyy H:mm"), "03/04/2026 9:05", twoReadings},
		// A reading outside the type's range still counts as a fit.
		{"smalldatetime", f("d/M/yy", "d/M/yyyy"), "3/4/2026", "2026-04-03 00:00:00"}, {"datetime", f("d/M/yyyy", "M/d/yyyy"), "03/04/1700", twoReadings},
		{"smalldatetime", f("yyyy-dd-MM"), "2080-01-02", twoReadings},
	})
}

func TestTheWordsOfABitColumnReplaceTheWholeSet(t *testing.T) {
	words := keys{Yes: []string{"Ja", " J "}, No: []string{"nein", "N", "2"}}
	const not = "fails: is not one of the words declared for yes and for no"
	runKeyed(t, []keyed{
		{"bit", words, "ja", "true"}, {"bit", words, "JA", "true"}, {"bit", words, " j ", "true"}, {"bit", words, "Nein", "false"}, {"bit", words, "n", "false"}, {"bit", words, "2", "false"},
		// 1 and 0 included.
		{"bit", words, "1", not}, {"bit", words, "0", not}, {"bit", words, "yes", not}, {"bit", words, "true", not}, {"bit", words, "", "NULL"},
	})
}

func TestADurationIsReadAsHoursMinutesAndSecondsIntoItsUnit(t *testing.T) {
	hours, minutes, seconds, days := keys{Duration: "hours"}, keys{Duration: "minutes"}, keys{Duration: "seconds"}, keys{Duration: "days"}
	const not = "fails: is not a duration written as h:mm or h:mm:ss"
	runKeyed(t, []keyed{
		{d2, hours, "36:30", "36.50"}, {d2, hours, "1:15:00", "1.25"}, {d2, hours, "0:01", "0.02"}, {d2, hours, "-1:30", "-1.50"}, {d2, hours, "100:00:36", "100.01"},
		{"decimal(9,4)", hours, "0:00:09", "0.0025"}, {"float", hours, "36:30", "36.5"}, {"float", days, "36:00", "1.5"}, {"real", hours, "0:20", "0.3333333432674408"},
		{"int", minutes, "1:30", "90"}, {"int", minutes, "1:30:30", notWhole}, {"int", seconds, "1:30:30", "5430"}, {"int", hours, "36:00", "36"}, {"int", hours, "36:30", notWhole},
		{"bigint", seconds, "-0:00:05", "-5"}, {"int", seconds, "-0:00", "0"}, {"tinyint", minutes, "5:00", "fails: is outside 0 to 255"},
		// A fraction of a second, read to seven digits and cut to
		// microseconds.
		{"decimal(18,6)", seconds, "0:00:01.5", "1.500000"}, {"decimal(18,6)", seconds, "0:00:01.1234567", "1.123456"}, {"float", seconds, "0:00:00.25", "0.25"}, {"int", seconds, "0:00:01.5", notWhole},
		{d2, hours, "1:5", not}, {d2, hours, "1:60", not}, {d2, hours, "1:00:60", not}, {d2, hours, ":30", not}, {d2, hours, "1:30:", not}, {d2, hours, "1:30:00.", not},
		{d2, hours, "1:30:00.12345678", not}, {d2, hours, "1:30 ", "1.50"}, {d2, hours, "1 :30", not}, {d2, hours, "+1:30", not}, {d2, hours, "1:30:00:00", not},
		// A plain number is not a duration: an author whose hours are typed
		// as numbers declares no duration.
		{d2, hours, "7.5", not}, {d2, hours, "36", not}, {d2, hours, "", "NULL"},
		{d2, hours, "1234567890:00", "fails: is outside the 16 digits before the point that decimal(18,2) holds"},
	})
}

func TestAUniqueidentifierTakesTheForm8_4_4_4_12(t *testing.T) {
	const not = "fails: is not in the form 8-4-4-4-12, as 0f8fad5b-d9cb-469f-a165-70867728950e is, without braces"
	run(t, []check{
		{"uniqueidentifier", "0f8fad5b-d9cb-469f-a165-70867728950e", `"0f8fad5b-d9cb-469f-a165-70867728950e"`},
		{"uniqueidentifier", "0F8FAD5B-D9CB-469F-A165-70867728950E", `"0F8FAD5B-D9CB-469F-A165-70867728950E"`},
		{"uniqueidentifier", " 0f8fad5b-d9cb-469f-a165-70867728950e ", `"0f8fad5b-d9cb-469f-a165-70867728950e"`},
		{"uniqueidentifier", "{0f8fad5b-d9cb-469f-a165-70867728950e}", not}, {"uniqueidentifier", "0f8fad5bd9cb469fa16570867728950e", not},
		{"uniqueidentifier", "0f8fad5b-d9cb-469f-a165-70867728950", not}, {"uniqueidentifier", "0f8fad5b-d9cb-469f-a165-70867728950g", not},
		{"uniqueidentifier", "0f8fad5b-d9cb-469f-a16-570867728950e", not}, {"uniqueidentifier", "", "NULL"}, {"uniqueidentifier", "  ", "NULL"},
	})
}

func TestANullWordIsMatchedFirstTrimmedAndIgnoringCaseForEveryType(t *testing.T) {
	block := conversion.Block{NullWords: []string{"n/a", " - ", "NULL", "0", "Ⅻ"}}
	for _, typ := range []string{"int", "decimal(9,2)", "float", "bit", "date", "datetime2(3)", "time(0)", "nvarchar(20)", "char(4)", "uniqueidentifier"} {
		for _, in := range []string{"n/a", "N/A", " n/a ", "-", "\u00a0-\u00a0", "null", "Null", "0", "ⅻ"} {
			if got := landed(t, conversion.Spec{Type: typ, Block: block}, in); got != "NULL" {
				t.Errorf("%s: the null word %q is %s", typ, in, got)
			}
		}
	}
	for _, c := range []check{
		// Before anything else: 0 is a number and a no, and is NULL here.
		{"int", "00", "0"}, {"int", "0.0", "0"}, {"bit", "no", "false"}, {"int", "- 5", "-5"}, {"int", "--", notNumber},
		// Text that is no null word lands as written, with its spaces.
		{"nvarchar(20)", " n/a. ", `" n/a. "`}, {"nvarchar(20)", "", `""`}, {"nvarchar(20)", "nul", `"nul"`},
	} {
		if got := landed(t, conversion.Spec{Type: c.typ, Block: block}, c.in); !same(got, c.want) {
			t.Errorf("%s: %q is %s, want %s", c.typ, c.in, got, c.want)
		}
	}
}

func TestAColumnsOwnKeyReplacesTheBlocksAndDoesNotAddToIt(t *testing.T) {
	block := conversion.Block{DecimalMark: ",", ThousandsMark: ".", Negative: []string{"brackets"}, Symbols: []string{"£"}, Formats: []string{"d/M/yyyy", "H.mm"}}
	for _, c := range []struct {
		typ  string
		keys keys
		in   string
		want string
	}{
		// With none of its own, a column reads by the block's.
		{d2, keys{}, "(£1.204,50)", "-1204.50"}, {"date", keys{}, "3/4/2026", "2026-04-03"},
		// Its own replaces the block's key of the same name, and the others
		// stay.
		{d2, keys{Symbols: []string{"$"}}, "$1.204,50", "1204.50"}, {d2, keys{Symbols: []string{"$"}}, "£1.204,50", keyedNumber},
		{d2, keys{Symbols: []string{}}, "£5", keyedNumber}, {d2, keys{Negative: []string{"trailing_minus"}}, "(5)", inBrackets},
		{d2, keys{Negative: []string{"trailing_minus"}}, "5-", "-5.00"}, {d2, keys{Negative: []string{}}, "(5)", inBrackets},
		{d2, keys{DecimalMark: ".", ThousandsMark: ","}, "1,204.50", "1204.50"}, {d2, keys{ThousandsMark: " "}, "1 204,50", "1204.50"},
		{"date", keys{Formats: []string{"M/d/yyyy"}}, "3/4/2026", "2026-03-04"}, {"date", keys{Formats: []string{}}, "3/4/2026", notDate},
		// A key of the block that a column's type does not take is passed
		// over: a format with no date in a date column, and one with a date
		// in a time column.
		{"time(0)", keys{}, "9.05", "09:05:00"}, {"time(0)", keys{}, "3/4/2026", noFormat}, {"date", keys{}, "9.05", noFormat},
		{"nvarchar(20)", keys{}, "(£1.204,50)", `"(£1.204,50)"`}, {"bit", keys{}, "yes", "true"},
		// A duration reads no number, so the block's marks are not its own.
		{d2, keys{Duration: "hours"}, "1:30", "1.50"},
	} {
		if got := landed(t, conversion.Spec{Type: c.typ, Keys: c.keys, Block: block}, c.in); !same(got, c.want) {
			t.Errorf("%s %+v under the block: %q is %s, want %s", c.typ, c.keys, c.in, got, c.want)
		}
	}
}

// What validate refuses of a column's keys (spec #394, section 18).
func TestADeclarationThatCannotBeReadOneWayIsRefused(t *testing.T) {
	f := func(formats ...string) keys { return keys{Formats: formats} }
	for _, c := range []struct {
		typ  string
		keys keys
		want string // the problems, joined with " | "
	}{
		{d2, keys{ThousandsMark: ","}, ""}, {"date", f("d/M/yyyy", "yyyyMMdd"), ""}, {"bit", keys{Yes: []string{"y"}, No: []string{"n"}}, ""},
		// A key on a column whose type cannot take it.
		{"nvarchar(20)", keys{ThousandsMark: ","}, "thousands_mark: only a number takes thousands_mark, and nvarchar(20) is not one"},
		{"date", keys{DecimalMark: ",", Negative: []string{"brackets"}, Symbols: []string{"£"}, Percent: true, Duration: "hours"},
			"decimal_mark: only a number takes decimal_mark, and date is not one | negative: only a number takes negative, and date is not one | symbols: only a number takes symbols, and date is not one | percent: only a number takes percent, and date is not one | duration: only a number takes duration, and date is not one"},
		{"int", f("d/M/yyyy"), "formats: only a date or a time takes formats, and int is not one"},
		{"int", keys{Yes: []string{"y"}, No: []string{"n"}}, "yes: only a bit column takes yes, and int is not one | no: only a bit column takes no, and int is not one"},
		{"uniqueidentifier", keys{Percent: true}, "percent: only a number takes percent, and uniqueidentifier is not one"},
		// Marks.
		{d2, keys{ThousandsMark: "."}, `thousands_mark: "." is the decimal mark too; declare a decimal_mark that is not`},
		{d2, keys{DecimalMark: ",", ThousandsMark: ","}, `thousands_mark: "," is the decimal mark too; declare a decimal_mark that is not`},
		{d2, keys{DecimalMark: ",,"}, `decimal_mark: a mark is one character, and ",," is 2`},
		{d2, keys{ThousandsMark: "-"}, `thousands_mark: "-" is part of a number however it is written, and cannot be a mark`},
		{d2, keys{DecimalMark: " "}, "decimal_mark: a space cannot be the decimal mark"},
		{d2, keys{Negative: []string{"brackets", "red"}}, `negative: "red" is not a way to write a negative number; it is brackets or trailing_minus`},
		// Symbols.
		{d2, keys{Symbols: []string{"£", "%"}}, `symbols: "%" is not a symbol to remove: it divides the number by 100, which is percent: true`},
		{d2, keys{Symbols: []string{" "}}, "symbols: a symbol cannot be empty"},
		{d2, keys{Symbols: []string{"(1)"}}, `symbols: "(1)" holds a digit, a sign, a bracket or a percent sign, which are part of the number`},
		{d2, keys{Symbols: []string{"."}}, `symbols: "." is a mark of the number, and cannot be removed as a symbol`},
		// Duration.
		{d2, keys{Duration: "weeks"}, `duration: "weeks" is not a unit; it is hours, minutes, seconds or days`},
		{d2, keys{Duration: "hours", Percent: true}, "percent: a column with duration reads h:mm or h:mm:ss and no number, so it takes no percent"},
		{d2, keys{Duration: "hours", ThousandsMark: ","}, "thousands_mark: a column with duration reads h:mm or h:mm:ss and no number, so it takes no thousands_mark"},
		// Formats.
		{"date", f("d/M/yyy"), `formats: "d/M/yyy" holds yyy, which is not among the letters taken: d dd ddd dddd M MM MMM MMMM yy yyyy H HH h hh m mm s ss tt and f to fffffff; other text goes in quotes`},
		{"date", f("%d/%m/%Y"), `formats: "%d/%m/%Y" holds Y, which is not among the letters taken: d dd ddd dddd M MM MMM MMMM yy yyyy H HH h hh m mm s ss tt and f to fffffff; other text goes in quotes`},
		{"datetime2(0)", f("d/M/yyyy HH:mm zzz"), `formats: "d/M/yyyy HH:mm zzz" holds a time zone offset (zzz), which scoot does not take`},
		{"datetime2(0)", f("d/M/yyyy HH:mmK"), `formats: "d/M/yyyy HH:mmK" holds a time zone offset (K), which scoot does not take`},
		{"time(0)", f("Hmm"), `formats: "Hmm" has two runs of digits with nothing between them, the first of one digit or two (H): write HH, or put something between them`},
		{"date", f("dMyyyy"), `formats: "dMyyyy" has two runs of digits with nothing between them, the first of one digit or two (d): write dd, or put something between them`},
		{"date", f("MMM yyyy"), `formats: "MMM yyyy" holds part of a date, and a date needs a day (d or dd), a month and a year: scoot invents none`},
		{"date", f("dddd MMM yyyy"), `formats: "dddd MMM yyyy" holds part of a date, and a date needs a day (d or dd), a month and a year: scoot invents none`},
		{"date", f("H:mm"), `formats: "H:mm" holds no date, and a format for date holds a day, a month and a year`},
		{"time(0)", f("d/M/yyyy H:mm"), `formats: "d/M/yyyy H:mm" holds a date, which a time column does not take`},
		{"date", f("d/M/yyyy", "d/d/yyyy"), `formats: "d/d/yyyy" gives d twice`},
		{"date", f("d/M/yyyy 'at"), `formats: "d/M/yyyy 'at" has a quote that is not closed`},
		{"time(0)", f("h:mm"), `formats: "h:mm" needs h and tt together: h is the hour of 12, and H the hour of 24`},
		{"time(0)", f("H:mm tt"), `formats: "H:mm tt" needs h and tt together: h is the hour of 12, and H the hour of 24`},
		{"time(0)", f("mm:ss"), `formats: "mm:ss" holds part of a time, and a time needs its hour and its minute, and seconds before a fraction of one`},
		{"date", f("--"), `formats: "--" holds no letter of a date or a time`},
		// Yes and no.
		{"bit", keys{Yes: []string{"y"}}, "yes: yes and no replace the whole set of words together, so yes needs no beside it"},
		{"bit", keys{No: []string{"n"}}, "no: yes and no replace the whole set of words together, so no needs yes beside it"},
		{"bit", keys{Yes: []string{"y", "J"}, No: []string{"n", " j "}}, `no: " j " is a word of yes too, whatever its case`},
		{"bit", keys{Yes: []string{""}, No: []string{}}, "yes: a word cannot be empty | no: at least one word is needed"},
	} {
		spec := conversion.Spec{Type: c.typ, Keys: c.keys}
		var got []string
		for _, p := range conversion.Problems(spec) {
			got = append(got, p.Message)
		}
		if joined := strings.Join(got, " | "); joined != c.want {
			t.Errorf("%s %+v:\n  %s\nwant\n  %s", c.typ, c.keys, joined, c.want)
		}
		if _, err := conversion.NewColumn(spec); (err == nil) != (c.want == "") {
			t.Errorf("%s %+v: NewColumn gives %v", c.typ, c.keys, err)
		}
	}
}

func TestAProblemNamesItsKeyAndTheEntryOfItsList(t *testing.T) {
	found := conversion.Problems(conversion.Spec{Type: "date", Keys: keys{Formats: []string{"d/M/yyyy", "MMM yyyy"}}})
	if len(found) != 1 || found[0].Key != "formats" || found[0].Item != 1 {
		t.Errorf("the problems are %+v, want one of formats, entry 1", found)
	}
	found = conversion.Problems(conversion.Spec{Type: d2, Keys: keys{ThousandsMark: "."}})
	if len(found) != 1 || found[0].Key != "thousands_mark" || found[0].Item != -1 {
		t.Errorf("the problems are %+v, want one of thousands_mark, of no entry", found)
	}
}

func TestTheKeysOfABlockAreCheckedWhateverTheColumns(t *testing.T) {
	for _, c := range []struct {
		block conversion.Block
		want  string
	}{
		{conversion.Block{DecimalMark: ",", ThousandsMark: ".", Negative: []string{"brackets"}, Symbols: []string{"£"}, Formats: []string{"d/M/yyyy", "H:mm"}, NullWords: []string{"-"}}, ""},
		{conversion.Block{ThousandsMark: "."}, `thousands_mark: "." is the decimal mark too; declare a decimal_mark that is not`},
		{conversion.Block{Symbols: []string{"%"}}, `symbols: "%" is not a symbol to remove: it divides the number by 100, which is percent: true`},
		{conversion.Block{Formats: []string{"MMM yyyy"}}, `formats: "MMM yyyy" holds part of a date, and a date needs a day (d or dd), a month and a year: scoot invents none`},
		{conversion.Block{NullWords: []string{"-", " "}}, "null_words: a null word cannot be empty text: an empty value is already NULL"},
		{conversion.Block{Negative: []string{"minus"}}, `negative: "minus" is not a way to write a negative number; it is brackets or trailing_minus`},
	} {
		var got []string
		for _, p := range conversion.BlockProblems(c.block) {
			got = append(got, p.Message)
		}
		if joined := strings.Join(got, " | "); joined != c.want {
			t.Errorf("%+v:\n  %s\nwant\n  %s", c.block, joined, c.want)
		}
		if _, err := conversion.NewColumn(conversion.Spec{Type: "int", Block: c.block}); (err == nil) != (c.want == "") {
			t.Errorf("%+v: NewColumn gives %v", c.block, err)
		}
	}
	// A column's own mark is checked against the block's.
	found := conversion.Problems(conversion.Spec{Type: d2, Keys: keys{DecimalMark: ","}, Block: conversion.Block{ThousandsMark: ","}})
	if len(found) != 1 || found[0].Message != `decimal_mark: "," is the thousands mark too, which the block gives; declare a thousands_mark that is not` {
		t.Errorf("the problems are %+v", found)
	}
}
