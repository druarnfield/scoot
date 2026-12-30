package internal_test

// Three faults the run of the user docs spec (#458) saw and left (#501): the
// path of the encrypted workbook, no rule for the project's name, and a
// count of the spec's tickets.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The dataset's script writes the workbook under workbooks/, so no page under
// docs sends a reader to another folder for it.
func TestDocsNameTheEncryptedWorkbookWhereTheDatasetWritesIt(t *testing.T) {
	read := 0
	err := filepath.WalkDir("../docs", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		read++
		if strings.Contains(string(text), "people/pay-rates.xlsx") {
			t.Errorf("%s names people/pay-rates.xlsx, and the dataset's script writes workbooks/pay-rates.xlsx", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if read == 0 {
		t.Fatal("no page under docs was read")
	}
	pageHas(t, encryptedWorkbookPage, "",
		"`workbooks/pay-rates.xlsx`",
		`"$SALES_SHARE_ROOT/workbooks/pay-rates.xlsx"`,
		"files: workbooks/pay-rates.xlsx")
}

// The project file's page says what validate refuses of name and what scoot
// does with it. 128 is the width of the records' project column, in UTF-16
// code units, and a longer name is refused before anything runs.
func TestTheProjectFilePageHasTheRuleOfName(t *testing.T) {
	pageHas(t, "docs/reference/project-file.md", "## The project's name",
		"`validate` refuses a project file without it",
		"an empty one",
		"at most 128 characters",
		"as SQL Server counts them",
		"`validate` refuses a longer name",
		"`invalid_project`",
		"`target_not_managed`")
}

// The build order stays as the six parts that were agreed, and says as how
// many tickets the spec was built.
func TestTheUserDocsSpecSaysAsHowManyTicketsItWasBuilt(t *testing.T) {
	section := docSection(t, "docs/specs/user-docs.md", "### 12. The build order")
	for _, gone := range []string{"Six tickets", "They are made with"} {
		if strings.Contains(section, gone) {
			t.Errorf("section 12 still says %q", gone)
		}
	}
	for _, want := range []string{"fourteen tickets", "#473", "#474", "#475", "#476", "#477", "#478", "#479", "#480", "#481", "#482", "#483", "#484", "#485", "#486"} {
		if !strings.Contains(section, want) {
			t.Errorf("section 12 does not have %q", want)
		}
	}
}
