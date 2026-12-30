package internal_test

// The fix pass of stage 1 of the user documentation (spec #458): what the
// audits of the stage found that a test can hold.

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// noPageSays fails when a page of the four folders, the index or the README
// still holds a sentence that is no longer true. A sentence that left one
// guide could come back on any of the pages made from it, so each is held
// over every page there is, and a new page is held the day it is added.
func noPageSays(t *testing.T, stale ...string) {
	t.Helper()
	pages := append(modePages(t), docsIndex, "README.md")
	if len(pages) < 50 {
		t.Errorf("the walk found %d pages: it has not found the folders", len(pages))
	}
	for _, page := range pages {
		says(t, page, readDoc(t, page), stale...)
	}
}

// The lines of the index stand in the order of their files' names, within
// each of its sections.
func TestTheIndexIsInFileNameOrder(t *testing.T) {
	last, lines := "", 0
	for _, line := range strings.Split(readDoc(t, docsIndex), "\n") {
		if strings.HasPrefix(line, "## ") {
			last = ""
			continue
		}
		m := docLink.FindStringSubmatch(line)
		if !strings.HasPrefix(line, "- [") || m == nil || !strings.HasSuffix(m[1], ".md") {
			continue
		}
		lines++
		if m[1] < last {
			t.Errorf("%s: %s stands after %s", docsIndex, m[1], last)
		}
		last = m[1]
	}
	if lines < 50 {
		t.Errorf("%s: %d lines link a page: the index was not read", docsIndex, lines)
	}
}

// A sentence that sent its reader to "what was tested" now links the page
// that says it, a link's text is its target's title, and a word that pointed
// at text which went to another page names that page.
func TestTheLinksAndWordsThatOutlivedTheirPageAreCorrected(t *testing.T) {
	const reference = "docs/reference/"
	for _, c := range []struct {
		page  string
		holds []string
		says  []string
	}{
		{"oracle-source.md",
			[]string{"[Connect to Oracle over TCPS](../how-to/connect-to-oracle-over-tcps.md) says how to supply a CA",
				"Tested in part: [what is tested](what-is-tested.md#operating-an-oracle-source)."},
			[]string{"[Connecting to Oracle with TLS]", "says how to supply a CA and what was tested."}},
		{"operating-an-oracle-source.md",
			[]string{"[Connect to Oracle over TCPS](../how-to/connect-to-oracle-over-tcps.md)"},
			[]string{"[Connecting to Oracle with TLS]"}},
		{"sqlserver-encryption.md",
			[]string{"[Connect to a SQL Server whose certificate is refused](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md) says what each refusal at connect means",
				"[What is tested](what-is-tested.md#a-connection-to-sql-server-over-tls) says what was tested."},
			[]string{"[Connecting with TLS]"}},
		{"strategies.md",
			[]string{"[What to know](reread.md); [when to use it](../how-to/find-and-load-the-rows-a-merge-missed.md#read-every-row-again)."},
			[]string{"[When to use it, and what to know](reread.md)"}},
		{"merge.md",
			[]string{"the same limit as [a watermark's](watermark.md#read-on-from-a-watermark)."},
			[]string{"the same limit as above"}},
		{"environment-connections.md",
			[]string{"through the Go driver a [SQL Server source](operating-a-sqlserver-source.md) is read through, for everything"},
			[]string{"through the same Go driver"}},
	} {
		text := readDoc(t, reference+c.page)
		for _, w := range c.holds {
			// holds ignores case, and a link's text is held to its target's title.
			if !strings.Contains(text, w) {
				t.Errorf("%s: does not contain %q", c.page, w)
			}
		}
		says(t, c.page, text, c.says...)
	}
}

// The sentence that opened the guide for an author stands on the page of
// what validate, plan and run read, the same bytes.
func TestTheAdviceToValidateAsYouGoIsOnAPage(t *testing.T) {
	const page = "docs/reference/validate-plan-and-run.md"
	const sentence = "Run `scoot validate` as you go: it needs no connection, reports every problem in a file at once with its line, and lists the variables the project refers to."
	if !strings.Contains(readDoc(t, page), sentence) {
		t.Errorf("%s: does not contain %q", page, sentence)
	}
}

// The two statements of what was tried of an SSAS statement name no gap, so
// they stand in their sentences on the page of the statement, with no warning
// and no section on the page of what is tested (the owner's ruling 15).
func TestTheTwoSSASStatementsThatNameNoGapStandOnTheirPage(t *testing.T) {
	const statements, tested = "docs/reference/ssas-statements.md", "docs/reference/what-is-tested.md"
	chunks := docSection(t, statements, "## Chunks")
	for _, w := range []string{"Both date forms were tried against SSAS 2022, in both server modes, and each selected its one date. Write `<<chunk:raw>>` only inside a member key"} {
		if !strings.Contains(chunks, w) {
			t.Errorf("%s, Chunks: does not contain %q", statements, w)
		}
	}
	noRow := docSection(t, statements, "## An MDX statement with no row")
	if w := "by where the statement has `NON EMPTY`. Tried in both server modes.\n"; !strings.Contains(noRow, w) {
		t.Errorf("%s, An MDX statement with no row: does not contain %q", statements, w)
	}
	says(t, statements, readDoc(t, statements), "Tested in part")
	says(t, tested, readDoc(t, tested), "## A date at `<<chunk>>`", "## An MDX statement with no row", "Both date forms were tried", "Tried in both server modes")
	noPageSays(t, "what-is-tested.md#a-date-at-chunk", "what-is-tested.md#an-mdx-statement-with-no-row")
}

