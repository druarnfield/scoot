package internal_test

// The five how-to pages of data files (ticket #481 of spec #458): what a test
// can hold of the rules of a how-to page, for these pages only. The tests
// that walk the folders hold their links, their examples and their length.

import (
	"regexp"
	"strings"
	"testing"
)

const howToFolder = "docs/how-to/"

// howToPagesOfDataFiles are the five pages, by file name, each with its title.
var howToPagesOfDataFiles = []struct{ file, title string }{
	{"load-a-folder-of-csv-files-each-once.md", "Load a folder of CSV files, each once"},
	{"load-a-workbook.md", "Load a workbook"},
	{"load-an-encrypted-workbook.md", "Load an encrypted workbook"},
	{"read-data-files-from-sftp-ftp-or-s3.md", "Read data files from SFTP, FTP or S3"},
	{"get-past-a-broken-or-changed-data-file.md", "Get past a broken or changed data file"},
}

var (
	stepCode     = regexp.MustCompile("`[^`]*`")
	linkedTarget = regexp.MustCompile(`\]\([^)]*\)`)
	stepStart    = regexp.MustCompile(`^\s*(?:[-*]|\d+\.)\s+`)
	sentenceEnd  = regexp.MustCompile(`[.?!](?:\*\*)?(?:\s|$)`)
)

// docSentences counts the sentences of a paragraph or a step: its code and
// the targets of its links are taken out first, since a file's name and a
// command hold full stops that end nothing.
func docSentences(text string) int {
	text = linkedTarget.ReplaceAllString(stepCode.ReplaceAllString(text, "code"), "]")
	return len(sentenceEnd.FindAllString(strings.TrimSpace(text), -1))
}

// docLongParagraphs are the paragraphs and the steps of a page that are over
// three sentences (spec #458, section 8). A step is an item of a list, with
// the lines that continue it; a table, a heading and a block of code are
// neither.
func docLongParagraphs(text string) []string {
	var long []string
	blocks, isCode := docParagraphs(text)
	for n, block := range blocks {
		if isCode[n] || strings.HasPrefix(block[0], "#") || strings.HasPrefix(block[0], "|") {
			continue
		}
		var parts []string
		for _, line := range block {
			if stepStart.MatchString(line) || len(parts) == 0 {
				parts = append(parts, line)
				continue
			}
			parts[len(parts)-1] += " " + strings.TrimSpace(line)
		}
		for _, part := range parts {
			if docSentences(stepStart.ReplaceAllString(part, "")) > 3 {
				long = append(long, part)
			}
		}
	}
	return long
}

func TestDocsSentenceRuleCountsTheSentencesOfAStep(t *testing.T) {
	for _, c := range []struct {
		name, text string
		long       int
	}{
		{"three sentences", "One. Two. Three.\n", 0},
		{"four sentences", "One. Two. Three. Four.\n", 1},
		{"a file's name and a command", "Copy `a.b.c.csv`. Run `scoot run --select a.b`. See [the page](a.md#b.c). Done? Yes.\n", 1},
		{"a file's name alone", "Copy `a.b.c.csv` to `d.e.f`, as [the page](a.b.md) says.\n", 0},
		{"each step on its own", "1. One. Two.\n2. Three. Four.\n   Five.\n", 0},
		{"a long step", "- One. Two.\n- Three. Four.\n  Five. Six.\n", 1},
		{"a block of code", "```\nOne. Two. Three. Four.\n```\n", 0},
		{"a sentence in bold", "**One.** Two. Three. Four.\n", 1},
	} {
		if got := docLongParagraphs(c.text); len(got) != c.long {
			t.Errorf("%s: %d over three sentences, want %d: %q", c.name, len(got), c.long, got)
		}
	}
}

// Each page is there under the title the spec gives it, opens with one
// sentence that says who it is for, and has no paragraph and no step over
// three sentences.
func TestTheHowToPagesOfDataFilesKeepTheRulesOfAPage(t *testing.T) {
	for _, page := range howToPagesOfDataFiles {
		text := readDoc(t, howToFolder+page.file)
		blocks, _ := docParagraphs(text)
		if len(blocks) < 3 {
			t.Errorf("%s: the page has no text", page.file)
			continue
		}
		if got := blocks[0][0]; got != "# "+page.title {
			t.Errorf("%s: its title is %q, want %q", page.file, got, "# "+page.title)
		}
		opening := strings.Join(blocks[1], " ")
		if !strings.HasPrefix(opening, "For ") || docSentences(opening) != 1 {
			t.Errorf("%s: it opens with %q, and not with one sentence that says who it is for and what it gets them", page.file, opening)
		}
		for _, long := range docLongParagraphs(text) {
			t.Errorf("%s: over three sentences: %q", page.file, long)
		}
	}
}

// refersToAVariable is a value that is a reference to a variable alone.
var refersToAVariable = regexp.MustCompile(`^\{env: [A-Z][A-Z0-9_]*\}$`)

// Every host, login and secret of a whole file on these pages is a reference
// to a variable (spec #458, section 4), and so is the root of a local source:
// the reader's servers go where the writer's stood.
func TestTheHowToPagesOfDataFilesNameNoServerOfTheWriters(t *testing.T) {
	theirs := map[string]bool{"host": true, "user": true, "password": true, "endpoint": true, "access_key_id": true,
		"secret_access_key": true, "session_token": true, "private_key": true, "private_key_passphrase": true}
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
			local := strings.Contains(block.text(), "\ntype: local\n")
			for _, line := range block.lines[1:] {
				key, value, found := strings.Cut(line, ":")
				value = strings.TrimSpace(value)
				if !found || !(theirs[key] || local && key == "root") {
					continue
				}
				if !refersToAVariable.MatchString(value) {
					t.Errorf("%s, %s: %s is %q, and not a reference to a variable", page.file, m[1], key, value)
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
