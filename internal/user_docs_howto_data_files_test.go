package internal_test

// The five how-to pages of data files (ticket #481 of spec #458): what is
// particular to these pages. The tests that walk the folders hold the rules
// of a how-to page, the links, the examples and the length.

import (
	"strings"
	"testing"
)

// howToPagesOfDataFiles are the five pages, by file name, each with its title.
var howToPagesOfDataFiles = []struct{ file, title string }{
	{"load-a-folder-of-csv-files-each-once.md", "Load a folder of CSV files, each once"},
	{"load-a-workbook.md", "Load a workbook"},
	{"load-an-encrypted-workbook.md", "Load an encrypted workbook"},
	{"read-data-files-from-sftp-ftp-or-s3.md", "Read data files from SFTP, FTP or S3"},
	{"get-past-a-broken-or-changed-data-file.md", "Get past a broken or changed data file"},
}

// Each page is there under the title the spec gives it.
func TestTheHowToPagesOfDataFilesHaveTheirTitles(t *testing.T) {
	for _, page := range howToPagesOfDataFiles {
		text := readDoc(t, howToFolder+page.file)
		blocks, _ := docParagraphs(text)
		if len(blocks) == 0 || blocks[0][0] != "# "+page.title {
			t.Errorf("%s: its title is not %q", page.file, "# "+page.title)
		}
	}
}

// The root of a local source is a reference to a variable on these pages, as
// every host, login and secret of a how-to page is by the test that walks
// the folder: the reader's folder goes where the writer's stood.
func TestTheHowToPagesOfDataFilesNameNoFolderOfTheWriters(t *testing.T) {
	sources := 0
	for _, page := range howToPagesOfDataFiles {
		for _, block := range docBlocks(readDoc(t, howToFolder+page.file)) {
			if len(block.lines) == 0 {
				continue
			}
			m := wholeFileMark.FindStringSubmatch(block.lines[0])
			if m == nil || !strings.HasPrefix(m[1], "sources/") {
				continue
			}
			sources++
			if !strings.Contains(block.text(), "\ntype: local\n") {
				continue
			}
			for _, line := range block.lines[1:] {
				if value, isRoot := strings.CutPrefix(line, "root:"); isRoot && !docVariable.MatchString(strings.TrimSpace(value)) {
					t.Errorf("%s, %s: root is %q, and not a reference to a variable", page.file, m[1], strings.TrimSpace(value))
				}
			}
		}
	}
	if sources < 5 {
		t.Errorf("the pages show %d source files: the test has not found them", sources)
	}
}

// Each page's row of the "what is tested" page links it and says where it
// was run: the dev machine's containers, and no server of Azure's.
func TestWhatIsTestedSaysWhereTheHowToPagesOfDataFilesWereRun(t *testing.T) {
	const tested = "docs/reference/what-is-tested.md"
	section := docSection(t, tested, "## The how-to pages")
	for _, page := range howToPagesOfDataFiles {
		start := "| [" + page.title + "](../how-to/" + page.file + ") |"
		row := ""
		for _, line := range strings.Split(section, "\n") {
			if strings.HasPrefix(line, start) {
				row = line
			}
		}
		if row == "" {
			t.Errorf("%s: no row starts %q", tested, start)
			continue
		}
		holds(t, tested+", the row of "+page.file, row, "the dev machine's containers", "SQL Server 2019")
		says(t, tested+", the row of "+page.file, row, "not yet run")
	}
}

// The page of remote sources says that Amazon's S3 itself is untested, and
// sends its reader to the page that says what is.
func TestThePageOfRemoteSourcesSaysAmazonsS3IsUntested(t *testing.T) {
	const page = howToFolder + "read-data-files-from-sftp-ftp-or-s3.md"
	text := readDoc(t, page)
	for _, w := range []string{"Amazon's S3", "../reference/what-is-tested.md#what-is-tested-of-file-sources"} {
		if !strings.Contains(text, w) {
			t.Errorf("%s: does not contain %q", page, w)
		}
	}
	holds(t, page, text, "has never read a file")
}

// The anchors that other pages link on the page of scoot files are kept.
func TestThePageOfABrokenFileKeepsTheSectionsOtherPagesLink(t *testing.T) {
	const page = howToFolder + "get-past-a-broken-or-changed-data-file.md"
	text := readDoc(t, page)
	for _, heading := range []string{"## A broken file", "## A changed file", "## A file to load again", "## A target whose list is missing"} {
		if !strings.Contains(text, "\n"+heading+"\n") {
			t.Errorf("%s: has no section %q", page, heading)
		}
	}
}
