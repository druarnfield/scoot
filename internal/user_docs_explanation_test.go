package internal_test

// The explanation pages, the README and the index (spec #458, sections 6, 7
// and 8; ticket #485). These tests hold what a reader depends on there: that
// there are the five explanation pages and no more, that each is an
// explanation and nothing else, that the measured figures stay tied to the
// documents that say how to measure them again, that the README is the front
// door the spec describes, and that the index lists the pages by mode and by
// what the reader is trying to do.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const explanationFolder = "docs/explanation/"

// explanationPages are the five pages of the spec's section 6, in its order.
var explanationPages = []string{
	"docs/explanation/how-a-run-works.md",
	"docs/explanation/choosing-a-strategy.md",
	"docs/explanation/what-a-watermark-loses-in-silence.md",
	"docs/explanation/why-scoot-never-guesses-a-data-file.md",
	"docs/explanation/how-scoot-knows-a-data-file.md",
}

var (
	docNumberedStep = regexp.MustCompile(`^\s*\d+[.)] `)
	docTableHeader  = regexp.MustCompile(`^\| *([^|]*?) *\|`)
	// The words the brand leaves out of a page written new.
	docSellingWord = regexp.MustCompile(`(?i)\b(simply|just|easy|easily|powerful|seamless|seamlessly|robust|blazing)\b`)
	docGerund      = regexp.MustCompile(`^[A-Z][a-z]+ing\b`)
	// The figures of the strategy page that the watermark page says again.
	docRestatedFigures = regexp.MustCompile("took (\\d+ to \\d+) seconds as a merge and (\\d+ to \\d+) as `full`")
)

func TestThereAreFiveExplanationPagesAndNoMore(t *testing.T) {
	got := pagesUnder(t, explanationFolder)
	want := slices.Clone(explanationPages)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s holds %v, and the spec's section 6 names %v", explanationFolder, got, want)
	}
}

// explanationPageProblems are the ways a page breaks the rules of an
// explanation page: it opens with one sentence that says who it is for, has
// no numbered step and no table of every key, flag or option, links a
// decision record and a reference page, and does not sell.
func explanationPageProblems(text string) []string {
	var problems []string
	blocks, _ := docParagraphs(text)
	if len(blocks) < 3 || !strings.HasPrefix(blocks[0][0], "# ") {
		return []string{"the page has no title, opening and text"}
	}
	opening := strings.Join(blocks[1], " ")
	if !strings.HasPrefix(opening, "For ") || docSentences(opening) != 1 {
		problems = append(problems, fmt.Sprintf("it opens with %q, and not with one sentence that starts \"For \"", opening))
	}
	prose := proseOf(text)
	for n, line := range strings.Split(prose, "\n") {
		if docNumberedStep.MatchString(line) {
			problems = append(problems, fmt.Sprintf("line %d is a numbered step: %q", n+1, line))
		}
		if m := docTableHeader.FindStringSubmatch(line); m != nil {
			switch strings.ToLower(m[1]) {
			case "key", "flag", "option", "variable", "command", "code":
				problems = append(problems, fmt.Sprintf("line %d opens a table of every %s, which is reference", n+1, strings.ToLower(m[1])))
			}
		}
		if strings.HasPrefix(line, "#") && strings.Contains(strings.ToLower(line), "step") {
			problems = append(problems, fmt.Sprintf("line %d is a heading of steps: %q", n+1, line))
		}
	}
	if !strings.Contains(text, "](../adr/") {
		problems = append(problems, "it links no decision record")
	}
	if !strings.Contains(text, "](../reference/") {
		problems = append(problems, "it links no reference page")
	}
	problems = append(problems, voiceProblems(text)...)
	return problems
}

// voiceProblems are the words and marks the brand leaves out of a page that
// is written new: a word that sells, and an exclamation mark.
func voiceProblems(text string) []string {
	var problems []string
	prose := proseOf(text)
	for _, m := range docSellingWord.FindAllString(prose, -1) {
		problems = append(problems, fmt.Sprintf("it says %q, which the brand leaves out", m))
	}
	if strings.Contains(prose, "!") && strings.Contains(strings.ReplaceAll(prose, "![", ""), "!") {
		problems = append(problems, "it has an exclamation mark")
	}
	return problems
}

