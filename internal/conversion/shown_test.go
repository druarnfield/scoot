package conversion_test

// A text column over a cell that holds a number loads the number as shown
// (ADRs 0026 and 0029): the conversion hands the stored number to the
// renderer with the cell's number format, and words what the renderer
// refuses. The renderer's own table of cases is in internal/numshown.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/numshown"
)

// under gives the cell a number format: the id its style names and the
// format's code.
func under(id int, code string) opt {
	return func(v *conversion.Stored, _ *conversion.Column) { v.Format = numshown.Read(id, code) }
}

// ownFormat is the id of a format a workbook defines itself.
const ownFormat = 164

func shortDate(typ, written string) conversion.Spec {
	return conversion.Spec{Type: typ, Keys: conversion.Keys{ShortDate: written}}
}

func TestATextColumnLoadsAStoredNumberAsItsNumberFormatShowsIt(t *testing.T) {
	for _, c := range []struct {
		typ, raw, code, want string
	}{
		{"nvarchar(20)", "10442", "0000000", `"0010442"`},
		{"varchar(20)", "1200.5", "#,##0.00", `"1,200.50"`},
		{"varchar(20)", "46383", "dd/mm/yyyy", `"27/12/2026"`},
		{"varchar(20)", "46383", "d mmmm yyyy", `"27 December 2026"`},
		{"char(3)", "46384", "ddd", `"Mon"`},
		{"varchar(20)", "0.155", "0%", `"16%"`},
		// What the workbook's XML writes with 17 digits is the 15 Excel holds.
		{"varchar(20)", "54.505000000000003", "0.000", `"54.505"`},
		{"varchar(20)", "1.2345E4", "0", `"12345"`},
		// Padding and fill show nothing, and the text is trimmed.
		{"varchar(20)", "1", `_($* #,##0_);_($* (#,##0);_($* "-"_);_(@_)`, `"$1"`},
		// A format that hides the value lands empty text, which is not NULL.
		{"varchar(20)", "0", "0;;;@", `""`},
		{"varchar(20)", "-0.001", "0.00", `"-0.00"`},
		{"varchar(20)", "60", "dd/mm/yyyy", `"29/02/1900"`},
		// A text column's length counts the number as shown.
		{"varchar(6)", "10442", "0000000", "fails: is longer than 6 characters"},
	} {
		if got := stored(t, typed(c.typ), conversion.Number, c.raw, under(ownFormat, c.code)); got != c.want {
			t.Errorf("%s, %s under %q\n got %s\nwant %s", c.typ, c.raw, c.code, got, c.want)
		}
	}
}

func TestANumberUnderGeneralOrNoFormatLandsItsPlainDigitsAt15SignificantDigits(t *testing.T) {
	for raw, want := range map[string]string{
		"9312350001234":         `"9312350001234"`,
		"18474075.5625":         `"18474075.5625"`,
		"54.505000000000003":    `"54.505"`,
		"0.30000000000000004":   `"0.3"`,
		"1234567890123456":      `"1234567890123460"`,
		"-12.5":                 `"-12.5"`,
		"1E+21":                 `"1E+21"`,
		"0":                     `"0"`,
		"123456789012345678901": `"1.23456789012346E+20"`,
	} {
		if got := stored(t, typed("varchar(40)"), conversion.Number, raw); got != want {
			t.Errorf("%s with no format = %s, want %s", raw, got, want)
		}
		if got := stored(t, typed("varchar(40)"), conversion.Number, raw, under(0, "General")); got != want {
			t.Errorf("%s under General = %s, want %s", raw, got, want)
		}
	}
}

func TestADateIsShownInTheWorkbooksDateSystem(t *testing.T) {
	if got := stored(t, typed("varchar(20)"), conversion.Number, "44921", under(ownFormat, "dd/mm/yyyy"), from1904); got != `"27/12/2026"` {
		t.Errorf("serial 44921 of a workbook that counts from 1904 = %s", got)
	}
}

