package internal_test

// What the maintainers' pages say of the binary XML decoder (the SSAS
// reader spec #581, stage 3), held to the decoder's code.

import (
	"strings"
	"testing"
)

// The decoder's two refusals by design and its two limits are entries of
// the departures page, in the decoder's own words and figures.
func TestTheDeparturesPageHasTheDecodersRefusals(t *testing.T) {
	t.Parallel()
	scanner := readDoc(t, "internal/xmla/binxml/scan.go")
	for _, in := range []string{
		`"DOCTYPEDECL-TOKEN: a document type declaration is not read"`,
		`"NEST-TOKEN: a nested document is not read"`,
		"maxNameBytes = 1 << 20\n",
		"maxDepth = 256\n",
	} {
		if !strings.Contains(scanner, in) {
			t.Errorf("the decoder no longer has %s: the departures page gives it", in)
		}
	}
	pageHas(t, departuresPage, "## Refused by design",
		"### A document type declaration", "[MS-BINXML] section 2.1.3", "\"a document type declaration is not read\"",
		"### A nested document", "[MS-BINXML] section 2.1.9", "\"a nested document is not read\"",
		"### A name of more than 1 MiB, and elements more than 256 deep", "524,288 UTF-16 code units", "inside 256 open ones",
		"A value is not a name and has no bound")
	tests := readDoc(t, "internal/xmla/binxml/decode_test.go") + readDoc(t, "internal/xmla/binxml/limits_test.go")
	for _, name := range []string{"TestWhatIsRefusedOnPurpose", "TestSQLFloatIs8BytesAndSQLRealIs4", "TestANameIsBoundedAt1MiB", "TestNestingIsBounded"} {
		if !strings.Contains(tests, "func "+name+"(") {
			t.Errorf("the decoder has no test %s: the departures page names it", name)
		}
		pageHas(t, departuresPage, "", "`"+name+"`")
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
	writer := readDoc(t, "internal/xmla/xmlatest/binary_test.go")
	for _, c := range []struct{ page, name, tests string }{
		{departuresPage, "TestEachReplyOfTheFakeServerIsReadAsItsTextTwin", decoder},
		{testingPage, "TestTheDecoderReadsTheDocumentsCases", decoder},
		{testingPage, "TestABinaryReplyHasTheLengthTheServerSent", writer},
		{testingPage, "TestADocumentIsWrittenInTheGrammarsTokens", writer},
		{testingPage, "TestAValueIsWrittenInItsTypesBytes", writer},
	} {
		if !strings.Contains(c.tests, "func "+c.name+"(") {
			t.Errorf("there is no test %s: %s names it", c.name, c.page)
		}
		pageHas(t, c.page, "", "`"+c.name+"`")
	}
	for _, name := range []string{"ssas-message", "nested-100-deep"} {
		readDoc(t, "internal/xmla/testdata/documents/binxml/"+name+".json")
		pageHas(t, departuresPage, "", "`"+name+"`")
	}
	pageLacks(t, departuresPage, "the decoder's are made from [MS-BINXML], which", "- **What the server sends.** None.", "- **What the server sends.** None,")
	pageLacks(t, testingPage, "gives the binary one SSAS would send for it", "reads every reply of the fake back", "and a name declared late")
}
