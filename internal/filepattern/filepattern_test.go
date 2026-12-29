package filepattern_test

// The pattern matcher as a table of cases (ADR 0023; file sources spec #394,
// section 5): a pattern, a name under the root, and what comes of the two.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/filepattern"
)

func parsed(t *testing.T, text string) *filepattern.Pattern {
	t.Helper()
	p, err := filepattern.Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return p
}

// told is a match in one line: no, hidden, fits and the values of its name
// parts, or the two readings of a name that fits in more than one way.
func told(m filepattern.Match) string {
	switch m.Fit {
	case filepattern.No:
		return "no"
	case filepattern.Hidden:
		return "hidden"
	case filepattern.Fits:
		if len(m.Values) == 0 {
			return "fits"
		}
		return "fits " + strings.Join(m.Values, " | ")
	case filepattern.Ambiguous:
		return strings.Join(m.Values, " | ") + " or " + strings.Join(m.Other, " | ")
	}
	return fmt.Sprintf("Fit %d", m.Fit)
}

func TestMatch(t *testing.T) {
	for _, c := range []struct{ pattern, name, want string }{
		// A plain path is a pattern that picks one file, by its whole name.
		{"2026/orders.csv", "2026/orders.csv", "fits"},
		{"2026/orders.csv", "2026/orders.csv.part", "no"},
		{"2026/orders.csv", "old/2026/orders.csv", "no"},
		{"orders.csv", "ordersXcsv", "no"},
		// Case counts.
		{"2026/orders.csv", "2026/Orders.csv", "no"},
		{"2026/*.csv", "2026/orders.CSV", "no"},

		// * is any run of characters within one folder, none included.
		{"orders-*.csv", "orders-11.csv", "fits"},
		{"orders-*.csv", "orders-.csv", "fits"},
		{"orders-*.csv", "orders-a/b.csv", "no"},
		{"*", "orders.csv", "fits"},
		{"*", "2026/orders.csv", "no"},
		{"*/orders.csv", "2026/orders.csv", "fits"},
		{"*/orders.csv", "orders.csv", "no"},
		{"*/orders.csv", "2026/11/orders.csv", "no"},
		{"*a*b*.csv", "xxaxxbxx.csv", "fits"},
		{"*a*b*.csv", "xxbxxaxx.csv", "no"},

		// ? is one character, and never a /.
		{"orders-?.csv", "orders-1.csv", "fits"},
		{"orders-?.csv", "orders-.csv", "no"},
		{"orders-?.csv", "orders-11.csv", "no"},
		{"orders?csv", "orders/csv", "no"},
		{"caf?.csv", "café.csv", "fits"},
		{"caf??.csv", "café.csv", "no"},

		// ** is any number of folders, none included.
		{"**/orders.csv", "orders.csv", "fits"},
		{"**/orders.csv", "2026/orders.csv", "fits"},
		{"**/orders.csv", "2026/11/02/orders.csv", "fits"},
		{"**/orders.csv", "2026/11/my-orders.csv", "no"},
		{"drop/**/*.csv", "drop/a.csv", "fits"},
		{"drop/**/*.csv", "drop/2026/11/a.csv", "fits"},
		{"drop/**/*.csv", "dropped/a.csv", "no"},
		{"drop/**/nov/*.csv", "drop/2026/nov/a.csv", "fits"},
		{"drop/**/nov/*.csv", "drop/2026/a.csv", "no"},

		// ~ before a sign makes it literal, and stands for itself before
		// anything else.
		{"orders~*.csv", "orders*.csv", "fits"},
		{"orders~*.csv", "orders11.csv", "no"},
		{"orders~?.csv", "orders?.csv", "fits"},
		{"orders~?.csv", "orders1.csv", "no"},
		{"orders~~*.csv", "orders~old.csv", "fits"},
		{"orders~~*.csv", "orders*.csv", "no"},
		{"~{month~}.csv", "{month}.csv", "fits"},
		{"orders~1.csv", "orders~1.csv", "fits"},
		{"orders.csv~", "orders.csv~", "fits"},

		// No character classes, no alternatives, no regular expressions.
		{"orders-[12].csv", "orders-1.csv", "no"},
		{"orders-[12].csv", "orders-[12].csv", "fits"},
		{"orders.+", "orders.csv", "no"},

		// A name part matches as * does, and takes at least one character.
		{"sales-{month}.csv", "sales-2026-11.csv", "fits 2026-11"},
		{"sales-{month}.csv", "sales-.csv", "no"},
		{"sales-{month}.csv", "sales-a/b.csv", "no"},
		{"{region}/sales-{month}.csv", "north/sales-2026-11.csv", "fits north | 2026-11"},
		{"{region}/sales.csv", "sales.csv", "no"},
		{"**/{region}/sales.csv", "2026/north/sales.csv", "fits north"},
		{"sales-{month}.csv", "sales- 11 .csv", "fits  11 "},
		{"{shop}.csv", "Café Nº1.csv", "fits Café Nº1"},
		{"{year}-{month}.csv", "2026-11.csv", "fits 2026 | 11"},

		// Two readings: a name part is involved, and scoot picks neither.
		{"sales-{month}-{region}.csv", "sales-2026-10-north.csv", "2026 | 10-north or 2026-10 | north"},
		{"sales-{month}-{region}.csv", "sales-2026-north.csv", "fits 2026 | north"},
		{"*-{month}.csv", "sales-2026-10.csv", "2026-10 or 10"},
		{"{month}*.csv", "11x.csv", "1 or 11"},
		{"**/{region}/**/sales.csv", "a/b/sales.csv", "a or b"},
		{"{a}.{b}", "x.tar.gz", "x | tar.gz or x.tar | gz"},
		// Wildcards alone may fit in many ways: there is no value to guess.
		{"*-*.csv", "sales-2026-10.csv", "fits"},
		{"**/**/*.csv", "a/b/c.csv", "fits"},
		{"*-*/sales-{month}.csv", "a-b-c/sales-11.csv", "fits 11"},
		// Two ways to the same values are one reading.
		{"**/{region}/**/sales.csv", "a/a/sales.csv", "fits a"},

		// A wildcard never matches a name or a folder that starts with . or ~$.
		{"*.csv", ".orders.csv", "hidden"},
		{"*.csv", ".csv", "hidden"},
		{"?orders.csv", ".orders.csv", "hidden"},
		{"{shop}.csv", ".orders.csv", "hidden"},
		{"*.xlsx", "~$book.xlsx", "hidden"},
		{"*.xlsx", "~book.xlsx", "fits"},
		{"*/orders.csv", ".old/orders.csv", "hidden"},
		{"**/orders.csv", "2026/.old/orders.csv", "hidden"},
		{"**/orders.csv", "~$tmp/orders.csv", "hidden"},
		{"~~*.xlsx", "~$book.xlsx", "hidden"},
		// Such a name that would not match anyway is not passed over.
		{"*.csv", ".orders.xlsx", "no"},
		{"**/orders.csv", ".old/returns.csv", "no"},
		// A pattern that writes the characters out picks it.
		{".orders.csv", ".orders.csv", "fits"},
		{".*.csv", ".orders.csv", "fits"},
		{"~$*.xlsx", "~$book.xlsx", "fits"},
		{"~~$*.xlsx", "~$book.xlsx", "fits"},
		{".old/*.csv", ".old/a.csv", "fits"},
		{"**/.old/*.csv", "2026/.old/a.csv", "fits"},
		{"**/.old/*.csv", ".old/a.csv", "fits"},
		{"**/.old/*.csv", ".old/.a.csv", "hidden"},
		// A . inside a name hides nothing.
		{"orders*csv", "orders.csv", "fits"},
	} {
		if got := told(parsed(t, c.pattern).Match(c.name)); got != c.want {
			t.Errorf("%s against %q: %s, want %s", c.pattern, c.name, got, c.want)
		}
	}
}

