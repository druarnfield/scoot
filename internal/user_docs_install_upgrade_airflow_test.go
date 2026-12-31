package internal_test

// The how-to pages for installing scoot, upgrading it and calling it from
// Airflow (ticket #484, spec #458 sections 4 and 8): what is particular to
// these pages, and that the DAG of infra/airflow, which is where the Airflow
// page is run, is the DAG the page shows. The rules of a how-to page are held
// by the test that walks the folder.

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	installPage = "docs/how-to/install-scoot.md"
	upgradePage = "docs/how-to/upgrade-scoot.md"
	airflowPage = "docs/how-to/call-scoot-from-airflow.md"
)

var installUpgradeAirflowPages = []string{installPage, upgradePage, airflowPage}

// No page has a stand-in in angle brackets for the reader to fill in, and
// every connection value of the DAG is a template that reads a Connection.
func TestInstallUpgradeAndAirflowPagesNameNoServerAndNoLogin(t *testing.T) {
	for _, page := range installUpgradeAirflowPages {
		text := readDoc(t, page)
		for _, block := range docBlocks(text) {
			for n, line := range block.lines {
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

// airflowFilesOnTheDevMachine turns a file as the Airflow page shows it into
// the file of infra/airflow: the same text but for what belongs to the dev
// machine and its servers, which are these pairs and nothing else.
var airflowFilesOnTheDevMachine = strings.NewReplacer(
	// The image is a build of the branch, and the project is in the checkout.
	`IMAGE = "ghcr.io/druarnfield/scoot:0.3.1"`, `IMAGE = os.environ["SCOOT_ADVENTURE_WORKS_IMAGE"]`,
	`PROJECT_DIR = "/srv/adventure_works"`, `PROJECT_DIR = os.environ["SCOOT_ADVENTURE_WORKS_PROJECT_DIR"]`,
	"from datetime import datetime\n", "import os\nfrom datetime import datetime\n",
	// The Connections that infra/airflow/write-env.sh makes.
	"conn.adventure_works_warehouse.", "conn.scoot_dev_target.",
	"conn.adventure_works_sqlserver.", "conn.scoot_dev_mssql.",
	"conn.adventure_works_oracle.", "conn.scoot_dev_oracle.",
	// The dev servers: certificates no CA signed, and Oracle Free's service.
	"database: landing_zone\n", "database: landing_zone\n    trust_server_certificate: true\n",
	"database: AdventureWorks2022\n", "database: AdventureWorks2022\ntrust_server_certificate: true\n",
	"service_name: ERPPDB\n", "service_name: FREEPDB1\n",
)

// airflowFileProblems are the ways the files a page shows differ from the
// files that were run, which are given by their paths as the page writes
// them: a file that was run and is not on the page, one on the page that was
// not run, and one whose text is another.
func airflowFileProblems(page string, ran map[string]string) []string {
	var problems []string
	shown := map[string]bool{}
	for _, block := range docBlocks(page) {
		if len(block.lines) == 0 {
			continue
		}
		path, isFile := strings.CutPrefix(block.lines[0], "# ")
		if !isFile || strings.Contains(path, " ") || !(strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".py")) {
			continue
		}
		shown[path] = true
		switch got, held := ran[path]; {
		case !held:
			problems = append(problems, "the page shows "+path+", which was not run")
		case got != airflowFilesOnTheDevMachine.Replace(block.text()):
			problems = append(problems, path+" as it was run is not the page's, with the dev machine's values in:\n"+got)
		}
	}
	paths := make([]string, 0, len(ran))
	for path := range ran {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		if !shown[path] {
			problems = append(problems, "the page does not show "+path+", which was run")
		}
	}
	return problems
}

func TestAirflowFileRuleFindsAFileThatIsNotOnThePage(t *testing.T) {
	source := "# sources/aw_sqlserver.yaml\ntype: sqlserver\ndatabase: AdventureWorks2022\n"
	dag := "# dags/adventure_works.py\nfrom datetime import datetime\n"
	ran := map[string]string{
		"sources/aw_sqlserver.yaml": "# sources/aw_sqlserver.yaml\ntype: sqlserver\ndatabase: AdventureWorks2022\ntrust_server_certificate: true\n",
		"dags/adventure_works.py":   "# dags/adventure_works.py\nimport os\nfrom datetime import datetime\n",
	}
	block := func(lang, text string) string { return "```" + lang + "\n" + text + "```\n\n" }
	for _, c := range []struct {
		name, page string
		problems   int
	}{
		{"the files that were run", block("yaml", source) + block("python", dag), 0},
		{"a file that was run and is not shown", block("yaml", source), 1},
		{"a file that was not run", block("yaml", source) + block("python", dag) + block("yaml", "# pipelines/more.yaml\nsource: aw_sqlserver\n"), 1},
		{"a line changed on the page", block("yaml", source+"port: 1433\n") + block("python", dag), 1},
		{"a fragment and a command are no files", block("yaml", source) + block("python", dag) + block("yaml", "# part of a pipeline file\nstrategy: full\n") + block("sh", "airflow dags list\n"), 0},
	} {
		if got := airflowFileProblems(c.page, ran); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

// The Airflow page was run on the dev machine's Airflow from infra/airflow
// (docs/agents/airflow.md), so what is there is what the page shows: the DAG
// and every file of the project, each on the page.
func TestTheAirflowPagesFilesAreTheOnesThatWereRun(t *testing.T) {
	ran := map[string]string{"dags/adventure_works.py": readDoc(t, "infra/airflow/dags/adventure_works.py")}
	root := filepath.Join("..", "infra", "airflow", "adventure-works")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		ran[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ran) < 6 {
		t.Fatalf("infra/airflow holds %d files of the page's, and the DAG and its project are six or more", len(ran))
	}
	for _, problem := range airflowFileProblems(readDoc(t, airflowPage), ran) {
		t.Errorf("%s: %s", airflowPage, problem)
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
