package fileread_test

// The preview of a workbook (file sources spec #394, section 22; issue
// #416): each sheet row by row, with what became of each row, and each value
// of a row of data beside what it became. The workbooks are generated here.

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func previewedSheets(t *testing.T, db *duck.DB, read fileread.Read, most int) fileread.SheetsPreview {
	t.Helper()
	p, err := read.PreviewSheets(context.Background(), db, most, 0)
	if err != nil {
		t.Fatal(err)
	}
	if tableExists(t, db, "scoot_preview") {
		t.Error("the preview left its table")
	}
	return p
}

// rowLines are a sheet's rows, each as rows | what | rule | text, and then
// its values as cell stored > became, or its cells.
func rowLines(sheet fileread.SheetPreview) (out []string) {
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
			line += " | "
			if v.Cell == nil {
				line += "-"
			} else {
				line += v.Cell.At + " " + v.Cell.Stored
				if v.Cell.Format != "" {
					line += " (" + v.Cell.Format + ")"
				}
			}
			line += " > "
			switch {
			case v.Misfit != "":
				line += "unfit: " + v.Misfit
			case v.Became == nil:
				line += "NULL"
			default:
				line += *v.Became
			}
			for mark, on := range map[string]bool{" rounded": v.Rounded, " time dropped": v.TimeDropped, " date as number": v.DateAsNumber, " viewer format": v.ViewerFormat} {
				if on {
					line += mark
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

func columnsFound(sheet fileread.SheetPreview) (out []string) {
	for _, c := range sheet.Columns {
		out = append(out, strings.Join([]string{c.Letter, c.Header, c.Note}, " | "))
	}
	return out
}

func droppedCounts(sheet fileread.SheetPreview) string {
	var out []string
	for _, d := range sheet.Dropped {
		out = append(out, fmt.Sprintf("%s %d", d.Rule, d.Rows))
	}
	return strings.Join(out, ", ")
}

// stockBook is a sheet laid out for a reader: a title, a label with its
// value, a heading over each block of rows, totals, the header again, a
// hidden row, a hidden column and footnotes below the end.
func stockBook() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Count").
		Row(1, "Stock count").
		Row(2, "Counted by:", "R. Oduya").
		Row(4, "Aisle 1").
		Row(5, "Bin", "Item", "Counted", "Checked", "Internal note").
		Row(6, "A-01", "Hinge", 12, formatted{Number: "46328", Format: "dd/mm/yyyy"}, "x").
		HiddenRow(7, "A-02", "Latch", "many", formatted{Number: "46328.5", Format: "dd/mm/yyyy hh:mm"}).
		Row(8, "Total", nil, 12).
		Row(10, "Aisle 2").
		Row(11, "Bin", "Item", "Counted", "Checked").
		Row(12, "B-01", "Bracket", formatted{Number: "46329", Format: "dd/mm/yyyy"}).
		Row(13, nil, "Loose screws", 40).
		Row(14, "Grand total", nil, 52).
		Row(15, "Counted on the first working day").
		Row(16, "Printed for the warehouse").
		HideColumns(2, 2)
	return b
}

func stockRead(t *testing.T) fileread.Read {
	r := sheetRead(bookFile(t, "stock.xlsx", stockBook()),
		fileread.ExcelKeys{EveryRowHas: []string{"bin"}, DropRows: []string{"Total"}, EndsAt: "Grand total"},
		"aisle nvarchar(20)", "counted_by nvarchar(20)", "bin nvarchar(10)", "item nvarchar(20)", "counted int", "checked date", "weight float")
	r.Columns[0].HeadingIn, r.Columns[0].Like = "bin", "Aisle *"
	r.Columns[1].RightOf = "Counted by:"
	r.Columns[6].Optional = true
	return r
}

func TestAWorkbooksPreviewSaysWhatBecameOfEachRowOfTheSheet(t *testing.T) {
	db := duckDB(t)
	p := previewedSheets(t, db, stockRead(t), -1)
	if len(p.Sheets) != 1 {
		t.Fatalf("%d sheets, want 1", len(p.Sheets))
	}
	sheet := p.Sheets[0]
	sameLines(t, "the rows are", rowLines(sheet), []string{
		"1-2 above",
		"4 heading [aisle] Aisle 1 : A4 Aisle 1",
		"5 header",
		"6 read | A4 Aisle 1 > Aisle 1 | B2 R. Oduya > R. Oduya | A6 A-01 > A-01 | B6 Hinge > Hinge | C6 12 > 12 | D6 46328 (dd/mm/yyyy) > 2026-11-02 | - > NULL",
		`7 read (hidden) | A4 Aisle 1 > Aisle 1 | B2 R. Oduya > R. Oduya | A7 A-02 > A-02 | B7 Latch > Latch | C7 many > unfit: "many" is not a number written as digits, with a sign before them, one point and an exponent at most | D7 46328.5 (dd/mm/yyyy hh:mm) > 2026-11-02 time dropped | - > NULL`,
		"8 dropped [drop_rows: Total] : A8 Total, C8 12",
		"9 blank",
		"10 heading [aisle] Aisle 2 : A10 Aisle 2",
		"11 dropped [repeated_header] : A11 Bin, B11 Item, C11 Counted, D11 Checked",
		"12 read | A10 Aisle 2 > Aisle 2 | B2 R. Oduya > R. Oduya | A12 B-01 > B-01 | B12 Bracket > Bracket | C12 46329 (dd/mm/yyyy) > 46329 date as number | - > NULL | - > NULL",
		"13 lacks [bin] : B13 Loose screws, C13 40",
		"14 end [ends_at] : A14 Grand total, C14 52",
		"15-16 below",
	})
	sameLines(t, "the columns were found at", columnsFound(sheet), []string{
		" |  | the heading above, in bin",
		` |  | beside "Counted by:", in B2`,
		"A | Bin | ",
		"B | Item | ",
		"C | Counted | ",
		"D | Checked | ",
		" |  | not on the sheet: NULL",
	})
	if len(sheet.NotLoaded) != 1 || sheet.NotLoaded[0] != (fileread.HeaderColumn{Place: 5, Header: "Internal note"}) {
		t.Errorf("not loaded: %+v, want Internal note in column 5", sheet.NotLoaded)
	}
	if got := fmt.Sprint(sheet.HiddenRows, sheet.HiddenColumns); got != "[{7 7}] [B]" {
		t.Errorf("hidden rows and columns loaded: %s, want row 7 and column B", got)
	}
	if got, want := droppedCounts(sheet), "blank 1, repeated_header 1, heading 1, drop_rows: Total 1"; got != want || sheet.Read != 3 {
		t.Errorf("%d rows read, dropped: %s; want 3 and %s", sheet.Read, got, want)
	}
	if sheet.Ended != fileread.EndsAtText || sheet.EndedAt != 13 || sheet.HeaderTop != 5 || sheet.HeaderBottom != 5 {
		t.Errorf("the table ended by %q after row %d, under a header on rows %d to %d", sheet.Ended, sheet.EndedAt, sheet.HeaderTop, sheet.HeaderBottom)
	}
	// What a run fails with is the run's own failure: both of them.
	_, failure := stockRead(t).Into(context.Background(), db, "refused")
	if failure == nil || p.Failure == nil || p.Failure.Error() != failure.Error() {
		t.Errorf("the preview's failure is\n  %v\nand a run's\n  %v", p.Failure, failure)
	}
}

func sameLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestOnlyTheFirstRowsOfDataAreShownWithTheirValuesAndEveryOtherRowIsStillSaid(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	s := b.Sheet("Sales").Row(1, "Shop", "Units")
	for i := 2; i <= 9; i++ {
		s.Row(i, fmt.Sprintf("Shop %d", i), i)
	}
	s.Row(10, "Total", 44).Row(11, "Shop 11", 11).Row(14, "Shop 14", 14)
	p := previewedSheets(t, db, sheetRead(bookFile(t, "sales.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"shop"}, DropRows: []string{"Total"}}, "shop nvarchar(20)", "units int"), 2)
	sameLines(t, "the rows are", rowLines(p.Sheets[0]), []string{
		"1 header",
		"2 read | A2 Shop 2 > Shop 2 | B2 2 > 2",
		"3 read | A3 Shop 3 > Shop 3 | B3 3 > 3",
		"4-9 read",
		"10 dropped [drop_rows: Total] : A10 Total, B10 44",
		"11 read",
		"12-13 blank",
		"14 read",
	})
	if sheet := p.Sheets[0]; sheet.Read != 10 || sheet.Ended != fileread.EndsWithSheet || sheet.EndedAt != 14 || p.Failure != nil {
		t.Errorf("%d rows read, ended by %q after row %d, failure %v; want 10, the sheet's end after row 14 and none", sheet.Read, sheet.Ended, sheet.EndedAt, p.Failure)
	}
}

func TestAPreviewSaysWhereEachSheetsTableEndedAndWhy(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Shop 7").
		Row(1, "Sales", nil, "Notes").
		Row(2, "Shop", "Week 1", "to read").
		Row(3, nil, "Mon").
		Row(4, "North", 5, "x").
		Row(6, "Printed on Monday").
		Merge("A2:A3")
	b.Sheet("Shop 9").
		Row(2, "Shop", "Week 1").
		Row(3, nil, "Mon").
		Row(4, "South", 6).
		Row(5, nil).
		Row(6, "East", 7).
		Row(7, "West", 8).
		Merge("A2:A3")
	file := bookFile(t, "shops.xlsx", b)
	read := func(keys fileread.ExcelKeys) fileread.SheetsPreview {
		keys.Sheets, keys.HeaderRows, keys.EveryRowHas = "Shop {shop}", 2, []string{"place"}
		r := sheetRead(file, keys, "place nvarchar(20)", "monday int")
		r.Columns[0].Header = []string{"Shop"}
		r.Columns[1].Header = []string{"Week 1 / Mon"}
		r.RowColumns = []fileread.RowColumn{{Name: "shop", From: fileread.SheetPart, Type: "int"}, {Name: "sheet", From: fileread.SheetName}}
		p := previewedSheets(t, db, r, -1)
		if p.Failure != nil || len(p.Sheets) != 2 {
			t.Fatalf("%d sheets, and the failure %v", len(p.Sheets), p.Failure)
		}
		return p
	}
	byBlank := read(fileread.ExcelKeys{EndsAtBlankRow: true})
	sameLines(t, "the first sheet's rows are", rowLines(byBlank.Sheets[0]), []string{
		"1 above", "2-3 header", "4 read | A4 North > North | B4 5 > 5", "5 end [ends_at_blank_row]", "6 below",
	})
	sameLines(t, "the second sheet's rows are", rowLines(byBlank.Sheets[1]), []string{
		"2-3 header", "4 read | A4 South > South | B4 6 > 6", "5 end [ends_at_blank_row]", "6-7 below",
	})
	if got := fmt.Sprint(byBlank.Sheets[0].Parts, byBlank.Sheets[1].Parts, byBlank.Sheets[0].Ended, byBlank.Sheets[0].EndedAt); got != "[{shop 7}] [{shop 9}]ends_at_blank_row4" {
		t.Errorf("the sheets' name parts and the first one's end: %s", got)
	}
	sameLines(t, "the header says", columnsFound(byBlank.Sheets[0]), []string{"A | Shop | ", "B | Week 1 / Mon | "})

	byRange := read(fileread.ExcelKeys{Range: "A1:B6", DropRows: []string{"Printed*"}})
	sameLines(t, "within a range the second sheet's rows are", rowLines(byRange.Sheets[1]), []string{
		"2-3 header", "4 read | A4 South > South | B4 6 > 6", "5 blank", "6 read | A6 East > East | B6 7 > 7", "7 below",
	})
	if s := byRange.Sheets[1]; s.Cells != "A1:B6" || s.Ended != fileread.EndsWithCells || s.EndedAt != 6 || len(byRange.Sheets[0].NotLoaded) != 0 {
		t.Errorf("looked in %q, ended by %q after row %d, not loaded %v", s.Cells, s.Ended, s.EndedAt, byRange.Sheets[0].NotLoaded)
	}
}

func TestAPreviewOfAWorkbookARunFailsOnShowsTheRowsAsFarAsTheReadGot(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Sales").Row(1, "Sales by shop").Row(3, "Shop", "Units sold").Row(4, "North", 5)
	file := bookFile(t, "sales.xlsx", b)
	r := sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"shop"}}, "shop nvarchar(20)", "units int")
	p := previewedSheets(t, db, r, -1)
	sameLines(t, "the rows of a sheet with no header are", rowLines(p.Sheets[0]), []string{"1 above", "3-4 above"})
	_, failure := r.Into(context.Background(), db, "refused")
	if p.Failure == nil || failure == nil || p.Failure.Error() != failure.Error() || !strings.Contains(failure.Error(), "has no column units") {
		t.Errorf("the preview's failure is\n  %v\nand a run's\n  %v", p.Failure, failure)
	}
	if s := p.Sheets[0]; s.Ended != "" || s.HeaderTop != 0 {
		t.Errorf("the table is said to end by %q under a header on row %d, and it was not found", s.Ended, s.HeaderTop)
	}

	// A file that is no workbook: the reader's own words, and no sheet.
	notOne := sheetRead(dataFile(t, "sales.xlsx", "<html><body>Sign in</body></html>"), fileread.ExcelKeys{EveryRowHas: []string{"shop"}}, "shop nvarchar(20)")
	p = previewedSheets(t, db, notOne, -1)
	if len(p.Sheets) != 0 || p.Failure == nil || !strings.Contains(p.Failure.Error(), "a web page") {
		t.Errorf("%d sheets and the failure %v, want none and the reader's words", len(p.Sheets), p.Failure)
	}
}

func TestAWorkbookNothingIsDeclaredOfIsShownAsItsStoredCells(t *testing.T) {
	b := stockBook()
	b.Sheet("Old").Hide().Row(1, true, errCell("#N/A"))
	b.ChartSheet("Chart")
	r := fileread.Read{Format: "excel", Files: []fileread.DataFile{bookFile(t, "stock.xlsx", b)}}
	p, err := r.StoredSheets(context.Background(), 3)
	if err != nil || p.Failure != nil {
		t.Fatal(err, p.Failure)
	}
	var sheets []string
	for _, s := range p.Sheets {
		sheets = append(sheets, fmt.Sprintf("%s hidden=%t rows=%d note=%q hidden columns=%v", s.Name, s.Hidden, s.Read, s.Note, s.HiddenColumns))
	}
	sameLines(t, "the sheets are", sheets, []string{
		`Count hidden=false rows=14 note="" hidden columns=[B]`,
		`Old hidden=true rows=1 note="" hidden columns=[]`,
		`Chart hidden=false rows=0 note="a chart sheet, which holds no cells" hidden columns=[]`,
	})
	sameLines(t, "the first rows are", rowLines(p.Sheets[0]), []string{
		"1 as_stored : A1 Stock count",
		"2 as_stored : A2 Counted by:, B2 R. Oduya",
		"4 as_stored : A4 Aisle 1",
	})
	if len(p.Sheets[1].Rows) != 0 {
		t.Errorf("the second sheet shows %d rows past the 3 asked for", len(p.Sheets[1].Rows))
	}
	// Where the excel block says which sheet, only that one, by its rules.
	r.Excel = fileread.ExcelKeys{Sheet: "Old"}
	p, _ = r.StoredSheets(context.Background(), -1)
	if len(p.Sheets) != 1 {
		t.Fatalf("%d sheets, want the one named", len(p.Sheets))
	}
	sameLines(t, "the hidden sheet's rows are", rowLines(p.Sheets[0]), []string{"1 as_stored : A1 TRUE, B1 #N/A"})
	r.Excel = fileread.ExcelKeys{Sheet: "Chart"}
	if p, _ = r.StoredSheets(context.Background(), -1); p.Failure == nil || !strings.Contains(p.Failure.Error(), "not a sheet a pipeline can read") {
		t.Errorf("a chart sheet named outright: %v", p.Failure)
	}
}

func TestAPreviewMarksANumberCellByItsNumberFormat(t *testing.T) {
	db := duckDB(t)
	formats := []struct {
		format       string
		date, viewer bool
	}{
		{"dd/mm/yyyy", true, false},
		{"h:mm AM/PM", true, false},
		{"[h]:mm", true, false},
		{"mmm-yy", true, false},
		{"[$-F800]dddd, mmmm dd, yyyy", true, true},
		{"[$-F400]h:mm:ss AM/PM", true, true},
		{"0.00", false, false},
		{"#,##0.00;[Red]-#,##0.00", false, false},
		{"0.00E+00", false, false},
		{`0.0 "days"`, false, false},
		{`[$£-809]#,##0`, false, false},
		{"0%", false, false},
	}
	b := workbooktest.New()
	s := b.Sheet("Counts").Row(1, "Counted", "Shown")
	for i, f := range formats {
		s.Row(i+2, formatted{Number: "46328.5", Format: f.format}, formatted{Number: "46328.5", Format: f.format})
	}
	s.Row(len(formats)+2, 46328.5, "2026-11-02 12:00")
	r := sheetRead(bookFile(t, "counts.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"counted"}}, "counted float", "shown datetime2(0)")
	p := previewedSheets(t, db, r, -1)
	if p.Failure != nil {
		t.Fatal(p.Failure)
	}
	rows := p.Sheets[0].Rows[1:]
	for i, f := range formats {
		counted, shown := rows[i].Values[0], rows[i].Values[1]
		if counted.DateAsNumber != f.date || counted.ViewerFormat != f.viewer || counted.Cell.Format != f.format {
			t.Errorf("%s in a number column: date as number %t, viewer's format %t, shown as %q; want %t and %t", f.format, counted.DateAsNumber, counted.ViewerFormat, counted.Cell.Format, f.date, f.viewer)
		}
		// A date column takes the cell whatever its format, and is not said
		// to hold a date as a number.
		if shown.DateAsNumber || shown.ViewerFormat != f.viewer || *shown.Became != "2026-11-02 12:00:00" {
			t.Errorf("%s in a date and time column: %+v", f.format, shown)
		}
	}
	// A cell with no number format, and a cell of text, are marked by nothing.
	for _, v := range rows[len(formats)].Values {
		if v.DateAsNumber || v.ViewerFormat || v.Cell.Format != "" {
			t.Errorf("a cell of General: %+v", v)
		}
	}
}
