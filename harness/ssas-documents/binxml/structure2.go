package binxml

import (
	"fmt"
	"strings"

	"ssas-documents/bxml"
)

const nv = bxml.SQLNVarChar

func names(s *set) {
	s.group = "Names and qnames, and where they are defined"

	s.read(v1, "name-defined-before-first-attribute", "An attribute's name and qname defined between the element's qname and ATTRIBUTE-TOKEN: the grammar's attribute begins with metadata.", "2.1.6, 2.2", nil, func(w *W) {
		w.Element(w.QName("", "", "e"))
		w.Attribute(w.QName("", "", "a"))
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "name-defined-between-attributes", "The second attribute's name and qname defined after the first attribute's value.", "2.1.6, 2.2", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.String(nv, "1")
		w.Attribute(w.QName("", "", "b"))
		w.String(nv, "2")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "name-defined-between-values", "A name and a qname defined between the two atomic values of one attribute, and used by a child element.", "2.1.6, 2.2", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.String(nv, "one")
		c := w.QName("", "", "child")
		w.String(nv, "two")
		w.EndAttributes()
		w.Element(c)
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "name-defined-before-attribute-value", "A name defined between an attribute's qname and its only value.", "2.1.6, 2.2", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.NameDef("later")
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "name-defined-before-endattributes", "A name and a qname defined after the last attribute's value, before ENDATTRIBUTES-TOKEN, and used by a child element.", "2.1.6, 2.2", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.String(nv, "x")
		c := w.QName("", "", "child")
		w.EndAttributes()
		w.Element(c)
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "name-defined-after-element-qname", "A name defined right after an element's qname, and then content with no attribute: metadata there need not begin an attribute.", "2.1.6, 2.2", nil, func(w *W) {
		w.Element(w.QName("", "", "e"))
		c := w.QName("", "", "child")
		w.String(nv, "text")
		w.Element(c)
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "name-defined-in-content", "A child's name and qname defined inside its parent, after a value.", "2.1.5, 2.2", nil, func(w *W) {
		w.Element(w.QName("", "", "e"))
		w.String(nv, "text")
		w.Element(w.QName("", "", "child"))
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "name-defined-after-root-element", "A name defined after the last element, and never used.", "2.1.5, 2.2", nil, func(w *W) { root(w); w.NameDef("late") })
	s.read(v1, "name-defined-not-used", "Three names defined and only the third used.", "2.2.1", nil, func(w *W) {
		w.NameDef("first")
		w.NameDef("second")
		w.Element(w.QNameDef(0, 0, w.NameDef("third")))
		w.EndElement()
	})
	s.read(v1, "qname-defined-not-used", "Two qnames defined and only the second used.", "2.2.3", nil, func(w *W) {
		a, b := w.NameDef("a"), w.NameDef("b")
		w.QNameDef(0, 0, a)
		w.Element(w.QNameDef(0, 0, b))
		w.EndElement()
	})
	s.read(v1, "name-defined-twice", "One string defined as two names: each definition takes the next number, and both numbers name it.", "2.2.1", nil, func(w *W) {
		w.NameDef("same")
		n := w.NameDef("same")
		w.Element(w.QNameDef(0, 0, n))
		w.Element(w.QNameDef(0, 0, 1))
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "qname-defined-twice", "One triplet defined as two qnames, and each used.", "2.2.3", nil, func(w *W) {
		n := w.NameDef("e")
		q1 := w.QNameDef(0, 0, n)
		q2 := w.QNameDef(0, 0, n)
		w.Element(q2)
		w.Element(q1)
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "name-in-two-qnames", "One name that is the local name of one qname and the prefix of another.", "2.2.3", nil, func(w *W) {
		x, ns, y := w.NameDef("x"), w.NameDef("ns"), w.NameDef("y")
		w.Element(w.QNameDef(0, 0, x))
		w.Element(w.QNameDef(ns, x, y))
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "name-as-uri-prefix-and-local", "A qname whose three names are one name.", "2.2.3", nil, func(w *W) {
		n := w.NameDef("n")
		w.Element(w.QNameDef(n, n, n))
		w.EndElement()
	})
	s.read(v1, "qname-three-different-names", "A qname of three different names, defined in the order local name, prefix, namespace URI, so that their numbers are 3, 2, 1 against the order the definition gives them in.", "2.2.3", nil, func(w *W) {
		local, prefix, uri := w.NameDef("local"), w.NameDef("prefix"), w.NameDef("uri")
		w.Element(w.QNameDef(uri, prefix, local))
		w.EndElement()
	})
	s.read(v1, "name-empty-defined", "NAMEDEF-TOKEN with a textdata of no characters: it takes the number 1 like any name, and the next name is 2.", "2.2.1", r(rEmptyName), func(w *W) {
		empty := w.NameDef("")
		n := w.NameDef("root")
		w.Element(w.QNameDef(empty, empty, n))
		w.EndElement()
	})
	s.read(v1, "qname-number-128", "128 qnames: the 127th is used in one byte and the 128th in two.", "2.2.4, 2.3.2", nil, func(w *W) {
		for i := 1; i <= 128; i++ {
			w.QNameDef(0, 0, w.NameDef(fmt.Sprintf("n%d", i)))
		}
		w.Element(127)
		w.Element(128)
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "name-number-128", "128 names: a qname defined with the 128th, whose number takes two bytes.", "2.2.2, 2.3.2", nil, func(w *W) {
		for i := 1; i <= 128; i++ {
			w.NameDef(fmt.Sprintf("n%d", i))
		}
		w.Element(w.QNameDef(0, 0, 128))
		w.EndElement()
	})
	s.read(v1, "qname-number-16384", "16,384 qnames: the 16,383rd is used in two bytes and the 16,384th in three.", "2.2.4, 2.3.2", nil, func(w *W) {
		x := w.NameDef("x")
		for i := 1; i <= 16383; i++ {
			w.QNameDef(0, 0, x)
		}
		w.QNameDef(0, 0, w.NameDef("last"))
		w.Element(16383)
		w.Element(16384)
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "name-number-16384", "16,384 names: a qname defined with the 16,384th, whose number takes three bytes.", "2.2.2, 2.3.2", nil, func(w *W) {
		for i := 1; i <= 16383; i++ {
			w.NameDef("x")
		}
		w.Element(w.QNameDef(0, 0, w.NameDef("last")))
		w.EndElement()
	})

	s.refuse(v1, "qname-name-not-defined", "A qname defined with the local name 2 when one name is defined.", "2.2.2", "the name 2 is not defined (2.2.2)", nil, func(w *W) {
		w.NameDef("root")
		w.Element(w.QNameDef(0, 0, 2))
		w.EndElement()
	})
	s.refuse(v1, "qname-name-none-defined", "A qname defined with the local name 1 when no name is defined.", "2.2.2", "the name 1 is not defined (2.2.2)", nil, func(w *W) { w.QNameDef(0, 0, 1) })
	s.refuse(v1, "qname-uri-not-defined", "A qname defined with the namespace URI 3 when two names are defined.", "2.2.2", "the name 3 is not defined (2.2.2)", nil, func(w *W) {
		p, l := w.NameDef("p"), w.NameDef("root")
		w.Element(w.QNameDef(3, p, l))
		w.EndElement()
	})
	s.refuse(v1, "qname-prefix-not-defined", "A qname defined with the prefix 3 when two names are defined.", "2.2.2", "the name 3 is not defined (2.2.2)", nil, func(w *W) {
		u, l := w.NameDef("ns"), w.NameDef("root")
		w.Element(w.QNameDef(u, 3, l))
		w.EndElement()
	})
	s.refuse(v1, "qname-name-defined-after", "A qname defined before its local name is.", "2.2.2", "the name 1 is used before it is defined (2.2.2)", nil, func(w *W) {
		w.QNameDef(0, 0, 1)
		w.NameDef("root")
		w.Element(1)
		w.EndElement()
	})
	s.refuse(v1, "element-qname-is-a-name-number", "Two names and one qname, and an element whose qname is 2: a name's number is not a qname's.", "2.2.4", "the qname 2 is not defined (2.2.4)", nil, func(w *W) {
		w.NameDef("other")
		w.QNameDef(0, 0, w.NameDef("root"))
		w.Element(2)
		w.EndElement()
	})
	s.refuse(v1, "namedef-ends-after-token", "The document ends after NAMEDEF-TOKEN.", "2.2.1", "the document ends before the name's length (2.2.1)", nil, func(w *W) { w.Raw(bxml.TokNameDef) })
	s.refuse(v1, "namedef-ends-inside-text", "The document ends one byte before the end of a name's text.", "2.2.1", "the document ends inside a name (2.2.1)", nil, func(w *W) { w.Raw(bxml.TokNameDef, 4, 'r', 0, 'o', 0, 'o', 0, 't') })
	s.refuse(v1, "qnamedef-ends-after-two-names", "The document ends after the second name of a qname's definition.", "2.2.3", "the document ends inside a qname's definition (2.2.3)", nil, func(w *W) {
		w.NameDef("root")
		w.Raw(bxml.TokQNameDef, 0, 0)
	})
	s.refuse(v1, "name-lone-surrogate", "A name whose text is a high surrogate and no low one.", "2.3.8", "a name's textdata is not well-formed UTF-16: D83D without its pair (2.3.8)", nil, func(w *W) {
		w.Raw(bxml.TokNameDef)
		w.TextUnits('a', 0xD83D)
		w.Raw(bxml.TokQNameDef, 0, 0, 1, bxml.TokElement, 1, bxml.TokEndElement)
	})
}

func flushes(s *set) {
	s.group = "FLUSH-DEFINED-NAME-TOKENS"
	const sec = "2.2"

	s.read(v1, "flush-numbers-start-at-1", "Two names and two qnames, an element of the second, a flush, then one new name and qname: the number 1 now names the new one, and the first element keeps its name.", sec, nil, func(w *W) {
		a, b := w.NameDef("a"), w.NameDef("b")
		w.QNameDef(0, 0, a)
		w.Element(w.QNameDef(0, 0, b))
		w.EndElement()
		w.Flush()
		w.Element(w.QNameDef(0, 0, w.NameDef("c")))
		w.EndElement()
	})
	s.read(v1, "flush-before-any-name", "A flush as the first thing after the header, when nothing is defined.", sec, nil, func(w *W) { w.Flush(); root(w) })
	s.read(v1, "flush-only", "A flush and nothing else: the content is empty.", sec, nil, func(w *W) { w.Flush() })
	s.read(v1, "flush-twice", "Two flushes side by side between two elements.", sec, nil, func(w *W) { root(w); w.Flush(); w.Flush(); root(w) })
	s.read(v1, "flush-after-root-element", "A flush as the last byte of the document.", sec, nil, func(w *W) { root(w); w.Flush() })
	s.read(v1, "flush-inside-element", "A flush inside an open element, then a child of new names. The open element is ended after the flush: ENDELEMENT-TOKEN names nothing.", sec, nil, func(w *W) {
		w.Element(w.QName("", "", "outer"))
		w.Flush()
		w.Element(w.QName("", "", "inner"))
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "flush-before-first-attribute", "A flush between an element's qname and its first attribute, whose names are defined after the flush.", "2.1.6, 2.2", nil, func(w *W) {
		w.Element(w.QName("", "", "e"))
		w.Flush()
		w.Attribute(w.QName("", "", "a"))
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "flush-between-attribute-values", "A flush between the two values of an attribute, then a second attribute of new names.", "2.1.6, 2.2", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.String(nv, "one")
		w.Flush()
		w.String(nv, "two")
		w.Attribute(w.QName("", "", "b"))
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "flush-between-content-values", "A flush between two values of an element's content.", sec, nil, func(w *W) {
		in(w, func() { w.Int(bxml.SQLInt, 1); w.Flush(); w.Int(bxml.SQLInt, 2) })
	})
	s.read(v1, "flush-then-same-names", "A flush, and then the same names defined again in another order: the numbers are the new ones.", sec, nil, func(w *W) {
		a, b := w.NameDef("a"), w.NameDef("b")
		w.Element(w.QNameDef(0, 0, a))
		w.QNameDef(0, 0, b)
		w.Flush()
		b, a = w.NameDef("b"), w.NameDef("a")
		w.QNameDef(0, 0, a)
		qb := w.QNameDef(0, 0, b)
		w.Element(1)
		w.EndElement()
		w.Element(qb)
		w.EndElement()
		w.EndElement()
	})

	s.refuse(v1, "qname-used-after-flush", "An element that uses the qname 1 after a flush, with its names defined again but no qname.", sec, "the qname 1 is not defined: the flush discarded it (2.2)", nil, func(w *W) {
		root(w)
		w.Flush()
		w.NameDef("root")
		w.Element(1)
		w.EndElement()
	})
	s.refuse(v1, "name-used-after-flush", "A qname defined with the name 1 after a flush and before any new name.", sec, "the name 1 is not defined: the flush discarded it (2.2)", nil, func(w *W) {
		root(w)
		w.Flush()
		w.Element(w.QNameDef(0, 0, 1))
		w.EndElement()
	})
	s.refuse(v1, "pi-name-used-after-flush", "A processing instruction whose target is the name 1 after a flush.", sec, "the name 1 is not defined: the flush discarded it (2.2)", nil, func(w *W) {
		n := w.NameDef("pi")
		w.PI(n, "a")
		w.Flush()
		w.PI(1, "b")
	})
	s.refuse(v1, "attribute-qname-used-after-flush", "A flush after an attribute's value, and then an attribute of the qname 2 with nothing defined again.", sec, "the qname 2 is not defined: the flush discarded it (2.2)", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.String(nv, "x")
		w.Flush()
		w.Attribute(2)
		w.EndAttributes()
		w.EndElement()
	})
}

func extensions(s *set) {
	s.group = "Extensions"
	const sec = "2.1.10"

	s.read(v1, "extension-at-root", "An extension of three bytes before the root element. It leaves nothing in the tree.", sec, nil, func(w *W) { w.Extension([]byte{1, 2, 3}); root(w) })
	s.read(v1, "extension-empty", "An extension of no bytes.", sec, nil, func(w *W) { w.Extension(nil); root(w) })
	s.read(v1, "extension-only", "An extension and nothing else: the content is empty.", sec, nil, func(w *W) { w.Extension([]byte("made up")) })
	s.read(v1, "extension-after-root-element", "An extension as the last thing in the document.", sec, nil, func(w *W) { root(w); w.Extension([]byte{0xFF}) })
	s.read(v1, "extension-inside-element", "An extension between two values of an element's content.", sec, nil, func(w *W) {
		in(w, func() { w.Int(bxml.SQLInt, 1); w.Extension([]byte{9, 9}); w.Int(bxml.SQLInt, 2) })
	})
	s.read(v1, "extension-before-first-attribute", "An extension between an element's qname and its first attribute.", "2.1.6, 2.1.10", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Extension([]byte{1})
		w.Attribute(a)
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "extension-between-attribute-values", "An extension between the two values of an attribute, and one before ENDATTRIBUTES-TOKEN.", "2.1.6, 2.1.10", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.String(nv, "one")
		w.Extension([]byte{1})
		w.String(nv, "two")
		w.Extension([]byte{2})
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "extension-of-token-bytes", "An extension whose data is the bytes of an element and a name's definition: F8 01 F7 F0 01 41 00. The length alone says where it ends, and nothing in it is read.", sec, nil, func(w *W) {
		root(w)
		w.Extension([]byte{0xF8, 0x01, 0xF7, 0xF0, 0x01, 0x41, 0x00})
		root(w)
	})
	s.read(v1, "extension-200-bytes", "An extension of 200 bytes: its length takes two bytes.", "2.1.10, 2.3.2", nil, func(w *W) {
		p := make([]byte, 200)
		for i := range p {
			p[i] = byte(i)
		}
		w.Extension(p)
		root(w)
	})
	s.read(v1, "extension-odd-length", "An extension of one byte and one of three, side by side: the length counts bytes, not characters.", sec, nil, func(w *W) {
		w.Extension([]byte{0xF7})
		w.Extension([]byte{0xF7, 0xF7, 0xF7})
		root(w)
	})

	s.refuse(v1, "extension-ends-inside-data", "An extension whose length is 4, and a document that ends after 3 bytes of it.", sec, "the document ends inside an extension (2.1.10)", nil, func(w *W) { w.Raw(bxml.TokExtn, 4, 1, 2, 3) })
	s.refuse(v1, "extension-ends-after-token", "The document ends after EXTN-TOKEN.", sec, "the document ends before the extension's length (2.1.10)", nil, func(w *W) { root(w); w.Raw(bxml.TokExtn) })
	s.refuse(v1, "extension-runs-into-element", "An extension whose length is one byte more than its data, so that it takes the ELEMENT-TOKEN after it: the qname's number, 01, is then read as the token of an SQL-SMALLINT, which the document ends inside.", sec, "the document ends inside what follows the extension: its length took the ELEMENT-TOKEN (2.1.10)", nil, func(w *W) {
		q := w.QName("", "", "root")
		w.Raw(bxml.TokExtn, 3, 0xAA, 0xBB)
		w.Element(q)
		w.EndElement()
	})
}

func miscs(s *set) {
	s.group = "Comments and processing instructions"
	const sec = "2.1.4"

	s.read(v1, "comment-in-element", "A comment inside an element.", sec, nil, func(w *W) { in(w, func() { w.Comment(" a comment ") }) })
	s.read(v1, "comment-empty", "A comment of no characters.", sec, nil, func(w *W) { in(w, func() { w.Comment("") }) })
	s.read(v1, "two-comments", "Two comments side by side: two nodes.", sec, nil, func(w *W) { in(w, func() { w.Comment("one"); w.Comment("two") }) })
	s.read(v1, "comment-not-ascii", "A comment of U+00E9, U+4E2D and U+1F600: the last counts two in the length.", "2.1.4, 2.3.8", r(rCodeUnits), func(w *W) { in(w, func() { w.Comment("\u00e9\u4e2d\U0001F600") }) })
	s.read(v1, "comment-128-characters", "A comment of 128 characters: its length takes two bytes.", "2.1.4, 2.3.2", nil, func(w *W) { in(w, func() { w.Comment(strings.Repeat("c", 128)) }) })
	s.read(v1, "comment-of-markup", "A comment whose text is \"--><x/><!--\": text, and nothing more.", sec, nil, func(w *W) { in(w, func() { w.Comment("--><x/><!--") }) })
	s.read(v1, "pi-at-root", "A processing instruction before the root element.", sec, r(rPITarget), func(w *W) {
		w.PI(w.NameDef("xml-stylesheet"), "href=\"made-up.xsl\"")
		root(w)
	})
	s.read(v1, "pi-in-element", "A processing instruction inside an element, its target defined just before it.", sec, r(rPITarget), func(w *W) {
		in(w, func() { w.PI(w.NameDef("target"), "data") })
	})
	s.read(v1, "pi-empty-data", "A processing instruction whose data has no characters.", sec, r(rPITarget), func(w *W) { in(w, func() { w.PI(w.NameDef("target"), "") }) })
	s.read(v1, "pi-after-root-element", "A processing instruction after the root element.", sec, r(rPITarget), func(w *W) { root(w); w.PI(w.NameDef("after"), "x") })
	s.read(v1, "pi-target-is-element-name", "A processing instruction whose target is the name that is also the element's local name.", "2.1.4, 2.2", nil, func(w *W) {
		n := w.NameDef("same")
		w.Element(w.QNameDef(0, 0, n))
		w.PI(n, "data")
		w.EndElement()
	})
	s.read(v1, "pi-target-from-name-table", "Two names and one qname, whose local name is the second name. A processing instruction with the target 1 is named by the first name: the number is a name's, not a qname's.", "2.1.4, 2.2", r(rPITarget), func(w *W) {
		first, second := w.NameDef("first"), w.NameDef("second")
		w.Element(w.QNameDef(0, 0, second))
		w.PI(first, "data")
		w.EndElement()
	})
	s.read(v1, "pi-target-0", "A processing instruction whose target is the name 0, the empty name. The grammar's name may be 0.", "2.1.4, 2.2.2", r(rEmptyName, rPITarget), func(w *W) { in(w, func() { w.PI(0, "data") }) })
	s.read(v1, "two-pis-one-target", "Two processing instructions of one target, side by side.", sec, r(rPITarget), func(w *W) {
		n := w.NameDef("t")
		w.PI(n, "one")
		w.PI(n, "two")
	})

	s.refuse(v1, "pi-name-not-defined", "A processing instruction whose target is the name 2 when one name is defined.", "2.2.2", "the name 2 is not defined (2.2.2)", nil, func(w *W) { w.NameDef("t"); w.PI(2, "data") })
	s.refuse(v1, "pi-name-is-a-qname-number", "One name and two qnames, and a processing instruction whose target is 2: a qname's number is not a name's.", "2.2.2", "the name 2 is not defined (2.2.2)", r(rPITarget), func(w *W) {
		n := w.NameDef("t")
		w.QNameDef(0, 0, n)
		w.QNameDef(0, 0, n)
		w.PI(2, "data")
	})
	s.refuse(v1, "pi-ends-after-name", "The document ends after a processing instruction's name.", sec, "the document ends before the processing instruction's data (2.1.4)", nil, func(w *W) {
		w.NameDef("t")
		w.Raw(bxml.TokPI, 1)
	})
	s.refuse(v1, "pi-without-data", "A processing instruction with its name and no textdata, inside an element: ENDELEMENT-TOKEN is read as the data's length.", sec, "the document ends inside the processing instruction's data (2.1.4)", nil, func(w *W) {
		n := w.NameDef("t")
		in(w, func() { w.Raw(bxml.TokPI, byte(n)) })
	})
	s.refuse(v1, "comment-ends-inside-text", "The document ends one byte before the end of a comment's text.", sec, "the document ends inside a comment (2.1.4)", nil, func(w *W) { w.Raw(bxml.TokComment, 2, 'a', 0, 'b') })
	s.refuse(v1, "comment-ends-after-token", "The document ends after COMMENT-TOKEN.", sec, "the document ends before the comment's length (2.1.4)", nil, func(w *W) { w.Raw(bxml.TokComment) })
	s.refuse(v1, "comment-lone-surrogate", "A comment whose text is a low surrogate and no high one.", "2.3.8", "a comment's textdata is not well-formed UTF-16: DE00 without its pair (2.3.8)", nil, func(w *W) {
		in(w, func() { w.Raw(bxml.TokComment); w.TextUnits('a', 0xDE00, 'b') })
	})
	s.refuse(v1, "pi-data-lone-surrogate", "A processing instruction whose data ends in a high surrogate.", "2.3.8", "a processing instruction's textdata is not well-formed UTF-16: D83D without its pair (2.3.8)", nil, func(w *W) {
		n := w.NameDef("t")
		in(w, func() { w.Raw(bxml.TokPI, byte(n)); w.TextUnits('a', 0xD83D) })
	})
}

func cdatas(s *set) {
	s.group = "CDATA sections"
	const sec = "2.1.8"

	s.read(v1, "cdata-one-chunk", "A CDATA section of one chunk.", sec, nil, func(w *W) { in(w, func() { w.CData("text"); w.CDataEnd() }) })
	s.read(v1, "cdata-three-chunks", "A CDATA section of three chunks: one section, its text the three joined.", sec, nil, func(w *W) {
		in(w, func() { w.CData("one "); w.CData("two "); w.CData("three"); w.CDataEnd() })
	})
	s.read(v1, "cdata-empty", "A CDATA section of one chunk of no characters.", sec, nil, func(w *W) { in(w, func() { w.CData(""); w.CDataEnd() }) })
	s.read(v1, "cdata-empty-chunk-between", "A CDATA section of three chunks, the middle one of no characters.", sec, nil, func(w *W) {
		in(w, func() { w.CData("a"); w.CData(""); w.CData("b"); w.CDataEnd() })
	})
	s.read(v1, "two-cdata-sections", "Two CDATA sections side by side, the first of two chunks: two nodes, not joined.", sec, nil, func(w *W) {
		in(w, func() { w.CData("a"); w.CData("b"); w.CDataEnd(); w.CData("c"); w.CDataEnd() })
	})
	s.read(v1, "cdata-of-markup", "A CDATA section whose text is \"<a>&amp;]]>\": text, and nothing more.", sec, nil, func(w *W) { in(w, func() { w.CData("<a>&amp;]]>"); w.CDataEnd() }) })
	s.read(v1, "cdata-between-values", "A CDATA section between two SQL-NVARCHARs: three nodes, and the section is not a value.", "2.1.5, 2.1.8", nil, func(w *W) {
		in(w, func() { w.String(nv, "a"); w.CData("b"); w.CDataEnd(); w.String(nv, "c") })
	})
	s.read(v1, "cdata-past-u-ffff", "A CDATA section of two chunks, each one whole character past U+FFFF.", "2.1.8, 2.3.8", r(rCodeUnits), func(w *W) {
		in(w, func() { w.CData("\U0001F600"); w.CData("\U00010000"); w.CDataEnd() })
	})
	s.read(v1, "cdata-128-characters", "A CDATA chunk of 128 characters: its length takes two bytes.", "2.1.8, 2.3.2", nil, func(w *W) {
		in(w, func() { w.CData(strings.Repeat("d", 128)); w.CDataEnd() })
	})

	s.refuse(v1, "cdataend-without-cdata", "CDATAEND-TOKEN with no CDATA-TOKEN before it.", sec, "CDATAEND-TOKEN in content: the grammar of 2.1.8 has it only after a chunk", nil, func(w *W) { in(w, func() { w.Raw(bxml.TokCDataEnd) }) })
	s.refuse(v1, "cdataend-twice", "A CDATA section ended twice.", sec, "a second CDATAEND-TOKEN, in content (2.1.8)", nil, func(w *W) {
		in(w, func() { w.CData("a"); w.CDataEnd(); w.Raw(bxml.TokCDataEnd) })
	})
	s.refuse(v1, "cdata-not-ended", "A CDATA chunk and then ENDELEMENT-TOKEN, with no CDATAEND-TOKEN.", sec, "ENDELEMENT-TOKEN after a CDATA chunk, where 2.1.8 has CDATA-TOKEN or CDATAEND-TOKEN", nil, func(w *W) {
		in(w, func() { w.Raw(bxml.TokCData); w.Text("a") })
	})
	s.refuse(v1, "cdata-then-document-ends", "The document ends after a CDATA chunk, at the root level.", sec, "the document ends before CDATAEND-TOKEN (2.1.8)", nil, func(w *W) { w.Raw(bxml.TokCData); w.Text("a") })
	s.refuse(v1, "cdata-ends-inside-text", "The document ends one byte before the end of a CDATA chunk's text.", sec, "the document ends inside a CDATA chunk (2.1.8)", nil, func(w *W) { w.Raw(bxml.TokCData, 2, 'a', 0, 'b') })
	s.refuse(v1, "cdata-name-defined-between-chunks", "A name defined between two chunks of a CDATA section.", sec, "NAMEDEF-TOKEN after a CDATA chunk, where 2.1.8 has CDATA-TOKEN or CDATAEND-TOKEN", nil, func(w *W) {
		in(w, func() { w.CData("a"); w.NameDef("n"); w.CData("b"); w.CDataEnd() })
	})
	s.refuse(v1, "cdata-extension-between-chunks", "An extension between two chunks of a CDATA section.", "2.1.8, 2.1.10", "EXTN-TOKEN after a CDATA chunk, where 2.1.8 has CDATA-TOKEN or CDATAEND-TOKEN", r(rExtensionPlace), func(w *W) {
		in(w, func() { w.CData("a"); w.Extension([]byte{1}); w.CData("b"); w.CDataEnd() })
	})
	s.refuse(v1, "cdata-value-between-chunks", "An SQL-NVARCHAR between a CDATA chunk and CDATAEND-TOKEN.", sec, "an atomic value after a CDATA chunk, where 2.1.8 has CDATA-TOKEN or CDATAEND-TOKEN", nil, func(w *W) {
		in(w, func() { w.CData("a"); w.String(nv, "b"); w.CDataEnd() })
	})
	s.refuse(v1, "cdata-lone-surrogate", "A CDATA chunk whose text is a low surrogate.", "2.3.8", "a CDATA chunk's textdata is not well-formed UTF-16: DC00 without its pair (2.3.8)", nil, func(w *W) {
		in(w, func() { w.Raw(bxml.TokCData); w.TextUnits(0xDC00); w.CDataEnd() })
	})
	s.refuse(v1, "cdata-pair-split-between-chunks", "A CDATA section of two chunks: the first ends in the high surrogate of U+1F600 and the second begins with the low one. Joined they are well-formed; each textdata alone is not.", "2.1.8, 2.3.8", "a CDATA chunk's textdata ends in D83D without its pair: the decoder checks each textdata (2.3.8)", r(rSplitPair), func(w *W) {
		in(w, func() {
			w.Raw(bxml.TokCData)
			w.TextUnits('a', 0xD83D)
			w.Raw(bxml.TokCData)
			w.TextUnits(0xDE00, 'b')
			w.CDataEnd()
		})
	})
}

func namespaces(s *set) {
	s.group = "Namespaces and their declarations"
	const sec = "2.1.7"

	// decl writes a namespace declaration: an attribute whose prefix is
	// "xmlns" or "xmlns:p" and whose other names are 0.
	decl := func(w *W, prefix string, t bxml.Type, uri string) {
		w.Attribute(w.QName("", prefix, ""))
		w.String(t, uri)
	}
	s.read(v1, "default-namespace-declared", "<root xmlns=\"ns\"/>: the declaration is an attribute whose prefix is \"xmlns\" and whose other names are empty.", sec, nil, func(w *W) {
		w.Element(w.QName("ns", "", "root"))
		decl(w, "xmlns", nv, "ns")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "namespace-not-declared", "An element with a prefix and a namespace URI and no declaration. 2.1.6 allows it, and the tree holds no attribute the document does not.", "2.1.6", nil, func(w *W) {
		w.Element(w.QName("ns", "p", "root"))
		w.EndElement()
	})
	s.read(v1, "default-namespace-not-declared", "An element with a namespace URI, no prefix and no declaration.", "2.1.6", nil, func(w *W) {
		w.Element(w.QName("ns", "", "root"))
		w.EndElement()
	})
	s.read(v1, "declaration-value-nchar", "A namespace declaration whose value is an SQL-NCHAR.", sec, nil, func(w *W) {
		w.Element(w.QName("ns", "p", "root"))
		decl(w, "xmlns:p", bxml.SQLNChar, "ns")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "declaration-value-ntext", "A namespace declaration whose value is an SQL-NTEXT.", sec, nil, func(w *W) {
		w.Element(w.QName("ns", "p", "root"))
		decl(w, "xmlns:p", bxml.SQLNText, "ns")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "declaration-not-used", "A declaration of a prefix that no qname of the document uses.", sec, nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		decl(w, "xmlns:unused", nv, "urn:example:unused")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "two-declarations-and-an-attribute", "A default declaration, a declaration of a prefix and an attribute with that prefix, in that order.", "2.1.6, 2.1.7", nil, func(w *W) {
		w.Element(w.QName("urn:a", "", "root"))
		decl(w, "xmlns", nv, "urn:a")
		decl(w, "xmlns:b", nv, "urn:b")
		w.Attribute(w.QName("urn:b", "b", "attr"))
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "declaration-after-attribute-that-uses-it", "An attribute with a prefix, and after it the declaration of the prefix: the order of attributes is the document's.", "2.1.6, 2.1.7", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("urn:b", "b", "attr"))
		w.String(nv, "x")
		decl(w, "xmlns:b", nv, "urn:b")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "default-declaration-no-value", "A default declaration with no atomic value: the attribute has no value in the tree.", sec, nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("", "xmlns", ""))
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "default-declaration-empty", "xmlns=\"\" on a child of an element in a namespace: the empty prefix may be mapped to the empty namespace.", sec, nil, func(w *W) {
		w.Element(w.QName("ns", "", "root"))
		decl(w, "xmlns", nv, "ns")
		w.EndAttributes()
		w.Element(w.QName("", "", "child"))
		decl(w, "xmlns", nv, "")
		w.EndAttributes()
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "prefix-mapped-anew-in-child", "A prefix mapped to one namespace on an element and to another on its child. The rule of 2.1.6 is within one element.", "2.1.6", r(rOneElement), func(w *W) {
		w.Element(w.QName("urn:a", "p", "outer"))
		w.Element(w.QName("urn:b", "p", "inner"))
		w.EndElement()
		w.EndElement()
	})
	s.read(v1, "element-in-namespace-attribute-in-none", "<root xmlns=\"ns\" a=\"x\"/> without its declaration: the element has an empty prefix and a namespace, the attribute an empty prefix and none. An attribute without a prefix is in no namespace.", "2.1.6", r(rOneElement), func(w *W) {
		w.Element(w.QName("ns", "", "root"))
		w.Attribute(w.QName("", "", "a"))
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-with-prefix", "An attribute with a prefix and a namespace on an element with neither.", "2.1.6", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("urn:a", "a", "attr"))
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "two-prefixes-one-namespace", "Two attributes whose different prefixes are mapped to one namespace.", "2.1.6", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("urn:a", "p", "one"))
		w.Attribute(w.QName("urn:a", "q", "two"))
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "one-prefix-one-namespace-twice", "An element and its attribute with one prefix mapped to one namespace, by two qnames.", "2.1.6", nil, func(w *W) {
		w.Element(w.QName("urn:a", "p", "root"))
		w.Attribute(w.QName("urn:a", "p", "attr"))
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-xml-lang", "An attribute xml:lang: the prefix \"xml\" with its namespace, and no declaration. The prefix is not \"xmlns\".", "2.1.6, 2.1.7", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("http://www.w3.org/XML/1998/namespace", "xml", "lang"))
		w.String(nv, "en")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "attribute-prefix-begins-xmlns", "An attribute whose prefix is \"xmlnsx\", with a namespace and a local name: it begins with \"xmlns\" but is neither \"xmlns\" nor \"xmlns:\" and more, so it is no declaration by 2.1.7.", "2.1.6, 2.1.7", r(rDeclaration), func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("urn:a", "xmlnsx", "attr"))
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "declaration-name-defined-before-value", "A name defined between a declaration's qname and its value: still one atomic value.", "2.1.6, 2.1.7", nil, func(w *W) {
		w.Element(w.QName("ns", "p", "root"))
		w.Attribute(w.QName("", "xmlns:p", ""))
		w.NameDef("between")
		w.String(nv, "ns")
		w.EndAttributes()
		w.EndElement()
	})

	s.refuse(v1, "prefix-two-namespaces-element-and-attribute", "An element p:root in urn:a with an attribute p:attr in urn:b.", "2.1.6", "the prefix p is mapped to two namespaces within one element (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("urn:a", "p", "root"))
		w.Attribute(w.QName("urn:b", "p", "attr"))
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "prefix-two-namespaces-two-attributes", "Two attributes of one element with the prefix p, one in urn:a and one in urn:b.", "2.1.6", "the prefix p is mapped to two namespaces within one element (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("urn:a", "p", "one"))
		w.Attribute(w.QName("urn:b", "p", "two"))
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "element-prefix-without-namespace", "An element with the prefix p and an empty namespace URI.", "2.1.6", "the prefix p is mapped to an empty namespace (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("", "p", "root"))
		w.EndElement()
	})
	s.refuse(v1, "attribute-prefix-without-namespace", "An attribute with the prefix p and an empty namespace URI.", "2.1.6", "the prefix p is mapped to an empty namespace (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("", "p", "attr"))
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "attribute-namespace-without-prefix", "An attribute with an empty prefix and the namespace URI ns.", "2.1.6", "an empty prefix is mapped to a non-empty namespace used on an attribute (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("ns", "", "attr"))
		w.String(nv, "x")
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "declaration-two-values", "A namespace declaration with two SQL-NVARCHARs.", sec, "a namespace declaration with two atomic values: 2.1.7 has zero or one", nil, func(w *W) {
		w.Element(w.QName("ns", "p", "root"))
		decl(w, "xmlns:p", nv, "n")
		w.String(nv, "s")
		w.EndAttributes()
		w.EndElement()
	})
	for _, t := range []bxml.Type{bxml.SQLInt, bxml.SQLVarChar, bxml.SQLChar, bxml.XSDBinHex, bxml.XSDBoolean, bxml.XSDQName} {
		t := t
		s.refuse(v1, "declaration-value-"+lower(t), "A default namespace declaration whose value is an "+t.String()+".", sec, "the value of a namespace declaration is "+t.String()+": the decoder reads SQL-NVARCHAR, SQL-NCHAR and SQL-NTEXT there and does not take the MAY of 2.1.7", nil, func(w *W) {
			q := w.QName("", "", "root")
			w.Element(q)
			w.Attribute(w.QName("", "xmlns", ""))
			w.Sample(t, q)
			w.EndAttributes()
			w.EndElement()
		})
	}
	s.refuse(v1, "declaration-prefix-empty-namespace", "xmlns:p=\"\": a declaration of a prefix whose value is an SQL-NVARCHAR of no characters.", sec, "a non-empty prefix is mapped to an empty namespace URI (2.1.7)", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		decl(w, "xmlns:p", nv, "")
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "declaration-prefix-no-value", "A declaration of the prefix p with no atomic value. No value is an empty string by 2.1.6.", "2.1.6, 2.1.7", "a non-empty prefix is mapped to an empty namespace URI: the declaration has no value, which 2.1.6 makes an empty string (2.1.7)", r(rNoValueDecl), func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("", "xmlns:p", ""))
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "declaration-with-local-name", "An attribute whose prefix is \"xmlns:p\" and whose local name is \"x\".", sec, "an attribute with the prefix xmlns:p and a local name: as a declaration its local name is not 0 (2.1.7), and as an attribute its prefix is mapped to an empty namespace (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("", "xmlns:p", "x"))
		w.String(nv, "ns")
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "declaration-with-namespace-uri", "An attribute whose prefix is \"xmlns:p\", whose local name is empty and whose namespace URI is http://www.w3.org/2000/xmlns/.", sec, "a namespace declaration's namespace URI is not 0 (2.1.7)", r(rDeclaration), func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("http://www.w3.org/2000/xmlns/", "xmlns:p", ""))
		w.String(nv, "ns")
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "declaration-as-text-xml-names-it", "xmlns:p as text XML splits it: the prefix \"xmlns\", the local name \"p\", an empty namespace URI. 2.1.7 has the whole of \"xmlns:p\" in the prefix.", sec, "an attribute with the prefix xmlns and a local name: as a declaration its local name is not 0 (2.1.7), and as an attribute its prefix is mapped to an empty namespace (2.1.6)", nil, func(w *W) {
		w.Element(w.QName("", "", "root"))
		w.Attribute(w.QName("", "xmlns", "p"))
		w.String(nv, "ns")
		w.EndAttributes()
		w.EndElement()
	})
	s.refuse(v1, "declaration-differs-from-element-qname", "An element p:root whose qname has the namespace urn:a, with the declaration xmlns:p=\"urn:b\".", "2.1.6, 2.1.7", "the prefix p is mapped to urn:a by the element's qname and to urn:b by its declaration, within one element (2.1.6)", r(rDeclaration), func(w *W) {
		w.Element(w.QName("urn:a", "p", "root"))
		decl(w, "xmlns:p", nv, "urn:b")
		w.EndAttributes()
		w.EndElement()
	})
}

func refusedOnPurpose(s *set) {
	s.group = "What the decoder refuses on purpose: a document type declaration, a nested document"

	const why = "a document type declaration: the grammar allows it (2.1.3) and the decoder refuses it on purpose"
	s.refuse(v1, "doctype-name-only", "A document type declaration of a name alone, then the root element.", "2.1.3", why, nil, func(w *W) {
		w.Raw(bxml.TokDoctypeDecl)
		w.Text("root")
		root(w)
	})
	s.refuse(v1, "doctype-system-public-subset", "A document type declaration with SYSTEM-TOKEN, PUBLIC-TOKEN and SUBSET-TOKEN, each with its text, then the root element.", "2.1.3", why, nil, func(w *W) {
		w.Raw(bxml.TokDoctypeDecl)
		w.Text("root")
		w.Raw(bxml.TokSystem)
		w.Text("made-up.dtd")
		w.Raw(bxml.TokPublic)
		w.Text("-//Example//DTD Made Up//EN")
		w.Raw(bxml.TokSubset)
		w.Text("<!ELEMENT root EMPTY>")
		root(w)
	})
	s.refuse(v1, "doctype-after-xmldecl-and-comment", "An XML declaration, a comment, a document type declaration, a comment and the root element: the grammar's document in full.", "2.1.1, 2.1.3", why, nil, func(w *W) {
		w.XMLDecl("1.0", nil, 0)
		w.Comment("before")
		w.Raw(bxml.TokDoctypeDecl)
		w.Text("root")
		w.Raw(bxml.TokSubset)
		w.Text("")
		w.Comment("after")
		root(w)
	})
	s.refuse(v1, "doctype-alone", "A document type declaration and no content.", "2.1.3", why, nil, func(w *W) {
		w.Raw(bxml.TokDoctypeDecl)
		w.Text("root")
	})
	s.refuse(v1, "doctype-inside-element", "A document type declaration inside an element, where the grammar has none.", "2.1.5", "DOCTYPEDECL-TOKEN in content (2.1.5)", nil, func(w *W) {
		in(w, func() { w.Raw(bxml.TokDoctypeDecl); w.Text("root") })
	})
	s.refuse(v1, "doctype-after-root-element", "A document type declaration after the root element, where the grammar has none.", "2.1.1", "DOCTYPEDECL-TOKEN in content (2.1.5)", nil, func(w *W) {
		root(w)
		w.Raw(bxml.TokDoctypeDecl)
		w.Text("root")
	})
	for _, t := range []struct {
		b    byte
		name string
	}{{bxml.TokSystem, "system"}, {bxml.TokPublic, "public"}, {bxml.TokSubset, "subset"}} {
		t := t
		s.refuse(v1, t.name+"-token-without-doctype", strings.ToUpper(t.name)+"-TOKEN and a textdata with no DOCTYPEDECL-TOKEN before them.", "2.1.3", strings.ToUpper(t.name)+"-TOKEN outside a document type declaration (2.1.3)", nil, func(w *W) {
			w.Raw(t.b)
			w.Text("x")
			root(w)
		})
	}

	const whyNest = "a nested document: the grammar allows it (2.1.9) and the decoder refuses it on purpose"
	nested := func(w *W) {
		w.Raw(bxml.TokNest)
		n := &W{}
		n.Header(1)
		root(n)
		w.Raw(n.Bytes()...)
		w.Raw(bxml.TokEndNest)
	}
	s.refuse(v1, "nested-document", "A nested document at the root level: NEST-TOKEN, a whole document of one element, ENDNEST-TOKEN.", "2.1.9", whyNest, nil, nested)
	s.refuse(v1, "nested-document-inside-element", "A nested document inside an element.", "2.1.9", whyNest, nil, func(w *W) { in(w, func() { nested(w) }) })
	s.refuse(v1, "nested-document-empty", "A nested document of a header and no content.", "2.1.9", whyNest, nil, func(w *W) {
		w.Raw(bxml.TokNest, 0xDF, 0xFF, 1, 0xB0, 4, bxml.TokEndNest)
	})
	s.refuse(v1, "nested-document-version-2", "A nested document of version 2 in a document of version 1, then an element.", "2.1.9, 2.4", whyNest, nil, func(w *W) {
		w.Raw(bxml.TokNest, 0xDF, 0xFF, 2, 0xB0, 4, bxml.TokEndNest)
		root(w)
	})
	s.refuse(v1, "endnest-without-nest", "ENDNEST-TOKEN with no NEST-TOKEN before it.", "2.1.9", "ENDNEST-TOKEN in content, outside a nested document (2.1.9)", nil, func(w *W) { root(w); w.Raw(bxml.TokEndNest) })
}

func multiByte(s *set) {
	s.group = "Multi-byte integers"
	const sec = "2.3.2"

	wide := func(w *W, width int, f func()) {
		w.Width = width
		f()
		w.Width = 0
	}
	s.read(v1, "qname-number-in-2-bytes", "An element's qname 1 written 81 00: two bytes where one would do.", "2.3.2, 2.2.4", r(rWideMB), func(w *W) {
		q := w.QName("", "", "root")
		wide(w, 2, func() { w.Element(q) })
		w.EndElement()
	})
	s.read(v1, "qname-number-in-5-bytes", "An element's qname 1 written 81 80 80 80 00: the five bytes an mb32 may have.", "2.3.2, 2.2.4", r(rWideMB), func(w *W) {
		q := w.QName("", "", "root")
		wide(w, 5, func() { w.Element(q) })
		w.EndElement()
	})
	s.read(v1, "name-numbers-in-5-bytes", "A qname's definition whose three names, 0, 0 and 1, are each written in five bytes.", "2.3.2, 2.2.2", r(rWideMB), func(w *W) {
		n := w.NameDef("root")
		var q int
		wide(w, 5, func() { q = w.QNameDef(0, 0, n) })
		w.Element(q)
		w.EndElement()
	})
	s.read(v1, "name-length-in-5-bytes", "A name's definition whose length, 4, is written in five bytes.", "2.3.2, 2.2.1", r(rWideMB), func(w *W) {
		var n int
		wide(w, 5, func() { n = w.NameDef("root") })
		w.Element(w.QNameDef(0, 0, n))
		w.EndElement()
	})
	s.read(v1, "comment-length-0-in-3-bytes", "A comment of no characters whose length is written 80 80 00.", "2.3.2, 2.1.4", r(rWideMB), func(w *W) {
		wide(w, 3, func() { w.Comment("") })
	})
	s.read(v1, "extension-length-in-5-bytes", "An extension of three bytes whose length is written in five bytes.", "2.3.2, 2.1.10", r(rWideMB), func(w *W) {
		wide(w, 5, func() { w.Extension([]byte{1, 2, 3}) })
		root(w)
	})
	var long, short []bxml.Type
	for _, t := range bxml.Types() {
		switch t {
		case bxml.SQLVarBinary, bxml.SQLImage, bxml.SQLVarChar, bxml.SQLText, bxml.SQLNVarChar, bxml.SQLNText:
			long = append(long, t)
		case bxml.SQLBinary, bxml.SQLChar, bxml.SQLNChar, bxml.SQLUDT, bxml.XSDBinHex, bxml.XSDBase64, bxml.SQLDecimal, bxml.SQLNumeric, bxml.XSDDecimal:
			short = append(short, t)
		}
	}
	for _, t := range long {
		t := t
		s.read(v1, lower(t)+"-length-in-10-bytes", "An "+t.String()+" whose length is written in ten bytes: the type's length is an mb64, which may have ten.", "2.3.2, 2", r(rWideMB), func(w *W) {
			in(w, func() { wide(w, 10, func() { w.Sample(t, 0) }) })
		})
		s.refuse(v1, lower(t)+"-length-in-11-bytes", "An "+t.String()+" whose length is written in eleven bytes.", "2.3.2, 2", "a multi-byte integer of eleven bytes: the grammar's mb64 has ten at most", nil, func(w *W) {
			in(w, func() { wide(w, 11, func() { w.Sample(t, 0) }) })
		})
	}
	for _, t := range short {
		t := t
		s.read(v1, lower(t)+"-length-in-5-bytes", "An "+t.String()+" whose length is written in five bytes: the type's length is an mb32, which may have five.", "2.3.2, 2", r(rWideMB), func(w *W) {
			in(w, func() { wide(w, 5, func() { w.Sample(t, 0) }) })
		})
		s.refuse(v1, lower(t)+"-length-in-6-bytes", "An "+t.String()+" whose length is written in six bytes: the type's length is an mb32, not an mb64.", "2.3.2, 2", "a multi-byte integer of six bytes: the grammar's mb32 has five at most", nil, func(w *W) {
			in(w, func() { wide(w, 6, func() { w.Sample(t, 0) }) })
		})
	}
	s.refuse(v1, "qname-number-in-6-bytes", "An element's qname 1 written in six bytes.", "2.3.2, 2.2.4", "a multi-byte integer of six bytes: the grammar's mb32 has five at most", nil, func(w *W) {
		q := w.QName("", "", "root")
		wide(w, 6, func() { w.Element(q) })
		w.EndElement()
	})
	s.refuse(v1, "name-length-in-6-bytes", "A name's definition whose length is written in six bytes.", "2.3.2, 2.2.1", "a multi-byte integer of six bytes: the grammar's mb32 has five at most", nil, func(w *W) {
		var n int
		wide(w, 6, func() { n = w.NameDef("root") })
		w.Element(w.QNameDef(0, 0, n))
		w.EndElement()
	})
	s.refuse(v1, "comment-length-in-6-bytes", "A comment whose length is written in six bytes.", "2.3.2, 2.1.4", "a multi-byte integer of six bytes: the grammar's mb32 has five at most", nil, func(w *W) {
		wide(w, 6, func() { w.Comment("c") })
	})
	s.refuse(v1, "extension-length-in-6-bytes", "An extension whose length is written in six bytes.", "2.3.2, 2.1.10", "a multi-byte integer of six bytes: the grammar's mb32 has five at most", nil, func(w *W) {
		wide(w, 6, func() { w.Extension([]byte{1}) })
		root(w)
	})

	s.refuse(v1, "qname-number-2-to-the-32-and-1", "An element's qname written 81 80 80 80 10: 2^32 + 1. Cut to 32 bits it would be 1, which is defined.", "2.3.2", "an mb32 of 4294967297 does not fit a signed 32-bit integer (2.3.2)", nil, func(w *W) {
		w.QName("", "", "root")
		w.Raw(bxml.TokElement, 0x81, 0x80, 0x80, 0x80, 0x10)
		w.EndElement()
	})
	s.refuse(v1, "qname-number-2-to-the-31", "An element's qname written 80 80 80 80 08: 2^31.", "2.3.2", "an mb32 of 2147483648 does not fit a signed 32-bit integer (2.3.2)", nil, func(w *W) {
		w.QName("", "", "root")
		w.Raw(bxml.TokElement, 0x80, 0x80, 0x80, 0x80, 0x08)
		w.EndElement()
	})
	s.refuse(v1, "qname-number-largest", "An element's qname written FF FF FF FF 07: 2^31 - 1, the largest an mb32 holds, and not defined.", "2.3.2, 2.2.4", "the qname 2147483647 is not defined (2.2.4)", nil, func(w *W) {
		w.QName("", "", "root")
		w.Raw(bxml.TokElement, 0xFF, 0xFF, 0xFF, 0xFF, 0x07)
		w.EndElement()
	})
	s.refuse(v1, "nchar-length-2-to-the-32-and-1", "An SQL-NCHAR whose length is written 81 80 80 80 10, 2^32 + 1, and then one character. Cut to 32 bits the length would be 1.", "2.3.2", "an mb32 of 4294967297 does not fit a signed 32-bit integer (2.3.2)", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.SQLNChar), 0x81, 0x80, 0x80, 0x80, 0x10, 'a', 0) })
	})
	s.refuse(v1, "nchar-length-2-to-the-31-and-1", "An SQL-NCHAR whose length is written 81 80 80 80 08, 2^31 + 1, and then one character. Doubled in 32 bits the length would be 2 bytes.", "2.3.2", "an mb32 of 2147483649 does not fit a signed 32-bit integer (2.3.2)", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.SQLNChar), 0x81, 0x80, 0x80, 0x80, 0x08, 'a', 0) })
	})
	s.refuse(v1, "nchar-length-2-to-the-30-and-1", "An SQL-NCHAR whose length is 2^30 + 1 characters, which an mb32 holds, and then one character: the document ends long before the text does. In bytes the length is 2^31 + 2, past 32 bits.", "2.3.2, 2.3.8", "the document ends inside an SQL-NCHAR of 1073741825 characters (2.3.8)", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.SQLNChar), 0x81, 0x80, 0x80, 0x80, 0x04, 'a', 0) })
	})
	s.refuse(v1, "nvarchar-length-2-to-the-64-and-1", "An SQL-NVARCHAR whose length is written in ten bytes as 2^64 + 1, and then one character. Cut to 64 bits the length would be 1.", "2.3.2", "an mb64 of 2^64 + 1 does not fit a signed 64-bit integer (2.3.2)", nil, func(w *W) {
		in(w, func() { w.Raw(byte(nv), 0x81, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02, 'a', 0) })
	})
	s.refuse(v1, "nvarchar-length-2-to-the-63-and-1", "An SQL-NVARCHAR whose length is written in ten bytes as 2^63 + 1, and then one character.", "2.3.2", "an mb64 of 2^63 + 1 does not fit a signed 64-bit integer (2.3.2)", nil, func(w *W) {
		in(w, func() { w.Raw(byte(nv), 0x81, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01, 'a', 0) })
	})
	s.refuse(v1, "nvarchar-length-2-to-the-62-and-1", "An SQL-NVARCHAR whose length is 2^62 + 1 characters, which an mb64 holds, and then one character: the document ends long before the text does. In bytes the length is past 63 bits.", "2.3.2, 2.3.8", "the document ends inside an SQL-NVARCHAR of 2^62 + 1 characters (2.3.8)", nil, func(w *W) {
		in(w, func() { w.Raw(byte(nv), 0x81, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x40, 'a', 0) })
	})
	s.refuse(v1, "binary-length-largest", "An SQL-BINARY whose length is FF FF FF FF 07, the largest an mb32 holds, and then three bytes.", "2.3.2, 2.3.18", "the document ends inside an SQL-BINARY of 2147483647 bytes (2.3.18)", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.SQLBinary), 0xFF, 0xFF, 0xFF, 0xFF, 0x07, 1, 2, 3) })
	})
	s.refuse(v1, "varbinary-length-largest", "An SQL-VARBINARY whose length is 2^63 - 1, the largest an mb64 holds, and then three bytes. Added to where the data begins, the length passes 63 bits.", "2.3.2, 2.3.18", "the document ends inside an SQL-VARBINARY of 2^63 - 1 bytes (2.3.18)", nil, func(w *W) {
		in(w, func() {
			w.Raw(byte(bxml.SQLVarBinary), 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x7F, 1, 2, 3)
		})
	})
	s.refuse(v1, "varchar-length-largest", "An SQL-VARCHAR whose length is 2^63 - 1, and then a code page and a byte.", "2.3.2, 2.3.9", "the document ends inside an SQL-VARCHAR of 2^63 - 1 bytes (2.3.9)", nil, func(w *W) {
		in(w, func() {
			w.Raw(byte(bxml.SQLVarChar), 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x7F, 0xE4, 0x04, 0, 0, 'a')
		})
	})
	s.refuse(v1, "ends-inside-multi-byte-integer", "The document ends after 81, the first byte of a qname's number whose high bit says another follows.", sec, "the document ends inside a multi-byte integer (2.3.2)", nil, func(w *W) {
		w.QName("", "", "root")
		w.Raw(bxml.TokElement, 0x81)
	})
}

