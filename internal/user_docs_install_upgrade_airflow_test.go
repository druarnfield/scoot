package internal_test

// The how-to pages for installing scoot, upgrading it and calling it from
// Airflow (ticket #484, spec #458 sections 4 and 8): what a test can hold of
// the rules of a how-to page, and that the DAG of infra/airflow, which is
// where the Airflow page is run, is the DAG the page shows.

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	installPage = "docs/how-to/install-scoot.md"
	upgradePage = "docs/how-to/upgrade-scoot.md"
	airflowPage = "docs/how-to/call-scoot-from-airflow.md"
)

var installUpgradeAirflowPages = []string{installPage, upgradePage, airflowPage}

var (
	// A sentence ends at a full stop, a question mark or an exclamation mark
	// that a space or the end of the text follows, with any closing quote,
	// bracket or emphasis between.
	sentenceCloses = regexp.MustCompile(`[.?!][)"'*_\]]*(\s|$)`)
	linkTarget     = regexp.MustCompile(`\]\([^)]*\)`)
	listItem       = regexp.MustCompile(`^\s*(?:[-*]|\d+\.) `)
)

// countSentences is how many sentences a paragraph or a step has. What stands
// in code and where a link leads are no part of a sentence, and a text that
// ends with no full stop, as a line that ends in a colon, is one more.
func countSentences(text string) int {
	text = strings.TrimSpace(linkTarget.ReplaceAllString(inlineCode.ReplaceAllString(text, "``"), "]"))
	if text == "" {
		return 0
	}
	n := len(sentenceCloses.FindAllString(text, -1))
	if !sentenceCloses.MatchString(text[max(0, len(text)-4):]) {
		n++
	}
	return n
}

// longParagraphsAndSteps are the paragraphs and the steps of a page that have
// more than three sentences (spec #458, section 8). A step is an item of a
// list; a paragraph under a step, parted from it by an empty line, is a
// paragraph of its own. Headings, tables and code are neither.
func longParagraphsAndSteps(page, text string) []string {
	var problems []string
	blocks, isCode := docParagraphs(text)
	for n, block := range blocks {
		first := strings.TrimSpace(block[0])
		if isCode[n] || strings.HasPrefix(first, "#") || strings.HasPrefix(first, "|") {
			continue
		}
		var parts []string
		for _, line := range block {
			if listItem.MatchString(line) || len(parts) == 0 {
				parts = append(parts, line)
			} else {
				parts[len(parts)-1] += " " + strings.TrimSpace(line)
			}
		}
		for _, part := range parts {
			if got := countSentences(part); got > 3 {
				problems = append(problems, page+": "+strconv.Itoa(got)+" sentences in one paragraph or step, and three is the most: "+strconv.Quote(firstWords(part)))
			}
		}
	}
	return problems
}

func firstWords(text string) string {
	words := strings.Fields(text)
	if len(words) > 8 {
		words = append(words[:8], "...")
	}
	return strings.Join(words, " ")
}