func TestExplanationRuleFindsAPageThatBreaksIt(t *testing.T) {
	good := "# How a thing works\n\nFor the operator: why it is so.\n\nYou see it in [the record](../adr/0001-x.md) and on [a page](../reference/x.md).\n"
	for _, c := range []struct {
		name, text, want string
	}{
		{"a good page", good, ""},
		{"an opening of two sentences", strings.Replace(good, "why it is so.", "why it is so. And more.", 1), "it opens with"},
		{"a numbered step", good + "\n1. Run it.\n", "is a numbered step"},
		{"a table of keys", good + "\n| Key | Meaning |\n|---|---|\n| `a` | b |\n", "a table of every key"},
		{"a measured table", good + "\n| Rows changed | Merge |\n|---|---|\n| 1% | 7 s |\n", ""},
		{"no decision record", strings.Replace(good, "../adr/", "../maintainers/", 1), "links no decision record"},
		{"a word that sells", good + "\nIt is simply done.\n", `"simply"`},
		{"an exclamation mark", good + "\nIt works!\n", "exclamation mark"},
	} {
		got := strings.Join(explanationPageProblems(c.text), "; ")
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestExplanationPagesKeepTheRulesOfAnExplanationPage(t *testing.T) {
	for _, page := range explanationPages {
		for _, problem := range explanationPageProblems(readDoc(t, page)) {
			t.Errorf("%s: %s", page, problem)
		}
	}
}

// The measured figures of the strategy page stay tied to the maintainers'
// documents that say how to measure them again: every section of the page
// that holds a measured table links one, and each such document names the
// command that measures again.
func TestTheMeasuredFiguresStayTiedToTheDocumentsThatMeasureThemAgain(t *testing.T) {
	const page = "docs/explanation/choosing-a-strategy.md"
	text := readDoc(t, page)
	sections := strings.Split(text, "\n## ")
	measured := 0
	for _, section := range sections[1:] {
		title, _, _ := strings.Cut(section, "\n")
		if !strings.Contains(section, "\n|---") {
			continue
		}
		measured++
		if !strings.Contains(section, "](../maintainers/merge-on-a-large-target.md") {
			t.Errorf("%s: the section %q has measured figures and no link to docs/maintainers/merge-on-a-large-target.md", page, title)
		}
	}
	if measured < 3 {
		t.Errorf("%s: %d sections hold a measured table, and the page had three", page, measured)
	}
	for doc, command := range map[string]string{
		"docs/maintainers/merge-on-a-large-target.md": "make measure-",
		"docs/maintainers/oracle-rows-a-fetch.md":     "make measure-oracle-fetch",
	} {
		if !strings.Contains(text, "](../maintainers/"+filepath.Base(doc)) {
			t.Errorf("%s does not link %s", page, doc)
		}
		if !strings.Contains(readDoc(t, doc), command) {
			t.Errorf("%s does not name a command that measures again (%q)", doc, command)
		}
	}
	// The watermark page says two of the figures again in a sentence: they
	// are those of the table's first row, which is where a measurement made
	// again is written.
	const restated = "docs/explanation/what-a-watermark-loses-in-silence.md"
	var row []string
	for _, line := range strings.Split(docSection(t, page, "## When merge is worth it, and which indexes to have"), "\n") {
		if strings.HasPrefix(line, "| 0.1% |") {
			row = strings.Split(line, "|")
		}
	}
	if len(row) < 5 {
		t.Fatalf("%s: the table of a merge against full has no row for 0.1%%", page)
	}
	merge, full := strings.TrimSpace(row[2]), strings.TrimSpace(row[4])
	m := docRestatedFigures.FindStringSubmatch(readDoc(t, restated))
	if m == nil {
		t.Fatalf("%s no longer says how long a merge and a full load took in one sentence", restated)
	}
	if m[1]+" seconds" != merge || m[2]+" seconds" != full {
		t.Errorf("%s says a merge took %s seconds and full %s, and the table of %s has %q and %q", restated, m[1], m[2], page, merge, full)
	}
}

// brandAccount is the opening paragraph of the README as docs/agents/brand.md
// gives it, which only the owner changes, and the short line under the title.
func brandAccount(t *testing.T) (account, shortLine string) {
	t.Helper()
	var quotes []string
	for _, line := range strings.Split(readDoc(t, "docs/agents/brand.md"), "\n") {
		if q, ok := strings.CutPrefix(line, "> "); ok {
			quotes = append(quotes, q)
		}
	}
	if len(quotes) != 2 {
		t.Fatalf("docs/agents/brand.md has %d quoted paragraphs, and the test reads the account and the short line", len(quotes))
	}
	return quotes[0], quotes[1]
}

// The README is the front door of the spec's section 7: the account of the
// brand word for word, the layout of a project with one pipeline, the table
// of commands and the licence, and everything else sent to the index.
func TestTheReadmeIsTheFrontDoor(t *testing.T) {
	readme := readDoc(t, "README.md")
	account, shortLine := brandAccount(t)
	blocks, _ := docParagraphs(readme)
	if len(blocks) < 4 || blocks[0][0] != "# Scoot" {
		t.Fatalf("README.md does not open with its title")
	}
	if got := strings.Join(blocks[1], " "); got != shortLine {
		t.Errorf("README.md: under the title stands %q, and not the short line %q", got, shortLine)
	}
	if got := strings.Join(blocks[2], " "); got != account {
		t.Errorf("README.md: the opening paragraph is %q, and not the account of docs/agents/brand.md", got)
	}
	var headings []string
	for _, m := range docHeading.FindAllStringSubmatch(proseOf(readme), -1) {
		headings = append(headings, m[1])
	}
	if want := []string{"Scoot", "A project", "The commands", "Read next", "Licence"}; !slices.Equal(headings, want) {
		t.Errorf("README.md has the headings %v, want %v", headings, want)
	}
	for _, link := range []string{
		"](docs/tutorials/load-your-first-csv-file.md)",
		"](docs/README.md)",
		"](GLOSSARY.md)",
		"](docs/maintainers/the-dataset.md)",
		"](docs/explanation/how-a-run-works.md)",
	} {
		if !strings.Contains(readme, link) {
			t.Errorf("README.md does not link %s", link)
		}
	}
	// What the spec sends to reference: the exit codes and the paragraph
	// about --sweep. And what the brand keeps out: a list of features, a
	// wall of badges, a "why scoot" section.
	says(t, "README.md", readme, "exit codes:", "--sweep", "## why", "features", "![")
	for _, problem := range voiceProblems(readme) {
		t.Errorf("README.md: %s", problem)
	}
	if n := strings.Count(readme, "\n"); n > 300 {
		t.Errorf("README.md has %d lines, over 300", n)
	}
	// One pipeline, and it is a whole file that names its path.
	pipelines := 0
	for _, block := range docBlocks(readme) {
		if block.lang == "yaml" {
			pipelines++
			if len(block.lines) == 0 || !strings.HasPrefix(block.lines[0], "# pipelines/") {
				t.Errorf("README.md: the example does not start with a comment that gives a pipeline file's path")
			}
		}
	}
	if pipelines != 1 {
		t.Errorf("README.md shows %d YAML examples, and the spec keeps the layout of a project with one pipeline", pipelines)
	}
}

// The README's table of commands has a row for every command that has a page,
// and each row links its page.
func TestTheReadmesTableOfCommandsLinksEveryCommandsPage(t *testing.T) {
	readme := readDoc(t, "README.md")
	pages, err := filepath.Glob(filepath.Join("..", "docs", "reference", "scoot-*.md"))
	if err != nil || len(pages) < 8 {
		t.Fatalf("found %d pages named for a command (%v)", len(pages), err)
	}
	for _, page := range pages {
		name := filepath.Base(page)
		command := strings.TrimSuffix(strings.TrimPrefix(name, "scoot-"), ".md")
		row := "| [`scoot " + command + "`](docs/reference/" + name + ") |"
		if !strings.Contains(readme, row) {
			t.Errorf("README.md has no row that starts %q", row)
		}
	}
}

// The README's example is a pipeline scoot accepts: it is validated in a
// project that has the source it names.
func TestTheReadmesExampleIsAValidPipeline(t *testing.T) {
	for _, block := range docBlocks(readDoc(t, "README.md")) {
		if block.lang != "yaml" {
			continue
		}
		path := strings.TrimPrefix(block.lines[0], "# ")
		for _, problem := range wholeFileProblems(t, map[string]string{path: block.text()}) {
			t.Errorf("README.md: %s", problem)
		}
	}
}

// The index lists the pages twice over: by what the reader is trying to do,
// in a section of its own before the lists, and by mode, where every page
// stands once (TestTheIndexListsEveryPage). The first sends a newcomer to the
// tutorial before anything else, and names both readers.
func TestTheIndexListsThePagesByWhatTheReaderIsTryingToDo(t *testing.T) {
	index := readDoc(t, docsIndex)
	goals := docSection(t, docsIndex, "## What are you trying to do?")
	if goals == "" {
		t.Fatalf("%s has no section \"What are you trying to do?\"", docsIndex)
	}
	if strings.Index(index, "\n## What are you trying to do?") > strings.Index(index, "\n## Tutorial") {
		t.Errorf("%s: the section by what the reader is trying to do stands after the lists by mode", docsIndex)
	}
	linked := map[string]bool{}
	for _, m := range docLink.FindAllStringSubmatch(goals, -1) {
		target, _, _ := strings.Cut(m[1], "#")
		linked[target] = true
	}
	first := docLink.FindStringSubmatch(goals)
	if first == nil || first[1] != "tutorials/load-your-first-csv-file.md" {
		t.Errorf("%s: the first link of the section is %v, and not the tutorial", docsIndex, first)
	}
	// Every how-to page and every explanation page answers something a
	// reader is trying to do, so each is in the section; reference is
	// reached by its subject.
	for _, page := range modePages(t) {
		rel := strings.TrimPrefix(page, "docs/")
		if (strings.HasPrefix(rel, "how-to/") || strings.HasPrefix(rel, "explanation/")) && !linked[rel] {
			t.Errorf("%s: the section by what the reader is trying to do does not link %s", docsIndex, rel)
		}
	}
	for _, rel := range []string{"reference/codes.md", "reference/what-is-tested.md", "reference/what-you-may-rely-on.md", "reference/pipeline-file.md"} {
		if !linked[rel] {
			t.Errorf("%s: the section by what the reader is trying to do does not link %s", docsIndex, rel)
		}
	}
	for _, heading := range []string{"\n## Tutorial\n", "\n## How-to\n", "\n## Reference\n", "\n## Explanation\n"} {
		if !strings.Contains(index, heading) {
			t.Errorf("%s has no heading %q", docsIndex, strings.TrimSpace(heading))
		}
	}
	for _, problem := range voiceProblems(index) {
		t.Errorf("%s: %s", docsIndex, problem)
	}
}

// The sentence that sends a reader to the glossary stands as a line of its
// own, and only on a page that has a word of the glossary in bold (the
// owner's ruling 49), on every page of the four folders and on the index.
func glossarySentenceProblems(page, text string, glossary map[string]bool) []string {
	line := glossaryLine
	if strings.Count(page, "/") == 1 {
		line = strings.Replace(glossaryLine, "../../", "../", 1)
	}
	marked := false
	for _, m := range docBold.FindAllStringSubmatch(strings.ReplaceAll(text, line, ""), -1) {
		marked = marked || glossary[strings.ToLower(m[1])]
	}
	if !strings.Contains(text, "Words in **bold**") {
		return nil
	}
	var problems []string
	blocks, _ := docParagraphs(text)
	alone := false
	for _, block := range blocks {
		alone = alone || len(block) == 1 && block[0] == line
	}
	if !alone {
		problems = append(problems, fmt.Sprintf("the sentence about the glossary is not a line of its own, as %q", line))
	}
	if !marked {
		problems = append(problems, "it says that words in bold are defined in the glossary, and no word it has in bold is an entry there")
	}
	return problems
}

func TestGlossarySentenceRuleFindsASentenceThatIsNotAlone(t *testing.T) {
	glossary := map[string]bool{"watermark": true}
	for _, c := range []struct {
		name, page, text, want string
	}{
		{"alone, with a word", "docs/reference/x.md", "# X\n\nFor you.\n\n" + glossaryLine + "\n\nThe **watermark** is a value.\n", ""},
		{"at the end of the opening", "docs/reference/x.md", "# X\n\nFor you. " + glossaryLine + "\n\nThe **watermark** is a value.\n", "not a line of its own"},
		{"no word of the glossary", "docs/reference/x.md", "# X\n\nFor you.\n\n" + glossaryLine + "\n\n**Cancel.** It stops.\n", "no word it has in bold"},
		{"no sentence", "docs/reference/x.md", "# X\n\nFor you.\n\n**Cancel.** It stops.\n", ""},
		{"the index's own path", "docs/README.md", "# X\n\nFor you.\n\n" + strings.Replace(glossaryLine, "../../", "../", 1) + "\n\nAn **watermark**.\n", ""},
	} {
		got := strings.Join(glossarySentenceProblems(c.page, c.text, glossary), "; ")
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTheGlossarySentenceStandsAloneAndOnlyWhereAWordIsInBold(t *testing.T) {
	glossary := glossaryTerms(t)
	for _, page := range append(modePages(t), docsIndex) {
		for _, problem := range glossarySentenceProblems(page, readDoc(t, page), glossary) {
			t.Errorf("%s: %s", page, problem)
		}
	}
}

// Every page opens with one sentence that says who it is for and what it gets
// them (the spec's section 8). The pages say it as "For …", so that is what
// the test reads. The tutorial is passed over: its opening has a second
// sentence, "It takes about 20 minutes.", and the owner approved the page as
// it stands (ruling 14).
func TestEveryPageOpensWithOneSentenceThatSaysWhoItIsFor(t *testing.T) {
	for _, page := range append(modePages(t), docsIndex) {
		if strings.HasPrefix(page, tutorialsFolder) {
			continue
		}
		blocks, _ := docParagraphs(readDoc(t, page))
		if len(blocks) < 2 {
			t.Errorf("%s has no opening", page)
			continue
		}
		opening := strings.Join(blocks[1], " ")
		if !strings.HasPrefix(opening, "For ") || docSentences(opening) != 1 {
			t.Errorf("%s opens with %q, and not with one sentence that starts \"For \"", page, opening)
		}
	}
}

// interruptedRunPhrases are the ways a page could call an interrupted run by
// a word the glossary says to avoid: each word of the entry's own list, and
// "dead", as a run, of a run, or as what a run is or was. A lock, a process
// and a test may still be called by such a word: the entry is the outcome's.
func interruptedRunPhrases(t *testing.T) []string {
	t.Helper()
	_, entry, found := strings.Cut(readDoc(t, "GLOSSARY.md"), "\n**Interrupted**:\n")
	if !found {
		t.Fatalf("GLOSSARY.md has no entry \"Interrupted\"")
	}
	entry, _, _ = strings.Cut(entry, "\n\n")
	_, avoid, found := strings.Cut(entry, "\n_Avoid_: ")
	if !found {
		t.Fatalf("GLOSSARY.md: the entry \"Interrupted\" has no list of words to avoid")
	}
	words := []string{"dead"}
	for _, word := range strings.Split(avoid, ",") {
		words = append(words, strings.ToLower(strings.TrimSpace(word)))
	}
	if len(words) < 5 {
		t.Fatalf("GLOSSARY.md: the entry \"Interrupted\" names %d words to avoid, and it had four", len(words)-1)
	}
	var phrases []string
	for _, word := range words {
		phrases = append(phrases, word+" run", word+" pipeline run", "run "+word, "is "+word, "was "+word, "runs "+word)
	}
	return phrases
}

// A run that ended without recording an outcome is interrupted. The glossary
// says to avoid crashed, killed, stale and abandoned for it, and has no "dead
// run".
func TestNoPageCallsAnInterruptedRunKilledOrDead(t *testing.T) {
	phrases := interruptedRunPhrases(t)
	for _, want := range []string{"dead run", "killed run", "run killed", "is killed", "was killed", "crashed run", "stale run", "abandoned run", "was abandoned"} {
		if !slices.Contains(phrases, want) {
			t.Errorf("the phrases looked for do not have %q", want)
		}
	}
	noPageSays(t, phrases...)
}

// A heading of a how-to page is an instruction or names a case. None is a
// verb in "-ing", which the pages had beside the instructions.
func TestHowToHeadingsAreOfOneForm(t *testing.T) {
	for _, page := range pagesUnder(t, howToFolder) {
		for _, m := range docHeading.FindAllStringSubmatch(proseOf(readDoc(t, page)), -1) {
			if docGerund.MatchString(m[1]) {
				t.Errorf("%s: the heading %q starts with a verb in -ing; write it as the instruction", page, m[1])
			}
		}
	}
}

// Each page named for a command that names a code sends its reader to the
// page of codes.
func TestEveryCommandsPageThatNamesACodeLinksThePageOfCodes(t *testing.T) {
	pages, _ := filepath.Glob(filepath.Join("..", "docs", "reference", "scoot-*.md"))
	if len(pages) < 8 {
		t.Fatalf("found %d pages named for a command", len(pages))
	}
	for _, path := range pages {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(codesNamedOn(string(b))) > 0 && !strings.Contains(string(b), "](codes.md)") {
			t.Errorf("%s names a code and does not link codes.md", filepath.Base(path))
		}
	}
}

// The reference text that the how-to pages held stands on its reference page
// (fix list, stage 2), and the how-to page links it.
func TestTheReferenceTextOfTheHowToPagesIsOnItsReferencePage(t *testing.T) {
	for _, c := range []struct {
		page  string
		holds []string
		howTo string
		link  string
	}{
		{"docs/reference/sqlserver-encryption.md",
			[]string{"## What scoot gives the driver", "since the driver's own defaults encrypt only the login and check no certificate"},
			"docs/how-to/connect-to-a-sql-server-whose-certificate-is-refused.md", "sqlserver-encryption.md#what-scoot-gives-the-driver"},
		{"docs/reference/loaded-files-by-hand.md",
			[]string{"## What a run does with an accepted file", "**An acceptance doesn't survive a run that reads every matching file:**", "## What a run does with a forgotten file"},
			"docs/how-to/get-past-a-broken-or-changed-data-file.md", "loaded-files-by-hand.md#what-a-run-does-with-an-accepted-file"},
		{"docs/reference/releases.md",
			[]string{"## What an archive holds", "glibc 2.34"},
			"docs/how-to/install-scoot.md", "../reference/releases.md"},
	} {
		text := readDoc(t, c.page)
		for _, want := range c.holds {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not hold %q", c.page, want)
			}
		}
		if !strings.Contains(readDoc(t, c.howTo), c.link) {
			t.Errorf("%s does not link %s", c.howTo, c.link)
		}
	}
}

// A reader of a reference page finds the how-to page for its subject: every
// how-to page is linked from a reference page other than the two that list
// pages (the page of codes and the page of what is tested), and the tutorial
// ends by sending its reader on to the page that follows it.
func TestEveryHowToPageIsLinkedFromAReferencePage(t *testing.T) {
	linked := map[string]bool{}
	for _, page := range modePages(t) {
		if !strings.HasPrefix(page, "docs/reference/") || page == codesPage || page == "docs/reference/what-is-tested.md" {
			continue
		}
		for _, m := range docLink.FindAllStringSubmatch(proseOf(readDoc(t, page)), -1) {
			if target, _, _ := strings.Cut(m[1], "#"); strings.HasPrefix(target, "../how-to/") {
				linked["docs/"+strings.TrimPrefix(target, "../")] = true
			}
		}
	}
	for _, page := range pagesUnder(t, howToFolder) {
		if !linked[page] {
			t.Errorf("no reference page links %s", page)
		}
	}
	for _, c := range []struct{ page, link string }{
		{"docs/tutorials/load-your-first-csv-file.md", "](../how-to/load-a-folder-of-csv-files-each-once.md)"},
		{"docs/reference/sweep.md", "](../how-to/call-scoot-from-airflow.md#a-sweep)"},
		{"docs/reference/watermark.md", "](../how-to/load-only-changed-rows.md)"},
		{"docs/reference/ssas-statements.md", "](../how-to/read-an-ssas-model-in-chunks.md)"},
		{"docs/reference/loaded-files.md", "](../how-to/load-a-folder-of-csv-files-each-once.md)"},
		{"docs/reference/drafting-a-workbook.md", "](../how-to/load-a-workbook.md)"},
		{"docs/reference/sftp-source.md", "](../how-to/read-data-files-from-sftp-ftp-or-s3.md)"},
		{"docs/reference/ftp-source.md", "](../how-to/read-data-files-from-sftp-ftp-or-s3.md)"},
		{"docs/reference/s3-source.md", "](../how-to/read-data-files-from-sftp-ftp-or-s3.md)"},
	} {
		if !strings.Contains(readDoc(t, c.page), c.link) {
			t.Errorf("%s does not link %s", c.page, c.link)
		}
	}
}

// What the stage 3 audits found on the explanation pages: sentences that said
// more than the code, the decision record or the reference page they were
// written from. Each is held as corrected, and the wider sentence stays out.
func TestTheExplanationPagesSayNoMoreThanTheirSources(t *testing.T) {
	const (
		run       = "docs/explanation/how-a-run-works.md"
		knows     = "docs/explanation/how-scoot-knows-a-data-file.md"
		guesses   = "docs/explanation/why-scoot-never-guesses-a-data-file.md"
		watermark = "docs/explanation/what-a-watermark-loses-in-silence.md"
	)
	for _, c := range []struct {
		page   string
		gone   []string
		stands []string
	}{
		// A table named for a load table is dropped whoever made it (ADR
		// 0004; internal/pipelinerun, the drop of the leftover load table).
		{run, []string{"so it can't harm one you made by hand."}, []string{"with one exception", "`scoot_load_`", "whoever made it"}},
		// An append of data files loads nothing twice (the owner's ruling 50).
		{run, []string{"loads `append` pipelines twice", "loads an `append` pipeline again"}, []string{
			"which loads `append` pipelines that read a table or a query twice",
			"loads an `append` pipeline that reads a table or a query again",
		}},
		// The retries as internal/ssas and internal/extract have them.
		{run, []string{"it tries two things up to three times", "a statement sent to an SSAS source"}, []string{
			"a chunk or an unchunked extract", "the fetch of a remote data file", "the second listing of a remote source", "lost connection",
		}},
		// The drop of a load table is tried, and the next run that loads makes it.
		{run, []string{"is left, which scoot drops. "}, []string{"which scoot drops then or at the pipeline's next run that loads"}},
		// Nothing is printed for a run that ended after its commit.
		{run, []string{"and scoot says so when it meets them"}, nil},
		// Three failures stop a run half way (docs/reference/codes.md).
		{run, []string{"A pipeline run that fails doesn't stop the ones after it. "}, []string{"An ordinary failure"}},
		// The glossary: a run record is an account of the past, never history.
		{run, []string{"history"}, []string{"It is an account of the past"}},
		// The warning of the same content is an append's only.
		{knows, []string{"and scoot loads it with a warning"}, []string{"under `append` with a warning that gives both names"}},
		// The author lists columns, and scoot finds the header that holds them.
		{guesses, []string{"you say where the header is"}, []string{"you say which columns the header holds"}},
		// header_rows: 0 reads a file by position.
		{guesses, []string{"by its header's names, never by position."}, []string{"by position only where you declare that it has no header"}},
		// The glossary: a sheet table is never "table" alone, a format
		// reader never "reader" alone.
		{guesses, []string{"above the table", "drafts of a table", "A reader that"}, []string{"sheet table", "A format reader that"}},
		// A full refresh loads such a change too.
		{watermark, []string{"only a reread loads the change"}, []string{"only a reread or a full refresh loads the change"}},
		// The line with a pipeline's figures is the pipeline's, and the run's
		// own line follows it.
		{watermark, []string{"each run's closing line", "The closing line of a run"}, []string{"pipeline's closing line"}},
	} {
		text := readDoc(t, c.page)
		says(t, c.page, text, c.gone...)
		for _, s := range c.stands {
			if !strings.Contains(text, s) {
				t.Errorf("%s does not say %q", c.page, s)
			}
		}
	}
}

// The names scoot keeps for its load tables are said where an author names a
// target: a table of such a name beside a target is dropped by a run.
func TestTheReferenceSaysWhichTableNamesAreScootsOwn(t *testing.T) {
	const page = "docs/reference/pipeline-file.md"
	text := readDoc(t, page)
	for _, s := range []string{"`scoot_load_<target table>`", "`scoot_load_<target table>$keys`", "reserved", "whoever made it"} {
		if !strings.Contains(text, s) {
			t.Errorf("%s does not say %q", page, s)
		}
	}
}

// The README and the index send a newcomer to the tutorial with what the
// tutorial's own list asks for, and no less.
func TestTheFrontDoorNamesWhatTheTutorialNeeds(t *testing.T) {
	const tutorial = "docs/tutorials/load-your-first-csv-file.md"
	needs := docSection(t, tutorial, "## Before you start")
	for _, need := range []string{"Docker", "Git", "bash or zsh"} {
		if !strings.Contains(needs, need) {
			t.Fatalf("%s: \"Before you start\" no longer names %q, and this test reads it from there", tutorial, need)
		}
		for _, page := range []string{"README.md", docsIndex} {
			sentence := ""
			for _, line := range strings.Split(readDoc(t, page), "\n") {
				if strings.HasPrefix(line, "New here?") {
					sentence = line
				}
			}
			if !strings.Contains(sentence, need) {
				t.Errorf("%s: the line that starts \"New here?\" does not name %q, which the tutorial needs", page, need)
			}
		}
	}
	for _, page := range []string{"README.md", docsIndex} {
		says(t, page, readDoc(t, page), "nothing but Docker")
	}
}

// The README promises no more than the pages it sends its reader to: a
// project has .sql files too, a plan reads data files and a values statement,
// and a run key skips what succeeded, which is less than "nothing twice".
func TestTheReadmePromisesNoMoreThanThePages(t *testing.T) {
	readme := readDoc(t, "README.md")
	says(t, "README.md", readme, "reads nothing else", "metadata only", "load nothing twice")
	for _, s := range []string{
		"with the `.sql` files they refer to",
		"and reads no source row |",
		"skip what already succeeded",
		"| [`scoot --version`](docs/reference/releases.md) |",
	} {
		if !strings.Contains(readme, s) {
			t.Errorf("README.md does not say %q", s)
		}
	}
}

// The README's row for whoever changes scoot links every page of the
// maintainers' folder but the build notes of step 1, which are a record of a
// finished step and are reached from the spec.
func TestTheReadmeLinksEveryMaintainersPage(t *testing.T) {
	pages, err := filepath.Glob(filepath.Join("..", "docs", "maintainers", "*.md"))
	if err != nil || len(pages) < 9 {
		t.Fatalf("found %d maintainers' pages (%v)", len(pages), err)
	}
	row := ""
	for _, line := range strings.Split(readDoc(t, "README.md"), "\n") {
		if strings.HasPrefix(line, "| Change scoot |") {
			row = line
		}
	}
	for _, page := range pages {
		name := filepath.Base(page)
		if name == "step-1-build-notes.md" {
			continue
		}
		if !strings.Contains(row, "](docs/maintainers/"+name+")") {
			t.Errorf("README.md: the row \"Change scoot\" does not link docs/maintainers/%s", name)
		}
	}
}

// The index's line for the install page names the section the other how-to
// pages send their reader to.
func TestTheIndexSaysTheInstallPageGivesTheImageAShortName(t *testing.T) {
	const page, heading = "docs/how-to/install-scoot.md", "## Give the image the other pages' commands"
	if !strings.Contains(readDoc(t, page), "\n"+heading+"\n") {
		t.Fatalf("%s has no heading %q, and this test reads the section's name from it", page, heading)
	}
	line := ""
	for _, l := range strings.Split(readDoc(t, docsIndex), "\n") {
		if strings.HasPrefix(l, "- [Install scoot](how-to/install-scoot.md)") {
			line = l
		}
	}
	for _, s := range []string{"short name", "the other pages' commands"} {
		if !strings.Contains(line, s) {
			t.Errorf("%s: the line for the install page does not say %q", docsIndex, s)
		}
	}
}
