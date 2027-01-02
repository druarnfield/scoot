package xmla_test

// What the binary rowset reader refuses, and in what words: a reply the
// decoder refuses, one that ends too soon, one that holds no rowset, and a
// value no row can hand on (the SSAS reader spec #581, sections 5 and 10).
// A server's own errors are read as they are in text.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// binaryOf is a text reply as the fake writes it in binary XML.
func binaryOf(t *testing.T, document string) []byte {
	t.Helper()
	b, err := xmlatest.Binary(document, xmlatest.BinaryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// units are a text's UTF-16 code units as binary XML stores them.
func units(text string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(text)) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

// readBinary reads a statement answered with the given bytes as binary XML.
func readBinary(t *testing.T, reply []byte) readOf {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.ReplyInBinary("EVALUATE t", "", reply)
	return readAs(t, srv, xmla.Binary)
}

// wantResponse fails unless err is a Response error that holds the words.
func wantResponse(t *testing.T, err error, words string) *xmla.Error {
	t.Helper()
	var e *xmla.Error
	if !errors.As(err, &e) || e.Kind != xmla.Response {
		t.Fatalf("the read ended with %v, want a Response error", err)
	}
	if !strings.Contains(e.Error(), words) {
		t.Fatalf("the error is %q, want it to hold %q", e.Error(), words)
	}
	return e
}

// A refusal of the decoder's inside a cell names the row and the column
// with the decoder's own words, which name the byte: a string with a
// surrogate that has no pair is the one such refusal a cube's data can
// cause. It never holds the cell's value.
func TestARefusalOfTheDecoderInsideACellNamesTheCell(t *testing.T) {
	reply := binaryOf(t, smallRowset)
	where := bytes.Index(reply, units("trois"))
	if where < 0 {
		t.Fatal("the reply does not hold the string")
	}
	copy(reply[where:], []byte{0x00, 0xD8}) // a high surrogate, and then 'r'
	got := readBinary(t, reply)
	e := wantResponse(t, got.err, `row 3, column "t[s]": binary XML, byte `)
	if !strings.Contains(e.Error(), "not well-formed UTF-16: a surrogate without its pair") {
		t.Errorf("the refusal is %q", e.Error())
	}
	if e.Column != "t[s]" || e.Row != 3 || len(got.rows) != 2 {
		t.Errorf("the refusal is of column %q, row %d, after %d rows", e.Column, e.Row, len(got.rows))
	}
	if strings.Contains(e.Error(), "rois") {
		t.Errorf("the refusal holds the cell's value: %q", e.Error())
	}
}

// A byte outside the grammar among the rows is refused with the decoder's
// words, as a Response error and not as a lost connection.
func TestABinaryReplyTheDecoderRefusesIsAResponseError(t *testing.T) {
	reply := binaryOf(t, smallRowset)
	reply[len(reply)-3] = 0xFF // one of the ends that close the document
	got := readBinary(t, reply)
	_ = wantResponse(t, got.err, "xmla: the server's binary XML is not read: binary XML, byte ")
	wantRows(t, got.rows, smallRowsetRead)
}

// A reply that holds no rowset is refused as it is in text: one with no
// element at all, which the decoder reads as an empty document, and one
// that is only its header.
func TestABinaryReplyWithNoRowsetIsRefused(t *testing.T) {
	whole := binaryOf(t, smallRowset)
	header := []byte{0xDF, 0xFF, 0x01, 0xB0, 0x04}
	for what, reply := range map[string][]byte{
		"only the header":                    header,
		"the header and the XML declaration": whole[:bytes.IndexByte(whole, 0xF0)],
	} {
		t.Run(what, func(t *testing.T) {
			got := readBinary(t, reply)
			if e := wantResponse(t, got.err, "the server's reply holds no rowset"); got.columns != nil {
				t.Errorf("columns were handed on before %v", e)
			}
		})
	}
}

// A reply that ends inside its document, with its message ended and the
// socket open, is a Response error in the text reader's words, wherever it
// is cut: in the head, in the schema block, in a row, in a value, before
// the ends that close it. It is never a shorter result.
func TestABinaryReplyThatEndsTooSoonIsNeverAShorterResult(t *testing.T) {
	whole := binaryOf(t, smallRowset)
	for cut := 6; cut < len(whole); cut++ {
		got := readBinary(t, whole[:cut])
		var e *xmla.Error
		if !errors.As(got.err, &e) || e.Kind != xmla.Response {
			t.Fatalf("cut at byte %d of %d: the read ended with %v after %d rows", cut, len(whole), got.err, len(got.rows))
		}
		if !strings.Contains(e.Error(), "the reply ends before its document is closed") && !strings.Contains(e.Error(), "holds no rowset") {
			t.Fatalf("cut at byte %d: %v", cut, e)
		}
	}
}

// A cell holds one value or none. Two values side by side are no value a
// row can hand on.
func TestACellOfTwoValuesIsRefused(t *testing.T) {
	reply := binaryOf(t, oneCellOf("xsd:long", "7"))
	value := append([]byte{0x08}, 7, 0, 0, 0, 0, 0, 0, 0) // SQL-BIGINT 7
	where := bytes.Index(reply, value)
	if where < 0 {
		t.Fatal("the reply does not hold the value")
	}
	twice := append(append(append([]byte{}, reply[:where]...), value...), reply[where:]...)
	got := readBinary(t, twice)
	e := wantResponse(t, got.err, `row 1, column "t[c]": the cell holds two values, where one is read`)
	if e.Column != "t[c]" || e.Row != 1 {
		t.Errorf("the refusal is of column %q, row %d", e.Column, e.Row)
	}
}

// An SQL-DATETIME whose ticks are a whole day is the next day's midnight,
// as 23:59:59.999 rounds to in the server, and a date past the year 9999 is
// refused by name: no text reply prints one.
func TestTheLastTickOfADayIsTheNextDaysMidnight(t *testing.T) {
	const wholeDay = 24 * 60 * 60 * 300
	reply := binaryOf(t, oneCellOf("xsd:dateTime", "2024-01-01T00:00:00"))
	value := append([]byte{0x12}, binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 45290), 0)...)
	where := bytes.Index(reply, value)
	if where < 0 {
		t.Fatal("the reply does not hold the date")
	}
	binary.LittleEndian.PutUint32(reply[where+5:], wholeDay)
	wantRows(t, readBinary(t, reply).rows, [][]xmla.Value{{at(2024, 1, 2, 0, 0, 0, 0)}})

	binary.LittleEndian.PutUint32(reply[where+1:], 2958463) // 9999-12-31
	got := readBinary(t, reply)
	_ = wantResponse(t, got.err, `row 1, column "t[c]": the date is outside the years 1 to 9999`)
}

