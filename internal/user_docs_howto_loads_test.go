package internal_test

// The five how-to pages of loads and repairs (ticket #483; spec #458,
// sections 4, 8 and 10): what is particular to these pages. The rules of a
// how-to page, the links, the examples and the length are held for every
// page by the tests that walk the folders.

import (
	"strings"
	"testing"
)

const howToLoadOnlyChangedRows = "docs/how-to/load-only-changed-rows.md"

var loadsAndRepairsPages = []string{
	howToLoadOnlyChangedRows,
	"docs/how-to/find-and-load-the-rows-a-merge-missed.md",
	"docs/how-to/recover-from-a-failed-run.md",
	"docs/how-to/find-out-why-a-pipeline-began-to-fail.md",
	"docs/how-to/repair-a-collation-changed-by-hand.md",
}

var loadsMadeUpNames = []string{"sales.orders", "changed_at", "erp.", "finance_dw"}

// The examples read the tables of Adventure Works and not the made-up ones of
// the guides the pages were moved from.
func TestTheLoadsAndRepairsPagesNameNoMadeUpTable(t *testing.T) {
	for _, page := range loadsAndRepairsPages {
		text := readDoc(t, page)
		says(t, page, text, loadsMadeUpNames...)
		if !strings.Contains(text, "Adventure Works") {
			t.Errorf("%s does not say that its examples are of Adventure Works", page)
		}
	}
}

// Each page has a linked row on the page of what is tested that says where
// it was run, and a line in the index.
func TestTheLoadsAndRepairsPagesSayWhereTheyWereRun(t *testing.T) {
	rows := docSection(t, "docs/reference/what-is-tested.md", "## The how-to pages")
	index := readDoc(t, docsIndex)
	for _, page := range loadsAndRepairsPages {
		name := strings.TrimPrefix(page, "docs/how-to/")
		row := ""
		for _, line := range strings.Split(rows, "\n") {
			if strings.Contains(line, "](../how-to/"+name+")") {
				row = line
			}
		}
		switch {
		case row == "":
			t.Errorf("the page of what is tested has no row that links %s", page)
		case strings.Contains(row, "not yet run"):
			t.Errorf("the row of %s still says that it was not run", page)
		case !strings.Contains(row, "`target`"):
			t.Errorf("the row of %s does not name the dev server it was run against: %s", page, row)
		}
		if !strings.Contains(index, "](how-to/"+name+")") {
			t.Errorf("%s has no line for %s", docsIndex, page)
		}
	}
}
