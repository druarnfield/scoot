package fileread_test

// The layout keys of a messy sheet (file sources spec #394, section 10;
// issue #415): a header more than one row deep or none at all, a header
// that changes from month to month, columns that do not come from one cell
// of the row, several sheets, and a look narrowed to part of a sheet. The
// workbooks are generated here.

import (
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// letter is a column found by its letter, counted from 1.
func letter(listed string, col int) fileread.Column {
	return placed(columns(listed)[0], col)
}

// finance is a table under merged titles, with a header three rows deep
// that is merged across and down.
func finance() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("P&L").
		Row(2, nil, "Marlow & Finch").
		Row(3, nil, "Profit and loss").
		Row(6, nil, "Code", "Account", "October 2026", nil, nil, nil, "Year to date").
		Row(7, nil, nil, nil, "Actual", "Budget", "Variance", nil, "Actual").
		Row(8, nil, nil, nil, "£000", "£000", "£000", "%", "£000").
		Row(9, nil, "4000", "Wholesale", 1284.5, 1250, 34.5, 0.0276, 12410).
		Row(10, nil, "4010", "Retail", 312, 340, -28, -0.0824, 3207).
		Merge("B2:H2", "B6:B8", "C6:C8", "D6:G6", "F7:G7")
	return b
}

func TestAHeaderOverSeveralRowsIsJoinedTopToBottomAndAMergedCellCountsForEveryColumnItCovers(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "pack.xlsx", finance())
	keys := fileread.ExcelKeys{HeaderRows: 3, EveryRowHas: []string{"code"}}
	read := sheetRead(file, keys, "code nvarchar(4)", "account nvarchar(20)")
	read.Columns = append(read.Columns,
		headed("actual float", "* 20?? / Actual / £000"), headed("budget float", "* 20?? / Budget / £000"),
		headed("variance float", "* 20?? / Variance / £000"), headed("variance_pct float", "* 20?? / Variance / %"),
		headed("ytd float", "Year to date / Actual / £000"))
	same(t, loaded(t, db, read), []string{
		`"4000" | "Wholesale" | 1284.5 | 1250.0 | 34.5 | 0.0276 | 12410.0`,
		`"4010" | "Retail" | 312.0 | 340.0 | -28.0 | -0.0824 | 3207.0`,
	})

	// A column the three rows do not hold is lost by name, with what the
	// nearest rows do name.
	read.Columns = append(read.Columns, headed("ytd_budget float", "Year to date / Budget / £000"))
	refused(t, db, read,
		`the data file pack.xlsx, sheet "P&L", has no column ytd_budget (header: "Year to date / Budget / £000")`,
		`header_rows: 3 reads 3 rows as one header`,
		`the nearest row to one is rows 6 to 8, which name Code, Account, October 2026 / Actual / £000, October 2026 / Budget / £000, October 2026 / Variance / £000, October 2026 / Variance / % and Year to date / Actual / £000`)
}

func TestTheHeaderIsTheLastOfTheRunsOfRowsThatHoldEveryColumn(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	// Every listed column is in the header's first row, so the row above it
	// and that row hold them all as well: the rows of data start below the
	// second all the same.
	b.Sheet("Roster").
		Row(1, "Roster").
		Row(3, "Depot", "Name", "Week 1").
		Row(4, nil, nil, "Mon", "Tue").
		Row(5, "Kelso Street", "A. Trevanion", "E", "L").
		Merge("A3:A4", "B3:B4", "C3:D3")
	read := sheetRead(bookFile(t, "roster.xlsx", b), fileread.ExcelKeys{HeaderRows: 2, EveryRowHas: []string{"name"}}, "depot nvarchar(20)", "name nvarchar(20)")
	read.Columns = append(read.Columns, headed("mon nvarchar(3)", "Week 1 / Mon"), headed("tue nvarchar(3)", "Week 1 / Tue"))
	same(t, loaded(t, db, read), []string{`"Kelso Street" | "A. Trevanion" | "E" | "L"`})
}

