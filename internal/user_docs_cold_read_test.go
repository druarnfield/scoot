package internal_test

// The release procedure's step of ticket #486 (spec #458, "Testing
// Decisions"): before each release the how-to pages that read a server are
// run again against the servers, and the cold read is done again.

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	releasePage       = "docs/maintainers/releasing.md"
	runAgainHeading   = "## The pages run again by hand"
	whatIsTestedPage  = "docs/reference/what-is-tested.md"
	coldReadPage      = "docs/maintainers/the-cold-read.md"
	coldReadPageLink  = "](the-cold-read.md)"
	runAgainStepsLink = "](#the-pages-run-again-by-hand)"
)

// The how-to pages whose row of "what is tested" names a dev server or the
// SSAS VM: the pages no test and no container can hold.
func serverHowToPages(t *testing.T) []string {
	t.Helper()
	section := docSection(t, whatIsTestedPage, "## The how-to pages")
	row := regexp.MustCompile(`^\| \[[^\]]+\]\(\.\./how-to/([a-z0-9-]+\.md)\) \| (.*) \|$`)
	server := regexp.MustCompile("`target`|`mssql`|`oracle`|the SSAS VM")
	var pages []string
	for _, line := range strings.Split(section, "\n") {
		if m := row.FindStringSubmatch(line); m != nil && server.MatchString(m[2]) {
			pages = append(pages, m[1])
		}
	}
	if len(pages) < 5 {
		t.Fatalf("%s: found %d how-to pages run against a server, which is too few to be its table: %v", whatIsTestedPage, len(pages), pages)
	}
	return pages
}

// The release page names every how-to page that was run against a server as
// one to run again by hand, and a step of "Cutting a release" sends the
// maintainer there.
func TestTheReleasePageNamesTheHowToPagesRunAgainByHand(t *testing.T) {
	section := docSection(t, releasePage, runAgainHeading)
	for _, page := range serverHowToPages(t) {
		if !strings.Contains(section, "](../how-to/"+page+")") {
			t.Errorf("%s, %q, does not link the how-to page %s, which %s says was run against a server", releasePage, runAgainHeading, page, whatIsTestedPage)
		}
	}
	if !strings.Contains(section, "](../reference/what-is-tested.md#the-how-to-pages)") {
		t.Errorf("%s, %q, does not link the rows of what is tested, which a run again corrects", releasePage, runAgainHeading)
	}
	if steps := docSection(t, releasePage, "## Cutting a release"); !strings.Contains(steps, runAgainStepsLink) {
		t.Errorf("%s: no step of \"Cutting a release\" links %q", releasePage, runAgainHeading)
	}
}

// The release page names the cold read and the seven pages it reads, and
// links the page that says how one is done.
func TestTheReleasePageNamesTheColdReadAndItsPages(t *testing.T) {
	section := docSection(t, releasePage, runAgainHeading)
	for _, want := range []string{
		"cold read", coldReadPageLink,
		"](../tutorials/load-your-first-csv-file.md)",
		"](../how-to/load-a-folder-of-csv-files-each-once.md)",
		"](../how-to/load-a-workbook.md)",
		"](../how-to/get-past-a-broken-or-changed-data-file.md)",
		"](../how-to/connect-to-oracle-over-tcps.md)",
		"](../how-to/load-only-changed-rows.md)",
		"](../how-to/call-scoot-from-airflow.md)",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("%s, %q, does not have %q", releasePage, runAgainHeading, want)
		}
	}
}

// The page of the cold read says what the reader is given and told, so that
// the next one is the same read: the folders it gets, what it may not read,
// what it writes down, and that a corrected page is read again by a new
// reader.
func TestThePageOfTheColdReadSaysWhatTheReaderIsGivenAndTold(t *testing.T) {
	text := readDoc(t, coldReadPage)
	for _, want := range []string{
		"`README.md`", "`GLOSSARY.md`", "`docs/tutorials`", "`docs/how-to`", "`docs/reference`", "`docs/explanation`",
		"outside any checkout", "has never seen the repository", "what it guessed", "what differed",
		"a new reader", "`scripts/adventure-works-dataset.sh", "no address, login or password",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s does not have %q", coldReadPage, want)
		}
	}
}

// The cold read's first finding: a how-to page gave `scoot` commands and
// asked for a project, and said nowhere how a reader comes by either. Every
// how-to page that gives a scoot command now links, before its first
// section, the page that installs scoot and checks a project with it.
func TestEveryHowToPageSaysWhereScootAndAProjectComeFrom(t *testing.T) {
	pages, err := filepath.Glob(filepath.Join("..", "docs", "how-to", "*.md"))
	if err != nil || len(pages) < 16 {
		t.Fatalf("found %d how-to pages (%v)", len(pages), err)
	}
	command := regexp.MustCompile("(?m)^\\s*(\\$ )?scoot [a-z]|`scoot [a-z]")
	for _, path := range pages {
		name := filepath.Base(path)
		if name == "install-scoot.md" {
			continue
		}
		text := readDoc(t, "docs/how-to/"+name)
		if !command.MatchString(text) {
			continue
		}
		opening, _, _ := strings.Cut(text, "\n## ")
		if !strings.Contains(opening, "](install-scoot.md") {
			t.Errorf("docs/how-to/%s gives a scoot command and does not link install-scoot.md before its first section", name)
		}
	}
}
