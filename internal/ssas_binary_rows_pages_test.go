package internal_test

// What the operating page of an SSAS source says of a binary XML reply (the
// SSAS reader spec #581, stage 4), each sentence held to the client's and
// the decoder's words.

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The page quotes the refusal of a type pair as the client words it, for a
// declared column and for one that declares no type.
func TestTheOperatingPageHasTheRefusalOfATypePair(t *testing.T) {
	t.Parallel()
	refusal := func(declared string, sent xmlatest.BinaryType) string {
		field := xmlatest.Field{Name: "Sales[Amount]", Type: declared}
		name := xmlatest.ElementName(field.Name)
		srv := xmlatest.Start(t, xmlatest.Options{BinaryReplies: xmlatest.BinaryOptions{
			SendAs: func(string, int) xmlatest.BinaryType { return sent },
		}})
		srv.Reply("EVALUATE t", xmlatest.Rowset([]xmlatest.Field{field}, "<"+name+">7</"+name+">"))
		conn, err := xmla.Open(context.Background(), xmla.Config{
			Host: srv.Host(), Port: srv.Port(), Database: "Sales",
			User: xmlatest.User, Domain: xmlatest.Domain, Password: xmlatest.Password,
		})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		rows, err := conn.QueryAs(context.Background(), "EVALUATE t", xmla.Binary)
		if err != nil {
			t.Fatal(err)
		}
		if rows.Next() || rows.Err() == nil {
			t.Fatal("the cell was read")
		}
		words, found := strings.CutPrefix(rows.Err().Error(), "xmla: ")
		if !found {
			t.Fatalf("the refusal does not begin as this test reads it: %v", rows.Err())
		}
		return words
	}
	pageHas(t, operatingSSAS, "", "\""+refusal("xsd:long", xmlatest.SQLInt)+"\"")
	// An SQL-TINYINT is a type no cell of an undeclared column is read from.
	declared, undeclared := refusal("xsd:unsignedLong", xmlatest.SQLTinyInt), refusal("", xmlatest.SQLTinyInt)
	if strings.Replace(undeclared, "declares no type", "is declared `xsd:unsignedLong`", 1) != declared {
		t.Errorf("a column that declares no type is not refused with \"declares no type\" in place of \"is declared\": %s", undeclared)
	}
	pageHas(t, operatingSSAS, "", "\"declares no type\" in place of \"is declared\"", "is not read again as text by itself")
}

// The page has the words of a reply the decoder refuses, its bound and the
// four limits, each as the client and the decoder have them.
func TestTheOperatingPageHasTheRefusalsOfABinaryReply(t *testing.T) {
	t.Parallel()
	rows := readDoc(t, "internal/xmla/binrows.go")
	for _, words := range []string{"the server's binary XML is not read", "the reply ends before its document is closed"} {
		if !strings.Contains(rows, `"`+words) {
			t.Errorf("the binary row reader no longer says %q: the page quotes it", words)
		}
		pageHas(t, operatingSSAS, "", "\""+words+"\"")
	}
	decoder := readDoc(t, "internal/xmla/binxml/binxml.go") + readDoc(t, "internal/xmla/binxml/scan.go") + readDoc(t, "internal/xmla/binxml/scanner_refusals_test.go")
	for _, in := range []string{
		`"binary XML, byte %d: %s"`, "is not well-formed UTF-16: a surrogate without its pair",
		"const maxReasonBytes = 512\n", "const quotedPrefixRunes = 32\n",
		"maxNameBytes = 1 << 20\n", "maxDepth = 256\n", "maxNames = 1 << 16\n", "maxNamesBytes = 16 << 20\n",
		`"EXTN-TOKEN: an extension is not read"`,
	} {
		if !strings.Contains(decoder, in) {
			t.Errorf("the decoder no longer has %q: the page gives it", in)
		}
	}
	pageHas(t, operatingSSAS, "",
		"a binary XML reply is written as its bytes, not as text",
		"For a trace that a person can read, set `response_encoding: text` on the source",
		"\"binary XML, byte N:\"", "\"is not well-formed UTF-16: a surrogate without its pair\"",
		"at most 512 bytes", "the first 32 characters at most",
		"\"EXTN-TOKEN: an extension is not read\"", "SSAS was never seen to send one",
		"more than 1 MiB", "more than 65,536 names", "more than 16 MiB together", "more than 256 deep",
		"The first thing to try for a reply that scoot refuses is `response_encoding: text` on the source",
		"Whether that reader reads a string with half a surrogate pair was not tried")
	if !strings.Contains(rows, "b.in.RefuseExtensions = true\n") {
		t.Error("the binary row reader no longer has its decoder refuse an extension: the page says it is refused")
	}
	if !regexp.MustCompile(`Type\s+==\s+typeBinaryXML|case typeBinaryXML:`).MatchString(readDoc(t, "internal/xmla/xmla.go")) {
		t.Error("the client no longer chooses the binary reader by a reply's TYPE: the page says a reply is read as what it says it is")
	}
}
