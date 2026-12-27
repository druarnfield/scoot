package filepattern_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/filepattern"
)

func TestASheetPatternTakesExcelsWildcardsAndNameParts(t *testing.T) {
	for _, tc := range []struct {
		pattern, name, want string
	}{
		{"Sales {month}", "Sales Nov-26", "[[Nov-26]]"},
		{"sales {month}", "  SALES   Nov-26 ", "[[Nov-26]]"},
		{"Sales {month}", "Sales ", "[]"},
		{"Sales {month}", "Returns Nov-26", "[]"},
		{"{region} - {year}", "North - 2026", "[[North 2026]]"},
		{"{region} - {year}", "North - East - 2026", "[[North East - 2026] [North - East 2026]]"},
		{"Budget - *", "Budget - IT ", "[[]]"},
		{"Budget - *", "Lists", "[]"},
		{"Q? {year}", "Q3 2026", "[[2026]]"},
		{"What~? {n}", "What? 7", "[[7]]"},
		{"~{x~} {n}", "{x} 7", "[[7]]"},
		{"*{n}*", "ab", "[[a] [ab]]"},
		{"* {n}", "a b c", "[[b c] [c]]"},
		{"a*b*c", "aXbXbXc", "[[]]"},
	} {
		p, err := filepattern.ParseSheets(tc.pattern)
		if err != nil {
			t.Errorf("%s: %v", tc.pattern, err)
			continue
		}
		if got := fmt.Sprint(p.Readings(tc.name)); got != tc.want {
			t.Errorf("%q against %q gave %s, want %s", tc.pattern, tc.name, got, tc.want)
		}
	}
}

func TestASheetPatternThatCannotBeReadSaysWhy(t *testing.T) {
	for pattern, want := range map[string]string{
		" ":                `must not be empty`,
		"Sales {a}{b}":     `has nothing between the name parts a and b`,
		"{Month} {month}":  `has two name parts called month`,
		"Sales {month":     `holds a { that is not closed`,
		"Sales month}":     `holds a } with no { before it`,
		"Sales {}":         `holds a name part with no name`,
		"Sales {mon*th} x": `holds "*" in the name part {mon*th}`,
	} {
		if _, err := filepattern.ParseSheets(pattern); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error that says %s", pattern, err, want)
		}
	}
	p, err := filepattern.ParseSheets("Sales {month} {Year}")
	if err != nil || fmt.Sprint(p.Parts()) != "[month Year]" || p.Plain() {
		t.Errorf("got %v, %v", p, err)
	}
	if p, _ := filepattern.ParseSheets("Sales ~* 2026"); !p.Plain() {
		t.Error("a pattern of literal characters alone is not said to be plain")
	}
}

func TestARangeIsColumnsRowsOrCells(t *testing.T) {
	for text, want := range map[string]string{
		"B:J":       "{1 2 1048576 10}",
		"b:j":       "{1 2 1048576 10}",
		"4:20":      "{4 1 20 16384}",
		"B4:J20":    "{4 2 20 10}",
		"$B$4:$J$8": "{4 2 8 10}",
		"C":         "{1 3 1048576 3}",
		"C7":        "{7 3 7 3}",
		"XFD:XFD":   "{1 16384 1048576 16384}",
	} {
		got, err := filepattern.ParseRange(text)
		if err != nil || fmt.Sprint(got) != want {
			t.Errorf("%s: got %v, %v, want %s", text, got, err, want)
		}
	}
	for text, want := range map[string]string{
		"":        "is not a range of a sheet",
		"B:4":     "is not a range of a sheet",
		"B4:J":    "is not a range of a sheet",
		"B0:C3":   "is not a range of a sheet",
		"XFE:XFF": "is not a range of a sheet",
		"Sales":   "is not a range of a sheet",
		"A1,B2":   "is not a range of a sheet",
		"J:B":     "ends before it starts",
		"B9:C3":   "ends before it starts",
	} {
		if _, err := filepattern.ParseRange(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error that says %s", text, err, want)
		}
	}
}

func TestAColumnIsNamedByItsLetters(t *testing.T) {
	for text, want := range map[string]int{"A": 1, "h": 8, "AB": 28, "XFD": 16384, "XFE": 0, "": 0, "7": 0, "B7": 0, "A-B": 0} {
		if got, ok := filepattern.ColumnLetters(text); got != want || ok != (want > 0) {
			t.Errorf("%q: got %d, %v, want %d", text, got, ok, want)
		}
	}
}

func TestWhatADefinedNameRefersTo(t *testing.T) {
	for refers, want := range map[string]string{
		"Rates!$B$4:$D$8":            "Rates {4 2 8 4}",
		"'Budget - IT '!$A$5:$P$17":  "Budget - IT  {5 1 17 16}",
		"'Tom''s sheet'!$A:$C":       "Tom's sheet {1 1 1048576 3}",
		"=Rates!B4":                  "Rates {4 2 4 2}",
		"Rates!$B$4:$D$8,Rates!$F$4": "",
		"#REF!":                      "",
		"OFFSET(Rates!$A$1,0,0,5,2)": "",
		"$B$4:$D$8":                  "",
		"'Rates!$B$4":                "",
	} {
		sheet, cells, err := filepattern.RefersTo(refers)
		got := ""
		if err == nil {
			got = fmt.Sprint(sheet, " ", cells)
		} else if !strings.Contains(err.Error(), "which is not one block of one sheet's cells") {
			t.Errorf("%s: %v", refers, err)
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", refers, got, want)
		}
	}
}
