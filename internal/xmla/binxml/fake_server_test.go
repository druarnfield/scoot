package binxml

// The decoder over the fake server's replies (the SSAS reader spec #581,
// section 2, slice 3): each is written as text and as binary XML, and the
// tree the decoder reads is held to the text. The fake's writer shares no
// code with the decoder, and this file none with the writer: it reads the
// text with encoding/xml.

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/big"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const (
	rowsetSpace = "urn:schemas-microsoft-com:xml-analysis:rowset"
	xsiSpace    = "http://www.w3.org/2001/XMLSchema-instance"
	sqlSpace    = "urn:schemas-microsoft-com:xml-sql"
)

// twin reads a text reply to the tree its binary twin must have. Where the
// two differ, and only there, it departs from the text (spec #581, section
// 5, and the captures of #572): the XML declaration; a column's element is
// its number; a cell's xsi:type is its value's type; an empty attribute is
// left out; white space that only lays the document out is no value.
type twin struct {
	columns map[string]twinColumn // by the element's name in the text
}

type twinColumn struct{ element, xsdType string }

func twinTree(t *testing.T, text string) *Document {
	t.Helper()
	encoding := "UTF-16"
	doc := &Document{Version: 1, XMLDecl: &XMLDecl{Version: "1.0", Encoding: &encoding}}
	// One decoder gives each name's prefix and the other its namespace.
	prefixes, spaces := xml.NewDecoder(strings.NewReader(text)), xml.NewDecoder(strings.NewReader(text))
	var open []*Element
	for {
		raw, err := prefixes.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("the text is not XML: %v", err)
		}
		tok, err := spaces.Token()
		if err != nil {
			t.Fatalf("the text is not XML: %v", err)
		}
		into := &doc.Content
		if n := len(open); n > 0 {
			into = &open[n-1].Content
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			e := &Element{Name: twinName(tok.Name, raw.(xml.StartElement).Name)}
			for i, a := range tok.Attr {
				name := twinName(a.Name, raw.(xml.StartElement).Attr[i].Name)
				if a.Name.Space == "xmlns" {
					name = QName{Prefix: "xmlns:" + a.Name.Local}
				} else if a.Name.Space == "" && a.Name.Local == "xmlns" {
					name = QName{Prefix: "xmlns"}
				}
				e.Attributes = append(e.Attributes, Attribute{name, []Value{{SQLNChar, a.Value}}})
			}
			*into = append(*into, e)
			open = append(open, e)
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.CharData:
			*into = append(*into, Value{SQLNVarChar, string(tok)})
		case xml.Comment:
			*into = append(*into, Comment{string(tok)})
		}
	}
	tw := twin{map[string]twinColumn{}}
	tw.findColumns(doc.Content)
	doc.Content = tw.content(t, doc.Content, nil)
	return doc
}

// twinName joins what the two decoders say of one name.
func twinName(space, prefix xml.Name) QName { return QName{space.Space, prefix.Space, prefix.Local} }

// attribute is an attribute's text.
func (e *Element) attribute(uri, local string) (string, bool) {
	for _, a := range e.Attributes {
		if a.Name.URI == uri && a.Name.Local == local {
			return a.Values[0].V.(string), true
		}
	}
	return "", false
}

// findColumns numbers the columns of the schema block.
func (tw *twin) findColumns(nodes []Node) {
	var names, types []string
	var walk func([]Node)
	walk = func(nodes []Node) {
		for _, n := range nodes {
			if e, ok := n.(*Element); ok {
				if _, ok := e.attribute(sqlSpace, "field"); ok {
					name, _ := e.attribute("", "name")
					xsdType, _ := e.attribute("", "type")
					names, types = append(names, name), append(types, xsdType)
				}
				walk(e.Content)
			}
		}
	}
	walk(nodes)
	digits := len(strconv.Itoa(len(names)))
	for i, name := range names {
		number := strconv.Itoa(i)
		tw.columns[name] = twinColumn{"C" + strings.Repeat("0", digits-len(number)) + number, types[i]}
	}
}

