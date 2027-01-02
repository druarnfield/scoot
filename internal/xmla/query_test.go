package xmla_test

// The wire seam (spec #123, Testing Decisions): Query and Rows driven
// against the fake server, which serves responses held as plaintext XML.

import (
	"context"
	"errors"
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// fixture is a response from testdata: one recorded from a real server
// (fixtures_test.go), or one written by hand, whose name starts by-hand/.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// query opens a connection to a fake that answers one statement with the
// document, and sends that statement.
func query(t *testing.T, document string) (*xmla.Rows, error) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("EVALUATE t", document)
	return open(t, srv).Query(context.Background(), "EVALUATE t")
}

func mustQuery(t *testing.T, document string) *xmla.Rows {
	t.Helper()
	rows, err := query(t, document)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	return rows
}

// The response is one SSAS 2022 sent for three rows of a table.
func TestQueryGivesTheColumnsBeforeAnyRow(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "tabular-dax-table.xml"))

		want := []xmla.Column{
			{Name: "Product[Product Id]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "Product[Product Name]", Type: xmla.String, XSDType: "xsd:string"},
			{Name: "Product[Standard Cost]", Type: xmla.Decimal, XSDType: "xsd:decimal"},
			{Name: "Product[Weight]", Type: xmla.Float, XSDType: "xsd:double"},
			{Name: "Product[Product Start Date]", Type: xmla.Time, XSDType: "xsd:dateTime"},
			{Name: "Product[Is Finished Product]", Type: xmla.Bool, XSDType: "xsd:boolean"},
		}
		if got := rows.Columns(); !reflect.DeepEqual(got, want) {
			t.Errorf("Columns:\n got %+v\nwant %+v", got, want)
		}
	})
}

// readAll reads every row, copying each, and fails on an error.
func readAll(t *testing.T, rows *xmla.Rows) [][]xmla.Value {
	t.Helper()
	var all [][]xmla.Value
	for rows.Next() {
		all = append(all, append([]xmla.Value(nil), rows.Row()...))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("Rows.Err: %v", err)
	}
	return all
}

var null = xmla.Value{Kind: xmla.Null}

func integer(n int64) xmla.Value  { return xmla.Value{Kind: xmla.Int, Int: n} }
func double(f float64) xmla.Value { return xmla.Value{Kind: xmla.Float, Float: f} }
func decimal(s string) xmla.Value { return xmla.Value{Kind: xmla.Decimal, Str: s} }
func text(s string) xmla.Value    { return xmla.Value{Kind: xmla.String, Str: s} }
func other(s string) xmla.Value   { return xmla.Value{Kind: xmla.Other, Str: s} }
func boolean(b bool) xmla.Value   { return xmla.Value{Kind: xmla.Bool, Bool: b} }
func at(y int, m time.Month, d, h, min, s, ns int) xmla.Value {
	return xmla.Value{Kind: xmla.Time, Time: time.Date(y, m, d, h, min, s, ns, time.UTC)}
}

// wantRows compares rows cell by cell. NaN is equal to NaN here.
func wantRows(t *testing.T, got, want [][]xmla.Value) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("read %d rows, want %d", len(got), len(want))
	}
	for i := range want {
		if len(got[i]) != len(want[i]) {
			t.Fatalf("row %d has %d values, want %d", i+1, len(got[i]), len(want[i]))
		}
		for j, w := range want[i] {
			g := got[i][j]
			if w.Kind == xmla.Float && math.IsNaN(w.Float) && g.Kind == xmla.Float && math.IsNaN(g.Float) {
				continue
			}
			if g != w {
				t.Errorf("row %d, value %d:\n got %+v\nwant %+v", i+1, j+1, g, w)
			}
		}
	}
}

