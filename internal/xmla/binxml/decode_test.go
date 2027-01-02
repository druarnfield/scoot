package binxml

// The decoder's own tests: documents written here by hand, byte for byte,
// from [MS-BINXML], with the tree or the refusal the document gives for
// each. The documents' cases (documents_test.go) are another author's; none
// of these is one, and none is ever in testdata/documents.

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"
)

// header is the start of a version 1 document (2.1.1): the signature, the
// version and the encoding.
const header = "DF FF 01 B0 04"

// bin is a document from its parts. A string is bytes in hexadecimal, with
// spaces wherever they help the reader; a []byte is itself.
func bin(t testing.TB, parts ...any) []byte {
	t.Helper()
	var out []byte
	for _, p := range parts {
		switch p := p.(type) {
		case string:
			b, err := hex.DecodeString(strings.Join(strings.Fields(p), ""))
			if err != nil {
				t.Fatalf("%q is not hexadecimal: %v", p, err)
			}
			out = append(out, b...)
		case []byte:
			out = append(out, p...)
		default:
			t.Fatalf("a part of a document is a %T", p)
		}
	}
	return out
}

// mb is a multi-byte integer (2.3.2) in its shortest form.
func mb(n uint64) []byte {
	var out []byte
	for n >= 0x80 {
		out = append(out, byte(n)|0x80)
		n >>= 7
	}
	return append(out, byte(n))
}

