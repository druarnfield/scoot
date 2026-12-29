package internal_test

// The how-to pages on connecting and reading (ticket #482, spec #458 sections
// 4 and 8): a SQL Server whose certificate is refused, Oracle over TCPS, and
// an SSAS model read in chunks. What the walks of the folders hold (the rules
// of a how-to page, links, examples, length, the index) is not held again
// here.

import (
	"strings"
	"testing"
)

// connectingPages are the three pages of the ticket.
var connectingPages = []string{
	"docs/how-to/connect-to-a-sql-server-whose-certificate-is-refused.md",
	"docs/how-to/connect-to-oracle-over-tcps.md",
	"docs/how-to/read-an-ssas-model-in-chunks.md",
}

// Each page shows whole files: a project's files, each with its path.
func TestConnectingPagesShowWholeFiles(t *testing.T) {
	for _, page := range connectingPages {
		text := readDoc(t, page)
		whole := 0
		for _, block := range docBlocks(text) {
			if len(block.lines) > 0 && wholeFileMark.MatchString(block.lines[0]) {
				whole++
			}
		}
		if whole < 2 {
			t.Errorf("%s: shows %d whole files, and a page shows a source or a project file and a pipeline", page, whole)
		}
	}
}

// The examples read Adventure Works: Microsoft's tables on SQL Server, the
// dataset's schema on Oracle, and on SSAS the models of its warehouse, whose
// tables have other names, which the page says.
func TestConnectingPagesReadAdventureWorks(t *testing.T) {
	for page, holds := range map[string][]string{
		connectingPages[0]: {"Adventure Works", "table: Sales.SalesTerritory"},
		connectingPages[1]: {"Adventure Works", "table: ADVENTUREWORKS.SALES_TERRITORY"},
		connectingPages[2]: {"Adventure Works warehouse", "'Internet Sales'", "other names"},
	} {
		text := readDoc(t, page)
		for _, w := range holds {
			if !strings.Contains(text, w) {
				t.Errorf("%s: does not contain %q", page, w)
			}
		}
	}
}

// This ticket's rows of the page of what is tested say where each page was
// run.
func TestConnectingPagesRowsSayWhereEachWasRun(t *testing.T) {
	const tested = "docs/reference/what-is-tested.md"
	rows := docSection(t, tested, "## The how-to pages")
	for _, page := range connectingPages {
		link := "](../how-to/" + strings.TrimPrefix(page, "docs/how-to/") + ")"
		found := false
		for _, line := range strings.Split(rows, "\n") {
			if !strings.Contains(line, link) {
				continue
			}
			found = true
			if strings.Contains(line, "not yet run") {
				t.Errorf("%s: the row of %s does not say where it was run", tested, page)
			}
		}
		if !found {
			t.Errorf("%s: no row links %s", tested, page)
		}
	}
}
