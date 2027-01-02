// Package binxml holds the cases of the reader's binary XML decoder:
// documents of [MS-BINXML] and, for each, the tree the document stands for
// or the fact that it must be refused. Section numbers are [MS-BINXML]'s
// unless another document is named.
package binxml

import (
	"strings"

	"ssas-documents/bxml"
)

// Case is one case: two files with one name.
type Case struct {
	Name     string
	Group    string   // the heading the case is listed under
	Tries    string   // what the case tries
	Rests    string   // the section of the documents it rests on
	Raised   []string // the raised things it rests on: "R1" to "R25", set out below
	Document []byte   // the .binxml file
	// Tree is the expected tree, or nil when the document must be refused.
	Tree *bxml.Document
	// Refused says which rule the document breaks, when Tree is nil.
	Refused string
}

// JSON returns the case's .json file.
func (c Case) JSON() []byte {
	if c.Tree == nil {
		return bxml.RefusedJSON(c.Refused)
	}
	return c.Tree.JSON()
}

// The things raised: places where the documents are silent, unclear or at
// odds with one another or with the decoder's description, and the reading
// the cases take. A case names the ones it rests on.
const (
	// R1: the grammar lets a multi-byte integer have more bytes than its
	// value needs (mb32 = *4highbyte lowbyte), while the table of 2.3.2
	// gives each range one size. The grammar is taken: such an integer is
	// read, up to 5 bytes for an mb32 and 10 for an mb64.
	rWideMB = "R1"
	// R2: 1.7 has a parser ignore any extension, and the grammar lets one
	// stand only where metadata may. The grammar is taken: an extension
	// before the XML declaration or between the chunks of a CDATA section
	// is refused.
	rExtensionPlace = "R2"
	// R3: 2.3.11 lets TimeZoneAdj run 23:59 either way, but packs it in a
	// digit of 29 hours, so values overlap. A value is taken apart by plain
	// division: TimeZoneAdj from -840 to 899. A date whose year then falls
	// outside -9999 to 9999 is refused.
	rDateZone = "R3"
	// R4: 2.3.12 gives the year of an XSD-DATETIME no MUST, only "in
	// supporting years from -9999 - 9999". A year past 9999 is taken to be
	// refused.
	rDateTimeYear = "R4"
	// R5: 2.3.14 bounds hours, minutes, seconds and milliseconds, not the
	// ticks made of them. Ticks that no time within the bounds gives are
	// taken to break the bounds: TimeTicks over 25,920,000 and
	// SmallTimeTicks over 1,439 are refused. 25,920,000 itself is what
	// 23:59:59.999 rounds to, and is read.
	rTicks = "R5"
	// R6: 2.4.2 says the date of an XSD-TIME2 MUST be 1900-1-1, and the
	// decoder's description says a version 2 date is held as stored. The
	// MUST is taken: any other date is refused.
	rTime2Date = "R6"
	// R7: 2.4.3 has the SqlTime of an XSD-DATEOFFSET and the SqlDate of an
	// XSD-TIMEOFFSET ignored, and 2.4.1 bounds every SqlDate. Ignoring is
	// taken to come first: an ignored date past 9999-12-31 is read. The
	// ignored SqlTime still has a precision from 0 to 7, since the grammar
	// cannot find its end otherwise.
	rIgnored = "R7"
	// R8: 2.3.5 calls precision "the maximum number of digits" and says
	// "the maximum value is 38" without a MUST, and sets no least
	// precision. Taken: a precision over 38 is refused; a precision of 0
	// is read; an integer of more digits than the precision is read as
	// stored.
	rDecimal = "R8"
	// R9: 2.1.7 does not say how a parser knows a namespace declaration. It
	// is taken to be any attribute whose prefix is "xmlns" or begins
	// "xmlns:", and such an attribute with a local name or a namespace URI
	// is refused. A declaration is taken to map its prefix, so that it and
	// a qname of the same element may not disagree.
	rDeclaration = "R9"
	// R10: the grammar lets a name be 0 wherever a name stands, and lets
	// NAMEDEF-TOKEN define a name of no characters. No rule forbids an
	// element or a processing instruction with an empty name, so they are
	// read.
	rEmptyName = "R10"
	// R11: nothing in section 2 forbids two attributes of one qname on one
	// element. They are read, both.
	rSameAttribute = "R11"
	// R12: the decoder refuses a textdata that is not well-formed UTF-16,
	// and 2.1.8 has the chunks of a CDATA section be one section. A pair of
	// surrogates split between two chunks is taken chunk by chunk, and
	// refused.
	rSplitPair = "R12"
	// R13: 2.2 says a processing instruction's target MUST be added to the
	// name table "and the qname table", but the grammar has the target a
	// name and the example of 3.1 defines no qname for it. The target is
	// taken from the name table alone.
	rPITarget = "R13"
	// R14: 2.3.13 says "8-byte integer" where its neighbours say
	// "little-endian". It is taken to be little-endian like them.
	rTimeOrder = "R14"
	// R15: 2.3.8 counts a textdata in "UTF-16LE characters" and the grammar
	// in pairs of bytes. The count is taken to be of 16-bit code units: a
	// character past U+FFFF counts two.
	rCodeUnits = "R15"
	// R16: 2.3.8 asks only for valid UTF-16. Characters that XML does not
	// allow (U+0000, U+FFFF) and a U+FEFF at the start are taken to be text
	// like any other, and kept.
	rAnyCharacter = "R16"
	// R17: the namespace rules of 2.1.6 speak of "the qname token of
	// elements and attributes". They are taken not to reach a qname that is
	// only the value of an XSD-QNAME.
	rQNameValue = "R17"
	// R18: the grammar allows ENDATTRIBUTES-TOKEN only after an attribute,
	// and 2.1.6 says only that attributes must be followed by it. The
	// grammar is taken: the token after no attribute is refused.
	rEndAttributes = "R18"
	// R19: [MS-SSAS] 2.1.5 lists the types the protocol uses and forbids
	// the rest; the decoder is [MS-BINXML]'s, so the cases use every type.
	// The list pairs xsd:double with SQL-REAL and xsd:float with SQL-FLOAT,
	// against the sizes of 2.3.3 and 2.3.4; the tree keeps the type as
	// written, so no case depends on it.
	rSSASTypes = "R19"
	// R20: where a section repeats a rule of the grammar of section 2, it
	// does not always repeat it as it stands: 2.1.5 writes metadata as
	// 1*(...), and the lines of 2.3.18 for blob and blob64 run together.
	// The grammar of section 2 is taken, and both allow the same documents.
	rMetadataRule = "R20"
	// R21: "A prefix MUST NOT be mapped to two different namespaces within
	// one element" is taken to be about one element's own name and
	// attributes: a child may map the prefix anew, and an attribute without
	// a prefix is in no namespace whatever the element's.
	rOneElement = "R21"
	// R22: 2.1.7's "zero or one atomic value" and "no value is an empty
	// string" together make a declaration of a non-empty prefix with no
	// value a mapping to the empty namespace, which is refused.
	rNoValueDecl = "R22"
	// R23: 2.1.6 says the mappings MUST conform to [XMLNS], "including but
	// not limited to" three rules. Only the three are taken to be held: no
	// case is made of what else [XMLNS] asks (the prefixes xml and xmlns,
	// two attributes of one expanded name).
	rOtherXMLNS = "R23"
	// R24: section 2 does not say when a namespace rule is broken: when a
	// qname is defined or when an element or attribute uses it. It is taken
	// to be at use, and no case defines a qname that breaks a rule and
	// leaves it unused.
	rAtUse = "R24"
	// R25: 2.1.7 does not speak of the prefix "xmlns:" with nothing after
	// the colon, nor of a default declaration that differs from the
	// namespace of its own element's qname. No case is made of either.
	rOddDeclarations = "R25"
)

