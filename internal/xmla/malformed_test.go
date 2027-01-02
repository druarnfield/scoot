package xmla_test

// XML that is not well formed is refused, not read past: encoding/xml, the
// tokenizer's oracle (fuzz_test.go), reads none of these.

import (
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func TestTheRowReaderRefusesXMLThatIsNotWellFormed(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		as.textOnly(t, notWellFormed)
		fields := []xmlatest.Field{{Name: "t[s]", Type: "xsd:string"}}
		s := xmlatest.ElementName("t[s]")
		for name, row := range map[string]string{
			"a control character in a cell":          "<" + s + ">a\x01b</" + s + ">",
			"a character XML has no place for":       "<" + s + ">a\uFFFEb</" + s + ">",
			"the end of a CDATA section in a cell":   "<" + s + ">a]]>b</" + s + ">",
			"an attribute with no quotes":            "<" + s + " a=b>x</" + s + ">",
			"an attribute whose name is a number":    "<" + s + " 1='b'>x</" + s + ">",
			"an attribute that holds a tag's start":  "<" + s + " a='<'>x</" + s + ">",
			"an attribute that is not UTF-8":         "<" + s + " a='\xff'>x</" + s + ">",
			"a slash that does not end the tag":      "<" + s + " a='b' / >",
			"a control character in a null cell":     "<" + s + " xsi:nil='true'>\x01</" + s + ">",
			"a row's start tag with a stray word":    "</row><row stray>",
			"a row's start tag with another tag's <": "</row><row <b>",
		} {
			t.Run(name, func(t *testing.T) {
				rows := as.mustQuery(t, xmlatest.Rowset(fields, row))
				for rows.Next() {
				}
				err := rows.Err()
				if err == nil {
					t.Fatal("the rows ended cleanly")
				}
				wantKind(t, err, xmla.Response)
			})
		}
	})
}