// The response is one SSAS 2022 sent for a ROW of every type DAX has: 0.1 printed as
// 1.E-1, an empty string as an empty element, BLANK() as no element at all.
func TestRowsCarryTheTypedValuesOfARecordedDAXRow(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "tabular-dax-typed-row.xml"))

		wantRows(t, readAll(t, rows), [][]xmla.Value{{
			integer(42), integer(9007199254740993), integer(-7),
			double(0.1), double(0.3333333333333333), double(1.5e300),
			decimal("1234.5678"),
			text(`héllo <&> "wörld" 日本`), text(""),
			at(2024, 2, 29, 13, 14, 15, 0), at(1899, 12, 31, 0, 0, 0, 0),
			boolean(true),
			null,
		}})
	})
}

func TestAMissingElementReadsAsNull(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "tabular-dax-table.xml"))

		wantRows(t, readAll(t, rows), [][]xmla.Value{
			{integer(1), text("Adjustable Race"), null, null, at(2003, 7, 1, 0, 0, 0, 0), boolean(false)},
			{integer(210), text("HL Road Frame - Black, 58"), null, double(2.24), at(2003, 7, 1, 0, 0, 0, 0), boolean(true)},
			{integer(603), text("HL Bottom Bracket"), decimal("53.9416"), double(170), at(2013, 7, 1, 0, 0, 0, 0), boolean(true)},
		})
	})
}

// cells writes one row's cells for the fields, in order. A "-" leaves the
// element out.
func cells(fields []xmlatest.Field, values ...string) string {
	row := ""
	for i, v := range values {
		if name := xmlatest.ElementName(fields[i].Name); v != "-" {
			row += "<" + name + ">" + v + "</" + name + ">"
		}
	}
	return row
}

func TestEveryDeclaredTypeIsReportedAndReadByItsKind(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		// Its binary twins are TestEachTypePairOfTheTableIsRead and
		// TestADeclaredTypeOutsideTheTableHasNoEntry.
		as.textOnly(t, neverPrinted)
		fields := []xmlatest.Field{
			{Name: "t[long]", Type: "xsd:long"},
			{Name: "t[int]", Type: "xsd:int"},
			{Name: "t[short]", Type: "xsd:short"},
			{Name: "t[byte]", Type: "xsd:byte"},
			{Name: "t[unsigned int]", Type: "xsd:unsignedInt"},
			{Name: "t[unsigned short]", Type: "xsd:unsignedShort"},
			{Name: "t[unsigned byte]", Type: "xsd:unsignedByte"},
			{Name: "t[double]", Type: "xsd:double"},
			{Name: "t[float]", Type: "xsd:float"},
			{Name: "t[decimal]", Type: "xsd:decimal"},
			{Name: "t[string]", Type: "xsd:string"},
			{Name: "t[dateTime]", Type: "xsd:dateTime"},
			{Name: "t[boolean]", Type: "xsd:boolean"},
			{Name: "t[unsigned long]", Type: "xsd:unsignedLong"},
			{Name: "t[binary]", Type: "xsd:base64Binary"},
			{Name: "t[uuid]", Type: "uuid"},
		}
		rows := as.mustQuery(t, xmlatest.Rowset(fields,
			cells(fields, "-9223372036854775808", "-2147483648", "-32768", "-128", "4294967295", "65535", "255",
				"INF", "-INF", "-0.50", "x", "2024-02-29T13:14:15.5", "true",
				"18446744073709551615", "AAEC", "0f8fad5b-d9cb-469f-a165-70867728950e"),
			cells(fields, "9223372036854775807", "1", "2", "3", "4", "5", "6",
				"NaN", "1.5E2", "+12", "", "0001-01-01T00:00:00.1234567", "0",
				"7", "", "x"),
			cells(fields, "0", "0", "0", "0", "0", "0", "0",
				"-1.7976931348623157E308", "5.E-1", ".5", " two  spaces ", "9999-12-31T23:59:59.999", "1",
				"-", "-", "-"),
		))

		var want []xmla.Column
		for _, f := range fields {
			want = append(want, xmla.Column{Name: f.Name, XSDType: f.Type})
		}
		for i, kind := range []xmla.Kind{
			xmla.Int, xmla.Int, xmla.Int, xmla.Int, xmla.Int, xmla.Int, xmla.Int,
			xmla.Float, xmla.Float, xmla.Decimal, xmla.String, xmla.Time, xmla.Bool,
			xmla.Other, xmla.Other, xmla.Other,
		} {
			want[i].Type = kind
		}
		if got := rows.Columns(); !reflect.DeepEqual(got, want) {
			t.Errorf("Columns:\n got %+v\nwant %+v", got, want)
		}

		wantRows(t, readAll(t, rows), [][]xmla.Value{
			{
				integer(math.MinInt64), integer(-2147483648), integer(-32768), integer(-128), integer(4294967295), integer(65535), integer(255),
				double(math.Inf(1)), double(math.Inf(-1)), decimal("-0.50"), text("x"), at(2024, 2, 29, 13, 14, 15, 500_000_000), boolean(true),
				other("18446744073709551615"), other("AAEC"), other("0f8fad5b-d9cb-469f-a165-70867728950e"),
			},
			{
				integer(math.MaxInt64), integer(1), integer(2), integer(3), integer(4), integer(5), integer(6),
				double(math.NaN()), double(150), decimal("+12"), text(""), at(1, 1, 1, 0, 0, 0, 123_456_700), boolean(false),
				other("7"), other(""), other("x"),
			},
			{
				integer(0), integer(0), integer(0), integer(0), integer(0), integer(0), integer(0),
				double(-math.MaxFloat64), double(0.5), decimal(".5"), text(" two  spaces "), at(9999, 12, 31, 23, 59, 59, 999_000_000), boolean(true),
				null, null, null,
			},
		})
	})
}

