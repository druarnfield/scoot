package conversion_test

// The conversion of a workbook cell's stored value, as a table of cases: a
// value, its kind, a type, the keys, and the result or the reason (file
// sources spec #394, Testing Decisions; ADR 0026, "an Excel cell's stored
// value").

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
)

// cell is one case: a stored value of a kind in a column of a declaration.
type cell struct {
	spec conversion.Spec
	kind conversion.Kind
	raw  string
	want string
}

// opt changes a case's stored value or its workbook.
type opt func(*conversion.Stored, *conversion.Column)

// elapsed says the cell's number format is a time format.
func elapsed(v *conversion.Stored, _ *conversion.Column) { v.Elapsed = true }

// from1904 says the workbook counts its dates from 1904.
func from1904(_ *conversion.Stored, c *conversion.Column) { c.Dates1904(true) }

// stored gives what one cell becomes: its value, NULL, or its reason.
func stored(t testing.TB, spec conversion.Spec, kind conversion.Kind, raw string, opts ...opt) string {
	t.Helper()
	c := columnOf(t, spec)
	c.From("orders.xlsx")
	v := conversion.Stored{Kind: kind, Raw: []byte(raw)}
	for _, o := range opts {
		o(&v, c)
	}
	c.Cell(v, conversion.Place{Sheet: "Export", Row: 7, Col: 3})
	if c.Len() != 1 {
		t.Fatalf("%d rows after one cell", c.Len())
	}
	count, first := c.Misfits()
	if count == 0 {
		return at(c, 0)
	}
	if !c.IsNull(0) || count != 1 || len(first) != 1 {
		t.Fatalf("a value that does not fit left %d misfits, %+v, and the row %s", count, first, at(c, 0))
	}
	out := "fails: " + first[0].Reason
	if first[0].Key != "" {
		out += "; declare " + first[0].Key
	}
	return out
}

func typed(typ string) conversion.Spec { return conversion.Spec{Type: typ} }

func runCells(t *testing.T, cases []cell, opts ...opt) {
	t.Helper()
	for _, c := range cases {
		if got := stored(t, c.spec, c.kind, c.raw, opts...); !same(got, c.want) {
			t.Errorf("%s %+v, a cell of kind %d holding %q\n got %s\nwant %s", c.spec.Type, c.spec.Keys, c.kind, c.raw, got, c.want)
		}
	}
}

func TestAStoredNumberLandsInANumberColumnRoundedTo15SignificantDigits(t *testing.T) {
	runCells(t, []cell{
		{typed("int"), conversion.Number, "12", "12"},
		{typed("int"), conversion.Number, "-2", "-2"},
		{typed("int"), conversion.Number, "1E3", "1000"},
		{typed("int"), conversion.Number, "1.6", "fails: is not a whole number"},
		// What Excel shows as 3 is 3.
		{typed("int"), conversion.Number, "3.0000000000000004", "3"},
		{typed("decimal(18,2)"), conversion.Number, "56.970000000000006", "56.97"},
		{typed("decimal(18,2)"), conversion.Number, "0.125", "0.13"},
		{typed("decimal(18,2)"), conversion.Number, "-0.125", "-0.13"},
		{typed("money"), conversion.Number, "1020", "1020.0000"},
		{typed("float"), conversion.Number, "0.1", "0.1"},
		{typed("float"), conversion.Number, "0.30000000000000004", "0.3"},
		{typed("real"), conversion.Number, "1.5", "1.5"},
		{typed("tinyint"), conversion.Number, "256", "fails: is outside 0 to 255"},
	})
}

func TestAStoredNumberOfTenToThe15OrMoreFailsWhereTheCellCannotHoldItExactly(t *testing.T) {
	const why = "fails: is a stored number of 16 digits or more, which a cell does not hold exactly: a number that long must be stored as text"
	runCells(t, []cell{
		{typed("bigint"), conversion.Number, "999999999999999", "999999999999999"},
		{typed("bigint"), conversion.Number, "1000000000000000", why},
		{typed("bigint"), conversion.Number, "9312350001234567", why},
		{typed("bigint"), conversion.Number, "1E+15", why},
		{typed("decimal(38,2)"), conversion.Number, "1234567890123456", why},
		{typed("money"), conversion.Number, "-1234567890123456", why},
		// A float takes it as rounded.
		{typed("float"), conversion.Number, "1234567890123456", "1.23456789012346e+15"},
		{typed("real"), conversion.Number, "1E+20", "1.0000000200408773e+20"},
	})
}