// A pattern of many wildcards against a long name that nearly fits is the
// case that takes a matcher that tries every way for ever.
func TestAMatchThatFitsInVeryManyWaysEnds(t *testing.T) {
	name := strings.Repeat("a", 900)
	if got := told(parsed(t, strings.Repeat("*a", 30)+"b").Match(name)); got != "no" {
		t.Errorf("thirty wildcards against 900 letters: %s, want no", got)
	}
	if got := told(parsed(t, strings.Repeat("*a", 10)+"{rest}").Match(name)); !strings.Contains(got, " or ") {
		t.Errorf("a name part after ten wildcards: %.60s, want two readings", got)
	}
	folders := strings.Repeat("a/", 300)
	if got := told(parsed(t, strings.Repeat("**/a/", 12)+"b.csv").Match(folders + "c.csv")); got != "no" {
		t.Errorf("twelve times any folders against 300: %s, want no", got)
	}
}

// Scoot lists from the part of the pattern before its first wildcard or name
// part, and looks in folders below it only where the pattern goes there.
func TestFrom(t *testing.T) {
	for _, c := range []struct {
		pattern, prefix string
		deep            bool
	}{
		// With neither, the folder the one file is in.
		{"orders.csv", "", false},
		{"2026/orders.csv", "2026/", false},
		{"2026/orders~*.csv", "2026/", false},

		{"*.csv", "", false},
		{"2026/*.csv", "2026/", false},
		{"2026/sales-{month}.csv", "2026/sales-", false},
		{"2026/sales~~?.csv", "2026/sales~", false},
		{"**/orders.csv", "", true},
		{"drop/**/*.csv", "drop/", true},
		{"20*/orders.csv", "20", true},
		{"{region}/orders.csv", "", true},
		{"drop/{region}/orders-*.csv", "drop/", true},
	} {
		prefix, deep := parsed(t, c.pattern).From()
		if prefix != c.prefix || deep != c.deep {
			t.Errorf("%s is listed from %q, deep %v; want %q, deep %v", c.pattern, prefix, deep, c.prefix, c.deep)
		}
	}
}

