package workbook

// faults_test.go: a small made-up workbook for every fault found in a real
// file or named by the research, each read by the tokenizer and through
// encoding/xml. The two must agree: both refuse, or both give the same cells.

import (
	"strings"
	"testing"
)

// rep changes one part of a workbook by replacing a piece of it once.
func rep(part, old, new string) func(map[string]string) {
	return func(p map[string]string) {
		if !strings.Contains(p[part], old) {
			panic("the test's own replacement found nothing: " + old)
		}
		p[part] = strings.Replace(p[part], old, new, 1)
	}
}

func set(part, body string) func(map[string]string) {
	return func(p map[string]string) { p[part] = body }
}

func all(changes ...func(map[string]string)) func(map[string]string) {
	return func(p map[string]string) {
		for _, c := range changes {
			c(p)
		}
	}
}

// rows makes the sheet one that holds the rows given and nothing else.
func rows(body string) func(map[string]string) {
	return set(sheet1, head+`<worksheet `+nsMain+`><sheetData>`+body+`</sheetData></worksheet>`)
}

func was(old, new string) string { return strings.Replace(baseRead, old, new, 1) }

const (
	inSheet   = `the workbook "made-up.xlsx", sheet "Stock" (part xl/worksheets/sheet1.xml), `
	inStrings = `the workbook "made-up.xlsx", part xl/sharedStrings.xml, `
	chartRel  = `<Relationship Id="rId9" Type="` + relOf + `chartsheet" Target="chartsheets/sheet1.xml"/></Relationships>`
	tableRels = "xl/worksheets/_rels/sheet1.xml.rels"
	tableRel  = head + `<Relationships ` + nsRels + `><Relationship Id="rId1" Type="` + relOf + `table" Target="../tables/table1.xml"/></Relationships>`
)

// fault is one change to the base workbook. With wantErr set the read must
// fail and say it; otherwise it must succeed and give exactly want.
type fault struct {
	name    string
	change  func(map[string]string)
	packed  packing
	wantErr string
	want    string
}

// The four faults the research found in the rough reader (spec section 11).
var researchFaults = []fault{
	{name: "an empty shared string does not shift every later one", change: rep(sst, `<si><t>Bolt</t></si>`, `<si/>`),
		want: was(`"Bolt"`, `""`)},
	{name: "a shared string table cut short is refused", change: rep(sst, `<si><t>Nut</t></si></sst>`, ``),
		wantErr: inStrings + "after string 2: the part ends before </sst>"},
	{name: "a hostile count does not matter", change: rep(sst, `uniqueCount="3"`, `uniqueCount="-1" count="99999999999999999999"`), want: baseRead},
	{name: "a column reference of 40 letters gives no column", change: rep(sheet1, `r="B2"`, `r="`+strings.Repeat("Z", 40)+`2"`),
		wantErr: inSheet + `cell B2: a cell reference of "ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ..."`},
}