func (tw *twin) content(t *testing.T, nodes []Node, path []*Element) []Node {
	var out []Node
	for _, n := range nodes {
		switch n := n.(type) {
		case *Element:
			out = append(out, tw.element(t, n, path))
		case Value:
			if text := n.V.(string); len(nodes) > 1 && strings.TrimSpace(text) == "" {
				continue
			}
			out = append(out, n)
		default:
			out = append(out, n)
		}
	}
	return out
}

func (tw *twin) element(t *testing.T, e *Element, path []*Element) *Element {
	rowset := func(e *Element, local string) bool { return e.Name == QName{rowsetSpace, "", local} }
	n := len(path)
	isCell := n > 1 && rowset(path[n-1], "row") && rowset(path[n-2], "root")
	_, isField := e.attribute(sqlSpace, "field")

	out := &Element{Name: e.Name}
	typ := SQLNVarChar
	if isCell {
		c, ok := tw.columns[e.Name.Local]
		if !ok {
			t.Fatalf("the text has a cell of no column: %s", e.Name.Local)
		}
		out.Name.Local = c.element
		if xsiType, ok := e.attribute(xsiSpace, "type"); ok {
			c.xsdType = xsiType
		}
		typ = twinTypes[c.xsdType]
	}
	switch e.Name {
	case QName{"http://schemas.microsoft.com/analysisservices/2003/ext", "", "SspiHandshake"}:
		// The fake writer's guess, and no evidence of what a server sends: no
		// capture holds the login's token in binary XML.
		typ = SQLBinary
	}
	switch e.Name.Local {
	case "Line", "Column", "LineOffset", "TextLength":
		typ = SQLInt
	}
	for _, a := range e.Attributes {
		switch {
		case a.Values[0].V == "", isCell && a.Name.URI == xsiSpace && a.Name.Local == "type":
			continue
		case isField && a.Name == QName{Local: "name"}:
			a.Values = []Value{{SQLNChar, tw.columns[a.Values[0].V.(string)].element}}
		}
		out.Attributes = append(out.Attributes, a)
	}
	out.Content = tw.content(t, e.Content, append(slices.Clone(path), e))
	if len(out.Content) == 1 {
		if v, ok := out.Content[0].(Value); ok {
			out.Content[0] = twinValue(t, typ, v.V.(string))
		}
	}
	return out
}

// twinTypes is the spec's table of the types a declared type is sent as.
var twinTypes = map[string]Type{
	"": SQLNVarChar, "xsd:string": SQLNVarChar, "xsd:long": SQLBigInt, "xsd:int": SQLInt, "xsd:short": SQLSmallInt,
	"xsd:unsignedByte": XSDByte, "xsd:unsignedShort": XSDUnsignedShort, "xsd:unsignedInt": XSDUnsignedInt, "xsd:unsignedLong": XSDUnsignedLong,
	"xsd:double": SQLFloat, "xsd:float": SQLReal, "xsd:decimal": SQLMoney, "xsd:dateTime": SQLDateTime, "xsd:boolean": XSDBoolean,
}

