package local_test

// scoot preview for a workbook (file sources spec #394, section 22; issue
// #416), at the engine interface. No test here has a database: a preview
// needs the source and reads no environment. Every workbook is generated
// here, under made-up names. The generated messy workbooks are previewed,
// and run, in messy_workbooks_test.go.

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// sheetRowLines are a previewed sheet's rows, each as rows what [rule] text,
// then its values as column: cell stored > became, or its cells.
func sheetRowLines(sheet engine.PreviewSheet) (out []string) {
	for _, row := range sheet.Rows {
		line := fmt.Sprint(row.Row)
		if row.Last != row.Row {
			line += fmt.Sprintf("-%d", row.Last)
		}
		line += " " + row.What
		if row.Hidden {
			line += " (hidden)"
		}
		if row.Rule != "" {
			line += " [" + row.Rule + "]"
		}
		if row.Text != "" {
			line += " " + row.Text
		}
		for _, v := range row.Values {
			line += " | " + v.Column + ": "
			if v.Cell == nil {
				line += "-"
			} else {
				line += v.Cell.At + " " + v.Cell.Kind + " " + v.Cell.Stored
				if v.Cell.Format != nil {
					line += " (" + *v.Cell.Format + ")"
				}
			}
			line += " > " + orNone(v.Became)
			if v.Misfit != "" {
				line += " unfit: " + v.Misfit
			}
			for _, mark := range []struct {
				on   bool
				text string
			}{{v.Rounded, "rounded"}, {v.TimeDropped, "time dropped"}, {v.DateAsNumber, "date as number"}, {v.ViewerFormat, "viewer format"}} {
				if mark.on {
					line += ", " + mark.text
				}
			}
		}
		if len(row.Cells) > 0 {
			var cells []string
			for _, c := range row.Cells {
				cells = append(cells, c.At+" "+c.Stored)
			}
			line += " : " + strings.Join(cells, ", ")
		}
		out = append(out, line)
	}
	return out
}

func sheetColumnLines(sheet engine.PreviewSheet) (out []string) {
	for _, c := range sheet.Columns {
		out = append(out, strings.Join([]string{c.Column, orNone(c.Letter), orNone(c.Header), c.Note}, " | "))
	}
	return out
}

const shopSales = `files: "in/{region}/sales-*.xlsx"
format: excel
excel:
  sheets: Sales {month}
  every_row_has: [item]
  drop_rows: [Total]
  ends_at: All shops
  null_words: ["#N/A"]
columns:
  manager: {type: nvarchar(20), right_of: "Manager:"}
  area: {type: nvarchar(20), heading_in: shop, like: "Area *"}
  shop: {type: nvarchar(20), fill_down: true}
  item: nvarchar(20)
  units: int
  net: {type: "decimal(9,2)", header: "Net*"}
  sold_on: date
  counted: float
  code: {type: nvarchar(10), optional: true}
  month: {type: date, format: MMM yyyy}
  sheet: {from: sheet_name}
  source_file: {from: file_name}
  at_row: {from: row_number}
`

// salesBook is a workbook of two months' sales, laid out for a reader, with
// a hidden row, a hidden column and cells formatted as dates.
func salesBook() *workbooktest.Book {
	date := func(serial, format string) workbooktest.Formatted {
		return workbooktest.Formatted{Number: serial, Format: format}
	}
	b := workbooktest.New()
	b.Sheet("Read me").Row(1, "Shop", "Item")
	b.Sheet("Sales Nov 2026").
		Row(1, "Sales by shop").
		Row(2, "Manager:", "P. Lindqvist").
		Row(4, "Shop", "Item", "Units", "Net (£)", "Sold on", "Counted", "Buyer's note").
		Row(5, "Area north").
		Row(6, "Kelso Street", "Hinge", 12, 54.505, date("46328", "dd/mm/yyyy"), date("46328", "dd/mm/yyyy"), "x").
		HiddenRow(7, nil, "Latch", "three", 1.5, date("46328.75", "dd/mm/yyyy hh:mm"), 4).
		Row(8, "Total", nil, 12).
		Row(10, "Shop", "Item", "Units", "Net (£)", "Sold on", "Counted").
		Row(11, "Tarn Road", "Bracket", workbooktest.Err("#N/A"), 2, date("46329", "[$-F800]dddd, mmmm dd, yyyy"), 1.25).
		Row(12, nil, "Clasp", 3).
		Row(13, "All shops", nil, 15).
		Row(14, "Printed for the area manager").
		HideColumns(2, 2)
	b.Sheet("Sales Dec 2026").
		Row(1, "Manager:", "R. Oduya").
		Row(2, "Shop", "Item", "Units", "Net", "Sold on", "Counted", "Code").
		Row(3, "Pier Nine", "Hasp", 1, 2, "2026-12-01", 0, "H-1").
		Row(4, "All shops")
	return b
}

