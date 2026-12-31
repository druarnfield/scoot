package internal_test

// The fix pass of stage 3 of spec #458, on the how-to, reference, tutorial
// and maintainers' pages: what the five audits of the stage found on them
// (fix list 3A to 3O), each held to the page it was corrected on.

import (
	"regexp"
	"strings"
	"testing"
)

const (
	brokenFilePage        = "docs/how-to/get-past-a-broken-or-changed-data-file.md"
	oracleTCPSPage        = "docs/how-to/connect-to-oracle-over-tcps.md"
	refusedCertPage       = "docs/how-to/connect-to-a-sql-server-whose-certificate-is-refused.md"
	changedRowsPage       = "docs/how-to/load-only-changed-rows.md"
	encryptedWorkbookPage = "docs/how-to/load-an-encrypted-workbook.md"
	releasesPage          = "docs/reference/releases.md"
	shortNameHeading      = "## Give the image the other pages' commands"
	serverCanRunHeading   = "## Check that the server can run your project"
)

// pageHas fails for each of the texts that the page, or the named section of
// it, does not hold.
func pageHas(t *testing.T, page, heading string, wants ...string) {
	t.Helper()
	text, where := readDoc(t, page), page
	if heading != "" {
		text, where = docSection(t, page, heading), page+", "+heading
	}
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s does not have %q", where, want)
		}
	}
}

// pageLacks fails for each of the texts that the page still holds.
func pageLacks(t *testing.T, page string, gone ...string) {
	t.Helper()
	text := readDoc(t, page)
	for _, old := range gone {
		if strings.Contains(text, old) {
			t.Errorf("%s still has %q", page, old)
		}
	}
}

// An accepted file is read by a full refresh, a reread and a run that reads
// its group again, so no page says that it is never loaded (3A).
func TestNoPageSaysAnAcceptedFileIsNeverLoaded(t *testing.T) {
	for _, page := range modePages(t) {
		pageLacks(t, page, "accept is never loaded", "accepted is never loaded")
	}
	pageHas(t, brokenFilePage, "## A target whose list is missing", "left out of every ordinary run")
}

// The block a reader copies to accept the files of a target with no list
// begins with the dry run of the same patterns (3B).
func TestTheAcceptOfAMissingListIsShownAsADryRunFirst(t *testing.T) {
	section := docSection(t, brokenFilePage, "## A target whose list is missing")
	_, block, found := strings.Cut(section, "```sh\n")
	if !found {
		t.Fatalf("%s: no sh block under the heading for a missing list", brokenFilePage)
	}
	lines := strings.Split(block[:strings.Index(block, "```")], "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "scoot files accept ") || !strings.HasSuffix(lines[0], " --dry-run") {
		t.Fatalf("%s: the first command for a missing list is %q, and not an accept that ends --dry-run", brokenFilePage, lines[0])
	}
	if lines[1] != strings.TrimSuffix(lines[0], " --dry-run") {
		t.Errorf("%s: the accept after the dry run is %q, and not the same command without --dry-run", brokenFilePage, lines[1])
	}
}

// The changed_file message gives an accepted file that comes again the
// command to forget it (#500): the page says so where it says to forget, and
// no longer that the message offers more than is needed (3B).
func TestTheBrokenFilePageSaysWhatTheMessageOffersForAnAcceptedFile(t *testing.T) {
	pageHas(t, brokenFilePage, "## A broken file", "scoot recorded no rows from it", "gives the command to forget it")
	pageLacks(t, brokenFilePage, "The message offers `--full-refresh`")
	pageLacks(t, brokenFilePage, "It gives two ways out")
	pageHas(t, brokenFilePage, "## A changed file", "With rows recorded", "With none recorded", "`scoot files forget` first", "leaves the pipeline stopped by the others")
}