// describesKeys is the head of a table of keys, flags or codes: its first
// cell is "Key", "Flag" or "Code", or starts with one of them and a space, as
// "Key of an entry".
var describesKeys = regexp.MustCompile(`^\| *(Key|Flag|Code)( [^|]*)?\|`)

// docParagraphs are the blocks of a page that blank lines part: a heading, a
// paragraph, a list, a table, a block of code. The second value says which
// are code.
func docParagraphs(text string) (blocks [][]string, isCode []bool) {
	var block []string
	code := false
	flush := func() {
		if len(block) > 0 {
			blocks = append(blocks, block)
			isCode = append(isCode, strings.HasPrefix(strings.TrimSpace(block[0]), "```"))
		}
		block = nil
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			code = !code
		}
		if strings.TrimSpace(line) == "" && !code {
			flush()
			continue
		}
		block = append(block, line)
	}
	flush()
	return blocks, isCode
}

// docDescribesKeys says whether a page has a table of keys, flags or codes.
func docDescribesKeys(text string) bool {
	blocks, isCode := docParagraphs(text)
	for n, block := range blocks {
		if !isCode[n] && describesKeys.MatchString(block[0]) {
			return true
		}
	}
	return false
}

// docTableFirstProblem says so when a reference page that describes keys,
// flags or codes does not have its table before any prose (spec #458, section
// 8, as the owner amended it). A page describes them when it has a table of
// them at all: a table whose head's first cell is "Key", "Flag" or "Code". On
// such a page the first thing after the title and the one paragraph of the
// opening is a table. A page with no such table describes none, and opens as
// its text needs.
func docTableFirstProblem(page, text string) string {
	if !strings.HasPrefix(page, "docs/reference/") || !docDescribesKeys(text) {
		return ""
	}
	blocks, _ := docParagraphs(text)
	if len(blocks) > 2 && strings.HasPrefix(blocks[2][0], "|") {
		return ""
	}
	first := ""
	if len(blocks) > 2 {
		first = blocks[2][0]
	}
	return page + " describes keys, flags or codes, and its table does not come before any prose: after the opening comes " + strconv.Quote(first)
}

