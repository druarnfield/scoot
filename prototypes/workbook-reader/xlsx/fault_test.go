// PROTOTYPE for issue #381. Throwaway code, not product code.

package xlsx

// fault_test.go: a small made-up workbook for every fault found in a real
// file or named by the research, each read by the tokenizer and through
// encoding/xml. The two must agree: both refuse, or both give the same cells.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	nsMain = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	head   = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

func base() map[string]string {
	return map[string]string{
		"_rels/.rels":     head + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml": head + `<workbook ` + nsMain + `><sheets><sheet name="Stock" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": head + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>` +
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`,
		"xl/sharedStrings.xml": head + `<sst ` + nsMain + ` count="3" uniqueCount="3"><si><t>Item</t></si><si><t>Bolt</t></si><si><t>Nut</t></si></sst>`,
		"xl/styles.xml":        head + `<styleSheet ` + nsMain + `><numFmts count="1"><numFmt numFmtId="164" formatCode="dd/mm/yyyy"/></numFmts><cellStyleXfs count="1"><xf numFmtId="9"/></cellStyleXfs><cellXfs count="3"><xf numFmtId="0"/><xf numFmtId="2"/><xf numFmtId="164"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml": head + `<worksheet ` + nsMain + `><dimension ref="A1:C3"/><cols><col min="2" max="2" hidden="1"/></cols><sheetData>` +
			`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="inlineStr"><is><t>Qty</t></is></c></row>` +
			`<row r="2"><c r="A2" t="s"><v>1</v></c><c r="B2" s="1"><v>12.5</v></c><c r="C2" s="2"><v>46383</v></c></row>` +
			`<row r="3" hidden="1"><c r="A3" t="s"><v>2</v></c><c r="B3" t="b"><v>1</v></c><c r="C3" t="e"><v>#N/A</v></c><c r="D3"><f>A1</f></c><c r="E3" t="str"><f>""</f><v></v></c></row>` +
			`</sheetData><mergeCells count="1"><mergeCell ref="A5:B6"/></mergeCells></worksheet>`,
	}
}

const sheet = "xl/worksheets/sheet1.xml"

const baseDump = `A1=text/General:"Item" B1=text/General:"Qty" | A2=text/General:"Bolt" B2=number/0.00:"12.5" C2=number/dd/mm/yyyy:"46383" | hidden A3=text/General:"Nut" B3=boolean/General:"1" C3=error/General:"#N/A" D3=formula-no-value/General:"" E3=text/General:"" | hiddencols[2-2] merges[5,1-6,2]`

type zopt struct {
	store   bool              // no compression
	corrupt string            // flip a byte of this part's data after writing
	twice   string            // write this part twice
	rename  map[string]string // write a part under another name
}

func mkzip(t testing.TB, parts map[string]string, o zopt) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(parts))
	for n := range parts {
		names = append(names, n)
	}
	// a fixed order, so a failure can be repeated
	for i := range names {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}
	offsets := map[string]int{}
	for _, n := range names {
		as := n
		if r, ok := o.rename[n]; ok {
			as = r
		}
		for range 1 + b2i(o.twice == n) {
			m := zip.Deflate
			if o.store {
				m = zip.Store
			}
			w, err := zw.CreateHeader(&zip.FileHeader{Name: as, Method: m})
			if err != nil {
				t.Fatal(err)
			}
			zw.Flush()
			offsets[n] = buf.Len()
			w.Write([]byte(parts[n]))
		}
	}
	zw.Close()
	b := buf.Bytes()
	if o.corrupt != "" {
		// the data starts after the local header, whose length is 30 + name
		at := offsets[o.corrupt] + len(parts[o.corrupt])/2
		b[at] ^= 0x20
	}
	p := filepath.Join(t.TempDir(), "made-up.xlsx")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func readAll(p string, viaXML bool, lim Limits) (string, error) {
	b, err := Open(p, Options{ViaXML: viaXML, Limits: lim})
	if err != nil {
		return "", err
	}
	defer b.Close()
	var sb strings.Builder
	for i, s := range b.Sheets {
		if s.Kind != Worksheet {
			fmt.Fprintf(&sb, "(%s %q) ", s.Kind, s.Name)
			continue
		}
		lay, err := b.ReadSheet(i, func(r *Row) error {
			if r.Hidden {
				sb.WriteString("hidden ")
			}
			for _, c := range r.Cells {
				fmt.Fprintf(&sb, "%s=%s/%s:%q ", CellName(r.N, c.Col), c.Kind, b.Format(c.Style), c.Raw)
			}
			sb.WriteString("| ")
			return nil
		})
		if err != nil {
			return sb.String(), err
		}
		for _, h := range lay.HiddenCols {
			fmt.Fprintf(&sb, "hiddencols[%d-%d] ", h[0], h[1])
		}
		for _, m := range lay.Merges {
			fmt.Fprintf(&sb, "merges[%d,%d-%d,%d] ", m.Row1, m.Col1, m.Row2, m.Col2)
		}
	}
	return strings.TrimSpace(sb.String()), nil
}

