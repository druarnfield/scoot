package xmla_test

// The rows of a reply that came as binary XML (the SSAS reader spec #581,
// sections 5, 6 and 10): the columns and the values a caller is handed are
// the text reply's, a type pair with no entry fails the read by name, and a
// caller cannot tell which reader it has.

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// inBoth reads one statement's reply as text and as binary XML, from a fake
// that answers with the document, written again as binary XML as o says,
// and returns what each read gave: the columns, the rows, and the error that
// ended the read.
type readOf struct {
	columns []xmla.Column
	rows    [][]xmla.Value
	err     error
}

func readAs(t *testing.T, srv *xmlatest.Server, as xmla.Encoding) readOf {
	t.Helper()
	rows, err := open(t, srv).QueryAs(context.Background(), "EVALUATE t", as)
	if err != nil {
		return readOf{err: err}
	}
	got := readOf{columns: rows.Columns()}
	for rows.Next() {
		got.rows = append(got.rows, append([]xmla.Value(nil), rows.Row()...))
	}
	got.err = rows.Err()
	return got
}

func inBoth(t *testing.T, document string, o xmlatest.BinaryOptions) (text, binary readOf) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{BinaryReplies: o})
	srv.Reply("EVALUATE t", document)
	return readAs(t, srv, xmla.Text), readAs(t, srv, xmla.Binary)
}

// unprinted is a row as the binary reader hands it on where the text reader
// handed on the given one: the same, but for the printed text of a cell of
// an undeclared column, which binary XML does not carry.
func unprinted(rows [][]xmla.Value) [][]xmla.Value {
	out := make([][]xmla.Value, len(rows))
	for i, row := range rows {
		out[i] = append([]xmla.Value(nil), row...)
		for j := range out[i] {
			out[i][j].Text = ""
		}
	}
	return out
}

// sameRead fails unless the binary read gave what the text read gave: the
// columns, every value by kind and value, and the same failure or none.
func sameRead(t *testing.T, text, binary readOf) {
	t.Helper()
	if !reflect.DeepEqual(binary.columns, text.columns) {
		t.Errorf("the columns read from binary XML are\n%+v\nand from text\n%+v", binary.columns, text.columns)
	}
	if (text.err == nil) != (binary.err == nil) || text.err != nil && text.err.Error() != binary.err.Error() {
		t.Fatalf("the text read ended with %v, and the binary read with %v", text.err, binary.err)
	}
	wantRows(t, binary.rows, unprinted(text.rows))
}

// realBinaryReplies are the replies SSAS 2022 sent for one statement as
// binary XML and as text, by name: testdata/binary.
func realBinaryReplies(t *testing.T) map[string][2][]byte {
	t.Helper()
	files, err := filepath.Glob("testdata/binary/*.binxml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no real binary reply in testdata/binary: %v", err)
	}
	replies := map[string][2][]byte{}
	for _, file := range files {
		binary, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text, err := os.ReadFile(strings.TrimSuffix(file, ".binxml") + ".xml")
		if err != nil {
			t.Fatal(err)
		}
		replies[strings.TrimSuffix(filepath.Base(file), ".binxml")] = [2][]byte{text, binary}
	}
	return replies
}

// Every reply real SSAS 2022 sent in both response encodings reads the same
// from both: the columns by their real names and declared types, each value,
// and a fault by its kind, code and words.
func TestARealReplyReadsTheSameFromBinaryXMLAsFromText(t *testing.T) {
	for name, reply := range realBinaryReplies(t) {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.ReplyInBinary("EVALUATE t", string(reply[0]), reply[1])
			text, binary := readAs(t, srv, xmla.Text), readAs(t, srv, xmla.Binary)
			sameRead(t, text, binary)
			if got := srv.Stats().BinaryReplies; got != 1 {
				t.Fatalf("%d replies went out as binary XML, want 1", got)
			}
			var te, be *xmla.Error
			if errors.As(text.err, &te) {
				if !errors.As(binary.err, &be) || be.Kind != te.Kind || be.Code != te.Code || be.Message != te.Message || be.Transient != te.Transient {
					t.Errorf("the binary read failed as %+v, and the text read as %+v", be, te)
				}
			}
		})
	}
}

