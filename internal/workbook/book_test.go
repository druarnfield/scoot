package workbook

// book_test.go: what the reader gives of a workbook beside its cells, and
// the files it refuses before it reads a part.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const (
	macroRel = "http://schemas.microsoft.com/office/2006/relationships/xlMacrosheet"
	vbaRel   = "http://schemas.microsoft.com/office/2006/relationships/vbaProject"
)

// ledger is a workbook of five sheets of every kind and state, with what a
// workbook can say beside its cells.
func ledger() map[string]string {
	p := base()
	p[book] = head + `<workbook ` + nsMain + `><workbookPr date1904="1"/><sheets>` +
		`<sheet name="Stock" sheetId="1" r:id="rId1"/>` +
		`<sheet name="Old stock" sheetId="2" state="hidden" r:id="rId4"/>` +
		`<sheet name="Workings" sheetId="3" state="veryHidden" r:id="rId5"/>` +
		`<sheet name="Trend" sheetId="4" r:id="rId6"/>` +
		`<sheet name="Macro1" sheetId="5" r:id="rId7"/>` +
		`</sheets><definedNames>` +
		`<definedName name="Reorder">Stock!$B$2:$B$3</definedName>` +
		`<definedName name="_xlnm.Print_Area" localSheetId="1" hidden="1">'Old stock'!$A$1:$C$9</definedName>` +
		`</definedNames></workbook>`
	rep(bookRel, `</Relationships>`,
		`<Relationship Id="rId4" Type="`+relOf+`worksheet" Target="worksheets/sheet2.xml"/>`+
			`<Relationship Id="rId5" Type="`+relOf+`worksheet" Target="worksheets/sheet3.xml"/>`+
			`<Relationship Id="rId6" Type="`+relOf+`chartsheet" Target="chartsheets/sheet1.xml"/>`+
			`<Relationship Id="rId7" Type="`+macroRel+`" Target="macrosheets/sheet1.xml"/>`+
			`<Relationship Id="rId8" Type="`+vbaRel+`" Target="vbaProject.bin"/></Relationships>`)(p)
	empty := head + `<worksheet ` + nsMain + `><sheetData/></worksheet>`
	p["xl/worksheets/sheet2.xml"], p["xl/worksheets/sheet3.xml"] = empty, empty
	p["xl/chartsheets/sheet1.xml"] = head + `<chartsheet ` + nsMain + `><sheetViews/></chartsheet>`
	p["xl/macrosheets/sheet1.xml"] = head + `<xm:macrosheet xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main"><xm:sheetData><xm:row r="1"><xm:c r="A1"><xm:v>1</xm:v></xm:c></xm:row></xm:sheetData></xm:macrosheet>`
	p["xl/vbaProject.bin"] = "Sub Stocktake()"
	p[tableRels] = head + `<Relationships ` + nsRels + `>` +
		`<Relationship Id="rId1" Type="` + relOf + `table" Target="../tables/table1.xml"/>` +
		`<Relationship Id="rId2" Type="` + relOf + `table" Target="../tables/table2.xml"/></Relationships>`
	p["xl/tables/table1.xml"] = head + `<table ` + nsMain + ` id="1" name="Table_Stock" displayName="StockList" ref="A1:C3" totalsRowCount="1"><tableColumns count="3"><tableColumn id="1" name="Item"/><tableColumn id="2" name="Qty_x000a_on hand"/><tableColumn id="3" name="Counted"/></tableColumns></table>`
	p["xl/tables/table2.xml"] = head + `<table ` + nsMain + ` id="2" name="Table_Bins" displayName="Bins" ref="$E$1:$E$4" headerRowCount="0"><tableColumns count="1"><tableColumn id="1" name="Bin"/></tableColumns></table>`
	return p
}

