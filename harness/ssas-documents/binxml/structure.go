package binxml

import (
	"fmt"
	"strings"

	"ssas-documents/bxml"
)

type W = bxml.Writer

func str(s string) *string { return &s }

func examples(s *set) {
	s.group = "From the documents' own examples"

	s.read(bare, "example-of-3-1", "The document of 3.1, byte for byte as its table has it: a name defined between two atomic values, a processing instruction, a comment, and three values of white space that stay three.", "3.1", r(rPITarget), func(w *W) {
		w.Raw(0xDF, 0xFF, 0x01, 0xB0, 0x04,
			0xF0, 0x04, 0x72, 0x00, 0x6F, 0x00, 0x6F, 0x00, 0x74, 0x00,
			0xEF, 0x00, 0x00, 0x01,
			0xF8, 0x01,
			0x11, 0x02, 0x0A, 0x00, 0x09, 0x00,
			0xF0, 0x02, 0x70, 0x00, 0x69, 0x00,
			0xF4, 0x02, 0x04, 0x74, 0x00, 0x65, 0x00, 0x78, 0x00, 0x74, 0x00,
			0x11, 0x02, 0x0A, 0x00, 0x09, 0x00,
			0xF3, 0x07, 0x63, 0x00, 0x6F, 0x00, 0x6D, 0x00, 0x6D, 0x00, 0x65, 0x00, 0x6E, 0x00, 0x74, 0x00,
			0x11, 0x01, 0x0A, 0x00,
			0xF7)
		w.Expect(&bxml.Element{Name: bxml.QName{Local: "root"}, Content: []bxml.Node{
			bxml.Value{Type: bxml.SQLNVarChar, V: "\n\t"},
			bxml.PI{Target: "pi", Data: "text"},
			bxml.Value{Type: bxml.SQLNVarChar, V: "\n\t"},
			bxml.Comment{Text: "comment"},
			bxml.Value{Type: bxml.SQLNVarChar, V: "\n"},
		}})
		w.SetVersion(1)
	})

	s.read(v1, "example-of-3-2", "The fragment of 3.2, token for token, after a header: <prefix:localName xmlns:prefix=\"ns\"/>. The declaration's name and qname are defined between the element's qname and ATTRIBUTE-TOKEN.", "3.2, 2.1.7", nil, func(w *W) {
		ns := w.NameDef("ns")
		prefix := w.NameDef("prefix")
		local := w.NameDef("localName")
		w.Element(w.QNameDef(ns, prefix, local))
		x := w.NameDef("xmlns:prefix")
		w.Attribute(w.QNameDef(0, x, 0))
		w.String(bxml.SQLNVarChar, "ns")
		w.EndAttributes()
		w.EndElement()
	})

	s.read(v1, "example-of-2-3-5", "The decimal of 2.3.5, byte for byte: 07 06 04 01 5E 0D 03 00 is 20.003 with a scale of 4, in a 4-byte integer.", "2.3.5", nil, func(w *W) {
		in(w, func() {
			w.Atom(bxml.SQLDecimal, []byte{0x07, 0x06, 0x04, 0x01, 0x5E, 0x0D, 0x03, 0x00}, bxml.Dec(6, 4, false, "200030"))
		})
	})
	s.read(v1, "example-of-2-3-5-in-16-bytes", "The same decimal as 2.3.5 first gives it: the integer in 16 bytes, 5E 0D 03 00 and twelve of zero, the maximum precision, scale 4, sign 1.", "2.3.5", nil, func(w *W) {
		in(w, func() {
			p := append([]byte{19, 38, 4, 1, 0x5E, 0x0D, 0x03}, make([]byte, 13)...)
			w.Atom(bxml.SQLDecimal, p, bxml.Dec(38, 4, false, "200030"))
		})
	})
	s.read(v1, "example-of-2-3-6", "The money of 2.3.6: 10.3001 is stored as 103001.", "2.3.6", nil, func(w *W) {
		in(w, func() { w.Atom(bxml.SQLMoney, []byte{0x59, 0x92, 0x01, 0, 0, 0, 0, 0}, int64(103001)) })
	})
	s.read(v1, "example-of-2-3-11-negative-zone", "The first date of 2.3.11: 2003-11-9 with the time zone -4:30 is a TimeZoneAdj of +270.", "2.3.11", nil, func(w *W) {
		in(w, func() { w.Date(bxml.DateParts{Year: 2003, Month: 11, Day: 9, TimeZoneAdj: 270}) })
	})
	s.read(v1, "example-of-2-3-11-positive-zone", "The second date of 2.3.11: 2003-11-9 with the time zone +4:30 is a TimeZoneAdj of -270.", "2.3.11", nil, func(w *W) {
		in(w, func() { w.Date(bxml.DateParts{Year: 2003, Month: 11, Day: 9, TimeZoneAdj: -270}) })
	})
	s.read(v1, "example-of-2-3-14", "The TimeTicks of 2.3.14: 1080000, which 00:59:59.999 and 01:00:00.000 both give. The tree holds the ticks, not a time rounded from them.", "2.3.14", nil, func(w *W) {
		in(w, func() { w.DateTime(bxml.DateTime{DayTicks: 0, TimeTicks: 1080000}) })
	})
	s.read(v1, "example-of-2-3-17", "The bytes of 2.3.17, 42 AC EF, as an XSD-BINHEX: the tree holds the bytes.", "2.3.17", nil, func(w *W) {
		in(w, func() { w.Binary(bxml.XSDBinHex, []byte{0x42, 0xAC, 0xEF}) })
	})

	s.read(v1, "ssas-message", "A message as the protocol might send one, with made-up names: a SOAP envelope and a row whose cells are of the types [MS-SSAS] 2.1.5 lists, one of each, the namespaces declared as attributes.", "[MS-SSAS] 2.1.5; 2.1.6, 2.1.7", nil, func(w *W) {
		soap := "http://schemas.example.org/soap/envelope/"
		rows := "urn:example:rowset"
		w.Element(w.QName(soap, "soap", "Envelope"))
		w.Attribute(w.QName("", "xmlns:soap", ""))
		w.String(bxml.SQLNVarChar, soap)
		w.EndAttributes()
		w.Element(w.QName(soap, "soap", "Body"))
		w.Element(w.QName(rows, "", "root"))
		w.Attribute(w.QName("", "xmlns", ""))
		w.String(bxml.SQLNVarChar, rows)
		w.EndAttributes()
		w.Element(w.QName(rows, "", "row"))
		cell := func(name string, f func()) {
			w.Element(w.QName(rows, "", name))
			f()
			w.EndElement()
		}
		cell("Flag", func() { w.Bool(1) })
		cell("Tiny", func() { w.Int(bxml.SQLTinyInt, -7) })
		cell("Short", func() { w.Int(bxml.SQLSmallInt, -700) })
		cell("Int", func() { w.Int(bxml.SQLInt, 70000) })
		cell("Long", func() { w.Int(bxml.SQLBigInt, 7000000000) })
		cell("UTiny", func() { w.Uint(bxml.XSDByte, 200) })
		cell("UShort", func() { w.Uint(bxml.XSDUnsignedShort, 60000) })
		cell("UInt", func() { w.Uint(bxml.XSDUnsignedInt, 4000000000) })
		cell("ULong", func() { w.Uint(bxml.XSDUnsignedLong, 10000000000000000000) })
		cell("Real", func() { w.Real(0x3FC00000) })
		cell("Float", func() { w.Float(0x3FB999999999999A) })
		cell("Amount", func() { w.Int(bxml.SQLMoney, 103001) })
		cell("When", func() { w.DateTime(bxml.DateTime{DayTicks: 45000, TimeTicks: 12960000}) })
		cell("Id", func() { w.UUID([16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}) })
		cell("Name", func() { w.String(bxml.SQLNVarChar, "Made-up Name") })
		cell("Code", func() { w.String(bxml.SQLNChar, "AB") })
		cell("Notes", func() { w.String(bxml.SQLNText, "made-up notes") })
		cell("Picture", func() { w.Binary(bxml.SQLBinary, []byte{0x42, 0xAC, 0xEF}) })
		w.EndElement()
		w.EndElement()
		w.EndElement()
		w.EndElement()
	})
}