func TestAColumnNameIsTheReadableOneTheServerWrote(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		fields := []xmlatest.Field{
			{Name: "Sales[Net Amount (AUD) & Tax]", Type: "xsd:decimal"},
			{Name: "[Total <1>]", Type: "xsd:long"},
			{Name: "[Measures].[Internet Sales Amount, a name far longer than any identifier a database would take without shortening it]", Type: "xsd:double"},
		}
		rows := as.mustQuery(t, xmlatest.Rowset(fields, cells(fields, "1.5", "2", "3")))

		for i, col := range rows.Columns() {
			if col.Name != fields[i].Name {
				t.Errorf("column %d is named %q, want %q", i+1, col.Name, fields[i].Name)
			}
		}
		wantRows(t, readAll(t, rows), [][]xmla.Value{{decimal("1.5"), integer(2), double(3)}})
	})
}

func TestXsiNilReadsAsNull(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		fields := []xmlatest.Field{{Name: "t[n]", Type: "xsd:long"}, {Name: "t[s]", Type: "xsd:string"}}
		rows := as.mustQuery(t, xmlatest.Rowset(fields,
			`<t_x005B_n_x005D_ xsi:nil="true"/><t_x005B_s_x005D_ xsi:nil="true"></t_x005B_s_x005D_>`,
			`<t_x005B_n_x005D_ xsi:nil = '1' /><t_x005B_s_x005D_ xsi:nil="false"/>`,
			``,
		))

		wantRows(t, readAll(t, rows), [][]xmla.Value{
			{null, null},
			{null, text("")},
			{null, null},
		})
	})
}

// A Multidimensional MEMBER_VALUE date arrives under an xsd:string
// declaration with its own xsi:type: the declaration wins.
func TestADeclaredColumnIsReadByItsDeclaredTypeWhateverTheCellSays(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		as.textOnly(t, untilPrinted)
		fields := []xmlatest.Field{{Name: "[Date].[Date].[MEMBER_VALUE]", Type: "xsd:string"}, {Name: "t[n]", Type: "xsd:long"}}
		rows := as.mustQuery(t, xmlatest.Rowset(fields,
			`<`+xmlatest.ElementName(fields[0].Name)+` xsi:type="xsd:dateTime">2011-01-01T00:00:00</`+xmlatest.ElementName(fields[0].Name)+`>`+
				`<t_x005B_n_x005D_ xsi:type="xsd:string">12</t_x005B_n_x005D_>`,
		))

		wantRows(t, readAll(t, rows), [][]xmla.Value{{text("2011-01-01T00:00:00"), integer(12)}})
	})
}

