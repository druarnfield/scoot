package internal_test

// The five how-to pages of loads and repairs (ticket #483; spec #458,
// sections 4, 8 and 10): what a test can hold of the rules of a how-to page.
// That every link lands, that every YAML example passes validate and that no
// page is over 300 lines are held for every page by the tests that walk the
// folders.

import (
	"regexp"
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

var (
	loadsInlineCode  = regexp.MustCompile("`[^`]*`")
	loadsLinkTarget  = regexp.MustCompile(`\]\([^)]*\)`)
	loadsSentenceEnd = regexp.MustCompile(`[.?!]["')*]*(\s|$)`)
	loadsListItem    = regexp.MustCompile(`^\s*(?:[-*]|\d+\.) `)
)

// loadsSentences is how many sentences a paragraph or a step holds. Code in
// the line, the target of a link and the number of a step are no part of a
// sentence, so the full stop of `orders.yaml` ends none.
func loadsSentences(text string) int {
	text = loadsListItem.ReplaceAllString(text, "")
	text = loadsLinkTarget.ReplaceAllString(loadsInlineCode.ReplaceAllString(text, "code"), "]")
	return len(loadsSentenceEnd.FindAllString(strings.TrimSpace(text), -1))
}

// loadsProse are the paragraphs and the steps of a page, each as one line of
// text: a step or a bullet is one of its own, and so is each paragraph under
// it. Headings, tables and blocks of code are left out.
func loadsProse(text string) []string {
	var out []string
	blocks, isCode := docParagraphs(text)
	for n, block := range blocks {
		first := strings.TrimSpace(block[0])
		if isCode[n] || strings.HasPrefix(first, "#") || strings.HasPrefix(first, "|") {
			continue
		}
		var item []string
		flush := func() {
			if len(item) > 0 {
				out = append(out, strings.Join(item, " "))
			}
			item = nil
		}
		for _, line := range block {
			if loadsListItem.MatchString(line) {
				flush()
			}
			item = append(item, strings.TrimSpace(line))
		}
		flush()
	}
	return out
}

func TestTheSentenceRuleCountsSentences(t *testing.T) {
	for text, want := range map[string]int{
		"Open `pipelines/orders.yaml`. Add the key.":                                 2,
		"See [the page](../reference/merge.md#merge-by-key) first.":                  1,
		"1. Run it again. Nothing loads, and that's the point: scoot remembers. Go.": 3,
		"Does it stop? It does not.":                                                 2,
		"It ends with the id (`run 01a2`).":                                          1,
	} {
		if got := loadsSentences(text); got != want {
			t.Errorf("%q has %d sentences, want %d", text, got, want)
		}
	}
	prose := loadsProse("# Title\n\nOne. Two.\n\n1. A step.\n2. Another.\n   Still it.\n\n   ```sh\n   scoot run\n   ```\n\n| a | b |\n|---|---|\n")
	if want := []string{"One. Two.", "1. A step.", "2. Another. Still it."}; strings.Join(prose, "|") != strings.Join(want, "|") {
		t.Errorf("the prose is %q, want %q", prose, want)
	}
}

// A page opens with one sentence that says who it is for and what it gets
// them, and no paragraph and no step of it is over three sentences.
func TestTheLoadsAndRepairsPagesKeepTheRulesOfAHowToPage(t *testing.T) {
	for _, page := range loadsAndRepairsPages {
		text := readDoc(t, page)
		prose := loadsProse(text)
		if len(prose) == 0 {
			t.Errorf("%s has no prose", page)
			continue
		}
		// The sentence that sends the reader to the glossary follows it on
		// every page that marks the glossary's words.
		opening := strings.TrimSuffix(prose[0], " Words in **bold** are defined in the [glossary](../../GLOSSARY.md).")
		if !strings.HasPrefix(opening, "For ") || loadsSentences(opening) != 1 {
			t.Errorf("%s opens with %q, and not with one sentence that says who it is for", page, opening)
		}
		for _, p := range prose {
			if n := loadsSentences(p); n > 3 {
				t.Errorf("%s: %d sentences in one paragraph or step: %q", page, n, p)
			}
		}
		if len(prose) < 2 || !strings.HasPrefix(prose[1], "You'll need ") {
			t.Errorf("%s does not say what the reader needs straight after its opening", page)
		}
	}
}

var (
	loadsConnectionValue = regexp.MustCompile(`^\s*(host|user|password|service_name): *(.*)$`)
	loadsMadeUpNames     = []string{"sales.orders", "changed_at", "erp.", "finance_dw"}
)

// Every host, login and secret is a reference to a variable, and the examples
// read the tables of Adventure Works and not the made-up ones of the guides
// the pages were moved from.
func TestTheLoadsAndRepairsPagesNameNoServerAndNoMadeUpTable(t *testing.T) {
	for _, page := range loadsAndRepairsPages {
		text := readDoc(t, page)
		for _, block := range docBlocks(text) {
			for _, line := range block.lines {
				if m := loadsConnectionValue.FindStringSubmatch(line); m != nil && !strings.HasPrefix(m[2], "{env: ") {
					t.Errorf("%s:%d: %s is %q, and not a reference to a variable", page, block.line, m[1], m[2])
				}
			}
		}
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