// The raised things on which no case rests are named here so that the list
// is whole.
var _ = [...]string{rSSASTypes, rMetadataRule, rOtherXMLNS, rAtUse, rOddDeclarations}

type set struct {
	cases []Case
	group string
}

func r(ids ...string) []string { return ids }

// header is what a case's builder is given to start from.
type header int

const (
	v1   header = 1 // the header of a version 1 document is written first
	v2   header = 2 // the header of a version 2 document is written first
	bare header = 0 // nothing is written first
)

func (s *set) build(h header, f func(w *bxml.Writer)) *bxml.Writer {
	w := &bxml.Writer{}
	if h != bare {
		w.Header(byte(h))
	}
	f(w)
	return w
}

// read adds a case whose document is read: the tree is the one the writer
// kept as the document was written.
func (s *set) read(h header, name, tries, rests string, raised []string, f func(w *bxml.Writer)) {
	w := s.build(h, f)
	s.cases = append(s.cases, Case{name, s.group, tries, rests, raised, w.Bytes(), w.Tree(), ""})
}

// refuse adds a case whose document must be refused. reason says which
// rule it breaks.
func (s *set) refuse(h header, name, tries, rests, reason string, raised []string, f func(w *bxml.Writer)) {
	w := s.build(h, f)
	s.cases = append(s.cases, Case{name, s.group, tries, rests, raised, w.Bytes(), nil, reason})
}

// in writes an element named v around what f writes: the plain setting of
// a case that is about something inside an element.
func in(w *bxml.Writer, f func()) {
	w.Element(w.QName("", "", "v"))
	f()
	w.EndElement()
}

// root writes an empty element named root.
func root(w *bxml.Writer) {
	w.Element(w.QName("", "", "root"))
	w.EndElement()
}

// lower is a type's name as a case's name has it: sql-int.
func lower(t bxml.Type) string { return strings.ToLower(t.String()) }

// Cases returns every case, in the order of the list they are set out in.
func Cases() []Case {
	s := &set{}
	examples(s)
	headers(s)
	xmldecls(s)
	rootLevel(s)
	elements(s)
	attributes(s)
	names(s)
	flushes(s)
	extensions(s)
	miscs(s)
	cdatas(s)
	namespaces(s)
	refusedOnPurpose(s)
	multiByte(s)
	tokens(s)
	integers(s)
	floats(s)
	decimals(s)
	texts(s)
	binaries(s)
	oldDates(s)
	newDates(s)
	qnameValues(s)
	everyType(s)
	return s.cases
}
