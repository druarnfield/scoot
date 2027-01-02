package binxml

// What a refusal leaves behind: a scanner that gives the same refusal to
// every later call, and words of a bounded length.

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// maxReasonBytes bounds the words of a refusal in these tests. The longest
// the decoder can make quote the start of a prefix, cut at
// quotedPrefixRunes characters, each of which %q may write in 10 bytes.
const maxReasonBytes = 512

// scanToRefusal reads a document item by item up to its first error, and
// returns the scanner as the error left it.
func scanToRefusal(t *testing.T, document []byte) (*scanner, error) {
	t.Helper()
	s := &scanner{in: input{doc: document}}
	if err := s.header(); err != nil {
		return s, err
	}
	for {
		ev, err := s.next()
		if err != nil {
			return s, err
		}
		if ev.Kind == End {
			return s, nil
		}
	}
}

// refusalsOfEveryKind are documents the scanner refuses, one for each kind
// of refusal: in the header, of a token, of a value's rule after the value's
// bytes were taken, of a name, of a namespace, of a limit, and of a document
// that ends too soon. Each has more after the refused item that would read
// well by itself.
func refusalsOfEveryKind(t testing.TB) map[string][]byte {
	const rest = "88 07 F7"
	root := []any{header, nameDef("root"), "EF 00 00 01", "F8 01"}
	doc := func(parts ...any) []byte { return bin(t, append(append([]any{}, root...), parts...)...) }
	prefixed := []any{header, nameDef("p"), nameDef("e"), "EF 00 01 02"}
	return map[string][]byte{
		"a signature that is not DF FF":              bin(t, "DF FE 01 B0 04", nameDef("root"), "EF 00 00 01 F8 01 F7"),
		"version 3":                                  bin(t, "DF FF 03 B0 04", nameDef("root"), "EF 00 00 01 F8 01 F7"),
		"a standalone byte of 3":                     bin(t, header, "FE", td("1.0"), "03", nameDef("root"), "EF 00 00 01 F8 01 F7"),
		"a decimal of precision 39":                  doc("87 07 27 04 01 5E 0D 03 00", rest),
		"a decimal whose sign is 2":                  doc("0A 07 06 04 02 5E 0D 03 00", rest),
		"an unpaired surrogate":                      doc("11 02 3D D8 61 00", rest),
		"an SQL-DATETIME past a day's last tick":     doc("12 C8 AF 00 00 01 82 8B 01", rest),
		"a code page string of no bytes":             doc("10 00", rest),
		"a value of version 2 in version 1":          doc("7F DB B9 37", rest),
		"an XSD-QNAME of a qname not defined":        doc("8C 02", rest),
		"a value in an attribute":                    doc("F6 01", "87 07 27 04 01 5E 0D 03 00", "F5", rest),
		"a document type declaration":                doc("FC", td("root"), rest),
		"a nested document":                          doc("EC", header, "EB", rest),
		"a byte that is no token":                    doc("00", rest),
		"an end of attributes with none":             doc("F5", rest),
		"a token inside a CDATA section":             doc("F2", td("a"), "88 07", "F1", "F7"),
		"a token inside an element's attributes":     doc("F6 01", "F7", "F5", "F7"),
		"an end of an element with none open":        bin(t, header, "F7", nameDef("root"), "EF 00 00 01 F8 01 F7"),
		"a name longer than 1 MiB":                   doc("F0 81 80 20", rest),
		"a name that is not defined":                 doc("EF 00 00 05", rest),
		"an element of a qname not defined":          doc("F8 09", rest),
		"a multi-byte integer of six bytes":          doc("F8 FF FF FF FF FF 01", rest),
		"a prefix mapped to the empty namespace":     bin(t, append(append([]any{}, prefixed...), "F8 01", "F7", "F7")...),
		"an attribute with no prefix in a namespace": doc(nameDef("u"), "EF 02 00 01", "F6 02", "11", td("x"), "F5", "F7"),
		"elements more than 256 deep":                nested(t, 300),
		"a document that ends inside an element":     doc("88 07"),
		"a document that ends inside a value":        doc("88"),
		"a document that ends inside its header":     bin(t, "DF FF 01"),
	}
}

// A scanner that has refused a document reads no more of it: every later
// call of next gives the first refusal again, whatever follows the refused
// item. A value's bytes are taken before its rule is held, so a scanner
// that read on would hand over the element with no value and then the rest
// of the document.
func TestTheScannerGivesItsFirstRefusalEverAfter(t *testing.T) {
	for name, document := range refusalsOfEveryKind(t) {
		t.Run(name, func(t *testing.T) {
			s, first := scanToRefusal(t, document)
			if first == nil {
				t.Fatal("the document was read, and this test wants a refusal")
			}
			if _, err := Decode(document); err == nil || err.Error() != first.Error() {
				t.Fatalf("the scanner refused as %q, and Decode as %v", first, err)
			}
			for call := 1; call <= 4; call++ {
				ev, err := s.next()
				if err == nil {
					t.Fatalf("call %d of next after %q gave an item of kind %d, want the same refusal", call, first, ev.Kind)
				}
				if err != first {
					t.Fatalf("call %d of next after %q gave another error: %v", call, first, err)
				}
				if ev.Kind != 0 || ev.Raw != nil {
					t.Fatalf("call %d of next after %q gave an item with its error: %+v", call, first, ev)
				}
			}
		})
	}
}