func TestTheSecondPassFailsIfItFindsOtherMergedCells(t *testing.T) {
	// The merged cells are read ahead of the rows, and the pass over the
	// rows must find the same: the format reader holds to that (#413), and
	// here a read that needs them asks for them.
	db := duckDB(t)
	b := finance()
	read := sheetRead(bookFile(t, "pack.xlsx", b), fileread.ExcelKeys{HeaderRows: 3, EveryRowHas: []string{"code"}}, "code nvarchar(4)")
	read.Columns = append(read.Columns, headed("budget float", "October 2026 / Budget / £000"))
	same(t, loaded(t, db, read), []string{`"4000" | 1250.0`, `"4010" | 340.0`})
	// With the header read one row deep, no merged cell is asked for and
	// the column over three rows is not found.
	read.Excel.HeaderRows = 1
	refused(t, db, read, `has no column budget (header: "October 2026 / Budget / £000")`)
}

func TestHeaderRowsZeroReadsEveryColumnByItsLetter(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Dump").Row(1, "A-1", 12, "north").Row(2, "A-2", 3, "south").Row(4, "A-3", 40)
	var finished fileread.Finished
	read := fileread.Read{
		Format: "excel", Files: []fileread.DataFile{bookFile(t, "dump.xlsx", b)},
		Excel:        fileread.ExcelKeys{NoHeader: true, EveryRowHas: []string{"order_no"}},
		Columns:      []fileread.Column{letter("region nvarchar(10)", 3), letter("order_no nvarchar(10)", 1), optional(letter("spare int", 5))},
		FileFinished: func(f fileread.Finished) { finished = f },
	}
	same(t, loaded(t, db, read), []string{`"north" | "A-1" | NULL`, `"south" | "A-2" | NULL`, `NULL | "A-3" | NULL`})
	if want := "[{blank 1} {repeated_header 0}]"; fmt.Sprint(finished.Dropped) != want {
		t.Errorf("dropped %v, want %s", finished.Dropped, want)
	}
	read.Columns = append(read.Columns, columns("units int")[0])
	refused(t, db, read, "column units: a sheet table with no header is read by letter, and the column gives no column: the letter it is found by")
}

// exported is a sheet with two columns of one name, one with no header, and
// headers that are not their columns' names.
func exported() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Export").
		Row(1, "Order No", "Net Sales (£)", "Amount", "Amount", nil, "Cust No").
		Row(2, "A-1", 54.5, 10, 12, "north", "C-1").
		Row(3, "A-2", 7.25, 20, 24, "south", "C-2")
	return b
}

func TestHeaderTakesATextAPatternOrAListAndColumnTellsApartTwoColumnsOfOneName(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "export.xlsx", exported())
	keys := fileread.ExcelKeys{EveryRowHas: []string{"order_no"}}
	order := columns("order_no nvarchar(10)")[0]
	read := func(listed ...fileread.Column) fileread.Read {
		r := sheetRead(file, keys)
		r.Columns = append([]fileread.Column{order}, listed...)
		return r
	}
	for name, tc := range map[string]struct {
		column fileread.Column
		want   []string
		fails  string
	}{
		"a text":                    {headed("net float", "Net Sales (£)"), []string{`"A-1" | 54.5`, `"A-2" | 7.25`}, ""},
		"a pattern":                 {headed("net float", "net sales*"), []string{`"A-1" | 54.5`, `"A-2" | 7.25`}, ""},
		"a list":                    {headed("customer nvarchar(5)", "Customer Number", "Cust No"), []string{`"A-1" | "C-1"`, `"A-2" | "C-2"`}, ""},
		"two columns of one name":   {columns("amount int")[0], nil, `the data file export.xlsx, sheet "Export", has two columns for amount in its header, row 1: C and D are both headed "Amount"; `},
		"and the letter says":       {letter("amount int", 4), []string{`"A-1" | 12`, `"A-2" | 24`}, ""},
		"with a header too":         {placed(headed("gbp int", "Amount"), 3), []string{`"A-1" | 10`, `"A-2" | 20`}, ""},
		"both must hold":            {placed(headed("gbp int", "Amount"), 2), nil, `has gbp (header: "Amount") in column C of its header, row 1, headed "Amount", and the entry says column: B: both must hold`},
		"a column with no header":   {letter("region nvarchar(10)", 5), []string{`"A-1" | "north"`, `"A-2" | "south"`}, ""},
		"that has one after all":    {letter("region nvarchar(10)", 6), nil, `has no column region at column: F (which is headed "Cust No") in its header, row 1`},
		"a header where none is":    {placed(headed("region nvarchar(10)", "Region"), 5), nil, `has no column region (header: "Region")`},
		"an optional one elsewhere": {optional(letter("region nvarchar(10)", 6)), []string{`"A-1" | NULL`, `"A-2" | NULL`}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.fails != "" {
				refused(t, db, read(tc.column), tc.fails)
				return
			}
			same(t, loaded(t, db, read(tc.column)), tc.want)
		})
	}
}

