package internal_test

// The rules of a how-to page (spec #458, sections 4 and 8), held for every
// page of docs/how-to by a walk of the folder: a page that is added or
// renamed is held with the rest. The four files of the tickets that wrote the
// pages keep only what is particular to their pages.

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

const (
	howToFolder     = "docs/how-to/"
	tutorialsFolder = "docs/tutorials/"
	// glossaryLine sends a reader to the glossary. It is a paragraph of its
	// own, on a page that marks a word of the glossary in bold.
	glossaryLine = "Words in **bold** are defined in the [glossary](../../GLOSSARY.md)."
)

var (
	// A sentence ends at a full stop, a question mark or an exclamation mark
	// that a space or the end of the text follows, with any closing bracket,
	// quote or emphasis between.
	docSentenceEnd = regexp.MustCompile(`[.?!][)\]"'”’*_]*(\s|$)`)
	docLinkTarget  = regexp.MustCompile(`\]\([^)]*\)`)
	docListItem    = regexp.MustCompile(`^\s*(?:[-*]|\d+\.)\s+`)
	docBold        = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	// A value that is a reference to a variable, and nothing else.
	docVariable = regexp.MustCompile(`^\{env: [A-Z][A-Z0-9_]*\}$`)
	// A line of a YAML example that gives a host, a login or a secret.
	docConnectionValue = regexp.MustCompile(`^\s*(host|user|password|endpoint|access_key_id|secret_access_key|session_token|private_key|private_key_passphrase): *(.*?)\s*(#.*)?$`)
	// A block starts with a comment that gives a file's path, or says what
	// file it is a part of.
	docPathComment = regexp.MustCompile(`^(?:#|--|//) (?:part of \S.*|[A-Za-z0-9_./-]+\.[a-z]+(?:: .*)?)$`)
)

// docSentences is how many sentences a paragraph or a step holds. The number
// or the mark of a step is no part of it, nor is what stands in code or where
// a link leads, so the full stops of `orders.yaml` and of `3.` end nothing.
// Words that close with a colon, or with no stop at all, are a sentence too:
// "Run this:" before a block of code is one.
func docSentences(text string) int {
	text = docListItem.ReplaceAllString(text, "")
	text = strings.TrimSpace(docLinkTarget.ReplaceAllString(inlineCode.ReplaceAllString(text, "code"), "]"))
	if text == "" {
		return 0
	}
	ends := docSentenceEnd.FindAllStringIndex(text, -1)
	if len(ends) == 0 || ends[len(ends)-1][1] != len(text) {
		return len(ends) + 1
	}
	return len(ends)
}

// docUnits are the paragraphs and the steps of a page, each as one line of
// text. A step is an item of a list with the lines that continue it; a
// paragraph under a step, parted from it by an empty line, is a paragraph of
// its own. A heading, a table (indented under a step or not) and a block of
// code are neither.
func docUnits(text string) []string {
	var units []string
	blocks, isCode := docParagraphs(text)
	for n, block := range blocks {
		first := strings.TrimSpace(block[0])
		if isCode[n] || strings.HasPrefix(first, "#") || strings.HasPrefix(first, "|") {
			continue
		}
		var unit []string
		flush := func() {
			if len(unit) > 0 {
				units = append(units, strings.Join(unit, " "))
			}
			unit = nil
		}
		for _, line := range block {
			if docListItem.MatchString(line) {
				flush()
			}
			unit = append(unit, strings.TrimSpace(line))
		}
		flush()
	}
	return units
}

// docLongUnits are the paragraphs and steps of a page over three sentences.
func docLongUnits(text string) []string {
	var problems []string
	for _, unit := range docUnits(text) {
		if n := docSentences(unit); n > 3 {
			problems = append(problems, fmt.Sprintf("%d sentences in one paragraph or step, and three is the most: %q", n, unit))
		}
	}
	return problems
}

// glossaryTerms are the entries of the glossary, in lower case.
func glossaryTerms(t *testing.T) map[string]bool {
	t.Helper()
	terms := map[string]bool{}
	for _, line := range strings.Split(readDoc(t, "GLOSSARY.md"), "\n") {
		if term, ok := strings.CutPrefix(line, "**"); ok && strings.HasSuffix(line, "**:") {
			terms[strings.ToLower(strings.TrimSuffix(term, "**:"))] = true
		}
	}
	if len(terms) < 40 {
		t.Fatalf("GLOSSARY.md: %d entries found, and it has more: the test does not read it", len(terms))
	}
	return terms
}