// A document that was read to its end goes on ending: no refusal is kept
// for it.
func TestTheScannerEndsAgainAfterTheEnd(t *testing.T) {
	s, err := scanToRefusal(t, rootDoc(t, "88 07 F7"))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if ev, err := s.next(); err != nil || ev.Kind != End {
			t.Fatalf("after the end, next gave kind %d and %v", ev.Kind, err)
		}
	}
}

// prefixRefusals are documents whose refusal names a prefix, one for each
// such refusal, with the prefix given.
func prefixRefusals(t testing.TB, prefix string) map[string][]byte {
	// Names: 1 the prefix, 2 "n", 3 "u", 4 "v", 5 "xmlns:" and the prefix.
	names := []any{header, nameDef(prefix), nameDef("n"), nameDef("u"), nameDef("v"), nameDef("xmlns:" + prefix)}
	doc := func(parts ...any) []byte { return bin(t, append(append([]any{}, names...), parts...)...) }
	nv := func(s string) []byte { return append([]byte{0x11}, td(s)...) }
	return map[string][]byte{
		"an element's prefix mapped to the empty namespace":   doc("EF 00 01 02", "F8 01", "F7"),
		"an attribute's prefix mapped to the empty namespace": doc("EF 00 00 02", "EF 00 01 02", "F8 01", "F6 02", "F5", "F7"),
		"a namespace declaration with a local name":           doc("EF 00 00 02", "EF 00 05 02", "F8 01", "F6 02", nv("u"), "F5", "F7"),
		"a namespace declaration with a namespace URI":        doc("EF 00 00 02", "EF 03 05 00", "F8 01", "F6 02", nv("u"), "F5", "F7"),
		"a namespace declaration of the empty namespace":      doc("EF 00 00 02", "EF 00 05 00", "F8 01", "F6 02", nv(""), "F5", "F7"),
		"a prefix mapped to two namespaces":                   doc("EF 00 00 02", "EF 03 01 02", "EF 04 01 02", "F8 01", "F6 02", "F6 03", "F5", "F7"),
	}
}

// A refusal that names a prefix quotes a short one whole.
func TestARefusalQuotesAShortPrefixWhole(t *testing.T) {
	for name, document := range prefixRefusals(t, "pre") {
		t.Run(name, func(t *testing.T) {
			_, err := Decode(document)
			if err == nil || !strings.Contains(err.Error(), `pre"`) || strings.Contains(err.Error(), "characters") {
				t.Errorf("refused as %v, want the prefix \"pre\" whole and no word of its length", err)
			}
		})
	}
	// A prefix of exactly as many characters as are quoted is whole too.
	exact := strings.Repeat("p", quotedPrefixRunes)
	_, err := Decode(prefixRefusals(t, exact)["an element's prefix mapped to the empty namespace"])
	if err == nil || !strings.Contains(err.Error(), `"`+exact+`"`) || strings.Contains(err.Error(), "characters") {
		t.Errorf("refused as %v, want the prefix of %d characters whole", err, quotedPrefixRunes)
	}
}

// A prefix is a name, and a name may be 1 MiB. A refusal quotes the start
// of a long one and says how long it is: its words are short whatever the
// prefix, also when each character is written as an escape.
func TestARefusalCutsALongPrefix(t *testing.T) {
	for what, char := range map[string]string{
		"a letter":                          "p",
		"a control character":               "\x01",
		"a character no font has":           "\uFFFE",
		"a character outside the BMP":       "\U0010FFFF",
		"a letter of two code units, U+1D4": "\U0001D400",
	} {
		// The longest prefix a name's bound lets through: "xmlns:" and the
		// prefix are 524,288 code units together.
		n := (1<<19 - 6) / len(units(char))
		prefix := strings.Repeat(char, n)
		for name, document := range prefixRefusals(t, prefix) {
			t.Run(what+", "+name, func(t *testing.T) {
				_, err := Decode(document)
				refused, ok := err.(*Error)
				if !ok {
					t.Fatalf("the document gave %v, want a refusal", err)
				}
				if len(refused.Reason) > maxReasonBytes {
					t.Fatalf("a refusal of %d bytes, which begins %q: want %d at most", len(refused.Reason), refused.Reason[:200], maxReasonBytes)
				}
				if !utf8.ValidString(refused.Reason) {
					t.Errorf("the refusal is not text: %q", refused.Reason)
				}
				if want := fmt.Sprintf("the first %d of its ", quotedPrefixRunes); !strings.Contains(refused.Reason, want) || !strings.Contains(refused.Reason, " characters") {
					t.Errorf("refused as %q, want the words %q and the prefix's length", refused.Reason, want)
				}
			})
		}
		// One of them word for word: the prefix's start as Go quotes it,
		// and its length in characters.
		_, err := Decode(prefixRefusals(t, prefix)["an element's prefix mapped to the empty namespace"])
		want := fmt.Sprintf("an element's prefix %s (the first 32 of its %d characters) is mapped to the empty namespace", strconv.Quote(strings.Repeat(char, 32)), n)
		if err == nil || err.(*Error).Reason != want {
			t.Errorf("%s: refused as %v, want %q", what, err, want)
		}
	}
}
