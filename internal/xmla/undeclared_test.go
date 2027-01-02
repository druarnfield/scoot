package xmla_test

// Undeclared columns and the shapes a Multidimensional server sends (spec
// #123, section 5, and "Offline, client" under Testing Decisions).
//
// The testdata files are responses SSAS 2022 sent for Adventure Works: those
// named md- from a Multidimensional server, and tabular-mdx-cell-error from a
// Tabular one. The statements are in fixtures_test.go.

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// printed is the value of an undeclared column's cell: the value, and the
// text it was printed as.
func printed(v xmla.Value, text string) xmla.Value {
	v.Text = text
	return v
}

// wantUndeclared fails unless exactly the named columns report no type.
func wantUndeclared(t *testing.T, cols []xmla.Column, names ...string) {
	t.Helper()
	var got []string
	for _, c := range cols {
		if (c.Type == xmla.None) != (c.XSDType == "") {
			t.Errorf("column %s is of kind %v with the declared type %q", c.Name, c.Type, c.XSDType)
		}
		if c.Type == xmla.None {
			got = append(got, c.Name)
		}
	}
	if strings.Join(got, "\n") != strings.Join(names, "\n") {
		t.Errorf("the columns with no type are %q, want %q", got, names)
	}
}

func TestAnUndeclaredColumnGivesEachCellItsParsedValueAndItsPrintedText(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "md-mdx-typed.xml"))

		wantUndeclared(t, rows.Columns(),
			"[Measures].[p_int]", "[Measures].[p_big]", "[Measures].[p_dbl]", "[Measures].[p_third]", "[Measures].[p_inf]",
			"[Measures].[p_str]", "[Measures].[p_empty]", "[Measures].[p_date]", "[Measures].[p_bool]", "[Measures].[p_null]",
			"[Measures].[Internet Sales Amount]", "[Measures].[Internet Order Quantity]",
			"[Measures].[Internet Gross Profit Margin]", "[Measures].[Reseller Sales Amount]")
		all := readAll(t, rows)
		if len(all) != 5 {
			t.Fatalf("read %d rows, want 5", len(all))
		}
		probes := []xmla.Value{
			as.printed(integer(42), "42"),
			as.printed(integer(9007199254740993), "9007199254740993"),
			as.printed(double(0.1), "1.E-1"),
			as.printed(double(0.3333333333333333), "3.333333333333333E-1"),
			as.printed(double(math.Inf(1)), "INF"),
			as.printed(text("héllo <&> 日本"), "héllo <&> 日本"),
			as.printed(text(""), ""),
			as.printed(at(2024, 2, 29, 13, 14, 15, 0), "2024-02-29T13:14:15"),
			as.printed(boolean(true), "true"),
			null,
		}
		row := func(caption xmla.Value, measures ...xmla.Value) []xmla.Value {
			return append(append([]xmla.Value{caption}, probes...), measures...)
		}
		wantRows(t, [][]xmla.Value{all[0], all[4]}, [][]xmla.Value{
			row(null,
				as.printed(decimal("29358677.2207"), "29358677.2207"), as.printed(integer(60398), "60398"),
				as.printed(double(0.411492777899479), "4.11492777899479E-1"), as.printed(decimal("80450596.9823"), "80450596.9823")),
			row(text("Components"),
				null, null, null, as.printed(decimal("11799076.6584"), "11799076.6584")),
		})
	})
}

func TestAnUndeclaredColumnCanChangeTypeFromRowToRow(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "md-mdx-mixed.xml"))

		wantUndeclared(t, rows.Columns(), "[Measures].[mixed]")
		wantRows(t, readAll(t, rows), [][]xmla.Value{
			{text("Accessories"), as.printed(text("text"), "text")},
			{text("Bikes"), as.printed(double(1.5), "1.5")},
			{text("Clothing"), as.printed(integer(7), "7")},
			{text("Components"), as.printed(at(2024, 1, 2, 0, 0, 0, 0), "2024-01-02T00:00:00")},
		})
	})
}

// The cells are written by hand: forms the recorded responses do not hold.
func TestAnUndeclaredCellIsReadByItsOwnType(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		fields := []xmlatest.Field{{Name: "[Measures].[m]"}}
		m := xmlatest.ElementName(fields[0].Name)
		for name, tc := range map[string]struct {
			cell string
			want xmla.Value
		}{
			"a byte":                  {`<` + m + ` xsi:type="xsd:byte">-7</` + m + `>`, as.printed(integer(-7), "-7")},
			"a decimal, all digits":   {`<` + m + ` xsi:type="xsd:decimal">1234567890123456789.0123456789</` + m + `>`, as.printed(decimal("1234567890123456789.0123456789"), "1234567890123456789.0123456789")},
			"digits with no type":     {`<` + m + `>42</` + m + `>`, as.printed(text("42"), "42")},
			"a type with no kind":     {`<` + m + ` xsi:type="xsd:unsignedLong">18446744073709551615</` + m + `>`, as.printed(other("18446744073709551615"), "18446744073709551615")},
			"other attributes":        {`<` + m + ` note="xsi:type" xsi:type='xsd:boolean' more="a > b">0</` + m + `>`, as.printed(boolean(false), "0")},
			"text kept as printed":    {`<` + m + ` xsi:type="xsd:string"> a &amp; b </` + m + `>`, as.printed(text(" a & b "), " a & b ")},
			"an empty element, typed": {`<` + m + ` xsi:type="xsd:string"/>`, as.printed(text(""), "")},
			"xsi:nil":                 {`<` + m + ` xsi:type="xsd:int" xsi:nil="true"/>`, null},
		} {
			t.Run(name, func(t *testing.T) {
				switch name {
				case "a byte", "a decimal, all digits", "a type with no kind":
					as.textOnly(t, neverSent)
				}
				rows := as.mustQuery(t, xmlatest.Rowset(fields, tc.cell))

				wantRows(t, readAll(t, rows), [][]xmla.Value{{tc.want}})
			})
		}
	})
}