// What real workbooks from real writers hold, which is read.
var realWriters = []fault{
	{name: "CR LF in text is one LF", change: rep(sst, `Bolt`, "Bo\r\nlt\rx"), want: was(`"Bolt"`, `"Bo\nlt\nx"`)},
	{name: "a character number for CR stays CR", change: rep(sst, `Bolt`, "Bo&#13;&#10;lt"), want: was(`"Bolt"`, `"Bo\r\nlt"`)},
	{name: "_x000D_ is decoded", change: rep(sst, `Bolt`, "Bo_x000D__x000A_lt_x005F_x0041_"), want: was(`"Bolt"`, `"Bo\r\nlt_x0041_"`)},
	{name: "a surrogate pair written as two escapes", change: rep(sst, `Bolt`, "_xD83D__xDE00_"), want: was(`"Bolt"`, `"😀"`)},
	{name: "_x000D_ in a formula's saved text", change: rep(sheet1, `<c r="E3" t="str"><f>""</f><v></v></c>`, `<c r="E3" t="str"><f>X</f><v>a_x000D_b</v></c>`),
		want: was(`E3=text/General:""`, `E3=text/General:"a\rb"`)},
	{name: "a formula's text result that was never saved", change: rep(sheet1, `<c r="E3" t="str"><f>""</f><v></v></c>`, `<c r="E3" t="str"><f>X</f></c>`),
		want: was(`E3=text/General:""`, `E3=formula with no saved value/General:""`)},
	{name: "an empty sheet as Excel writes it", change: set(sheet1, head+`<worksheet `+nsMain+`><sheetData/></worksheet>`), want: ""},
	{name: "a space after a shared string's number", change: rep(sheet1, `<v>1</v>`, "<v>1 </v>"), want: baseRead},
	{name: "CDATA", change: rep(sst, `<t>Bolt</t>`, `<t><![CDATA[Bo<lt]]></t>`), want: was(`"Bolt"`, `"Bo<lt"`)},
	{name: "an inline string with a stray value beside it", change: rep(sheet1, `<is><t>Qty</t></is>`, `<is><t>Qty</t></is><v>9</v>`), want: baseRead},
	{name: "rich text, with a phonetic run left out", change: rep(sst, `<si><t>Bolt</t></si>`, `<si><r><rPr><b/></rPr><t>Bo</t></r><r><t xml:space="preserve">lt</t></r><rPh sb="0" eb="1"><t>ボルト</t></rPh><phoneticPr fontId="1"/></si>`), want: baseRead},
	{name: "a rich inline string", change: rep(sheet1, `<is><t>Qty</t></is>`, `<is><r><t>Q</t></r><r><t>ty</t></r><rPh sb="0" eb="1"><t>x</t></rPh></is>`), want: baseRead},
	{name: "a prefix on every element", change: func(p map[string]string) {
		s := p[sheet1]
		s = strings.ReplaceAll(s, "</", "</x:")
		for _, n := range []string{"worksheet", "dimension", "cols", "col ", "sheetData", "row", "c ", "v>", "is>", "t>", "f>", "mergeCells", "mergeCell "} {
			s = strings.ReplaceAll(s, "<"+n, "<x:"+n)
		}
		p[sheet1] = strings.Replace(s, `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`, `xmlns:x="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`, 1)
	}, want: baseRead},
	{name: "rows and cells with no reference", change: rows(`<row><c t="s"><v>0</v></c><c><v>1</v></c></row><row><c><v>2</v></c></row><row r="7"><c><v>3</v></c><c r="D7"><v>4</v></c><c><v>5</v></c></row>`),
		want: `A1=text/General:"Item" B1=number/General:"1" | A2=number/General:"2" | A7=number/General:"3" D7=number/General:"4" E7=number/General:"5" |`},
	{name: "a styled cell that holds nothing is not there", change: rows(`<row r="1"><c r="A1" s="1"/><c r="B1" s="1"></c><c r="C1"><v>1</v></c><c r="D1" t="s"><v></v></c></row><row r="2"><c r="A2" s="2"/></row>`),
		want: `C1=number/General:"1" |`},
	{name: "the workbook part under another name and case", change: func(p map[string]string) {
		rep("_rels/.rels", "xl/workbook.xml", "/XL/Book.xml")(p)
		p["xl/Book.xml"] = p[book]
		p["xl/_rels/Book.xml.rels"] = p[bookRel]
		delete(p, book)
		delete(p, bookRel)
	}, want: baseRead},
	{name: "strict Open XML, with a cell of type date", change: func(p map[string]string) {
		for k, v := range p {
			v = strings.ReplaceAll(v, "http://schemas.openxmlformats.org/spreadsheetml/2006/main", "http://purl.oclc.org/ooxml/spreadsheetml/main")
			p[k] = strings.ReplaceAll(v, "http://schemas.openxmlformats.org/officeDocument/2006/relationships", "http://purl.oclc.org/ooxml/officeDocument/relationships")
		}
		rep(sheet1, `<c r="C2" s="2"><v>46383</v></c>`, `<c r="C2" s="2" t="d"><v>2026-12-27T00:00:00Z</v></c>`)(p)
	}, want: was(`C2=number/dd/mm/yyyy:"46383"`, `C2=ISO date/dd/mm/yyyy:"2026-12-27T00:00:00Z"`)},
	{name: "a comment that holds a cell", change: rep(sheet1, `<row r="2">`, `<!-- <row r="2"><c r="A2"><v>666</v></c></row> --><row r="2">`), want: baseRead},
	{name: "the 1904 date system only from the workbook's own element", change: rep(book, `<sheets>`, `<extLst><ext><x15:workbookPr xmlns:x15="urn:made-up" date1904="1"/></ext></extLst><sheets>`), want: baseRead},
	{name: "styles inside an AlternateContent's Fallback", change: rep(styles, `<xf numFmtId="0"/><xf numFmtId="2"/>`,
		`<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="zz"><xf numFmtId="9"/><xf numFmtId="9"/><xf numFmtId="9"/></mc:Choice><mc:Fallback><xf numFmtId="0"/><xf numFmtId="2"/></mc:Fallback></mc:AlternateContent>`), want: baseRead},
	{name: "a drawing's row and col outside the cells", change: rep(sheet1, `<mergeCells`, `<controls><control><controlPr><anchor><from><xdr:col xmlns:xdr="urn:x">1</xdr:col><xdr:row xmlns:xdr="urn:x">2</xdr:row></from></anchor></controlPr></control></controls><mergeCells`), want: baseRead},
	{name: "a byte-order mark", change: func(p map[string]string) { p[sheet1] = "\xEF\xBB\xBF" + p[sheet1]; p[sst] = "\xEF\xBB\xBF" + p[sst] }, want: baseRead},
	{name: "numbers in every spelling", change: rows(`<row r="1"><c r="A1"><v>-1.5E-7</v></c><c r="B1"><v>+3</v></c><c r="C1"><v>.5</v></c><c r="D1"><v>106.82999999999998</v></c><c r="E1"><v> 7 </v></c></row>`),
		want: `A1=number/General:"-1.5E-7" B1=number/General:"+3" C1=number/General:".5" D1=number/General:"106.82999999999998" E1=number/General:"7" |`},
	{name: "a boolean spelled out", change: rep(sheet1, `t="b"><v>1</v>`, `t="b"><v>true</v>`), want: baseRead},
	{name: "a workbook with no styles part", change: func(p map[string]string) {
		delete(p, styles)
		rep(bookRel, `<Relationship Id="rId3" Type="`+relOf+`styles" Target="styles.xml"/>`, ``)(p)
	}, want: strings.NewReplacer("0.00", "General", "dd/mm/yyyy", "General").Replace(baseRead)},
	{name: "a workbook with no shared strings", change: all(
		func(p map[string]string) { delete(p, sst) },
		rep(bookRel, `<Relationship Id="rId2" Type="`+relOf+`sharedStrings" Target="sharedStrings.xml"/>`, ``),
		rows(`<row r="1"><c r="A1"><v>1</v></c></row>`),
	), want: `A1=number/General:"1" |`},
	{name: "an entity in a sheet's name and in text", change: all(
		rep(book, `name="Stock"`, `name="Stock &amp; &#x41;"`),
		rep(sst, "Bolt", "B&lt;o&gt;l&quot;t&apos;&amp;"),
	), want: was(`"Bolt"`, `"B<o>l\"t'&"`)},
	{name: "the encoding declared in small letters", change: rep(sheet1, `encoding="UTF-8"`, `encoding="utf-8"`), want: baseRead},
	{name: "a built-in format with no code in every language", change: rep(styles, `<xf numFmtId="2"/>`, `<xf numFmtId="30"/>`), want: was("number/0.00", "number/")},
}