// A server's error reads the same from binary XML as from text: a fault in
// place of the rowset, an error after rows have begun, and an error in a
// cell, each with the text reply's kind, code and words, and with the
// connection usable or broken as it is in text.
func TestAServersErrorReadsTheSameFromBinaryXML(t *testing.T) {
	for _, name := range []string{
		"tabular-dax-bad-syntax.xml", "md-dax-bad-syntax.xml",
		"tabular-dax-late-error.xml", "md-dax-late-error.xml",
		"tabular-mdx-cell-error.xml", "md-mdx-cell-error.xml",
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Reply("EVALUATE t", fixture(t, name))
			srv.Reply("EVALUATE u", smallRowset)
			var reads [2]readOf
			var after [2]error
			for i, as := range []xmla.Encoding{xmla.Text, xmla.Binary} {
				conn := open(t, srv)
				rows, err := conn.QueryAs(context.Background(), "EVALUATE t", as)
				reads[i].err = err
				if err == nil {
					reads[i].columns = rows.Columns()
					for rows.Next() {
						reads[i].rows = append(reads[i].rows, append([]xmla.Value(nil), rows.Row()...))
					}
					reads[i].err = rows.Err()
				}
				_, after[i] = conn.QueryAs(context.Background(), "EVALUATE u", as)
			}
			sameRead(t, reads[0], reads[1])
			var te, be *xmla.Error
			if errors.As(reads[0].err, &te) != errors.As(reads[1].err, &be) {
				t.Fatalf("the text read ended with %v, and the binary read with %v", reads[0].err, reads[1].err)
			}
			if te != nil && (be.Kind != te.Kind || be.Code != te.Code || be.Message != te.Message || be.Column != te.Column || be.Row != te.Row) {
				t.Errorf("the binary read failed as %+v, and the text read as %+v", be, te)
			}
			if (after[0] == nil) != (after[1] == nil) {
				t.Errorf("after the text read the next statement gave %v, and after the binary read %v", after[0], after[1])
			}
		})
	}
}

// An extension token among the rows is refused by name (the owner's ruling
// of 2 January 2027). [MS-BINXML] 2.1.10 has a parser read past one, and
// what is inside its length is then not read: here a whole row, which would
// be a shorter result with no error. It is a Response error that names the
// token and its byte, and it is not retried.
func TestAnExtensionTokenAmongTheRowsIsRefusedByName(t *testing.T) {
	whole := binaryOf(t, smallRowset)
	// The third row's bytes: what the writer adds for its text.
	from := len(binaryOf(t, smallRowset[:strings.LastIndex(smallRowset, "<row>")]))
	to := len(binaryOf(t, smallRowset[:strings.LastIndex(smallRowset, "</row>")+len("</row>")]))
	row := whole[from:to]
	if len(row) < 10 || len(row) > 127 || row[0] != 0xF8 {
		t.Fatalf("the third row is not where this test finds it: % X", row)
	}
	for what, hidden := range map[string][]byte{
		"an extension that holds a row":   append(append(append(append([]byte{}, whole[:from]...), 0xEA, byte(len(row))), row...), whole[to:]...),
		"an extension that holds nothing": append(append(append([]byte{}, whole[:from]...), 0xEA, 0x00), whole[from:]...),
	} {
		t.Run(what, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.ReplyInBinary("EVALUATE t", "", hidden)
			conn := open(t, srv)
			rows, err := conn.QueryAs(context.Background(), "EVALUATE t", xmla.Binary)
			if err != nil {
				t.Fatal(err)
			}
			read := 0
			for rows.Next() {
				read++
			}
			e := wantResponse(t, rows.Err(), "xmla: the server's binary XML is not read: binary XML, byte "+strconv.Itoa(from)+": EXTN-TOKEN: an extension is not read")
			if read != 2 || e.Transient {
				t.Errorf("%d rows were read before %+v", read, e)
			}
			if _, err := conn.Query(context.Background(), "EVALUATE t"); !errors.Is(err, xmla.ErrBroken) {
				t.Errorf("the next statement on the connection gave %v, want ErrBroken", err)
			}
			if got := srv.Stats().Statements; got != 1 {
				t.Errorf("the server was sent %d statements, want 1", got)
			}
		})
	}
}