// What the real replies hold, so that the test above cannot pass on
// nothing: twelve columns under their real names, carried by C00 to C11;
// a negative zero, which is 0; a NaN; a 4-byte real, widened.
func TestTheRealRepliesHoldWhatTheyAreKeptFor(t *testing.T) {
	read := func(name string) readOf {
		reply := realBinaryReplies(t)[name]
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.ReplyInBinary("EVALUATE t", string(reply[0]), reply[1])
		return readAs(t, srv, xmla.Binary)
	}
	types := read("md-mdx-types")
	if len(types.columns) != 12 || types.columns[0] != (xmla.Column{Name: "[Measures].[p_int]", Type: xmla.None}) {
		t.Errorf("md-mdx-types: the columns are %+v", types.columns)
	}
	wantRows(t, types.rows, [][]xmla.Value{{
		integer(42), integer(9007199254740993), double(0.1), double(1.0 / 3), double(1.5e300), double(16777217.5),
		text("héllo <&> 日本 😀"), text(""), leapDay, boolean(true), boolean(false), null,
	}})
	zero := read("md-dax-negative-zero")
	if len(zero.rows) != 1 || zero.rows[0][0].Kind != xmla.Float || zero.rows[0][0].Float != 0 || math.Signbit(zero.rows[0][0].Float) {
		t.Errorf("a negative zero was read as %+v", zero.rows)
	}
	// The server's NaN has bits of its own, FFF8000000000000: they are not
	// kept.
	nan := read("tabular-dax-nan")
	wantRows(t, nan.rows, [][]xmla.Value{{double(math.NaN())}})
	if got, plain := math.Float64bits(nan.rows[0][0].Float), math.Float64bits(math.NaN()); got != plain {
		t.Errorf("the NaN was handed on with the bits %016X, want Go's plain %016X", got, plain)
	}
	wantRows(t, read("md-mdx-real").rows, [][]xmla.Value{{double(float64(float32(0.1)))}})
	wantRows(t, read("md-mdx-byte").rows, [][]xmla.Value{{integer(200)}})
	if fault := read("md-dax-fault"); fault.err == nil || !strings.Contains(fault.err.Error(), "0xC10E0002") {
		t.Errorf("the fault was read as %v", fault.err)
	}
}

// pairCase is one pair of the table of the spec's section 5: a declared
// type, the printed text of a value of it, and the value both readers hand
// on.
type pairCase struct {
	declared string
	sentAs   xmlatest.BinaryType
	printed  string
	want     xmla.Value
}

var pairCases = []pairCase{
	{"xsd:long", xmlatest.SQLBigInt, "-9223372036854775808", integer(math.MinInt64)},
	{"xsd:int", xmlatest.SQLInt, "-2147483648", integer(math.MinInt32)},
	{"xsd:short", xmlatest.SQLSmallInt, "-32768", integer(math.MinInt16)},
	{"xsd:unsignedByte", xmlatest.XSDByte, "255", integer(255)},
	{"xsd:unsignedShort", xmlatest.XSDUnsignedShort, "65535", integer(65535)},
	{"xsd:unsignedInt", xmlatest.XSDUnsignedInt, "4294967295", integer(4294967295)},
	{"xsd:double", xmlatest.SQLFloat, "1.7976931348623157E308", double(math.MaxFloat64)},
	{"xsd:float", xmlatest.SQLReal, "1.00000001E-1", double(float64(float32(0.1)))},
	{"xsd:decimal", xmlatest.SQLMoney, "-922337203685477.5808", decimal("-922337203685477.5808")},
	{"xsd:dateTime", xmlatest.SQLDateTime, "2024-01-01T00:00:00.003333", at(2024, 1, 1, 0, 0, 0, 3333000)},
	{"xsd:boolean", xmlatest.XSDBoolean, "true", boolean(true)},
	{"xsd:string", xmlatest.SQLNVarChar, "héllo 😀", text("héllo 😀")},
}