func TestAResultWithNoRowsStillGivesItsColumns(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		fields := []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}, {Name: "t[name]", Type: "xsd:string"}}
		rows := as.mustQuery(t, xmlatest.Rowset(fields))

		want := []xmla.Column{
			{Name: "t[id]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "t[name]", Type: xmla.String, XSDType: "xsd:string"},
		}
		if got := rows.Columns(); !reflect.DeepEqual(got, want) {
			t.Errorf("Columns:\n got %+v\nwant %+v", got, want)
		}
		if rows.Next() {
			t.Error("Next gave a row of a result with none")
		}
		if err := rows.Err(); err != nil {
			t.Errorf("Rows.Err: %v", err)
		}
	})
}

func TestAValueThatDoesNotParseAsItsTypeIsAnErrorNamingTheColumnAndTheRow(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		as.textOnly(t, neverPrinted)
		for name, tc := range map[string]struct{ xsdType, value string }{
			"a dateTime with a zone offset":     {"xsd:dateTime", "2024-02-29T13:14:15+10:00"},
			"a dateTime with a negative offset": {"xsd:dateTime", "2024-02-29T13:14:15.25-05:00"},
			"a dateTime in UTC":                 {"xsd:dateTime", "2024-02-29T13:14:15Z"},
			"a dateTime that is a date":         {"xsd:dateTime", "2024-02-29"},
			"a day that does not exist":         {"xsd:dateTime", "2023-02-29T00:00:00"},
			"an integer with a fraction":        {"xsd:long", "12.0"},
			"an integer past 64 bits":           {"xsd:long", "9223372036854775808"},
			"an empty integer":                  {"xsd:long", ""},
			"a double in words":                 {"xsd:double", "Infinity"},
			"a double in hexadecimal":           {"xsd:double", "0x1p-2"},
			"a double past the range":           {"xsd:double", "1E999"},
			"a decimal with an exponent":        {"xsd:decimal", "1.5E3"},
			"a decimal with two points":         {"xsd:decimal", "1.2.3"},
			"a decimal with a thousands mark":   {"xsd:decimal", "1,234.5"},
			"a decimal that is only a sign":     {"xsd:decimal", "+"},
			"a boolean in capitals":             {"xsd:boolean", "TRUE"},
		} {
			t.Run(name, func(t *testing.T) {
				fields := []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}, {Name: "t[the value]", Type: tc.xsdType}}
				rows := as.mustQuery(t, xmlatest.Rowset(fields,
					cells(fields, "1", "-"),
					cells(fields, "2", "-"),
					cells(fields, "3", tc.value),
					cells(fields, "4", "-"),
				))

				n := 0
				for rows.Next() {
					n++
				}
				if n != 2 {
					t.Errorf("read %d rows before the bad one, want 2", n)
				}
				err := rows.Err()
				if err == nil {
					t.Fatal("the rows ended cleanly")
				}
				wantKind(t, err, xmla.Response)
				var xe *xmla.Error
				errors.As(err, &xe)
				if xe.Column != "t[the value]" || xe.Row != 3 {
					t.Errorf("the error is about column %q, row %d; want t[the value], row 3", xe.Column, xe.Row)
				}
				if msg := err.Error(); !strings.Contains(msg, "t[the value]") || !strings.Contains(msg, "row 3") {
					t.Errorf("the error's text does not name the column and the row: %s", msg)
				}
				if tc.value != "" && strings.Contains(err.Error(), tc.value) {
					t.Errorf("the error's text holds the cell's value: %s", err)
				}
				if rows.Next() {
					t.Error("Next gave a row after the error")
				}
			})
		}
	})
}