func TestTheSystemsShortDateFailsInATextColumnUntilShortDateSaysHowItIsWritten(t *testing.T) {
	const declare = "declare short_date on the column or in the excel block to say how that date is written, or make the column a date column, which takes the cell whatever its format"
	got := stored(t, typed("varchar(20)"), conversion.Number, "46383", under(14, "mm-dd-yy"))
	for _, want := range []string{"fails: ", "built-in format 14", "the short date of whoever opens the workbook", declare} {
		if !strings.Contains(got, want) {
			t.Errorf("built-in format 14 with no short_date\n  got %s\n lacks %s", got, want)
		}
	}
	if got := stored(t, typed("varchar(20)"), conversion.Number, "46383.5", under(22, "m/d/yy h:mm")); !strings.Contains(got, "built-in format 22") || !strings.Contains(got, declare) {
		t.Errorf("built-in format 22 with no short_date = %s", got)
	}

	for _, c := range []struct {
		spec      conversion.Spec
		id        int
		raw, want string
	}{
		{shortDate("varchar(20)", "dd/MM/yyyy"), 14, "46383", `"27/12/2026"`},
		{shortDate("varchar(20)", "dd/MM/yyyy"), 22, "46383.5", `"27/12/2026 12:00"`},
		{shortDate("varchar(20)", "d.M.yy"), 14, "46027", `"5.1.26"`},
		{shortDate("varchar(30)", "ddd d MMM yyyy"), 14, "46383", `"Sun 27 Dec 2026"`},
		{shortDate("varchar(30)", "yyyy'-'MM'-'dd"), 22, "46383.38125", `"2026-12-27 9:09"`},
		// The excel block's, where the column gives none; the column's own
		// replaces it.
		{conversion.Spec{Type: "varchar(20)", Block: conversion.Block{ShortDate: "MM/dd/yyyy"}}, 14, "46383", `"12/27/2026"`},
		{conversion.Spec{Type: "varchar(20)", Keys: conversion.Keys{ShortDate: "dd/MM/yyyy"}, Block: conversion.Block{ShortDate: "MM/dd/yyyy"}}, 14, "46383", `"27/12/2026"`},
	} {
		code := "mm-dd-yy"
		if c.id == 22 {
			code = "m/d/yy h:mm"
		}
		if got := stored(t, c.spec, conversion.Number, c.raw, under(c.id, code)); got != c.want {
			t.Errorf("%+v, built-in format %d of %s\n got %s\nwant %s", c.spec.Keys, c.id, c.raw, got, c.want)
		}
	}

	// A format the workbook defines itself with the code of built-in 14 is
	// shown as its code is written, whatever short_date says.
	if got := stored(t, shortDate("varchar(20)", "dd/MM/yyyy"), conversion.Number, "46383", under(ownFormat, "mm-dd-yy")); got != `"12-27-26"` {
		t.Errorf("a custom format mm-dd-yy = %s", got)
	}
}

func TestTheTagsOfTheSystemsLongDateAndTimeStayRefusedWithShortDateOrWithout(t *testing.T) {
	for _, spec := range []conversion.Spec{typed("varchar(40)"), shortDate("varchar(40)", "dd/MM/yyyy")} {
		for _, code := range []string{`[$-F800]dddd\,\ mmmm\ dd\,\ yyyy`, `[$-F400]h:mm:ss\ AM/PM`} {
			got := stored(t, spec, conversion.Number, "46383.5", under(ownFormat, code))
			for _, want := range []string{"fails: ", code[:8], "of whoever opens the workbook", "no key says how", "a date column takes the cell whatever its format"} {
				if !strings.Contains(got, want) {
					t.Errorf("%q, short_date %q\n  got %s\n lacks %s", code, spec.ShortDate, got, want)
				}
			}
			if strings.Contains(got, "declare short_date") {
				t.Errorf("%q: the failure points to short_date, which does not show it: %s", code, got)
			}
		}
	}
}

func TestWhatTheRendererCannotShowExactlyFailsNamingTheFormat(t *testing.T) {
	for _, c := range []struct {
		id         int
		raw, code  string
		name, what string
	}{
		{ownFormat, "0.5", "# ?/?", `"# ?/?"`, "a fraction"},
		{ownFormat, "5", "[DBNum1]General", `"[DBNum1]General"`, "[DBNum]"},
		{ownFormat, "46383", `[$-411]ggge"年"m"月"`, `ggge`, "era"},
		{ownFormat, "46383", "[$-40C]d mmmm yyyy", `"[$-40C]d mmmm yyyy"`, "other than English"},
		{7, "5", `"$"#,##0.00_);("$"#,##0.00)`, "built-in format 7", "currency"},
		{30, "46383", "", "built-in format 30", "language"},
		{ownFormat, "-1", "dd/mm/yyyy", `"dd/mm/yyyy"`, "negative number as a date"},
	} {
		got := stored(t, typed("nvarchar(40)"), conversion.Number, c.raw, under(c.id, c.code))
		for _, want := range []string{"fails: ", c.name, c.what, "whatever its format"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s under format %d %q\n  got %s\n lacks %s", c.raw, c.id, c.code, got, want)
			}
		}
	}
}

// An accounting format shows 0 as "-", and the 0 does not load as NULL
// where "-" is a null word (ADR 0026): a null word is matched against the
// stored digits, before the number is shown.
func TestANullWordIsNeverMatchedAgainstANumberAsShown(t *testing.T) {
	nulls := func(words ...string) conversion.Spec {
		return conversion.Spec{Type: "varchar(20)", Block: conversion.Block{NullWords: words}}
	}
	accounting := under(ownFormat, `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`)
	for _, c := range []struct {
		spec      conversion.Spec
		raw       string
		format    opt
		want      string
		ofTheCase string
	}{
		{nulls("-"), "0", accounting, `"-"`, "a 0 shown as - where - is a null word"},
		{nulls("0010442"), "10442", under(ownFormat, "0000000"), `"0010442"`, "a null word that is the number as shown"},
		{nulls("27/12/2026"), "46383", under(ownFormat, "dd/mm/yyyy"), `"27/12/2026"`, "a null word that is the date as shown"},
		{nulls("" + "n/a"), "0", under(ownFormat, `"n/a"`), `"n/a"`, "a format that shows a word"},
		// The stored digits are matched, as in every other column.
		{nulls("0"), "0", accounting, "NULL", "a 0 where 0 is a null word"},
		{nulls("10442"), "10442", under(ownFormat, "0000000"), "NULL", "the stored digits as a null word"},
	} {
		if got := stored(t, c.spec, conversion.Number, c.raw, c.format); got != c.want {
			t.Errorf("%s: got %s, want %s", c.ofTheCase, got, c.want)
		}
	}
}

