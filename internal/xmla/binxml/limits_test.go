package binxml

// The decoder's limits (the SSAS reader spec #581, section 5): no length
// read from a document is trusted for an allocation ahead of the bytes
// that are there, a name is at most 1 MiB, a value has no bound, elements
// nest 256 deep at most, and at most 65,536 names and qnames together, the
// names of 16 MiB together, are defined between two flushes.

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// allocated is how many bytes a call allocates, at its least over a few
// runs: another goroutine's allocations are counted too, and the least run
// has the fewest of them.
func allocated(f func()) uint64 {
	least := ^uint64(0)
	var before, after runtime.MemStats
	for range 5 {
		runtime.ReadMemStats(&before)
		f()
		runtime.ReadMemStats(&after)
		least = min(least, after.TotalAlloc-before.TotalAlloc)
	}
	return least
}

// A length made by hand, of more than the document holds, is refused as a
// document that ends too soon, and nothing of that length is allocated for
// it: in a name, a text, a value of each kind, a CDATA section, an
// extension and the XML declaration.
func TestAHandMadeLengthIsRefusedWithoutAnAllocation(t *testing.T) {
	const (
		most32 = "FF FF FF FF 07"             // 2,147,483,647
		most64 = "FF FF FF FF FF FF FF FF 7F" // 2^63-1
		big64  = "80 80 80 80 80 80 01"       // 2^42: 4 TiB
		mib32  = "80 80 40"                   // 1 MiB
		name   = "80 80 20"                   // 524,288 code units: the longest name
	)
	for what, rest := range map[string][]any{
		"a name of the longest length":        {"F0", name},
		"a comment":                           {"F3", most32},
		"a comment of 1 MiB":                  {"F3", mib32},
		"a processing instruction":            {nameDef("pi"), "F4 01", most32},
		"a CDATA section":                     {"F2", most32},
		"a CDATA section's second chunk":      {"F2", td("a"), "F2", most32},
		"an extension":                        {"EA", most32},
		"the XML declaration's version":       {"FE", most32},
		"the XML declaration's encoding":      {"FE", td("1.0"), "FD", most32},
		"an SQL-NCHAR":                        {"0E", most32},
		"an SQL-NVARCHAR":                     {"11", most64},
		"an SQL-NVARCHAR of 4 TiB":            {"11", big64},
		"an SQL-NTEXT":                        {"18", most64},
		"an SQL-NTEXT with some of its text":  {"18", big64, bytes.Repeat([]byte{0x61, 0}, 1000)},
		"an SQL-BINARY":                       {"0C", most32},
		"an SQL-UDT":                          {"1B", most32},
		"an XSD-BINHEX":                       {"84", most32},
		"an XSD-BASE64":                       {"85", most32},
		"an SQL-VARBINARY":                    {"0F", most64},
		"an SQL-IMAGE":                        {"17", big64},
		"an SQL-CHAR":                         {"0D", most32, "E4 04 00 00"},
		"an SQL-VARCHAR":                      {"10", most64, "E4 04 00 00"},
		"an SQL-TEXT":                         {"16", big64},
		"an attribute's value":                {nameDef("a"), "EF 00 00 01", "F8 01", "F6 01", "11", most64},
		"a namespace declaration's value":     {nameDef("xmlns"), "EF 00 01 00", "EF 00 00 00", "F8 02", "F6 01", "11", big64},
		"a value inside an element's content": {nameDef("a"), "EF 00 00 01", "F8 01", "0F", most64},
	} {
		t.Run(what, func(t *testing.T) {
			document := bin(t, append([]any{header}, rest...)...)
			refuses(t, document, len(document), "ends")
			if n := allocated(func() { _, _ = Decode(document) }); n > 16<<10 {
				t.Errorf("%d bytes were allocated to refuse a document of %d bytes", n, len(document))
			}
		})
	}
}

