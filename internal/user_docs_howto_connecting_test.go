package internal_test

// The how-to pages on connecting and reading (ticket #482, spec #458 sections
// 4 and 8): a SQL Server whose certificate is refused, Oracle over TCPS, and
// an SSAS model read in chunks. What the walks of the folders hold (links,
// examples, length, the index) is not held again here.

import (
	"regexp"
	"strings"
	"testing"
)

// connectingPages are the three pages of the ticket.
var connectingPages = []string{
	"docs/how-to/connect-to-a-sql-server-whose-certificate-is-refused.md",
	"docs/how-to/connect-to-oracle-over-tcps.md",
	"docs/how-to/read-an-ssas-model-in-chunks.md",
}

var (
	connectingLinkTarget  = regexp.MustCompile(`\]\([^)]*\)`)
	connectingSentenceEnd = regexp.MustCompile(`[.?!]["”)*_]*(\s|$)`)
	connectingListItem    = regexp.MustCompile(`^\s*(- |\d+\. )`)
	connectingVariable    = regexp.MustCompile(`^\{env: [A-Z][A-Z0-9_]*\}$`)
	connectingSecretKey   = regexp.MustCompile(`^\s*(host|user|password): *(.*?)\s*(#.*)?$`)
)

// connectingSentences is how many sentences a paragraph or a step has. Code
// and the targets of links are no part of it, and words that end in a colon
// before a block of code count as a sentence.
func connectingSentences(text string) int {
	text = connectingLinkTarget.ReplaceAllString(inlineCode.ReplaceAllString(text, "code"), "]")
	text = strings.TrimSpace(connectingListItem.ReplaceAllString(text, ""))
	n := len(connectingSentenceEnd.FindAllString(text, -1))
	if text != "" && !connectingSentenceEnd.MatchString(text[len(text)-1:]) && !strings.HasSuffix(strings.TrimRight(text, `"”)*_`), ".") {
		n++
	}
	return n
}

// connectingUnits are the paragraphs and the steps of a page: each paragraph,
// and each item of a list. Headings, tables and code are left out.
func connectingUnits(text string) []string {
	var units []string
	blocks, isCode := docParagraphs(text)
	for n, block := range blocks {
		first := strings.TrimSpace(block[0])
		if isCode[n] || strings.HasPrefix(first, "#") || strings.HasPrefix(first, "|") {
			continue
		}
		unit := ""
		for _, line := range block {
			if connectingListItem.MatchString(line) && unit != "" {
				units = append(units, unit)
				unit = ""
			}
			unit += " " + strings.TrimSpace(line)
		}
		units = append(units, strings.TrimSpace(unit))
	}
	return units
}

func TestConnectingSentenceCountReadsAParagraph(t *testing.T) {
	for _, c := range []struct {
		text string
		want int
	}{
		{"One sentence.", 1},
		{"One. Two? Three.", 3},
		{"Set `tls_min: 1.0` or `1.1`. Then run it.", 2},
		{"Build 16.0.1000.6 is refused. See [the page](a.md#b.c).", 2},
		{"Run this:", 1},
		{"3. List the values. Then run it.", 2},
		{"- An item. Of two.", 2},
		{"**Bold ends it.** And one more.", 2},
		{"It says \"refused.\" Then it stops.", 2},
	} {
		if got := connectingSentences(c.text); got != c.want {
			t.Errorf("%q: %d sentences, want %d", c.text, got, c.want)
		}
	}
	units := connectingUnits("# Title\n\nA paragraph. Of two.\n\n- One item.\n- Another. Of two.\n\n1. A step:\n\n   ```\n   code. code. code. code.\n   ```\n\n| a | b |\n|---|---|\n")
	if len(units) != 4 || units[2] != "- Another. Of two." {
		t.Errorf("the units of a page: %q", units)
	}
}

// Each page opens with one sentence that says who it is for and what it gets
// them: the first paragraph under the title is one sentence, to "you" or
// "For" a reader.
func TestConnectingPagesOpenWithOneSentence(t *testing.T) {
	for _, page := range connectingPages {
		blocks, _ := docParagraphs(readDoc(t, page))
		if len(blocks) < 2 || !strings.HasPrefix(blocks[0][0], "# ") {
			t.Errorf("%s: no title and opening", page)
			continue
		}
		opening := strings.Join(blocks[1], " ")
		if n := connectingSentences(opening); n != 1 {
			t.Errorf("%s: the opening has %d sentences, and not one: %q", page, n, opening)
		}
		if !strings.HasPrefix(opening, "For ") {
			t.Errorf("%s: the opening does not say who the page is for: %q", page, opening)
		}
	}
}

// No paragraph and no step of a page is over three sentences.
func TestConnectingPagesHaveNoParagraphOverThreeSentences(t *testing.T) {
	for _, page := range connectingPages {
		units := connectingUnits(readDoc(t, page))
		if len(units) < 8 {
			t.Errorf("%s: %d paragraphs and steps: the page was not read", page, len(units))
		}
		for _, unit := range units {
			if n := connectingSentences(unit); n > 3 {
				t.Errorf("%s: %d sentences in %q", page, n, unit)
			}
		}
	}
}

// Each page says what the reader needs before its first step or example, and
// shows whole files: a project's files, each with its path.
func TestConnectingPagesSayWhatTheReaderNeedsAndShowWholeFiles(t *testing.T) {
	for _, page := range connectingPages {
		text := readDoc(t, page)
		needs := strings.Index(text, "You'll need")
		firstCode := strings.Index(text, "```")
		if needs < 0 || firstCode < 0 || needs > firstCode {
			t.Errorf("%s: does not say \"You'll need\" before its first example", page)
		}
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

// Every host, login and secret in an example is a reference to a variable.
func TestConnectingPagesNameEveryHostLoginAndSecretByAVariable(t *testing.T) {
	for _, page := range connectingPages {
		held := 0
		for _, block := range docBlocks(readDoc(t, page)) {
			if block.lang != "yaml" {
				continue
			}
			for _, line := range block.lines {
				m := connectingSecretKey.FindStringSubmatch(line)
				if m == nil {
					continue
				}
				held++
				if !connectingVariable.MatchString(m[2]) {
					t.Errorf("%s: %q is not a reference to a variable", page, strings.TrimSpace(line))
				}
			}
		}
		if held < 3 {
			t.Errorf("%s: %d hosts, logins and secrets in its examples: the page shows no connection", page, held)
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