// The version mismatch stands with the rule it breaks, and the short name is
// the page's last section (3C).
func TestTheInstallPagesVersionMismatchStandsUnderItsOwnHeading(t *testing.T) {
	pageHas(t, installPage, serverCanRunHeading, "the engine's version exactly", "If `engine` and the engine differ", "engine_version_mismatch")
	if short := docSection(t, installPage, shortNameHeading); strings.Contains(short, "engine_version_mismatch") {
		t.Errorf("%s, %q, holds the version mismatch", installPage, shortNameHeading)
	}
	if text := readDoc(t, installPage); !strings.HasSuffix(strings.TrimSpace(text), strings.TrimSpace(docSection(t, installPage, shortNameHeading))) {
		t.Errorf("%s: %q is not the page's last section", installPage, shortNameHeading)
	}
}

// Four claims that the cold read corrected in one place say the same in the
// other (3D).
func TestClaimsCorrectedInOnePlaceAreCorrectedInTheOther(t *testing.T) {
	pageLacks(t, "docs/reference/watermark.md", "shows both for each past run.")
	pageHas(t, "docs/reference/watermark.md", "## Catch late rows with an overlap", "shows both for each past run that counted them")
	pageHas(t, airflowPage, "### The operator", "and that schedule has not run")
	pageHas(t, "docs/reference/validate-plan-and-run.md", "", "for a pipeline it shows in full")
	// The row is found by the words scoot gives when a connect's 30 seconds
	// run out (issue #436), and a page with no such row fails.
	const unanswered = "| `the server did not answer within 30s`"
	rows := 0
	for _, line := range strings.Split(readDoc(t, oracleTCPSPage), "\n") {
		if !strings.HasPrefix(line, unanswered) {
			continue
		}
		rows++
		if !strings.Contains(line, "the host does not answer, or a firewall is in the way") {
			t.Errorf("%s: the row of a timeout still gives the cause of the row below it: %q", oracleTCPSPage, line)
		}
	}
	if rows != 1 {
		t.Errorf("%s: %d rows begin %q, want one: the row of a server that does not answer", oracleTCPSPage, rows, unanswered)
	}
}

// The encrypted workbook's page takes what the cold read corrected on the
// workbook's page (3E).
func TestTheEncryptedWorkbookPageHasItsSiblingsCorrections(t *testing.T) {
	pageHas(t, encryptedWorkbookPage, "",
		"Here it is the folder that holds `workbooks`.",
		"a title, a line and an empty row above the header",
		"Your shell fills in `SALES_SHARE_ROOT` here",
		"With the image, `PAY_RATES_PASSWORD` goes in the env file",
		"The pipeline's closing line says it created the target with 316 rows")
}

// "Table" alone is a table of a database, and an interrupted run is not a
// dead one (3G, the glossary's words to avoid).
func TestTwoReferencePagesKeepToTheGlossarysWords(t *testing.T) {
	pageLacks(t, "docs/reference/drafting-a-workbook.md",
		"drafts of a table", "every column of the table", "end the table there", "Rows below the table", "several tables", "a long table")
	pageLacks(t, "docs/reference/run-record.md", "the dead one")
}

// The way out of accepted_files_read is the section that names the code (3I).
func TestTheCodeOfAcceptedFilesLinksTheSectionThatNamesIt(t *testing.T) {
	const anchor = "](loaded-files-by-hand.md#what-a-run-does-with-an-accepted-file)"
	for _, line := range strings.Split(readDoc(t, "docs/reference/codes.md"), "\n") {
		if strings.HasPrefix(line, "| `accepted_files_read` ") && !strings.Contains(line, anchor) {
			t.Errorf("docs/reference/codes.md: the row of accepted_files_read does not link %s", anchor)
		}
	}
	pageHas(t, "docs/reference/loaded-files-by-hand.md", "## What a run does with an accepted file", "accepted_files_read")
}

// The Airflow page's example of another environment is not the default of
// the project the page shows (3I).
func TestTheAirflowPagesOtherEnvironmentIsNotTheDefault(t *testing.T) {
	text := readDoc(t, airflowPage)
	byDefault := regexp.MustCompile(`(?m)^default_environment: (\S+)$`).FindStringSubmatch(text)
	example := regexp.MustCompile("`\"SCOOT_ENVIRONMENT\": \"([^\"]+)\"`").FindStringSubmatch(text)
	if byDefault == nil || example == nil {
		t.Fatalf("%s: no default_environment, or no example of SCOOT_ENVIRONMENT", airflowPage)
	}
	if example[1] == byDefault[1] {
		t.Errorf("%s: the example of another environment is %q, the project's default", airflowPage, example[1])
	}
}

