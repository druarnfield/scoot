package binxml

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// withRowset is the first reply with the second's rowset after its own.
func withRowset(first, second string) string {
	root := second[strings.Index(second, "<root"):strings.Index(second, "</return>")]
	return strings.Replace(first, "</return>", root+"</return>", 1)
}

// twoRowsets are replies of a rowset each. Both have a column [n], of another
// type in each and in another place, and the second has so many columns that
// its numbers are wider.
func twoRowsets() (first, second string) {
	first = xmlatest.Rowset([]xmlatest.Field{{Name: "[n]", Type: "xsd:long"}, {Name: "[s]", Type: "xsd:string"}},
		aCell("[n]", "", "1")+aCell("[s]", "", "one"))
	fields := []xmlatest.Field{{Name: "[a]", Type: "xsd:boolean"}, {Name: "[n]", Type: "xsd:double"}}
	for _, name := range strings.Fields("[c] [d] [e] [f] [g] [h] [i] [j]") {
		fields = append(fields, xmlatest.Field{Name: name, Type: "xsd:int"})
	}
	second = xmlatest.Rowset(fields, aCell("[a]", "", "true")+aCell("[n]", "", "1.5")+aCell("[j]", "", "7"))
	return first, second
}

// inReturn is the content of a reply's element return, where its rowsets are.
func inReturn(t *testing.T, tree *Document) *[]Node {
	t.Helper()
	nodes := &tree.Content
	for _, local := range []string{"Envelope", "Body", "ExecuteResponse", "return"} {
		e, ok := (*nodes)[len(*nodes)-1].(*Element)
		if !ok || e.Name.Local != local {
			t.Fatalf("the reply has no %s where one is looked for", local)
		}
		nodes = &e.Content
	}
	return nodes
}

// A second rowset's columns are its own: numbered from nought, as wide as its
// own number of columns is, and each of the type its own schema block says.
// So it is read as it is when it is a reply's one rowset.
func TestTheSecondRowsetOfAReplyHasItsOwnColumns(t *testing.T) {
	first, second := twoRowsets()
	tree := twinTree(t, first)
	rowsets := inReturn(t, tree)
	*rowsets = append(*rowsets, *inReturn(t, twinTree(t, second))...)
	if len(*rowsets) != 2 {
		t.Fatalf("the reply has %d rowsets, want 2", len(*rowsets))
	}
	readsAs(t, fakeBinary(t, withRowset(first, second), xmlatest.BinaryOptions{}), written(t, tree))
}

// A name that a test has declared late is counted to from the end of its own
// rowset's schema block, whatever the rowset before it has left undeclared.
func TestTheSecondRowsetsNamesAreDeclaredAfterItsOwnSchemaBlock(t *testing.T) {
	_, second := twoRowsets()
	both := withRowset(xmlatest.Rowset([]xmlatest.Field{{Name: "[n]", Type: "xsd:long"}}), second)
	lastField := strings.Join(strings.Split("[j]", ""), "\x00") + "\x00"
	for after := 1; after < 40; after++ {
		document := string(fakeBinary(t, both, xmlatest.BinaryOptions{DeclareAfter: after}))
		declared := strings.Index(document, "\xF0\x03C\x000\x009\x00")
		if schema := strings.LastIndex(document, lastField); declared < schema {
			t.Errorf("with DeclareAfter %d the name C09 is declared at byte %d, inside the schema block, whose last column is at byte %d", after, declared, schema)
		}
	}
}