// units is a string's UTF-16LE code units, with no length.
func units(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

// td is a textdata (2.3.8): the length in code units, and the units.
func td(s string) []byte {
	return append(mb(uint64(len(utf16.Encode([]rune(s))))), units(s)...)
}

// nameDef is NAMEDEF-TOKEN and a name.
func nameDef(s string) []byte { return append([]byte{0xF0}, td(s)...) }

// reads fails the test unless the document decodes to the tree, which is
// written in the form of the cases' page.
func reads(t *testing.T, document []byte, tree string) {
	t.Helper()
	if r := checkCase(docCase{document, []byte(tree)}, 0, Decode); r.problem != "" {
		t.Errorf("%s\nthe document: % X", r.problem, excerptBytes(document))
	}
}

// refuses fails the test unless the document is refused at the byte, in
// words that hold the phrase.
func refuses(t *testing.T, document []byte, offset int, phrase string) {
	t.Helper()
	tree, err := Decode(document)
	var refused *Error
	switch {
	case err == nil:
		t.Errorf("the document was read, want a refusal at byte %d (%s)\nthe document: % X", offset, phrase, excerptBytes(document))
	case tree != nil:
		t.Errorf("a tree came with the error %v", err)
	case !errors.As(err, &refused):
		t.Errorf("the error is a %T, not an *Error: %v", err, err)
	case refused.Offset != offset || !strings.Contains(refused.Reason, phrase):
		t.Errorf("refused as %q, want byte %d and the words %q\nthe document: % X", err, offset, phrase, excerptBytes(document))
	}
}

func excerptBytes(b []byte) []byte {
	if len(b) > 200 {
		return b[:200]
	}
	return b
}

// tree1 is a version 1 document's tree with no XML declaration, around its
// content.
func tree1(content string) string {
	return `{"version": 1, "xmldecl": null, "content": [` + content + `]}`
}

// The example of section 3.1, by its bytes as the document prints them.
func TestTheDocumentOfSection3_1IsRead(t *testing.T) {
	document := bin(t, `DF FF 01 B0 04
		F0 04 72 00 6F 00 6F 00 74 00
		EF 00 00 01
		F8 01
		11 02 0A 00 09 00
		F0 02 70 00 69 00
		F4 02 04 74 00 65 00 78 00 74 00
		11 02 0A 00 09 00
		F3 07 63 00 6F 00 6D 00 6D 00 65 00 6E 00 74 00
		11 01 0A 00
		F7`)
	reads(t, document, tree1(`
		{"element": {"uri": "", "prefix": "", "local": "root"}, "attributes": [], "content": [
			{"type": "SQL-NVARCHAR", "value": "\n\t"},
			{"pi": "pi", "data": "text"},
			{"type": "SQL-NVARCHAR", "value": "\n\t"},
			{"comment": "comment"},
			{"type": "SQL-NVARCHAR", "value": "\n"}
		]}`))
}

// The header (2.1.1): the signature, version 1 or 2, UTF-16, and nothing
// else. A document of the header alone has no content.
func TestTheHeader(t *testing.T) {
	reads(t, bin(t, "DF FF 01 B0 04"), `{"version": 1, "xmldecl": null, "content": []}`)
	reads(t, bin(t, "DF FF 02 B0 04"), `{"version": 2, "xmldecl": null, "content": []}`)
	refuses(t, bin(t, ""), 0, "ends")
	refuses(t, bin(t, "DF"), 1, "ends")
	refuses(t, bin(t, "DF FF 01 B0"), 4, "ends")
	refuses(t, bin(t, "FF DF 01 B0 04"), 0, "signature")
	refuses(t, bin(t, "DF FE 01 B0 04"), 0, "signature")
	refuses(t, bin(t, "DF FF 00 B0 04"), 2, "version 0")
	refuses(t, bin(t, "DF FF 03 B0 04"), 2, "version 3")
	refuses(t, bin(t, "DF FF 01 B0 05"), 3, "encoding")
	refuses(t, bin(t, "DF FF 01 E9 FD"), 3, "encoding") // 65001, UTF-8
}

// The XML declaration (2.1.2) is read when it is the first thing after the
// header, with or without an encoding, and nowhere else.
func TestTheXMLDeclaration(t *testing.T) {
	reads(t, bin(t, header, "FE", td("1.0"), "00"),
		`{"version": 1, "xmldecl": {"version": "1.0", "encoding": null, "standalone": "unspecified"}, "content": []}`)
	reads(t, bin(t, header, "FE", td("1.0"), "FD", td("utf-16"), "01"),
		`{"version": 1, "xmldecl": {"version": "1.0", "encoding": "utf-16", "standalone": "yes"}, "content": []}`)
	reads(t, bin(t, header, "FE", td(""), "FD", td(""), "02", "F3", td("c")),
		`{"version": 1, "xmldecl": {"version": "", "encoding": "", "standalone": "no"}, "content": [{"comment": "c"}]}`)
	refuses(t, bin(t, header, "FE", td("1.0"), "03"), 13, "standalone")
	refuses(t, bin(t, header, "FE", td("1.0")), 13, "ends")
	refuses(t, bin(t, header, "FE", td("1.0"), "FD", td("x")), 17, "ends")
	// A second declaration, and one after a comment.
	refuses(t, bin(t, header, "FE", td(""), "00", "FE", td(""), "00"), 8, "XMLDECL-TOKEN")
	refuses(t, bin(t, header, "F3", td(""), "FE", td(""), "00"), 7, "XMLDECL-TOKEN")
	// ENCODING-TOKEN with no declaration.
	refuses(t, bin(t, header, "FD", td("utf-16")), 5, "ENCODING-TOKEN")
}

// rootDoc is a document of one element named root, which has the two tables'
// first name and first qname, with what follows its qname.
func rootDoc(t testing.TB, rest ...any) []byte {
	return bin(t, append([]any{header, nameDef("root"), "EF 00 00 01", "F8 01"}, rest...)...)
}

// rootOf is the tree of such a document: the element's attributes and
// content.
func rootOf(attributes, content string) string {
	return tree1(`{"element": {"uri": "", "prefix": "", "local": "root"}, "attributes": [` + attributes + `], "content": [` + content + `]}`)
}

// The fragment of section 3.2, <prefix:localName xmlns:prefix="ns"/>, token
// for token.
func TestTheFragmentOfSection3_2IsRead(t *testing.T) {
	document := bin(t, header,
		nameDef("ns"), nameDef("prefix"), nameDef("localName"),
		"EF 01 02 03",
		"F8 01",
		nameDef("xmlns:prefix"),
		"EF 00 04 00",
		"F6 02",
		"11", td("ns"),
		"F5",
		"F7")
	reads(t, document, tree1(`
		{"element": {"uri": "ns", "prefix": "prefix", "local": "localName"},
		 "attributes": [
			{"name": {"uri": "", "prefix": "xmlns:prefix", "local": ""}, "values": [{"type": "SQL-NVARCHAR", "value": "ns"}]}
		 ],
		 "content": []}`))
}

// An attribute (2.1.6) has no value, one or several, and the tree holds
// each.
func TestAttributes(t *testing.T) {
	a := []any{nameDef("a"), "EF 00 00 02", nameDef("b"), "EF 00 00 03"}
	with := func(rest ...any) []byte { return rootDoc(t, append(a, rest...)...) }
	qa, qb := `{"uri": "", "prefix": "", "local": "a"}`, `{"uri": "", "prefix": "", "local": "b"}`
	x, y := `{"type": "SQL-NVARCHAR", "value": "x"}`, `{"type": "SQL-NVARCHAR", "value": "y"}`

	reads(t, with("F6 02", "F5", "F7"), rootOf(`{"name": `+qa+`, "values": []}`, ``))
	reads(t, with("F6 02", "11", td("x"), "F5", "F7"), rootOf(`{"name": `+qa+`, "values": [`+x+`]}`, ``))
	reads(t, with("F6 02", "11", td("x"), "11", td("y"), "F5", "F7"), rootOf(`{"name": `+qa+`, "values": [`+x+`, `+y+`]}`, ``))
	reads(t, with("F6 02", "11", td("x"), "F6 03", "F6 02", "11", td("y"), "F5", "11", td("x"), "F7"),
		rootOf(`{"name": `+qa+`, "values": [`+x+`]}, {"name": `+qb+`, "values": []}, {"name": `+qa+`, "values": [`+y+`]}`, x))

	// The attributes end with ENDATTRIBUTES-TOKEN, which nothing else may
	// stand in for, and which comes after an attribute only.
	refuses(t, with("F6 02", "F7"), 39, "ENDELEMENT-TOKEN")
	refuses(t, with("F6 02", "F8 01"), 39, "ELEMENT-TOKEN")
	refuses(t, with("F6 02", "F3", td("c")), 39, "COMMENT-TOKEN")
	refuses(t, with("F6 02", "F2", td("c"), "F1"), 39, "CDATA-TOKEN")
	refuses(t, with("F6 02"), 39, "ends")
	refuses(t, with("F5", "F7"), 37, "ENDATTRIBUTES-TOKEN")
	refuses(t, with("F6 02", "F5", "F5", "F7"), 40, "ENDATTRIBUTES-TOKEN")
	// An attribute after the element's content has begun, and one outside
	// any element.
	refuses(t, with("11", td("x"), "F6 02", "F5", "F7"), 41, "ATTRIBUTE-TOKEN")
	refuses(t, with("F3", td(""), "F6 02", "F5", "F7"), 39, "ATTRIBUTE-TOKEN")
	refuses(t, with("F6 02", "F5", "F6 02", "F5", "F7"), 40, "ATTRIBUTE-TOKEN")
	refuses(t, with("F7", "F6 02", "F5"), 38, "ATTRIBUTE-TOKEN")
	// The attribute's qname.
	refuses(t, with("F6 00", "F5", "F7"), 38, "qname 0")
	refuses(t, with("F6 04", "F5", "F7"), 38, "qname 4")
}

// A CDATA section (2.1.8) is its chunks, joined, up to CDATAEND-TOKEN.
func TestCDataSections(t *testing.T) {
	reads(t, rootDoc(t, "F2", td("a<b"), "F1", "F7"), rootOf(``, `{"cdata": "a<b"}`))
	reads(t, rootDoc(t, "F2", td("a"), "F2", td(""), "F2", td("b"), "F1", "F2", td("c"), "F1", "F7"),
		rootOf(``, `{"cdata": "ab"}, {"cdata": "c"}`))
	reads(t, bin(t, header, "F2", td(""), "F1"), tree1(`{"cdata": ""}`))

	refuses(t, rootDoc(t, "F1", "F7"), 21, "CDATAEND-TOKEN")
	refuses(t, rootDoc(t, "F2", td("a"), "F7"), 25, "ENDELEMENT-TOKEN")
	refuses(t, rootDoc(t, "F2", td("a"), "11", td("x"), "F1", "F7"), 25, "SQL-NVARCHAR")
	// Not even a definition of a name comes between the chunks.
	refuses(t, rootDoc(t, "F2", td("a"), nameDef("n"), "F1", "F7"), 25, "NAMEDEF-TOKEN")
	refuses(t, rootDoc(t, "F2", td("a")), 25, "ends")
	// Each chunk is a textdata, and is well-formed by itself: a pair of
	// surrogates is not split between two.
	refuses(t, rootDoc(t, "F2 01 3D D8", "F2 01 00 DE", "F1", "F7"), 23, "UTF-16")
}

// The rules of 2.1.6 and 2.1.7 on what a prefix is mapped to, held on each
// element by itself.
func TestNamespaces(t *testing.T) {
	// The names 1 to 6 and the qnames of the tests below.
	names := []any{nameDef("n"), nameDef("p"), nameDef("ns1"), nameDef("ns2"), nameDef("xmlns:p"), nameDef("xmlns")}
	doc := func(qnames string, rest ...any) []byte {
		return bin(t, append(append([]any{header}, names...), append([]any{qnames}, rest...)...)...)
	}
	nv := func(s string) []byte { return append([]byte{0x11}, td(s)...) }
	read := func(document []byte) {
		t.Helper()
		if _, err := Decode(document); err != nil {
			t.Errorf("refused: %v", err)
		}
	}
	at := func(document []byte, token byte) int {
		// The last place the token's byte is followed by a qname's number
		// under 8: the element or the attribute the refusal names.
		for i := len(document) - 2; i >= 0; i-- {
			if document[i] == token && document[i+1] < 8 {
				return i
			}
		}
		t.Fatalf("the document has no token %02X", token)
		return 0
	}
	no := func(document []byte, token byte, phrase string) {
		t.Helper()
		refuses(t, document, at(document, token), phrase)
	}

	// An element <p:n> in ns1, an attribute p:n in ns1, and a declaration
	// of p as ns1: one prefix, one namespace.
	read(doc("EF 03 02 01  EF 00 05 00", "F8 01", "F6 01", nv("v"), "F6 02", nv("ns1"), "F5", "F7"))
	// A prefix in two namespaces on one element: by two qnames, and by a
	// qname and a declaration, and by two declarations.
	no(doc("EF 03 02 01  EF 04 02 01", "F8 01", "F6 02", "F5", "F7"), 0xF6, "two namespaces")
	no(doc("EF 03 02 01  EF 00 05 00", "F8 01", "F6 02", nv("ns2"), "F5", "F7"), 0xF6, "two namespaces")
	no(doc("EF 00 00 01  EF 00 05 00", "F8 01", "F6 02", nv("ns1"), "F6 02", nv("ns2"), "F5", "F7"), 0xF6, "two namespaces")
	// The same prefix in another namespace on a child is another element's.
	read(doc("EF 03 02 01  EF 04 02 01", "F8 01", "F8 02", "F7", "F7"))
	// The default namespace, declared as the element's own and as another.
	read(doc("EF 03 00 01  EF 00 06 00", "F8 01", "F6 02", nv("ns1"), "F5", "F7"))
	no(doc("EF 03 00 01  EF 00 06 00", "F8 01", "F6 02", nv("ns2"), "F5", "F7"), 0xF6, "two namespaces")
	// It may be declared empty, and it may be declared on an element in no
	// namespace.
	read(doc("EF 00 00 01  EF 00 06 00", "F8 01", "F6 02", nv(""), "F5", "F7"))
	read(doc("EF 00 00 01  EF 00 06 00", "F8 01", "F6 02", "F5", "F7"))
	read(doc("EF 00 00 01  EF 00 06 00", "F8 01", "F6 02", nv("ns1"), "F5", "F7"))

	// A prefix mapped to the empty namespace: on an element, on an
	// attribute, and by a declaration with an empty value or none.
	no(doc("EF 00 02 01", "F8 01", "F7"), 0xF8, "empty namespace")
	no(doc("EF 00 00 01  EF 00 02 01", "F8 01", "F6 02", "F5", "F7"), 0xF6, "empty namespace")
	no(doc("EF 00 00 01  EF 00 05 00", "F8 01", "F6 02", nv(""), "F5", "F7"), 0xF6, "empty namespace")
	no(doc("EF 00 00 01  EF 00 05 00", "F8 01", "F6 02", "F5", "F7"), 0xF6, "empty namespace")
	// An attribute with no prefix in a namespace.
	no(doc("EF 00 00 01  EF 03 00 01", "F8 01", "F6 02", "F5", "F7"), 0xF6, "no prefix")

	// A namespace declaration has no local name and no namespace URI
	// (2.1.7).
	no(doc("EF 00 00 01  EF 00 05 01", "F8 01", "F6 02", nv("ns1"), "F5", "F7"), 0xF6, "local name")
	no(doc("EF 00 00 01  EF 03 06 00", "F8 01", "F6 02", nv("ns1"), "F5", "F7"), 0xF6, "namespace URI")
	// Its value is one atomic value at most, an SQL-NVARCHAR, an SQL-NCHAR
	// or an SQL-NTEXT.
	read(doc("EF 00 00 01  EF 00 05 00", "F8 01", "F6 02", "0E", td("ns1"), "F5", "F7"))
	read(doc("EF 00 00 01  EF 00 05 00", "F8 01", "F6 02", "18", td("ns1"), "F5", "F7"))
	d := doc("EF 00 00 01  EF 00 05 00", "F8 01", "F6 02", nv("ns1"), nv("ns1"), "F5", "F7")
	refuses(t, d, len(d)-10, "one atomic value")
	d = doc("EF 00 00 01  EF 00 05 00", "F8 01", "F6 02", "02 01 00 00 00", "F5", "F7")
	refuses(t, d, len(d)-7, "SQL-INT")
	d = doc("EF 00 00 01  EF 00 06 00", "F8 01", "F6 02", "86 01", "F5", "F7")
	refuses(t, d, len(d)-4, "XSD-BOOLEAN")
}

// valueCase is one atomic value: its bytes from its token on, and how the
// cases' page spells what the document says it is.
type valueCase struct {
	name  string
	bytes string
	value string // the JSON of "type" and "value"
}

// Every type a value can be sent as in version 1 (2.3), by the document's
// own examples where it has one.
var valuesOfVersion1 = []valueCase{
	{"the least SQL-TINYINT", "07 80", `{"type": "SQL-TINYINT", "value": -128}`},
	{"the least SQL-SMALLINT", "01 00 80", `{"type": "SQL-SMALLINT", "value": -32768}`},
	{"the greatest SQL-INT", "02 FF FF FF 7F", `{"type": "SQL-INT", "value": 2147483647}`},
	{"the least SQL-BIGINT", "08 00 00 00 00 00 00 00 80", `{"type": "SQL-BIGINT", "value": "-9223372036854775808"}`},
	{"the greatest XSD-BYTE", "88 FF", `{"type": "XSD-BYTE", "value": 255}`},
	{"the greatest XSD-UNSIGNEDSHORT", "89 FF FF", `{"type": "XSD-UNSIGNEDSHORT", "value": 65535}`},
	{"the greatest XSD-UNSIGNEDINT", "8A FF FF FF FF", `{"type": "XSD-UNSIGNEDINT", "value": 4294967295}`},
	{"the greatest XSD-UNSIGNEDLONG", "8B FF FF FF FF FF FF FF FF", `{"type": "XSD-UNSIGNEDLONG", "value": "18446744073709551615"}`},
	{"an SQL-BIT of 2", "06 02", `{"type": "SQL-BIT", "value": 2}`},
	{"an XSD-BOOLEAN of 0", "86 00", `{"type": "XSD-BOOLEAN", "value": false}`},
	{"an XSD-BOOLEAN of 1", "86 01", `{"type": "XSD-BOOLEAN", "value": true}`},
	{"an XSD-BOOLEAN of 255", "86 FF", `{"type": "XSD-BOOLEAN", "value": true}`},
	{"an SQL-REAL", "03 00 00 C0 3F", `{"type": "SQL-REAL", "value": "1.5"}`},
	{"an SQL-REAL of a tenth", "03 CD CC CC 3D", `{"type": "SQL-REAL", "value": "0.1"}`},
	{"an SQL-REAL of minus infinity", "03 00 00 80 FF", `{"type": "SQL-REAL", "value": "-Infinity"}`},
	{"an SQL-FLOAT", "04 00 00 00 00 00 00 F8 3F", `{"type": "SQL-FLOAT", "value": "1.5"}`},
	{"an SQL-FLOAT of a tenth", "04 9A 99 99 99 99 99 B9 3F", `{"type": "SQL-FLOAT", "value": "0.1"}`},
	{"an SQL-FLOAT of minus zero", "04 00 00 00 00 00 00 00 80", `{"type": "SQL-FLOAT", "value": "-0"}`},
	{"an SQL-FLOAT that is no number", "04 01 00 00 00 00 00 F8 7F", `{"type": "SQL-FLOAT", "value": "NaN"}`},
	{"an SQL-FLOAT of infinity", "04 00 00 00 00 00 00 F0 7F", `{"type": "SQL-FLOAT", "value": "Infinity"}`},
	{"the SQL-MONEY of 2.3.6", "05 59 92 01 00 00 00 00 00", `{"type": "SQL-MONEY", "value": "103001"}`},
	{"a negative SQL-MONEY", "05 FF FF FF FF FF FF FF FF", `{"type": "SQL-MONEY", "value": "-1"}`},
	{"an SQL-SMALLMONEY", "14 59 92 01 00", `{"type": "SQL-SMALLMONEY", "value": 103001}`},
	{"a negative SQL-SMALLMONEY", "14 00 00 00 80", `{"type": "SQL-SMALLMONEY", "value": -2147483648}`},
	{"the decimal of 2.3.5 in 4 bytes", "0A 07 06 04 01 5E 0D 03 00",
		`{"type": "SQL-DECIMAL", "value": {"precision": 6, "scale": 4, "negative": false, "value": "200030"}}`},
	{"the decimal of 2.3.5 in 16 bytes, negative", "0B 13 26 04 00 5E 0D 03 00 00 00 00 00 00 00 00 00 00 00 00 00",
		`{"type": "SQL-NUMERIC", "value": {"precision": 38, "scale": 4, "negative": true, "value": "200030"}}`},
	{"a decimal in 8 bytes", "87 0B 13 00 01 FF FF FF FF FF FF FF FF",
		`{"type": "XSD-DECIMAL", "value": {"precision": 19, "scale": 0, "negative": false, "value": "18446744073709551615"}}`},
	{"a decimal in 12 bytes", "87 0F 1D 1D 01 FF FF FF FF FF FF FF FF FF FF FF FF",
		`{"type": "XSD-DECIMAL", "value": {"precision": 29, "scale": 29, "negative": false, "value": "79228162514264337593543950335"}}`},
	{"a decimal of 16 bytes of ones", "0A 13 26 00 01 FF FF FF FF FF FF FF FF FF FF FF FF FF FF FF FF",
		`{"type": "SQL-DECIMAL", "value": {"precision": 38, "scale": 0, "negative": false, "value": "340282366920938463463374607431768211455"}}`},
	{"an SQL-NVARCHAR", "11 03 61 00 20 00 62 00", `{"type": "SQL-NVARCHAR", "value": "a b"}`},
	{"an empty SQL-NVARCHAR", "11 00", `{"type": "SQL-NVARCHAR", "value": ""}`},
	{"an SQL-NVARCHAR beyond the BMP", "11 03 61 00 3D D8 00 DE", `{"type": "SQL-NVARCHAR", "value": "a\ud83d\ude00"}`},
	{"an SQL-NVARCHAR with a character XML cannot carry", "11 02 01 00 00 00", `{"type": "SQL-NVARCHAR", "value": "\u0001\u0000"}`},
	{"an SQL-NCHAR", "0E 01 E9 00", `{"type": "SQL-NCHAR", "value": "é"}`},
	{"an SQL-NTEXT", "18 01 AC 20", `{"type": "SQL-NTEXT", "value": "€"}`},
	{"an SQL-CHAR", "0D 05 E4 04 00 00 E9", `{"type": "SQL-CHAR", "value": {"codepage": 1252, "bytes": "E9"}}`},
	{"an SQL-VARCHAR of no bytes", "10 04 B0 04 00 00", `{"type": "SQL-VARCHAR", "value": {"codepage": 1200, "bytes": ""}}`},
	{"an SQL-TEXT", "16 06 FF FF FF FF 00 FF", `{"type": "SQL-TEXT", "value": {"codepage": 4294967295, "bytes": "00FF"}}`},
	{"an SQL-VARBINARY", "0F 03 42 AC EF", `{"type": "SQL-VARBINARY", "value": "42ACEF"}`},
	{"an SQL-BINARY of no bytes", "0C 00", `{"type": "SQL-BINARY", "value": ""}`},
	{"an SQL-IMAGE", "17 01 00", `{"type": "SQL-IMAGE", "value": "00"}`},
	{"an SQL-UDT", "1B 02 F7 F8", `{"type": "SQL-UDT", "value": "F7F8"}`},
	{"the XSD-BINHEX of 2.3.17", "84 03 42 AC EF", `{"type": "XSD-BINHEX", "value": "42ACEF"}`},
	{"an XSD-BASE64", "85 01 FF", `{"type": "XSD-BASE64", "value": "FF"}`},
	{"an SQL-UUID", "09 00 01 02 03 04 05 06 07 08 09 0A 0B 0C 0D 0E 0F", `{"type": "SQL-UUID", "value": "000102030405060708090A0B0C0D0E0F"}`},
	{"the SQL-DATETIME of 2.3.14", "12 C8 AF 00 00 C0 7A 10 00", `{"type": "SQL-DATETIME", "value": {"dayticks": 45000, "timeticks": 1080000}}`},
	{"an SQL-DATETIME before 1900, at the last tick", "12 FF FF FF FF 00 82 8B 01", `{"type": "SQL-DATETIME", "value": {"dayticks": -1, "timeticks": 25920000}}`},
	{"an SQL-SMALLDATETIME", "13 C8 AF 3C 00", `{"type": "SQL-SMALLDATETIME", "value": {"dayticks": 45000, "timeticks": 60}}`},
	{"the last SQL-SMALLDATETIME", "13 FF FF 9F 05", `{"type": "SQL-SMALLDATETIME", "value": {"dayticks": 65535, "timeticks": 1439}}`},
	{"the XSD-DATE of 2.3.11, 2003-11-9 at -4:30", "83 79 E2 52 3C 07 00 00 00",
		`{"type": "XSD-DATE", "value": {"year": 2003, "month": 11, "day": 9, "timezoneadj": 270}}`},
	{"the first XSD-DATE", "83 01 00 00 00 00 00 00 00", `{"type": "XSD-DATE", "value": {"year": -9999, "month": 1, "day": 1, "timezoneadj": -840}}`},
	{"the last XSD-DATE", "83 3D 36 51 0E 0C 00 00 00", `{"type": "XSD-DATE", "value": {"year": 9999, "month": 12, "day": 31, "timezoneadj": 899}}`},
	{"an XSD-DATE of 31 February", "83 D1 37 75 3F 07 00 00 00", `{"type": "XSD-DATE", "value": {"year": 2024, "month": 2, "day": 31, "timezoneadj": 0}}`},
	{"an XSD-DATETIME", "82 5E 00 88 F7 76 7B 05 00",
		`{"type": "XSD-DATETIME", "value": {"year": 2003, "month": 11, "day": 9, "hour": 23, "minutes": 59, "seconds": 58, "milliseconds": 999}}`},
	{"the last XSD-DATETIME", "82 FE 3F 61 1E 6F 22 09 00",
		`{"type": "XSD-DATETIME", "value": {"year": 9999, "month": 12, "day": 31, "hour": 23, "minutes": 59, "seconds": 59, "milliseconds": 999}}`},
	{"an XSD-TIME", "81 5C 60 99 14 00 00 00 00", `{"type": "XSD-TIME", "value": {"hour": 23, "minutes": 59, "seconds": 58, "milliseconds": 999}}`},
	{"the last XSD-TIME", "81 FC 6F 99 14 00 00 00 00", `{"type": "XSD-TIME", "value": {"hour": 23, "minutes": 59, "seconds": 59, "milliseconds": 999}}`},
	{"an XSD-QNAME", "8C 01", `{"type": "XSD-QNAME", "value": {"uri": "", "prefix": "", "local": "root"}}`},
}

// The types of version 2 (2.4).
var valuesOfVersion2 = []valueCase{
	{"an XSD-DATE2", "7F 90 23 0B", `{"type": "XSD-DATE2", "value": 730000}`},
	{"the last XSD-DATE2, 9999-12-31", "7F DA B9 37", `{"type": "XSD-DATE2", "value": 3652058}`},
	{"an XSD-DATETIME2 of precision 7", "7E 07 FF BF 69 2A C9 90 23 0B",
		`{"type": "XSD-DATETIME2", "value": {"precision": 7, "time": "863999999999", "date": 730000}}`},
	{"an XSD-DATETIME2 of precision 3", "7E 03 FF 5B 26 05 90 23 0B",
		`{"type": "XSD-DATETIME2", "value": {"precision": 3, "time": "86399999", "date": 730000}}`},
	{"an XSD-DATETIME2 of precision 0", "7E 00 7F 51 01 00 00 00",
		`{"type": "XSD-DATETIME2", "value": {"precision": 0, "time": "86399", "date": 0}}`},
	{"an XSD-DATETIME2 whose time is past a day", "7E 02 FF FF FF 90 23 0B",
		`{"type": "XSD-DATETIME2", "value": {"precision": 2, "time": "16777215", "date": 730000}}`},
	{"an XSD-TIME2, on 1900-1-1", "7D 04 FF 5B 26 05 5B 95 0A",
		`{"type": "XSD-TIME2", "value": {"precision": 4, "time": "86399999", "date": 693595}}`},
	{"an XSD-DATETIMEOFFSET", "7B 03 FF 5B 26 05 90 23 0B D4 FE",
		`{"type": "XSD-DATETIMEOFFSET", "value": {"precision": 3, "time": "86399999", "date": 730000, "timezone": -300}}`},
	{"an XSD-DATETIMEOFFSET at +14:00", "7B 05 01 00 00 00 00 00 00 00 48 03",
		`{"type": "XSD-DATETIMEOFFSET", "value": {"precision": 5, "time": "1", "date": 0, "timezone": 840}}`},
	{"an XSD-DATEOFFSET, whose time is ignored", "7C 06 FF FF FF FF FF 90 23 0B 3C 00",
		`{"type": "XSD-DATEOFFSET", "value": {"date": 730000, "timezone": 60}}`},
	{"an XSD-TIMEOFFSET, whose date is ignored", "7A 00 7F 51 01 FF FF FF B8 FC",
		`{"type": "XSD-TIMEOFFSET", "value": {"precision": 0, "time": "86399", "timezone": -840}}`},
}

// Each type is read as an element's content, as an attribute's value and at
// the document's root, with a value after it: so each is read to its last
// byte and no further.
func TestEveryAtomicTypeIsRead(t *testing.T) {
	seen := map[string]bool{}
	for version, values := range map[string][]valueCase{"01": valuesOfVersion1, "02": valuesOfVersion2} {
		head := []any{"DF FF", version, "B0 04", nameDef("root"), "EF 00 00 01"}
		tree := func(content string) string {
			return `{"version": ` + strings.TrimLeft(version, "0") + `, "xmldecl": null, "content": [` + content + `]}`
		}
		const after = `{"type": "XSD-BYTE", "value": 7}`
		root := `{"uri": "", "prefix": "", "local": "root"}`
		for _, c := range values {
			t.Run(c.name, func(t *testing.T) {
				typ, _, _ := strings.Cut(strings.TrimPrefix(c.value, `{"type": "`), `"`)
				seen[typ] = true
				reads(t, bin(t, append(head, c.bytes, "88 07")...), tree(c.value+", "+after))
				reads(t, bin(t, append(head, "F8 01", c.bytes, "88 07", "F7")...),
					tree(`{"element": `+root+`, "attributes": [], "content": [`+c.value+`, `+after+`]}`))
				reads(t, bin(t, append(head, "F8 01", "F6 01", c.bytes, "88 07", "F5", "F7")...),
					tree(`{"element": `+root+`, "attributes": [{"name": `+root+`, "values": [`+c.value+`, `+after+`]}], "content": []}`))
				// Cut short anywhere in the value, the document ends too
				// soon, at its end.
				whole := bin(t, append(head, c.bytes)...)
				for cut := len(whole) - len(bin(t, c.bytes)) + 1; cut < len(whole); cut++ {
					refuses(t, whole[:cut], cut, "ends")
				}
			})
		}
	}
	for _, typ := range Types() {
		if !seen[typ.String()] {
			t.Errorf("no value of %s is read here", typ)
		}
	}
}

// The server sends a column declared xsd:double as SQL-FLOAT, in 8 bytes,
// and one declared xsd:float as SQL-REAL, in 4: the other way round from
// the table of [MS-SSAS] 2.1.5
// (docs/maintainers/where-ssas-departs-from-its-documents.md). The decoder
// reads each as [MS-BINXML] lays it out, which is the server's way.
func TestSQLFloatIs8BytesAndSQLRealIs4(t *testing.T) {
	reads(t, bin(t, header, "04 9A 99 99 99 99 99 B9 3F", "03 CD CC CC 3D", "04 00 00 00 00 00 00 F0 3F"),
		tree1(`{"type": "SQL-FLOAT", "value": "0.1"}, {"type": "SQL-REAL", "value": "0.1"}, {"type": "SQL-FLOAT", "value": "1"}`))
	// The same double in 4 bytes is not the double: 0.1 as an SQL-REAL is
	// another number than 0.1 as an SQL-FLOAT.
	tree, err := Decode(bin(t, header, "04 9A 99 99 99 99 99 B9 3F", "03 CD CC CC 3D"))
	if err != nil {
		t.Fatal(err)
	}
	double, real := tree.Content[0].(Value).V.(float64), tree.Content[1].(Value).V.(float32)
	if double != 0.1 || real != float32(0.1) || float64(real) == double {
		t.Errorf("read %v and %v", double, real)
	}
}

// What section 2 says MUST NOT be in a value is refused, by the byte of
// the value or of its length.
func TestAValueThatBreaksARuleIsRefused(t *testing.T) {
	for _, c := range []struct {
		name    string
		version string
		bytes   string
		offset  int // from the value's token
		phrase  string
	}{
		{"a decimal of 8 bytes", "01", "0A 08 06 04 01 5E 0D 03 00 00", 1, "7, 11, 15 or 19"},
		{"a decimal of 3 bytes", "01", "0A 03 06 04 01", 1, "7, 11, 15 or 19"},
		{"a decimal whose sign is 2", "01", "0A 07 06 04 02 5E 0D 03 00", 4, "sign"},
		{"a decimal whose scale is past its precision", "01", "0B 07 03 04 01 5E 0D 03 00", 3, "scale"},
		{"a decimal of precision 39", "01", "87 07 27 04 01 5E 0D 03 00", 2, "precision"},
		{"a code page string too short for its code page", "01", "0D 03 E4 04 00", 1, "code page"},
		{"a code page string of no bytes", "01", "10 00", 1, "code page"},
		{"an unpaired high surrogate", "01", "11 02 3D D8 61 00", 2, "UTF-16"},
		{"a high surrogate at the end", "01", "0E 02 61 00 3D D8", 4, "UTF-16"},
		{"a low surrogate alone", "01", "18 01 00 DE", 2, "UTF-16"},
		{"an SQL-DATETIME past the last tick of a day", "01", "12 C8 AF 00 00 01 82 8B 01", 5, "TimeTicks"},
		{"an SQL-SMALLDATETIME of 1440 minutes", "01", "13 C8 AF A0 05", 3, "SmallTimeTicks"},
		{"an XSD-DATE whose low bits are 2", "01", "83 7A E2 52 3C 07 00 00 00", 1, "lower two bits"},
		{"an XSD-DATE in the year 10000", "01", "83 61 43 51 0E 0C 00 00 00", 1, "year"},
		{"an XSD-DATETIME whose low bits are 1", "01", "82 5D 00 88 F7 76 7B 05 00", 1, "lower two bits"},
		{"an XSD-DATETIME in the year 10000", "01", "82 02 40 61 1E 6F 22 09 00", 1, "year"},
		{"an XSD-TIME whose low bits are 3", "01", "81 5F 60 99 14 00 00 00 00", 1, "lower two bits"},
		{"an XSD-TIME of 24 hours", "01", "81 00 70 99 14 00 00 00 00", 1, "hour"},
		{"an XSD-DATE2 past 9999-12-31", "02", "7F DB B9 37", 1, "9999-12-31"},
		{"an XSD-DATETIME2 past 9999-12-31", "02", "7E 00 00 00 00 DB B9 37", 5, "9999-12-31"},
		{"an XSD-DATETIME2 of precision 8", "02", "7E 08 00 00 00 00 00 00 00 00", 1, "precision"},
		{"an XSD-TIME2 on another day than 1900-1-1", "02", "7D 00 00 00 00 5C 95 0A", 5, "1900-1-1"},
		{"an XSD-DATETIMEOFFSET past 9999-12-31", "02", "7B 00 00 00 00 DB B9 37 00 00", 5, "9999-12-31"},
		{"an XSD-DATETIMEOFFSET at +14:01", "02", "7B 00 00 00 00 90 23 0B 49 03", 8, "14:00"},
		{"an XSD-DATEOFFSET at -14:01", "02", "7C 00 00 00 00 90 23 0B B7 FC", 8, "14:00"},
		{"an XSD-DATEOFFSET past 9999-12-31", "02", "7C 00 00 00 00 DB B9 37 00 00", 5, "9999-12-31"},
		{"an XSD-DATEOFFSET of precision 8", "02", "7C 08 00 00 00 00 00 00 00 00 00 00", 1, "precision"},
		{"an XSD-TIMEOFFSET at +14:01", "02", "7A 00 00 00 00 90 23 0B 49 03", 8, "14:00"},
		{"an XSD-QNAME of qname 0", "01", "8C 00", 1, "qname 0"},
		{"an XSD-QNAME of a qname not defined", "01", "8C 02", 1, "qname 2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			head := bin(t, "DF FF", c.version, "B0 04", nameDef("root"), "EF 00 00 01")
			refuses(t, bin(t, head, c.bytes, "88 07"), len(head)+c.offset, c.phrase)
		})
	}
}