func TestAReplyThatIsNotARowsetIsRefused(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		for name, document := range map[string]string{
			"a cellset":        fixture(t, "by-hand/cellset.xml"),
			"bytes, not XML":   "\x00\x01 this is not XML",
			"words, not XML":   "The server is busy.",
			"XML cut short":    `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Exec`,
			"XML of no kind":   `<html><body>502 Bad Gateway</body></html>`,
			"an empty result":  `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>`,
			"rows, no schema":  strings.Replace(xmlatest.Rowset(nil, ""), "<xsd:schema", "<row/><xsd:schema", 1),
			"an empty message": "",
		} {
			t.Run(name, func(t *testing.T) {
				as.ownWords(t, "what is not a rowset is named by each reader in its own words")
				rows, err := as.query(t, document)
				if err == nil {
					_ = rows.Close()
					t.Fatal("Query succeeded")
				}
				wantKind(t, err, xmla.Response)
			})
		}
	})
}

// The cellset is written by hand, as the client cannot be made to ask for
// one. Without Format=Tabular the fake, like SSAS, answers with one: every
// test that reads a rowset shows the property was sent. This one shows the
// refusal says what arrived.
func TestACellsetIsRefusedByName(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		_, err := as.query(t, fixture(t, "by-hand/cellset.xml"))
		if err == nil || !strings.Contains(err.Error(), "cellset") {
			t.Errorf("the error does not say a cellset arrived: %v", err)
		}
	})
}

// bigRowset is a rowset far larger than any buffer on the path, with one
// cell larger than them all.
func bigRowset(n int) string {
	fields := []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}, {Name: "t[note]", Type: "xsd:string"}, {Name: "t[at]", Type: "xsd:dateTime"}}
	rows := make([]string, n)
	for i := range rows {
		note := "note &amp; " + strconv.Itoa(i)
		if i == n/2 {
			note = strings.Repeat("long &lt;text&gt; ", 20_000)
		}
		if i%7 == 3 {
			note = "-"
		}
		rows[i] = cells(fields, strconv.Itoa(i), note, "2024-01-02T03:04:05")
	}
	return xmlatest.Rowset(fields, rows...)
}

func checkBigRowset(t *testing.T, rows *xmla.Rows, n int) {
	t.Helper()
	i := 0
	for ; rows.Next(); i++ {
		row := rows.Row()
		want := text("note & " + strconv.Itoa(i))
		if i == n/2 {
			want = text(strings.Repeat("long <text> ", 20_000))
		}
		if i%7 == 3 {
			want = null
		}
		if row[0] != integer(int64(i)) || row[1] != want || row[2] != at(2024, 1, 2, 3, 4, 5, 0) {
			t.Fatalf("row %d is wrong: id %+v, note of %d bytes", i+1, row[0], len(row[1].Str))
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("Rows.Err after %d rows: %v", i, err)
	}
	if i != n {
		t.Fatalf("read %d rows, want %d", i, n)
	}
}

func TestALargeRowsetStreamsHoweverTheServerSplitsIt(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		const n = 20_000
		document := bigRowset(n)
		for name, opts := range map[string]xmlatest.Options{
			"as SSAS sends it":             {FrameBytes: 7268, RecordBytes: 7288},
			"one frame, record and write":  {},
			"frames spanning records":      {FrameBytes: 1000, RecordBytes: 777, WriteBytes: 4096},
			"small frames in one record":   {FrameBytes: 61},
			"records of a few bytes":       {FrameBytes: 4000, RecordBytes: 13, WriteBytes: 65536},
			"large frames, uneven records": {FrameBytes: 65535, RecordBytes: 65521},
		} {
			t.Run(name, func(t *testing.T) {
				srv := xmlatest.Start(t, opts)
				srv.Reply("EVALUATE t", document)
				rows, err := as.send(context.Background(), open(t, srv), "EVALUATE t")
				if err != nil {
					t.Fatalf("Query: %v", err)
				}
				checkBigRowset(t, rows, n)
			})
		}
	})
}