// twinValue is the value of a type that the text prints.
func twinValue(t *testing.T, typ Type, text string) Value {
	t.Helper()
	whole := func() int64 {
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			t.Fatalf("%s %q: %v", typ, text, err)
		}
		return n
	}
	real := func() float64 {
		switch text {
		case "INF":
			return math.Inf(1)
		case "-INF":
			return math.Inf(-1)
		}
		f, err := strconv.ParseFloat(text, map[Type]int{SQLReal: 32, SQLFloat: 64}[typ])
		if err != nil {
			t.Fatalf("%s %q: %v", typ, text, err)
		}
		return f
	}
	switch typ {
	case SQLNVarChar:
		return Value{typ, text}
	case SQLBigInt:
		return Value{typ, whole()}
	case SQLInt:
		return Value{typ, int32(whole())}
	case SQLSmallInt:
		return Value{typ, int16(whole())}
	case XSDByte:
		return Value{typ, uint8(whole())}
	case XSDUnsignedShort:
		return Value{typ, uint16(whole())}
	case XSDUnsignedInt:
		return Value{typ, uint32(whole())}
	case XSDUnsignedLong:
		n, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			t.Fatalf("%s %q: %v", typ, text, err)
		}
		return Value{typ, n}
	case SQLFloat:
		return Value{typ, real()}
	case SQLReal:
		return Value{typ, float32(real())}
	case XSDBoolean:
		return Value{typ, text == "true"}
	case SQLMoney:
		r, ok := new(big.Rat).SetString(text)
		if !ok {
			t.Fatalf("%s %q", typ, text)
		}
		r.Mul(r, big.NewRat(10000, 1))
		if !r.IsInt() {
			t.Fatalf("%s %q has more than four places", typ, text)
		}
		return Value{typ, r.Num().Int64()}
	case SQLDateTime:
		at, err := time.Parse("2006-01-02T15:04:05", text)
		if err != nil {
			t.Fatalf("%s %q: %v", typ, text, err)
		}
		midnight := at.Truncate(24 * time.Hour)
		days := (midnight.Unix() - time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC).Unix()) / 86400
		return Value{typ, DateTime{int32(days), uint32(math.Round(at.Sub(midnight).Seconds() * 300))}}
	case SQLBinary:
		b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		return Value{typ, b}
	}
	t.Fatalf("no value of %s", typ)
	return Value{}
}

// written is a tree in the form two trees are compared in.
func written(t *testing.T, tree *Document) string {
	t.Helper()
	s, err := encodeTree(tree)
	if err != nil {
		t.Fatalf("the tree cannot be written: %v", err)
	}
	return s
}