func TestAnUndeclaredCellThatDoesNotParseAsItsOwnTypeIsAnError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		as.textOnly(t, neverPrinted)
		fields := []xmlatest.Field{{Name: "[Measures].[m]"}}
		m := xmlatest.ElementName(fields[0].Name)
		rows := as.mustQuery(t, xmlatest.Rowset(fields,
			`<`+m+` xsi:type="xsd:string">sixty</`+m+`>`,
			`<`+m+` xsi:type="xsd:int">sixty</`+m+`>`))

		if !rows.Next() {
			t.Fatalf("no first row: %v", rows.Err())
		}
		if rows.Next() {
			t.Fatal("Next gave the bad row")
		}
		err := rows.Err()
		wantKind(t, err, xmla.Response)
		var xe *xmla.Error
		errors.As(err, &xe)
		if xe.Column != "[Measures].[m]" || xe.Row != 2 {
			t.Errorf("the error is about column %q, row %d; want [Measures].[m], row 2", xe.Column, xe.Row)
		}
		if strings.Contains(err.Error(), "sixty") {
			t.Errorf("the error's text holds the cell's value: %s", err)
		}
	})
}

func TestShallowHierarchyRowsLeaveTheDeeperColumnsNull(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "md-mdx-hierarchy.xml"))

		wantUndeclared(t, rows.Columns(), "[Measures].[Internet Sales Amount]")
		wantRows(t, readAll(t, rows), [][]xmla.Value{
			// The All member: no caption at any level.
			{null, null, null, as.printed(decimal("29358677.2207"), "29358677.2207")},
			{text("Accessories"), null, null, as.printed(decimal("700759.96"), "700759.96")},
			{text("Accessories"), text("Bike Racks"), null, as.printed(decimal("39360"), "39360")},
			{text("Accessories"), text("Bike Racks"), text("Hitch Rack - 4-Bike"), as.printed(decimal("39360"), "39360")},
		})
	})
}

func TestAResultWithNoRowAxisIsOneRowOfMeasures(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "md-mdx-no-row-axis.xml"))

		wantUndeclared(t, rows.Columns(), "[Measures].[Internet Sales Amount]", "[Measures].[Internet Order Quantity]")
		if got := len(rows.Columns()); got != 2 {
			t.Errorf("the result has %d columns, want the 2 measures", got)
		}
		wantRows(t, readAll(t, rows), [][]xmla.Value{
			{as.printed(decimal("29358677.2207"), "29358677.2207"), as.printed(integer(60398), "60398")},
		})
	})
}

// MEMBER_VALUE is declared xsd:string and its cells say xsd:dateTime. The
// declaration wins, and a declared column's value carries no Text. The
// measure is empty for these dates, so its cells are left out.
func TestAMemberValueDateStaysAsItsPrintedText(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		as.textOnly(t, untilPrinted)
		rows := as.mustQuery(t, fixture(t, "md-mdx-props.xml"))

		all := readAll(t, rows)
		if len(all) != 5 {
			t.Fatalf("read %d rows, want 5", len(all))
		}
		wantRows(t, [][]xmla.Value{all[0], all[4]}, [][]xmla.Value{
			{text("20050101"), text("2005-01-01T00:00:00"), text("[Date].[Date].&[20050101]"), text("Saturday"), null},
			{text("20050105"), text("2005-01-05T00:00:00"), text("[Date].[Date].&[20050105]"), text("Wednesday"), null},
		})
	})
}

// On Multidimensional the measure boom raised an error for Clothing, and the
// quantity is empty for Components. The response treats both alike: the cell
// is left out and nothing says why. This is the documented limit.
func TestACellLeftOutOfTheRowReadsAsNull(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "md-mdx-cell-error.xml"))

		wantRows(t, readAll(t, rows), [][]xmla.Value{
			{text("Accessories"), as.printed(integer(36092), "36092"), as.printed(integer(1), "1")},
			{text("Bikes"), as.printed(integer(15205), "15205"), as.printed(integer(1), "1")},
			{text("Clothing"), as.printed(integer(9101), "9101"), null},
			{text("Components"), null, as.printed(integer(1), "1")},
		})
	})
}