func TestASecondStatementWorksAfterTheFirstWasReadToItsEnd(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: 500, RecordBytes: 300})
		srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
		srv.Reply("EVALUATE ROW(\"i\", 42) -- <&>", fixture(t, "tabular-dax-typed-row.xml"))
		conn := open(t, srv)

		for i, tc := range []struct {
			statement string
			rows      int
		}{
			{"EVALUATE 't'", 3},
			{"EVALUATE ROW(\"i\", 42) -- <&>", 1},
			{"EVALUATE 't'", 3},
		} {
			rows, err := as.send(context.Background(), conn, tc.statement)
			if err != nil {
				t.Fatalf("statement %d: Query: %v", i+1, err)
			}
			if got := len(readAll(t, rows)); got != tc.rows {
				t.Errorf("statement %d gave %d rows, want %d", i+1, got, tc.rows)
			}
		}

		// The fake faults a statement whose session id is not the one it gave,
		// so three answers mean the id of the first response was sent each time.
		if got := srv.Stats(); got.Statements != 3 || got.SessionsBegun != 1 || got.Logins != 1 {
			t.Errorf("the server saw %d statements, %d sessions and %d logins; want 3, 1 and 1", got.Statements, got.SessionsBegun, got.Logins)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		if got := srv.Stats(); got.SessionsEnded != 1 {
			t.Errorf("the server saw %d sessions ended, want 1", got.SessionsEnded)
		}
	})
}

func TestAnEmptyResultLeavesTheConnectionUsable(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		fields := []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}}
		srv.Reply("none", xmlatest.Rowset(fields))
		srv.Reply("one", xmlatest.Rowset(fields, cells(fields, "1")))
		conn := open(t, srv)

		rows, err := as.send(context.Background(), conn, "none")
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		wantRows(t, readAll(t, rows), nil)
		if rows, err = as.send(context.Background(), conn, "one"); err != nil {
			t.Fatalf("the second Query: %v", err)
		}
		wantRows(t, readAll(t, rows), [][]xmla.Value{{integer(1)}})
	})
}

// More looks for the first row's tag and reads no row: every row is still
// there for Next, and what ended the rows is still Next's and Err's to tell.
func TestMoreSaysWhetherARowFollowsAndReadsNone(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		late := xmlatest.Exception(xmlatest.Error{Code: 0xC13A0162, Description: "boom"})
		for name, tc := range map[string]struct {
			document string
			more     bool
			rows     int
			fails    bool
		}{
			"rows":                      {threeRows(), true, 3, false},
			"no row":                    {xmlatest.Rowset(idField), false, 0, false},
			"no row and a late error":   {xmlatest.AfterRows(xmlatest.Rowset(idField), late), false, 0, true},
			"a reply that is cut short": {schemaBlock(t, threeRows()), false, 0, true},
		} {
			t.Run(name, func(t *testing.T) {
				rows := as.mustQuery(t, tc.document)
				for range 2 {
					if got := rows.More(); got != tc.more {
						t.Errorf("More is %t, want %t", got, tc.more)
					}
				}
				n := 0
				for rows.Next() {
					n++
				}
				_ = as.told(t, n, rows.Err())
				if n != tc.rows || (rows.Err() != nil) != tc.fails {
					t.Errorf("read %d rows and %v, want %d and an error: %t", n, rows.Err(), tc.rows, tc.fails)
				}
				if rows.More() {
					t.Error("More is true after the last row")
				}
			})
		}
	})
}

// schemaBlock is a rowset's document up to the end of its schema block.
func schemaBlock(t *testing.T, document string) string {
	t.Helper()
	const end = "</xsd:schema>"
	head, _, found := strings.Cut(document, end)
	if !found {
		t.Fatal("the document has no schema block")
	}
	return head + end
}