func TestPartsAreInPatternOrder(t *testing.T) {
	if got := parsed(t, "{region}/sales-{Month}-*.csv").Parts(); !slices.Equal(got, []string{"region", "Month"}) {
		t.Errorf("Parts = %q, want region and Month", got)
	}
	if got := parsed(t, "sales-*.csv").Parts(); len(got) != 0 {
		t.Errorf("Parts = %q, want none", got)
	}
}

func TestFaults(t *testing.T) {
	for _, c := range []struct{ pattern, want string }{
		{"", "must not be empty"},
		{"  ", "must not be empty"},
		{"/mnt/orders.csv", "starts with /"},
		{"../orders.csv", "holds .."},
		{"2026/../*.csv", "holds .."},
		{"2026/", "ends in /"},
		{"{month}/{month}.csv", "two name parts called month"},
		{"{month}/{Month}.csv", "two name parts called Month"},
		{"{year}{month}.csv", "nothing between the name parts year and month"},
		{"sales-{}.csv", "a name part with no name"},
		{"sales-{ }.csv", "a name part with no name"},
		{"sales-{month.csv", "a { that is not closed"},
		{"sales-{a/b}.csv", "a { that is not closed"},
		{"sales-{a{b}.csv", "a { that is not closed"},
		{"sales-month}.csv", "a } with no { before it"},
		{"sales-{m*}.csv", `"*" in the name part {m*}`},
		{"sales-**.csv", "** stands for whole folders"},
		{"**.csv", "** stands for whole folders"},
		{"***/a.csv", "** stands for whole folders"},
		{"{month}**/a.csv", "** stands for whole folders"},
		{"2026/**", "** stands for whole folders"},
		{"orders~**.csv", "~**"},
	} {
		p, err := filepattern.Parse(c.pattern)
		if err == nil {
			t.Errorf("%q parsed to %+v, want a fault: %s", c.pattern, p, c.want)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v\nwant it to say: %s", c.pattern, err, c.want)
		}
	}
	// Two dots inside a name leave no folder.
	parsed(t, "sales..csv")
}

// BenchmarkMatch is what the check for two readings costs for each name.
func BenchmarkMatch(b *testing.B) {
	for _, c := range []struct{ what, pattern string }{
		{"wildcard", "2026/sales-*.csv"},
		{"two name parts", "2026/sales-{month}_{region}.csv"},
		{"any folders and two name parts", "**/{region}/sales-{month}.csv"},
	} {
		p, err := filepattern.Parse(c.pattern)
		if err != nil {
			b.Fatal(err)
		}
		for _, name := range []string{"2026/sales-2026-11_north.csv", "2026/north/sales-2026-11.csv"} {
			b.Run(c.what+"/"+told(p.Match(name))[:2], func(b *testing.B) {
				for b.Loop() {
					p.Match(name)
				}
			})
		}
	}
}

func TestTheLiteralPatternOfANameFitsItAndNoOther(t *testing.T) {
	for name, want := range map[string]string{
		"2026/sales.xlsx":  "2026/sales.xlsx",
		"sales {a}.xlsx":   "sales ~{a~}.xlsx",
		"a*b?.csv":         "a~*b~?.csv",
		"~**.csv":          "~~~*~*.csv",
		"[1] ~$draft.xlsx": "[1] ~~$draft.xlsx",
	} {
		got := filepattern.Literal(name)
		if got != want {
			t.Errorf("the literal pattern of %q is %q, want %q", name, got, want)
		}
		p, err := filepattern.Parse(got)
		if err != nil {
			t.Errorf("the literal pattern of %q: %v", name, err)
			continue
		}
		if fit := p.Match(name).Fit; fit != filepattern.Fits {
			t.Errorf("%q does not fit its literal pattern %q: %v", name, got, fit)
		}
		if fit := p.Match("x" + name).Fit; fit != filepattern.No {
			t.Errorf("x%s fits the literal pattern %q: %v", name, got, fit)
		}
	}
}
