package xmla

// Fuzz targets for the frame readers and the row tokenizer. Their seeds run
// as ordinary tests; to fuzz, name one target:
//
//	go test -run '^$' -fuzz '^FuzzRows$' -fuzztime 1m -fuzzminimizetime 20x ./internal/xmla
//
// Without the last flag Go spends most of the time making inputs smaller.
//
// The seeds come from the fixtures in testdata.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// rowsetFixtures are the fixtures the row tokenizer is seeded from. A found
// input names its fixture by its place here, so add to the end only.
var rowsetFixtures = []string{
	"tabular-dax-table.xml", "tabular-dax-typed-row.xml",
	"md-mdx-typed.xml", "md-mdx-cell-error.xml", "tabular-mdx-cell-error.xml",
}

func fuzzFixture(tb testing.TB, name string) []byte {
	tb.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

// sameEnd reports whether two reads of the same bytes ended alike.
func sameEnd(a, b error) bool {
	if a == nil || b == nil {
		return a == b
	}
	var x, y *Error
	if errors.As(a, &x) != errors.As(b, &y) {
		return false
	}
	return x == nil && a == b || x != nil && x.Kind == y.Kind && x.Error() == y.Error()
}

// FuzzDIMEMessage reads arbitrary bytes as one DIME message. However the
// bytes arrive the result is the same, a message read whole is the one a
// reader that holds all the bytes finds, and a failure is the socket's end or
// a Response error.
func FuzzDIMEMessage(f *testing.F) {
	document := fuzzFixture(f, "tabular-dax-table.xml")
	whole := appendDIMEMessage(nil, requestOptions, document)
	f.Add(whole)
	f.Add(whole[:len(whole)/2])
	f.Add(dimeChunks(document, 700))
	f.Add(dimeChunks([]byte("<a/>"), 3))
	f.Add(dimeChunks(nil, 1))
	f.Fuzz(func(t *testing.T, wire []byte) {
		got, err := readMessage(bufio.NewReader(bytes.NewReader(wire)))
		slow, slowErr := readMessage(bufio.NewReaderSize(iotest.OneByteReader(bytes.NewReader(wire)), 16))
		if !bytes.Equal(got, slow) || !sameEnd(err, slowErr) {
			t.Fatalf("read whole: %q, %v; a byte at a time: %q, %v", got, err, slow, slowErr)
		}
		want, ok := wholeDIMEMessage(wire)
		if ok != (err == nil) {
			t.Fatalf("the reader ended with %v; a message is there: %v", err, ok)
		}
		if ok && !bytes.Equal(got, want) {
			t.Fatalf("read %q, want %q", got, want)
		}
		var xe *Error
		if err != nil && err != io.EOF && err != errCut && (!errors.As(err, &xe) || xe.Kind != Response) {
			t.Fatalf("an error of no expected kind: %v", err)
		}
	})
}

// wholeDIMEMessage is the oracle: the same message found by arithmetic over
// bytes that are all there ([MS-SSAS] 2.1.1).
func wholeDIMEMessage(wire []byte) (data []byte, ok bool) {
	padded := func(n uint64) uint64 { return (n + 3) / 4 * 4 }
	for first := true; ; first = false {
		if len(wire) < 12 || wire[0]>>3 != 1 || (wire[0]&4 != 0) != first {
			return nil, false
		}
		before := 12 + padded(uint64(binary.BigEndian.Uint16(wire[2:]))) +
			padded(uint64(binary.BigEndian.Uint16(wire[4:]))) + padded(uint64(binary.BigEndian.Uint16(wire[6:])))
		n := uint64(binary.BigEndian.Uint32(wire[8:]))
		if uint64(len(wire)) < before+padded(n) {
			return nil, false
		}
		data = append(data, wire[before:before+n]...)
		if wire[0]&2 != 0 {
			return data, true
		}
		wire = wire[before+padded(n):]
	}
}

// xorSealer is a seal with no state: the data with every bit flipped, and a
// token that holds its XOR. Fuzzed bytes get past it often enough to reach
// the code behind.
type xorSealer struct{ maxChunk int }

func flip(b []byte) (flipped []byte, sum byte) {
	flipped = make([]byte, len(b))
	for i, c := range b {
		flipped[i] = ^c
		sum ^= c
	}
	return flipped, sum
}

func (s xorSealer) Seal(plain []byte) (data, token []byte, err error) {
	data, sum := flip(plain)
	return data, []byte{sum}, nil
}

func (s xorSealer) Unseal(data, token []byte) ([]byte, error) {
	plain, sum := flip(data)
	if len(token) > 0 && token[0] != sum {
		return nil, errors.New("bad token")
	}
	return plain, nil
}

func (s xorSealer) MaxChunk() int { return s.maxChunk }

// FuzzSealedFrames reads arbitrary bytes as the sealed frames of one message,
// spread over DIME records of any size. The records' boundaries change
// nothing, and a message that does not end with a whole frame that unseals is
// a Response error.
func FuzzSealedFrames(f *testing.F) {
	for _, name := range rowsetFixtures {
		sealed, err := appendSealed(nil, xorSealer{maxChunk: 500}, fuzzFixture(f, name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(sealed, uint16(700))
		f.Add(sealed[:len(sealed)-1], uint16(300))
		f.Add(sealed[:502], uint16(1000))
	}
	f.Add([]byte("\x00\x00\x00\x00\x01\x00\x00\x00a"), uint16(0))
	f.Add([]byte("\xff\xff\xff\xff"), uint16(1))
	f.Fuzz(func(t *testing.T, sealed []byte, record uint16) {
		m, err := readDIMEMessage(bufio.NewReader(bytes.NewReader(dimeChunks(sealed, int(record)+1))))
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(&frameReader{r: m, s: xorSealer{}})

		// The oracle: the frames taken from bytes that are all there.
		var want []byte
		rest, good := sealed, true
		for good && len(rest) > 0 {
			if good = len(rest) >= 4; !good {
				break
			}
			data := 4 + int(binary.LittleEndian.Uint16(rest))
			end := data + int(binary.LittleEndian.Uint16(rest[2:]))
			if good = len(rest) >= end; !good {
				break
			}
			plain, err := xorSealer{}.Unseal(rest[4:data], rest[data:end])
			if good = err == nil; good {
				want, rest = append(want, plain...), rest[end:]
			}
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("read %q, want %q", got, want)
		}
		if good != (err == nil) {
			t.Fatalf("the frames ended with %v; all of them are good: %v", err, good)
		}
		var xe *Error
		if err != nil && (!errors.As(err, &xe) || xe.Kind != Response) {
			t.Fatalf("not a Response error: %v", err)
		}
	})
}

// FuzzRows reads arbitrary bytes after a fixture's schema block, with
// encoding/xml as the oracle. The tokenizer reads a document cleanly only
// when the oracle does, and to the same cells. What the oracle reads and it
// refuses is in notRead. Where the server reports an error, in Exception or
// Messages among the rows or in an Error inside a cell, the tokenizer's
// error may be a Statement or Connection one as well as a Response one.
func FuzzRows(f *testing.F) {
	heads := make([][]byte, len(rowsetFixtures))
	for i, name := range rowsetFixtures {
		head, rest, ok := bytes.Cut(fuzzFixture(f, name), []byte("</xsd:schema>"))
		if !ok {
			f.Fatalf("%s holds no schema block", name)
		}
		heads[i] = append(head, "</xsd:schema>"...)
		f.Add(uint8(i), rest)
	}
	const id, end = "Product_x005B_Product_x0020_Id_x005D_", "</root></return></ExecuteResponse></soap:Body></soap:Envelope>"
	for _, rows := range []string{
		"", "<row/>", "<row></row>", "<row >\r\n\t<" + id + "/></row >",
		"<row><" + id + " xsi:nil='true'/></row>",
		"<row><" + id + " a=\"/>\" b='\"'>&lt;&#x1F600;&#65;\r\na\rb]&gt;</" + id + "></row>",
	} {
		f.Add(uint8(0), []byte(rows+end))
	}
	// What the server reports among the rows and inside a cell.
	const exception = `xmlns="urn:schemas-microsoft-com:xml-analysis:exception"`
	for _, rows := range []string{
		"<row/><Messages " + exception + `><Warning WarningCode="1" Description="w"/></Messages><row/>`,
		"<row/><Exception " + exception + "/><Messages " + exception + `><Error ErrorCode="3239837705" Description="e"/></Messages>`,
		"<row><" + id + "><Error><ErrorCode>3238658121</ErrorCode><Description>e</Description></Error></" + id + "></row>",
	} {
		f.Add(uint8(0), []byte(rows+end))
	}
	// Attribute names XML allows and the tokenizer refuses.
	for _, name := range []string{"é", "a\u65e5", "xé:b", ":a", "a:", "a:1"} {
		f.Add(uint8(0), []byte("<row><"+id+" b='1' "+name+" = \"1\">1</"+id+"></row>"+end))
	}
	// Found by fuzzing: a closing tag whose prefix is not a name.
	f.Add(uint8(0), []byte(strings.Replace(end, "</soap:Body>", "</:Body>", 1)))
	f.Fuzz(func(t *testing.T, fixture uint8, rest []byte) {
		document := slices.Concat(heads[int(fixture)%len(heads)], rest)
		rows, err := fuzzOpen(document, 64<<10)
		if err != nil {
			t.Fatalf("the head of the fixture does not read: %v", err)
		}
		names := rows.names
		got, gotErr := fuzzText(rows)

		// The smallest buffer there is puts a boundary every few bytes.
		small, err := fuzzOpen(document, 16)
		if err != nil {
			t.Fatalf("the head of the fixture does not read: %v", err)
		}
		if again, err := fuzzText(small); !sameEnd(gotErr, err) || !slices.EqualFunc(got, again, slices.Equal[[]string]) {
			t.Fatalf("through a small buffer: %q, %v\nthrough a large one: %q, %v", again, err, got, gotErr)
		}

		want, wantErr := oracleRows(rest, names)
		switch {
		case gotErr == nil && wantErr != nil:
			t.Fatalf("the rows ended cleanly; encoding/xml: %v", wantErr)
		case gotErr != nil && wantErr == nil && !notRead(rest):
			t.Fatalf("encoding/xml reads the rows; the tokenizer: %v", gotErr)
		case gotErr == nil && !slices.EqualFunc(got, want, slices.Equal[[]string]):
			t.Fatalf("read\n%q\nwant\n%q", got, want)
		}

		// The same bytes read by their declared types: an end or a Response
		// error, and no more rows than as text.
		typed, err := fuzzOpen(document, 64<<10)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for typed.Next() {
			n++
		}
		var xe *Error
		if err := typed.Err(); err != nil && (!errors.As(err, &xe) || xe.Kind != Response && !(wantErr == errServerSaid && (xe.Kind == Statement || xe.Kind == Connection))) {
			t.Fatalf("not a Response error, nor one the server reported: %v", err)
		}
		if n > len(got) || typed.Err() == nil && n != len(got) {
			t.Fatalf("%d typed rows (%v), %d as text (%v)", n, typed.Err(), len(got), gotErr)
		}
	})
}

// fuzzOpen reads a document's head through a buffer of the size.
func fuzzOpen(document []byte, buffer int) (*Rows, error) {
	c := &Conn{body: bufio.NewReaderSize(nil, buffer)}
	rows, err := c.readRowset(bytes.NewReader(document))
	if err != nil {
		return nil, err
	}
	// A statement with no context to end it, as Query would give.
	rows.st = &statement{ctx: context.Background(), stop: func() bool { return true }}
	return rows, nil
}

const nullCell = "\x00null" // no cell's text holds a NUL

// fuzzText reads every row as printed text, whatever the columns declare.
func fuzzText(rows *Rows) ([][]string, error) {
	for i := range rows.cols {
		rows.cols[i].Type = String
	}
	var all [][]string
	for rows.Next() {
		cells := make([]string, len(rows.Row()))
		for i, v := range rows.Row() {
			if cells[i] = v.Str; v.Kind == Null {
				cells[i] = nullCell
			}
		}
		all = append(all, cells)
	}
	return all, rows.Err()
}

// oracleRows reads what follows a schema block with encoding/xml: the rows,
// then the end tags of the document. RawToken leaves the nesting to its
// caller, since the bytes start inside elements the head opened. The prefixes
// of the closing tags are not compared, here or in the tokenizer.
func oracleRows(rest []byte, names [][]byte) ([][]string, error) {
	o := &oracle{
		dec:   xml.NewDecoder(bytes.NewReader(rest)),
		names: names,
		open:  []string{"Envelope", "Body", "ExecuteResponse", "return", "root"},
		col:   -1,
	}
	for {
		tok, err := o.dec.RawToken()
		if err == io.EOF {
			if len(o.open) > 0 {
				return nil, errors.New("the document is not closed")
			}
			return o.all, nil
		}
		if err != nil {
			return nil, err
		}
		if err := o.token(tok); err != nil {
			return nil, err
		}
	}
}

// oracle is where oracleRows is in the rows: the elements still open above
// them, the rows read, the row being read and the cell being read, if any.
type oracle struct {
	dec   *xml.Decoder
	names [][]byte
	open  []string
	all   [][]string
	row   []string
	seen  map[int]bool
	col   int
	text  string
	null  bool
	tail  bool
}

// rawName is a name as written, with its prefix.
func rawName(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

// column is the index of the named column, or -1.
func (o *oracle) column(name string) int {
	return slices.IndexFunc(o.names, func(n []byte) bool { return string(n) == name })
}

func (o *oracle) token(tok xml.Token) error {
	switch tok := tok.(type) {
	case xml.StartElement:
		return o.start(tok)
	case xml.EndElement:
		return o.end(tok)
	case xml.CharData:
		if o.col >= 0 {
			o.text += string(tok)
		} else if strings.Trim(string(tok), " \t\r\n") != "" {
			return errors.New("text outside a cell")
		}
	}
	return nil
}

// report reads what the server reports at a start tag, if it is a report,
// and says whether it was.
func (o *oracle) report(tok xml.StartElement) (bool, error) {
	column := o.row != nil && o.col < 0 && o.column(rawName(tok.Name)) >= 0
	switch local := tok.Name.Local; {
	case o.col >= 0 && (local == "Error" || local == "Exception" || local == "Messages"):
		return true, errServerSaid
	case o.col < 0 && !column && len(o.open) > 0 && (local == "Exception" || local == "Messages"):
		failed, err := oracleReport(o.dec, tok)
		if err != nil {
			return true, err
		}
		if failed {
			return true, errServerSaid
		}
		return true, nil
	}
	return false, nil
}

func (o *oracle) start(tok xml.StartElement) error {
	if reported, err := o.report(tok); reported || err != nil {
		return err
	}
	name := rawName(tok.Name)
	switch {
	case o.tail || o.row == nil && name != "row" || o.col >= 0:
		return fmt.Errorf("<%s> has no place here", name)
	case o.row == nil:
		o.row, o.seen = slices.Repeat([]string{nullCell}, len(o.names)), map[int]bool{}
	default:
		o.col = o.column(name)
		if o.col < 0 || o.seen[o.col] {
			return fmt.Errorf("<%s> is not a column, or is there twice", name)
		}
		o.seen[o.col] = true
		o.text, o.null = "", slices.ContainsFunc(tok.Attr, func(a xml.Attr) bool {
			return rawName(a.Name) == "xsi:nil" && (a.Value == "true" || a.Value == "1")
		})
	}
	return nil
}

func (o *oracle) end(tok xml.EndElement) error {
	switch name := rawName(tok.Name); {
	case o.col >= 0:
		if name != string(o.names[o.col]) {
			return fmt.Errorf("</%s> closes a cell", name)
		}
		if !o.null {
			o.row[o.col] = o.text
		}
		o.col = -1
	case o.row != nil:
		if name != "row" {
			return fmt.Errorf("</%s> closes a row", name)
		}
		o.all, o.row = append(o.all, o.row), nil
	default:
		o.tail = true
		if len(o.open) == 0 || tok.Name.Local != o.open[len(o.open)-1] {
			return fmt.Errorf("</%s> closes nothing", name)
		}
		o.open = o.open[:len(o.open)-1]
	}
	return nil
}

// errServerSaid is the oracle's word for a reply in which the server reported
// an error: an Exception, Messages that hold an Error, or an element inside a
// cell where an Error may stand.
var errServerSaid = errors.New("the server reported an error")

// oracleReport reads an Exception or Messages element, whose start tag was
// just read, through its end tag, and says whether it reports an error.
// Messages that hold no Error, only warnings, do not.
func oracleReport(dec *xml.Decoder, start xml.StartElement) (failed bool, err error) {
	failed = start.Name.Local == "Exception"
	open := []xml.Name{start.Name}
	for len(open) > 0 {
		tok, err := dec.RawToken()
		if err == io.EOF {
			return false, errors.New("the document ends inside a report")
		}
		if err != nil {
			return false, err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			if len(open) == 1 && tok.Name.Local == "Error" {
				failed = true
			}
			open = append(open, tok.Name)
		case xml.EndElement:
			if tok.Name != open[len(open)-1] {
				return false, fmt.Errorf("</%s> closes nothing in a report", tok.Name.Local)
			}
			open = open[:len(open)-1]
		}
	}
	return failed, nil
}

// What XML allows and the tokenizer refuses: comments, CDATA sections,
// processing instructions and directives; an attribute whose value holds a
// reference, or whose name is not plain ASCII with at most one colon inside
// it, each side of it a name of its own.
var (
	// inTag is the start of a tag, up to a place outside its quoted values.
	inTag = `<(?:[^<>"'&]|"[^"&]*"|'[^'&]*')*`
	// inName is a byte or character of an attribute's name.
	inName = `[^\s<>"'&=]`

	notReadForms = regexp.MustCompile(`<[!?]|` +
		inTag + `(?:"[^"&]*&|'[^'&]*&)|` +
		inTag + `[\s"'](?:` +
		inName + `*[^\x00-\x7F]` + inName + `*|:` + inName + `*|` + inName + `*:(?:[-.0-9]` + inName + `*)?)\s*=`)
)

func notRead(rest []byte) bool { return notReadForms.Match(rest) }