func TestAStrictWorkbooksDateCellIsShownThroughItsFormatAsItsSerialIs(t *testing.T) {
	for _, c := range []struct {
		spec      conversion.Spec
		id        int
		raw, code string
		opts      []opt
		want      string
	}{
		{typed("char(10)"), ownFormat, "2026-12-27", "dd/mm/yyyy", nil, `"27/12/2026"`},
		{typed("varchar(20)"), ownFormat, "2026-12-27T12:00:00", "d mmm yyyy h:mm", nil, `"27 Dec 2026 12:00"`},
		{typed("varchar(20)"), ownFormat, "2026-12-27", "dd/mm/yyyy", []opt{from1904}, `"27/12/2026"`},
		{shortDate("varchar(20)", "dd/MM/yyyy"), 14, "2026-12-27", "mm-dd-yy", nil, `"27/12/2026"`},
		{typed("varchar(20)"), 0, "2026-12-27", "General", nil, `"46383"`},
	} {
		got := stored(t, c.spec, conversion.ISODate, c.raw, append(c.opts, under(c.id, c.code))...)
		if got != c.want {
			t.Errorf("a date cell %s under %q = %s, want %s", c.raw, c.code, got, c.want)
		}
	}
	if got := stored(t, typed("varchar(20)"), conversion.ISODate, "2026-12-27", under(14, "mm-dd-yy")); !strings.Contains(got, "declare short_date") {
		t.Errorf("a date cell under built-in format 14 = %s", got)
	}
	if got := stored(t, typed("uniqueidentifier"), conversion.ISODate, "2026-12-27"); !strings.Contains(got, "fails: is not in the form 8-4-4-4-12") {
		t.Errorf("a date cell in a uniqueidentifier column = %s", got)
	}
	if got := stored(t, typed("uniqueidentifier"), conversion.Number, "12"); !strings.Contains(got, "fails: is not in the form 8-4-4-4-12") {
		t.Errorf("a number cell in a uniqueidentifier column = %s", got)
	}
}

func TestShortDateIsADateInTheLettersOfFormatOnATextColumn(t *testing.T) {
	problems := func(spec conversion.Spec) string {
		var said []string
		for _, p := range conversion.Problems(spec) {
			said = append(said, p.Message)
		}
		for _, p := range conversion.BlockProblems(spec.Block) {
			said = append(said, "block: "+p.Message)
		}
		return strings.Join(said, "\n")
	}
	for _, c := range []struct {
		spec conversion.Spec
		want string
	}{
		{shortDate("nvarchar(20)", "dd/MM/yyyy"), ""},
		{shortDate("char(8)", "d.M.yy"), ""},
		{shortDate("varchar(30)", "dddd d MMMM yyyy"), ""},
		{shortDate("date", "dd/MM/yyyy"), "short_date: only a text column takes short_date, and date is not one: a date column takes the cell whatever its format"},
		{shortDate("int", "dd/MM/yyyy"), "short_date: only a text column takes short_date, and int is not one"},
		{shortDate("varchar(20)", "dd/mm/yyyy"), `short_date: "dd/mm/yyyy" holds a time (m), and the short date is a date and no more: a month is M`},
		{shortDate("varchar(20)", "dd/MM/yyyy HH:mm"), `short_date: "dd/MM/yyyy HH:mm" holds a time (H), and the short date is a date and no more`},
		{shortDate("varchar(20)", "MM/yyyy"), `short_date: "MM/yyyy" holds part of a date, and a date needs a day (d or dd), a month and a year`},
		{shortDate("varchar(20)", "dd/MM/yyyy/Q"), `short_date: "dd/MM/yyyy/Q" holds Q, which is not among the letters taken`},
		{conversion.Spec{Type: "int", Block: conversion.Block{ShortDate: "dd/MM/yyyy"}}, ""},
		{conversion.Spec{Type: "varchar(9)", Block: conversion.Block{ShortDate: "yyyy"}}, `block: short_date: "yyyy" holds part of a date`},
	} {
		got := problems(c.spec)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s with short_date %q, the block's %q\n got %s\nwant %s", c.spec.Type, c.spec.ShortDate, c.spec.Block.ShortDate, got, c.want)
		}
	}
}