// Nothing is read short and nothing is skipped (ADR 0027).
var readShort = []fault{
	{name: "a zip entry whose checksum does not match", packed: packing{store: true, corrupt: sheet1}, wantErr: inSheet + "after the cells: the part's checksum does not match the zip's"},
	{name: "a packed zip entry whose checksum does not match", packed: packing{corrupt: sst}, wantErr: inStrings + "after string 3: the part's checksum does not match the zip's"},
	{name: "a zip entry whose checksum the zip gives as nought", packed: packing{noCRC: sheet1}, wantErr: inSheet + "after the cells: the part's checksum does not match the zip's"},
	{name: "a sheet that ends after a whole row", change: func(p map[string]string) { p[sheet1] = p[sheet1][:strings.Index(p[sheet1], `<row r="3"`)] },
		wantErr: inSheet + "after row 2: the sheet ends before </sheetData>"},
	{name: "a sheet that ends after its cells", change: func(p map[string]string) { p[sheet1] = p[sheet1][:strings.Index(p[sheet1], `<mergeCells`)] },
		wantErr: inSheet + "after the cells: the sheet ends before </worksheet>"},
	{name: "XML the tokenizer cannot follow", change: rep(sheet1, `<row r="2">`, `<row r="2"><<`), wantErr: inSheet + "row 2: "},
	{name: "a cell whose style will not parse", change: rep(sheet1, `s="1"`, `s=""`), wantErr: inSheet + `cell B2: a style of ""`},
	{name: "a cell whose attributes will not parse", change: rep(sheet1, `r="B2" s="1"`, `r="B2" s=1`), wantErr: inSheet + "cell B2: "},
	{name: "a row whose attributes will not parse", change: rep(sheet1, `<row r="2">`, `<row r=2>`), wantErr: inSheet + "row 2: "},
	{name: "a cell of an unknown type", change: rep(sheet1, `t="b"`, `t="zz"`), wantErr: inSheet + `cell B3: a cell type of "zz"`},
	{name: "a shared string index past the table", change: rep(sheet1, `<v>2</v>`, `<v>3</v>`), wantErr: inSheet + "cell A3: shared string 3, where the workbook has 3"},
	{name: "a shared string that is not a number", change: rep(sheet1, `<v>2</v>`, `<v>two</v>`), wantErr: inSheet + `cell A3: a shared string numbered "two"`},
	{name: "a negative shared string", change: rep(sheet1, `<v>2</v>`, `<v>-1</v>`), wantErr: inSheet + `cell A3: a shared string numbered "-1"`},
	{name: "a style past the end of the styles", change: rep(sheet1, `s="2"`, `s="3"`), wantErr: inSheet + "cell C2: style 3, where the workbook has 3"},
	{name: "a cell with two values", change: rep(sheet1, `<v>12.5</v>`, `<v>12.5</v><v>13</v>`), wantErr: inSheet + "cell B2: a cell with two values"},
	{name: "a merged block that is no range", change: rep(sheet1, `ref="A5:B6"`, `ref="B6:A5"`), wantErr: inSheet + `after the cells: a merged cell: "B6:A5" is not a range of cells`},
	{name: "a sheet with no sheetData", change: set(sheet1, head+`<worksheet `+nsMain+`></worksheet>`), wantErr: inSheet + "before the cells: the sheet has no <sheetData>"},
	{name: "row nought", change: rep(sheet1, `<row r="1">`, `<row r="0">`), wantErr: inSheet + `after row 0: a row numbered "0"`},
	{name: "a row past the last", change: rep(sheet1, `<row r="3"`, `<row r="1048577"`), wantErr: inSheet + `after row 2: a row numbered "1048577"`},
	{name: "a column past XFD", change: rep(sheet1, `r="C3"`, `r="XFE3"`), wantErr: inSheet + `cell C3: a cell reference of "XFE3"`},
	{name: "an entity that is not one of XML's", change: rep(sst, "Bolt", "B&nbsp;olt"), wantErr: inStrings + "string 2: "},
	{name: "text that is not UTF-8", change: rep(sst, "Bolt", "B\xff\xfeolt"), wantErr: inStrings + "string 2: "},
	{name: "a control character written as itself", change: rep(sst, "Bolt", "B\x01olt"), wantErr: inStrings + "string 2: "},
	{name: "a table whose range is no range", change: func(p map[string]string) {
		p[tableRels] = tableRel
		p["xl/tables/table1.xml"] = head + `<table ` + nsMain + ` id="1" name="Stock" displayName="Stock" ref="#REF!"><tableColumns count="1"><tableColumn id="1" name="Item"/></tableColumns></table>`
	}, wantErr: `the workbook "made-up.xlsx", sheet "Stock" (part xl/tables/table1.xml): the table's ref: "#REF!" is not a range of cells`},
}

