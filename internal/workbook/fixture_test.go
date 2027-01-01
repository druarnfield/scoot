package workbook

// fixture_test.go: the made-up workbook every test of the reader starts
// from, the zip it is packed into, and the one line a reading of it is
// written as. Every fixture is generated here; none is a real file.

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"hash/crc32"
	"sort"
	"strings"
	"testing"
)

const (
	nsMain = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	nsRels = `xmlns="http://schemas.openxmlformats.org/package/2006/relationships"`
	relOf  = `http://schemas.openxmlformats.org/officeDocument/2006/relationships/`
	head   = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

	sheet1  = "xl/worksheets/sheet1.xml"
	sst     = "xl/sharedStrings.xml"
	styles  = "xl/styles.xml"
	book    = "xl/workbook.xml"
	bookRel = "xl/_rels/workbook.xml.rels"
	madeUp  = "made-up.xlsx"
)

// base is a workbook of one sheet, Stock, that holds a cell of every kind.
func base() map[string]string {
	return map[string]string{
		"_rels/.rels": head + `<Relationships ` + nsRels + `><Relationship Id="rId1" Type="` + relOf + `officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		book:          head + `<workbook ` + nsMain + `><sheets><sheet name="Stock" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		bookRel: head + `<Relationships ` + nsRels + `>` +
			`<Relationship Id="rId1" Type="` + relOf + `worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="` + relOf + `sharedStrings" Target="sharedStrings.xml"/>` +
			`<Relationship Id="rId3" Type="` + relOf + `styles" Target="styles.xml"/></Relationships>`,
		sst:    head + `<sst ` + nsMain + ` count="3" uniqueCount="3"><si><t>Item</t></si><si><t>Bolt</t></si><si><t>Nut</t></si></sst>`,
		styles: head + `<styleSheet ` + nsMain + `><numFmts count="1"><numFmt numFmtId="164" formatCode="dd/mm/yyyy"/></numFmts><cellStyleXfs count="1"><xf numFmtId="9"/></cellStyleXfs><cellXfs count="3"><xf numFmtId="0"/><xf numFmtId="2"/><xf numFmtId="164"/></cellXfs></styleSheet>`,
		sheet1: head + `<worksheet ` + nsMain + `><dimension ref="A1:C3"/><cols><col min="2" max="2" hidden="1"/></cols><sheetData>` +
			`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="inlineStr"><is><t>Qty</t></is></c></row>` +
			`<row r="2"><c r="A2" t="s"><v>1</v></c><c r="B2" s="1"><v>12.5</v></c><c r="C2" s="2"><v>46383</v></c></row>` +
			`<row r="3" hidden="1"><c r="A3" t="s"><v>2</v></c><c r="B3" t="b"><v>1</v></c><c r="C3" t="e"><v>#N/A</v></c><c r="D3"><f>A1</f></c><c r="E3" t="str"><f>""</f><v></v></c></row>` +
			`</sheetData><mergeCells count="1"><mergeCell ref="A5:B6"/></mergeCells></worksheet>`,
	}
}

// baseRead is what a reading of base is written as by read.
const baseRead = `A1=text/General:"Item" B1=text/General:"Qty" | A2=text/General:"Bolt" B2=number/0.00:"12.5" C2=number/dd/mm/yyyy:"46383" | hidden A3=text/General:"Nut" B3=boolean/General:"1" C3=error/General:"#N/A" D3=formula with no saved value/General:"" E3=text/General:"" | hidden columns B-B, merged A5:B6`

// packing says how a fixture's zip differs from one a spreadsheet writer
// makes.
type packing struct {
	store   bool              // no compression
	corrupt string            // change the first letter of "Item" or "Stock" in this part after its checksum is written
	twice   string            // write this part twice
	rename  map[string]string // write a part under another name
	noCRC   string            // write this part with a checksum of nought in the zip's directory
	resize  string            // declare this part by more or fewer bytes than it unpacks to
	by      int
}