func TestAStoredNumberInADateColumnIsASerialInTheWorkbooksDateSystem(t *testing.T) {
	runCells(t, []cell{
		{typed("date"), conversion.Number, "46328", "2026-11-02"},
		{typed("date"), conversion.Number, "1", "1900-01-01"},
		{typed("date"), conversion.Number, "59", "1900-02-28"},
		{typed("date"), conversion.Number, "61", "1900-03-01"},
		// A date column drops a time.
		{typed("date"), conversion.Number, "46328.75", "2026-11-02"},
		{typed("datetime2(0)"), conversion.Number, "46329.385416666664", "2026-11-03 09:15:00"},
		// Rounded to the nearest millisecond before it is fitted.
		{typed("datetime2(6)"), conversion.Number, "46329.3854166666", "2026-11-03 09:15:00"},
		{typed("datetime2(3)"), conversion.Number, "46328.000011585", "2026-11-02 00:00:01.001"},
		{typed("date"), conversion.Number, "0", "fails: is stored as day 0, which is no date"},
		{typed("date"), conversion.Number, "60", "fails: is stored as day 60, which Excel has as 29 February 1900, a day that never was"},
		{typed("date"), conversion.Number, "-3", "fails: is stored as a negative number, which is no date and no time"},
		{typed("date"), conversion.Number, "2958465", "9999-12-31"},
		{typed("date"), conversion.Number, "2958466", "fails: is stored as a day after 9999-12-31"},
		{typed("smalldatetime"), conversion.Number, "73051", "fails: is outside 1900-01-01 to 2079-06-06"},
	})
	runCells(t, []cell{
		{typed("date"), conversion.Number, "0", "1904-01-01"},
		{typed("date"), conversion.Number, "60", "1904-03-01"},
		{typed("date"), conversion.Number, "44866", "2026-11-02"},
		{typed("date"), conversion.Number, "-1", "fails: is stored as a negative number"},
	}, from1904)
}

func TestATimeColumnTakesAStoredNumberOnlyFrom0UpTo1(t *testing.T) {
	runCells(t, []cell{
		{typed("time(0)"), conversion.Number, "0", "00:00:00"},
		{typed("time(0)"), conversion.Number, "0.5", "12:00:00"},
		{typed("time(0)"), conversion.Number, "0.385416666666667", "09:15:00"},
		{typed("time(0)"), conversion.Number, "1", "fails: is stored as a number of 1 or more, which is a day or longer and no time of day"},
		{typed("time(0)"), conversion.Number, "46328.5", "fails: is stored as a number of 1 or more"},
		{typed("time(0)"), conversion.Number, "-0.5", "fails: is stored as a negative number"},
	})
}

func TestAStoredNumberIsAlsoTriedAsItsDigitsAgainstFormatsUnderTheRuleForTwoFits(t *testing.T) {
	formats := func(typ string, list ...string) conversion.Spec {
		return conversion.Spec{Type: typ, Keys: conversion.Keys{Formats: list}}
	}
	noSerials := func(typ string, list ...string) conversion.Spec {
		return conversion.Spec{Type: typ, Keys: conversion.Keys{Formats: list, NoSerials: true}}
	}
	const two = "fails: can be read as two different dates or times"
	runCells(t, []cell{
		// 20261227 is past the last serial, so only its digits read.
		{formats("date", "yyyyMMdd"), conversion.Number, "20261227", "2026-12-27"},
		// 261227 is a serial too, in the year 2615.
		{formats("date", "yyMMdd"), conversion.Number, "261227", two},
		{noSerials("date", "yyMMdd"), conversion.Number, "261227", "2026-12-27"},
		// 01122026 typed as a number lost its nought: it is given back, up to
		// the format's width.
		{formats("date", "ddMMyyyy"), conversion.Number, "1122026", two},
		{noSerials("date", "ddMMyyyy"), conversion.Number, "1122026", "2026-12-01"},
		// A format that is not digits alone reads no stored number.
		{formats("date", "d/M/yyyy"), conversion.Number, "46328", "2026-11-02"},
		{formats("date", "d MMM yyyy"), conversion.Number, "46328", "2026-11-02"},
		// The serial and the digits agree: one reading.
		{formats("date", "yyyyMMdd"), conversion.Number, "46328", "2026-11-02"},
		{noSerials("date"), conversion.Number, "46328", "fails: is a stored number, and the column declares serials: false, so no stored number in it is a date"},
		{noSerials("date", "yyyyMMdd"), conversion.Number, "46328", "fails: is a stored number that fits none of the formats declared, and the column declares serials: false"},
		// Text is read as it was, whatever serials says.
		{noSerials("date"), conversion.Text, "2026-11-02", "2026-11-02"},
	})
}