// A part that is named and is not there fails (spec section 11).
var missingParts = []fault{
	{name: "a sheet whose part is missing", change: func(p map[string]string) { delete(p, sheet1) },
		wantErr: `the workbook "made-up.xlsx", sheet "Stock" (part xl/worksheets/sheet1.xml): the part is named and is not in the zip`},
	{name: "shared strings that are named and missing", change: func(p map[string]string) { delete(p, sst) },
		wantErr: `the workbook "made-up.xlsx", part xl/sharedStrings.xml: the part is named and is not in the zip`},
	{name: "styles that are named and missing", change: func(p map[string]string) { delete(p, styles) },
		wantErr: `the workbook "made-up.xlsx", part xl/styles.xml: the part is named and is not in the zip`},
	{name: "a table that is named and missing", change: set(tableRels, tableRel),
		wantErr: `the workbook "made-up.xlsx", sheet "Stock" (part xl/tables/table1.xml): the part is named and is not in the zip`},
	{name: "the workbook part named and missing", change: func(p map[string]string) { delete(p, book) },
		wantErr: `the workbook "made-up.xlsx", part xl/workbook.xml: the part is named and is not in the zip`},
	{name: "a sheet with no relationship", change: rep(book, `r:id="rId1"`, `r:id="rId77"`), wantErr: `part xl/workbook.xml: sheet "Stock": no relationship "rId77"`},
	{name: "a package that names no workbook", change: rep("_rels/.rels", "officeDocument\"", "thumbnail\""), wantErr: "part _rels/.rels: not a workbook: the package names no workbook part"},
}

