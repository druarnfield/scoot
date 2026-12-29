package cli_test

// scoot preview of a workbook at the command line (file sources spec #394,
// section 22; #416). The text is no contract; these tests hold what it says.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

func cellOf(at, kind, stored, format string) *engine.PreviewCell {
	c := engine.PreviewCell{At: at, Kind: kind, Stored: stored}
	if format != "" {
		c.Format = &format
	}
	return &c
}

func workbookPreview() engine.PreviewResult {
	cells := func(cs ...*engine.PreviewCell) (out []engine.PreviewCell) {
		for _, c := range cs {
			out = append(out, *c)
		}
		return out
	}
	return engine.PreviewResult{
		Pipeline: "sales", Source: "share", Format: "excel", Matched: 1, File: "in/north/sales-2026.xlsx",
		Columns: []engine.PreviewColumn{
			{Column: "area", Declared: text("nvarchar(20)"), LandsAs: text("nvarchar(20)")},
			{Column: "shop", Declared: text("nvarchar(20)"), LandsAs: text("nvarchar(20)")},
			{Column: "units", Declared: text("int"), LandsAs: text("int")},
			{Column: "sold_on", Declared: text("date"), LandsAs: text("date")},
			{Column: "code", Declared: text("nvarchar(10)"), Optional: true, LandsAs: text("nvarchar(10)")},
			{Column: "region", From: text("name_part"), LandsAs: text("nvarchar(450)"), Value: text("north")},
			{Column: "month", From: text("sheet_name_part"), Declared: text("date"), LandsAs: text("date")},
			{Column: "sheet", From: text("sheet_name"), LandsAs: text("nvarchar(31)")},
			{Column: "at_row", From: text("row_number"), LandsAs: text("int")},
		},
		Sheets: []engine.PreviewSheet{{
			Sheet: "Sales Nov 2026", HeaderFirst: place(4), HeaderLast: place(5), RowsRead: 3, Ended: text("ends_at"), EndedAfter: place(12),
			Columns: []engine.PreviewSheetColumn{
				{Column: "area", Note: "the heading above, in shop"},
				{Column: "shop", Header: text("Shop"), Letter: text("A"), Note: "filled down"},
				{Column: "units", Header: text("Week 1 / Units"), Letter: text("C")},
				{Column: "sold_on", Header: text("Sold on"), Letter: text("E")},
				{Column: "code", Note: "not on the sheet: NULL"},
			},
			NameParts:  []engine.PreviewNamePart{{Column: "month", Value: "2026-11-01"}},
			NotLoaded:  []engine.PreviewFileColumn{{Name: "Buyer's note", Position: 7}},
			HiddenRows: []engine.PreviewRowSpan{{First: 7, Last: 7}}, HiddenColumns: []string{"C"},
			Dropped: []engine.PreviewDropped{{Rule: "blank", Rows: 1}, {Rule: "repeated_header", Rows: 0}, {Rule: "heading", Rows: 1}, {Rule: "drop_rows: Total", Rows: 2}},
			Rows: []engine.PreviewRow{
				{Row: 1, Last: 2, What: "above"},
				{Row: 4, Last: 5, What: "header"},
				{Row: 6, Last: 6, What: "heading", Rule: "area", Text: "Area north", Cells: cells(cellOf("A6", "text", "Area north", ""))},
				{Row: 7, Last: 7, What: "read", Hidden: true, ValuesShown: true, Values: []engine.PreviewSheetValue{
					{Column: "area", Cell: cellOf("A6", "text", "Area north", ""), Became: text("Area north")},
					{Column: "shop", Cell: cellOf("A7", "text", " Kelso Street", ""), Became: text("Kelso Street")},
					{Column: "units", Cell: cellOf("C7", "number", "46328", "dd/mm/yyyy"), Became: text("46328"), DateAsNumber: true},
					{Column: "sold_on", Cell: cellOf("E7", "number", "46328.75", "m/d/yyyy"), Became: text("2026-11-02"), TimeDropped: true, ViewerFormat: true},
					{Column: "code"},
				}},
				{Row: 8, Last: 8, What: "read", ValuesShown: true, Values: []engine.PreviewSheetValue{
					{Column: "area", Cell: cellOf("A6", "text", "Area north", ""), Became: text("Area north")},
					{Column: "shop", Cell: cellOf("A7", "text", " Kelso Street", ""), Became: text("Kelso Street")},
					{Column: "units", Cell: cellOf("C8", "text", "three", ""), Misfit: `"three" is not a number`},
					{Column: "sold_on", Cell: cellOf("E8", "error", "#N/A", "")},
					{Column: "code"},
				}},
				{Row: 9, Last: 9, What: "dropped", Rule: "drop_rows: Total", Cells: cells(cellOf("A9", "text", "Total", ""), cellOf("C9", "number", "12", "#,##0"))},
				{Row: 10, Last: 10, What: "blank"},
				{Row: 11, Last: 11, What: "lacks", Rule: "shop", Cells: cells(cellOf("C11", "number", "4", ""))},
				{Row: 12, Last: 12, What: "read"},
				{Row: 13, Last: 13, What: "end", Rule: "ends_at", Cells: cells(cellOf("A13", "text", "All shops", ""))},
				{Row: 14, Last: 20, What: "below"},
			},
		}},
		Problems: []string{`the data file in/north/sales-2026.xlsx, sheet "Sales Nov 2026": row 11 has no shop`},
	}
}