// oneCellOf is a rowset of one column and one row.
func oneCellOf(declared, printed string) string {
	fields := []xmlatest.Field{{Name: "t[c]", Type: declared}}
	return xmlatest.Rowset(fields, cells(fields, printed))
}

// Each pair of the table has an entry, and reads to the value the text
// reader hands on.
func TestEachTypePairOfTheTableIsRead(t *testing.T) {
	for _, c := range pairCases {
		t.Run(c.declared, func(t *testing.T) {
			text, binary := inBoth(t, oneCellOf(c.declared, c.printed), xmlatest.BinaryOptions{
				// The type is named, so that the case says what was sent.
				SendAs: func(string, int) xmlatest.BinaryType { return c.sentAs },
			})
			sameRead(t, text, binary)
			wantRows(t, binary.rows, [][]xmla.Value{{c.want}})
		})
	}
}

// refusalOf is the fixed words of the refusal of a type pair (section 10).
func refusalOf(column, declares string, sent xmlatest.BinaryType) string {
	return "xmla: column " + column + " " + declares + " and a cell of it was sent as `" + sent.String() +
		"`, which scoot does not read from binary XML: set `response_encoding: text` on the source to read it as text"
}

// wantRefusedPair fails unless a read failed as the refusal of a type pair:
// a Response error that names the column and the row, in the fixed words,
// with the connection broken and nothing of the cell's value in it.
func wantRefusedPair(t *testing.T, got readOf, words string) {
	t.Helper()
	var e *xmla.Error
	if !errors.As(got.err, &e) {
		t.Fatalf("the read ended with %v, want the refusal of a type pair", got.err)
	}
	if e.Kind != xmla.Response || e.Transient || e.Column != "t[c]" || e.Row != 1 {
		t.Errorf("the refusal is %+v, want a Response error of column t[c], row 1, that is not transient", e)
	}
	if e.Error() != words {
		t.Errorf("the refusal's words are\n%s\nwant\n%s", e.Error(), words)
	}
	if len(got.rows) != 0 {
		t.Errorf("%d rows were handed on before the refusal", len(got.rows))
	}
}

// The words of the refusal, pinned: what an operator reads, and what the
// operating page of an SSAS source quotes. They are the spec's sentence
// exactly (section 10): the column's name as it is, with no quotes, and no
// row in front. The row is in the error's field.
func TestTheWordsOfTheRefusalOfATypePair(t *testing.T) {
	_, binary := inBoth(t, oneCellOf("xsd:long", "7"), xmlatest.BinaryOptions{
		SendAs: func(string, int) xmlatest.BinaryType { return xmlatest.SQLInt },
	})
	wantRefusedPair(t, binary, "xmla: column t[c] is declared `xsd:long` and a cell of it was sent as `SQL-INT`, "+
		"which scoot does not read from binary XML: set `response_encoding: text` on the source to read it as text")

	_, binary = inBoth(t, oneCellOf("", "7"), xmlatest.BinaryOptions{
		SendAs: func(string, int) xmlatest.BinaryType { return xmlatest.SQLTinyInt },
	})
	wantRefusedPair(t, binary, "xmla: column t[c] declares no type and a cell of it was sent as `SQL-TINYINT`, "+
		"which scoot does not read from binary XML: set `response_encoding: text` on the source to read it as text")
}

// A pair is exact: a cell of a declared type that is sent as the type of
// another row of the table has no entry, and fails the read by name. A typed
// value in a column declared a string is such a pair until #598. The text
// read of the same reply is what it always was.
func TestAPairIsExact(t *testing.T) {
	for _, declared := range pairCases {
		for _, sent := range pairCases {
			if declared.sentAs == sent.sentAs {
				continue
			}
			t.Run(declared.declared+" sent as "+sent.sentAs.String(), func(t *testing.T) {
				// The cell's text is one the sent type can hold.
				srv := xmlatest.Start(t, xmlatest.Options{BinaryReplies: xmlatest.BinaryOptions{
					SendAs: func(string, int) xmlatest.BinaryType { return sent.sentAs },
				}})
				srv.Reply("EVALUATE t", oneCellOf(declared.declared, sent.printed))
				binary := readAs(t, srv, xmla.Binary)
				wantRefusedPair(t, binary, refusalOf("t[c]", "is declared `"+declared.declared+"`", sent.sentAs))
				if strings.Contains(binary.err.Error(), sent.printed) {
					t.Errorf("the refusal holds the cell's value: %v", binary.err)
				}
			})
		}
	}
}