func TestAStoredDurationIsAStoredNumberUnderATimeFormat(t *testing.T) {
	hours := func(typ string) conversion.Spec {
		return conversion.Spec{Type: typ, Keys: conversion.Keys{Duration: "hours"}}
	}
	minutes := conversion.Spec{Type: "int", Keys: conversion.Keys{Duration: "minutes"}}
	runCells(t, []cell{
		// 76:30 is stored as 3.1875 days.
		{hours("decimal(9,2)"), conversion.Number, "3.1875", "76.50"},
		{hours("float"), conversion.Number, "0.3125", "7.5"},
		{minutes, conversion.Number, "0.0625", "90"},
		{hours("int"), conversion.Number, "0.3125", "fails: is not a whole number"},
		// Rounded to the nearest millisecond first.
		{hours("decimal(9,2)"), conversion.Number, "0.31249999999", "7.50"},
		{hours("decimal(9,2)"), conversion.Number, "-0.5", "-12.00"},
	}, elapsed)
	runCells(t, []cell{
		// A plain 7.5 is never taken as days.
		{hours("decimal(9,2)"), conversion.Number, "7.5", "fails: is a stored number in a cell whose number format is no time format, so it is no stored duration: where hours are typed as plain numbers, declare a number column with no duration"},
		{hours("decimal(9,2)"), conversion.Text, "36:30", "36.50"},
	})
}

func TestABooleanCellFitsBitAndTextOnly(t *testing.T) {
	runCells(t, []cell{
		{typed("bit"), conversion.Boolean, "1", "true"},
		{typed("bit"), conversion.Boolean, "0", "false"},
		{typed("varchar(10)"), conversion.Boolean, "1", `"TRUE"`},
		{typed("nvarchar(10)"), conversion.Boolean, "0", `"FALSE"`},
		{typed("int"), conversion.Boolean, "1", "fails: is a boolean cell, which fits bit and text only"},
		{typed("date"), conversion.Boolean, "1", "fails: is a boolean cell"},
		{typed("varchar(3)"), conversion.Boolean, "1", "fails: is longer than 3 characters"},
	})
}

func TestAStoredNumberInABitColumnFitsOnlyAs1Or0OrByItsDigitsAgainstTheWordsDeclared(t *testing.T) {
	words := conversion.Spec{Type: "bit", Keys: conversion.Keys{Yes: []string{"2"}, No: []string{"0", "n"}}}
	runCells(t, []cell{
		{typed("bit"), conversion.Number, "1", "true"},
		{typed("bit"), conversion.Number, "0", "false"},
		{typed("bit"), conversion.Number, "1.0", "true"},
		{typed("bit"), conversion.Number, "2", "fails: is stored as a number other than 1 or 0"},
		{typed("bit"), conversion.Number, "0.5", "fails: is stored as a number other than 1 or 0"},
		{words, conversion.Number, "2", "true"},
		{words, conversion.Number, "0", "false"},
		{words, conversion.Number, "1", "fails: is not one of the words declared for yes and for no"},
	})
}