func tokens(s *set) {
	s.group = "Bytes that are no token"

	for _, b := range []byte{0x00, 0x15, 0x19, 0x1A, 0x1C, 0x79, 0x80, 0x8D, 0xE8, 0xED, 0xEE, 0xFF} {
		b := b
		s.refuse(v1, fmt.Sprintf("byte-%02x-in-content", b), fmt.Sprintf("The byte %02X, which the grammar gives no meaning, between two values of an element's content.", b), "2", fmt.Sprintf("the byte %02X is no token of the grammar: 2 says such values are not used", b), nil, func(w *W) {
			in(w, func() { w.Int(bxml.SQLTinyInt, 1); w.Raw(b); w.Int(bxml.SQLTinyInt, 2) })
		})
	}
	s.refuse(v1, "byte-15-at-root", "The byte 15 at the root level, then an element. It lies between SQL-SMALLMONEY, 14, and SQL-TEXT, 16.", "2", "the byte 15 is no token of the grammar: 2 says such values are not used", nil, func(w *W) { w.Raw(0x15); root(w) })
	s.refuse(v1, "byte-80-as-attribute-value", "The byte 80 where an attribute's value may stand.", "2", "the byte 80 is no token of the grammar: 2 says such values are not used", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "a")
		w.Element(e)
		w.Attribute(a)
		w.Raw(0x80)
		w.EndAttributes()
		w.EndElement()
	})
}