func headers(s *set) {
	s.group = "The header"
	const sec = "2.1.1"

	s.read(v1, "empty-content", "The shortest document: the five bytes of the header and no content. The grammar's content may be nothing.", "2.1.1, 2.1.5", nil, func(w *W) {})
	s.read(v2, "version-2", "Version 2: the header with a version byte of 2 and no content.", sec, nil, func(w *W) {})
	s.read(v1, "one-element", "One empty element, its name defined at the root level.", "2.1.6, 2.2", nil, root)
	s.read(v2, "one-element-version-2", "The same element in a document of version 2: the structures of section 2 hold for both versions.", "2, 2.1.1", nil, root)

	hdr := func(p ...byte) func(w *W) {
		return func(w *W) { w.Raw(p...); root(w) }
	}
	s.refuse(bare, "no-bytes", "A document of no bytes.", sec, "the document is empty, and 2.1.1 has it start with the signature DF FF", nil, func(w *W) {})
	s.refuse(bare, "signature-first-byte-only", "The document ends after DF.", sec, "the document ends inside the signature (2.1.1)", nil, func(w *W) { w.Raw(0xDF) })
	s.refuse(bare, "signature-only", "The document ends after the signature.", sec, "the document ends before the version byte (2.1.1)", nil, func(w *W) { w.Raw(0xDF, 0xFF) })
	s.refuse(bare, "ends-after-version", "The document ends after the version byte.", sec, "the document ends before the encoding (2.1.1)", nil, func(w *W) { w.Raw(0xDF, 0xFF, 1) })
	s.refuse(bare, "ends-inside-encoding", "The document ends after the first byte of the encoding.", sec, "the document ends inside the encoding (2.1.1)", nil, func(w *W) { w.Raw(0xDF, 0xFF, 1, 0xB0) })
	s.refuse(bare, "signature-first-byte-wrong", "The signature is DE FF, then a whole document.", sec, "the signature is DE FF, and 2.1.1 has it DF FF", nil, hdr(0xDE, 0xFF, 1, 0xB0, 4))
	s.refuse(bare, "signature-second-byte-wrong", "The signature is DF FE, then a whole document.", sec, "the signature is DF FE, and 2.1.1 has it DF FF", nil, hdr(0xDF, 0xFE, 1, 0xB0, 4))
	s.refuse(bare, "signature-bytes-swapped", "The signature is FF DF, then a whole document.", sec, "the signature is FF DF, and 2.1.1 has it DF FF", nil, hdr(0xFF, 0xDF, 1, 0xB0, 4))
	s.refuse(bare, "signature-missing", "A document that begins at its version byte.", sec, "the document starts 01 B0, and 2.1.1 has it start with the signature DF FF", nil, hdr(1, 0xB0, 4))
	s.refuse(bare, "text-xml", "Text XML in UTF-8, <root/>, where binary XML is expected.", sec, "the document starts 3C 72, and 2.1.1 has it start with the signature DF FF", nil, func(w *W) { w.Raw([]byte("<root/>")...) })
	s.refuse(bare, "version-0", "A version byte of 0, then a whole document. 2.1.1 lets a parser read it as version 1; the decoder does not.", sec, "the version byte is 0: 2.1.1 has it 1 or 2, and the decoder does not take the MAY that reads 0 as 1", nil, hdr(0xDF, 0xFF, 0, 0xB0, 4))
	s.refuse(bare, "version-0-empty-content", "A version byte of 0 and no content.", sec, "the version byte is 0: 2.1.1 has it 1 or 2, and the decoder does not take the MAY that reads 0 as 1", nil, func(w *W) { w.Raw(0xDF, 0xFF, 0, 0xB0, 4) })
	s.refuse(bare, "version-3", "A version byte of 3, then a whole document.", sec, "the version byte is 3, and 2.1.1 has it 1 or 2", nil, hdr(0xDF, 0xFF, 3, 0xB0, 4))
	s.refuse(bare, "version-255", "A version byte of 255, then a whole document.", sec, "the version byte is 255, and 2.1.1 has it 1 or 2", nil, hdr(0xDF, 0xFF, 0xFF, 0xB0, 4))
	s.refuse(bare, "encoding-big-endian", "The encoding as 04 B0: 1200 with its bytes the other way about.", sec, "the encoding is 04 B0, and 2.1.1 has it B0 04", nil, hdr(0xDF, 0xFF, 1, 4, 0xB0))
	s.refuse(bare, "encoding-1201", "The encoding as B1 04: code page 1201, UTF-16 big-endian.", sec, "the encoding is B1 04, and 2.1.1 has it B0 04", nil, hdr(0xDF, 0xFF, 1, 0xB1, 4))
	s.refuse(bare, "encoding-65001", "The encoding as E9 FD: code page 65001, UTF-8.", sec, "the encoding is E9 FD, and 2.1.1 has it B0 04", nil, hdr(0xDF, 0xFF, 1, 0xE9, 0xFD))
	s.refuse(bare, "encoding-0", "The encoding as 00 00.", sec, "the encoding is 00 00, and 2.1.1 has it B0 04", nil, hdr(0xDF, 0xFF, 1, 0, 0))
	s.refuse(bare, "encoding-second-byte-wrong", "The encoding as B0 05.", sec, "the encoding is B0 05, and 2.1.1 has it B0 04", nil, hdr(0xDF, 0xFF, 2, 0xB0, 5))
}