// A type of version 2 in a document of version 1 is refused (2.4), at its
// token.
func TestATypeOfVersion2InVersion1IsRefused(t *testing.T) {
	for _, c := range valuesOfVersion2 {
		t.Run(c.name, func(t *testing.T) {
			refuses(t, bin(t, header, c.bytes), 5, "version 2")
		})
	}
}

// A name or a qname is defined anywhere the grammar has metadata (2.2): at
// the root, in an element's content, before an attribute, between an
// attribute's values. It is used only once it is defined.
func TestANameIsDeclaredAnywhere(t *testing.T) {
	x := `{"type": "SQL-NVARCHAR", "value": "x"}`
	nv := append([]byte{0x11}, td("x")...)
	el := func(local, attributes, content string) string {
		return `{"element": {"uri": "", "prefix": "", "local": "` + local + `"}, "attributes": [` + attributes + `], "content": [` + content + `]}`
	}
	attr := func(local, values string) string {
		return `{"name": {"uri": "", "prefix": "", "local": "` + local + `"}, "values": [` + values + `]}`
	}
	// Each definition comes just before its first use, in every place.
	reads(t, bin(t, header,
		nv,           // a value at the root
		nameDef("a"), // name 1, between the root's values
		nv,
		"EF 00 00 01", // qname 1
		"F8 01",       // <a
		nameDef("b"),  // name 2, before an attribute
		"EF 00 00 02", // qname 2
		"F6 02",       //    b=
		nv,
		nameDef("c"), // name 3, between an attribute's values
		nv,
		"EF 00 00 03", // qname 3, after an attribute's last value
		"F6 03",       //    c=
		nameDef("d"),  // name 4, before an attribute's only value
		nv,
		"F5",          // >
		"EF 00 00 04", // qname 4, in an element's content
		"F8 04", "F7", // <d/>
		nv,
		nameDef("e"), // name 5, between an element's values
		nv,
		"F4 05", td(""), // <?e?>
		"F7",                         // </a>
		"EF 00 00 05", "F8 05", "F7", // qname 5, at the root after an element: <e/>
	), tree1(x+`, `+x+`, `+
		el("a", attr("b", x+`, `+x)+`, `+attr("c", x), el("d", ``, ``)+`, `+x+`, `+x+`, {"pi": "e", "data": ""}`)+`, `+
		el("e", ``, ``)))

	// A definition far into the document, after many values.
	late := []any{header, nameDef("row"), "EF 00 00 01"}
	want := []string{}
	for range 5000 {
		late = append(late, "F8 01", nv, "F7")
		want = append(want, el("row", ``, x))
	}
	late = append(late, nameDef("late"), "EF 00 00 02", "F8 02", "F7")
	want = append(want, el("late", ``, ``))
	reads(t, bin(t, late...), tree1(strings.Join(want, ", ")))

	// Used before it is defined: by the number of its reference.
	refuses(t, bin(t, header, "F8 01", "F7", nameDef("a"), "EF 00 00 01"), 6, "qname 1, and 0 are defined")
	refuses(t, bin(t, header, "EF 00 00 01", nameDef("a"), "F8 01", "F7"), 8, "name 1, and 0 are defined")
	refuses(t, bin(t, header, nameDef("a"), "EF 02 00 01"), 10, "name 2, and 1 are defined")
	refuses(t, bin(t, header, nameDef("a"), "EF 00 02 01"), 11, "name 2, and 1 are defined")
	refuses(t, bin(t, header, "F4 01", td("")), 6, "name 1, and 0 are defined")
	refuses(t, bin(t, header, nameDef("a"), "EF 00 00 01", "F8 00", "F7"), 14, "qname 0")
	// A name's number 0 is the empty name, with no definition.
	reads(t, bin(t, header, "EF 00 00 00", "F8 01", "F7", "F4 00", td("")), tree1(el("", ``, ``)+`, {"pi": "", "data": ""}`))
	// A definition is cut short.
	refuses(t, bin(t, header, "F0 02 61 00"), 9, "ends")
	refuses(t, bin(t, header, nameDef("a"), "EF 00 01"), 12, "ends")
	// A name is text, and is held to being well-formed like any other.
	refuses(t, bin(t, header, "F0 01 00 D8"), 7, "UTF-16")
}