func TestDocsTableFirstRuleFindsAPageOfKeysThatOpensWithProse(t *testing.T) {
	const opening = "# A page\n\nFor a reader: what it has.\n\n"
	keys := "| Key | Rule |\n|---|---|\n| `port` | Optional. |\n"
	for _, c := range []struct {
		name, page, text string
		problem          bool
	}{
		{"the table of keys first", "docs/reference/a.md", opening + keys + "\nProse.\n", false},
		{"prose before the table of keys", "docs/reference/a.md", opening + "Prose.\n\n" + keys, true},
		{"a heading before the table of keys", "docs/reference/a.md", opening + "## The keys\n\n" + keys, true},
		{"an example before the table of keys", "docs/reference/a.md", opening + fenced("yaml", "port: 1") + "\n" + keys, true},
		{"a table of flags after prose", "docs/reference/a.md", opening + "Prose.\n\n| Flag | Default | Meaning |\n|---|---|---|\n", true},
		{"a table of codes after prose", "docs/reference/a.md", opening + "Prose.\n\n| Code | When |\n|---|---|\n", true},
		{"a table of the keys of a block after prose", "docs/reference/a.md", opening + "Prose.\n\n| Key of `excel` | Meaning |\n|---|---|\n", true},
		{"another table first, and the keys below", "docs/reference/a.md", opening + "| Flag | Described |\n|---|---|\n\nProse.\n\n" + keys, false},
		{"no table at all", "docs/reference/a.md", opening + "Prose.\n\n- A rule.\n", false},
		{"a table of something else after prose", "docs/reference/a.md", opening + "Prose.\n\n| The file states | The target column is |\n|---|---|\n", false},
		{"a table of keyboards", "docs/reference/a.md", opening + "Prose.\n\n| Keyboard | Layout |\n|---|---|\n", false},
		{"a table of keys in a block of code", "docs/reference/a.md", opening + "Prose.\n\n" + fenced("", "| Key | Rule |"), false},
		{"a how-to page", "docs/how-to/a.md", opening + "Prose.\n\n" + keys, false},
	} {
		if got := docTableFirstProblem(c.page, c.text); (got != "") != c.problem {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

// A reference page that describes keys, flags or codes has its table before
// any prose.
func TestDocsReferencePagesOfKeysHaveTheirTableFirst(t *testing.T) {
	held := 0
	for _, page := range modePages(t) {
		text := readDoc(t, page)
		if strings.HasPrefix(page, "docs/reference/") && docDescribesKeys(text) {
			held++
		}
		if problem := docTableFirstProblem(page, text); problem != "" {
			t.Error(problem)
		}
	}
	if held < 25 {
		t.Errorf("%d reference pages have a table of keys, flags or codes: the rule no longer knows one", held)
	}
}

var quotedBack = regexp.MustCompile(`^- "(.+)", on \[([^\]]+)\]\(([^)#]+)(#[^)]*)?\)\.$`)

// The page of what is tested lists the statements of what was not tested that
// stand inside a sentence of another page (the owner's ruling 25): each is
// quoted as it stands there and links back, so the list cannot outlive a
// sentence that changes.
func TestWhatIsTestedListsTheStatementsThatStandInASentenceElsewhere(t *testing.T) {
	const page = "docs/reference/what-is-tested.md"
	listed := map[string]bool{}
	for _, line := range strings.Split(docSection(t, page, "## Stated inside a sentence of another page"), "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		m := quotedBack.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("%s: the line %q is not a statement in quotes and a link to its page", page, line)
			continue
		}
		target := filepath.ToSlash(filepath.Join(filepath.Dir(page), m[3]))
		listed[target+": "+m[1]] = true
		text := readDoc(t, target)
		if !strings.Contains(text, m[1]) {
			t.Errorf("%s quotes %q, and %s does not say it", page, m[1], target)
		}
		if title := docHeading.FindStringSubmatch(text); title == nil || title[1] != m[2] {
			t.Errorf("%s: the link to %s reads %q, and not the page's title", page, target, m[2])
		}
	}
	for _, want := range []string{
		"docs/reference/variables.md: whether a job object's limit counts was not tested",
		"docs/reference/environment-connections.md: A run that holds its lock for hours, over a real network, has not been tested.",
		"docs/reference/environment-connections.md: Seen with CU32 on Linux; not tried on Windows or on another version.",
		"docs/reference/operating-a-sqlserver-source.md: a locked or expired login (18486, 18487, 18488, not tested)",
		"docs/reference/ssas-source.md: With a read-only account the server itself refused every lasting change tried",
		"docs/reference/ssas-statements.md: One refusal was met there, on the Adventure Works sample",
		"docs/reference/drafting-a-workbook.md: On the generated workbooks scoot is tested with, about half the drafts of a sheet table read it wrongly.",
		"docs/explanation/choosing-a-strategy.md: **What was not measured:** scoot on the target's own server or beside it, which spares `full` one of its two crossings, a table larger than these, a target whose index starts with another column, and a watermark column on Oracle that can be NULL.",
	} {
		if !listed[want] {
			t.Errorf("%s does not list %q", page, want)
		}
	}
	if len(listed) != 8 {
		t.Errorf("%s lists %d statements, and the owner's ruling names 8", page, len(listed))
	}
}

// Four sentences of the moved text said less than scoot does, and say it now
// (the owner's ruling 27): an s3 source logs files_fetched too, list and
// forget refuse an older state schema as accept does, a lock of any session
// gives lock_timeout, and --reread-from over data files or with no watermark
// declared is refused as a whole.
func TestFourSentencesOfTheMovedTextSayWhatScootDoes(t *testing.T) {
	for _, c := range []struct {
		page  string
		holds string
		says  string
	}{
		{"docs/reference/operating-file-sources.md",
			"The fetch of a run's file set from an `sftp`, `ftp` or `s3` source logs `files_fetched` once it is whole",
			"from an `sftp` or `ftp` source logs `files_fetched`"},
		{"docs/reference/loaded-files-by-hand.md",
			"In an environment with no state schema `accept` stops with `state_schema_older`, and with an older one so do `list` and `forget`: the next run creates or migrates it.",
			"or an older one, `accept` stops with `state_schema_older`"},
		{"docs/reference/environment-connections.md",
			"A lock of any other session that a run waits for longer than that, a long read of the target among them, fails the pipeline run with `lock_timeout` too.",
			""},
		{"docs/reference/reread.md",
			"- **`--reread-from` is refused for a pipeline that reads data files** (`reread_refused`), as a whole, with exit code 2 and nothing run: a watermark there is only the age of a row, and no read starts from it. A merge that declares no watermark is refused the same way.",
			"reads data files** (`reread_refused`): a watermark"},
	} {
		text := readDoc(t, c.page)
		if !strings.Contains(text, c.holds) {
			t.Errorf("%s: does not contain %q", c.page, c.holds)
		}
		if c.says != "" {
			says(t, c.page, text, c.says)
		}
	}
}
