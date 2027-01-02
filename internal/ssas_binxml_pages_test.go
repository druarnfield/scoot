package internal_test

// What the maintainers' pages say of the binary XML decoder (the SSAS
// reader spec #581, stage 3), held to the decoder's code.

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The decoder's refusals by design and its four limits are entries of the
// departures page, in the decoder's own words and figures.
func TestTheDeparturesPageHasTheDecodersRefusals(t *testing.T) {
	t.Parallel()
	scanner := readDoc(t, "internal/xmla/binxml/scan.go")
	for _, in := range []string{
		`"DOCTYPEDECL-TOKEN: a document type declaration is not read"`,
		`"NEST-TOKEN: a nested document is not read"`,
		`"EXTN-TOKEN: an extension is not read"`,
		"maxNameBytes = 1 << 20\n",
		"maxDepth = 256\n",
		"maxNames = 1 << 16\n",
		"maxNamesBytes = 16 << 20\n",
		`"%s is not well-formed UTF-16: a surrogate without its pair"`,
		`"a namespace declaration's value is an %s: it is an SQL-NVARCHAR, an SQL-NCHAR or an SQL-NTEXT"`,
		`"version %d: a document is of version 1 or 2"`,
	} {
		if !strings.Contains(scanner, in) {
			t.Errorf("the decoder no longer has %s: the departures page gives it", in)
		}
	}
	pageHas(t, departuresPage, "## Refused by design",
		"### A document type declaration", "[MS-BINXML] section 2.1.3", "\"a document type declaration is not read\"",
		"### A nested document", "[MS-BINXML] section 2.1.9", "\"a nested document is not read\"",
		"### An extension, in a reply's rows", "[MS-BINXML] section 2.1.10", "\"an extension is not read\"", "`Reader.RefuseExtensions`",
		"none is in the 185 binary replies", "`TestAReaderToldToRefusesAnExtension`", "`TestAnExtensionTokenAmongTheRowsIsRefusedByName`",
		"### An unpaired surrogate, a namespace declaration's value of another type, and version 0",
		"[MS-BINXML] section 2.3.8", "section 2.1.7", "section 2.1.1",
		"\"is not well-formed UTF-16: a surrogate without its pair\"",
		"\"a namespace declaration's value is an SQL-INT: it is an SQL-NVARCHAR, an SQL-NCHAR or an SQL-NTEXT\"",
		"\"version 0: a document is of version 1 or 2\"",
		"### A name of more than 1 MiB, more than 65,536 names, more than 16 MiB of names, and elements more than 256 deep",
		"524,288 UTF-16 code units", "inside 256 open ones",
		"The definition after 65,536 names and qnames, counted together", "would take the names past 16 MiB together", "between two flushes",
		"bounded in number and in size", "A flush empties both tables, and the decoder keeps none of the old names",
		"A value is not a name and has no bound", "where the text reader bounds it with the rest of its tag")
	tests := readDoc(t, "internal/xmla/binxml/decode_test.go") + readDoc(t, "internal/xmla/binxml/limits_test.go")
	for _, name := range []string{
		"TestWhatIsRefusedOnPurpose", "TestSQLFloatIs8BytesAndSQLRealIs4", "TestANameIsBoundedAt1MiB", "TestNestingIsBounded",
		"TestTheNamesOfADocumentAreBoundedAt65536", "TestTheNamesOfADocumentAreBoundedAt16MiBTogether", "TestAFlushKeepsNoNameReachable",
		"TestAValueThatBreaksARuleIsRefused", "TestNamespaces", "TestTheHeader",
	} {
		if !strings.Contains(tests, "func "+name+"(") {
			t.Errorf("the decoder has no test %s: the departures page names it", name)
		}
		pageHas(t, departuresPage, "", "`"+name+"`")
	}
	for file, name := range map[string]string{
		"internal/xmla/binxml/reader_test.go":  "TestAReaderToldToRefusesAnExtension",
		"internal/xmla/binary_refused_test.go": "TestAnExtensionTokenAmongTheRowsIsRefusedByName",
	} {
		if !strings.Contains(readDoc(t, file), "func "+name+"(") {
			t.Errorf("%s has no test %s: the departures page names it", file, name)
		}
	}
	if !strings.Contains(readDoc(t, "internal/xmla/binxml/fuzz_test.go"), "func FuzzDecode(") {
		t.Error("the decoder has no fuzz target FuzzDecode: the testing page gives the command that runs it")
	}
	pageHas(t, testingPage, "", "-fuzz '^FuzzDecode$'", "./internal/xmla/binxml")
}

