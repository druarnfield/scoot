package binxml

// The Reader: a document read as it arrives (the SSAS reader spec #581,
// section 5). It stands on the scanner Decode stands on, over an input that
// fills from a source, so everything Decode is held to is held here to that
// input too: the documents' cases, a document cut at every byte, the fuzz
// target.

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/iotest"
)

// inPieces gives a document n bytes to a read, and then its end.
type inPieces struct {
	doc []byte
	n   int
}

func (p *inPieces) Read(b []byte) (int, error) {
	if len(p.doc) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.doc[:min(p.n, len(p.doc))])
	p.doc = p.doc[n:]
	return n, nil
}

// arriving are the ways a document reaches the Reader in these tests: a
// byte to a read, a few, as much as the Reader takes, and with the source's
// end told together with its last bytes.
var arriving = map[string]func(document []byte) io.Reader{
	"a byte to a read":       func(d []byte) io.Reader { return &inPieces{doc: d, n: 1} },
	"seven bytes to a read":  func(d []byte) io.Reader { return &inPieces{doc: d, n: 7} },
	"whole":                  func(d []byte) io.Reader { return &inPieces{doc: d, n: len(d) + 1} },
	"its end with its bytes": func(d []byte) io.Reader { return iotest.DataErrReader(bytes.NewReader(d)) },
}

// arrivingReader is the one Reader of these tests, begun again for each
// document as a connection's is for each reply: it keeps its buffer. No
// test here runs beside another.
var arrivingReader Reader

// decodeArriving is Decode over a document that arrives.
func decodeArriving(arrive func([]byte) io.Reader) func([]byte) (*Document, error) {
	return func(document []byte) (*Document, error) {
		r := &arrivingReader
		r.Begin(arrive(document))
		return decodeFrom(&r.s)
	}
}

// Every case of the documents gives, read as it arrives, what the case
// expects: the same tree, and the same refusal at the same byte.
func TestTheReaderReadsTheDocumentsCases(t *testing.T) {
	for how, arrive := range arriving {
		t.Run(how, func(t *testing.T) {
			results, err := runFolder(documentsDir, binxmlRulings, decodeArriving(arrive))
			if err != nil {
				t.Fatal(err)
			}
			names := make([]string, 0, len(results))
			for name := range results {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				if r := results[name]; r.problem != "" {
					t.Errorf("%s: %s", name, r.problem)
				}
			}
		})
	}
}

// sameArriving holds a document read as it arrives to what Decode made of
// it: the same tree, or the same refusal in the same words.
func sameArriving(t *testing.T, document []byte, ways ...string) {
	t.Helper()
	want, wantErr := Decode(document)
	if len(ways) == 0 {
		for how := range arriving {
			ways = append(ways, how)
		}
	}
	for _, how := range ways {
		arrive := arriving[how]
		got, err := decodeArriving(arrive)(bytes.Clone(document))
		switch {
		case (err == nil) != (wantErr == nil), err != nil && err.Error() != wantErr.Error():
			t.Fatalf("%s: Decode gave the error %v, and the Reader %v", how, wantErr, err)
		case err != nil:
			var refused *Error
			if !errors.As(err, &refused) {
				t.Fatalf("%s: the Reader's error is a %T: %v", how, err, err)
			}
		default:
			a, _ := encodeTree(want)
			b, _ := encodeTree(got)
			if a != b {
				t.Fatalf("%s: the Reader's tree is not Decode's: %s", how, firstDifference(a, b))
			}
		}
	}
}

// A reply real SSAS sent, cut at every byte, is refused as it arrives where
// Decode refuses it whole, and reads to the same tree uncut.
func TestTheReaderReadsRealRepliesCutAtEveryByte(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(realRepliesDir, "*.binxml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no real reply in %s: %v", realRepliesDir, err)
	}
	for _, file := range files {
		document, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(strings.TrimSuffix(filepath.Base(file), ".binxml"), func(t *testing.T) {
			sameArriving(t, document)
			// A byte to a read, at every cut, is a read for every byte of
			// every cut: the two ways that end a read inside a value are
			// enough there.
			// At each cut the two are held to the same refusal, item by
			// item and with no tree made: a tree for every cut of every
			// reply is most of a minute.
			var r Reader
			for cut := range len(document) {
				_, want := scanToRefusal(t, document[:cut])
				r.Begin(&inPieces{doc: document[:cut], n: 7})
				got := readToEnd(&r)
				if (got == nil) != (want == nil) || got != nil && got.Error() != want.Error() {
					t.Fatalf("cut at byte %d: the scanner over the bytes gave %v, and the Reader %v", cut, want, got)
				}
				if got != nil && !r.Ended() {
					t.Fatalf("cut at byte %d: the Reader does not say the document ended: %v", cut, got)
				}
			}
		})
	}
}

// errLost is a source's failure that is not its end.
var errLost = errors.New("the socket was lost")

// A source that fails is not a document that ended: the Reader gives the
// source's own error, whatever it was reading, and says the document did
// not end.
func TestASourceThatFailsIsNotADocumentThatEnded(t *testing.T) {
	document, err := os.ReadFile(filepath.Join(realRepliesDir, "tabular-dax-names.binxml"))
	if err != nil {
		t.Fatal(err)
	}
	for cut := range len(document) {
		var r Reader
		r.Begin(io.MultiReader(bytes.NewReader(document[:cut]), iotest.ErrReader(errLost)))
		err := readToEnd(&r)
		if err != errLost {
			t.Fatalf("cut at byte %d by a source that failed, the Reader gave %v", cut, err)
		}
		if r.Ended() {
			t.Fatalf("cut at byte %d by a source that failed, the Reader says the document ended", cut)
		}
	}
}