func TestDocsSentenceRuleFindsALongParagraphAndALongStep(t *testing.T) {
	for _, c := range []struct {
		name, text string
		problems   int
	}{
		{"three sentences", "One. Two? Three.", 0},
		{"four sentences", "One. Two. Three. Four.", 1},
		{"a version and a file name are no sentence ends", "Use 0.3.0 of `a.b`. Then read [it](x.md#a). Stop.", 0},
		{"a sentence that ends in emphasis or a bracket", "**One.** Two (and so on.) Three. Four.", 1},
		{"a line that ends in a colon", "One. Two. Three:", 0},
		{"a fourth sentence that ends in a colon", "One. Two. Three. Four:", 1},
		{"a list, each step short", "- One. Two. Three.\n- One. Two.", 0},
		{"a list with one long step", "1. One. Two.\n2. One. Two. Three.\n   Four.", 1},
		{"two paragraphs", "One. Two.\n\nThree. Four.", 0},
		{"code, a table and a heading", "```\nOne. Two. Three. Four.\n```\n\n| One. Two. Three. Four. |\n\n## One. Two. Three. Four.", 0},
		{"code in a sentence", "Run `a. b. c. d.` now.", 0},
	} {
		if got := longParagraphsAndSteps("page.md", c.text); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

// No paragraph and no step of the three pages is over three sentences.
func TestInstallUpgradeAndAirflowPagesHaveNoLongParagraph(t *testing.T) {
	for _, page := range installUpgradeAirflowPages {
		for _, problem := range longParagraphsAndSteps(page, readDoc(t, page)) {
			t.Error(problem)
		}
	}
}

// Each of the three pages opens with one sentence that says who it is for
// and what it gets them, and then with what the reader needs.
func TestInstallUpgradeAndAirflowPagesOpenWithWhatTheReaderNeeds(t *testing.T) {
	for _, page := range installUpgradeAirflowPages {
		blocks, _ := docParagraphs(readDoc(t, page))
		if len(blocks) < 3 {
			t.Errorf("%s has no opening", page)
			continue
		}
		opening := strings.Join(blocks[1], " ")
		first, _, _ := strings.Cut(opening, " Words in **bold**")
		if got := countSentences(first); got != 1 {
			t.Errorf("%s: the opening has %d sentences before the line about the glossary, and not one: %q", page, got, first)
		}
		if needs := blocks[2][0]; !strings.HasPrefix(needs, "You'll need") {
			t.Errorf("%s: after its opening the page says what the reader needs, and it has %q", page, needs)
		}
	}
}

// connectionValue is a line of a YAML example that gives a host or a login.
var connectionValue = regexp.MustCompile(`^\s*(host|user|password|access_key_id|secret_access_key): *(.*)$`)

// Every host, login and secret on the three pages is a reference to a
// variable, and no page has a stand-in in angle brackets for the reader to
// fill in.
func TestInstallUpgradeAndAirflowPagesNameNoServerAndNoLogin(t *testing.T) {
	for _, page := range installUpgradeAirflowPages {
		text := readDoc(t, page)
		for _, block := range docBlocks(text) {
			for n, line := range block.lines {
				if m := connectionValue.FindStringSubmatch(line); m != nil && block.lang == "yaml" && !strings.HasPrefix(m[2], "{env: ") {
					t.Errorf("%s:%d: %s is %q, and not a reference to a variable", page, block.line+n+1, m[1], m[2])
				}
				if strings.Contains(line, "<owner>") {
					t.Errorf("%s:%d: %q has a stand-in for the reader to fill in", page, block.line+n+1, line)
				}
			}
		}
	}
	// In the DAG a connection value is a template that reads a Connection.
	inEnvironment := false
	for _, line := range strings.Split(pageFile(t, airflowPage, "dags/adventure_works.py"), "\n") {
		switch {
		case strings.HasPrefix(line, "ENVIRONMENT = {"):
			inEnvironment = true
		case strings.HasPrefix(line, "}"):
			inEnvironment = false
		case inEnvironment && !strings.Contains(line, `"{{ conn.`) && strings.TrimSpace(line) != "" && !strings.HasPrefix(strings.TrimSpace(line), "#"):
			t.Errorf("%s: the DAG's environment has %q, which reads no Connection", airflowPage, strings.TrimSpace(line))
		}
	}
}

// pageFile is a whole file that a page shows: the block that starts with a
// comment giving that path, without the comment.
func pageFile(t *testing.T, page, path string) string {
	t.Helper()
	for _, block := range docBlocks(readDoc(t, page)) {
		if len(block.lines) > 0 && block.lines[0] == "# "+path {
			return strings.Join(block.lines[1:], "\n") + "\n"
		}
	}
	t.Errorf("%s shows no whole file %s", page, path)
	return ""
}

// The Airflow page was run on the dev machine's Airflow from infra/airflow
// (docs/agents/airflow.md), so what is there is what the page shows: the DAG
// and each file of the project, the same text but for what belongs to the
// dev machine and its servers, which are the pairs below and nothing else.
func TestTheAirflowPagesFilesAreTheOnesThatWereRun(t *testing.T) {
	onTheDevMachine := strings.NewReplacer(
		// The image is a build of the branch, and the project is in the checkout.
		`IMAGE = "ghcr.io/druarnfield/scoot:0.3.0"`, `IMAGE = os.environ["SCOOT_ADVENTURE_WORKS_IMAGE"]`,
		`PROJECT_DIR = "/srv/adventure_works"`, `PROJECT_DIR = os.environ["SCOOT_ADVENTURE_WORKS_PROJECT_DIR"]`,
		"from datetime import datetime\n", "import os\nfrom datetime import datetime\n",
		// The Connections that infra/airflow/write-env.sh makes.
		"conn.adventure_works_warehouse.", "conn.scoot_dev_target.",
		"conn.adventure_works_sqlserver.", "conn.scoot_dev_mssql.",
		"conn.adventure_works_oracle.", "conn.scoot_dev_oracle.",
		// The dev servers: a database of the ticket's, a certificate no CA
		// signed, and Oracle Free's service.
		"database: landing_zone\n", "database: howto484_airflow\n    trust_server_certificate: true\n",
		"database: AdventureWorks2022\n", "database: AdventureWorks2022\ntrust_server_certificate: true\n",
		"service_name: ERPPDB\n", "service_name: FREEPDB1\n",
	)
	shown := 0
	for _, block := range docBlocks(readDoc(t, airflowPage)) {
		if len(block.lines) == 0 {
			continue
		}
		path, isFile := strings.CutPrefix(block.lines[0], "# ")
		if !isFile || strings.Contains(path, " ") || !(strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".py")) {
			continue
		}
		shown++
		ran := "infra/airflow/adventure-works/" + path
		if strings.HasPrefix(path, "dags/") {
			ran = "infra/airflow/" + path
		}
		if want, got := onTheDevMachine.Replace(block.text()), readDoc(t, ran); got != want {
			t.Errorf("%s is not %s as the page %s shows it, with the dev machine's values in:\n%s\nwant:\n%s", ran, path, airflowPage, got, want)
		}
	}
	if shown < 4 {
		t.Errorf("%s shows %d whole files, and the DAG and its project are more", airflowPage, shown)
	}
}

// The rows of the three pages on the page of what is tested say where each
// was run, and the Airflow page's row and the page itself give the version
// of Airflow.
func TestWhatIsTestedSaysWhereInstallUpgradeAndAirflowWereRun(t *testing.T) {
	const tested = "docs/reference/what-is-tested.md"
	rows := docSection(t, tested, "## The how-to pages")
	for _, page := range installUpgradeAirflowPages {
		link := "](../how-to/" + strings.TrimPrefix(page, "docs/how-to/") + ")"
		row := ""
		for _, line := range strings.Split(rows, "\n") {
			if strings.Contains(line, link) {
				row = line
			}
		}
		switch {
		case row == "":
			t.Errorf("%s has no row for %s", tested, page)
		case strings.Contains(row, "not yet run"):
			t.Errorf("%s: the row of %s does not say where it was run", tested, page)
		case !strings.Contains(row, "`target`"):
			t.Errorf("%s: the row of %s does not name the dev server it loaded into: %s", tested, page, row)
		}
		if page == airflowPage && !strings.Contains(row, "Airflow 3.1.7") {
			t.Errorf("%s: the row of %s does not give the version of Airflow it was run on", tested, page)
		}
	}
	if !strings.Contains(readDoc(t, airflowPage), "Airflow 3.1.7") {
		t.Errorf("%s does not say which version of Airflow it was run on", airflowPage)
	}
}