// FLUSH-DEFINED-NAME-TOKENS empties both tables (2.2): what was defined is
// gone, and the next definition is number 1 again. What was read keeps its
// names.
func TestFlushedNames(t *testing.T) {
	el := func(local string) string {
		return `{"element": {"uri": "", "prefix": "", "local": "` + local + `"}, "attributes": [], "content": []}`
	}
	reads(t, bin(t, header,
		nameDef("a"), "EF 00 00 01", "F8 01", "F7",
		"E9",
		nameDef("b"), "EF 00 00 01", "F8 01", "F7",
	), tree1(el("a")+`, `+el("b")))
	refuses(t, bin(t, header, nameDef("a"), "EF 00 00 01", "E9", "F8 01", "F7"), 15, "qname 1, and 0 are defined")
	refuses(t, bin(t, header, nameDef("a"), "E9", "EF 00 00 01"), 13, "name 1, and 0 are defined")
	// In an element's content, where the open element's name is not lost,
	// and among its attributes.
	reads(t, bin(t, header, nameDef("a"), "EF 00 00 01", "F8 01", "E9", nameDef("b"), "EF 00 00 01", "F8 01", "F7", "F7"),
		tree1(`{"element": {"uri": "", "prefix": "", "local": "a"}, "attributes": [], "content": [`+el("b")+`]}`))
	reads(t, bin(t, header, nameDef("a"), "EF 00 00 01", "F8 01", "F6 01", "E9", "11", td("x"), "E9", "F5", "F7"),
		tree1(`{"element": {"uri": "", "prefix": "", "local": "a"}, "attributes": [{"name": {"uri": "", "prefix": "", "local": "a"}, "values": [{"type": "SQL-NVARCHAR", "value": "x"}]}], "content": []}`))
}