func fakeBinary(t *testing.T, text string, o xmlatest.BinaryOptions) []byte {
	t.Helper()
	b, err := xmlatest.Binary(text, o)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// readsAs fails the test unless the decoder reads the document to the tree.
func readsAs(t *testing.T, document []byte, want string) {
	t.Helper()
	tree, err := Decode(document)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got := written(t, tree); got != want {
		t.Errorf("the binary reply is another tree than the text. %s", firstDifference(want, got))
	}
}

// aCell is a cell of a rowset, with attributes as the text has them.
func aCell(column, attributes, text string) string {
	name := xmlatest.ElementName(column)
	return "<" + name + attributes + ">" + text + "</" + name + ">"
}

func xsiType(xsdType string) string { return ` xsi:type="` + xsdType + `"` }

// everyType has a column of each type the server was seen to declare, and
// each at the ends of its range.
func everyType() string {
	values := []struct {
		xsdType string
		texts   []string
	}{
		{"xsd:long", []string{"-9223372036854775808", "9223372036854775807", "0"}},
		{"xsd:int", []string{"-2147483648", "2147483647", "0"}},
		{"xsd:short", []string{"-32768", "32767", "0"}},
		{"xsd:unsignedByte", []string{"0", "255", "1"}},
		{"xsd:unsignedShort", []string{"0", "65535", "1"}},
		{"xsd:unsignedInt", []string{"0", "4294967295", "1"}},
		{"xsd:unsignedLong", []string{"0", "18446744073709551615", "1"}},
		{"xsd:double", []string{"1.7976931348623157E308", "-0.", "NaN"}},
		{"xsd:float", []string{"3.40282347E38", "1.00000001E-1", "-INF"}},
		{"xsd:decimal", []string{"-922337203685477.5808", "922337203685477.5807", "1.5"}},
		{"xsd:dateTime", []string{"1753-01-01T00:00:00", "9999-12-31T23:59:59.996667", "2024-01-01T12:34:56.79"}},
		{"xsd:boolean", []string{"true", "false", "true"}},
		{"xsd:string", []string{"", " a  b ", "héllo &lt;&amp;&gt; 日本 😀&#xD;\n"}},
	}
	var fields []xmlatest.Field
	rows := make([]string, 3)
	for _, v := range values {
		declared, undeclared, member := "["+v.xsdType+"]", "[Measures].["+v.xsdType+"]", "[Key].["+v.xsdType+"]"
		fields = append(fields, xmlatest.Field{Name: declared, Type: v.xsdType}, xmlatest.Field{Name: undeclared}, xmlatest.Field{Name: member, Type: "xsd:string"})
		own := xsiType(v.xsdType)
		if v.xsdType == "xsd:string" {
			own = ""
		}
		for i, text := range v.texts {
			rows[i] += aCell(declared, "", text) + aCell(undeclared, own, text) + aCell(member, own, text)
		}
	}
	return xmlatest.Rowset(fields, append(rows, "")...)
}

// fakeReplies are the replies the fake can write, by name: those it was
// given, those it makes for a test, and those it writes of itself.
func fakeReplies(t *testing.T) map[string]string {
	t.Helper()
	replies := map[string]string{}
	files, err := filepath.Glob("../testdata/*.xml")
	if err != nil || len(files) < 20 {
		t.Fatalf("the recorded replies are not where they were: %d files, %v", len(files), err)
	}
	for _, file := range append(files, "../testdata/by-hand/cellset.xml") {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		replies[filepath.Base(file)] = string(text)
	}
	for name, text := range xmlatest.OwnReplies() {
		replies[name] = text
	}
	for _, w := range xmlatest.Workloads {
		var b strings.Builder
		if err := w.Document(7, 300).Write(&b); err != nil {
			t.Fatal(err)
		}
		replies["generated "+w.Name] = b.String()
	}
	long := []xmlatest.Field{{Name: "[n]", Type: "xsd:long"}}
	boom := xmlatest.Error{Code: 0xC1000007, Description: `a "quoted" <reason>`}
	rows := xmlatest.Rowset(long, aCell("[n]", "", "1"), aCell("[n]", ` xsi:nil="true"`, ""), "")
	maps.Copy(replies, map[string]string{
		"every type":                 everyType(),
		"rows":                       rows,
		"laid out in lines":          strings.NewReplacer("><row", ">\r\n  <row", "><xsd", ">\n\t<xsd", "></root", ">\n</root").Replace(rows),
		"no column":                  xmlatest.Rowset(nil),
		"an MDX rowset with no row":  xmlatest.MDXRowset(long, []xmlatest.Field{{Name: "[Measures].[m]"}}),
		"a fault":                    xmlatest.Fault(boom, boom),
		"an exception after rows":    xmlatest.AfterRows(rows, xmlatest.Exception(boom)),
		"a warning after rows":       xmlatest.AfterRows(rows, xmlatest.Messages(`<Warning WarningCode="1" Description="slow"/>`)),
		"an exception before a row":  xmlatest.AfterRows(xmlatest.Rowset(long), xmlatest.Exception(boom, boom)),
		"a comment beside the rows":  xmlatest.AfterRows(rows, "<!-- a comment -->"),
		"strings of 127 and 128":     xmlatest.Rowset([]xmlatest.Field{{Name: "[s]", Type: "xsd:string"}}, aCell("[s]", "", strings.Repeat("é", 127)), aCell("[s]", "", strings.Repeat("😀", 64))),
		"a string of 16,384":         xmlatest.Rowset([]xmlatest.Field{{Name: "[s]", Type: "xsd:string"}}, aCell("[s]", "", strings.Repeat("a", 16384))),
		"150 columns, past one byte": manyColumns(150),
	})
	return replies
}

// manyColumns has more names than a name's number holds in one byte.
func manyColumns(n int) string {
	var fields []xmlatest.Field
	row := ""
	for i := range n {
		name := fmt.Sprintf("[c%d]", i)
		fields = append(fields, xmlatest.Field{Name: name, Type: "xsd:long"})
		row += aCell(name, "", strconv.Itoa(i))
	}
	return xmlatest.Rowset(fields, row, row)
}

func TestEachReplyOfTheFakeServerIsReadAsItsTextTwin(t *testing.T) {
	replies := fakeReplies(t)
	for _, name := range slices.Sorted(maps.Keys(replies)) {
		t.Run(name, func(t *testing.T) {
			readsAs(t, fakeBinary(t, replies[name], xmlatest.BinaryOptions{}), written(t, twinTree(t, replies[name])))
		})
	}
}

// A character XML cannot carry has no text twin: binary XML carries it.
func TestACharacterXMLCannotCarryIsReadFromTheFakeServer(t *testing.T) {
	field := []xmlatest.Field{{Name: "[s]", Type: "xsd:string"}}
	want := strings.Replace(written(t, twinTree(t, xmlatest.Rowset(field, aCell("[s]", "", "a!b")))), `"a!b"`, `"a\u0001b"`, 1)
	readsAs(t, fakeBinary(t, xmlatest.Rowset(field, aCell("[s]", "", "a&#x1;b")), xmlatest.BinaryOptions{}), want)
}

// The names of the columns are declared before the schema block, right after
// it, and after each token of the rows in turn, to as late as each name's
// first use.
func TestANameDeclaredLateInAReplyIsRead(t *testing.T) {
	fields := []xmlatest.Field{{Name: "[a]", Type: "xsd:long"}, {Name: "[b]"}, {Name: "[c]", Type: "xsd:string"}}
	text := xmlatest.AfterRows(xmlatest.Rowset(fields,
		aCell("[a]", "", "1"), aCell("[b]", ` xsi:nil="true"`, "")+aCell("[a]", "", "2"), aCell("[c]", "", "x")),
		xmlatest.Exception(xmlatest.Error{Code: 1, Description: "late"}))
	want := written(t, twinTree(t, text))
	seen := map[string]bool{}
	for after := range 60 {
		document := fakeBinary(t, text, xmlatest.BinaryOptions{DeclareAfter: after})
		seen[string(document)] = true
		t.Run(strconv.Itoa(after), func(t *testing.T) { readsAs(t, document, want) })
	}
	// Row one is 5 tokens, row two 11 and row three begins with one.
	if len(seen) < 18 {
		t.Errorf("the names were declared in %d places, want the one before the schema block and each of the 17 from its end to the last name's first use", len(seen))
	}
}

// A pair of types the server was not seen to send is a document like another:
// what reads rows refuses it, and not the decoder.
func TestATypeTheServerDoesNotSendIsRead(t *testing.T) {
	text := xmlatest.Rowset([]xmlatest.Field{{Name: "[n]", Type: "xsd:long"}}, aCell("[n]", "", "-7"), aCell("[n]", "", "8"))
	for typ, want := range map[xmlatest.BinaryType]string{
		xmlatest.SQLInt:      `{"type": "SQL-INT", "value": 8}`,
		xmlatest.SQLTinyInt:  `{"type": "SQL-TINYINT", "value": 8}`,
		xmlatest.SQLMoney:    `{"type": "SQL-MONEY", "value": "80000"}`,
		xmlatest.SQLNVarChar: `{"type": "SQL-NVARCHAR", "value": "8"}`,
		xmlatest.SQLDecimal:  `{"type": "SQL-DECIMAL", "value": {"precision": 38, "scale": 0, "negative": false, "value": "8"}}`,
	} {
		document := fakeBinary(t, text, xmlatest.BinaryOptions{SendAs: func(column string, row int) xmlatest.BinaryType {
			if column == "[n]" && row == 2 {
				return typ
			}
			return 0
		}})
		readsAs(t, document, strings.Replace(written(t, twinTree(t, text)), `{"type": "SQL-BIGINT", "value": "8"}`, want, 1))
	}
}

// cutWhole is the size, in bytes, under which a reply is cut at every byte.
// A cut is decoded from the start, so the cost grows with the square of the
// size: a reply at the limit costs some seconds under the race detector.
const cutWhole = 8 << 10

// tokenEnds writes a text reply as binary XML a tag or a text at a time, and
// returns it and where each piece of it ended, which is the end of a token.
func tokenEnds(t *testing.T, text string) (document []byte, ends []int) {
	t.Helper()
	var out bytes.Buffer
	w := xmlatest.NewBinaryWriter(&out, xmlatest.BinaryOptions{})
	for rest := text; rest != ""; {
		n := strings.IndexByte(rest, '<')
		if n == 0 {
			n = strings.IndexByte(rest, '>') + 1
		}
		if n <= 0 {
			n = len(rest)
		}
		if _, err := io.WriteString(w, rest[:n]); err != nil {
			t.Fatal(err)
		}
		rest = rest[n:]
		if at := out.Len(); at > 0 && (len(ends) == 0 || ends[len(ends)-1] != at) {
			ends = append(ends, at)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), ends
}

// cuts are the lengths a reply is cut to: every one when it is under
// cutWhole. A larger one is cut at places drawn with a fixed seed, fewer the
// larger it is: the end of a token, a byte to each side of it, and any byte.
func cuts(document []byte, ends []int) []int {
	if len(document) < cutWhole {
		all := make([]int, len(document))
		for i := range all {
			all[i] = i
		}
		return all
	}
	random := rand.New(rand.NewPCG(591, uint64(len(document))))
	var some []int
	for range max(16, min(200, (8<<20)/len(document))) {
		end := ends[random.IntN(len(ends))]
		some = append(some, end-1, end, end+1, random.IntN(len(document)))
	}
	some = append(some, len(document)-1)
	slices.Sort(some)
	return slices.DeleteFunc(slices.Compact(some), func(cut int) bool { return cut >= len(document) })
}

// Every reply of the fake is cut, one added to fakeReplies too.
//
// A document that ends before its first element is whole by the grammar (the
// root level may hold nothing), so the decoder gives a tree with nothing in
// it. From the first element on, every cut is refused.
func TestAReplyCutAtAnyByteIsRefusedByName(t *testing.T) {
	replies := fakeReplies(t)
	for _, name := range slices.Sorted(maps.Keys(replies)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			document, ends := tokenEnds(t, replies[name])
			if tree, err := Decode(document); err != nil || len(tree.Content) == 0 {
				t.Fatalf("the whole reply is not read: %v", err)
			}
			// The first element follows the first qname's definition, whose
			// three names have one byte each.
			first := bytes.IndexByte(document, 0xEF) + 4
			if first >= len(document) || document[first] != 0xF8 {
				t.Fatal("the reply's first element is not where the writer puts it")
			}
			for _, cut := range cuts(document, ends) {
				tree, err := Decode(document[:cut])
				if err == nil && cut <= first && tree != nil && len(tree.Content) == 0 {
					continue
				}
				if err == nil {
					t.Fatalf("cut at byte %d of %d, the reply was read", cut, len(document))
				}
				var refused *Error
				if tree != nil || !errors.As(err, &refused) || refused.Offset != cut || refused.Reason == "" {
					t.Fatalf("cut at byte %d of %d: a tree: %t, the error: %v; want an *Error that names byte %d, where the document ends", cut, len(document), tree != nil, err, cut)
				}
			}
		})
	}
}

