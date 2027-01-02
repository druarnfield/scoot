package xmla_test

// How a row and a cell are known among a reply's elements, in both
// encodings (the SSAS reader spec #581, section 5: a caller cannot tell
// which reader it has). The text reader knows each by its name as written,
// so an element with a prefix is neither; an element that only declares
// another default namespace is written under the same name, and is read.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func TestARowAndACellAreKnownByTheSameNamesInBothEncodings(t *testing.T) {
	fields := []xmlatest.Field{{Name: "t[n]", Type: "xsd:long"}, {Name: "t[s]", Type: "xsd:string"}}
	n, s := xmlatest.ElementName("t[n]"), xmlatest.ElementName("t[s]")
	good := "<" + n + ">1</" + n + "><" + s + ">one</" + s + ">"
	reply := func(second string) string {
		doc := xmlatest.Rowset(fields, good, "SECOND")
		return strings.Replace(doc, "<row>SECOND</row>", second, 1)
	}
	for what, c := range map[string]struct {
		second string
		fails  string // what both reads fail with, or empty when both read the row
		// inBinary is what the binary read fails with, where the words
		// cannot be the text read's: a binary reply writes a cell's element
		// as its column's number, so that is the name there is to give.
		inBinary string
	}{
		"a row under a prefix of another namespace": {
			`<x:row xmlns:x="urn:other">` + good + `</x:row>`,
			"an element, x:row, follows the rows; only rows are read", "",
		},
		"a row under a prefix of the rowset's namespace": {
			`<x:row xmlns:x="urn:schemas-microsoft-com:xml-analysis:rowset">` + good + `</x:row>`,
			"an element, x:row, follows the rows; only rows are read", "",
		},
		"a cell under a prefix of another namespace": {
			`<row><` + n + `>2</` + n + `><x:` + s + ` xmlns:x="urn:other">two</x:` + s + `></row>`,
			"row 2 holds an element, x:" + s + ", that the schema block does not declare",
			"row 2 holds an element, x:C1, that the schema block does not declare",
		},
		"a row that declares another default namespace": {
			`<row xmlns="urn:other">` + good + `</row>`, "", "",
		},
		"a cell that declares another default namespace": {
			`<row><` + n + `>2</` + n + `><` + s + ` xmlns="urn:other">two</` + s + `></row>`, "", "",
		},
	} {
		t.Run(what, func(t *testing.T) {
			text, binary := inBoth(t, reply(c.second), xmlatest.BinaryOptions{})
			if c.inBinary == "" {
				sameRead(t, text, binary)
			}
			if c.fails == "" {
				if text.err != nil || len(text.rows) != 2 {
					t.Fatalf("the text read gave %d rows and %v, want both rows", len(text.rows), text.err)
				}
				return
			}
			for i, got := range []readOf{text, binary} {
				words := c.fails
				if i == 1 && c.inBinary != "" {
					words = c.inBinary
				}
				var e *xmla.Error
				if !errors.As(got.err, &e) || e.Kind != xmla.Response || e.Error() != "xmla: "+words {
					t.Errorf("read %d ended with %v, want the Response error %q", i, got.err, words)
				}
				if !reflect.DeepEqual(got.columns, text.columns) {
					t.Errorf("read %d gave the columns %+v", i, got.columns)
				}
				wantRows(t, got.rows, [][]xmla.Value{{integer(1), {Kind: xmla.String, Str: "one"}}})
			}
		})
	}
}