// An extension (2.1.10) is read past wherever the grammar has metadata,
// whatever it holds, and leaves nothing in the tree.
func TestExtensions(t *testing.T) {
	x := `{"type": "SQL-NVARCHAR", "value": "x"}`
	nv := append([]byte{0x11}, td("x")...)
	reads(t, bin(t, header, "EA 00", "EA 03 F8 F7 FC", nv, "EA 01 EC"), tree1(x))
	reads(t, rootDoc(t, "EA 02 F6 01", "F6 01", "EA 01 F5", nv, "EA 00", nv, "EA 01 F7", "F5", "EA 01 F8", "F7"),
		rootOf(`{"name": {"uri": "", "prefix": "", "local": "root"}, "values": [`+x+`, `+x+`]}`, ``))
	// An extension of 200 bytes: its length is a multi-byte integer.
	reads(t, bin(t, header, "EA C8 01", make([]byte, 200), nv), tree1(x))
	// It is cut short, or is longer than the document.
	refuses(t, bin(t, header, "EA"), 6, "ends")
	refuses(t, bin(t, header, "EA 03 00 00"), 9, "ends")
	refuses(t, bin(t, header, "EA FF FF FF FF 07"), 11, "ends")
	// Not inside a CDATA section.
	refuses(t, bin(t, header, "F2", td("a"), "EA 00", "F1"), 9, "EXTN-TOKEN")
}