// A document that ends too soon is told from one that is refused: both are
// an *Error, and Ended is true of the first alone.
func TestADocumentThatEndsIsToldFromOneRefused(t *testing.T) {
	document, err := os.ReadFile(filepath.Join(realRepliesDir, "tabular-dax-names.binxml"))
	if err != nil {
		t.Fatal(err)
	}
	var r Reader
	r.Begin(bytes.NewReader(document))
	if err := readToEnd(&r); err != nil || r.Ended() {
		t.Fatalf("the whole reply: %v, ended %v", err, r.Ended())
	}
	r.Begin(bytes.NewReader(document[:len(document)-1]))
	var refused *Error
	if err := readToEnd(&r); !errors.As(err, &refused) || !r.Ended() || refused.Offset != len(document)-1 {
		t.Fatalf("a reply short of its last byte: %v, ended %v", err, r.Ended())
	}
	// 0xFF is no token of the grammar.
	damaged := bytes.Clone(document)
	damaged[len(damaged)-1] = 0xFF
	r.Begin(bytes.NewReader(damaged))
	if err := readToEnd(&r); !errors.As(err, &refused) || r.Ended() || refused.Offset != len(document)-1 {
		t.Fatalf("a reply whose last byte is no token: %v, ended %v", err, r.Ended())
	}
}

// readToEnd reads every item of a document and returns the error that
// stopped it, or nil at the document's end.
func readToEnd(r *Reader) error {
	for {
		item, err := r.Next()
		if err != nil {
			return err
		}
		if item.Kind == End {
			return nil
		}
	}
}

// The items of a reply, as a caller of the Reader meets them: an element's
// name, a value's type and its stored bytes, which are the document's own.
func TestTheReaderGivesAValueAsItsStoredBytes(t *testing.T) {
	// <root a="x">7<!-- c --></root>, the 7 an SQL-INT.
	document := bin(t, header, nameDef("root"), nameDef("a"), "EF 00 00 01", "EF 00 00 02",
		"F8 01", "F6 02", "11", td("x"), "F5", "02 07 00 00 00", "F3", td("c"), "F7")
	var r Reader
	r.Begin(&inPieces{doc: document, n: 1})
	type seen struct {
		kind ItemKind
		name string
		typ  Type
		raw  string
		text string
	}
	var got []seen
	for {
		item, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, seen{item.Kind, item.Name.Local, item.Type, string(item.Raw), item.Text})
		if item.Kind == End {
			break
		}
	}
	want := []seen{
		{kind: ElementStart, name: "root"},
		{kind: AttributeStart, name: "a"},
		{kind: AtomicValue, typ: SQLNVarChar, raw: "x\x00"},
		{kind: AttributesEnd},
		{kind: AtomicValue, typ: SQLInt, raw: "\x07\x00\x00\x00"},
		{kind: CommentItem, text: "c"},
		{kind: ElementEnd},
		{kind: End},
	}
	if len(got) != len(want) {
		t.Fatalf("%d items, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d is %+v, want %+v", i, got[i], want[i])
		}
	}
	if r.Version() != 1 {
		t.Errorf("version %d", r.Version())
	}
	if got := string(AppendText(nil, []byte("h\x00\xe9\x00\x3d\xd8\x00\xde"))); got != "hé😀" {
		t.Errorf("AppendText gave %q", got)
	}
}

// Reading a long reply as it arrives keeps a buffer of what is being read
// and not of the reply: the buffer is moved along, and a value longer than
// it grows it once.
func TestTheReaderHoldsWhatItReadsAndNotTheReply(t *testing.T) {
	var doc bytes.Buffer
	doc.Write(bin(t, header, nameDef("root"), "EF 00 00 01", "F8 01"))
	value := bin(t, "02 07 00 00 00")
	const values = 400_000 // 2 MB of values
	for range values {
		doc.Write(value)
	}
	doc.WriteByte(0xF7)
	var r Reader
	n := allocated(func() {
		r.Begin(bytes.NewReader(doc.Bytes()))
		if err := readToEnd(&r); err != nil {
			t.Fatal(err)
		}
	})
	if n > 256<<10 {
		t.Errorf("%d bytes were allocated to read a reply of %d bytes", n, doc.Len())
	}
}

// A Reader that is told to refuses an extension (2.1.10) by name, at the
// token's byte, wherever metadata may stand; one that is not told reads
// past it, as Decode does, which is what the documents say.
func TestAReaderToldToRefusesAnExtension(t *testing.T) {
	nv := append([]byte{0x11}, td("x")...)
	for what, c := range map[string]struct {
		document []byte
		at       int
	}{
		"before the content":         {bin(t, header, "EA 00", nv), 5},
		"among an element's content": {rootDoc(t, nv, "EA 03 F8 F7 FC", nv, "F7"), 25},
		"among its attributes":       {rootDoc(t, "F6 01", "EA 01 F5", nv, "F5", "F7"), 23},
	} {
		t.Run(what, func(t *testing.T) {
			if _, err := Decode(c.document); err != nil {
				t.Fatalf("Decode: %v", err)
			}
			var r Reader
			r.Begin(bytes.NewReader(c.document))
			if err := readToEnd(&r); err != nil {
				t.Fatalf("a Reader that was not told: %v", err)
			}
			r.RefuseExtensions = true
			r.Begin(bytes.NewReader(c.document))
			var refused *Error
			err := readToEnd(&r)
			if !errors.As(err, &refused) || refused.Offset != c.at || refused.Reason != "EXTN-TOKEN: an extension is not read" || r.Ended() {
				t.Fatalf("a Reader that was told gave %v, want the extension refused at byte %d", err, c.at)
			}
		})
	}
}