func TestPreviewGoesThroughAWorkbookRowByRow(t *testing.T) {
	r := runWith(previewEngine{result: workbookPreview()}, "preview", "sales")
	want := `Preview of sales: the excel file in/north/sales-2026.xlsx on the source share.

  COLUMN   DECLARED                LANDS AS
  area     nvarchar(20)            nvarchar(20)
  shop     nvarchar(20)            nvarchar(20)
  units    int                     int
  sold_on  date                    date
  code     nvarchar(10), optional  nvarchar(10)
  region   -                       nvarchar(450)  from the file: its name gives north
  month    date                    date           from the file: a part of the sheet's name
  sheet    -                       nvarchar(31)   from the file: the sheet's name
  at_row   -                       int            from the file: the row's number on its sheet

Sheet "Sales Nov 2026": 3 rows of data read. The header is rows 4 to 5. The table ends after row 12, at the text of ends_at.
Rows dropped, by rule: blank 1, heading 1, drop_rows: Total 2.

  Where its columns are:
    area     -  -                 the heading above, in shop
    shop     A  "Shop"            filled down
    units    C  "Week 1 / Units"
    sold_on  E  "Sold on"
    code     -  -                 not on the sheet: NULL
    month    -  -                 the sheet's name gives 2026-11-01
  Headed and not loaded: "Buyer's note" (G).
  Hidden in the workbook, and loaded as any other: row 7, column C.

  Row by row, each value as the sheet stores it and as it becomes:
    rows 1 to 2: above the header
    rows 4 to 5: the header
    row 6: a heading, "Area north", for area
    row 7 (hidden): read
        area     A6  "Area north"         Area north
        shop     A7  " Kelso Street"      Kelso Street
        units    C7  46328 (dd/mm/yyyy)   46328         the cell is formatted as a date, and its stored number landed
        sold_on  E7  46328.75 (m/d/yyyy)  2026-11-02    its time was dropped; the cell's format shows by the viewer's settings
        code     -   -                    NULL
    row 8: read
        area     A6  "Area north"     Area north
        shop     A7  " Kelso Street"  Kelso Street
        units    C8  "three"          does not fit  "three" is not a number
        sold_on  E8  #N/A             NULL
        code     -   -                NULL
    row 9: dropped by drop_rows: Total:  A9 "Total"  C9 12 (#,##0)
    row 10: blank
    row 11: has no shop, which every_row_has asks of every row: a run fails:  C11 4
    row 12: read, and not among the rows shown
    row 13: the end, by ends_at:  A13 "All shops"
    rows 14 to 20: below the end

The values of the first 2 rows of data are shown, of 3. --records N shows the first N, and --all-records every one.

A run would fail:
  the data file in/north/sales-2026.xlsx, sheet "Sales Nov 2026": row 11 has no shop
`
	if r.code != cli.ExitProblem || r.stdout != want {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s", r.code, r.stdout, want)
	}
}