func TestFillDownGivesABlankCellTheValueAboveAndANewValueClearsThoseToItsRight(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Roster").
		Row(1, "Depot", "Team", "Name", "Shift").
		Row(2, "Kelso Street", "Inbound", "A. Trevanion", "E").
		Row(3, nil, " ", "R. Oduya").
		Row(4, nil, "Outbound", "J. Whitlock", "N").
		Row(5, "Total", nil, nil, "3").
		Row(6, nil, nil, "S. Farrugia", "").
		// A new depot: the team above is another depot's, and is not carried
		// under this one.
		Row(7, "Tarn Road", nil, "P. Lindqvist", "E").
		Row(8, nil, "Inbound", "K. Abernethy", "L")
	read := sheetRead(bookFile(t, "roster.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"name"}, DropRows: []string{"Total"}},
		"depot nvarchar(20)", "team nvarchar(20)", "name nvarchar(20)", "shift nvarchar(3)")
	read.Columns[0].FillDown, read.Columns[1].FillDown = true, true
	same(t, loaded(t, db, read), []string{
		`"Kelso Street" | "Inbound" | "A. Trevanion" | "E"`,
		`"Kelso Street" | "Inbound" | "R. Oduya" | NULL`,
		`"Kelso Street" | "Outbound" | "J. Whitlock" | "N"`,
		// The row that was dropped gave nothing to fill down, and a column
		// that does not fill down stays empty.
		`"Kelso Street" | "Outbound" | "S. Farrugia" | ""`,
		`"Tarn Road" | NULL | "P. Lindqvist" | "E"`,
		`"Tarn Road" | "Inbound" | "K. Abernethy" | "L"`,
	})
}

func TestAValueFilledDownThatDoesNotFitIsSaidOnceByItsOwnCell(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Roster").Row(1, "Week", "Name").Row(2, "one", "A").Row(3, nil, "B").Row(4, nil, "C").Row(5, 2, "D").Row(6, nil, "E")
	read := sheetRead(bookFile(t, "roster.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"name"}}, "week int", "name nvarchar(5)")
	read.Columns[0].FillDown = true
	refused(t, db, read, "1 value of the data file roster.xlsx does not fit", `roster.xlsx, sheet "Roster", A2: "one"`)
}

// aisles is a count sheet with a heading over each block of rows, the first
// of them above the header.
func aisles() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Count").
		Row(1, "Stock count, Kelso Street").
		Row(3, "Aisle 01 - Ambient").
		Row(4, "Bin", "Item", "Counted").
		Row(5, "01-A-1", "Twine", 118).
		Row(6, nil, "Total", 118).
		Row(8, "Aisle 02 - Hardware", nil, nil, "a note beside the table").
		Row(9, "Bin", "Item", "Counted").
		Row(10, "02-A-1", "Pail", 77).
		Row(11, "Checked by", nil, nil).
		Row(12, "02-A-2", "Rope", 31)
	return b
}

func TestHeadingInTurnsTheSectionHeadingAboveABlockOfRowsIntoAColumn(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "count.xlsx", aisles())
	keys := fileread.ExcelKeys{EveryRowHas: []string{"bin", "item"}, DropRows: []string{"Total"}}
	read := sheetRead(file, keys, "aisle nvarchar(30)", "bin nvarchar(10)", "item nvarchar(20)", "counted int")
	read.Columns[0].HeadingIn, read.Columns[0].Like = "bin", "Aisle *"
	var finished fileread.Finished
	read.FileFinished = func(f fileread.Finished) { finished = f }

	// "Checked by" stands alone in the column too, and does not read like
	// the pattern: it is no heading, and a row without an item fails.
	refused(t, db, read, `the data file count.xlsx, sheet "Count": row 11 has no item`)

	read.Excel.DropRows = append(read.Excel.DropRows, "Checked by")
	same(t, loaded(t, db, read), []string{
		`"Aisle 01 - Ambient" | "01-A-1" | "Twine" | 118`,
		`"Aisle 02 - Hardware" | "02-A-1" | "Pail" | 77`,
		`"Aisle 02 - Hardware" | "02-A-2" | "Rope" | 31`,
	})
	// The heading rows are dropped unasked, and counted: the one above the
	// header is above the table, where no row is counted.
	want := "[{blank 1} {repeated_header 1} {heading 1} {drop_rows: Total 1} {drop_rows: Checked by 1}]"
	if fmt.Sprint(finished.Dropped) != want {
		t.Errorf("dropped %v, want %s", finished.Dropped, want)
	}

	// With no pattern, any row whose only text is in that column is a
	// heading.
	read.Columns[0].Like = ""
	read.Excel.DropRows = []string{"Total"}
	same(t, loaded(t, db, read), []string{
		`"Aisle 01 - Ambient" | "01-A-1" | "Twine" | 118`,
		`"Aisle 02 - Hardware" | "02-A-1" | "Pail" | 77`,
		`"Checked by" | "02-A-2" | "Rope" | 31`,
	})
}

func TestRightOfTakesTheValueBesideALabelAboveTheTable(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Budget").
		Row(1, "Budget 2027").
		Row(2, "Department:", nil, "Warehouse").
		Row(3, "Cost centre:", "CC-210", "ignored").
		Row(4, "As at:", formatted{Number: "46328", Format: "dd/mm/yyyy"}).
		Row(6, "Item", "Jan").
		Row(7, "Agency staff", 4200).
		Row(8, "Department:", 99).
		Row(9, "Training", 1500)
	read := sheetRead(bookFile(t, "budget.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"jan"}},
		"department nvarchar(20)", "cost_centre nvarchar(10)", "as_at date", "item nvarchar(20)", "jan int")
	read.Columns[0].RightOf, read.Columns[1].RightOf, read.Columns[2].RightOf = "department:", "Cost centre:", "As at:"
	same(t, loaded(t, db, read), []string{
		`"Warehouse" | "CC-210" | 2026-11-02 | "Agency staff" | 4200`,
		// A label below the header is a row of the table like any other.
		`"Warehouse" | "CC-210" | 2026-11-02 | "Department:" | 99`,
		`"Warehouse" | "CC-210" | 2026-11-02 | "Training" | 1500`,
	})

	read.Columns[1].RightOf = "Centre:"
	refused(t, db, read, `the data file budget.xlsx, sheet "Budget": no row above the header, which is row 6, holds a cell that reads "Centre:" with a value to its right, where right_of says cost_centre takes its value`)
}

// monthly is a workbook with a sheet for each month, one hidden, and others
// that are no month's.
func monthly() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Read me").Row(1, "Sales by month")
	b.Sheet("Sales 2026-10").Row(1, "Shop", "Units").Row(2, "Shop 1", 4)
	b.Sheet("Sales 2026-11 ").Row(1, "October restated").Row(3, "Shop", "Units").Row(4, "Shop 1", 6).Row(5, "Shop 2", 5)
	b.Sheet("Sales 2026-09").Hide().Row(1, "Shop", "Units").Row(2, "Shop 1", 1)
	b.ChartSheet("Sales chart")
	return b
}

func TestSheetsReadsEveryMatchingSheetAndItsNamePartsAreColumns(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "sales.xlsx", monthly())
	read := sheetRead(file, fileread.ExcelKeys{Sheets: "sales {month}", EveryRowHas: []string{"shop"}}, "shop nvarchar(20)", "units int")
	read.RowColumns = []fileread.RowColumn{
		{Name: "month", From: fileread.SheetPart, Type: "date", Format: "yyyy-MM"},
		{Name: "on_sheet", From: fileread.SheetName}, {Name: "at_row", From: fileread.RowNumber},
	}
	var finished fileread.Finished
	read.FileFinished = func(f fileread.Finished) { finished = f }
	// The hidden sheet and the chart sheet are passed over, each sheet's
	// header is found on its own, and the name part is read as its type.
	same(t, loaded(t, db, read), []string{
		`"Shop 1" | 4 | "2026-10-01" | "Sales 2026-10" | 2`,
		`"Shop 1" | 6 | "2026-11-01" | "Sales 2026-11 " | 4`,
		`"Shop 2" | 5 | "2026-11-01" | "Sales 2026-11 " | 5`,
	})
	if finished.Rows != 3 || fmt.Sprint(finished.Dropped) != "[{blank 0} {repeated_header 0}]" {
		t.Errorf("the file finished with %d rows, dropped %v", finished.Rows, finished.Dropped)
	}

	// A name part as text is the text exactly as the sheet's name has it.
	read.RowColumns = []fileread.RowColumn{{Name: "month", From: fileread.SheetPart, Type: "nvarchar(450)"}}
	same(t, loaded(t, db, read), []string{`"Shop 1" | 4 | "2026-10"`, `"Shop 1" | 6 | "2026-11"`, `"Shop 2" | 5 | "2026-11"`})

	// One that does not fit its type fails, naming the sheet and the text.
	read.RowColumns = []fileread.RowColumn{{Name: "month", From: fileread.SheetPart, Type: "int"}}
	refused(t, db, read, `the data file sales.xlsx, sheet "Sales 2026-10": the name part month of the sheet's name is "2026-10", which is not a whole number written as digits alone (int)`)
}