// A declared type that is not of the table has no entry whatever its cell
// is sent as: xsd:unsignedLong sent as SQL-BIGINT, which one of the
// server's own rowsets held, and as XSD-UNSIGNEDLONG.
func TestADeclaredTypeOutsideTheTableHasNoEntry(t *testing.T) {
	for _, sent := range []xmlatest.BinaryType{xmlatest.SQLBigInt, xmlatest.XSDUnsignedLong, xmlatest.SQLNVarChar} {
		_, binary := inBoth(t, oneCellOf("xsd:unsignedLong", "7"), xmlatest.BinaryOptions{
			SendAs: func(string, int) xmlatest.BinaryType { return sent },
		})
		wantRefusedPair(t, binary, refusalOf("t[c]", "is declared `xsd:unsignedLong`", sent))
	}
}

// The refusal is the statement's end and not a lost connection: it is said
// once, the rows stay failed, and the connection is broken as it is after
// any cell that does not fit, so nothing reads the statement again as text
// by itself.
func TestARefusedPairIsNotReadAgain(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{BinaryReplies: xmlatest.BinaryOptions{
		SendAs: func(string, int) xmlatest.BinaryType { return xmlatest.SQLInt },
	}})
	srv.Reply("EVALUATE t", oneCellOf("xsd:long", "7"))
	conn := open(t, srv)
	rows, err := conn.QueryAs(context.Background(), "EVALUATE t", xmla.Binary)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Fatal("a row was handed on")
	}
	first := rows.Err()
	wantKind(t, first, xmla.Response)
	if rows.Next() || rows.Err() != first {
		t.Errorf("a second Next gave %v", rows.Err())
	}
	if _, err := conn.Query(context.Background(), "EVALUATE t"); !errors.Is(err, xmla.ErrBroken) {
		t.Errorf("the next statement on the connection gave %v, want ErrBroken", err)
	}
	if got := srv.Stats().Statements; got != 1 {
		t.Errorf("the server was sent %d statements, want 1", got)
	}
}

// An undeclared MDX cell has its own type and value: each type of the table
// reads to the kind and the value the text reader gives the same cell from
// its xsi:type, and a column can change type down its rows.
func TestAnUndeclaredCellIsReadFromBinaryXMLByItsOwnType(t *testing.T) {
	fields := []xmlatest.Field{{Name: "[Measures].[m]"}}
	name := xmlatest.ElementName(fields[0].Name)
	var rows []string
	var want [][]xmla.Value
	for _, c := range pairCases {
		cell := "<" + name + ` xsi:type="` + c.declared + `">` + c.printed + "</" + name + ">"
		if c.declared == "xsd:string" {
			// A string carries no xsi:type.
			cell = "<" + name + ">" + c.printed + "</" + name + ">"
		}
		rows = append(rows, cell)
		want = append(want, []xmla.Value{c.want})
	}
	rows = append(rows, "<"+name+"/>", "")
	want = append(want, []xmla.Value{text("")}, []xmla.Value{null})

	text, binary := inBoth(t, xmlatest.Rowset(fields, rows...), xmlatest.BinaryOptions{})
	sameRead(t, text, binary)
	wantRows(t, binary.rows, want)
	if binary.columns[0].Type != xmla.None || binary.columns[0].XSDType != "" {
		t.Errorf("the column is %+v", binary.columns[0])
	}
}