// A name is at most 1 MiB as it is stored, which is 524,288 UTF-16 code
// units: the bound the text reader puts on a tag. A longer one is refused
// by its length, before any of it is read.
func TestANameIsBoundedAt1MiB(t *testing.T) {
	longest := strings.Repeat("n", 1<<19)
	tree, err := Decode(bin(t, header, "F0 80 80 20", units(longest), "EF 00 00 01", "F8 01", "F7"))
	if err != nil {
		t.Fatalf("a name of 1 MiB: %v", err)
	}
	if got := tree.Content[0].(*Element).Name.Local; got != longest {
		t.Errorf("a name of 1 MiB was read as one of %d bytes", len(got))
	}
	over := bin(t, header, "F0 81 80 20", units(longest+"n"), "EF 00 00 01", "F8 01", "F7")
	refuses(t, over, 6, "1 MiB")
	refuses(t, bin(t, header, "F0 81 80 20"), 6, "1 MiB")
	refuses(t, bin(t, header, "F0 FF FF FF FF 07"), 6, "1 MiB")
	if n := allocated(func() { _, _ = Decode(over) }); n > 16<<10 {
		t.Errorf("%d bytes were allocated to refuse a name of more than 1 MiB", n)
	}
}

// A value has no bound: a text, a CDATA section, a comment and a blob of
// more than a name's 1 MiB are read.
func TestAValueHasNoBound(t *testing.T) {
	const units3MiB = "80 80 E0 00" // 1,572,864 code units, 3 MiB as stored
	text := strings.Repeat("v", 3<<19)
	for what, c := range map[string]struct {
		token string
		read  func(Node) string
	}{
		"an SQL-NVARCHAR": {"11", func(n Node) string { return n.(Value).V.(string) }},
		"an SQL-NCHAR":    {"0E", func(n Node) string { return n.(Value).V.(string) }},
		"a comment":       {"F3", func(n Node) string { return n.(Comment).Text }},
	} {
		tree, err := Decode(bin(t, header, c.token, units3MiB, units(text)))
		if err != nil {
			t.Errorf("%s of 3 MiB: %v", what, err)
			continue
		}
		if got := c.read(tree.Content[0]); got != text {
			t.Errorf("%s of 3 MiB was read as %d bytes", what, len(got))
		}
	}
	tree, err := Decode(bin(t, header, "0F", "80 80 C0 01", make([]byte, 3<<20)))
	if err != nil || len(tree.Content[0].(Value).V.([]byte)) != 3<<20 {
		t.Errorf("an SQL-VARBINARY of 3 MiB: %v", err)
	}
}

// nested is a document of elements one inside another, depth deep, each
// ended.
func nested(t testing.TB, depth int) []byte {
	return bin(t, header, nameDef("e"), "EF 00 00 01", bytes.Repeat([]byte{0xF8, 0x01}, depth), bytes.Repeat([]byte{0xF7}, depth))
}

// Elements nest 256 deep at most. The element that would be the 257th is
// refused at its token, by the bound's name, however many more follow it.
func TestNestingIsBounded(t *testing.T) {
	tree, err := Decode(nested(t, 256))
	if err != nil {
		t.Fatalf("256 elements deep: %v", err)
	}
	depth := 0
	for content := tree.Content; len(content) == 1; content = content[0].(*Element).Content {
		depth++
	}
	if depth != 256 {
		t.Errorf("256 elements deep were read as %d", depth)
	}
	// The 257th ELEMENT-TOKEN is 256 elements of two bytes after the first,
	// which is at byte 13.
	refuses(t, nested(t, 257), 13+2*256, "256 deep")
	deep := nested(t, 1<<20)
	refuses(t, deep, 13+2*256, "256 deep")
	if n := allocated(func() { _, _ = Decode(deep) }); n > 256<<10 {
		t.Errorf("%d bytes were allocated to refuse a document that nests a million deep", n)
	}
	// As deep as the bound, again and again, is no deeper.
	reads(t, bin(t, header, nameDef("e"), "EF 00 00 01", bytes.Repeat(bin(t, "F8 01 F8 01 F7 F7"), 300)),
		tree1(strings.Repeat(`{"element": {"uri": "", "prefix": "", "local": "e"}, "attributes": [], "content": [{"element": {"uri": "", "prefix": "", "local": "e"}, "attributes": [], "content": []}]}, `, 299)+
			`{"element": {"uri": "", "prefix": "", "local": "e"}, "attributes": [], "content": [{"element": {"uri": "", "prefix": "", "local": "e"}, "attributes": [], "content": []}]}`))
}