func TestEveryDataFileMustSatisfyTheSheetRuleOnItsOwn(t *testing.T) {
	db := duckDB(t)
	other := workbooktest.New()
	other.Sheet("Returns").Row(1, "Shop", "Units").Row(2, "Shop 1", 4)
	other.Sheet("Sales 2026-09").Hide().Row(1, "Shop", "Units")
	read := sheetRead(bookFile(t, "sales-11.xlsx", monthly()), fileread.ExcelKeys{Sheets: "Sales {month}", EveryRowHas: []string{"shop"}}, "shop nvarchar(20)", "units int")
	read.Files = append(read.Files, bookFile(t, "sales-12.xlsx", other))
	refused(t, db, read,
		`the data file sales-12.xlsx has no sheet that sheets: "Sales {month}" fits: it has "Returns" and "Sales 2026-09" (hidden)`,
		`a pattern passes over a sheet that is hidden or holds no cells, and "Sales 2026-09" is hidden`)

	// A sheet's name that fits in more than one way fails, with two of the
	// readings.
	two := workbooktest.New()
	two.Sheet("North - East - 2026").Row(1, "Shop", "Units")
	read = sheetRead(bookFile(t, "regions.xlsx", two), fileread.ExcelKeys{Sheets: "{region} - {year}", EveryRowHas: []string{"shop"}}, "shop nvarchar(20)")
	refused(t, db, read, `the data file regions.xlsx has the sheet "North - East - 2026", whose name fits sheets: "{region} - {year}" in more than one way: region as "North" and year as "East - 2026" or region as "North - East" and year as "2026"; scoot picks neither`)

	// A pattern that is a sheet's own name reads that sheet, hidden or not.
	read = sheetRead(bookFile(t, "sales.xlsx", monthly()), fileread.ExcelKeys{Sheets: "sales 2026-09", EveryRowHas: []string{"shop"}}, "shop nvarchar(20)", "units int")
	same(t, loaded(t, db, read), []string{`"Shop 1" | 1`})
}

