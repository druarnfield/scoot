package internal_test

// What the owner ruled on the audits of stage 3 of spec #458 (30 December
// 2026): an explanation page compares scoot with nobody unless a decision
// record found it, the cold read's two tools are in the repository and the
// pages name them, and the spec, the brand and the ticket template say what
// the pages now are.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	coldReadWrapper  = "scripts/dev-servers-docker-run.sh"
	coldReadOverride = "infra/airflow/compose.dags.yaml"
	fileIdentityADR  = "](../adr/0021-a-data-file-is-known-by-its-name-and-its-content.md)"
)

// The brand has scoot compare itself with no product. One finding about other
// loaders is a decision record's, and a page that repeats it links the record
// in the same paragraph.
func TestAnExplanationPageComparesScootWithNobodyButByADecisionRecord(t *testing.T) {
	pages, err := filepath.Glob(filepath.Join("..", "docs", "explanation", "*.md"))
	if err != nil || len(pages) < 5 {
		t.Fatalf("found %d explanation pages (%v)", len(pages), err)
	}
	loader := regexp.MustCompile(`(?i)\bloaders?\b`)
	for _, path := range pages {
		page := "docs/explanation/" + filepath.Base(path)
		for n, line := range strings.Split(readDoc(t, page), "\n") {
			if loader.MatchString(line) && !strings.Contains(line, fileIdentityADR) {
				t.Errorf("%s:%d speaks of other loaders and does not link the decision record that found it: %s", page, n+1, line)
			}
		}
	}
	// The record's finding stays on the page, with its three bounds.
	const page = "docs/explanation/how-scoot-knows-a-data-file.md"
	kept := false
	for _, line := range strings.Split(readDoc(t, page), "\n") {
		if strings.Contains(line, "at 14 days, 64 days or 10,000 files") {
			kept = strings.Contains(line, fileIdentityADR)
		}
	}
	if !kept {
		t.Errorf("%s does not have the bounds other loaders keep (14 days, 64 days or 10,000 files) with the decision record's link beside them", page)
	}
}

// The cold read's two tools are files of the repository, and the page that
// says how a cold read is done names them, with what part two does not prove.
func TestThePageOfTheColdReadNamesItsTwoTools(t *testing.T) {
	for _, file := range []string{coldReadWrapper, coldReadWrapper[:len(coldReadWrapper)-3] + "_test.sh", coldReadOverride} {
		if _, err := os.Stat(filepath.Join("..", file)); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
	text := readDoc(t, coldReadPage)
	for _, want := range []string{
		"`" + coldReadWrapper + "`", "`" + coldReadOverride + "`", "`SCOOT_AIRFLOW_DAGS`", "COMPOSE_FILE=compose.yaml:compose.dags.yaml",
		"`make test-cold-read`", "What part two does not prove",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s does not have %q", coldReadPage, want)
		}
	}
	if strings.Contains(text, "kept outside the repository") {
		t.Errorf("%s still speaks of a tool kept outside the repository", coldReadPage)
	}
	for doc, want := range map[string]string{
		"docs/agents/dev-servers.md": "`" + coldReadWrapper,
		"docs/agents/airflow.md":     "`" + coldReadOverride + "`",
		"infra/airflow/README.md":    "`compose.dags.yaml`",
	} {
		if !strings.Contains(readDoc(t, doc), want) {
			t.Errorf("%s does not name %s", doc, want)
		}
	}
}

// The agents' page of the dev servers counts the wrapper among the scripts
// that read the connection file, and gives it a line in the others' form.
func TestTheDevServersPageCountsFourScriptsThatReadTheFile(t *testing.T) {
	const page = "docs/agents/dev-servers.md"
	text := readDoc(t, page)
	_, after, found := strings.Cut(text, "\nFour scripts read the file themselves")
	if !found {
		t.Fatalf("%s does not say that four scripts read the file themselves", page)
	}
	_, list, _ := strings.Cut(after, "\n\n")
	list, _, _ = strings.Cut(list, "\n\n")
	lines := strings.Split(list, "\n")
	if len(lines) != 4 {
		t.Fatalf("%s: %d scripts are listed under \"Four scripts\"", page, len(lines))
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "- **To ") || !strings.Contains(line, "`scripts/") {
			t.Errorf("%s: a line of the four does not open \"To ...\" and name its script: %s", page, line)
		}
	}
	if !strings.Contains(lines[3], "`"+coldReadWrapper+" ") {
		t.Errorf("%s: the fourth script is not %s", page, coldReadWrapper)
	}
}