// What the two pages say of the documents' cases and of the fake's binary
// replies is no more than a test shows: each test and case they name is
// there, and what was said too strongly is not said again.
func TestThePagesSayWhatHoldsTheDecoder(t *testing.T) {
	t.Parallel()
	decoder := readDoc(t, "internal/xmla/binxml/fake_server_test.go") + readDoc(t, "internal/xmla/binxml/documents_test.go")
	realReplies := readDoc(t, "internal/xmla/binxml/real_replies_test.go")
	writer := readDoc(t, "internal/xmla/xmlatest/binary_test.go")
	for _, c := range []struct{ page, name, tests string }{
		{departuresPage, "TestEachReplyOfTheFakeServerIsReadAsItsTextTwin", decoder},
		{departuresPage, "TestARealReplyIsReadAsItsTextTwin", realReplies},
		{testingPage, "TestTheDecoderReadsTheDocumentsCases", decoder},
		{testingPage, "TestARealReplyIsReadAsItsTextTwin", realReplies},
		{testingPage, "TestABinaryReplyIsTheServersByteForByte", writer},
		{testingPage, "TestABinaryReplyHasTheLengthTheServerSent", writer},
		{testingPage, "TestADocumentIsWrittenInTheGrammarsTokens", writer},
		{testingPage, "TestAValueIsWrittenInItsTypesBytes", writer},
	} {
		if !strings.Contains(c.tests, "func "+c.name+"(") {
			t.Errorf("there is no test %s: %s names it", c.name, c.page)
		}
		pageHas(t, c.page, "", "`"+c.name+"`")
	}
	for _, name := range []string{"ssas-message", "nested-100-deep", "sql-nvarchar-lone-high-surrogate", "declaration-value-sql-int", "version-0"} {
		readDoc(t, "internal/xmla/testdata/documents/binxml/"+name+".json")
		pageHas(t, departuresPage, "", "`"+name+"`")
	}
	pageLacks(t, departuresPage, "the decoder's are made from [MS-BINXML], which", "- **What the server sends.** None.", "- **What the server sends.** None,")
	pageLacks(t, testingPage, "gives the binary one SSAS would send for it", "reads every reply of the fake back", "and a name declared late")
	// The captures of #572 are 96 in all, and the decoder has read them.
	pageLacks(t, departuresPage, "96 statements in both server modes", "reads no reply of a real server")
	pageLacks(t, testingPage, "held to real SSAS by length alone", "for twelve replies", "by the same rule: it fails when the folder is there")
	pageHas(t, testingPage, "### Compression: the recorded blocks and the documents' cases", "fails when no case ran or the folder is not there")
	// The cases rest on the decoder's interface too.
	for _, page := range []string{departuresPage, testingPage} {
		pageLacks(t, page, "from the documents alone", "from Microsoft's documents alone")
		pageHas(t, page, "", "documents and, for the binary XML decoder, the decoder's interface")
	}
	// The real replies are counted from their folder.
	replies, err := filepath.Glob("../internal/xmla/testdata/binary/*.binxml")
	if err != nil || len(replies) == 0 {
		t.Fatalf("the real binary replies are not where this test reads them: %v", err)
	}
	pageHas(t, departuresPage, "", strconv.Itoa(len(replies))+" of them are in `internal/xmla/testdata/binary/`")
	pageHas(t, testingPage, "### Compression: the recorded blocks and the documents' cases", "the "+strconv.Itoa(len(replies))+" real replies of `internal/xmla/testdata/binary/`")
	pageHas(t, testingPage, "### The recorded fixtures", "`internal/xmla/testdata/binary/`", "`internal/xmla/binxml/real_replies_test.go`", "records them again")
}