// What a refusal costs is in proportion to the bytes that are there: a
// document of many names, each of a length it does not hold, and one of an
// element with many attributes, each with a prefix of its own.
func TestADocumentOfManySmallItemsIsReadInProportion(t *testing.T) {
	var parts []any
	parts = append(parts, header)
	const n = 20000
	for i := range n {
		// A prefix of its own and a namespace of its own to each
		// attribute: names 2i+1 and 2i+2, qname i+2.
		parts = append(parts, nameDef("p"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676%26))))
		parts = append(parts, nameDef("u"), []byte{0xEF}, mb(uint64(2*i+2)), mb(uint64(2*i+1)), mb(uint64(2*i+2)))
	}
	parts = append(parts, nameDef("e"), []byte{0xEF, 0x00, 0x00}, mb(2*n+1), []byte{0xF8}, mb(n+1))
	for i := range n {
		parts = append(parts, []byte{0xF6}, mb(uint64(i+1)))
	}
	parts = append(parts, "F5 F7")
	document := bin(t, parts...)
	tree, err := Decode(document)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(tree.Content[0].(*Element).Attributes); got != n {
		t.Errorf("%d attributes were read as %d", n, got)
	}
	if got := allocated(func() { _, _ = Decode(document) }); got > uint64(64*len(document)) {
		t.Errorf("%d bytes were allocated to read a document of %d bytes", got, len(document))
	}
}

// definitions is n definitions one after another, each a qname of no name
// where qname is true (QNAMEDEF-TOKEN 0 0 0, four bytes) and an empty name
// where it is not (NAMEDEF-TOKEN 0, two bytes).
func definitions(n int, qname bool) []byte {
	one := []byte{0xF0, 0x00}
	if qname {
		one = []byte{0xEF, 0x00, 0x00, 0x00}
	}
	return bytes.Repeat(one, n)
}