// howToPageProblems are the ways a page breaks the rules of a how-to page.
func howToPageProblems(text string, glossary map[string]bool) []string {
	var problems []string
	blocks, _ := docParagraphs(text)
	if len(blocks) < 3 || !strings.HasPrefix(blocks[0][0], "# ") {
		return []string{"the page has no title, opening and text"}
	}
	opening := strings.Join(blocks[1], " ")
	if !strings.HasPrefix(opening, "For ") || docSentences(opening) != 1 {
		problems = append(problems, fmt.Sprintf("it opens with %q, and not with one sentence that starts \"For \"", opening))
	}
	needs, example := strings.Index(text, "You'll need"), strings.Index(text, "```")
	if needs < 0 || example >= 0 && needs > example {
		problems = append(problems, `it does not say "You'll need" before its first example`)
	}
	problems = append(problems, docLongUnits(text)...)

	if strings.Contains(text, "Words in **bold**") {
		alone, marked := false, false
		for _, block := range blocks {
			alone = alone || len(block) == 1 && block[0] == glossaryLine
		}
		for _, m := range docBold.FindAllStringSubmatch(strings.ReplaceAll(text, glossaryLine, ""), -1) {
			marked = marked || glossary[strings.ToLower(m[1])]
		}
		if !alone {
			problems = append(problems, fmt.Sprintf("the sentence about the glossary is not a line of its own, as %q", glossaryLine))
		}
		if !marked {
			problems = append(problems, "it says that words in bold are defined in the glossary, and no word it has in bold is an entry there")
		}
	}

	for _, block := range docBlocks(text) {
		if len(block.lines) == 0 {
			continue
		}
		switch block.lang {
		case "yaml", "python", "dax":
			if !docPathComment.MatchString(strings.TrimSpace(block.lines[0])) {
				problems = append(problems, fmt.Sprintf("line %d: a %s example starts with %q, and not with a comment that gives its file's path or says what it is a part of", block.line, block.lang, block.lines[0]))
			}
		}
		if block.lang != "yaml" {
			continue
		}
		for n, line := range block.lines {
			if m := docConnectionValue.FindStringSubmatch(line); m != nil && !docVariable.MatchString(m[2]) {
				problems = append(problems, fmt.Sprintf("line %d: %s is %q, and not a reference to a variable alone", block.line+n+1, m[1], m[2]))
			}
		}
	}
	return problems
}

func TestDocsSentenceRuleCountsSentences(t *testing.T) {
	for text, want := range map[string]int{
		"One sentence.":    1,
		"One. Two? Three.": 3,
		"Open `pipelines/orders.yaml`. Add the key.":                2,
		"See [the page](../reference/merge.md#merge-by-key) first.": 1,
		"Build 16.0.1000.6 is refused. Use 0.3.0 of `a.b`.":         2,
		"3. One. Two. Three.":                                       3,
		"- One. Two. Three.":                                        3,
		"12. One.":                                                  1,
		"**Bold ends it.** And one more.":                           2,
		"One. Two (and so on.) Three. Four.":                        4,
		"It says \"refused.\" Then it stops.":                       2,
		"It ends with the id (`run 01a2`).":                         1,
		"Run this:":                                                 1,
		"One. Two. Three:":                                          3,
		"One. Two. Three. Four:":                                    4,
		"A line with no stop":                                       1,
		"":                                                          0,
	} {
		if got := docSentences(text); got != want {
			t.Errorf("%q has %d sentences, want %d", text, got, want)
		}
	}
}

