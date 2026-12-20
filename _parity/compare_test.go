package main

import (
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

var (
	typed = []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}, {Name: "t[amount]", Type: "xsd:decimal"}}
	row1  = cell("t[id]", "1") + cell("t[amount]", "1.5")
	row2  = cell("t[id]", "2") + cell("t[amount]", "2.5")
)

// Each case gives the fork one reply and scoot another, and names a line of
// the output.
func TestADisagreementFails(t *testing.T) {
	undeclared := []xmlatest.Field{{Name: "[Measures].[n]"}}
	measure := xmlatest.ElementName("[Measures].[n]")
	for name, c := range map[string]struct{ fork, scoot, want string }{
		"a row only the fork has": {
			xmlatest.Rowset(typed, row1, row2), xmlatest.Rowset(typed, row1),
			"rows: 2 from the fork and 1 from scoot; 1 of the fork's not in scoot's, 0 of scoot's not in the fork's"},
		"a row one has more often, the counts the same": {
			xmlatest.Rowset(typed, row1, row1, row2), xmlatest.Rowset(typed, row1, row2, row2),
			"rows: 3 from the fork and 3 from scoot; 1 of the fork's not in scoot's, 1 of scoot's not in the fork's"},
		"a null for a value": {
			xmlatest.Rowset(typed, row1), xmlatest.Rowset(typed, cell("t[id]", "1")),
			"1 of the fork's not in scoot's, 1 of scoot's not in the fork's"},
		"an empty string for a null": {
			xmlatest.Rowset([]xmlatest.Field{{Name: "s", Type: "xsd:string"}}, cell("s", "")),
			xmlatest.Rowset([]xmlatest.Field{{Name: "s", Type: "xsd:string"}}, ""),
			"1 of the fork's not in scoot's, 1 of scoot's not in the fork's"},
		"a measure's value": {
			xmlatest.Rowset(undeclared, `<`+measure+` xsi:type="xsd:double">0.1</`+measure+`>`),
			xmlatest.Rowset(undeclared, `<`+measure+` xsi:type="xsd:double">0.10000000000000002</`+measure+`>`),
			"1 of the fork's not in scoot's, 1 of scoot's not in the fork's"},
		"a declared type": {
			xmlatest.Rowset([]xmlatest.Field{{Name: "t[id]", Type: "xsd:double"}}, cell("t[id]", "1")),
			xmlatest.Rowset([]xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}}, cell("t[id]", "1")),
			"types: t[id] is DOUBLE from the fork and BIGINT from scoot"},
		"a narrower integer, which is no decided difference": {
			xmlatest.Rowset([]xmlatest.Field{{Name: "t[id]", Type: "xsd:int"}}, cell("t[id]", "1")),
			xmlatest.Rowset([]xmlatest.Field{{Name: "t[id]", Type: "xsd:int"}}, cell("t[id]", "1")),
			"types: t[id] is INTEGER from the fork and BIGINT from scoot"},
		"a column's name": {
			xmlatest.Rowset([]xmlatest.Field{{Name: "t[a]", Type: "xsd:long"}}, cell("t[a]", "1")),
			xmlatest.Rowset([]xmlatest.Field{{Name: "t[b]", Type: "xsd:long"}}, cell("t[b]", "1")),
			"columns: "},
		"how many columns": {
			xmlatest.Rowset(typed, row1), xmlatest.Rowset(typed[:1], cell("t[id]", "1")),
			"columns: "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.query("sales/q.dax", "EVALUATE t", c.fork, c.scoot)
			code, out := h.run()
			if code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			wantLine(t, out, "fail sales/q.dax")
			wantLine(t, out, c.want)
		})
	}
}

// The two decided differences: a currency's scale, and an undeclared measure,
// which the fork types from its cells and scoot as a float.
func TestTheDecidedDifferencesPass(t *testing.T) {
	t.Parallel()
	measure := func(name, xsdType, value string) string {
		e := xmlatest.ElementName(name)
		return `<` + e + ` xsi:type="` + xsdType + `">` + value + `</` + e + `>`
	}
	h := newHarness(t)
	document := xmlatest.Rowset(
		[]xmlatest.Field{{Name: "[D].[M].[MEMBER_CAPTION]", Type: "xsd:string"}, {Name: "[Measures].[count]"}, {Name: "[Measures].[currency]"}, {Name: "[Measures].[ratio]"}, {Name: "[Measures].[blank]"}, {Name: "t[amount]", Type: "xsd:decimal"}},
		cell("[D].[M].[MEMBER_CAPTION]", "a")+measure("[Measures].[count]", "xsd:int", "7")+measure("[Measures].[currency]", "xsd:decimal", "29358677.2207")+measure("[Measures].[ratio]", "xsd:double", "1.E-1")+cell("t[amount]", "0.0001"),
		cell("[D].[M].[MEMBER_CAPTION]", "b")+measure("[Measures].[count]", "xsd:int", "8")+measure("[Measures].[currency]", "xsd:decimal", "4699.98")+measure("[Measures].[ratio]", "xsd:double", "3.3333333333333331E-1"),
	)
	h.query("sales/measures.mdx", "SELECT 1", document, document)

	code, out := h.run()
	if code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
	wantLine(t, out, "pass sales/measures.mdx: 2 rows")
}

// One side's failure fails the query, and the rest of the set still runs.
func TestAQueryThatFailsIsAFailAndTheNextRuns(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	undeclared := []xmlatest.Field{{Name: "[Measures].[s]"}}
	e := xmlatest.ElementName("[Measures].[s]")
	text := xmlatest.Rowset(undeclared, `<`+e+` xsi:type="xsd:string">x</`+e+`>`)
	h.query("sales/a.mdx", "SELECT 1", text, text)
	row := xmlatest.Rowset(typed, row1)
	h.query("sales/b.mdx", "SELECT 2", row, row)

	code, out := h.run()
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	wantLine(t, out, "scoot: ")
	wantLine(t, out, "pass sales/b.mdx: 1 rows")

}

func TestATextMeasureIsReadAsTheQuerySays(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	e := xmlatest.ElementName("[Measures].[s]")
	text := xmlatest.Rowset([]xmlatest.Field{{Name: "[Measures].[s]"}}, `<`+e+` xsi:type="xsd:string">x</`+e+`>`)
	h.query("sales/a.mdx", "-- read [Measures].[s] as text\nSELECT 1", text, text)
	if code, _ := h.run(); code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
}