// The two things the grammar allows and the decoder refuses on purpose: a
// document type declaration (2.1.3) and a nested document (2.1.9).
func TestWhatIsRefusedOnPurpose(t *testing.T) {
	const doctype, nested = "a document type declaration", "a nested document"
	refuses(t, bin(t, header, "FC", td("root")), 5, doctype)
	refuses(t, bin(t, header, "FC", td("root"), "FB", td("s"), "FA", td("p"), "F9", td("i")), 5, doctype)
	refuses(t, bin(t, header, "FE", td("1.0"), "00", "F3", td("c"), nameDef("root"), "FC", td("root")), 28, doctype)
	refuses(t, rootDoc(t, "FC", td("root"), "F7"), 21, doctype)

	refuses(t, bin(t, header, "EC", header, "EB"), 5, nested)
	refuses(t, rootDoc(t, "EC", header, "EB", "F7"), 21, nested)
	refuses(t, rootDoc(t, "F6 01", "EC", header, "EB", "F5", "F7"), 23, nested)
}

// Any byte that is not a token the grammar has where it stands is refused,
// by the place of the byte.
func TestAByteOutsideTheGrammarIsRefused(t *testing.T) {
	tokens := map[byte]bool{}
	for _, typ := range Types() {
		tokens[byte(typ)] = true
	}
	for _, b := range bin(t, "E9 EA EB EC EF F0 F1 F2 F3 F4 F5 F6 F7 F8 F9 FA FB FC FD FE") {
		tokens[b] = true
	}
	if len(tokens) != 62 {
		t.Fatalf("the grammar has 62 tokens, and this test knows %d", len(tokens))
	}
	for b := range 256 {
		if tokens[byte(b)] {
			continue
		}
		phrase := "0x" + strings.ToUpper(hex.EncodeToString([]byte{byte(b)}))
		refuses(t, bin(t, header, []byte{byte(b)}), 5, phrase)
		refuses(t, rootDoc(t, []byte{byte(b)}, "F7"), 21, phrase)
		refuses(t, rootDoc(t, "F6 01", []byte{byte(b)}, "F5", "F7"), 23, phrase)
		refuses(t, rootDoc(t, "F2", td(""), []byte{byte(b)}, "F1", "F7"), 23, phrase)
	}
	// A token of the grammar where the grammar has none.
	for token, name := range map[string]string{
		"EB": "ENDNEST-TOKEN", "F9": "SUBSET-TOKEN", "FA": "PUBLIC-TOKEN", "FB": "SYSTEM-TOKEN", "FD": "ENCODING-TOKEN",
		"FE": "XMLDECL-TOKEN", "F1": "CDATAEND-TOKEN", "F5": "ENDATTRIBUTES-TOKEN",
	} {
		refuses(t, rootDoc(t, "11", td("x"), token, td(""), "F7"), 25, name)
	}
	refuses(t, rootDoc(t, "F6 01", "FD", td(""), "F5", "F7"), 23, "ENCODING-TOKEN")
}