// The values handed on are those after the rulings of section 6, from both
// readers alike: a date is the server's tick rounded to the microsecond, a
// currency prints with no trailing zeros, a 4-byte real is widened.
func TestTheValuesOfABinaryReplyAreThoseAfterTheRulings(t *testing.T) {
	fields := []xmlatest.Field{
		{Name: "t[d]", Type: "xsd:dateTime"}, {Name: "t[c]", Type: "xsd:decimal"},
		{Name: "t[r]", Type: "xsd:float"}, {Name: "t[f]", Type: "xsd:double"},
	}
	text, binary := inBoth(t, xmlatest.Rowset(fields,
		cells(fields, "2024-01-01T00:00:00.003333", "2", "3.40282347E38", "INF"),
		cells(fields, "2024-01-01T00:00:00.006667", "1.5", "-3.40282347E38", "-INF"),
		cells(fields, "2024-01-01T12:34:56.79", "1234.5", "1.40129846E-45", "NaN"),
		cells(fields, "2024-01-01T23:59:59.996667", "0.0001", "0", "4.9406564584124654E-324"),
		cells(fields, "1899-12-31T00:00:00", "-0.5", "1.6777216E7", "1.E-1"),
		cells(fields, "9999-12-31T23:59:59", "922337203685477.5807", "-", "-"),
		cells(fields, "0001-01-01T00:00:00", "0", "-", "-"),
	), xmlatest.BinaryOptions{})
	sameRead(t, text, binary)
	wantRows(t, binary.rows, [][]xmla.Value{
		{at(2024, 1, 1, 0, 0, 0, 3333000), decimal("2"), double(math.MaxFloat32), double(math.Inf(1))},
		{at(2024, 1, 1, 0, 0, 0, 6667000), decimal("1.5"), double(-math.MaxFloat32), double(math.Inf(-1))},
		{at(2024, 1, 1, 12, 34, 56, 790000000), decimal("1234.5"), double(math.SmallestNonzeroFloat32), double(math.NaN())},
		{at(2024, 1, 1, 23, 59, 59, 996667000), decimal("0.0001"), double(0), double(math.SmallestNonzeroFloat64)},
		{at(1899, 12, 31, 0, 0, 0, 0), decimal("-0.5"), double(16777216), double(0.1)},
		{at(9999, 12, 31, 23, 59, 59, 0), decimal("922337203685477.5807"), null, null},
		{at(1, 1, 1, 0, 0, 0, 0), decimal("0"), null, null},
	})
}

// An empty result is the schema block with no rows, in binary XML as in
// text, and leaves the connection usable.
func TestAnEmptyResultIsReadFromBinaryXML(t *testing.T) {
	fields := []xmlatest.Field{{Name: "t[n]", Type: "xsd:long"}, {Name: "t[s]", Type: "xsd:string"}}
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("EVALUATE t", xmlatest.Rowset(fields))
	conn := open(t, srv)
	for range 2 {
		rows, err := conn.QueryAs(context.Background(), "EVALUATE t", xmla.Binary)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := rows.Columns(), []xmla.Column{
			{Name: "t[n]", Type: xmla.Int, XSDType: "xsd:long"}, {Name: "t[s]", Type: xmla.String, XSDType: "xsd:string"},
		}; !reflect.DeepEqual(got, want) {
			t.Errorf("the columns are %+v", got)
		}
		if rows.More() {
			t.Error("More says a row follows")
		}
		wantRows(t, readAll(t, rows), nil)
	}
}

// A name may be declared anywhere in a reply: the columns' names after the
// schema block, inside a row, or each right before its first use.
func TestAColumnsNameDeclaredLateIsRead(t *testing.T) {
	for _, after := range []int{1, 2, 3, 1 << 30} {
		text, binary := inBoth(t, smallRowset, xmlatest.BinaryOptions{DeclareAfter: after})
		sameRead(t, text, binary)
		wantRows(t, binary.rows, smallRowsetRead)
	}
}

// More says whether a row follows and reads none of it, in binary XML as in
// text.
func TestMoreReadsNoRowOfABinaryReply(t *testing.T) {
	_, rows := queryAs(t, xmlatest.Options{}, smallRowset, xmla.Binary)
	var got [][]xmla.Value
	for rows.More() {
		if !rows.More() || !rows.Next() {
			t.Fatalf("More said a row follows, and Next gave none: %v", rows.Err())
		}
		got = append(got, append([]xmla.Value(nil), rows.Row()...))
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("after More said no row follows, Next gave one, or failed: %v", rows.Err())
	}
	wantRows(t, got, smallRowsetRead)
}