// both reads a workbook both ways and fails the test if they disagree.
func both(t *testing.T, p string, lim Limits) (string, error) {
	t.Helper()
	d1, e1 := readAll(p, false, lim)
	d2, e2 := readAll(p, true, lim)
	if (e1 == nil) != (e2 == nil) {
		t.Fatalf("the two readings disagree:\n tokenizer:    %v\n encoding/xml: %v", e1, e2)
	}
	if e1 == nil && d1 != d2 {
		t.Fatalf("the two readings disagree:\n tokenizer:    %s\n encoding/xml: %s", d1, d2)
	}
	return d1, e1
}

func TestBase(t *testing.T) {
	d, err := both(t, mkzip(t, base(), zopt{}), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if d != baseDump {
		t.Fatalf("got  %s\nwant %s", d, baseDump)
	}
}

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

func rows(body string) func(map[string]string) {
	return set(sheet, head+`<worksheet `+nsMain+`><sheetData>`+body+`</sheetData></worksheet>`)
}

const sst = "xl/sharedStrings.xml"

// Each case changes the base workbook. wantErr is a piece of the failure the
// tokenizer must give; with wantErr empty the read must succeed and, if want
// is set, give exactly that.
var cases = []struct {
	name    string
	change  func(map[string]string)
	opt     zopt
	wantErr string
	want    string
}{
	// the four faults of the rough reader
	{name: "an empty <si/> is a string", change: rep(sst, `<si><t>Bolt</t></si>`, `<si/>`),
		want: strings.Replace(baseDump, `"Bolt"`, `""`, 1)},
	{name: "shared strings cut between entries", change: rep(sst, `<si><t>Nut</t></si></sst>`, ``), wantErr: "ends before </sst>"},
	{name: "a hostile uniqueCount", change: rep(sst, `uniqueCount="3"`, `uniqueCount="-1" count="99999999999999999999"`), want: baseDump},
	{name: "a column reference of 40 letters", change: rep(sheet, `r="B2"`, `r="`+strings.Repeat("Z", 40)+`2"`), wantErr: "cell reference"},

	// what the real files showed
	{name: "CR LF in text is one LF", change: rep(sst, `Bolt`, "Bo\r\nlt\rx"), want: strings.Replace(baseDump, `"Bolt"`, `"Bo\nlt\nx"`, 1)},
	{name: "a character number for CR stays CR", change: rep(sst, `Bolt`, "Bo&#13;&#10;lt"), want: strings.Replace(baseDump, `"Bolt"`, `"Bo\r\nlt"`, 1)},
	{name: "_x000D_ is decoded", change: rep(sst, `Bolt`, "Bo_x000D__x000A_lt_x005F_x0041_"), want: strings.Replace(baseDump, `"Bolt"`, `"Bo\r\nlt_x0041_"`, 1)},
	{name: "a surrogate pair written as two escapes", change: rep(sst, `Bolt`, "_xD83D__xDE00_"), want: strings.Replace(baseDump, `"Bolt"`, `"😀"`, 1)},
	{name: "_x000D_ in a formula's saved text", change: rep(sheet, `<c r="E3" t="str"><f>""</f><v></v></c>`, `<c r="E3" t="str"><f>X</f><v>a_x000D_b</v></c>`),
		want: strings.Replace(baseDump, `E3=text/General:""`, `E3=text/General:"a\rb"`, 1)},
	{name: "a formula's text result that was never saved", change: rep(sheet, `<c r="E3" t="str"><f>""</f><v></v></c>`, `<c r="E3" t="str"><f>X</f></c>`),
		want: strings.Replace(baseDump, `E3=text/General:""`, `E3=formula-no-value/General:""`, 1)},
	{name: "an empty sheet as Excel writes it", change: set(sheet, head+`<worksheet `+nsMain+`><sheetData/></worksheet>`), want: ""},
	{name: "a space after a shared string's number", change: rep(sheet, `<v>1</v>`, "<v>1 </v>"), want: baseDump},
	{name: "CDATA", change: rep(sst, `<t>Bolt</t>`, `<t><![CDATA[Bo<lt]]></t>`), want: strings.Replace(baseDump, `"Bolt"`, `"Bo<lt"`, 1)},
	{name: "an inline string with a stray value beside it", change: rep(sheet, `<is><t>Qty</t></is>`, `<is><t>Qty</t></is><v>9</v>`), want: baseDump},
	{name: "rich text, with a phonetic run left out", change: rep(sst, `<si><t>Bolt</t></si>`, `<si><r><rPr><b/></rPr><t>Bo</t></r><r><t xml:space="preserve">lt</t></r><rPh sb="0" eb="1"><t>ボルト</t></rPh><phoneticPr fontId="1"/></si>`), want: baseDump},
	{name: "a rich inline string", change: rep(sheet, `<is><t>Qty</t></is>`, `<is><r><t>Q</t></r><r><t>ty</t></r><rPh sb="0" eb="1"><t>x</t></rPh></is>`), want: baseDump},
	{name: "a prefix on every element", change: func(p map[string]string) {
		s := p[sheet]
		s = strings.ReplaceAll(s, "</", "</x:")
		for _, n := range []string{"worksheet", "dimension", "cols", "col ", "sheetData", "row", "c ", "v>", "is>", "t>", "f>", "mergeCells", "mergeCell "} {
			s = strings.ReplaceAll(s, "<"+n, "<x:"+n)
		}
		p[sheet] = strings.Replace(s, `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`, `xmlns:x="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`, 1)
	}, want: baseDump},
	{name: "rows and cells with no reference", change: rows(`<row><c t="s"><v>0</v></c><c><v>1</v></c></row><row><c><v>2</v></c></row><row r="7"><c><v>3</v></c><c r="D7"><v>4</v></c><c><v>5</v></c></row>`),
		want: `A1=text/General:"Item" B1=number/General:"1" | A2=number/General:"2" | A7=number/General:"3" D7=number/General:"4" E7=number/General:"5" |`},
	{name: "a styled cell that holds nothing is not there", change: rows(`<row r="1"><c r="A1" s="1"/><c r="B1" s="1"></c><c r="C1"><v>1</v></c><c r="D1" t="s"><v></v></c></row><row r="2"><c r="A2" s="2"/></row>`),
		want: `C1=number/General:"1" |`},
	{name: "the workbook part under another name and case", change: func(p map[string]string) {
		p["_rels/.rels"] = strings.Replace(p["_rels/.rels"], "xl/workbook.xml", "/XL/Book.xml", 1)
		p["xl/Book.xml"] = p["xl/workbook.xml"]
		p["xl/_rels/Book.xml.rels"] = p["xl/_rels/workbook.xml.rels"]
		delete(p, "xl/workbook.xml")
		delete(p, "xl/_rels/workbook.xml.rels")
	}, want: baseDump},
	{name: "strict Open XML, with a cell of type date", change: func(p map[string]string) {
		for k, v := range p {
			v = strings.ReplaceAll(v, "http://schemas.openxmlformats.org/spreadsheetml/2006/main", "http://purl.oclc.org/ooxml/spreadsheetml/main")
			p[k] = strings.ReplaceAll(v, "http://schemas.openxmlformats.org/officeDocument/2006/relationships", "http://purl.oclc.org/ooxml/officeDocument/relationships")
		}
		rep(sheet, `<c r="C2" s="2"><v>46383</v></c>`, `<c r="C2" s="2" t="d"><v>2026-12-27T00:00:00Z</v></c>`)(p)
	}, want: strings.Replace(baseDump, `C2=number/dd/mm/yyyy:"46383"`, `C2=isodate/dd/mm/yyyy:"2026-12-27T00:00:00Z"`, 1)},
	{name: "a chart sheet is listed and not read", change: func(p map[string]string) {
		rep("xl/workbook.xml", `</sheets>`, `<sheet name="Chart" sheetId="2" r:id="rId9"/></sheets>`)(p)
		rep("xl/_rels/workbook.xml.rels", `</Relationships>`, `<Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chartsheet" Target="chartsheets/sheet1.xml"/></Relationships>`)(p)
		p["xl/chartsheets/sheet1.xml"] = head + `<chartsheet ` + nsMain + `><sheetViews/></chartsheet>`
	}, want: baseDump + ` (chartsheet "Chart")`},
	{name: "a comment that holds a cell", change: rep(sheet, `<row r="2">`, `<!-- <row r="2"><c r="A2"><v>666</v></c></row> --><row r="2">`), want: baseDump},
	{name: "the 1904 date system only from the workbook's own element", change: rep("xl/workbook.xml", `<sheets>`, `<extLst><ext><x15:workbookPr xmlns:x15="urn:made-up" date1904="1"/></ext></extLst><sheets>`), want: baseDump},
	{name: "styles inside an AlternateContent's Fallback", change: rep("xl/styles.xml", `<xf numFmtId="0"/><xf numFmtId="2"/>`,
		`<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="zz"><xf numFmtId="9"/><xf numFmtId="9"/><xf numFmtId="9"/></mc:Choice><mc:Fallback><xf numFmtId="0"/><xf numFmtId="2"/></mc:Fallback></mc:AlternateContent>`), want: baseDump},
	{name: "a drawing's row and col outside the cells", change: rep(sheet, `<mergeCells`, `<controls><control><controlPr><anchor><from><xdr:col xmlns:xdr="urn:x">1</xdr:col><xdr:row xmlns:xdr="urn:x">2</xdr:row></from></anchor></controlPr></control></controls><mergeCells`), want: baseDump},
	{name: "a byte-order mark", change: func(p map[string]string) { p[sheet] = "\xEF\xBB\xBF" + p[sheet]; p[sst] = "\xEF\xBB\xBF" + p[sst] }, want: baseDump},
	{name: "numbers in every spelling", change: rows(`<row r="1"><c r="A1"><v>-1.5E-7</v></c><c r="B1"><v>+3</v></c><c r="C1"><v>.5</v></c><c r="D1"><v>106.82999999999998</v></c><c r="E1"><v> 7 </v></c></row>`),
		want: `A1=number/General:"-1.5E-7" B1=number/General:"+3" C1=number/General:".5" D1=number/General:"106.82999999999998" E1=number/General:"7" |`},
	{name: "a boolean spelled out", change: rep(sheet, `t="b"><v>1</v>`, `t="b"><v>true</v>`), want: baseDump},
	{name: "a workbook with no styles part", change: func(p map[string]string) {
		delete(p, "xl/styles.xml")
		rep("xl/_rels/workbook.xml.rels", `<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, ``)(p)
	}, want: strings.NewReplacer("0.00", "General", "dd/mm/yyyy", "General").Replace(baseDump)},
	{name: "an entity in a sheet's name and in text", change: func(p map[string]string) {
		rep("xl/workbook.xml", `name="Stock"`, `name="Stock &amp; &#x41;"`)(p)
		rep(sst, "Bolt", "B&lt;o&gt;l&quot;t&apos;&amp;")(p)
	}, want: strings.Replace(baseDump, `"Bolt"`, `"B<o>l\"t'&"`, 1)},

	// nothing is read short and nothing is skipped (ADR 0027)
	{name: "a part whose checksum does not match", opt: zopt{store: true, corrupt: sheet}, wantErr: "checksum"},
	{name: "a sheet that ends after a whole row", change: func(p map[string]string) { p[sheet] = p[sheet][:strings.Index(p[sheet], `<row r="3"`)] }, wantErr: "ends before </sheetData>"},
	{name: "a sheet that ends after its cells", change: func(p map[string]string) { p[sheet] = p[sheet][:strings.Index(p[sheet], `<mergeCells`)] }, wantErr: "ends before </worksheet>"},
	{name: "a cell whose style will not parse", change: rep(sheet, `s="1"`, `s=""`), wantErr: `cell B2: a style of ""`},
	{name: "a cell whose attributes will not parse", change: rep(sheet, `r="B2" s="1"`, `r="B2" s=1`), wantErr: "attributes will not parse"},
	{name: "a cell of an unknown type", change: rep(sheet, `t="b"`, `t="zz"`), wantErr: `cell B3: a cell type of "zz"`},
	{name: "a shared string past the end of the table", change: rep(sheet, `<v>2</v>`, `<v>3</v>`), wantErr: "cell A3: shared string 3, where the workbook has 3"},
	{name: "a shared string that is not a number", change: rep(sheet, `<v>2</v>`, `<v>two</v>`), wantErr: `cell A3: a shared string numbered "two"`},
	{name: "a negative shared string", change: rep(sheet, `<v>2</v>`, `<v>-1</v>`), wantErr: "cell A3: a shared string numbered"},
	{name: "a style past the end of the styles", change: rep(sheet, `s="2"`, `s="3"`), wantErr: "cell C2: style 3, where the workbook has 3"},
	{name: "a number cell that holds no number", change: rep(sheet, `<v>12.5</v>`, `<v>12,5</v>`), wantErr: `cell B2: a number cell holding "12,5"`},
	{name: "a number cell that holds NaN", change: rep(sheet, `<v>12.5</v>`, `<v>NaN</v>`), wantErr: `cell B2: a number cell holding "NaN"`},
	{name: "a boolean cell that holds neither", change: rep(sheet, `t="b"><v>1</v>`, `t="b"><v>2</v>`), wantErr: `cell B3: a boolean cell holding "2"`},
	{name: "the same cell twice", change: rep(sheet, `r="C2"`, `r="B2"`), wantErr: "cell B2: the cell stands after B2"},
	{name: "cells out of order", change: rep(sheet, `r="B3"`, `r="F3"`), wantErr: "cell C3: the cell stands after F3"},
	{name: "the same row twice", change: rep(sheet, `<row r="3"`, `<row r="2"`), wantErr: "row 2 stands after row 2"},
	{name: "a cell that names another row", change: rep(sheet, `r="B2"`, `r="B9"`), wantErr: "a cell that calls itself B9"},
	{name: "row nought", change: rep(sheet, `<row r="1">`, `<row r="0">`), wantErr: `a row numbered "0"`},
	{name: "a row past the last", change: rep(sheet, `<row r="3"`, `<row r="1048577"`), wantErr: "a row numbered"},
	{name: "a column past XFD", change: rep(sheet, `r="C3"`, `r="XFE3"`), wantErr: "cell reference"},
	{name: "a cell with two values", change: rep(sheet, `<v>12.5</v>`, `<v>12.5</v><v>13</v>`), wantErr: "cell B2: a cell with two values"},
	{name: "a merged block that is no range", change: rep(sheet, `ref="A5:B6"`, `ref="B6:A5"`), wantErr: "merged cell"},
	{name: "no sheetData", change: set(sheet, head+`<worksheet `+nsMain+`></worksheet>`), wantErr: "no <sheetData>"},
	{name: "a sheet whose part is missing", change: func(p map[string]string) { delete(p, sheet) }, wantErr: "the part is not in the zip"},
	{name: "a sheet with no relationship", change: rep("xl/workbook.xml", `r:id="rId1"`, `r:id="rId77"`), wantErr: `no relationship "rId77"`},
	{name: "two parts of one name", opt: zopt{twice: sheet}, wantErr: "two parts named"},
	{name: "a DOCTYPE", change: rep(sst, `<sst`, `<!DOCTYPE x [<!ENTITY a "aaaa">]><sst`), wantErr: "DOCTYPE"},
	{name: "an entity that is not one of XML's", change: rep(sst, "Bolt", "B&nbsp;olt"), wantErr: "entity"},
	{name: "text that is not UTF-8", change: rep(sst, "Bolt", "B\xff\xfeolt"), wantErr: "not UTF-8"},
	{name: "a UTF-16 part", change: func(p map[string]string) { p[sst] = "\xFF\xFE<\x00s\x00s\x00t\x00/\x00>\x00" }, wantErr: "UTF-16"},
	{name: "the beta namespace of 2006", change: rep("xl/workbook.xml", `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`, `xmlns="http://schemas.microsoft.com/office/excel/2006/2"`), wantErr: "neither of the two Open XML namespaces"},
	{name: "a package that names no workbook", change: rep("_rels/.rels", "officeDocument\"", "thumbnail\""), wantErr: "names no workbook part"},
	{name: "a table whose range is no range", change: func(p map[string]string) {
		p["xl/worksheets/_rels/sheet1.xml.rels"] = head + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/table" Target="../tables/table1.xml"/></Relationships>`
		p["xl/tables/table1.xml"] = head + `<table ` + nsMain + ` id="1" name="Stock" displayName="Stock" ref="#REF!"><tableColumns count="1"><tableColumn id="1" name="Item"/></tableColumns></table>`
	}, wantErr: "the table's ref"},
}

func TestFaults(t *testing.T) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := base()
			if c.change != nil {
				c.change(p)
			}
			d, err := both(t, mkzip(t, p, c.opt), Limits{})
			switch {
			case c.wantErr != "" && err == nil:
				t.Fatalf("read without failing: %s", d)
			case c.wantErr != "" && !strings.Contains(err.Error(), c.wantErr):
				t.Fatalf("failed with %q, which does not say %q", err, c.wantErr)
			case c.wantErr != "" && !strings.Contains(err.Error(), `workbook "`):
				t.Fatalf("the failure does not name the workbook: %v", err)
			case c.wantErr == "" && err != nil:
				t.Fatal(err)
			case c.wantErr == "" && d != c.want:
				t.Fatalf("got  %s\nwant %s", d, c.want)
			}
		})
	}
}