func TestADateCellOfAStrictWorkbookLoadsAsAStoredSerialDoes(t *testing.T) {
	runCells(t, []cell{
		{typed("date"), conversion.ISODate, "2026-11-02", "2026-11-02"},
		{typed("date"), conversion.ISODate, "2026-11-02T09:15:00", "2026-11-02"},
		{typed("datetime2(3)"), conversion.ISODate, "2026-11-02T09:15:00.0004", "2026-11-02 09:15:00"},
		{typed("time(0)"), conversion.ISODate, "09:15:00", "09:15:00"},
		// In a number column it lands its serial, as the same cell saved the
		// usual way does.
		{typed("int"), conversion.ISODate, "2026-11-02", "46328"},
		{typed("decimal(18,4)"), conversion.ISODate, "2026-11-02T12:00:00", "46328.5000"},
		{typed("float"), conversion.ISODate, "1900-01-01", "1"},
		{typed("bit"), conversion.ISODate, "2026-11-02", "fails: is a date cell, which a bit column does not take"},
	})
}

func TestATextColumnOverANumberCellFailsSayingTheNumberAsShownIsNotBuilt(t *testing.T) {
	const why = "fails: is a stored number, and a text column loads a number as the cell shows it, which this engine does not yet build: only a number, a date or a bit column takes a number cell"
	runCells(t, []cell{
		{typed("nvarchar(20)"), conversion.Number, "10442", why},
		{typed("varchar(max)"), conversion.Number, "9312350001234", why},
		{typed("char(13)"), conversion.ISODate, "2026-11-02", "fails: is a date cell, and a text column loads a date as the cell shows it, which this engine does not yet build"},
		{typed("uniqueidentifier"), conversion.Number, "12", "fails: is not in the form 8-4-4-4-12"},
	})
}

func TestAFormulaWithNoSavedValueFailsWhateverTheTypeAndAnErrorCellUnlessItIsANullWord(t *testing.T) {
	nulls := func(typ string, words ...string) conversion.Spec {
		return conversion.Spec{Type: typ, Block: conversion.Block{NullWords: words}}
	}
	for _, typ := range []string{"int", "nvarchar(20)", "date", "bit", "float"} {
		runCells(t, []cell{
			{typed(typ), conversion.NoSavedValue, "", "fails: the cell's formula has no saved value: open the workbook in Excel and save it"},
			{nulls(typ, "#N/A"), conversion.NoSavedValue, "", "fails: the cell's formula has no saved value"},
			{typed(typ), conversion.Error, "#N/A", `fails: is an error cell; declare null_words: ["#N/A"]`},
			{typed(typ), conversion.Error, "#DIV/0!", `fails: is an error cell; declare null_words: ["#DIV/0!"]`},
			{nulls(typ, "#n/a"), conversion.Error, "#N/A", "NULL"},
			{nulls(typ, "#N/A"), conversion.Error, "#REF!", `fails: is an error cell; declare null_words: ["#REF!"]`},
		})
	}
}

func TestANullWordIsMatchedAgainstAStoredNumbersPlainDigitsAndABooleanAsShown(t *testing.T) {
	nulls := func(typ string, words ...string) conversion.Spec {
		return conversion.Spec{Type: typ, Block: conversion.Block{NullWords: words}}
	}
	runCells(t, []cell{
		{nulls("int", "-999"), conversion.Number, "-999", "NULL"},
		{nulls("int", "-999"), conversion.Number, "-999.0", "NULL"},
		{nulls("datetime2(0)", "0"), conversion.Number, "0", "NULL"},
		{nulls("nvarchar(20)", "0"), conversion.Number, "0", "NULL"},
		// A 0 that an accounting format shows as - is not NULL where - is a
		// null word: it is matched by its digits.
		{nulls("int", "-"), conversion.Number, "0", "0"},
		{nulls("int", "0.1"), conversion.Number, "0.1", "NULL"},
		{nulls("bit", "false"), conversion.Boolean, "0", "NULL"},
		{nulls("bit", "false"), conversion.Boolean, "1", "true"},
		{nulls("int", "TRUE"), conversion.Boolean, "1", "NULL"},
		{nulls("int", "n/a"), conversion.Text, " N/A ", "NULL"},
	})
}

func TestACellOfTextIsTrimmedAndACellOfSpacesIsEmptyTextInATextColumnAndNULLInAnyOther(t *testing.T) {
	runCells(t, []cell{
		{typed("nvarchar(40)"), conversion.Text, "Oakhaven Stores  ", `"Oakhaven Stores"`},
		{typed("nvarchar(40)"), conversion.Text, "\u00a0Tidewater Chandlery", `"Tidewater Chandlery"`},
		{typed("nvarchar(40)"), conversion.Text, "   ", `""`},
		{typed("nvarchar(40)"), conversion.Text, "", `""`},
		{typed("int"), conversion.Text, "   ", "NULL"},
		{typed("int"), conversion.Text, "", "NULL"},
		{typed("date"), conversion.Text, "", "NULL"},
		{conversion.Spec{Type: "int", NotNull: true}, conversion.Text, " ", "fails: holds no value, and the column is declared nullable: false"},
	})
}