// No page has a comma before a colon, which a cut sentence leaves (3I).
func TestNoPageHasACommaBeforeAColon(t *testing.T) {
	for _, page := range modePages(t) {
		if strings.Contains(proseOf(readDoc(t, page)), ",:") {
			t.Errorf("%s has \",:\"", page)
		}
	}
}

// The install page's opening names the short name, which thirteen pages send
// their reader to, and that section links the reference of the two calls (3I).
func TestTheInstallPageNamesAndLinksItsShortName(t *testing.T) {
	opening, _, _ := strings.Cut(readDoc(t, installPage), "\n## ")
	if !strings.Contains(strings.SplitN(opening, "\n", 4)[2], "give the image the commands the other pages write") {
		t.Errorf("%s: the opening sentence does not name the short name", installPage)
	}
	pageHas(t, installPage, shortNameHeading, "](../reference/releases.md#calling-the-image-and-the-binary)")
}

// On a how-to page and the tutorial "the closing line" says whose it is: the
// pipeline's, since the run's own line follows it (3J).
func TestAClosingLineOnAHowToPageSaysWhoseItIs(t *testing.T) {
	sentence := regexp.MustCompile(`[^.:]*\bclosing lines?\b[^.:]*`)
	pages := 0
	for _, page := range modePages(t) {
		if !strings.HasPrefix(page, "docs/how-to/") && !strings.HasPrefix(page, "docs/tutorials/") {
			continue
		}
		pages++
		for _, found := range sentence.FindAllString(proseOf(readDoc(t, page)), -1) {
			if !strings.Contains(found, "pipeline") {
				t.Errorf("%s: %q does not say that the line is the pipeline's", page, strings.TrimSpace(found))
			}
		}
	}
	if pages < 17 {
		t.Fatalf("read %d how-to and tutorial pages, which is too few", pages)
	}
}

// What the last cold readers still had to guess is on the page they read
// (3K, the spec's section 11).
func TestTheLastColdReadersGuessesAreAnswered(t *testing.T) {
	// Install scoot: the project to start with, and the short name.
	pageHas(t, installPage, serverCanRunHeading,
		"To start a project, write this file",
		"`name` is the name scoot's records keep the project's runs under",
		"`database` is the database it loads into")
	pageHas(t, installPage, shortNameHeading,
		"for bash or zsh",
		"A run writes nothing into the project, so `:ro` stays",
		"readable by user 65532",
		"add `-e NAME`")

	// Call scoot from Airflow.
	project := docSection(t, airflowPage, "## The project")
	before, _, _ := strings.Cut(project, "```yaml")
	for _, want := range []string{"Write each file", "Four things in the files of this page are yours to change"} {
		if !strings.Contains(before, want) {
			t.Errorf("%s, \"The project\", does not have %q before its first file", airflowPage, want)
		}
	}
	pageHas(t, airflowPage, "### Exit codes and retries", "To see a retry without waiting for a failure")
	pageHas(t, airflowPage, "### Stop a run, and read the log", "goes after `run`")
	pageHas(t, airflowPage, "### The operator", "The full-refresh and sweep DAGs start as the nightly one does")

	// Connect to Oracle over TCPS, and the SQL Server page it links.
	pageHas(t, oracleTCPSPage, "## Connect", "One is enough")
	for _, page := range []string{oracleTCPSPage, refusedCertPage} {
		text := readDoc(t, page)
		first := strings.Index(text, "readable by user 65532")
		if first < 0 {
			t.Fatalf("%s no longer says \"readable by user 65532\"", page)
		}
		paragraph, _, _ := strings.Cut(text[first:], "\n\n")
		for _, want := range []string{"the user the image runs as", "chmod o+r"} {
			if !strings.Contains(paragraph, want) {
				t.Errorf("%s: where \"readable by user 65532\" first stands, the paragraph does not have %q", page, want)
			}
		}
	}
	pageHas(t, refusedCertPage, "## Read the refusal", "set `host_name_in_certificate` to any name and run `doctor` again")

	// Load only changed rows.
	pageHas(t, changedRowsPage, "## Run it", "There is nothing to do at the source for this step")
	pageHas(t, changedRowsPage, "## Catch the rows that arrive late", "nothing to bring about")
	pageHas(t, changedRowsPage, "## Write the pipeline", "The `!`", "](../reference/scoot-plan.md)")
	pageHas(t, "docs/reference/scoot-plan.md", "", "`!` marks a pipeline with something to review")
}