func TestQueryWhileRowsAreOpenIsAnError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
		conn := open(t, srv)
		rows, err := as.send(context.Background(), conn, "EVALUATE 't'")
		if err != nil {
			t.Fatalf("Query: %v", err)
		}

		if _, err := as.send(context.Background(), conn, "EVALUATE 't'"); err == nil || errors.Is(err, xmla.ErrBroken) {
			t.Errorf("a Query while rows are open gave %v; want an error that is not ErrBroken", err)
		}
		// The open rows are not disturbed.
		if got := len(readAll(t, rows)); got != 3 {
			t.Errorf("read %d rows, want 3", got)
		}
	})
}

func TestClosingRowsBeforeTheirEndBreaksTheConnection(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
		conn := open(t, srv)
		rows, err := as.send(context.Background(), conn, "EVALUATE 't'")
		if err != nil {
			t.Fatalf("Query: %v", err)
		}
		if !rows.Next() {
			t.Fatalf("no first row: %v", rows.Err())
		}

		if err := rows.Close(); err != nil {
			t.Errorf("Rows.Close: %v", err)
		}
		if rows.Next() {
			t.Error("Next gave a row after Close")
		}
		if _, err := as.send(context.Background(), conn, "EVALUATE 't'"); !errors.Is(err, xmla.ErrBroken) {
			t.Errorf("Query after an early Rows.Close gave %v, want ErrBroken", err)
		}
		// A broken connection just closes the socket: no EndSession is sent
		// into a response left half read.
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		srv.AwaitDisconnect(t)
		if got := srv.Stats().SessionsEnded; got != 0 {
			t.Errorf("the server saw %d sessions ended, want 0", got)
		}
	})
}

func TestClosingRowsAtTheirEndLeavesTheConnectionUsable(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply("EVALUATE 't'", fixture(t, "tabular-dax-table.xml"))
		conn := open(t, srv)
		for range 2 {
			rows, err := as.send(context.Background(), conn, "EVALUATE 't'")
			if err != nil {
				t.Fatalf("Query: %v", err)
			}
			readAll(t, rows)
			if err := rows.Close(); err != nil {
				t.Errorf("Rows.Close: %v", err)
			}
		}
	})
}

// A document that stops is never a short clean read.
func TestARowsetThatEndsEarlyIsAnErrorNotAShortRead(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		fields := []xmlatest.Field{{Name: "t[id]", Type: "xsd:long"}}
		whole := xmlatest.Rowset(fields, cells(fields, "1"), cells(fields, "2"), cells(fields, "3"))
		for name, document := range map[string]string{
			"after a row":       whole[:strings.Index(whole, "<row><t_x005B_id_x005D_>3")],
			"inside a row":      whole[:strings.Index(whole, "3</t_x005B_id_x005D_>")],
			"inside a tag":      whole[:strings.Index(whole, "3</t_x005B_id_x005D_>")+4],
			"before the end":    strings.TrimSuffix(whole, "</soap:Envelope>"),
			"with a wrong end":  strings.Replace(whole, "</return>", "</result>", 1),
			"with more after":   whole + "<more/>",
			"with words after":  whole + "more",
			"with text in rows": strings.Replace(whole, "</row><row>", "</row>stray<row>", 1),
		} {
			t.Run(name, func(t *testing.T) {
				if name == "with a wrong end" || name == "with words after" {
					as.textOnly(t, notWellFormed)
				}
				if name == "with more after" || name == "with text in rows" {
					as.ownWords(t, afterTheRows)
				}
				rows := as.mustQuery(t, document)
				_, err := as.toTheEnd(t, rows)
				if err == nil {
					t.Fatal("the rows ended cleanly")
				}
				wantKind(t, err, xmla.Response)
			})
		}
	})
}

