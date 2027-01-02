package xmlatest_test

// The fake's binary XML writer, held to Microsoft's documents and to what
// real SSAS sent. What it writes is read back by the decoder in
// ../binxml/fake_test.go.

import (
	"bytes"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// fixture is a recorded text reply.
func fixture(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// binary is a text reply as the fake writes it in binary XML.
func binary(t *testing.T, document string, o xmlatest.BinaryOptions) []byte {
	t.Helper()
	out, err := xmlatest.Binary(document, o)
	if err != nil {
		t.Fatalf("Binary: %v", err)
	}
	return out
}

// SSAS 2022 answered each of these statements once as text and once as
// binary XML, and the run's report holds both lengths (#572, the branch
// research/ssas-binxml). A writer that left out a declaration, sent a value
// as another type or named a column otherwise gives another length.
func TestABinaryReplyHasTheLengthTheServerSent(t *testing.T) {
	for _, c := range []struct {
		name, document string
		text, binary   int
	}{
		{"no rows, DAX", fixture(t, "tabular-dax-empty.xml"), 1404, 2314},
		{"no rows, MDX", fixture(t, "md-mdx-empty.xml"), 1255, 2194},
		{"a fault, Tabular", fixture(t, "tabular-dax-bad-syntax.xml"), 3021, 6016},
		{"a fault, Multidimensional", fixture(t, "md-dax-bad-syntax.xml"), 3037, 6048},
		{"nulls", nullsReply, 2040, 2623},
		{"column names", namesReply, 1865, 2519},
		// The server's text is 18 bytes longer: how it escapes white space and
		// quotes is not in the report, and binary XML escapes nothing.
		{"every DAX type, 44 columns", typesReply, 8035 - 18, 6513},
		{"every MDX type, undeclared", mdxTypesReply, 3761, 3155},
		{"a 4-byte real", mdxAlone("p_csng", "xsd:float", "1.00000001E-1"), 1397, 2223},
		{"an unsigned byte", mdxAlone("p_cbyte", "xsd:unsignedByte", "200"), 1398, 2222},
		{"a fault with no Location", xmlatest.Fault(xmlatest.Error{Code: 0xC10E0001, Description: "The end of the input was reached."}), 439, 866},
		{"a fault after 299,998 rows", lateFaultReply(t), 15492779, 4507750},
	} {
		t.Run(c.name, func(t *testing.T) {
			if len(c.document) != c.text {
				t.Fatalf("the text reply is %d bytes and the server's was %d: this is not its reply", len(c.document), c.text)
			}
			if got := binary(t, c.document, xmlatest.BinaryOptions{}); len(got) != c.binary {
				t.Errorf("the binary reply is %d bytes, and the server's was %d", len(got), c.binary)
			}
		})
	}
}

// The replies below are the reports' statements answered, rebuilt cell for
// cell from the tables of cells there.

// cellOf is a cell of a declared column.
func cellOf(column, text string) string {
	name := xmlatest.ElementName("[" + column + "]")
	if text == "" {
		return "<" + name + "/>"
	}
	return "<" + name + ">" + text + "</" + name + ">"
}

var nullsReply = strings.Replace(xmlatest.Rowset([]xmlatest.Field{
	{Name: "[i]", Type: "xsd:long"}, {Name: "[d]", Type: "xsd:double"}, {Name: "[c]", Type: "xsd:decimal"},
	{Name: "[s]", Type: "xsd:string"}, {Name: "[t]", Type: "xsd:double"}, {Name: "[b]", Type: "xsd:long"},
},
	cellOf("i", "1")+cellOf("d", "5.E-1")+cellOf("c", "1.5")+cellOf("s", "a")+cellOf("t", "4.3832E4")+cellOf("b", "1"),
	"",
	cellOf("i", "2")+cellOf("c", "2")+cellOf("s", "")+cellOf("b", "0"),
), "<row></row>", "<row/>", 1)

var namesReply = xmlatest.Rowset([]xmlatest.Field{
	{Name: "[a b]", Type: "xsd:long"}, {Name: "[é col]", Type: "xsd:long"}, {Name: "[x.y]", Type: "xsd:long"},
	{Name: "[1st]", Type: "xsd:long"}, {Name: "[a<b]", Type: "xsd:long"},
}, cellOf("a b", "1")+cellOf("é col", "2")+cellOf("x.y", "3")+cellOf("1st", "4")+cellOf("a<b", "5"))

// mdxCell is a cell of an undeclared column, and mdxField its column.
func mdxCell(member, xsiType, text string) string {
	name := xmlatest.ElementName("[Measures].[" + member + "]")
	if xsiType != "" {
		xsiType = ` xsi:type="` + xsiType + `"`
	}
	if text == "" {
		return "<" + name + xsiType + "/>"
	}
	return "<" + name + xsiType + ">" + text + "</" + name + ">"
}

func mdxField(member string) xmlatest.Field {
	return xmlatest.Field{Name: "[Measures].[" + member + "]"}
}

func mdxAlone(member, xsiType, text string) string {
	return xmlatest.Rowset([]xmlatest.Field{mdxField(member)}, mdxCell(member, xsiType, text))
}

var mdxTypesReply = func() string {
	var fields []xmlatest.Field
	row := ""
	for _, c := range [][3]string{
		{"p_int", "xsd:short", "42"}, {"p_big", "xsd:long", "9007199254740993"}, {"p_dbl", "xsd:double", "1.E-1"},
		{"p_third", "xsd:double", "3.333333333333333E-1"}, {"p_huge", "xsd:double", "1.5E300"}, {"p_16m", "xsd:double", "1.67772175E7"},
		{"p_str", "", "héllo &lt;&amp;&gt; 日本 😀"}, {"p_empty", "", ""}, {"p_date", "xsd:dateTime", "2024-02-29T13:14:15"},
		{"p_bool", "xsd:boolean", "true"}, {"p_false", "xsd:boolean", "false"},
	} {
		fields = append(fields, mdxField(c[0]))
		row += mdxCell(c[0], c[1], c[2])
	}
	return xmlatest.Rowset(append(fields, mdxField("p_null")), row)
}()

// lateFaultReply is the reply to GENERATESERIES(1, 300000) with an error in
// its row 299,999: the recorded late error's messages, with the statement's
// own text in them.
func lateFaultReply(t *testing.T) string {
	recorded := fixture(t, "tabular-dax-late-error.xml")
	messages := recorded[strings.Index(recorded, "<Exception"):strings.LastIndex(recorded, "</root>")]
	messages = strings.ReplaceAll(messages, "boom at the end", "late")
	messages = strings.Replace(messages, "<TextLength>24<", "<TextLength>13<", 1)
	rows := make([]string, 299998)
	for i := range rows {
		rows[i] = cellOf("v", strconv.Itoa(i+1))
	}
	return xmlatest.AfterRows(xmlatest.Rowset([]xmlatest.Field{{Name: "[v]", Type: "xsd:long"}}, rows...), messages)
}

// typesCells are the cells of the report's statement dax-types, in order.
var typesCells = []struct{ column, xsdType, text string }{
	{"i_zero", "xsd:long", "0"}, {"i_one", "xsd:long", "1"}, {"i_minus", "xsd:long", "-1"},
	{"i_max", "xsd:long", "9223372036854775807"}, {"i_min", "xsd:long", "-9223372036854775808"},
	{"i_2p53", "xsd:long", "9007199254740993"}, {"i_2p31", "xsd:long", "2147483648"},
	{"d_tenth", "xsd:double", "1.E-1"}, {"d_sum", "xsd:double", "3.0000000000000004E-1"},
	{"d_third", "xsd:double", "3.333333333333333E-1"}, {"d_huge", "xsd:double", "1.5E300"},
	{"d_max", "xsd:double", "1.7976931348623157E308"}, {"d_16m", "xsd:double", "1.6777217E7"},
	{"d_eps", "xsd:double", "1.0000000000000002"},
	{"c_four", "xsd:decimal", "1234.5678"}, {"c_small", "xsd:decimal", "0.0001"}, {"c_neg", "xsd:decimal", "-1234.5678"},
	{"c_big", "xsd:decimal", "900000000000000.5807"}, {"c_eight", "xsd:decimal", "1.2346"}, {"c_third", "xsd:decimal", "0.3333"},
	{"t_date", "xsd:dateTime", "2024-02-29T00:00:00"}, {"t_time", "xsd:dateTime", "2024-02-29T13:14:15"},
	{"t_ms1", "xsd:dateTime", "2024-01-01T00:00:00"}, {"t_ms2", "xsd:dateTime", "2024-01-01T00:00:00.003333"},
	{"t_ms5", "xsd:dateTime", "2024-01-01T00:00:00.006667"}, {"t_ms789", "xsd:dateTime", "2024-01-01T12:34:56.79"},
	{"t_ms999", "xsd:dateTime", "2024-01-02T00:00:00"}, {"t_1899", "xsd:dateTime", "1899-12-31T00:00:00"},
	{"t_1900", "xsd:dateTime", "1900-03-01T00:00:00"}, {"t_9999", "xsd:dateTime", "9999-12-31T00:00:00"},
	{"b_true", "xsd:boolean", "true"}, {"b_false", "xsd:boolean", "false"},
	{"s_empty", "xsd:string", ""}, {"s_space", "xsd:string", " "}, {"s_pad", "xsd:string", "  a  "},
	{"s_xml", "xsd:string", `&lt;&amp;&gt;"'`}, {"s_white", "xsd:string", "a\tb\nc&#xD;d"},
	{"s_latin", "xsd:string", "héllo wörld"}, {"s_cjk", "xsd:string", "日本語"}, {"s_astral", "xsd:string", "😀"},
	{"s_comb", "xsd:string", "e\u0301"}, {"s_127", "xsd:string", strings.Repeat("a", 127)}, {"s_128", "xsd:string", strings.Repeat("a", 128)},
}

var typesReply = func() string {
	var fields []xmlatest.Field
	row := ""
	for _, c := range typesCells {
		fields = append(fields, xmlatest.Field{Name: "[" + c.column + "]", Type: c.xsdType})
		row += cellOf(c.column, c.text)
	}
	return xmlatest.Rowset(append(fields, xmlatest.Field{Name: "[blank]", Type: "xsd:long"}), row)
}()

// utf16le is ASCII text as binary XML holds it.
func utf16le(text string) string {
	var b strings.Builder
	for _, c := range []byte(text) {
		b.Write([]byte{c, 0})
	}
	return b.String()
}

// The number of a column has as many digits as the number of columns has. Ten
// columns are C00 to C09: a reply of 150,000 rows of ten columns, whose every
// value its statement gives, was 40 bytes longer than C0 to C9 makes it
// (dax-wide in the report), which is one more letter in each name's
// declaration and in the schema block.
func TestAColumnsNumberIsAsWideAsTheNumberOfColumns(t *testing.T) {
	for columns, want := range map[int][]string{1: {"C0"}, 9: {"C0", "C8"}, 10: {"C00", "C09"}, 11: {"C00", "C10"}} {
		var fields []xmlatest.Field
		for i := range columns {
			fields = append(fields, xmlatest.Field{Name: "[" + string(rune('a'+i)) + "]", Type: "xsd:long"})
		}
		got := string(binary(t, xmlatest.Rowset(fields), xmlatest.BinaryOptions{}))
		for _, name := range want {
			if !strings.Contains(got, "\xF0"+string(rune(len(name)))+utf16le(name)) {
				t.Errorf("%d columns: no column is named %s", columns, name)
			}
		}
	}
}

func hexBytes(t *testing.T, text string) string {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(text, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The header every binary reply was seen to begin with: version 1, UTF-16,
// and the declaration "1.0", "UTF-16", standalone not specified.
const headerBytes = "DFFF 01 B004 FE 03 31002E003000 FD 06 5500540046002D0031003600 00"

// The bytes are written here from the grammar of [MS-BINXML] 2.1 and 2.2, in
// the order its example 3.2 takes.
func TestADocumentIsWrittenInTheGrammarsTokens(t *testing.T) {
	got := binary(t, "<?xml version=\"1.0\"?>\n<p:a xmlns:p=\"ns\" b=\"&lt;\" c=\"\">\n <d>x &amp; y</d><!--z--><?t u?><![CDATA[<]]>\n</p:a>", xmlatest.BinaryOptions{})
	want := hexBytes(t, headerBytes+
		"F0 02 6E007300"+"F0 01 7000"+"F0 01 6100"+"EF 01 02 03"+"F8 01"+ // <p:a
		"F0 07 78006D006C006E0073003A007000"+"EF 00 04 00"+"F6 02"+"0E 02 6E007300"+ // xmlns:p="ns"
		"F0 01 6200"+"EF 00 00 05"+"F6 03"+"0E 01 3C00"+ // b="&lt;"
		"F0 01 6300"+"EF 00 00 06"+ // c, which is empty and left out
		"F5"+
		"F0 01 6400"+"EF 00 00 07"+"F8 05"+"11 05 78002000260020007900"+"F7"+ // <d>
		"F3 01 7A00"+"F0 01 7400"+"F4 08 01 7500"+"F2 01 3C00 F1"+"F7")
	if string(got) != want {
		t.Errorf("got  %X\nwant %X", got, want)
	}
}

// 2.1.3: the name, then the system id, the public id and the subset, each
// when there is one.
func TestADoctypeIsWrittenInTheGrammarsTokens(t *testing.T) {
	for doctype, declaration := range map[string]string{
		`<!DOCTYPE r>`:                    "FC 01 7200",
		`<!DOCTYPE r SYSTEM 's'>`:         "FC 01 7200 FB 01 7300",
		`<!DOCTYPE r PUBLIC "p" "s" [>]>`: "FC 01 7200 FB 01 7300 FA 01 7000 F9 01 3E00",
	} {
		got := binary(t, doctype+"<r/>", xmlatest.BinaryOptions{})
		if want := hexBytes(t, headerBytes+declaration+"F0 01 7200 EF 00 00 01 F8 01 F7"); string(got) != want {
			t.Errorf("%s:\ngot  %X\nwant %X", doctype, got, want)
		}
	}
}

// valueBytes is what a cell's value is written as: what a reply of one cell
// has more than the reply whose cell is empty.
func valueBytes(t *testing.T, xsdType, text string, sendAs xmlatest.BinaryType) string {
	t.Helper()
	reply := func(text string) string {
		return string(binary(t, xmlatest.Rowset([]xmlatest.Field{{Name: "[c]", Type: xsdType}}, cellOf("c", text)),
			xmlatest.BinaryOptions{SendAs: func(string, int) xmlatest.BinaryType { return sendAs }}))
	}
	// The cell, its row and the five elements around the rows end.
	prefix, ends := strings.CutSuffix(reply(""), strings.Repeat("\xF7", 7))
	got, full := reply(text), prefix+strings.Repeat("\xF7", 7)
	if !ends || !strings.HasPrefix(got, prefix) {
		t.Fatalf("the reply with %q is not the empty one with a value in it", text)
	}
	return got[len(prefix) : len(got)-(len(full)-len(prefix))]
}

// The bytes are [MS-BINXML] 2.3's for the value: 103001 is its own example
// of a money, and the day and tick of a date are those the server sent for it
// (the report's table of dax-types).
func TestAValueIsWrittenInItsTypesBytes(t *testing.T) {
	for _, c := range []struct {
		xsdType, text string
		sendAs        xmlatest.BinaryType
		want          string
	}{
		{"xsd:long", "-2", 0, "08 FEFFFFFFFFFFFFFF"},
		{"xsd:int", "1", 0, "02 01000000"},
		{"xsd:short", "-1", 0, "01 FFFF"},
		{"xsd:unsignedByte", "200", 0, "88 C8"},
		{"xsd:unsignedShort", "65535", 0, "89 FFFF"},
		{"xsd:unsignedInt", "4294967295", 0, "8A FFFFFFFF"},
		{"xsd:unsignedLong", "7", 0, "8B 0700000000000000"},
		{"xsd:unsignedLong", "18446744073709551615", 0, "8B FFFFFFFFFFFFFFFF"},
		{"xsd:double", "1.5", 0, "04 000000000000F83F"},
		{"xsd:double", "-0.", 0, "04 0000000000000080"},
		{"xsd:float", "1.5", 0, "03 0000C03F"},
		{"xsd:float", "-INF", 0, "03 000080FF"},
		{"xsd:decimal", "10.3001", 0, "05 5992010000000000"},
		{"xsd:decimal", "-0.0001", 0, "05 FFFFFFFFFFFFFFFF"},
		{"xsd:decimal", "2", 0, "05 204E000000000000"},
		{"xsd:dateTime", "2024-02-29T13:14:15", 0, "12 25B10000 B425DA00"},
		{"xsd:dateTime", "1899-12-31T00:00:00.003333", 0, "12 FFFFFFFF 01000000"},
		{"xsd:dateTime", "9999-12-31T23:59:59.996667", 0, "12 7F242D00 FF818B01"},
		{"xsd:boolean", "true", 0, "86 01"},
		{"xsd:boolean", "false", 0, "86 00"},
		{"xsd:string", "é😀", 0, "11 03 E900 3DD8 00DE"},
		{"xsd:string", "&#x1;", 0, "11 01 0100"},
		{"", "a", 0, "11 01 6100"},

		// The server sent this pair in one column of one of its own rowsets.
		{"xsd:unsignedLong", "7", xmlatest.SQLBigInt, "08 0700000000000000"},

		// Pairs no server was seen to send.
		{"xsd:decimal", "-20.003", xmlatest.SQLDecimal, "0A 07 26 03 00 234E0000"},
		{"xsd:decimal", "4294967296", xmlatest.SQLDecimal, "0A 0B 26 00 01 0000000001000000"},
		{"xsd:long", "-128", xmlatest.SQLTinyInt, "07 80"},
		{"xsd:boolean", "true", xmlatest.SQLBit, "06 01"},
		{"xsd:long", "7", xmlatest.SQLNChar, "0E 01 3700"},
		{"xsd:string", "AAEC", xmlatest.SQLBinary, "0C 03 000102"},

		// Text no server prints for the type: sent as a string.
		{"xsd:long", "x", 0, "11 01 7800"},
		{"xsd:decimal", "0.00001", 0, "11 07 30002E003000300030003000 3100"},
		{"xsd:dateTime", "2024", 0, "11 04 3200300032003400"},
	} {
		if got, want := valueBytes(t, c.xsdType, c.text, c.sendAs), hexBytes(t, c.want); got != want {
			t.Errorf("%s %q as %v: got %X, want %X", c.xsdType, c.text, c.sendAs, got, want)
		}
	}
	// A time between two ticks, and a currency past the type's range.
	for xsdType, text := range map[string]string{"xsd:dateTime": "2024-01-01T00:00:00.001", "xsd:decimal": "922337203685477.5808"} {
		if got := valueBytes(t, xsdType, text, 0); got[0] != byte(xmlatest.SQLNVarChar) {
			t.Errorf("%s %q is sent as %v, which does not hold it", xsdType, text, xmlatest.BinaryType(got[0]))
		}
	}
}

func TestACellIsSentAsTheTypeATestAsksFor(t *testing.T) {
	document := xmlatest.Rowset([]xmlatest.Field{{Name: "[a]", Type: "xsd:long"}, {Name: "[b]", Type: "xsd:long"}},
		cellOf("a", "1")+cellOf("b", "1"), cellOf("a", "1")+cellOf("b", "1"))
	onlyOne := xmlatest.BinaryOptions{SendAs: func(column string, row int) xmlatest.BinaryType {
		if column == "[b]" && row == 2 {
			return xmlatest.SQLInt
		}
		return 0
	}}
	// The other three are of 8 bytes, and the last cell is of 4.
	plain, asked := binary(t, document, xmlatest.BinaryOptions{}), binary(t, document, onlyOne)
	if len(plain)-len(asked) != 4 || !strings.HasSuffix(string(asked), "\x02\x01\x00\x00\x00"+strings.Repeat("\xF7", 7)) {
		t.Errorf("the last cell alone is not an SQL-INT: % X", asked[len(asked)-20:])
	}

	_, err := xmlatest.Binary(xmlatest.Rowset([]xmlatest.Field{{Name: "[a]", Type: "xsd:string"}}, cellOf("a", "x")),
		xmlatest.BinaryOptions{SendAs: func(string, int) xmlatest.BinaryType { return xmlatest.SQLInt }})
	if err == nil || !strings.Contains(err.Error(), "the cell of [a] in row 1 cannot be sent as SQL-INT") {
		t.Errorf("a type the text does not fit: %v", err)
	}
}

// The declaration of a name moves through the reply, and is never after the
// name's first use.
func TestANameIsDeclaredWhereATestAsksForIt(t *testing.T) {
	document := xmlatest.Rowset([]xmlatest.Field{{Name: "[a]", Type: "xsd:long"}, {Name: "[b]", Type: "xsd:long"}},
		cellOf("a", "1"), cellOf("a", "2"), cellOf("b", "3"))
	declaration := "\xF0\x02" + utf16le("C1")
	// Rows one and two are 5 tokens each, and the third begins with one.
	const tokens = 11
	last := 0
	for after := range tokens + 1 {
		got := string(binary(t, document, xmlatest.BinaryOptions{DeclareAfter: after}))
		at := strings.Index(got, declaration)
		if at <= last {
			t.Errorf("after %d tokens the name is declared at byte %d, and after %d at byte %d", after, at, after-1, last)
		}
		last = at
	}
	if got := strings.Index(string(binary(t, document, xmlatest.BinaryOptions{DeclareAfter: 1 << 30})), declaration); got != last {
		t.Errorf("as late as it can be is byte %d, and the name's first use is right after byte %d", got, last)
	}
}

// A reply's first bytes are the same whether the rest comes or not, so a
// test that cuts a text reply has its binary twin.
func TestACutReplyIsWrittenAsFarAsItGoes(t *testing.T) {
	document := xmlatest.Rowset([]xmlatest.Field{{Name: "[a]", Type: "xsd:long"}}, cellOf("a", "1"), cellOf("a", "22"))
	whole := string(binary(t, document, xmlatest.BinaryOptions{}))
	rows := strings.Index(document, "<row>")
	for cut := rows; cut < len(document); cut++ {
		got := string(binary(t, document[:cut], xmlatest.BinaryOptions{}))
		if !strings.HasPrefix(whole, got) {
			t.Fatalf("cut at %d of %d, the reply is not the start of the whole one", cut, len(document))
		}
		if len(got) == len(whole) {
			t.Fatalf("cut at %d of %d, the reply is whole", cut, len(document))
		}
	}
	// Inside the schema block the columns are not yet counted.
	for cut := range rows {
		if got := binary(t, document[:cut], xmlatest.BinaryOptions{}); len(got) >= len(whole) {
			t.Fatalf("cut at %d, before the rows, the reply is %d bytes", cut, len(got))
		}
	}
}

// What a client is sent does not depend on how the text was handed over.
func TestABinaryReplyIsTheSameWrittenInPieces(t *testing.T) {
	document := "\uFEFF" + fixture(t, "md-mdx-typed.xml")
	want := binary(t, document, xmlatest.BinaryOptions{})
	for _, size := range []int{1, 7, 4096} {
		var got bytes.Buffer
		w := xmlatest.NewBinaryWriter(&got, xmlatest.BinaryOptions{})
		for rest := document; rest != ""; {
			n := min(size, len(rest))
			if _, err := io.WriteString(w, rest[:n]); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), want) {
			t.Errorf("in pieces of %d bytes the reply is another", size)
		}
	}
}

func TestWhatIsNotXMLIsSentAsItIs(t *testing.T) {
	for _, document := range []string{"", "\x00\x01 this is not XML"} {
		if got := string(binary(t, document, xmlatest.BinaryOptions{})); got != document {
			t.Errorf("%q became %q", document, got)
		}
	}
}

// A workload's reply repeats its rows, which must declare nothing: the fake
// then writes a binary reply of any length without an allocation.
func TestAWorkloadsBinaryReplyIsItsTextReplys(t *testing.T) {
	for _, w := range xmlatest.Workloads {
		for _, rows := range []int{0, 1, 255, 600} {
			var text, got bytes.Buffer
			document := w.Document(1, rows)
			if err := document.Write(&text); err != nil {
				t.Fatal(err)
			}
			twin, err := document.Binary()
			if err != nil {
				t.Fatal(err)
			}
			if err := twin.Write(&got); err != nil {
				t.Fatal(err)
			}
			if want := binary(t, text.String(), xmlatest.BinaryOptions{}); !bytes.Equal(got.Bytes(), want) {
				t.Errorf("%s, %d rows: the reply is %d bytes, and its text written as binary XML is %d", w.Name, rows, got.Len(), len(want))
			}
			if twin.Len() != int64(got.Len()) {
				t.Errorf("%s, %d rows: Len is %d, and %d bytes were written", w.Name, rows, twin.Len(), got.Len())
			}
		}
	}
}