// A document ends where its content does: when every element has ended,
// and not before or after.
func TestTheEndOfADocument(t *testing.T) {
	refuses(t, rootDoc(t), 21, "ends")
	refuses(t, rootDoc(t, "F8 01", "F7"), 24, "ends")
	refuses(t, rootDoc(t, "F7", "F7"), 22, "ENDELEMENT-TOKEN")
	refuses(t, bin(t, header, "F7"), 5, "ENDELEMENT-TOKEN")
	// More content after an element is content.
	reads(t, rootDoc(t, "F7", "F3", td("c")), tree1(`{"element": {"uri": "", "prefix": "", "local": "root"}, "attributes": [], "content": []}, {"comment": "c"}`))
	// Cut anywhere, the document of section 3.1 ends too soon, and the
	// refusal names its length: but for the three cuts that leave the
	// header alone, or the header and definitions, which are documents.
	whole := bin(t, header, nameDef("root"), "EF 00 00 01", "F8 01", "11", td("\n\t"), nameDef("pi"), "F4 02", td("text"),
		"F3", td("comment"), "F7")
	for cut := range len(whole) {
		tree, err := Decode(whole[:cut])
		if cut == 5 || cut == 15 || cut == 19 {
			if err != nil || len(tree.Content) != 0 {
				t.Errorf("cut to %d bytes: %v", cut, err)
			}
			continue
		}
		var refused *Error
		if tree != nil || !errors.As(err, &refused) || refused.Offset != cut || !strings.Contains(refused.Reason, "ends") {
			t.Errorf("cut to %d bytes of %d: %v", cut, len(whole), err)
		}
	}
}