// A document defines 65,536 names at most between two flushes, names and
// qnames counted together. The definition after them is refused at its
// token, by the limit's figure, whichever of the two it is and whatever it
// holds; a flush begins the count again.
func TestTheNamesOfADocumentAreBoundedAt65536(t *testing.T) {
	const most = 65536
	const words = "at most 65536 names and qnames together are defined between two flushes"
	// As many as the limit are read, of either kind and of both.
	for what, defs := range map[string][]byte{
		"65,536 names":                   definitions(most, false),
		"65,536 qnames":                  definitions(most, true),
		"40,000 names and 25,536 qnames": append(definitions(40000, false), definitions(25536, true)...),
	} {
		document := bin(t, header, defs, "F8 01 F7")
		if what == "65,536 names" {
			// No qname is defined, so no element can be: content alone.
			document = bin(t, header, defs, "F3", td("c"))
		}
		if _, err := Decode(document); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	// One more is refused at its token, which is at byte 5 and what the
	// definitions before it take.
	for _, c := range []struct {
		what   string
		defs   []byte
		more   string
		phrase string
	}{
		{"a name after 65,536 names", definitions(most, false), "F0 00", "NAMEDEF-TOKEN after 65536 definitions: " + words},
		{"a qname after 65,536 names", definitions(most, false), "EF 00 00 00", "QNAMEDEF-TOKEN after 65536 definitions: " + words},
		{"a name after 65,536 qnames", definitions(most, true), "F0 00", "NAMEDEF-TOKEN after 65536 definitions: " + words},
		{"a qname after 65,536 qnames", definitions(most, true), "EF 00 00 00", "QNAMEDEF-TOKEN after 65536 definitions: " + words},
		{"a name after 40,000 names and 25,536 qnames", append(definitions(40000, false), definitions(25536, true)...), "F0 00", "NAMEDEF-TOKEN after 65536 definitions: " + words},
		{"a qname after 1 name and 65,535 qnames", append(definitions(1, false), definitions(most-1, true)...), "EF 00 00 00", "QNAMEDEF-TOKEN after 65536 definitions: " + words},
		// It is refused for being one more, before anything of it is read:
		// a name longer than a name may be, and a definition cut short.
		{"a name too long after 65,536 names", definitions(most, false), "F0 81 80 20", "NAMEDEF-TOKEN after 65536 definitions"},
		{"a name's token alone after 65,536 qnames", definitions(most, true), "F0", "NAMEDEF-TOKEN after 65536 definitions"},
		{"a qname of names not defined after 65,536 qnames", definitions(most, true), "EF 09 09 09", "QNAMEDEF-TOKEN after 65536 definitions"},
	} {
		t.Run(c.what, func(t *testing.T) {
			refuses(t, bin(t, header, c.defs, c.more, "F3", td("c")), 5+len(c.defs), c.phrase)
		})
	}
	// A flush empties both tables, and the count begins again: 65,536
	// before it and 65,536 after it are read, and one more after it is
	// refused.
	flushed := bin(t, header, definitions(most, true), "E9", definitions(40000, false), definitions(25536, true))
	if _, err := Decode(bin(t, flushed, "F8 01 F7")); err != nil {
		t.Errorf("65,536 definitions, a flush and 65,536 more: %v", err)
	}
	refuses(t, bin(t, flushed, "F0 00"), len(flushed), "NAMEDEF-TOKEN after 65536 definitions: "+words)
	// A definition that is refused for itself does not count: the name
	// after 65,535 and one too long is not there to be one more.
	refuses(t, bin(t, header, definitions(most-1, false), "F0 81 80 20"), 5+2*(most-1)+1, "1 MiB")
}

// A document that goes on defining names is refused at the limit, and what
// is made for it is the table of 65,536 qnames as it grew, about 17 MiB,
// and nothing in proportion to the document: hand-made documents of 16 MiB
// and of 64 MiB, four million and sixteen million qnames, are refused for
// the same memory.
func TestADocumentOfNothingButNamesIsRefusedWithoutItsSizeInMemory(t *testing.T) {
	const most = 65536
	allocations := map[int]uint64{}
	for _, mib := range []int{16, 64} {
		document := bin(t, header, definitions(mib<<20/4, true))
		refuses(t, document, 5+4*most, "QNAMEDEF-TOKEN after 65536 definitions")
		allocations[mib] = allocated(func() { _, _ = Decode(document) })
		if allocations[mib] > 24<<20 {
			t.Errorf("%d bytes were allocated to refuse a document of %d MiB of qnames", allocations[mib], mib)
		}
	}
	if small, large := allocations[16], allocations[64]; large > small+small/4 {
		t.Errorf("%d bytes were allocated for 64 MiB of qnames and %d for 16 MiB: what is kept grows with the document", large, small)
	}
}

// longName is the definition of a name of 1 MiB as stored, the longest a
// name may be, and bare is that definition's token and length with no text.
var (
	longName = append([]byte{0xF0, 0x80, 0x80, 0x20}, units(strings.Repeat("n", 1<<19))...)
	bareLong = []byte{0xF0, 0x80, 0x80, 0x20}
)

// The names a document defines are 16 MiB together at most, as the document
// stores them, between two flushes. The name that would pass that is
// refused at its length, by the limit's figure, before its text is read;
// a name that fits, and an empty one, are read; a flush begins the count
// again.
func TestTheNamesOfADocumentAreBoundedAt16MiBTogether(t *testing.T) {
	const words = "the names defined between two flushes are at most 16 MiB together, which is 16777216 bytes"
	full := bin(t, header, bytes.Repeat(longName, 16))
	if _, err := Decode(bin(t, full, "F3", td("c"))); err != nil {
		t.Fatalf("16 names of 1 MiB: %v", err)
	}
	// The 16 MiB are there: an empty name fits, and a name of one code
	// unit does not, with its text or without it.
	if _, err := Decode(bin(t, full, "F0 00", "EF 00 00 11", "F8 01 F7")); err != nil {
		t.Errorf("an empty name after 16 MiB of names: %v", err)
	}
	for what, more := range map[string][]byte{
		"a name of one code unit":            nameDef("n"),
		"a name of one code unit, cut short": {0xF0, 0x01},
		"a name of 1 MiB with no text":       bareLong,
	} {
		t.Run(what, func(t *testing.T) {
			refuses(t, bin(t, full, more), len(full)+1, "after 16777216 bytes of names: "+words)
		})
	}
	// A name is refused when it would pass the limit, not when the limit
	// is reached: 15 MiB and one code unit, then a name of 1 MiB.
	almost := bin(t, header, bytes.Repeat(longName, 15), nameDef("n"))
	refuses(t, bin(t, almost, bareLong), len(almost)+1, "a name of 524288 UTF-16 code units after 15728642 bytes of names: "+words)
	// What is counted is what the document stores, two bytes a code unit,
	// whatever the text is: 8 MiB of code units that are three bytes each
	// of UTF-8 fit twice.
	wide := append([]byte{0xF0, 0x80, 0x80, 0x20}, units(strings.Repeat("\u4e2d", 1<<19))...)
	if _, err := Decode(bin(t, header, bytes.Repeat(wide, 16), "F3", td("c"))); err != nil {
		t.Errorf("16 names of 1 MiB of a character of three bytes in UTF-8: %v", err)
	}
	// A flush begins the count again.
	flushed := bin(t, full, "E9", bytes.Repeat(longName, 16))
	if _, err := Decode(bin(t, flushed, "F3", td("c"))); err != nil {
		t.Errorf("16 MiB of names, a flush and 16 MiB more: %v", err)
	}
	refuses(t, bin(t, flushed, bareLong), len(flushed)+1, "after 16777216 bytes of names: "+words)
}

// A document of nothing but long names is refused at the limit and not at
// its end: documents of 32 MiB and of 64 MiB of names are refused for the
// same memory, which is the 16 MiB of names that were read and nothing in
// proportion to the document.
func TestADocumentOfLongNamesIsRefusedWithoutItsSizeInMemory(t *testing.T) {
	allocations := map[int]uint64{}
	for _, names := range []int{32, 64} {
		document := bin(t, header, bytes.Repeat(longName, names))
		refuses(t, document, 5+16*len(longName)+1, "16 MiB together")
		allocations[names] = allocated(func() { _, _ = Decode(document) })
		// A name of letters is half its stored size as text: 8 MiB.
		if allocations[names] > 12<<20 {
			t.Errorf("%d bytes were allocated to refuse a document of %d MiB of names", allocations[names], names)
		}
	}
	if small, large := allocations[32], allocations[64]; large > small+small/4 {
		t.Errorf("%d bytes were allocated for 64 MiB of names and %d for 32 MiB: what is kept grows with the document", large, small)
	}
}

// A flush lets the names go: the scanner keeps none of them where it can
// still reach them, so a reply that flushes is not held in memory by names
// it can no longer use.
func TestAFlushKeepsNoNameReachable(t *testing.T) {
	s := &scanner{in: input{doc: bin(t, header, nameDef("before"), nameDef("too"), "EF 00 00 01", "EF 00 00 02", "E9", "F3", td("c"))}}
	if err := s.header(); err != nil {
		t.Fatal(err)
	}
	if ev, err := s.next(); err != nil || ev.Kind != CommentItem {
		t.Fatalf("the comment after the flush was read as kind %d and %v", ev.Kind, err)
	}
	for _, name := range s.names[:cap(s.names)] {
		if name != "" {
			t.Errorf("the scanner still holds the name %q after a flush", name)
		}
	}
	for _, q := range s.qnames[:cap(s.qnames)] {
		if q != (QName{}) {
			t.Errorf("the scanner still holds the qname %+v after a flush", q)
		}
	}
}