func TestAWorkbookGivesItsDateSystemSheetsDefinedNamesAndTables(t *testing.T) {
	data := pack(t, ledger(), packing{})
	for name, how := range map[string]reading{"the tokenizer": tokenizer{}, "encoding/xml": viaXML{}} {
		b, err := readThrough("ledger.xlsm", bytes.NewReader(data), int64(len(data)), Options{}, how)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !b.Date1904 {
			t.Errorf("%s: the workbook counts its dates from 1904, and the reader says 1900", name)
		}
		if b.Strict {
			t.Errorf("%s: the reader calls a transitional workbook strict", name)
		}
		type listed struct {
			name   string
			kind   SheetKind
			state  string
			hidden bool
		}
		var got []listed
		for _, s := range b.Sheets {
			got = append(got, listed{s.Name, s.Kind, s.State, s.Hidden()})
		}
		want := []listed{
			{"Stock", SheetOfCells, Visible, false},
			{"Old stock", SheetOfCells, Hidden, true},
			{"Workings", SheetOfCells, VeryHidden, true},
			{"Trend", ChartSheet, Visible, false},
			{"Macro1", MacroSheet, Visible, false},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the sheets are\n  %v\nwant\n  %v", name, got, want)
		}
		wantNames := []DefinedName{
			{Name: "Reorder", Sheet: -1, Refers: "Stock!$B$2:$B$3"},
			{Name: "_xlnm.Print_Area", Sheet: 1, Hidden: true, Refers: "'Old stock'!$A$1:$C$9"},
		}
		if !reflect.DeepEqual(b.Names, wantNames) {
			t.Errorf("%s: the defined names are\n  %+v\nwant\n  %+v", name, b.Names, wantNames)
		}
		wantTables := []Table{
			{Name: "Table_Bins", DisplayName: "Bins", Ref: Range{1, 5, 4, 5}, HeaderRows: 0, TotalsRows: 0, Columns: []string{"Bin"}},
			{Name: "Table_Stock", DisplayName: "StockList", Ref: Range{1, 1, 3, 3}, HeaderRows: 1, TotalsRows: 1, Columns: []string{"Item", "Qty\non hand", "Counted"}},
		}
		if !reflect.DeepEqual(b.Sheets[0].Tables, wantTables) {
			t.Errorf("%s: the tables of Stock are\n  %+v\nwant\n  %+v", name, b.Sheets[0].Tables, wantTables)
		}
		if n := len(b.Sheets[1].Tables); n != 0 {
			t.Errorf("%s: Old stock has %d tables, and the workbook gives it none", name, n)
		}
	}
}