// A multi-byte integer (2.3.2) is at most five bytes and fits a signed 32
// bits, or for a length64 ten bytes and a signed 64 bits.
func TestMultiByteIntegers(t *testing.T) {
	a := strings.Repeat("a", 200)
	long := `{"type": "SQL-NCHAR", "value": "` + a + `"}`
	reads(t, bin(t, header, "0E C8 01", units(a)), tree1(long))
	// The grammar does not hold an integer to its shortest form.
	reads(t, bin(t, header, "0E C8 81 00", units(a)), tree1(long))
	reads(t, bin(t, header, "0E 81 80 80 80 00 61 00"), tree1(`{"type": "SQL-NCHAR", "value": "a"}`))
	refuses(t, bin(t, header, "0E 81 80 80 80 80 00 61 00"), 6, "longer than 5 bytes")
	refuses(t, bin(t, header, "0E FF FF FF FF 08"), 6, "signed 32 bits")
	refuses(t, bin(t, header, "0E FF FF FF FF 07"), 11, "ends") // 2,147,483,647 code units
	refuses(t, bin(t, header, "0E 81 80"), 8, "ends")
	// A qname's number of two bytes: qname 128 of 128.
	many := []any{header, nameDef("n")}
	for range 128 {
		many = append(many, "EF 00 00 01")
	}
	reads(t, bin(t, append(many, "F8 80 01", "F7")...), tree1(`{"element": {"uri": "", "prefix": "", "local": "n"}, "attributes": [], "content": []}`))

	// A length64: an SQL-NVARCHAR's, an SQL-VARBINARY's, an SQL-VARCHAR's.
	reads(t, bin(t, header, "11 81 80 80 80 80 00 61 00"), tree1(`{"type": "SQL-NVARCHAR", "value": "a"}`))
	reads(t, bin(t, header, "18 81 80 80 80 80 80 80 80 80 00 61 00"), tree1(`{"type": "SQL-NTEXT", "value": "a"}`))
	reads(t, bin(t, header, "0F 81 80 80 80 80 80 80 80 80 00 61"), tree1(`{"type": "SQL-VARBINARY", "value": "61"}`))
	reads(t, bin(t, header, "10 84 80 80 80 80 80 00 E4 04 00 00"), tree1(`{"type": "SQL-VARCHAR", "value": {"codepage": 1252, "bytes": ""}}`))
	refuses(t, bin(t, header, "11 81 80 80 80 80 80 80 80 80 01 61 00"), 6, "signed 64 bits")
	refuses(t, bin(t, header, "17 81 80 80 80 80 80 80 80 80 80 00 61"), 6, "longer than 10 bytes")
	refuses(t, bin(t, header, "11 FF FF FF FF 0F"), 11, "ends") // 2^32-1 code units: past a signed 32 bits, and no more than a length64
}