func TestPreviewGoesThroughAWorkbooksSheetsRowByRowSayingWhatBecameOfEach(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, shopSales)
	s.put(t, "in/north/sales-2026.xlsx", string(salesBook().Bytes()))
	r := s.shown(t, engine.PreviewRequest{})
	if r.File != "in/north/sales-2026.xlsx" || r.Matched != 1 || r.Format != "excel" || r.Records != nil || r.Undeclared || len(r.Sheets) != 2 {
		t.Fatalf("the preview is of %s, format %s, %d sheets, undeclared %t, problems %q", r.File, r.Format, len(r.Sheets), r.Undeclared, r.Problems)
	}
	// The columns of the data, and then the file columns, each marked with
	// what of the file it holds.
	sameLines(t, "the columns are", columnLines(r), []string{
		"manager | - | - | - | - | nvarchar(20) | nvarchar(20) | ",
		"area | - | - | - | - | nvarchar(20) | nvarchar(20) | ",
		"shop | - | - | - | - | nvarchar(20) | nvarchar(20) | ",
		"item | - | - | - | - | nvarchar(20) | nvarchar(20) | ",
		"units | - | - | - | - | int | int | ",
		"net | - | - | - | - | decimal(9,2) | decimal(9,2) | ",
		"sold_on | - | - | - | - | date | date | ",
		"counted | - | - | - | - | float | float | ",
		"code | - | - | - | - | nvarchar(10) | nvarchar(10) | ",
		"region | name_part | - | - | north | - | nvarchar(450) | ",
		"month | sheet_name_part | - | - | - | date | date | ",
		"sheet | sheet_name | - | - | - | - | nvarchar(31) | ",
		"source_file | file_name | - | - | in/north/sales-2026.xlsx | - | nvarchar(450) | ",
		"at_row | row_number | - | - | - | - | int | ",
	})
	november := r.Sheets[0]
	sameLines(t, "November's columns were found at", sheetColumnLines(november), []string{
		`manager | - | - | beside "Manager:", in B2`,
		"area | - | - | the heading above, in shop",
		"shop | A | Shop | filled down",
		"item | B | Item | ",
		"units | C | Units | ",
		"net | D | Net (£) | ",
		"sold_on | E | Sold on | ",
		"counted | F | Counted | ",
		"code | - | - | not on the sheet: NULL",
	})
	sameLines(t, "November's rows are", sheetRowLines(november), []string{
		"1-2 above",
		"4 header",
		"5 heading [area] Area north : A5 Area north",
		"6 read | manager: B2 text P. Lindqvist > P. Lindqvist | area: A5 text Area north > Area north | shop: A6 text Kelso Street > Kelso Street | item: B6 text Hinge > Hinge" +
			" | units: C6 number 12 > 12 | net: D6 number 54.505000000000003 > 54.51, rounded | sold_on: E6 number 46328 (dd/mm/yyyy) > 2026-11-02" +
			" | counted: F6 number 46328 (dd/mm/yyyy) > 46328, date as number | code: - > -",
		"7 read (hidden) | manager: B2 text P. Lindqvist > P. Lindqvist | area: A5 text Area north > Area north | shop: A6 text Kelso Street > Kelso Street | item: B7 text Latch > Latch" +
			` | units: C7 text three > - unfit: "three" is not a number written as digits, with a sign before them, one point and an exponent at most | net: D7 number 1.5 > 1.50` +
			" | sold_on: E7 number 46328.75 (dd/mm/yyyy hh:mm) > 2026-11-02, time dropped | counted: F7 number 4 > 4 | code: - > -",
		"8 dropped [drop_rows: Total] : A8 Total, C8 12",
		"9 blank",
		"10 dropped [repeated_header] : A10 Shop, B10 Item, C10 Units, D10 Net (£), E10 Sold on, F10 Counted",
		"11 read | manager: B2 text P. Lindqvist > P. Lindqvist | area: A5 text Area north > Area north | shop: A11 text Tarn Road > Tarn Road | item: B11 text Bracket > Bracket" +
			" | units: C11 error #N/A > - | net: D11 number 2 > 2.00 | sold_on: E11 number 46329 ([$-F800]dddd, mmmm dd, yyyy) > 2026-11-03, viewer format | counted: F11 number 1.25 > 1.25 | code: - > -",
		"12 read | manager: B2 text P. Lindqvist > P. Lindqvist | area: A5 text Area north > Area north | shop: A11 text Tarn Road > Tarn Road | item: B12 text Clasp > Clasp" +
			" | units: C12 number 3 > 3 | net: - > - | sold_on: - > - | counted: - > - | code: - > -",
		"13 end [ends_at] : A13 All shops, C13 15",
		"14 below",
	})
	if len(november.NotLoaded) != 1 || november.NotLoaded[0] != (engine.PreviewFileColumn{Name: "Buyer's note", Position: 7}) {
		t.Errorf("headed and not loaded: %+v, want Buyer's note in column 7", november.NotLoaded)
	}
	if got := fmt.Sprint(november.HiddenRows, november.HiddenColumns, november.NameParts, november.RowsRead, november.Dropped); got != "[{7 7}] [B] [{month 2026-11-01}] 4 [{blank 1} {repeated_header 1} {heading 1} {drop_rows: Total 1}]" {
		t.Errorf("November's hidden rows, hidden columns, name parts, rows read and rows dropped: %s", got)
	}
	if november.Ended == nil || *november.Ended != engine.PreviewEndsAt || *november.EndedAfter != 12 || *november.HeaderFirst != 4 || *november.HeaderLast != 4 || november.Hidden || november.Cells != nil {
		t.Errorf("November's table: %+v", november)
	}
	december := r.Sheets[1]
	sameLines(t, "December's rows are", sheetRowLines(december), []string{
		"1 above",
		"2 header",
		"3 read | manager: B1 text R. Oduya > R. Oduya | area: - > - | shop: A3 text Pier Nine > Pier Nine | item: B3 text Hasp > Hasp | units: C3 number 1 > 1 | net: D3 number 2 > 2.00" +
			" | sold_on: E3 text 2026-12-01 > 2026-12-01 | counted: F3 number 0 > 0 | code: G3 text H-1 > H-1",
		"4 end [ends_at] : A4 All shops",
	})
	// What a run would fail on, in the run's words.
	if len(r.Problems) != 1 || !strings.Contains(r.Problems[0], `units: 1 value does not fit int. in/north/sales-2026.xlsx, sheet "Sales Nov 2026", C7: "three" is not a number`) {
		t.Errorf("the problems are %q, want the one value that does not fit, named by its cell", r.Problems)
	}

	// --records shows the values of the first rows of data, and still says
	// what became of every row.
	r = s.shown(t, engine.PreviewRequest{MaxRecords: 1})
	var whats []string
	for _, row := range r.Sheets[0].Rows {
		whats = append(whats, fmt.Sprintf("%d-%d %s %d", row.Row, row.Last, row.What, len(row.Values)))
	}
	sameLines(t, "with one row of data shown, November's rows are", whats, []string{
		"1-2 above 0", "4-4 header 0", "5-5 heading 0", "6-6 read 9", "7-7 read 0", "8-8 dropped 0", "9-9 blank 0", "10-10 dropped 0", "11-12 read 0", "13-13 end 0", "14-14 below 0",
	})
	if rows := r.Sheets[1].Rows; len(rows) != 4 || rows[2].ValuesShown || r.Sheets[1].RowsRead != 1 {
		t.Errorf("December's rows past the one shown: %+v", rows)
	}

	// The whole file set is not compared: each workbook is found by its own
	// header.
	if _, err := s.preview(engine.PreviewRequest{AllFiles: true}); errorCode(err) != engine.CodePreviewRefused || !strings.Contains(err.Error(), "only Parquet files are compared") {
		t.Errorf("--all-files of workbooks: %v", err)
	}
}

