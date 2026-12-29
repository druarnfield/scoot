package internal_test

// The move of the authoring guide (ticket #474). Its sections went to pages
// of their own, and a link to one of them, from any document of the repo,
// follows it there. The tests of user_docs_test.go hold the links of the
// pages, the index, the README and the guides; this one holds the documents
// they do not read: the maintainers' documents, the ADRs, the specs and the
// agents' documents.

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// linksInto are the problems of a document's links that point into one of the
// places given: a guide or a folder of pages.
func linksInto(root, page, text string, places ...string) []string {
	var problems []string
	for _, problem := range docLinkProblems(root, page, text) {
		for _, place := range places {
			if strings.Contains(problem, place) {
				problems = append(problems, problem)
				break
			}
		}
	}
	return problems
}

func TestDocsLinksIntoRuleFindsALinkToAHeadingThatMoved(t *testing.T) {
	const page = "docs/maintainers/measured.md"
	for _, c := range []struct {
		name, text string
		problems   int
	}{
		{"the guide itself", "[the guide](../authoring.md)", 0},
		{"a heading the guide has", "[files](../authoring.md#files)", 0},
		{"a heading that moved", "[merge](../authoring.md#merge-by-key)", 1},
		{"the page it moved to", "[merge](../reference/merge.md#merge-by-key)", 0},
		{"a heading the page lacks", "[merge](../reference/merge.md#merge-by-keys)", 1},
		{"a page that is not there", "[merge](../reference/merging.md)", 1},
		{"a link that does not land elsewhere", "[gone](gone.md)", 0},
	} {
		if got := linksInto("..", page, c.text, "docs/authoring.md", "docs/reference/"); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

// Every link of a document under docs/ to the authoring guide or to a page of
// the four folders lands, on the heading it names.
func TestDocsLinksToMovedSectionsLand(t *testing.T) {
	places := append([]string{movedFrom}, modeFolders...)
	for n, folder := range places[1:] {
		places[n+1] = folder + "/"
	}
	read := 0
	err := filepath.WalkDir(filepath.Join("..", "docs"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		rel, _ := filepath.Rel("..", path)
		page := filepath.ToSlash(rel)
		read++
		for _, problem := range linksInto("..", page, readDoc(t, page), places...) {
			t.Error(problem)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if read < 40 {
		t.Errorf("the walk of docs/ read %d documents: it has not found the ADRs, the specs and the maintainers' documents", read)
	}
}