// dashboard is one sheet that holds several tables: two side by side, and
// one below them that an Excel table and a name each mark out.
func dashboard() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Week 45").
		Row(1, nil, "Operations, week 45").
		Row(3, nil, "Depot", "Orders", nil, "Ref", "Depot").
		Row(4, nil, "Kelso Street", 1412, nil, "INC-1", "Tarn Road").
		Row(5, nil, "Tarn Road", 906, nil, "INC-2", "Kelso Street").
		Row(6, nil, "All depots", 2318, nil, "INC-3", "Pier Nine").
		Row(9, nil, "Carrier", "Parcels", "Cost").
		Row(10, nil, "Swiftway", 410, 2050.5).
		Row(11, nil, "Own van", 90, 0).
		Row(12, nil, "Carriers", 2, 2050.5).
		Row(14, nil, "Carrier", "Parcels", "Cost").
		Row(15, nil, "Not in the table", 1, 1).
		Table("Carriers", "B9:D12", true).
		Name("CarrierSpend", "'Week 45'!$B$9:$D$11")
	b.Sheet("Other").Row(1, "Carrier", "Parcels").Row(2, "Elsewhere", 7).Name("CarrierSpend", "Other!$A$1:$B$2")
	b.Name("Depots", "'Week 45'!$B$3:$C$5").Name("Broken", "#REF!")
	return b
}