// The wrapper sets every variable of a server that a how-to page names. A
// page that names a new one fails here until the wrapper sets it or the list
// below says why it does not.
func TestTheColdReadsWrapperSetsTheVariablesTheHowToPagesName(t *testing.T) {
	notADevServers := map[string]string{
		"AW_SQLSERVER_CERTIFICATE_NAME": "the name on a certificate, which the reader of that page is told",
		"AW_MODEL_HOST":                 "the SSAS VM's, which is not a dev server",
		"AW_MODEL_USER":                 "the SSAS VM's",
		"AW_MODEL_PASSWORD":             "the SSAS VM's",
		"AW_MODEL_DATABASE":             "the SSAS VM's",
		"WAREHOUSE_AUTHENTICATION":      "Windows authentication's (issue #506), which no container can log in under",
	}
	wrapper := readDoc(t, coldReadWrapper)
	name := regexp.MustCompile(`\b(?:WAREHOUSE|AW_[A-Z]+)_[A-Z_]+\b`)
	seen := map[string]bool{}
	for _, page := range pagesUnder(t, howToFolder) {
		for _, v := range name.FindAllString(readDoc(t, page), -1) {
			seen[v] = true
		}
	}
	if len(seen) < 9 {
		t.Fatalf("found %d variables on the how-to pages, which is too few: %v", len(seen), seen)
	}
	for v := range seen {
		if _, ok := notADevServers[v]; ok {
			continue
		}
		if !strings.Contains(wrapper, "-e "+v+" ") && !strings.Contains(wrapper, "-e "+v+"\n") {
			t.Errorf("a how-to page names %s, and %s does not give it to the container", v, coldReadWrapper)
		}
	}
}

// Three sentences of the spec follow what was built: the reader of a cold
// read is given the release, which is an image; the tutorial needs Git as
// well as Docker; and one rule to a bullet binds a page written new.
func TestTheSpecOfTheUserDocsSaysWhatWasRuled(t *testing.T) {
	spec := readDoc(t, "docs/specs/user-docs.md")
	for _, gone := range []string{"the release binary", "Docker and nothing else", "A reader with Docker can finish it."} {
		if strings.Contains(spec, gone) {
			t.Errorf("docs/specs/user-docs.md still has %q", gone)
		}
	}
	for _, want := range []string{
		"an agent given the release and the docs",
		"I want the tutorial to need Docker and Git,",
		"A reader with Docker and Git can finish it.",
		"- One rule to a bullet, on a page written new.",
	} {
		if !strings.Contains(spec, want) {
			t.Errorf("docs/specs/user-docs.md does not have %q", want)
		}
	}
}

// The brand's example for the README and the index says what the tutorial
// needs, as both of them do.
func TestTheBrandsExampleSaysTheTutorialNeedsDockerAndGit(t *testing.T) {
	brand := readDoc(t, "docs/agents/brand.md")
	if strings.Contains(brand, "nothing but Docker") || !strings.Contains(brand, "and needs Docker and Git.\"") {
		t.Errorf("docs/agents/brand.md: the example for the README and the docs index does not say the tutorial needs Docker and Git")
	}
	for _, page := range []string{"README.md", "docs/README.md"} {
		if text := readDoc(t, page); strings.Contains(text, "nothing but Docker") || !strings.Contains(text, "and needs Docker, Git") {
			t.Errorf("%s does not say the tutorial needs Docker and Git", page)
		}
	}
}

// The ticket template of the spec-tickets skill names the docs pages, which
// took the place of the guides, and has a ticket that changes what scoot does
// name the pages it changes (the spec's section 12).
func TestTheTicketTemplateNamesTheDocsPages(t *testing.T) {
	const skill = ".claude/skills/spec-tickets/SKILL.md"
	text := readDoc(t, skill)
	start := strings.Index(text, "```markdown")
	end := strings.LastIndex(text, "```")
	if start < 0 || end <= start {
		t.Fatalf("%s: no ticket template found", skill)
	}
	template := text[start:end]
	for n, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "guide") {
			t.Errorf("%s:%d still names a guide: %s", skill, n+1, line)
		}
	}
	for _, want := range []string{
		"`docs/how-to`", "`docs/reference`", "`docs/reference/what-is-tested.md`",
		"For a ticket that changes what scoot does: it names the docs pages it changes",
	} {
		if !strings.Contains(template, want) {
			t.Errorf("%s: the ticket template does not have %q", skill, want)
		}
	}
}

// The tutorial's line for a container name already in use was run on 30
// December 2026, so its row no longer lists it as not run.
func TestTheTutorialsRowSaysItsRemovalLineWasRun(t *testing.T) {
	var row string
	for _, line := range strings.Split(readDoc(t, whatIsTestedPage), "\n") {
		if strings.HasPrefix(line, "| [Load your first CSV file](../tutorials/load-your-first-csv-file.md) |") {
			row = line
		}
	}
	if row == "" {
		t.Fatalf("%s: the tutorial's row was not found", whatIsTestedPage)
	}
	ran, notRun, found := strings.Cut(row, "Not run:")
	if !found {
		t.Fatalf("%s: the tutorial's row does not say what was not run", whatIsTestedPage)
	}
	if strings.Contains(notRun, "docker rm") {
		t.Errorf("%s: the tutorial's row lists the page's `docker rm -f` as not run, and it was run", whatIsTestedPage)
	}
	if !strings.Contains(ran, "`docker rm -f scoot-tutorial-sql`") || !strings.Contains(ran, "30 December 2026") {
		t.Errorf("%s: the tutorial's row does not say that the page's `docker rm -f scoot-tutorial-sql` was run on 30 December 2026", whatIsTestedPage)
	}
}