func TestLimits(t *testing.T) {
	p := mkzip(t, base(), zopt{})
	_, err := both(t, p, Limits{SheetBytes: 100, StringsBytes: 1 << 20, OtherBytes: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "over the limit of 100") {
		t.Fatalf("a sheet over the limit: %v", err)
	}
	_, err = both(t, p, Limits{SheetBytes: 1 << 20, StringsBytes: 100, OtherBytes: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "the shared strings would unpack to") {
		t.Fatalf("shared strings over the limit: %v", err)
	}
	// 64 MB of spaces makes a workbook of a few kilobytes: the size of the
	// file says nothing, the declared size of the part does.
	big := base()
	big[sheet] = strings.Replace(big[sheet], "<sheetData>", "<sheetData>"+strings.Repeat(" ", 64<<20), 1)
	bp := mkzip(t, big, zopt{})
	if st, _ := os.Stat(bp); st.Size() > 1<<20 {
		t.Fatalf("the bomb is %d bytes", st.Size())
	}
	if _, err = both(t, bp, Limits{SheetBytes: 32 << 20, StringsBytes: 1 << 20, OtherBytes: 1 << 20}); err == nil || !strings.Contains(err.Error(), "over the limit") {
		t.Fatalf("a bomb: %v", err)
	}
}

func TestNotWorkbooks(t *testing.T) {
	dir := t.TempDir()
	for name, c := range map[string]struct{ body, want string }{
		"empty.xlsx":  {"", "the file is empty"},
		"page.xlsx":   {"<!DOCTYPE html>\n<html><body>Stock count</body></html>", "begins as a web page"},
		"lock.xlsx":   {"\x05Made Up                                               ", "does not begin as a zip file"},
		"locked.xlsx": {cfbMagic + strings.Repeat("\x00", 600), "encrypted"},
	} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(c.body), 0o600)
		_, err := Open(p, Options{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, which does not say %q", name, err, c.want)
		}
	}
}

// TestCutAnywhere cuts the sheet's XML at every byte, with the zip itself
// left whole and its checksum right, as a writer that stopped would leave
// it. Every cut must fail; none may give fewer rows and no error.
func TestCutAnywhere(t *testing.T) {
	whole := base()[sheet]
	for _, part := range []string{sheet, sst} {
		whole = base()[part]
		for n := 0; n < len(whole); n++ {
			p := base()
			p[part] = whole[:n]
			path := mkzip(t, p, zopt{})
			for _, viaXML := range []bool{false, true} {
				if d, err := readAll(path, viaXML, Limits{}); err == nil {
					t.Fatalf("%s cut at byte %d of %d read without failing (encoding/xml %v): %s", part, n, len(whole), viaXML, d)
				}
			}
		}
	}
}

// TestCutZip cuts the file itself at every 7th byte, as a copy still under
// way would look.
func TestCutZip(t *testing.T) {
	b, _ := os.ReadFile(mkzip(t, base(), zopt{}))
	p := filepath.Join(t.TempDir(), "cut.xlsx")
	for n := 0; n < len(b); n += 7 {
		os.WriteFile(p, b[:n], 0o600)
		if d, err := readAll(p, false, Limits{}); err == nil {
			t.Fatalf("the file cut at byte %d of %d read without failing: %s", n, len(b), d)
		}
	}
}

func TestMutations(t *testing.T) {
	// Change one byte of the sheet or the shared strings at random, with the
	// checksum made right again. The two readings must never give different
	// cells. Where one refuses and the other reads, that is counted: the
	// tokenizer is allowed to be laxer than encoding/xml about XML it does
	// not need, but the count is reported.
	rng := rand.New(rand.NewSource(381))
	laxTok, laxXML, refused, read := 0, 0, 0, 0
	samples := []string{}
	n := 4000
	if testing.Short() {
		n = 400
	}
	for i := 0; i < n; i++ {
		p := base()
		part := sheet
		if i%3 == 0 {
			part = sst
		}
		b := []byte(p[part])
		for range 1 + rng.Intn(2) {
			at := rng.Intn(len(b))
			switch rng.Intn(4) {
			case 0:
				b[at] = byte(rng.Intn(256))
			case 1:
				b[at] = `<>/"= &;`[rng.Intn(8)]
			case 2:
				b = append(b[:at], b[at+1:]...)
			case 3:
				b = append(b[:at], append([]byte{b[rng.Intn(len(b))]}, b[at:]...)...)
			}
		}
		p[part] = string(b)
		path := mkzip(t, p, zopt{})
		d1, e1 := readAll(path, false, Limits{})
		d2, e2 := readAll(path, true, Limits{})
		switch {
		case e1 != nil && e2 != nil:
			refused++
		case e1 == nil && e2 == nil:
			read++
			if d1 != d2 {
				t.Fatalf("mutation %d of %s: different cells\n tokenizer:    %s\n encoding/xml: %s\n%s", i, part, d1, d2, b)
			}
		case e1 == nil:
			laxTok++
			if len(samples) < 12 {
				samples = append(samples, fmt.Sprintf("%v", e2))
			}
		default:
			laxXML++
			if len(samples) < 12 {
				samples = append(samples, fmt.Sprintf("tokenizer only: %v", e1))
			}
		}
	}
	t.Logf("%d mutations: %d refused by both, %d read the same by both, %d read by the tokenizer alone, %d read by encoding/xml alone", n, refused, read, laxTok, laxXML)
	for _, s := range samples {
		t.Log("  ", s)
	}
}