func TestPreviewShowsTheStoredCellsOfAWorkbookWhosePipelineDeclaresNoColumns(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: in/*/sales-*.xlsx\nformat: excel\n")
	s.put(t, "in/north/sales-2026.xlsx", string(salesBook().Bytes()))
	r := s.shown(t, engine.PreviewRequest{MaxRecords: 4})
	if !r.Undeclared || len(r.Columns) != 0 || len(r.Problems) != 0 || len(r.Sheets) != 3 {
		t.Fatalf("undeclared %t, %d columns, %d sheets, problems %q", r.Undeclared, len(r.Columns), len(r.Sheets), r.Problems)
	}
	sameLines(t, "the first sheet's rows are", sheetRowLines(r.Sheets[0]), []string{"1 as_stored : A1 Shop, B1 Item"})
	sameLines(t, "the second sheet's rows are", sheetRowLines(r.Sheets[1]), []string{
		"1 as_stored : A1 Sales by shop",
		"2 as_stored : A2 Manager:, B2 P. Lindqvist",
		"4 as_stored : A4 Shop, B4 Item, C4 Units, D4 Net (£), E4 Sold on, F4 Counted, G4 Buyer's note",
	})
	if second := r.Sheets[1]; second.RowsRead != 12 || fmt.Sprint(second.HiddenColumns) != "[B]" || r.Sheets[2].RowsRead != 4 || len(r.Sheets[2].Rows) != 0 {
		t.Errorf("the second sheet holds %d rows with the hidden columns %v, and the third shows %d of its %d", second.RowsRead, second.HiddenColumns, len(r.Sheets[2].Rows), r.Sheets[2].RowsRead)
	}

	// With the sheet said, only that one; and a number's format beside it.
	s = newPreviewed(t, "files: in/*/sales-*.xlsx\nformat: excel\nexcel:\n  sheet: Sales Nov*\n  range: E6:F7\n")
	s.put(t, "in/north/sales-2026.xlsx", string(salesBook().Bytes()))
	r = s.shown(t, engine.PreviewRequest{})
	if len(r.Sheets) != 1 || r.Sheets[0].Cells == nil || *r.Sheets[0].Cells != "E6:F7" {
		t.Fatalf("the sheets shown: %+v", r.Sheets)
	}
	rows := r.Sheets[0].Rows
	if len(rows) != 2 || !rows[1].Hidden || rows[0].Cells[0].Format == nil || *rows[0].Cells[0].Format != "dd/mm/yyyy" || rows[0].Cells[0].Kind != "number" || rows[0].Cells[0].Stored != "46328" {
		t.Errorf("the rows within the range: %+v", rows)
	}

	// Any other problem of the project is refused as a run refuses it.
	s = newPreviewed(t, "files: in/*/sales-*.xlsx\nformat: excel\nexcel:\n  ends_at: ''\n")
	if _, err := s.preview(engine.PreviewRequest{}); errorCode(err) != engine.CodeInvalidProject {
		t.Errorf("a preview of a project with another problem: %v", err)
	}
}