// The reference of a release says what `scoot --version` and `scoot --help`
// do (3L): the commands pages have no page for either.
func TestTheReleasesPageHasTheVersionAndTheHelp(t *testing.T) {
	pageHas(t, releasesPage, "## The version and the help",
		"`scoot --version`", "scoot <version>\nduckdb v<DuckDB's version>", "It takes no argument", "`scoot --help`", "`-h`")
}

// The page of what is tested says where the tutorial was run, and that seven
// pages were read cold (3M).
func TestWhatIsTestedHasTheTutorialAndTheColdRead(t *testing.T) {
	pageHas(t, whatIsTestedPage, "## The tutorial", "| [Load your first CSV file](../tutorials/load-your-first-csv-file.md) | ")
	pageHas(t, whatIsTestedPage, "## The how-to pages", "read cold on 30 December 2026")
}

// windowsAuthenticationPage is the how-to page that needs a Windows machine.
const windowsAuthenticationPage = "log-in-to-sql-server-with-windows-authentication.md"

// The release page says of the five pages run on containers alone which are
// read cold and which two are followed again, and of the SQL Server
// certificate page which half is a container's (3N).
func TestTheReleasePageAccountsForThePagesRunOnContainersAlone(t *testing.T) {
	section := docSection(t, releasePage, runAgainHeading)
	listed := map[string]bool{}
	for _, page := range serverHowToPages(t) {
		listed[page] = true
	}
	rows := regexp.MustCompile(`(?m)^\| \[[^\]]+\]\(\.\./how-to/([a-z0-9-]+\.md)\) \| `)
	containers := 0
	for _, m := range rows.FindAllStringSubmatch(docSection(t, whatIsTestedPage, "## The how-to pages"), -1) {
		if listed[m[1]] {
			continue
		}
		if !strings.Contains(section, "](../how-to/"+m[1]+")") {
			t.Errorf("%s, %q, does not link %s, which was run on containers alone", releasePage, runAgainHeading, m[1])
		}
		// The page on Windows authentication (issue #506) was run on
		// neither: no container and no dev server can log in so. The
		// release page says who follows it.
		if m[1] == windowsAuthenticationPage {
			continue
		}
		containers++
	}
	pageHas(t, releasePage, runAgainHeading, "**One page is followed on neither**", "](../how-to/"+windowsAuthenticationPage+")", "a Windows machine")
	if containers != 5 {
		t.Fatalf("%s: %d how-to pages name no server, and five were run on containers alone", whatIsTestedPage, containers)
	}
	for _, want := range []string{"followed again on the dev machine's containers", "whose steps that need a CA are run on the dev machine's containers"} {
		if !strings.Contains(section, want) {
			t.Errorf("%s, %q, does not have %q", releasePage, runAgainHeading, want)
		}
	}
}

// The page of the cold read says what a reader who pulls meets, and has the
// readers' folders searched before they are deleted (3O).
func TestTheColdReadPageSaysWhatAPullMeetsAndSearchesBeforeItDeletes(t *testing.T) {
	pageLacks(t, coldReadPage, "meets a tag that is already there")
	pageHas(t, coldReadPage, "## What the reader is given", "`manifest unknown`")
	text := readDoc(t, coldReadPage)
	search, remove := strings.Index(text, "search the readers' folders for each value"), strings.Index(text, "leave nothing behind")
	if search < 0 || remove < 0 || search > remove {
		t.Errorf("%s does not have the readers' folders searched for each value before nothing is left behind", coldReadPage)
	}
	pageHas(t, coldReadPage, "## What to do with what comes back", "Keep the name of any file that matches")
}
