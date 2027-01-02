package binxml

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// fuzzSeeds are documents of every kind the decoder's own tests read: the
// documents' two examples, each atomic type in both versions, and a
// document with an XML declaration, attributes, a CDATA section, a flush
// and an extension.
func fuzzSeeds(t testing.TB) [][]byte {
	seeds := [][]byte{
		{},
		bin(t, header),
		bin(t, `DF FF 01 B0 04 F0 04 72 00 6F 00 6F 00 74 00 EF 00 00 01 F8 01 11 02 0A 00 09 00 F0 02 70 00 69 00
			F4 02 04 74 00 65 00 78 00 74 00 11 02 0A 00 09 00 F3 07 63 00 6F 00 6D 00 6D 00 65 00 6E 00 74 00 11 01 0A 00 F7`),
		bin(t, header, nameDef("ns"), nameDef("prefix"), nameDef("localName"), "EF 01 02 03", "F8 01",
			nameDef("xmlns:prefix"), "EF 00 04 00", "F6 02", "11", td("ns"), "F5", "F7"),
		bin(t, header, "FE", td("1.0"), "FD", td("utf-16"), "01", nameDef("a"), "EF 00 00 01", "F8 01", "F6 01", "11", td("x"),
			"86 01", "F5", "F2", td("a"), "F2", td("b"), "F1", "EA 02 00 00", "E9", nameDef("b"), "EF 00 00 01", "F8 01", "F7", "F7"),
		bin(t, header, "FC", td("root")),
		bin(t, header, "EC", header, "EB"),
		nested(t, 300),
		// A refusal that names a prefix longer than it quotes.
		bin(t, header, nameDef(strings.Repeat("\x01", 600)), nameDef("e"), "EF 00 01 02", "F8 01", "F7"),
	}
	for version, values := range map[string][]valueCase{"01": valuesOfVersion1, "02": valuesOfVersion2} {
		for _, c := range values {
			seeds = append(seeds, bin(t, "DF FF", version, "B0 04", nameDef("root"), "EF 00 00 01", "F8 01", "F6 01", c.bytes, "F5", c.bytes, "F7"))
		}
	}
	return seeds
}

// checkDecode holds one call of Decode to the interface, whatever the
// bytes: a tree or an *Error that names a byte of the document, never both
// and never a panic; a refusal in words of a bounded length, which the
// scanner under Decode gives again to every later call; the same result
// from a Reader the document arrives at; a tree the cases' form can write, so one whose every
// value is of its type's Go type and whose every string is text; the same
// result a second time; and a tree that shares nothing with the bytes it
// was read from.
func checkDecode(t *testing.T, document []byte) {
	t.Helper()
	before := bytes.Clone(document)
	sameArriving(t, document, "seven bytes to a read")
	tree, err := Decode(document)
	if !bytes.Equal(before, document) {
		t.Fatal("Decode changed the document")
	}
	if err != nil {
		var refused *Error
		switch {
		case tree != nil:
			t.Fatalf("a tree and the error %v", err)
		case !errors.As(err, &refused):
			t.Fatalf("the error is a %T: %v", err, err)
		case refused.Offset < 0 || refused.Offset > len(document):
			t.Fatalf("a document of %d bytes is refused at byte %d: %v", len(document), refused.Offset, err)
		case refused.Reason == "":
			t.Fatalf("a refusal at byte %d gives no reason", refused.Offset)
		case len(refused.Reason) > maxReasonBytes:
			t.Fatalf("a refusal at byte %d is %d bytes long, want %d at most: it begins %q", refused.Offset, len(refused.Reason), maxReasonBytes, refused.Reason[:maxReasonBytes])
		}
		s, first := scanToRefusal(t, document)
		if first == nil || first.Error() != err.Error() {
			t.Fatalf("Decode refused as %q, and the scanner as %v", err, first)
		}
		for range 2 {
			if ev, later := s.next(); later != first || ev.Kind != 0 || ev.Raw != nil {
				t.Fatalf("after the refusal %q, the scanner gave an item of kind %d and the error %v", first, ev.Kind, later)
			}
		}
		if _, again := Decode(document); again == nil || again.Error() != err.Error() {
			t.Fatalf("refused as %q, and a second time as %v", err, again)
		}
		return
	}
	written, err := encodeTree(tree)
	if err != nil {
		t.Fatalf("the tree is not one of its description: %v", err)
	}
	if depth := depthOf(tree.Content); depth > maxDepth {
		t.Fatalf("the tree nests %d deep", depth)
	}
	second, err := Decode(document)
	if err != nil {
		t.Fatalf("read once, and refused a second time: %v", err)
	}
	if again, _ := encodeTree(second); again != written {
		t.Fatal("the document gave two trees")
	}
	// The tree holds nothing of the document's own bytes.
	for i := range document {
		document[i] = ^document[i]
	}
	if after, _ := encodeTree(tree); after != written {
		t.Fatal("the tree changed when the document's bytes were changed")
	}
	copy(document, before)
}

// depthOf is how deep elements nest in content.
func depthOf(content []Node) int {
	depth := 0
	for _, n := range content {
		if e, ok := n.(*Element); ok {
			depth = max(depth, 1+depthOf(e.Content))
		}
	}
	return depth
}

// FuzzDecode gives Decode any bytes at all. Run it with
// go test -fuzz FuzzDecode ./internal/xmla/binxml; without -fuzz it reads
// the seeds and whatever a run has left in testdata/fuzz.
func FuzzDecode(f *testing.F) {
	for _, seed := range fuzzSeeds(f) {
		f.Add(seed)
	}
	f.Fuzz(checkDecode)
}

// Every seed cut at every byte, and with every byte in turn changed, is
// held to the interface: the fuzzer's first steps, run every time.
func TestDecodeHoldsToItsInterfaceOnDamagedDocuments(t *testing.T) {
	for _, seed := range fuzzSeeds(t) {
		if len(seed) > 400 {
			continue
		}
		for cut := range len(seed) + 1 {
			checkDecode(t, bytes.Clone(seed[:cut]))
		}
		for i := range seed {
			for _, b := range []byte{0x00, 0x01, 0x7F, 0x80, 0xFF, seed[i] ^ 0x01, seed[i] ^ 0x80, 0xF8, 0xF6, 0xF5, 0xF7, 0xF2, 0xF1, 0xE9, 0xEA} {
				damaged := bytes.Clone(seed)
				damaged[i] = b
				checkDecode(t, damaged)
			}
		}
	}
}