// overLimit is a workbook whose zip says its sheet unpacks to five
// gibibytes.
func overLimit(t *testing.T, whole []byte) string {
	t.Helper()
	in, err := zip.NewReader(bytes.NewReader(whole), int64(len(whole)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range in.File {
		header := f.FileHeader
		if strings.Contains(header.Name, "worksheets/") {
			header.UncompressedSize64 = 5 << 30
		}
		w, err := z.CreateRaw(&header)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.OpenRaw()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(w, raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestPreviewReportsAWorkbookThatCannotBeReadAsTheReaderReportsIt(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: sales.xlsx\nformat: excel\nexcel:\n  every_row_has: [shop]\ncolumns:\n  shop: nvarchar(20)\n  units: int\n")
	b := workbooktest.New()
	sheet := b.Sheet("Sales").Row(1, "Shop", "Units")
	for n := 2; n <= 6000; n++ {
		sheet.Row(n, fmt.Sprintf("Shop %d", n), n)
	}
	whole := b.Bytes()
	// One byte of the sheet's last rows is changed in the packed part, which
	// is the last in the zip: its checksum no longer matches.
	damaged := bytes.Clone(whole)
	damaged[bytes.Index(whole, []byte("PK\x01\x02"))-40] ^= 0x01
	for name, c := range map[string]struct {
		content string
		wants   []string
	}{
		"a compound file that is no more than its first bytes": {"\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1" + strings.Repeat("\x00", 600), []string{"the data file sales.xlsx could not be read", "the encrypted workbook is damaged, in the compound file's header"}},
		"damaged":        {string(damaged), []string{"the data file sales.xlsx could not be read", `sheet "Sales" (part xl/worksheets/sheet1.xml)`}},
		"over the limit": {overLimit(t, whole), []string{`sheet "Sales" (part xl/worksheets/sheet1.xml)`, "the sheet would unpack to 5368709120 bytes, over the limit of 4294967296"}},
		"cut short":      {string(whole[:len(whole)/2]), []string{"the data file sales.xlsx could not be read", "cut short"}},
		"a web page":     {"<html><body>Sign in</body></html>", []string{"the data file sales.xlsx could not be read", "a web page"}},
		"empty":          {"", []string{"the data file sales.xlsx could not be read", "the file is empty"}},
	} {
		s.put(t, "sales.xlsx", c.content)
		r := s.shown(t, engine.PreviewRequest{})
		if len(r.Problems) != 1 {
			t.Errorf("%s: the problems are %q, want one", name, r.Problems)
			continue
		}
		for _, want := range c.wants {
			if !strings.Contains(r.Problems[0], want) {
				t.Errorf("%s: the preview says\n  %s\nwant it to say %s", name, r.Problems[0], want)
			}
		}
		if r.File != "sales.xlsx" || len(r.Columns) != 2 || r.Sheets == nil {
			t.Errorf("%s: the preview is of %q with %d columns and the sheets %v", name, r.File, len(r.Columns), r.Sheets)
		}
	}

	// The same of a workbook nothing is declared of.
	s = newPreviewed(t, "files: sales.xlsx\nformat: excel\n")
	s.put(t, "sales.xlsx", string(damaged))
	r := s.shown(t, engine.PreviewRequest{MaxRecords: 2})
	if len(r.Problems) != 1 || !strings.Contains(r.Problems[0], `sheet "Sales" (part xl/worksheets/sheet1.xml)`) || len(r.Sheets) != 1 || len(r.Sheets[0].Rows) != 2 {
		t.Errorf("a damaged workbook nothing is declared of: %q, sheets %+v", r.Problems, r.Sheets)
	}
}

// errorCode is the code of an engine error; empty for any other, and for
// none.
func errorCode(err error) engine.ErrorCode {
	var failure *engine.Error
	if errors.As(err, &failure) {
		return failure.Code
	}
	return ""
}

// A workbook on a remote source is previewed from its fetched copy, as a CSV
// file is, and the copy is deleted.
func TestPreviewFetchesTheWorkbookItShowsFromAnSFTPServer(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/sales-*.xlsx", "append")
	writeIn(t, r.dir, map[string]string{
		"pipelines/orders.yaml": "source: drop\nfiles: in/sales-*.xlsx\nformat: excel\ntarget: " + r.f.Table("orders") + "\nstrategy: append\n" +
			"excel:\n  every_row_has: [shop]\n  drop_rows: [Total]\ncolumns:\n  shop: nvarchar(20)\n  units: int\n",
	})
	month := func(shop string) string {
		b := workbooktest.New()
		b.Sheet("Sales").Row(1, "Monthly sales").Row(3, "Shop", "Units").Row(4, shop, 4).Row(5, "Total", 4)
		return string(b.Bytes())
	}
	r.put(t, "in/sales-10.xlsx", month("Shop 1"), monday)
	r.put(t, "in/sales-11.xlsx", month("Shop 2"), tuesday)
	shown, err := local.New(engine.Options{LookupEnv: env(r.vars)}).Preview(context.Background(), engine.PreviewRequest{ProjectDir: r.dir, Pipeline: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	if shown.Source != "drop" || shown.Matched != 2 || shown.File != "in/sales-11.xlsx" || len(shown.Problems) != 0 || len(shown.Sheets) != 1 {
		t.Fatalf("the preview is of %s, one of %d on %s, with %d sheets and the problems %q", shown.File, shown.Matched, shown.Source, len(shown.Sheets), shown.Problems)
	}
	sameLines(t, "the newest workbook's rows are", sheetRowLines(shown.Sheets[0]), []string{
		"1 above", "3 header", "4 read | shop: A4 text Shop 2 > Shop 2 | units: B4 number 4 > 4", "5 dropped [drop_rows: Total] : A5 Total, B5 4",
	})
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the preview these fetched copies are left: %v", left)
	}
}