func TestSeveralTablesOnOneSheetAreReadEachByItsOwnRange(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "ops.xlsx", dashboard())
	depots := sheetRead(file, fileread.ExcelKeys{Sheet: "Week 45", Range: "B:C", EveryRowHas: []string{"depot"}, EndsAt: "All depots"}, "depot nvarchar(20)", "orders int")
	same(t, loaded(t, db, depots), []string{`"Kelso Street" | 1412`, `"Tarn Road" | 906`})
	// The other table has a column of the same name, and is read by its own
	// columns of the sheet: the first table's rows and its total are not
	// looked at.
	incidents := sheetRead(file, fileread.ExcelKeys{Sheet: "Week 45", Range: "E3:F6", EveryRowHas: []string{"ref"}}, "ref nvarchar(10)", "depot nvarchar(20)")
	same(t, loaded(t, db, incidents), []string{`"INC-1" | "Tarn Road"`, `"INC-2" | "Kelso Street"`, `"INC-3" | "Pier Nine"`})
	// Rows alone.
	carriers := sheetRead(file, fileread.ExcelKeys{Sheet: "Week 45", Range: "9:11", EveryRowHas: []string{"carrier"}}, "carrier nvarchar(20)", "cost float")
	same(t, loaded(t, db, carriers), []string{`"Swiftway" | 2050.5`, `"Own van" | 0.0`})
	// A column by its letter is the sheet's letter, and must be one of the
	// cells looked in.
	carriers.Excel.Range = "B9:D11"
	carriers.Columns = append(carriers.Columns, letter("parcels int", 3), letter("ref nvarchar(10)", 5))
	refused(t, db, carriers, `the data file ops.xlsx, sheet "Week 45": ref is given column: E, which is outside the cells looked in`)
	carriers.Columns = carriers.Columns[:3]
	same(t, loaded(t, db, carriers), []string{`"Swiftway" | 2050.5 | 410`, `"Own van" | 0.0 | 90`})
}

func TestAnExcelTableOrANamedRangeNarrowsWhereScootLooksAndRowsCanStillBeDroppedInsideIt(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "ops.xlsx", dashboard())
	listed := []string{"carrier nvarchar(20)", "parcels int"}
	// The table's totals row is left out unasked, under a rule of its own
	// (entry 4 of the owner's rulings on the fix pass), and any other row
	// of the table is dropped as any row is.
	table := sheetRead(file, fileread.ExcelKeys{ExcelTable: "carriers", EveryRowHas: []string{"carrier"}}, listed...)
	same(t, loaded(t, db, table), []string{`"Swiftway" | 410`, `"Own van" | 90`})
	var finished fileread.Finished
	table.FileFinished = func(f fileread.Finished) { finished = f }
	table.Excel.DropRows = []string{"Own*"}
	same(t, loaded(t, db, table), []string{`"Swiftway" | 410`})
	if want := "[{blank 0} {repeated_header 0} {drop_rows: Own* 1} {totals_row 1}]"; fmt.Sprint(finished.Dropped) != want {
		t.Errorf("dropped %v, want %s", finished.Dropped, want)
	}
	table.Excel.ExcelTable = "Spend"
	refused(t, db, table, `the data file ops.xlsx has no Excel table "Spend": it has Carriers on sheet "Week 45"`)

	// A name of the whole workbook says its sheet and its cells.
	named := sheetRead(file, fileread.ExcelKeys{NamedRange: "depots", EveryRowHas: []string{"depot"}}, "depot nvarchar(20)", "orders int")
	same(t, loaded(t, db, named), []string{`"Kelso Street" | 1412`, `"Tarn Road" | 906`})
	for name, want := range map[string]string{
		"Spend":        `the data file ops.xlsx has no range named "Spend": it has CarrierSpend, Depots and Broken`,
		"Broken":       `the data file ops.xlsx has the name Broken, and it refers to #REF!, which is not one block of one sheet's cells`,
		"CarrierSpend": `the data file ops.xlsx has 2 ranges named "CarrierSpend", each on a sheet of its own: say which with sheet, or read them all with sheets`,
	} {
		named.Excel.NamedRange = name
		refused(t, db, named, want)
	}
	// A name that is a sheet's own is read on the sheet the block picks, and
	// on every sheet that sheets picks.
	local := sheetRead(file, fileread.ExcelKeys{Sheet: "Week 45", NamedRange: "CarrierSpend", EveryRowHas: []string{"carrier"}}, listed...)
	same(t, loaded(t, db, local), []string{`"Swiftway" | 410`, `"Own van" | 90`})
	local.Excel.Sheet, local.Excel.Sheets = "", "*e*"
	same(t, loaded(t, db, local), []string{`"Swiftway" | 410`, `"Own van" | 90`, `"Elsewhere" | 7`})
	local.Excel.NamedRange = "Depots"
	refused(t, db, local, `the data file ops.xlsx has the name Depots, which refers to the sheet "Week 45" and not to "Other", the sheet the excel block picks`)
}