// In the binary run the fake reads the references, the white space in tags
// and the line ends, when it writes the reply again: that run is no test of
// the binary reader reading them. What it shows of the binary reader is
// that a string's own spaces and line ends arrive as they are, a character
// beyond the BMP, cells out of the schema's order, and a cell that carries
// attributes.
func TestTheRowReaderReadsTextAsAnXMLParserDoes(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		fields := []xmlatest.Field{{Name: "t[s]", Type: "xsd:string"}, {Name: "t[n]", Type: "xsd:long"}}
		s, n := xmlatest.ElementName("t[s]"), xmlatest.ElementName("t[n]")
		rows := as.mustQuery(t, xmlatest.Rowset(fields,
			// Every reference XML has, and a line end in each of its forms.
			"<"+s+">&lt;&gt;&amp;&quot;&apos;&#65;&#x1F600;&#xD;|a\r\nb\rc\nd</"+s+">",
			// White space between elements, in tags and around a number.
			" \r\n\t<"+s+"  >  kept  </"+s+" >\n<"+n+"\t>\n 7 </"+n+">\n",
			// An attribute that holds what would end a tag, and cells out of
			// the schema's order.
			"<"+n+` note="a > b" other='"/>'>8</`+n+"><"+s+` note='>'/>`,
		)+"\n")

		wantRows(t, readAll(t, rows), [][]xmla.Value{
			{text("<>&\"'A\U0001F600\r|a\nb\nc\nd"), null},
			{text("  kept  "), integer(7)},
			{text(""), integer(8)},
		})
	})
}

func TestTheRowReaderRefusesWhatItDoesNotRead(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		fields := []xmlatest.Field{{Name: "t[s]", Type: "xsd:string"}, {Name: "t[n]", Type: "xsd:long"}}
		s, n := xmlatest.ElementName("t[s]"), xmlatest.ElementName("t[n]")
		for name, row := range map[string]string{
			"a column the schema does not declare": "<extra>1</extra>",
			"a column twice":                       "<" + n + ">1</" + n + "><" + n + ">2</" + n + ">",
			"a comment":                            "<" + s + ">a<!-- b -->c</" + s + ">",
			"a CDATA section":                      "<" + s + "><![CDATA[a]]></" + s + ">",
			"a processing instruction":             "<?xml version='1.0'?>",
			"an element inside a cell":             "<" + s + "><b>bold</b></" + s + ">",
			"a cell closed by another name":        "<" + s + ">a</" + n + ">",
			"an entity XML does not define":        "<" + s + ">&nbsp;</" + s + ">",
			"a reference left open":                "<" + s + ">a &amp b</" + s + ">",
			"a character XML does not allow":       "<" + s + ">&#0;</" + s + ">",
			"text that is not UTF-8":               "<" + s + ">\xff\xfe</" + s + ">",
			"an attribute with no value":           "<" + s + " nil>a</" + s + ">",
			"text between cells":                   "<" + n + ">1</" + n + ">stray",
		} {
			t.Run(name, func(t *testing.T) {
				switch name {
				case "a cell closed by another name", "an entity XML does not define", "a reference left open",
					"a character XML does not allow", "text that is not UTF-8", "an attribute with no value":
					as.textOnly(t, notWellFormed)
				case "text between cells", "an element inside a cell":
					as.ownWords(t, "text in a text reply is a value in binary XML, and the words say which")
				case "a comment", "a CDATA section":
					as.ownPlace(t, "the binary reader names the cell that holds it, and the text reader does not")
				}
				rows := as.mustQuery(t, xmlatest.Rowset(fields, cells(fields, "ok", "1"), row))
				n, err := as.toTheEnd(t, rows)
				if n != 1 {
					t.Errorf("read %d rows before the bad one, want 1", n)
				}
				if err == nil {
					t.Fatal("the rows ended cleanly")
				}
				wantKind(t, err, xmla.Response)
			})
		}
	})
}

func TestAStatementTheServerHasNoRowsetForFailsQuery(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		srv := xmlatest.Start(t, xmlatest.Options{})

		rows, err := as.send(context.Background(), open(t, srv), "EVALUATE nothing")
		if err == nil {
			_ = rows.Close()
			t.Fatal("Query succeeded")
		}
		wantKind(t, err, xmla.Statement)
	})
}