func TestASheetGivesItsMergedCellsAndItsHiddenRowsAndColumns(t *testing.T) {
	p := base()
	rep(sheet1, `<col min="2" max="2" hidden="1"/>`, `<col min="2" max="2" hidden="1"/><col min="3" max="3" width="9"/><col min="7" max="16384" hidden="true"/>`)(p)
	rep(sheet1, `<mergeCell ref="A5:B6"/>`, `<mergeCell ref="A5:B6"/><mergeCell ref="D1:D1"/><mergeCell ref="C7:XFD8"/>`)(p)
	data := pack(t, p, packing{})
	for name, how := range map[string]reading{"the tokenizer": tokenizer{}, "encoding/xml": viaXML{}} {
		b, err := readThrough(madeUp, bytes.NewReader(data), int64(len(data)), Options{}, how)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var hidden []int32
		lay, err := b.Rows(0, func(r *Row) error {
			if r.Hidden {
				hidden = append(hidden, r.N)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(hidden, []int32{3}) {
			t.Errorf("%s: the hidden rows are %v, want row 3 alone", name, hidden)
		}
		want := &Layout{
			HiddenColumns: []Columns{{2, 2}, {7, 16384}},
			Merged:        []Range{{5, 1, 6, 2}, {1, 4, 1, 4}, {7, 3, 8, 16384}},
		}
		if !reflect.DeepEqual(lay, want) {
			t.Errorf("%s: the layout is\n  %+v\nwant\n  %+v", name, lay, want)
		}
	}
}

func TestAChartSheetOrMacroSheetIsListedWithItsKindAndHoldsNoCells(t *testing.T) {
	data := pack(t, ledger(), packing{})
	b, err := Read("ledger.xlsm", bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for sheet, want := range map[int]string{
		3: `the workbook "ledger.xlsm", sheet "Trend" (part xl/chartsheets/sheet1.xml): it is a chart sheet, which holds no cells to read`,
		4: `the workbook "ledger.xlsm", sheet "Macro1" (part xl/macrosheets/sheet1.xml): it is a macro sheet, which holds no cells to read`,
	} {
		_, err := b.Rows(sheet, func(*Row) error {
			t.Errorf("sheet %d handed over a row", sheet)
			return nil
		})
		if err == nil || err.Error() != want {
			t.Errorf("reading sheet %d failed with\n  %v\nwant\n  %s", sheet, err, want)
		}
		if _, err := b.Layout(sheet); err == nil || err.Error() != want {
			t.Errorf("the layout of sheet %d failed with\n  %v\nwant\n  %s", sheet, err, want)
		}
	}
}

// The macros' part is damaged here in a way that fails any read of it: its
// bytes do not match its checksum. The workbook reads all the same.
func TestAnXLSMIsReadAndItsMacrosAreNeverOpened(t *testing.T) {
	p := ledger()
	p["xl/vbaProject.bin"] = "Item: Sub Stocktake()"
	data := pack(t, p, packing{corrupt: "xl/vbaProject.bin"})
	got, err := both(t, "ledger.xlsm", data, Limits{})
	if err != nil {
		t.Fatalf("a workbook whose macros are damaged did not read: %v", err)
	}
	if want := baseRead + ` (chart sheet "Trend") (macro sheet "Macro1")`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestStrictOpenXMLIsRead(t *testing.T) {
	p := ledger()
	for k, v := range p {
		v = strings.ReplaceAll(v, "http://schemas.openxmlformats.org/spreadsheetml/2006/main", "http://purl.oclc.org/ooxml/spreadsheetml/main")
		p[k] = strings.ReplaceAll(v, "http://schemas.openxmlformats.org/officeDocument/2006/relationships", "http://purl.oclc.org/ooxml/officeDocument/relationships")
	}
	data := pack(t, p, packing{})
	b, err := Read("strict.xlsx", bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !b.Strict {
		t.Error("the reader does not call a strict workbook strict")
	}
	if len(b.Sheets) != 5 || b.Sheets[3].Kind != ChartSheet || len(b.Sheets[0].Tables) != 2 {
		t.Errorf("a strict workbook's sheets and tables were not found through its relationships: %+v", b.Sheets)
	}
	got, err := both(t, "strict.xlsx", data, Limits{})
	if want := baseRead + ` (chart sheet "Trend") (macro sheet "Macro1")`; err != nil || got != want {
		t.Errorf("got  %s, %v\nwant %s", got, err, want)
	}
}

// The four sentences of a file that is no workbook, the encrypted workbook,
// and the two formats refused by name (spec section 11).
func TestAFileThatIsNoWorkbookIsToldApartByItsFirstBytes(t *testing.T) {
	whole := pack(t, base(), packing{})
	for _, c := range []struct {
		name, file string
		body       []byte
		is         error
		want       string
	}{
		{"an empty file", "empty.xlsx", nil, ErrNotWorkbook,
			`the workbook "empty.xlsx": not a workbook: the file is empty`},
		{"a web page", "page.xlsx", []byte("\xEF\xBB\xBF\n<!DOCTYPE html>\n<html><body>Stock count</body></html>"), ErrNotWorkbook,
			`the workbook "page.xlsx": not a workbook: it begins as a web page does`},
		{"an owner file", "~$stock.xlsx", []byte("\x05Made Up                                               "), ErrNotWorkbook,
			`the workbook "~$stock.xlsx": not a workbook: it does not begin as a zip file does`},
		{"a zip cut short", "cut.xlsx", whole[:len(whole)/2], ErrNotWorkbook,
			`the workbook "cut.xlsx": not a workbook: the zip has no directory, so the file is cut short`},
		{"a compound file that is no more than its first bytes", "locked.xlsx", []byte(cfbMagic + strings.Repeat("\x00", 600)), ErrDamaged,
			`the workbook "locked.xlsx": the encrypted workbook is damaged, in the compound file's header: it gives version 0 with sector shift 0, and only 3 with 9 and 4 with 12 exist`},
		{"an .xls workbook", "stock.XLS", []byte(cfbMagic + strings.Repeat("\x00", 600)), ErrNotWorkbook,
			`the workbook "stock.XLS": not a workbook scoot reads: it is an .xls workbook, and only .xlsx and .xlsm are read`},
		{"an .xlsb workbook", "stock.xlsb", whole, ErrNotWorkbook,
			`the workbook "stock.xlsb": not a workbook scoot reads: it is an .xlsb workbook, and only .xlsx and .xlsm are read`},
	} {
		for _, onDisk := range []bool{false, true} {
			var err error
			if onDisk {
				file := filepath.Join(t.TempDir(), c.file)
				if err := os.WriteFile(file, c.body, 0o600); err != nil {
					t.Fatal(err)
				}
				_, err = Open(file, Options{})
				if err != nil {
					// The message quotes the path, which doubles a Windows
					// path's backslashes: the quoted path is what is replaced.
					err = errors.New(strings.Replace(err.Error(), strconv.Quote(file), strconv.Quote(c.file), 1) + fmt.Sprintf(" [is: %t]", errors.Is(err, c.is)))
				}
			} else {
				_, err = Read(c.file, bytes.NewReader(c.body), int64(len(c.body)), Options{})
				if err != nil {
					err = errors.New(err.Error() + fmt.Sprintf(" [is: %t]", errors.Is(err, c.is)))
				}
			}
			if want := c.want + " [is: true]"; err == nil || err.Error() != want {
				t.Errorf("%s (from disk: %t) failed with\n  %v\nwant\n  %s", c.name, onDisk, err, want)
			}
		}
	}
}

func TestAnXLSBUnderAnotherNameFailsByName(t *testing.T) {
	p := base()
	rep("_rels/.rels", "xl/workbook.xml", "xl/workbook.bin")(p)
	p["xl/workbook.bin"] = "\x83\x01\x00"
	data := pack(t, p, packing{})
	_, err := Read(madeUp, bytes.NewReader(data), int64(len(data)), Options{})
	want := `the workbook "made-up.xlsx", part xl/workbook.bin: not a workbook scoot reads: it is an .xlsb workbook under another name, and only .xlsx and .xlsm are read`
	if err == nil || err.Error() != want {
		t.Errorf("failed with\n  %v\nwant\n  %s", err, want)
	}
}

func TestAWorkbookOnDiskIsReadAsOneInMemoryIs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "stock.xlsx")
	if err := os.WriteFile(file, pack(t, base(), packing{}), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := Open(file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	cells := 0
	if _, err := b.Rows(0, func(r *Row) error { cells += len(r.Cells); return nil }); err != nil {
		t.Fatal(err)
	}
	if cells != 10 {
		t.Errorf("read %d cells from the file, want 10", cells)
	}
	if err := b.Close(); err != nil {
		t.Errorf("closing: %v", err)
	}
	if _, err := Open(filepath.Join(t.TempDir(), "none.xlsx"), Options{}); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file that is not there failed with %v, want one that says it does not exist", err)
	}
}

// A failure of the function the rows are handed to is the caller's own: it
// comes back as it is, and the pass stops.
func TestAFailureOfTheRowFunctionStopsThePassAndComesBackAsItIs(t *testing.T) {
	data := pack(t, base(), packing{})
	b, err := Read(madeUp, bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("the extract table is full")
	seen := 0
	_, err = b.Rows(0, func(*Row) error { seen++; return stop })
	if err != stop || seen != 1 {
		t.Errorf("got %v after %d rows, want the function's own failure after 1", err, seen)
	}
}