func xmldecls(s *set) {
	s.group = "The XML declaration"
	const sec = "2.1.2"

	s.read(v1, "xmldecl-version-only", "An XML declaration with a version, no ENCODING-TOKEN and a standalone byte of 0, and no content after it.", sec, nil, func(w *W) { w.XMLDecl("1.0", nil, 0) })
	s.read(v1, "xmldecl-standalone-yes", "A standalone byte of 1, then an element.", sec, nil, func(w *W) { w.XMLDecl("1.0", nil, 1); root(w) })
	s.read(v1, "xmldecl-standalone-no", "A standalone byte of 2, then an element.", sec, nil, func(w *W) { w.XMLDecl("1.0", nil, 2); root(w) })
	s.read(v1, "xmldecl-encoding", "A declaration with ENCODING-TOKEN and the text \"utf-16\".", sec, nil, func(w *W) { w.XMLDecl("1.0", str("utf-16"), 0); root(w) })
	s.read(v1, "xmldecl-encoding-utf-8", "An encoding of \"UTF-8\" with standalone yes: the declaration keeps what the text document said, and says nothing of how the binary document is read.", sec, nil, func(w *W) { w.XMLDecl("1.0", str("UTF-8"), 1); root(w) })
	s.read(v1, "xmldecl-encoding-empty", "ENCODING-TOKEN and a textdata of no characters: the encoding is the empty string, not null.", sec, nil, func(w *W) { w.XMLDecl("1.0", str(""), 0); root(w) })
	s.read(v1, "xmldecl-version-empty", "A version of no characters: the grammar's textdata may be empty.", sec, nil, func(w *W) { w.XMLDecl("", nil, 0); root(w) })
	s.read(v1, "xmldecl-version-1-1", "A version of \"1.1\": the text is kept as it is.", sec, nil, func(w *W) { w.XMLDecl("1.1", nil, 0); root(w) })
	s.read(v2, "xmldecl-version-2-document", "A declaration in a document of version 2.", sec, nil, func(w *W) { w.XMLDecl("1.0", str("utf-16"), 2); root(w) })
	s.read(v1, "xmldecl-then-comment", "A declaration, then a comment, then an element: the comment is the first node of the content.", "2.1.1, 2.1.2", nil, func(w *W) { w.XMLDecl("1.0", nil, 0); w.Comment("c"); root(w) })
	s.read(v1, "xmldecl-then-value", "A declaration and then an atomic value whose token, 01, is also a standalone byte: the first 01 is the standalone, the second the SQL-SMALLINT.", "2.1.2", nil, func(w *W) { w.XMLDecl("1.0", nil, 1); w.Int(bxml.SQLSmallInt, 2) })

	s.refuse(v1, "xmldecl-standalone-3", "A standalone byte of 3.", sec, "the standalone byte is 3, and 2.1.2 has it 0, 1 or 2", nil, func(w *W) { w.XMLDecl("1.0", nil, 3); root(w) })
	s.refuse(v1, "xmldecl-standalone-255", "A standalone byte of 255.", sec, "the standalone byte is 255, and 2.1.2 has it 0, 1 or 2", nil, func(w *W) { w.XMLDecl("1.0", nil, 255); root(w) })
	s.refuse(v1, "xmldecl-no-standalone", "The document ends after the declaration's version.", sec, "the document ends before the standalone byte (2.1.2)", nil, func(w *W) { w.Raw(bxml.TokXMLDecl); w.Text("1.0") })
	s.refuse(v1, "xmldecl-content-where-standalone", "A declaration without its standalone byte, and then an element with its name's definition: NAMEDEF-TOKEN stands where the standalone byte must.", sec, "the standalone byte is 240, and 2.1.2 has it 0, 1 or 2", nil, func(w *W) {
		w.Raw(bxml.TokXMLDecl)
		w.Text("1.0")
		root(w)
	})
	s.refuse(v1, "xmldecl-two-encodings", "ENCODING-TOKEN twice in one declaration.", sec, "the standalone byte is 253 (a second ENCODING-TOKEN), and 2.1.2 has one at most", nil, func(w *W) {
		w.Raw(bxml.TokXMLDecl)
		w.Text("1.0")
		w.Raw(bxml.TokEncoding)
		w.Text("utf-16")
		w.Raw(bxml.TokEncoding)
		w.Text("utf-16")
		w.Raw(0)
	})
	s.refuse(v1, "xmldecl-twice", "Two XML declarations.", "2.1.1", "a second XMLDECL-TOKEN: the grammar of 2.1.1 has one declaration at most, and content has none", nil, func(w *W) { w.XMLDecl("1.0", nil, 0); w.XMLDecl("1.0", nil, 0); root(w) })
	s.refuse(v1, "xmldecl-after-comment", "A comment and then the XML declaration.", "2.1.1", "XMLDECL-TOKEN after a comment: the grammar of 2.1.1 has the declaration before any misc", nil, func(w *W) { w.Comment("c"); w.XMLDecl("1.0", nil, 0); root(w) })
	s.refuse(v1, "xmldecl-after-name-definition", "A name's definition and then the XML declaration. A definition is metadata, so misc.", "2.1.1", "XMLDECL-TOKEN after NAMEDEF-TOKEN: the grammar of 2.1.1 has the declaration before any misc", nil, func(w *W) { w.NameDef("root"); w.XMLDecl("1.0", nil, 0) })
	s.refuse(v1, "xmldecl-after-extension", "An extension and then the XML declaration.", "2.1.1, 2.1.10", "XMLDECL-TOKEN after an extension: the grammar of 2.1.1 has the declaration before any misc", r(rExtensionPlace), func(w *W) { w.Extension([]byte{1, 2}); w.XMLDecl("1.0", nil, 0); root(w) })
	s.refuse(v1, "xmldecl-after-element", "An element and then the XML declaration.", "2.1.1", "XMLDECL-TOKEN in content (2.1.5)", nil, func(w *W) { root(w); w.XMLDecl("1.0", nil, 0) })
	s.refuse(v1, "xmldecl-inside-element", "The XML declaration inside an element.", "2.1.5", "XMLDECL-TOKEN in content (2.1.5)", nil, func(w *W) { in(w, func() { w.XMLDecl("1.0", nil, 0) }) })
	s.refuse(v1, "encoding-token-alone", "ENCODING-TOKEN and a textdata with no XML declaration before them.", "2.1.1", "ENCODING-TOKEN outside an XML declaration (2.1.2)", nil, func(w *W) { w.Raw(bxml.TokEncoding); w.Text("utf-16"); root(w) })
	s.refuse(v1, "xmldecl-ends-inside-version", "The document ends inside the declaration's version.", sec, "the document ends inside the XML declaration's version (2.1.2)", nil, func(w *W) { w.Raw(bxml.TokXMLDecl, 3); w.Units('1', '.') })
	s.refuse(v1, "xmldecl-ends-inside-encoding", "The document ends inside the declaration's encoding.", sec, "the document ends inside the XML declaration's encoding (2.1.2)", nil, func(w *W) {
		w.Raw(bxml.TokXMLDecl)
		w.Text("1.0")
		w.Raw(bxml.TokEncoding, 6)
		w.Units('u', 't', 'f')
	})
}