// pack makes the zip of a workbook's parts, in the order of their names so
// that a failure can be repeated.
func pack(t testing.TB, parts map[string]string, o packing) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(parts))
	for n := range parts {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		as := n
		if r, ok := o.rename[n]; ok {
			as = r
		}
		times := 1
		if o.twice == n {
			times = 2
		}
		for range times {
			body := []byte(parts[n])
			sum := crc32.ChecksumIEEE(body)
			if o.noCRC == n {
				sum = 0
			}
			if o.corrupt == n {
				at := max(bytes.Index(body, []byte("Item")), bytes.Index(body, []byte("A1")))
				if at < 0 {
					t.Fatalf("the part %s holds nothing the test knows how to change", n)
				}
				body[at] ^= 0x20
			}
			h := &zip.FileHeader{Name: as, Method: zip.Deflate, CRC32: sum, UncompressedSize64: uint64(len(body))}
			if o.resize == n {
				h.UncompressedSize64 = uint64(len(body) + o.by)
			}
			packed := body
			if !o.store {
				packed = deflate(t, body)
			} else {
				h.Method = zip.Store
			}
			h.CompressedSize64 = uint64(len(packed))
			w, err := zw.CreateRaw(h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(packed); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// read opens a workbook held in memory and writes all it holds as one line,
// through the reading given.
func read(file string, data []byte, how reading, lim Limits) (string, error) {
	return readOpened(file, data, how, Options{Limits: lim})
}

// readOpened is read for a workbook opened with options of its own.
func readOpened(file string, data []byte, how reading, o Options) (string, error) {
	b, err := readThrough(file, bytes.NewReader(data), int64(len(data)), o, how)
	if err != nil {
		return "", err
	}
	var sheets []string
	for i, s := range b.Sheets {
		if s.Kind != SheetOfCells {
			sheets = append(sheets, fmt.Sprintf("(%s %q)", s.Kind, s.Name))
			continue
		}
		var sb strings.Builder
		lay, err := b.Rows(context.Background(), i, func(r *Row) error {
			if r.Hidden {
				sb.WriteString("hidden ")
			}
			for _, c := range r.Cells {
				fmt.Fprintf(&sb, "%s=%s/%s:%q ", CellName(r.N, c.Col), c.Kind, c.Format.Code, c.Raw)
			}
			sb.WriteString("| ")
			return nil
		})
		if err != nil {
			return strings.Join(sheets, " ") + sb.String(), err
		}
		var side []string
		for _, h := range lay.HiddenColumns {
			side = append(side, "hidden columns "+ColumnName(h.First)+"-"+ColumnName(h.Last))
		}
		for _, m := range lay.Merged {
			side = append(side, "merged "+m.String())
		}
		if one := strings.TrimSpace(sb.String() + strings.Join(side, ", ")); one != "" {
			sheets = append(sheets, one)
		}
	}
	return strings.Join(sheets, " "), nil
}

// both reads a workbook by the tokenizer and through encoding/xml, and
// fails the test unless the two agree: both refuse it, or both give the same
// cells.
func both(t *testing.T, file string, data []byte, lim Limits) (string, error) {
	t.Helper()
	d1, e1 := read(file, data, tokenizer{}, lim)
	d2, e2 := read(file, data, viaXML{}, lim)
	if (e1 == nil) != (e2 == nil) {
		t.Fatalf("the two readings disagree:\n tokenizer:    %v\n encoding/xml: %v", e1, e2)
	}
	if e1 == nil && d1 != d2 {
		t.Fatalf("the two readings disagree:\n tokenizer:    %s\n encoding/xml: %s", d1, d2)
	}
	return d1, e1
}

func TestAWorkbookGivesEachCellsValueKindNumberFormatAndAddress(t *testing.T) {
	got, err := both(t, madeUp, pack(t, base(), packing{}), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if got != baseRead {
		t.Fatalf("got  %s\nwant %s", got, baseRead)
	}
}