// The conversion is one piece of code for every format, so a CSV field and an
// Excel cell of the same text cannot be read by two sets of rules: every
// text here gives one result both ways, but for a text column's spaces.
func TestACSVFieldAndAnExcelCellOfTheSameTextGiveTheSameResult(t *testing.T) {
	specs := []conversion.Spec{
		typed("int"), typed("bigint"), typed("decimal(18,2)"), typed("money"), typed("float"),
		typed("date"), typed("datetime2(3)"), typed("time(0)"), typed("bit"), typed("uniqueidentifier"),
		typed("nvarchar(20)"), typed("char(4)"),
		{Type: "decimal(18,2)", Keys: conversion.Keys{DecimalMark: ",", ThousandsMark: ".", Negative: []string{"brackets", "trailing_minus"}, Symbols: []string{"£", "EUR"}, Percent: true}},
		{Type: "date", Keys: conversion.Keys{Formats: []string{"d/M/yyyy", "M/d/yyyy", "d MMM yyyy"}}},
		{Type: "datetime2(0)", Keys: conversion.Keys{Formats: []string{"dd/MM/yyyy HH:mm"}}},
		{Type: "bit", Keys: conversion.Keys{Yes: []string{"ja"}, No: []string{"nein"}}},
		{Type: "int", Keys: conversion.Keys{Duration: "minutes"}},
		{Type: "int", NotNull: true},
		{Type: "int", Block: conversion.Block{NullWords: []string{"-", "n/a"}, ThousandsMark: ","}},
	}
	texts := []string{
		"", " ", "12", " 12 ", "-2", "1.6", "1,200", "1.200,50", "(9.00)", "310.00-", "£124.00", "15%", "1E3", "forty",
		"2026-11-03", "2026-11-05 08:30:00", "03/11/2026", "13/11/2026", "11/13/2026", "5 Nov 2026", "31/11/2026",
		"03/11/2026 14:05", "09:15", "36:30", "Yes", "y", "TRUE", "0", "1", "ja", "NEIN", "-", "N/A", "NULL",
		"0f8fad5b-d9cb-469f-a165-70867728950e", "abcd", "abcde", "0010441", "#N/A",
	}
	for _, spec := range specs {
		for _, text := range texts {
			field, cell := landed(t, spec, text), stored(t, spec, conversion.Text, text)
			cell, _, _ = strings.Cut(cell, "; declare ")
			if strings.HasPrefix(spec.Type, "nvarchar") || strings.HasPrefix(spec.Type, "char") {
				// A CSV field lands with its spaces and a cell's text is trimmed.
				field = strings.ReplaceAll(field, " ", "")
				cell = strings.ReplaceAll(cell, " ", "")
			}
			if field != cell {
				t.Errorf("%s %+v, the text %q\na CSV field gives %s\nan Excel cell gives %s", spec.Type, spec.Keys, text, field, cell)
			}
		}
	}
}

func TestACellThatDoesNotFitIsNamedByItsSheetAndItsCell(t *testing.T) {
	c := columnOf(t, conversion.Spec{Type: "decimal(18,2)"})
	c.From("branch-sales-2026-11.xlsx")
	c.Cell(conversion.Stored{Kind: conversion.Text, Raw: []byte("1,204.50")}, conversion.Place{Sheet: "Sales Nov-26", Row: 42, Col: 8})
	c.Absent(conversion.Place{Sheet: "Sales Nov-26", Row: 43, Col: 28})
	got := c.Report("net_sales")
	want := `net_sales: 1 value does not fit decimal(18,2). branch-sales-2026-11.xlsx, sheet "Sales Nov-26", H42: "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ",".`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if at := (conversion.Place{Sheet: "Sales Nov-26", Row: 43, Col: 28}).String(); at != `sheet "Sales Nov-26", AB43` {
		t.Errorf("a cell is named %s", at)
	}
}
