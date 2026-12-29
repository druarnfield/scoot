package internal_test

// The move of the Files section, the last of the guide for an author (ticket
// #475). The guide is gone, and no file of the repo names it but the specs,
// which give an account of the past.

import (
	"os"
	"path/filepath"
	"testing"
)

// namesOfTheGuide are the ways a file named the guide: its path, and what it
// was called. They are put together here so that this file holds neither.
var namesOfTheGuide = []string{"author" + "ing.md", "author" + "ing guide"}

func TestNoFileNamesTheGuideThatWasMovedButTheSpecs(t *testing.T) {
	found, read := filesThatName(t, "..", namesOfTheGuide)
	for _, f := range found {
		t.Errorf("%s names %q: the guide is moved to the pages of docs/reference, and a link or a mention follows it there", f.file, f.name)
	}
	if read < 200 {
		t.Errorf("the walk read %d files: it has not found the repo", read)
	}
}

// Every page made from the Files section is there: a source file's page is
// held by the schema test, and these are the pages no schema names.
func TestThePagesOfDataFilesAreThere(t *testing.T) {
	for _, page := range []string{
		"docs/reference/data-files.md", "docs/reference/file-patterns.md", "docs/reference/file-columns.md",
		"docs/reference/loaded-files.md", "docs/reference/csv-files.md", "docs/reference/column-values.md",
		"docs/reference/workbooks.md", "docs/reference/previewing-a-data-file.md", "docs/reference/drafting-a-workbook.md",
		"docs/reference/parquet-files.md", "docs/how-to/load-an-encrypted-workbook.md",
	} {
		if _, err := os.Stat(filepath.Join("..", page)); err != nil {
			t.Errorf("there is no %s", page)
		}
	}
}