func TestDAXAgainstAMultidimensionalDatabaseReadsAsTyped(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "md-dax-row.xml"))

		wantUndeclared(t, rows.Columns())
		wantRows(t, readAll(t, rows), [][]xmla.Value{
			{integer(42), double(0.1), text("x"), at(2024, 2, 29, 0, 0, 0, 0), boolean(true), null},
		})
	})
}

// On Tabular the same failed cell holds an Error element.
func TestAnErrorElementInsideACellFailsTheStatement(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		rows := as.mustQuery(t, fixture(t, "tabular-mdx-cell-error.xml"))

		if !rows.Next() {
			t.Fatalf("no first row: %v", rows.Err())
		}
		if rows.Next() {
			t.Fatal("Next gave the row that holds the error")
		}
		wantCellError(t, as.told(t, 1, rows.Err()), "[Measures].[boom]", 2, "0xC10A00B0", "Query (4, 89) boom")
	})
}

// wantCellError fails unless err is a Statement error with the server's code
// and message that names the column and the row.
func wantCellError(t *testing.T, err error, column string, row int, code, message string) {
	t.Helper()
	wantKind(t, err, xmla.Statement)
	var xe *xmla.Error
	if !errors.As(err, &xe) {
		return
	}
	if xe.Column != column || xe.Row != row {
		t.Errorf("the error is about column %q, row %d; want %s, row %d", xe.Column, xe.Row, column, row)
	}
	if xe.Code != code || xe.Message != message {
		t.Errorf("the error holds code %q and message %q; want %q and %q", xe.Code, xe.Message, code, message)
	}
	for _, want := range []string{"row " + strconv.Itoa(row), column, message} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error's text lacks %q: %s", want, err)
		}
	}
}

// Written by hand, from the recorded form.
func TestAnErrorElementIsReadWhateverSurroundsIt(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		const open = `<Error xmlns="urn:schemas-microsoft-com:xml-analysis:exception">`
		for name, tc := range map[string]struct{ content, code, message string }{
			"references and spaces": {"\n " + open + "\n <ErrorCode> 12 </ErrorCode>\n <Description>a &lt;b&gt; &amp; c</Description>\n </Error>\n ", "0x0000000C", "a <b> & c"},
			"a prefix":              {`<e:Error xmlns:e="urn:schemas-microsoft-com:xml-analysis:exception"><e:ErrorCode>12</e:ErrorCode><e:Description>no</e:Description></e:Error>`, "0x0000000C", "no"},
			"elements not known":    {open + `<Location><Start><Line>8</Line></Start><Description>not this</Description></Location><Help/><Description>no</Description><ErrorCode>12</ErrorCode></Error>`, "0x0000000C", "no"},
			"nothing but a code":    {open + `<ErrorCode>12</ErrorCode><Description/></Error>`, "0x0000000C", ""},
			"nothing at all":        {`<Error/>`, "", ""},
		} {
			t.Run(name, func(t *testing.T) {
				// A declared column's cell is no different.
				fields := []xmlatest.Field{{Name: "t[n]", Type: "xsd:long"}}
				rows := as.mustQuery(t, xmlatest.Rowset(fields, cells(fields, "1"), cells(fields, tc.content), cells(fields, "3")))

				n := 0
				for rows.Next() {
					n++
				}
				if n != 1 {
					t.Errorf("read %d rows before the error, want 1", n)
				}
				_ = as.told(t, n, rows.Err())
				wantCellError(t, rows.Err(), "t[n]", 2, tc.code, tc.message)
			})
		}
	})
}

// An Error that is cut short or not well formed is still the reply's fault,
// not the statement's.
func TestAnErrorElementThatDoesNotEndIsAResponseError(t *testing.T) {
	inBothEncodings(t, func(t *testing.T, as *encoding) {
		fields := []xmlatest.Field{{Name: "t[n]", Type: "xsd:long"}}
		whole := xmlatest.Rowset(fields, cells(fields, `<Error><ErrorCode>12</ErrorCode><Description>no</Description></Error>`))
		for name, document := range map[string]string{
			"cut inside the message": whole[:strings.Index(whole, "no</Description>")+1],
			"cut between elements":   whole[:strings.Index(whole, "<Description>")],
			"closed out of order":    strings.Replace(whole, "</Description></Error>", "</Error></Description>", 1),
			"a bad reference":        strings.Replace(whole, "no</", "&nbsp;</", 1),
		} {
			t.Run(name, func(t *testing.T) {
				if name == "closed out of order" || name == "a bad reference" {
					as.textOnly(t, notWellFormed)
				}
				as.ownWords(t, readByTheParser)
				rows := as.mustQuery(t, document)
				if rows.Next() {
					t.Fatal("Next gave the row that holds the error")
				}
				wantKind(t, as.told(t, 0, rows.Err()), xmla.Response)
			})
		}
	})
}