// What a spreadsheet writer does not write is refused (spec section 11).
var notWritten = []fault{
	{name: "two zip entries of one name", packed: packing{twice: sheet1}, wantErr: `the workbook "made-up.xlsx", part xl/worksheets/sheet1.xml: the zip holds two parts of this name`},
	{name: "a row twice", change: rep(sheet1, `<row r="3"`, `<row r="2"`), wantErr: inSheet + "row 2: the row stands after row 2"},
	{name: "a row out of order", change: rows(`<row r="4"><c r="A4"><v>1</v></c></row><row r="3"><c r="A3"><v>2</v></c></row>`), wantErr: inSheet + "row 3: the row stands after row 4"},
	{name: "a cell twice", change: rep(sheet1, `r="C2"`, `r="B2"`), wantErr: inSheet + "cell B2: the cell stands after B2"},
	{name: "a cell out of order", change: rep(sheet1, `r="B3"`, `r="F3"`), wantErr: inSheet + "cell C3: the cell stands after F3"},
	{name: "a cell whose reference names another row", change: rep(sheet1, `r="B2"`, `r="B9"`), wantErr: inSheet + "cell B2: the cell calls itself B9"},
	{name: "a boolean cell that holds neither", change: rep(sheet1, `t="b"><v>1</v>`, `t="b"><v>2</v>`), wantErr: inSheet + `cell B3: a boolean cell holding "2"`},
	{name: "a boolean cell that holds TRUE in capitals", change: rep(sheet1, `t="b"><v>1</v>`, `t="b"><v>TRUE</v>`), wantErr: inSheet + `cell B3: a boolean cell holding "TRUE"`},
	{name: "a number cell that holds no number", change: rep(sheet1, `<v>12.5</v>`, `<v>12,5</v>`), wantErr: inSheet + `cell B2: a number cell holding "12,5"`},
	{name: "a number cell that holds NaN", change: rep(sheet1, `<v>12.5</v>`, `<v>NaN</v>`), wantErr: inSheet + `cell B2: a number cell holding "NaN"`},
	{name: "a DOCTYPE in the shared strings", change: rep(sst, `<sst`, `<!DOCTYPE x [<!ENTITY a "aaaa">]><sst`), wantErr: inStrings + "after string 0: a DOCTYPE declaration, which is refused"},
	{name: "a DOCTYPE in a sheet", change: rep(sheet1, `<worksheet`, `<!DOCTYPE worksheet><worksheet`), wantErr: inSheet + "before the cells: a DOCTYPE declaration, which is refused"},
	{name: "a DOCTYPE in the workbook part", change: rep(book, `<workbook`, `<!DOCTYPE workbook><workbook`), wantErr: "part xl/workbook.xml: a DOCTYPE declaration, which is refused"},
	{name: "a UTF-16 part", change: set(sst, "\xFF\xFE<\x00s\x00s\x00t\x00/\x00>\x00"), wantErr: inStrings + "after string 0: the part is UTF-16; only UTF-8 is read"},
	{name: "a part that declares another encoding", change: rep(sheet1, `encoding="UTF-8"`, `encoding="ISO-8859-1"`), wantErr: inSheet + `before the cells: the part declares the encoding "ISO-8859-1"; only UTF-8 is read`},
	{name: "the workbook part in another encoding", change: rep(book, `encoding="UTF-8"`, `encoding="windows-1252"`), wantErr: `part xl/workbook.xml: the part declares the encoding "windows-1252"; only UTF-8 is read`},
	{name: "the beta namespace of 2006", change: rep(book, `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`, `xmlns="http://schemas.microsoft.com/office/excel/2006/2"`), wantErr: "neither of the two Open XML namespaces"},
}