func TestPreviewWithTableShowsTheTableAndTheRowsNotReadByReason(t *testing.T) {
	r := runWith(previewEngine{result: workbookPreview()}, "preview", "sales", "--table")
	_, sheet, _ := strings.Cut(r.stdout, "  Hidden in the workbook")
	want := `, and loaded as any other: row 7, column C.

  The table:
    ROW  area        shop          units         sold_on     code
    7    Area north  Kelso Street  46328         2026-11-02  NULL
    8    Area north  Kelso Street  does not fit  NULL        NULL
    and 1 row of data not among the rows shown

  Of its values:
    units, row 7 (C7): the cell is formatted as a date, and its stored number landed
    sold_on, row 7 (E7): its time was dropped; the cell's format shows by the viewer's settings
    units, row 8 (C8): "three" is not a number

  Rows not read, by reason:
    above the header                                                 rows 1 to 2
    a heading, for area                                              row 6          A6 "Area north"
    dropped by drop_rows: Total                                      row 9          A9 "Total"  C9 12 (#,##0)
    blank                                                            row 10
    has no shop, which every_row_has asks of every row: a run fails  row 11         C11 4
    the end, by ends_at                                              row 13         A13 "All shops"
    below the end                                                    rows 14 to 20

The values of the first 2 rows of data are shown, of 3. --records N shows the first N, and --all-records every one.

A run would fail:
  the data file in/north/sales-2026.xlsx, sheet "Sales Nov 2026": row 11 has no shop
`
	if sheet != want {
		t.Errorf("the sheet is shown as:\n%s\nwant:\n%s", sheet, want)
	}
	// --table is a workbook's.
	csv := runWith(previewEngine{result: csvPreview()}, "preview", "orders", "--table")
	if csv.code != cli.ExitFailed || !strings.Contains(csv.stderr, "--table shows the table a workbook's sheet gives, and the pipeline orders reads csv files") {
		t.Errorf("--table of a CSV file: exit %d, %s", csv.code, csv.stderr)
	}
}

func TestPreviewShowsTheStoredCellsOfAWorkbookNothingIsDeclaredOf(t *testing.T) {
	result := engine.PreviewResult{
		Pipeline: "sales", Source: "share", Format: "excel", Matched: 2, File: "sales-2026.xlsx", Undeclared: true,
		Sheets: []engine.PreviewSheet{
			{Sheet: "Sales", RowsRead: 40, HiddenColumns: []string{"B", "D:F"}, Rows: []engine.PreviewRow{
				{Row: 1, Last: 1, What: "as_stored", Cells: []engine.PreviewCell{*cellOf("A1", "text", "Sales by shop", "")}},
				{Row: 3, Last: 3, What: "as_stored", Hidden: true, Cells: []engine.PreviewCell{*cellOf("A3", "boolean", "TRUE", ""), *cellOf("B3", "formula with no saved value", "", "")}},
			}},
			{Sheet: "Old", Hidden: true, Cells: text("B:E"), RowsRead: 1},
			{Sheet: "Chart", Note: "a chart sheet, which holds no cells"},
		},
	}
	r := runWith(previewEngine{result: result}, "preview", "sales", "--records", "2")
	want := `Preview of sales: the excel file sales-2026.xlsx on the source share, one of 2 data files that match.

The pipeline declares no columns, so these are the cells of its sheets as the workbook stores them.

Sheet "Sales": 40 rows hold a cell. Hidden: column B, column D:F.
    row 1:  A1 "Sales by shop"
    row 3 (hidden):  A3 TRUE  B3 (formula with no saved value)

Sheet "Old" (hidden), within B:E: 1 row holds a cell.

Sheet "Chart": a chart sheet, which holds no cells.

The first 2 rows that hold a cell are shown, of 41. --records N shows the first N, and --all-records every one.

scoot suggest sales drafts the pipeline's excel block and columns from these cells, for you to check.

Only this file was read. --file names another.
`
	if r.code != cli.ExitOK || r.stdout != want {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s", r.code, r.stdout, want)
	}
}