func rootLevel(s *set) {
	s.group = "The root level"
	const sec = "2.1.5"

	s.read(v1, "root-no-element", "A comment and nothing else: a document with no element.", sec, nil, func(w *W) { w.Comment("alone") })
	s.read(v1, "root-two-elements", "Two elements at the root level.", sec, nil, func(w *W) {
		w.Element(w.QName("", "", "a"))
		w.EndElement()
		w.Element(w.QName("", "", "b"))
		w.EndElement()
	})
	s.read(v1, "root-same-element-twice", "One qname used by two elements at the root level.", sec, nil, func(w *W) { root(w); root(w) })
	s.read(v1, "root-atomic-value", "An atomic value at the root level and nothing else.", sec, nil, func(w *W) { w.Int(bxml.SQLInt, 7) })
	s.read(v1, "root-text", "An SQL-NVARCHAR at the root level, with no name defined anywhere in the document.", sec, nil, func(w *W) { w.String(bxml.SQLNVarChar, "text") })
	s.read(v1, "root-values-around-element", "A value, an element and a value at the root level.", sec, nil, func(w *W) {
		w.String(bxml.SQLNVarChar, "before")
		root(w)
		w.Int(bxml.SQLInt, 2)
	})
	s.read(v1, "root-cdata", "A CDATA section at the root level.", sec, nil, func(w *W) { w.CData("text"); w.CDataEnd() })
	s.read(v1, "root-comments-around-element", "A comment before the root element and one after it.", "2.1.1, 2.1.5", nil, func(w *W) { w.Comment("before"); root(w); w.Comment("after") })
	s.read(v1, "root-white-space-around-element", "Values of white space before and after the root element: each is a value of the tree.", sec, nil, func(w *W) {
		w.String(bxml.SQLNVarChar, "\n")
		root(w)
		w.String(bxml.SQLNVarChar, "\r\n ")
	})
	s.read(v1, "root-names-only", "Names and a qname defined, and nothing that uses them: the content is empty.", "2.1.5, 2.2", nil, func(w *W) { w.QName("ns", "p", "root") })

	s.refuse(v1, "endelement-at-root", "ENDELEMENT-TOKEN with no element open.", "2.1.6", "ENDELEMENT-TOKEN where no element is open (2.1.6)", nil, func(w *W) { w.Raw(bxml.TokEndElement) })
	s.refuse(v1, "endelement-after-root-element", "An element ended twice.", "2.1.6", "a second ENDELEMENT-TOKEN, where no element is open (2.1.6)", nil, func(w *W) { root(w); w.Raw(bxml.TokEndElement) })
	s.refuse(v1, "element-not-ended", "The document ends after an element's qname.", "2.1.6", "the document ends before ENDELEMENT-TOKEN (2.1.6)", nil, func(w *W) { w.Element(w.QName("", "", "root")) })
	s.refuse(v1, "inner-element-not-ended", "Two elements begun and one ended.", "2.1.6", "the document ends before the outer element's ENDELEMENT-TOKEN (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("", "", "a"))
		w.Element(w.QName("", "", "b"))
		w.EndElement()
	})
	s.refuse(v1, "zero-byte-after-content", "A whole document and then a byte of zero.", "2", "the byte 00 is no token of the grammar (2)", nil, func(w *W) { root(w); w.Raw(0) })
}