// The fake can write a reply that opens with a document type declaration,
// which no server was seen to send and the decoder refuses on purpose.
func TestAReplyWithADoctypeIsRefusedByName(t *testing.T) {
	reply := xmlatest.Rowset([]xmlatest.Field{{Name: "[n]", Type: "xsd:long"}}, aCell("[n]", "", "1"))
	plain := fakeBinary(t, reply, xmlatest.BinaryOptions{})
	for _, doctype := range []string{
		`<!DOCTYPE root>`,
		`<!DOCTYPE root SYSTEM "s">`,
		`<!DOCTYPE root PUBLIC "p" "s" [<!ENTITY e "v">]>`,
	} {
		document := fakeBinary(t, doctype+reply, xmlatest.BinaryOptions{})
		// The declaration stands between the header and the rest.
		at := 0
		for document[at] == plain[at] {
			at++
		}
		if !bytes.HasSuffix(document, plain[at:]) {
			t.Fatalf("%s: what follows it is not the reply", doctype)
		}
		tree, err := Decode(document)
		var refused *Error
		if tree != nil || !errors.As(err, &refused) || refused.Offset != at || !strings.Contains(refused.Reason, "a document type declaration") {
			t.Errorf("%s: a tree: %t, the error: %v; want byte %d refused as a document type declaration", doctype, tree != nil, err, at)
		}
	}
}
