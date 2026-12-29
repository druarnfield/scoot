package internal_test

// The move of the guide for an operator and of the Airflow page, the last of
// the old guides (ticket #476). Both are gone with the document of the project's foundations,
// no file of the repo names them but the specs, which give an account of the
// past, and the index lists every page there is.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// namesOfTheMovedGuides are the ways a file named the guide for an operator,
// the Airflow page and the document of the project's foundations. They are put together here
// so that this file holds none of them.
var namesOfTheMovedGuides = []string{
	"operations" + ".md", "operations" + " guide", "operations" + " docs",
	"docs/" + "airflow.md", "(" + "airflow.md", "project-" + "foundations", "foundations" + " " + "document",
}

func TestNoFileNamesTheGuidesThatWereMovedButTheSpecs(t *testing.T) {
	read := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("..", path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch rel {
			case ".git", ".cache", "third_party", "docs/specs", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if rel == "docs/scoots-records.md" {
			// The records document is a planning paper that this work leaves
			// untouched (spec #458, section 1): it names a page as it was.
			return nil
		}
		switch filepath.Ext(path) {
		case ".md", ".go", ".yaml", ".yml", ".py", ".sh", ".json", ".txt", "":
		default:
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		read++
		text := strings.ToLower(string(data))
		for _, name := range namesOfTheMovedGuides {
			if strings.Contains(text, name) {
				t.Errorf("%s names %q: the guide is moved to the pages of docs/how-to and docs/reference, and a link or a mention follows it there", rel, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if read < 200 {
		t.Errorf("the walk read %d files: it has not found the repo", read)
	}
	for _, gone := range []string{"docs/" + "operations" + ".md", "docs/" + "airflow.md", "docs/project-" + "foundations.md"} {
		if _, err := os.Stat(filepath.Join("..", gone)); !os.IsNotExist(err) {
			t.Errorf("%s is still there (%v)", gone, err)
		}
	}
}

// The step 1 spec is an account of the past in its words, but a path it gives
// leads somewhere: none leads to a guide that is gone.
func TestTheSpecsGiveNoPathToAGuideThatIsGone(t *testing.T) {
	for _, spec := range []string{"docs/specs/step-1-engine-cli.md", fileSourcesSpec} {
		text := readDoc(t, spec)
		for _, path := range []string{"docs/" + "operations" + ".md", "docs/" + "airflow.md", "](../" + "operations" + ".md", "](../" + "airflow.md"} {
			if strings.Contains(text, path) {
				t.Errorf("%s gives the path %q, which is gone", spec, path)
			}
		}
	}
}

// The README sends its reader to the index and to pages that exist. It names
// neither the document of the project's foundations, which is deleted, nor the records
// document, which is a planning paper for maintainers.
func TestTheReadmeNamesNeitherTheFoundationsNorTheRecordsDocument(t *testing.T) {
	readme := strings.ToLower(readDoc(t, "README.md"))
	for _, name := range []string{"foundations", "scoots-records"} {
		if strings.Contains(readme, name) {
			t.Errorf("README.md names %q", name)
		}
	}
}

// The index lists every page there is, once, and has no list of guides.
func TestTheIndexListsEveryPage(t *testing.T) {
	index := readDoc(t, docsIndex)
	pages := modePages(t)
	if len(pages) < 50 {
		t.Errorf("the walk found %d pages: it has not found the folders", len(pages))
	}
	for _, page := range pages {
		link := "](" + strings.TrimPrefix(page, "docs/") + ")"
		if n := strings.Count(index, link); n != 1 {
			t.Errorf("%s links %s %d times, and not once", docsIndex, page, n)
		}
	}
	if strings.Contains(index, "\n## The guides\n") {
		t.Errorf("%s still has the heading \"The guides\"", docsIndex)
	}
}

// The page of what is tested has a row for each of the sixteen how-to pages
// of the spec's section 4, and until a page is run its row says so.
func TestWhatIsTestedHasARowForEachHowToPage(t *testing.T) {
	const page = "docs/reference/what-is-tested.md"
	rows := 0
	for _, line := range strings.Split(docSection(t, page, "## The how-to pages"), "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Page") || strings.HasPrefix(line, "|--") {
			continue
		}
		rows++
		if cells := strings.Split(line, "|"); len(cells) != 4 || strings.TrimSpace(cells[2]) == "" {
			t.Errorf("%s: the row %q does not say whether its page was run", page, line)
		}
	}
	if rows != 16 {
		t.Errorf("%s has %d rows of how-to pages, and the spec names 16", page, rows)
	}
	for _, path := range modePages(t) {
		if name, ok := strings.CutPrefix(path, "docs/how-to/"); ok && !strings.Contains(docSection(t, page, "## The how-to pages"), "](../how-to/"+name+")") {
			t.Errorf("%s has no row for %s", page, path)
		}
	}
}

// Every page made from the guide for an operator and from the Airflow page is
// there.
func TestThePagesOfTheOperationsMoveAreThere(t *testing.T) {
	for _, page := range []string{
		"docs/how-to/install-scoot.md", "docs/how-to/connect-to-a-sql-server-whose-certificate-is-refused.md",
		"docs/how-to/connect-to-oracle-over-tcps.md", "docs/how-to/recover-from-a-failed-run.md",
		"docs/how-to/find-and-load-the-rows-a-merge-missed.md", "docs/how-to/find-out-why-a-pipeline-began-to-fail.md",
		"docs/how-to/get-past-a-broken-or-changed-data-file.md", "docs/how-to/upgrade-scoot.md",
		"docs/how-to/call-scoot-from-airflow.md",
		"docs/reference/variables.md", "docs/reference/run-record.md", "docs/reference/scoots-records.md",
		"docs/reference/what-you-may-rely-on.md", "docs/reference/the-checks-before-a-first-run.md",
		"docs/reference/reread.md", "docs/reference/loaded-files-by-hand.md",
		"docs/reference/the-environments-connections.md", "docs/reference/operating-an-oracle-source.md",
		"docs/reference/operating-a-sqlserver-source.md", "docs/reference/operating-an-ssas-source.md",
		"docs/reference/operating-file-sources.md",
	} {
		if _, err := os.Stat(filepath.Join("..", page)); err != nil {
			t.Errorf("there is no %s", page)
		}
	}
}