func elements(s *set) {
	s.group = "Elements"
	const sec = "2.1.6"

	s.read(v1, "element-in-element", "An element inside an element.", sec, nil, func(w *W) {
		w.Element(w.QName("", "", "outer"))
		w.Element(w.QName("", "", "inner"))
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "three-children", "Three child elements, two of them of one qname.", sec, nil, func(w *W) {
		w.Element(w.QName("", "", "list"))
		for _, n := range []string{"item", "other", "item"} {
			w.Element(w.QName("", "", n))
			w.EndElement()
		}
		w.EndElement()
	})
	s.read(v1, "mixed-content", "Text, an element and text inside an element.", "2.1.5, 2.1.6", nil, func(w *W) {
		w.Element(w.QName("", "", "p"))
		w.String(bxml.SQLNVarChar, "one ")
		w.Element(w.QName("", "", "b"))
		w.String(bxml.SQLNVarChar, "two")
		w.EndElement()
		w.String(bxml.SQLNVarChar, " three")
		w.EndElement()
	})
	s.read(v1, "two-values-side-by-side", "Two SQL-NVARCHARs side by side in an element: two values of the tree, not one.", "2.1.5", nil, func(w *W) {
		in(w, func() { w.String(bxml.SQLNVarChar, "ab"); w.String(bxml.SQLNVarChar, "cd") })
	})
	s.read(v1, "white-space-value", "An element whose only content is an SQL-NVARCHAR of white space: it is a value of the tree.", "2.1.5", nil, func(w *W) {
		in(w, func() { w.String(bxml.SQLNVarChar, " \t\r\n") })
	})
	s.read(v1, "values-of-different-types-side-by-side", "An SQL-INT, an SQL-NVARCHAR and an XSD-BOOLEAN side by side: three values, each with its type.", "2.1.5", nil, func(w *W) {
		in(w, func() { w.Int(bxml.SQLInt, 1); w.String(bxml.SQLNVarChar, "1"); w.Bool(1) })
	})
	s.read(v1, "nested-100-deep", "One hundred elements, each inside the one before: the deepest a case goes.", "2, 2.1.6", nil, func(w *W) {
		q := w.QName("", "", "d")
		for i := 0; i < 100; i++ {
			w.Element(q)
		}
		w.String(bxml.SQLNVarChar, "bottom")
		for i := 0; i < 100; i++ {
			w.EndElement()
		}
	})
	s.read(v1, "element-name-not-ascii", "An element whose local name is not ASCII: U+00E9, U+4E2D, U+0416.", "2.2.1, 2.3.8", nil, func(w *W) {
		w.Element(w.QName("", "", "\u00e9\u4e2d\u0416"))
		w.EndElement()
	})
	s.read(v1, "element-name-past-u-ffff", "An element whose local name is one character past U+FFFF, U+1F600: the name's length is 2.", "2.2.1, 2.3.8", r(rCodeUnits), func(w *W) {
		w.Element(w.QName("", "", "\U0001F600"))
		w.EndElement()
	})
	s.read(v1, "element-name-128-characters", "A local name of 128 characters: its length takes two bytes.", "2.2.1, 2.3.2", nil, func(w *W) {
		w.Element(w.QName("", "", strings.Repeat("n", 128)))
		w.EndElement()
	})
	s.read(v1, "element-empty-local-name", "An element whose qname is three names of 0. The grammar allows the definition and no rule of section 2 forbids its use.", "2.2.3, 2.1.6", r(rEmptyName), func(w *W) {
		w.Element(w.QNameDef(0, 0, 0))
		w.EndElement()
	})

	s.refuse(v1, "element-qname-0", "An element whose qname is 0, with a qname defined.", "2.2.4", "the qname 0: 2.2.4 has 0 invalid", nil, func(w *W) {
		w.QName("", "", "root")
		w.Element(0)
		w.EndElement()
	})
	s.refuse(v1, "element-qname-not-defined", "An element whose qname is 2 when one qname is defined.", "2.2.4", "the qname 2 is not defined (2.2.4)", nil, func(w *W) {
		w.QName("", "", "root")
		w.Element(2)
		w.EndElement()
	})
	s.refuse(v1, "element-qname-none-defined", "An element whose qname is 1 when none is defined.", "2.2.4", "the qname 1 is not defined (2.2.4)", nil, func(w *W) {
		w.Element(1)
		w.EndElement()
	})
	s.refuse(v1, "element-qname-defined-after-use", "An element whose qname is defined inside it, after ELEMENT-TOKEN used its number.", "2.2.4", "the qname 1 is used before it is defined (2.2.4)", nil, func(w *W) {
		n := w.NameDef("root")
		w.Element(1)
		w.QNameDef(0, 0, n)
		w.EndElement()
	})
	s.refuse(v1, "element-ends-after-token", "The document ends after ELEMENT-TOKEN.", sec, "the document ends before the element's qname (2.1.6)", nil, func(w *W) {
		w.QName("", "", "root")
		w.Raw(bxml.TokElement)
	})
}

func attributes(s *set) {
	s.group = "Attributes"
	const sec = "2.1.6"

	at := func(w *W, f func()) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		f()
	}
	s.read(v1, "attribute-one-value", "An attribute with one SQL-NVARCHAR.", sec, nil, func(w *W) {
		at(w, func() { w.String(bxml.SQLNVarChar, "value") })
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-no-value", "An attribute with no atomic value: the tree has no value for it, and no empty string.", sec, nil, func(w *W) {
		at(w, func() {})
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-empty-string", "An attribute whose one value is an SQL-NVARCHAR of no characters: one value, which is not the same as none.", sec, nil, func(w *W) {
		at(w, func() { w.String(bxml.SQLNVarChar, "") })
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-two-values", "An attribute with two SQL-NVARCHARs: the tree holds both, apart.", sec, nil, func(w *W) {
		at(w, func() { w.String(bxml.SQLNVarChar, "one"); w.String(bxml.SQLNVarChar, "two") })
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-four-values-of-different-types", "An attribute with an SQL-INT, an SQL-NVARCHAR, an XSD-BOOLEAN and an SQL-FLOAT, in that order.", sec, nil, func(w *W) {
		at(w, func() {
			w.Int(bxml.SQLInt, -1)
			w.String(bxml.SQLNVarChar, " ")
			w.Bool(0)
			w.Float(0x3FF8000000000000)
		})
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "two-attributes", "Two attributes, in the document's order, which is not the order of their names.", sec, nil, func(w *W) {
		e, b, a := w.QName("", "", "e"), w.QName("", "", "b"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(b)
		w.String(bxml.SQLNVarChar, "1")
		w.Attribute(a)
		w.String(bxml.SQLNVarChar, "2")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "three-attributes-middle-without-value", "Three attributes, the middle one with no value: ATTRIBUTE-TOKEN follows an attribute's qname at once.", sec, nil, func(w *W) {
		e, a, b, c := w.QName("", "", "e"), w.QName("", "", "a"), w.QName("", "", "b"), w.QName("", "", "c")
		w.Element(e)
		w.Attribute(a)
		w.Int(bxml.SQLInt, 1)
		w.Attribute(b)
		w.Attribute(c)
		w.Int(bxml.SQLInt, 3)
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-then-content", "An element with an attribute and then content: a value and a child.", sec, nil, func(w *W) {
		c := w.QName("", "", "child")
		at(w, func() { w.String(bxml.SQLNVarChar, "x") })
		w.EndAttributes()
		w.String(bxml.SQLNVarChar, "text")
		w.Element(c)
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "attribute-value-then-same-value-in-content", "An attribute's value, ENDATTRIBUTES-TOKEN, and a value of the same type and bytes as content: the token alone says whose it is.", sec, nil, func(w *W) {
		at(w, func() { w.Int(bxml.SQLSmallInt, 5) })
		w.EndAttributes()
		w.Int(bxml.SQLSmallInt, 5)
		w.EndElement()
	})
	s.read(v1, "attributes-on-parent-and-child", "An attribute on an element and the same attribute's qname on its child.", sec, nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.String(bxml.SQLNVarChar, "outer")
		w.EndAttributes()
		w.Element(e)
		w.Attribute(a)
		w.String(bxml.SQLNVarChar, "inner")
		w.EndAttributes()
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "attribute-qname-is-element-qname", "An attribute that uses the very qname of its element.", sec, nil, func(w *W) {
		q := w.QName("", "", "same")
		w.Element(q)
		w.Attribute(q)
		w.String(bxml.SQLNVarChar, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-twice", "Two attributes of one qname on one element, with different values. Section 2 has no rule against it.", sec, r(rSameAttribute), func(w *W) {
		at(w, func() { w.String(bxml.SQLNVarChar, "first") })
		w.Attribute(w.QName("", "", "a"))
		w.String(bxml.SQLNVarChar, "second")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "twenty-attributes", "Twenty attributes on one element, each with an SQL-INT.", sec, nil, func(w *W) {
		var q []int
		e := w.QName("", "", "e")
		for i := 0; i < 20; i++ {
			q = append(q, w.QName("", "", fmt.Sprintf("a%d", i)))
		}
		w.Element(e)
		for i, a := range q {
			w.Attribute(a)
			w.Int(bxml.SQLInt, int64(i))
		}
		w.EndAttributes()
		w.EndElement()
	})

	s.refuse(v1, "endattributes-without-attribute", "An element's qname and then ENDATTRIBUTES-TOKEN, with no attribute.", sec, "ENDATTRIBUTES-TOKEN after no attribute: the grammar of 2.1.6 has it only after one attribute or more", r(rEndAttributes), func(w *W) {
		w.Element(w.QName("", "", "e"))
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "attribute-without-endattributes", "An attribute with a value and then ENDELEMENT-TOKEN.", sec, "ENDELEMENT-TOKEN among attributes: 2.1.6 has attributes followed by ENDATTRIBUTES-TOKEN", nil, func(w *W) {
		at(w, func() { w.String(bxml.SQLNVarChar, "x") })
		w.EndElement()
	})
	s.refuse(v1, "attribute-without-value-or-endattributes", "An attribute with no value and then ENDELEMENT-TOKEN.", sec, "ENDELEMENT-TOKEN among attributes: 2.1.6 has attributes followed by ENDATTRIBUTES-TOKEN", nil, func(w *W) {
		at(w, func() {})
		w.EndElement()
	})
	s.refuse(v1, "element-among-attributes", "An attribute and then a child element, with no ENDATTRIBUTES-TOKEN between.", sec, "ELEMENT-TOKEN among attributes: 2.1.6 has attributes followed by ENDATTRIBUTES-TOKEN", nil, func(w *W) {
		c := w.QName("", "", "child")
		at(w, func() { w.String(bxml.SQLNVarChar, "x") })
		w.Element(c)
		w.EndElement()
		w.EndElement()
	})
	s.refuse(v1, "comment-among-attributes", "A comment between two attributes.", sec, "COMMENT-TOKEN among attributes: the grammar of 2.1.6 has only metadata and atomic values there", nil, func(w *W) {
		b := w.QName("", "", "b")
		at(w, func() {})
		w.Comment("c")
		w.Attribute(b)
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "pi-among-attributes", "A processing instruction after an attribute's value, before ENDATTRIBUTES-TOKEN.", sec, "PI-TOKEN among attributes: the grammar of 2.1.6 has only metadata and atomic values there", nil, func(w *W) {
		n := w.Name("pi")
		at(w, func() { w.String(bxml.SQLNVarChar, "x") })
		w.PI(n, "data")
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "cdata-among-attributes", "A CDATA section as an attribute's value.", sec, "CDATA-TOKEN among attributes: the grammar of 2.1.6 has only metadata and atomic values there", nil, func(w *W) {
		at(w, func() { w.CData("x"); w.CDataEnd() })
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "attribute-after-endattributes", "An attribute after ENDATTRIBUTES-TOKEN.", sec, "ATTRIBUTE-TOKEN in content (2.1.5)", nil, func(w *W) {
		at(w, func() {})
		w.EndAttributes()
		w.Attribute(w.QName("", "", "b"))
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "attribute-after-content", "An attribute after an element's first value.", sec, "ATTRIBUTE-TOKEN in content (2.1.5)", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.String(bxml.SQLNVarChar, "text")
		w.Attribute(a)
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "attribute-at-root", "ATTRIBUTE-TOKEN at the root level.", sec, "ATTRIBUTE-TOKEN in content (2.1.5)", nil, func(w *W) {
		w.Attribute(w.QName("", "", "a"))
		w.String(bxml.SQLNVarChar, "x")
	})
	s.refuse(v1, "endattributes-at-root", "ENDATTRIBUTES-TOKEN at the root level.", sec, "ENDATTRIBUTES-TOKEN in content (2.1.5)", nil, func(w *W) { w.EndAttributes(); root(w) })
	s.refuse(v1, "endattributes-twice", "ENDATTRIBUTES-TOKEN twice after an attribute.", sec, "a second ENDATTRIBUTES-TOKEN, in content (2.1.5)", nil, func(w *W) {
		at(w, func() {})
		w.EndAttributes()
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "endattributes-in-content", "ENDATTRIBUTES-TOKEN after an element's first value, with no attribute.", sec, "ENDATTRIBUTES-TOKEN in content (2.1.5)", nil, func(w *W) {
		in(w, func() { w.String(bxml.SQLNVarChar, "x"); w.EndAttributes() })
	})
	s.refuse(v1, "attribute-qname-0", "An attribute whose qname is 0.", "2.2.4", "the qname 0: 2.2.4 has 0 invalid", nil, func(w *W) {
		w.Element(w.QName("", "", "e"))
		w.Attribute(0)
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "attribute-qname-not-defined", "An attribute whose qname is 2 when one qname is defined.", "2.2.4", "the qname 2 is not defined (2.2.4)", nil, func(w *W) {
		w.Element(w.QName("", "", "e"))
		w.Attribute(2)
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "attribute-ends-after-token", "The document ends after ATTRIBUTE-TOKEN.", sec, "the document ends before the attribute's qname (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("", "", "e"))
		w.Raw(bxml.TokAttribute)
	})
	s.refuse(v1, "ends-before-endattributes", "The document ends after an attribute's value.", sec, "the document ends before ENDATTRIBUTES-TOKEN (2.1.6)", nil, func(w *W) {
		at(w, func() { w.String(bxml.SQLNVarChar, "x") })
	})
}