// The spec's sections 5 and 6 have what the captures showed and what the
// owner ruled of the decoder on 2 January 2027.
func TestTheSSASReaderSpecHasTheRulingsOnTheDecoder(t *testing.T) {
	t.Parallel()
	const reader = "### 5. The binary reader"
	pageHas(t, ssasReaderSpec, reader,
		"The reader of a reply's rows also refuses an extension token by name",
		"96 statements, 47 on Multidimensional and 49 on Tabular", "No reply of nine columns was seen",
		"at byte 4,507,730 of that reply's 4,507,750",
		"A name is bounded at 1 MiB", "at most 65,536 names and qnames together between two flushes", "at most 16 MiB together", "at most 256 deep",
		"A value has no bound: an element's text has none in text either, and an attribute's value has none here, where the text reader bounds it with its tag")
	pageHas(t, ssasReaderSpec, "### 6. Values: what both readers hand on",
		"A string with an unpaired surrogate is refused by the binary reader, and what the text reader does with one is **not established**",
		"| A string with a character XML cannot carry | The binary reader reads it. The text reader goes on refusing the cell. **The first allowed difference.** But for an unpaired surrogate: the binary reader refuses it, and what the text reader does with one is **not established** |")
	pageLacks(t, ssasReaderSpec, "96 statements in both modes", "no name was read from a capture", "a definition at byte 4,507,736", "Nesting is bounded. ",
		"A value has no bound, as in text", "**The first allowed difference** |")

	// The spec says for which numbers of columns the names were read. Those
	// of the replies that are kept are among them, and each name is as wide
	// as the number of columns.
	list := regexp.MustCompile(`The names were read from captures for ([0-9, ]+) and ([0-9]+) columns`).FindStringSubmatch(docSection(t, ssasReaderSpec, reader))
	if list == nil {
		t.Fatal("the spec does not say for which numbers of columns the names were read")
	}
	said := map[int]bool{}
	for _, n := range append(strings.Split(list[1], ", "), list[2]) {
		columns, err := strconv.Atoi(n)
		if err != nil {
			t.Fatal(err)
		}
		said[columns] = true
	}
	if said[9] {
		t.Error("the spec says that the names of nine columns were read")
	}
	files, err := filepath.Glob("../internal/xmla/testdata/binary/*.binxml")
	if err != nil {
		t.Fatal(err)
	}
	held := 0
	// A definition is NAMEDEF-TOKEN, the name's length and its UTF-16.
	column := regexp.MustCompile(`\xF0[\x02-\x04]C\x00((?:[0-9]\x00)+)`)
	for _, file := range files {
		reply, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, m := range column.FindAllStringSubmatch(latin1(reply), -1) {
			names[strings.ReplaceAll(m[1], "\x00", "")] = true
		}
		if len(names) == 0 { // a fault
			continue
		}
		held++
		if !said[len(names)] {
			t.Errorf("%s has %d columns, and the spec does not say that the names of as many were read", file, len(names))
		}
		for name := range names {
			if len(name) != len(strconv.Itoa(len(names))) {
				t.Errorf("%s has %d columns and one of them is C%s", file, len(names), name)
			}
		}
	}
	if held < 10 {
		t.Errorf("the columns of %d real replies were read, want at least 10: this test does not find the names", held)
	}
}

// latin1 is bytes as text, one character to a byte, so that a pattern can
// name a byte.
func latin1(b []byte) string {
	runes := make([]rune, len(b))
	for i, c := range b {
		runes[i] = rune(c)
	}
	return string(runes)
}

// The file handed to the cases' author names every kind of limit the decoder
// has, and the one figure a case must keep under.
func TestTheDecodersInterfaceNamesItsLimits(t *testing.T) {
	t.Parallel()
	comment, _, found := strings.Cut(readDoc(t, "internal/xmla/binxml/binxml.go"), "\npackage binxml\n")
	_, limits, said := strings.Cut(comment, "Section 2 lets a parser set limits.")
	if !found || !said {
		t.Fatal("the comment of binxml.go does not say that a parser sets limits")
	}
	holds(t, "the limits of binxml.go", strings.Join(strings.Fields(strings.ReplaceAll(limits, "//", " ")), " "),
		"the bound is not under 100", "how long a name is", "how many names are defined", "their size together")
}

// The notes on the pin test name every folder that it passes over.
func TestTheBuildNotesSayWhatThePinTestPassesOver(t *testing.T) {
	t.Parallel()
	const notes = "docs/maintainers/step-1-build-notes.md"
	var line string
	for l := range strings.SplitSeq(readDoc(t, notes), "\n") {
		if strings.HasPrefix(l, "- `internal/pins_test.go` fails") {
			line = l
		}
	}
	skipped := regexp.MustCompile(`strings\.HasPrefix\(rel, "([a-z_]+/)"\)`).FindAllStringSubmatch(readDoc(t, "internal/pins_test.go"), -1)
	if line == "" || len(skipped) < 3 {
		t.Fatalf("the note on the pin test, or the %d folders it passes over, are not where this test reads them", len(skipped))
	}
	for _, m := range append(skipped, []string{"", "testdata/"}) {
		if !strings.Contains(line, "`"+m[1]+"`") {
			t.Errorf("%s does not say that the pin test passes over %s", notes, m[1])
		}
	}
}