func TestEveryFaultFoundInARealFileIsReadOrRefusedAndBothReadingsAgree(t *testing.T) {
	groups := map[string][]fault{
		"the research's four faults":  researchFaults,
		"real writers":                realWriters,
		"nothing is read short":       readShort,
		"a named part is not there":   missingParts,
		"no spreadsheet writer wrote": notWritten,
	}
	n := 0
	for group, faults := range groups {
		for _, c := range faults {
			n++
			t.Run(group+"/"+c.name, func(t *testing.T) {
				p := base()
				if c.change != nil {
					c.change(p)
				}
				got, err := both(t, madeUp, pack(t, p, c.packed), Limits{})
				switch {
				case c.wantErr != "" && err == nil:
					t.Fatalf("read without failing: %s", got)
				case c.wantErr != "" && !strings.Contains(err.Error(), c.wantErr):
					t.Fatalf("failed with\n  %v\nwhich does not say\n  %s", err, c.wantErr)
				case c.wantErr != "" && !strings.HasPrefix(err.Error(), `the workbook "made-up.xlsx"`):
					t.Fatalf("the failure does not begin with the workbook: %v", err)
				case c.wantErr == "" && err != nil:
					t.Fatal(err)
				case c.wantErr == "" && got != c.want:
					t.Fatalf("got  %s\nwant %s", got, c.want)
				}
			})
		}
	}
	t.Logf("%d generated fault workbooks, each read by the tokenizer and through encoding/xml", n)
}
