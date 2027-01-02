package xmlatest

// A workload's binary reply where the bytes of a declaration look like a
// token. It is in the package, since only here can a test make a workload's
// columns.

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/binxml"
)

// The rows of a workload are repeated, and the declaration of the name "row"
// is not: it goes with the head. With so many columns that name's number is
// 248, whose first byte is 0xF8, the byte an element begins with.
func TestAWorkloadsRowsBeginAtTheFirstRowsElement(t *testing.T) {
	const columns = 211
	w := Workload{Name: "many columns"}
	for i := range columns {
		w.columns = append(w.columns, column{fmt.Sprintf("[c%d]", i), "xsd:long", 0, integer(1, 9)})
	}
	document := w.Document(1, blockRows+2)
	var text, got bytes.Buffer
	if err := document.Write(&text); err != nil {
		t.Fatal(err)
	}
	want, err := Binary(text.String(), BinaryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// "row" and the definition of its qname, without a prefix, then the element.
	if !strings.Contains(string(want), "r\x00o\x00w\x00\xEF\x0A\x00\xF8\x01\xF8") {
		at := strings.Index(string(want), "\xF0\x03r\x00o\x00w\x00")
		t.Fatalf("with %d columns the number of the name row does not hold the byte 0xF8: % X", columns, want[at:at+16])
	}

	twin, err := document.Binary()
	if err != nil {
		t.Fatal(err)
	}
	if err := twin.Write(&got); err != nil {
		t.Fatal(err)
	}
	wantTree, err := binxml.Decode(want)
	if err != nil {
		t.Fatal(err)
	}
	gotTree, err := binxml.Decode(got.Bytes())
	if err != nil {
		t.Fatalf("the workload's binary reply is not read: %v", err)
	}
	if !reflect.DeepEqual(gotTree, wantTree) {
		t.Error("the workload's binary reply is another tree than its text's")
	}
}

// A document whose rows the writer does not take for rows has no place to
// part at.
func TestADocumentWithoutARowsElementHasNoBinaryTwin(t *testing.T) {
	d := Document{head: "<a>", block: []byte("<row></row>"), ends: []int{11}, tail: "</a>", rows: 2}
	if _, err := d.Binary(); err == nil || !strings.Contains(err.Error(), "no row") {
		t.Errorf("Binary: %v, want an error that says there is no row", err)
	}
}