func TestDocsSentenceRuleFindsALongParagraphAndALongStep(t *testing.T) {
	for _, c := range []struct {
		name, text string
		problems   int
	}{
		{"three sentences", "One. Two? Three.", 0},
		{"four sentences", "One. Two. Three. Four.", 1},
		{"a file's name and a command", "Copy `a.b.c.csv`. Run `scoot run --select a.b`. See [the page](a.md#b.c).", 0},
		{"a list, each step short", "1. One. Two. Three.\n2. One. Two.", 0},
		{"a list with one long step", "1. One. Two.\n2. One. Two. Three.\n   Four.", 1},
		{"a long bullet", "- One. Two.\n- Three. Four.\n  Five. Six.", 1},
		{"a paragraph under a step is its own", "1. One. Two. Three.\n\n   Four. Five.", 0},
		{"two paragraphs", "One. Two.\n\nThree. Four.", 0},
		{"code, a table and a heading", "```\nOne. Two. Three. Four.\n```\n\n| One. Two. Three. Four. |\n\n## One. Two. Three. Four.", 0},
		{"a table indented under a step", "1. One.\n\n   | It says | Look at |\n   |---|---|\n   | One. Two. | Three. Four. Five. |", 0},
		{"code indented under a step", "1. One.\n\n   ```\n   One. Two. Three. Four.\n   ```", 0},
		{"code in a sentence", "Run `a. b. c. d.` now.", 0},
		{"a fourth sentence that ends in a colon", "One. Two. Three. Four:", 1},
	} {
		if got := docLongUnits(c.text); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

func TestHowToRuleFindsAPageThatBreaksIt(t *testing.T) {
	glossary := map[string]bool{"watermark": true, "run key": true}
	const good = "# Load it\n\nFor the person who loads: how to load.\n\nYou'll need a project.\n\n" +
		"1. Write the source.\n\n" +
		"   ```yaml\n   # sources/erp.yaml\n   type: sqlserver\n   host: {env: ERP_HOST}\n   database: Sales\n   user: {env: ERP_USER}\n   password: {env: ERP_PASSWORD}\n   ```\n\n" +
		"2. Run it.\n\n   ```sh\n   scoot run\n   ```\n"
	change := func(old, new string) string {
		if !strings.Contains(good, old) {
			t.Fatalf("the made-up page has no %q", old)
		}
		return strings.Replace(good, old, new, 1)
	}
	line := "\n\n" + glossaryLine
	for _, c := range []struct {
		name, page string
		problems   int
	}{
		{"a page that keeps the rules", good, 0},
		{"an opening of two sentences", change("how to load.", "how to load. It is short."), 1},
		{"an opening that says not who it is for", change("For the person who loads: how", "This page says how"), 1},
		{"the glossary sentence in the opening", change("how to load.", "how to load. "+glossaryLine), 3},
		{"the glossary line where no word of the glossary is bold", change("how to load.", "how to load."+line) + "\n**Stopping.** It stops.\n", 1},
		{"the glossary line where a word of the glossary is bold", change("how to load.", "how to load."+line) + "\nThe **watermark** rises, under a **Run key**.\n", 0},
		{"a bold word of the glossary with no line", good + "\nThe **watermark** rises.\n", 0},
		{"nothing said of what the reader needs", change("You'll need a project.", "It needs a project."), 1},
		{"what the reader needs after the first example", change("You'll need a project.\n\n", "") + "\nYou'll need a project.\n", 1},
		{"a host written out", change("{env: ERP_HOST}", "erp.example.internal"), 1},
		{"a login with words after the variable", change("{env: ERP_USER}", "{env: ERP_USER}_reader"), 1},
		{"a password written out, in an environment", good + "\n```yaml\n# part of an environment\n    password: hunter2\n```\n", 1},
		{"a secret key written out", good + "\n```yaml\n# sources/store.yaml\ntype: s3\nsecret_access_key: abc\naccess_key_id: {env: STORE_KEY_ID}  # the key's id\n```\n", 1},
		{"a file with no path", change("   # sources/erp.yaml\n", ""), 1},
		{"a DAG with no path", good + "\n```python\nfrom airflow.sdk import DAG\n```\n", 1},
		{"a DAG, a fragment and a statement with their paths", good + "\n```python\n# dags/load.py\nimport os\n```\n\n```yaml\n# part of a pipeline file: pipelines/orders.yaml\noverlap: 1 day\n```\n\n```dax\n// queries/sales.dax\nEVALUATE Sales\n```\n", 0},
		{"a step of four sentences", change("1. Write the source.", "1. Write the source. One. Two. Three."), 1},
		{"a host in what a command printed is no YAML", good + "\n```\nhost: warehouse.example.internal\n```\n", 0},
		{"no text", "# Load it\n", 1},
	} {
		if got := howToPageProblems(c.page, glossary); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

// pagesUnder are the pages of the user documentation in one folder.
func pagesUnder(t *testing.T, folder string) []string {
	t.Helper()
	var pages []string
	for _, page := range modePages(t) {
		if strings.HasPrefix(page, folder) {
			pages = append(pages, page)
		}
	}
	return pages
}

// Every page of docs/how-to opens with one sentence that starts "For ", says
// what the reader needs before its first example, has no paragraph and no
// step over three sentences, gives every host, login and secret of a YAML
// example as a reference to a variable, and starts every file it shows with
// the file's path.
func TestHowToPagesKeepTheRulesOfAHowToPage(t *testing.T) {
	pages := pagesUnder(t, howToFolder)
	if len(pages) < 16 {
		t.Fatalf("the walk of %s found %d pages, and it holds sixteen or more", howToFolder, len(pages))
	}
	glossary := glossaryTerms(t)
	for _, page := range pages {
		for _, problem := range howToPageProblems(readDoc(t, page), glossary) {
			t.Errorf("%s: %s", page, problem)
		}
	}
}

// The rule of three sentences holds the tutorials too, by the same count.
func TestTutorialsHaveNoParagraphOrStepOverThreeSentences(t *testing.T) {
	pages := pagesUnder(t, tutorialsFolder)
	if len(pages) == 0 {
		t.Fatalf("the walk of %s found no page", tutorialsFolder)
	}
	for _, page := range pages {
		for _, problem := range docLongUnits(readDoc(t, page)) {
			t.Errorf("%s: %s", page, problem)
		}
	}
}

var (
	docIPv4 = regexp.MustCompile(`\b(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\b`)
	// The names Azure gives a machine, a database or a store.
	docAzureHost = regexp.MustCompile(`(?i)[a-z0-9-]+\.(?:[a-z0-9-]+\.)*(?:azure\.com|azure\.net|windows\.net|cloudapp\.net|azurewebsites\.net|azure-api\.net)\b`)
	// The ranges kept for documents (RFC 5737), and the machine itself.
	docAddressesAllowed = []string{"192.0.2.", "198.51.100.", "203.0.113.", "127."}
)

// docServerProblems are the addresses and the Azure host names in the blocks
// of a page: what a block pasted from a run against a real server would
// carry. An address of the ranges kept for documents and the machine's own
// are allowed, and `localhost` is no address.
func docServerProblems(text string) []string {
	var problems []string
	for _, block := range docBlocks(text) {
		for n, line := range block.lines {
		addresses:
			for _, m := range docIPv4.FindAllStringSubmatch(line, -1) {
				for _, part := range m[1:] {
					if len(part) > 1 && part[0] == '0' || len(part) == 3 && part > "255" {
						continue addresses
					}
				}
				for _, allowed := range docAddressesAllowed {
					if strings.HasPrefix(m[0], allowed) {
						continue addresses
					}
				}
				problems = append(problems, fmt.Sprintf("line %d: the address %s", block.line+n+1, m[0]))
			}
			for _, host := range docAzureHost.FindAllString(line, -1) {
				problems = append(problems, fmt.Sprintf("line %d: the Azure host name %s", block.line+n+1, host))
			}
		}
	}
	return problems
}

func TestDocsServerRuleFindsAnAddressAndAnAzureHost(t *testing.T) {
	block := func(lines ...string) string { return "Text 10.1.2.3.\n\n```\n" + strings.Join(lines, "\n") + "\n```\n" }
	for _, c := range []struct {
		name, page string
		problems   int
	}{
		{"an address in what a run printed", block("connected to 10.20.30.40:1433 as scoot_loader"), 1},
		{"a public address", block("ssh: connect to host 20.211.5.17 port 22: Connection timed out"), 1},
		{"an address in prose alone", "The server is at 10.1.2.3.\n", 0},
		{"the ranges kept for documents", block("192.0.2.10", "198.51.100.7:1521", "203.0.113.255"), 0},
		{"the machine itself", block("localhost:11434", "127.0.0.1:1433"), 0},
		{"a build number and a version", block("SQL Server 16.0.1000.6", "scoot 0.3.0", "ODBC 18.3.2.1000"), 0},
		{"a made-up host", block("warehouse.example.internal:1433"), 0},
		{"a server of Azure SQL", block("host: scoot-dev.database.windows.net"), 1},
		{"a virtual machine of Azure", block("the server at scoot-dev-mssql.australiaeast.cloudapp.azure.com refused"), 1},
		{"a store of Azure", block("https://scootdev.blob.core.windows.net/files"), 1},
		{"two on one line", block("10.0.0.4 is vm1.westeurope.cloudapp.azure.com"), 2},
	} {
		if got := docServerProblems(c.page); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

// No block of any page of the four folders holds an address or an Azure host
// name: the tests of the YAML examples read keys, and an address arrives in
// what a run printed.
func TestDocsBlocksHoldNoAddressAndNoAzureHost(t *testing.T) {
	for _, page := range modePages(t) {
		for _, problem := range docServerProblems(readDoc(t, page)) {
			t.Errorf("%s: %s", page, problem)
		}
	}
}

const whatIsTested = "docs/reference/what-is-tested.md"

// howToRows are the rows of the table "The how-to pages", by the page each
// links.
func howToRows(t *testing.T) map[string]string {
	t.Helper()
	rows := map[string]string{}
	link := regexp.MustCompile(`^\| \[[^\]]+\]\(\.\./how-to/([^)]+)\) \|`)
	for _, line := range strings.Split(docSection(t, whatIsTested, "## The how-to pages"), "\n") {
		if m := link.FindStringSubmatch(line); m != nil {
			rows[howToFolder+m[1]] = line
		}
	}
	return rows
}

// A page whose row of what is tested says that something of it was not run
// sends its reader to the page of what is tested: a limit is stated where the
// reader meets it (docs/agents/brand.md, rule 3).
func TestHowToPagesThatWereRunInPartSayWhereThatIsWritten(t *testing.T) {
	rows := howToRows(t)
	inPart := 0
	for _, page := range pagesUnder(t, howToFolder) {
		row, has := rows[page]
		if !has {
			t.Errorf("%s has no row for %s under \"The how-to pages\"", whatIsTested, page)
			continue
		}
		if !strings.Contains(row, "Not run") {
			continue
		}
		inPart++
		if !strings.Contains(readDoc(t, page), "](../reference/what-is-tested.md#") {
			t.Errorf("%s: its row says what was not run, and the page does not link the page of what is tested", page)
		}
	}
	if inPart < 5 {
		t.Errorf("%d rows say what was not run: the test does not read the table", inPart)
	}
}

// Under its heading, before the table, the section says what the places are
// that its rows name, and that the output a page shows has the page's names
// where the run had those of the place it was run in.
func TestTheHowToRowsSayWhatTheirPlacesAre(t *testing.T) {
	section := docSection(t, whatIsTested, "## The how-to pages")
	before, _, found := strings.Cut(section, "\n| Page | Run |")
	if !found {
		t.Fatalf("%s: \"The how-to pages\" has no table of pages", whatIsTested)
	}
	for _, want := range []string{"`target`", "`mssql`", "`oracle`", "SQL Server 2022", "Oracle Free 26ai", "The dev machine's containers", "The SSAS VM", "the page's own names"} {
		if !strings.Contains(before, want) {
			t.Errorf("%s: the lines under \"The how-to pages\" do not have %q", whatIsTested, want)
		}
	}
	for _, problem := range docLongUnits(before) {
		t.Errorf("%s: %s", whatIsTested, problem)
	}
}

// No page of docs/how-to and no row of the table names a database of the
// tickets that wrote the pages: shown output has the page's own names.
func TestHowToPagesShowNoNameOfTheWriters(t *testing.T) {
	writers := regexp.MustCompile(`howto\d+_\w+`)
	for _, page := range append(pagesUnder(t, howToFolder), "infra/airflow/README.md", "infra/airflow/adventure-works/scoot_project.yaml") {
		for _, name := range writers.FindAllString(readDoc(t, page), -1) {
			t.Errorf("%s names %s, a database of the ticket that wrote the page", page, name)
		}
	}
}
