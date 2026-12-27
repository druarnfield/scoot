package fileread_test

// A workbook's sheet table read into an extract table (file sources spec
// #394, sections 7 and 10; ADRs 0026 and 0027): the sheet the excel block
// picks, the header found wherever it is, the rows its rules keep, and every
// cell's stored value converted by the one conversion. The workbooks are
// generated here.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

type (
	formatted = workbooktest.Formatted
	errCell   = workbooktest.Err
)

// bookFile writes a workbook as a data file.
func bookFile(t testing.TB, name string, b *workbooktest.Book) fileread.DataFile {
	t.Helper()
	return dataFile(t, name, string(b.Bytes()))
}

// sheetRead is the read of one workbook's sheet table.
func sheetRead(file fileread.DataFile, keys fileread.ExcelKeys, listed ...string) fileread.Read {
	return fileread.Read{Format: "excel", Files: []fileread.DataFile{file}, Excel: keys, Columns: columns(listed...)}
}

// loaded reads a sheet table and gives the extract table's rows, without
// the line of its columns.
func loaded(t *testing.T, db *duck.DB, read fileread.Read) []string {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), "DROP TABLE IF EXISTS sheet"); err != nil {
		t.Fatal(err)
	}
	if _, err := read.Into(context.Background(), db, "sheet"); err != nil {
		t.Fatalf("the read failed: %v", err)
	}
	return staged(t, db, "sheet")[1:]
}

// refused reads a sheet table that must fail, and checks what the failure
// says and that it left no extract table.
func refused(t *testing.T, db *duck.DB, read fileread.Read, wants ...string) {
	t.Helper()
	_, err := read.Into(context.Background(), db, "refused")
	if err == nil {
		t.Fatalf("the read passed, want a failure that says %s", wants[0])
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("got  %v\nwant a failure that says %s", err, want)
		}
	}
	if tableExists(t, db, "refused") {
		t.Error("a failed read left an extract table")
	}
}

// ordersBook is a plain sheet table under a title, with a note beside it.
func ordersBook() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Orders").
		Row(1, "Orders, November 2026").
		Row(3, "Order No", "Ordered", "Units", "Net Amount", "Paid", nil, "Notes").
		Row(4, "A-1", formatted{Number: "46328", Format: "dd/mm/yyyy"}, 12, 54.5, true, nil, "ask Priya").
		Row(5, "A-2 ", formatted{Number: "46329.385416666664", Format: "dd/mm/yyyy hh:mm"}, 3, 56.970000000000006, false)
	return b
}

func TestAPlainSheetTableLoadsEachCellConvertedByItsColumnsType(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "2026/orders-11.xlsx", ordersBook())
	var finished []fileread.Finished
	read := sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"order_no"}},
		"order_no nvarchar(20)", "ordered date", "units int", "net_amount decimal(18,2)", "paid bit")
	read.FileFinished = func(f fileread.Finished) { finished = append(finished, f) }
	rows, err := read.Into(context.Background(), db, "orders")
	if err != nil || rows != 2 {
		t.Fatalf("read %d rows, %v; want 2", rows, err)
	}
	same(t, staged(t, db, "orders"), []string{
		"order_no VARCHAR, ordered DATE, units INTEGER, net_amount DECIMAL(18,2), paid BOOLEAN",
		`"A-1" | 2026-11-02 | 12 | 54.50 | true`,
		`"A-2" | 2026-11-03 | 3 | 56.97 | false`,
	})
	if len(finished) != 1 || finished[0].File != "2026/orders-11.xlsx" || finished[0].Rows != 2 || finished[0].Bytes != file.Size {
		t.Errorf("the files finished are %+v, want the workbook once with 2 rows and %d bytes", finished, file.Size)
	}
}

func TestTheSheetIsPickedByNameOrByAPatternThatFitsExactlyOne(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Sales Nov-26").Row(1, "Shop").Row(2, "november")
	b.Sheet("Notes ").Row(1, "Shop").Row(2, "notes")
	b.Sheet("Sales Old").Hide().Row(1, "Shop").Row(2, "hidden")
	b.ChartSheet("Sales Chart")
	file := bookFile(t, "sales.xlsx", b)
	pick := func(sheet string) fileread.Read {
		return sheetRead(file, fileread.ExcelKeys{Sheet: sheet, EveryRowHas: []string{"shop"}}, "shop nvarchar(20)")
	}
	for sheet, want := range map[string]string{
		"Sales Nov-26": "november",
		"sales nov-26": "november", // Excel tells no two names apart by case
		"Notes":        "notes",    // nor by the spaces around one
		"Sales ???-??": "november",
		// A pattern passes over the hidden sheet and the chart sheet.
		"Sales *": "november",
		"N*":      "notes",
		// An exact name does not pass over a hidden sheet.
		"Sales Old": "hidden",
	} {
		same(t, loaded(t, db, pick(sheet)), []string{`"` + want + `"`})
	}
	refused(t, db, pick("Stock"), `the data file sales.xlsx has no sheet that sheet: "Stock" fits: it has "Sales Nov-26", "Notes ", "Sales Old" (hidden) and "Sales Chart" (a chart sheet)`)
	refused(t, db, pick("*s*"), `the data file sales.xlsx has 2 sheets that sheet: "*s*" fits, "Sales Nov-26" and "Notes ", and a pipeline reads exactly one`)
	refused(t, db, pick("Sales Chart"), `the data file sales.xlsx has "Sales Chart" as a chart sheet, which is not a sheet a pipeline can read`)
	refused(t, db, pick("*Old"), `has no sheet that sheet: "*Old" fits`, `"Sales Old" is hidden: a hidden sheet is read by its exact name`)
	refused(t, db, pick("*Chart"), `"Sales Chart" is a chart sheet`)
}

func TestWithNoSheetKeyTheWorkbookMustHoldExactlyOneSheetAPipelineCanRead(t *testing.T) {
	db := duckDB(t)
	keys := fileread.ExcelKeys{EveryRowHas: []string{"shop"}}
	one := workbooktest.New()
	one.ChartSheet("Chart")
	one.Sheet("Whatever").Row(1, "Shop").Row(2, "only")
	same(t, loaded(t, db, sheetRead(bookFile(t, "one.xlsx", one), keys, "shop nvarchar(20)")), []string{`"only"`})

	two := workbooktest.New()
	two.Sheet("Export").Row(1, "Shop").Row(2, "a")
	two.Sheet("Pivot").Hide().Row(1, "Shop").Row(2, "b")
	refused(t, db, sheetRead(bookFile(t, "two.xlsx", two), keys, "shop nvarchar(20)"),
		`the data file two.xlsx holds 2 sheets a pipeline can read, and the excel block gives no sheet to say which: it has "Export" and "Pivot" (hidden)`)

	none := workbooktest.New()
	none.ChartSheet("Chart")
	refused(t, db, sheetRead(bookFile(t, "none.xlsx", none), keys, "shop nvarchar(20)"),
		`the data file none.xlsx holds no sheet a pipeline can read: it has "Chart" (a chart sheet)`)
}

func TestTheHeaderIsTheRowThatHoldsEveryListedColumnThatIsNotOptional(t *testing.T) {
	db := duckDB(t)
	keys := fileread.ExcelKeys{EveryRowHas: []string{"customer_no"}}
	listed := []string{"region nvarchar(10)", "customer_no nvarchar(10)", "channel nvarchar(10)", "units int"}
	optional := func(read fileread.Read) fileread.Read {
		read.Columns[2].Optional = true
		return read
	}
	// The header moves down a row from one month to the next, its columns
	// change places, and a title above it names one of them.
	september := workbooktest.New()
	september.Sheet("Sales").
		Row(1, "Regional sales").
		Row(2, "Units", "by region").
		Row(4, "Region", "Customer-No", "Customer", "Units").
		Row(5, "North", "C0114", "Quill & Sons", 40)
	october := workbooktest.New()
	october.Sheet("Sales").
		Row(1, "Regional sales").
		Row(3, "Excludes staff sales").
		Row(5, "UNITS", "Channel", "Region", "customer\nno").
		Row(6, 41, "Counter", "North", "C0114")
	same(t, loaded(t, db, optional(sheetRead(bookFile(t, "sales-09.xlsx", september), keys, listed...))), []string{`"North" | "C0114" | NULL | 40`})
	same(t, loaded(t, db, optional(sheetRead(bookFile(t, "sales-10.xlsx", october), keys, listed...))), []string{`"North" | "C0114" | "Counter" | 41`})

	// A column that is not optional and is lost fails, by name.
	refused(t, db, sheetRead(bookFile(t, "sales-09.xlsx", september), keys, listed...),
		`the data file sales-09.xlsx, sheet "Sales", has no column channel: the header is the row that holds every listed column that is not optional, and the nearest row to one is row 4, which names Region, Customer-No, Customer and Units`)
	lost := sheetRead(bookFile(t, "sales-10.xlsx", october), keys, append(listed, "net_sales money", "invoice_date date")...)
	refused(t, db, lost, `has no column net_sales or invoice_date`, `the nearest row to one is row 5`)

	titles := workbooktest.New()
	titles.Sheet("Sales").Row(1, "Regional sales").Row(2, 2026, true)
	refused(t, db, sheetRead(bookFile(t, "titles.xlsx", titles), keys, listed...),
		`the data file titles.xlsx, sheet "Sales", has no header: no row of it holds a header of any listed column (region, customer_no, channel, units)`)

	twice := workbooktest.New()
	twice.Sheet("Sales").Row(2, "Region", "Amount", "Customer No", "Units", "amount", "Channel", "Channel")
	refused(t, db, sheetRead(bookFile(t, "twice.xlsx", twice), keys, listed...),
		`the data file twice.xlsx, sheet "Sales", has two columns for channel in its header, row 2: F and G are both headed "Channel"`)
}

// stock is a sheet laid out for printing: its header again on each page,
// subtotals, blank rows, a grand total and a note below it.
func stock() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Count").
		Row(1, "Stock count").
		Row(3, "Bin", "Item", "Counted").
		Row(4, "01-A-1", "Twine, 500 m", 118).
		Row(5, "01-A-2", "Hessian sack", 940).
		Row(6, "Total aisle 01", nil, 1058).
		Row(8, " ", "", nil, "a note beside the table").
		Row(9, "Bin", "Item", "Counted").
		Row(10, "02-A-1", "Galvanised pail", 77).
		Row(11, "02-A-2", "Total Clean degreaser", 31).
		Row(12, "TOTAL  aisle 02", nil, 108).
		Row(13, "Grand total", nil, 1166).
		Row(15, "Counted by", "R. Okafor")
	return b
}

func TestBlankRowsAndRepeatsOfTheHeaderAreDroppedUnaskedAndDropRowsDropsTheRest(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "stock.xlsx", stock())
	keys := fileread.ExcelKeys{EveryRowHas: []string{"bin", "item"}, DropRows: []string{"Subtotal*", "total aisle ??"}, EndsAt: "Grand Total"}
	read := sheetRead(file, keys, "bin nvarchar(10)", "item nvarchar(40)", "counted int")
	var finished fileread.Finished
	read.FileFinished = func(f fileread.Finished) { finished = f }
	same(t, loaded(t, db, read), []string{
		`"01-A-1" | "Twine, 500 m" | 118`,
		`"01-A-2" | "Hessian sack" | 940`,
		`"02-A-1" | "Galvanised pail" | 77`,
		// An item whose name begins with Total is no total row.
		`"02-A-2" | "Total Clean degreaser" | 31`,
	})
	// Row 7 is not in the sheet at all, and row 8 holds only spaces and
	// empty text in the columns read.
	want := []fileread.Dropped{{Rule: "blank", Rows: 2}, {Rule: "repeated_header", Rows: 1}, {Rule: "drop_rows: Subtotal*", Rows: 0}, {Rule: "drop_rows: total aisle ??", Rows: 2}}
	if fmt.Sprint(finished.Dropped) != fmt.Sprint(want) || finished.RowsDropped() != 5 || finished.Rows != 4 {
		t.Errorf("the file finished with %d rows, %d dropped, %+v\nwant 4 rows, 5 dropped, %+v", finished.Rows, finished.RowsDropped(), finished.Dropped, want)
	}
}

func TestARowWithoutAColumnOfEveryRowHasFailsGivingOnlyItsNumberAndTheColumn(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "stock.xlsx", stock())
	listed := []string{"bin nvarchar(10)", "item nvarchar(40)", "counted int"}
	read := sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"bin", "item"}, EndsAt: "Grand total"}, listed...)
	_, err := read.Into(context.Background(), db, "refused")
	want := `the data file stock.xlsx, sheet "Count": row 6 has no item and row 12 has no item. every_row_has says every row of data holds it: ` +
		`a row that is not data is dropped by a text of drop_rows, and rows below the table are left out by ends_at or ends_at_blank_row`
	if err == nil || err.Error() != want {
		t.Errorf("got  %v\nwant %s", err, want)
	}
	// So that a whole row never reaches a log.
	for _, cell := range []string{"Total aisle", "1058", "108"} {
		if err != nil && strings.Contains(err.Error(), cell) {
			t.Errorf("the failure holds %q, a cell of the row", cell)
		}
	}
	if tableExists(t, db, "refused") {
		t.Error("a failed read left an extract table")
	}

	// More than five are counted.
	many := workbooktest.New()
	s := many.Sheet("Count").Row(1, "Bin", "Item")
	for n := 2; n <= 9; n++ {
		s.Row(n, "x")
	}
	refused(t, db, sheetRead(bookFile(t, "many.xlsx", many), fileread.ExcelKeys{EveryRowHas: []string{"item"}}, "bin nvarchar(10)", "item nvarchar(40)"),
		`row 2 has no item, row 3 has no item, row 4 has no item, row 5 has no item and row 6 has no item, and 3 rows more.`)
}

func TestEndsAtMustBeFoundAndEndsAtBlankRowEndsTheTableAtTheFirstBlankRow(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "stock.xlsx", stock())
	listed := []string{"bin nvarchar(20)", "counted int"}

	// The text is found whatever its case, and with wildcards.
	for _, at := range []string{"Total aisle 01", "total*"} {
		keys := fileread.ExcelKeys{EveryRowHas: []string{"bin"}, EndsAt: at}
		same(t, loaded(t, db, sheetRead(file, keys, listed...)), []string{`"01-A-1" | 118`, `"01-A-2" | 940`})
	}
	refused(t, db, sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"bin"}, EndsAt: "All shops"}, listed...),
		`the data file stock.xlsx, sheet "Count": no cell below the header, which is row 3, reads "All shops", where ends_at says the table ends`)

	// Row 7, which the sheet does not hold, is the first blank row. What
	// stands below it is not read, and so cannot fail.
	var finished fileread.Finished
	read := sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"bin", "counted"}, EndsAtBlankRow: true}, listed...)
	read.FileFinished = func(f fileread.Finished) { finished = f }
	same(t, loaded(t, db, read), []string{`"01-A-1" | 118`, `"01-A-2" | 940`, `"Total aisle 01" | 1058`})
	if finished.RowsDropped() != 0 {
		t.Errorf("%d rows were dropped, want none: rows below the table's end are not read", finished.RowsDropped())
	}

	// A row of spaces and empty text ends it as a row that is not there does.
	spaced := workbooktest.New()
	spaced.Sheet("Count").Row(1, "Bin", "Counted").Row(2, "a", 1).Row(3, "  ", "", "beside").Row(4, "b", 2)
	same(t, loaded(t, db, sheetRead(bookFile(t, "spaced.xlsx", spaced), fileread.ExcelKeys{EveryRowHas: []string{"bin"}, EndsAtBlankRow: true}, listed...)),
		[]string{`"a" | 1`})
}

func TestABlankCellIsOneThatIsNotThereOrHoldsEmptyTextOrOnlySpaces(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Stock").Row(1, "Bin", "Item", "Counted").
		Row(2, "a", "twine", 1).
		Row(3, "b", "", 2).
		Row(4, "c", " \u00a0 ", 3).
		Row(5, "d", nil, 4).
		Row(6, "e", 0, 5)
	file := bookFile(t, "stock.xlsx", b)
	listed := []string{"bin nvarchar(5)", "item nvarchar(10)", "counted int"}
	// For every_row_has all three are blank, and a nought is not.
	refused(t, db, sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"item"}}, listed...),
		`row 3 has no item, row 4 has no item and row 5 has no item. every_row_has`)
	// As a value, a cell that is not there is NULL whatever the type, and
	// one of empty text or of spaces is empty text in a text column and
	// NULL in any other.
	text := sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"bin"}, EndsAt: "e"}, "bin nvarchar(5)", "item nvarchar(10)")
	same(t, loaded(t, db, text), []string{`"a" | "twine"`, `"b" | ""`, `"c" | ""`, `"d" | NULL`})
	b = workbooktest.New()
	b.Sheet("Stock").Row(1, "Bin", "Counted").Row(2, "a", "").Row(3, "b", "  ").Row(4, "c").Row(5, "d", " 7 ")
	same(t, loaded(t, db, sheetRead(bookFile(t, "stock.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"bin"}}, "bin nvarchar(5)", "counted int")),
		[]string{`"a" | NULL`, `"b" | NULL`, `"c" | NULL`, `"d" | 7`})
}

func TestStoredValuesAreConvertedAsTheirColumnsTypeTakesThem(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Roster").
		Row(1, "Name", "Day", "Start", "Hours", "On Call", "Rate", "Badge", "Seen").
		// A date serial, a time of day, a duration over 24 hours, a boolean
		// cell, a number that Excel shows as 12.1, and text that is trimmed.
		Row(2, " Ada  ", formatted{Number: "46328", Format: "ddd"}, formatted{Number: "0.385416666666667", Format: "h:mm"},
			formatted{Number: "3.1875", Format: "[h]:mm"}, true, 12.100000000000001, "0042 ", formatted{Number: "46328.75", Format: "dd/mm/yyyy hh:mm"}).
		// Dates and numbers typed as text, and a stored number that is 1 or 0.
		Row(3, "Ben", "2026-11-03", "09:15", "7:30", 0, "12.5", "0043", "2026-11-03 08:30:00")
	keys := fileread.ExcelKeys{EveryRowHas: []string{"name"}}
	read := sheetRead(bookFile(t, "roster.xlsx", b), keys, "name nvarchar(20)", "day date", "start time(0)", "hours decimal(9,2)",
		"on_call bit", "rate decimal(9,2)", "badge varchar(10)", "seen datetime2(0)")
	read.Columns[3].Keys.Duration = "hours"
	same(t, loaded(t, db, read), []string{
		`"Ada" | 2026-11-02 | 09:15:00 | 76.50 | true | 12.10 | "0042" | 2026-11-02 18:00:00`,
		`"Ben" | 2026-11-03 | 09:15:00 | 7.50 | false | 12.50 | "0043" | 2026-11-03 08:30:00`,
	})
}

func TestTheWorkbooksDateSystemIsHonouredAndAStrictWorkbooksDateCellLoads(t *testing.T) {
	db := duckDB(t)
	keys := fileread.ExcelKeys{EveryRowHas: []string{"sku"}}
	old := workbooktest.New()
	old.Date1904 = true
	old.Sheet("Prices").Row(1, "SKU", "Effective From").Row(2, "TW-500", formatted{Number: "44742", Format: "d mmm yyyy"}).Row(3, "HS-001", 0)
	same(t, loaded(t, db, sheetRead(bookFile(t, "prices-1904.xlsx", old), keys, "sku varchar(10)", "effective_from date")),
		[]string{`"TW-500" | 2026-07-01`, `"HS-001" | 1904-01-01`})

	strict := workbooktest.New()
	strict.Strict = true
	strict.Sheet("Prices").Row(1, "SKU", "Effective From", "Serial").
		Row(2, "TW-500", workbooktest.ISO("2026-07-01"), workbooktest.ISO("2026-07-01T12:00:00"))
	same(t, loaded(t, db, sheetRead(bookFile(t, "prices-strict.xlsx", strict), keys, "sku varchar(10)", "effective_from date", "serial decimal(9,2)")),
		[]string{`"TW-500" | 2026-07-01 | 46204.50`})
}

func TestSerialsFalseSaysNoStoredNumberOfTheColumnIsASerial(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Orders").Row(1, "Order", "Due").Row(2, "A-1", 261227).Row(3, "A-2", "271227")
	file := bookFile(t, "orders.xlsx", b)
	read := sheetRead(file, fileread.ExcelKeys{EveryRowHas: []string{"order"}}, "order varchar(5)", "due date")
	read.Columns[1].Keys.Formats = []string{"yyMMdd"}
	refused(t, db, read, `due: 1 value does not fit date. orders.xlsx, sheet "Orders", B2: "261227" can be read as two different dates or times`)
	read.Columns[1].Keys.NoSerials = true
	same(t, loaded(t, db, read), []string{`"A-1" | 2026-12-27`, `"A-2" | 2027-12-27`})
}

func TestAFormulaGivesItsSavedValueAndOneWithNoneFails(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Rebates").Row(1, "Customer", "Sales", "Rebate", "Band").
		Row(2, "Quill & Sons", 1200, workbooktest.Formula{Saved: 60.0}, workbooktest.Formula{Saved: "A"}).
		Row(3, "Larkfield Mills", 800, workbooktest.Formula{Saved: 40.0}, workbooktest.Formula{Saved: "B"})
	keys := fileread.ExcelKeys{EveryRowHas: []string{"customer"}}
	listed := []string{"customer nvarchar(40)", "sales int", "rebate decimal(9,2)", "band char(1)"}
	same(t, loaded(t, db, sheetRead(bookFile(t, "rebates.xlsx", b), keys, listed...)),
		[]string{`"Quill & Sons" | 1200 | 60.00 | "A"`, `"Larkfield Mills" | 800 | 40.00 | "B"`})

	b = workbooktest.New()
	b.Sheet("Rebates").Row(1, "Customer", "Sales", "Rebate", "Band").
		Row(2, "Quill & Sons", 1200, workbooktest.Unsaved{}, workbooktest.Unsaved{}).
		Row(3, "Larkfield Mills", 800, workbooktest.Unsaved{}, "B")
	refused(t, db, sheetRead(bookFile(t, "rebates.xlsx", b), keys, listed...),
		`3 values of the data file rebates.xlsx do not fit the types its columns declare.`,
		`rebate: 2 values do not fit decimal(9,2). rebates.xlsx, sheet "Rebates", C2: the cell's formula has no saved value: open the workbook in Excel and save it. rebates.xlsx, sheet "Rebates", C3: the cell's formula has no saved value`,
		`band: 1 value does not fit char(1). rebates.xlsx, sheet "Rebates", D2: the cell's formula has no saved value`)
}

func TestAnErrorCellFailsUnlessItsTextIsANullWord(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Export").Row(1, "Order", "Region", "Amount").
		Row(2, "A-1", errCell("#N/A"), errCell("#VALUE!")).
		Row(3, "A-2", "North", "-").
		Row(4, "A-3", "NULL", 0)
	keys := fileread.ExcelKeys{EveryRowHas: []string{"order"}}
	read := sheetRead(bookFile(t, "export.xlsx", b), keys, "order varchar(5)", "region nvarchar(10)", "amount money")
	refused(t, db, read,
		`region: 1 value does not fit nvarchar(10). export.xlsx, sheet "Export", B2: "#N/A" is an error cell; declare null_words: ["#N/A"].`,
		`amount: 2 values do not fit money. export.xlsx, sheet "Export", C2: "#VALUE!" is an error cell; declare null_words: ["#VALUE!"]. export.xlsx, sheet "Export", C3: "-" is not a number`)
	// The null words of the excel block take Excel's errors too. A stored 0
	// is matched by its digits, so "-" does not make it NULL.
	read.Block.NullWords = []string{"#N/A", "#value!", "-", "null"}
	same(t, loaded(t, db, read), []string{`"A-1" | NULL | NULL`, `"A-2" | "North" | NULL`, `"A-3" | NULL | 0.0000`})
}

func TestATextColumnOverANumberCellFailsSayingTheNumberAsShownIsNotBuilt(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Export").Row(1, "Order No", "EAN").
		Row(2, "0010441", "9312350001234").
		Row(3, formatted{Number: "10442", Format: "0000000"}, 9312350004518)
	read := sheetRead(bookFile(t, "export.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"order_no"}}, "order_no nvarchar(20)", "ean varchar(13)")
	const why = "is a stored number, and a text column loads a number as the cell shows it, which this engine does not yet build"
	refused(t, db, read,
		`order_no: 1 value does not fit nvarchar(20). export.xlsx, sheet "Export", A3: "10442" `+why,
		`ean: 1 value does not fit varchar(13). export.xlsx, sheet "Export", B3: "9312350004518" `+why)
}

func TestAValueThatDoesNotFitIsReportedByDataFileSheetAndCellOverTheWholeFileSet(t *testing.T) {
	db := duckDB(t)
	month := func(name string, units ...any) fileread.DataFile {
		b := workbooktest.New()
		s := b.Sheet("Sales "+name).Row(2, nil, nil, "Shop", "Units")
		for i, u := range units {
			s.Row(3+i, nil, nil, fmt.Sprintf("Shop %d", i+1), u)
		}
		return bookFile(t, "sales-"+name+".xlsx", b)
	}
	read := fileread.Read{
		Format: "excel", Excel: fileread.ExcelKeys{Sheet: "Sales *", EveryRowHas: []string{"shop"}},
		Files:   []fileread.DataFile{month("10", 4, "five", 6), month("11", "1,200", 7, "n/a", 2.5)},
		Columns: columns("shop nvarchar(20)", "units int!"),
	}
	_, err := read.Into(context.Background(), db, "sales")
	var misfit *fileread.MisfitError
	if !errors.As(err, &misfit) {
		t.Fatalf("got %v, want the failure of values that do not fit", err)
	}
	want := `4 values of the 2 data files read do not fit the types their columns declare. units: 4 values do not fit int. ` +
		`sales-10.xlsx, sheet "Sales 10", D4: "five" is not a number written as digits, with a sign before them, one point and an exponent at most. ` +
		`sales-11.xlsx, sheet "Sales 11", D3: "1,200" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ",". ` +
		`sales-11.xlsx, sheet "Sales 11", D5: "n/a" is not a number written as digits, with a sign before them, one point and an exponent at most. ` +
		`sales-11.xlsx, sheet "Sales 11", D6: "2.5" is not a whole number.`
	if err.Error() != want {
		t.Errorf("got  %v\nwant %s", err, want)
	}
	if tableExists(t, db, "sales") {
		t.Error("a failed read left an extract table")
	}

	// A cell that is not there in a column declared nullable: false.
	gap := workbooktest.New()
	gap.Sheet("Sales").Row(1, "Shop", "Units").Row(2, "Shop 1")
	refused(t, db, fileread.Read{
		Format: "excel", Excel: fileread.ExcelKeys{EveryRowHas: []string{"shop"}},
		Files: []fileread.DataFile{bookFile(t, "gap.xlsx", gap)}, Columns: columns("shop nvarchar(20)", "units int!"),
	}, `units: 1 value does not fit int. gap.xlsx, sheet "Sales", B2: there is no value, and the column is declared nullable: false.`)
}

func TestHiddenAndFilteredOutRowsAndColumnsAreLoaded(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Roster").HideColumns(2, 2).
		Row(1, "Name", "Employee No", "Depot").
		Row(2, "Ada", 1041, "North").
		HiddenRow(3, "Ben", 1042, "South").
		Row(4, "Cy", 1043, "North")
	read := sheetRead(bookFile(t, "roster.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"name"}}, "name nvarchar(20)", "employee_no int", "depot nvarchar(10)")
	same(t, loaded(t, db, read), []string{`"Ada" | 1041 | "North"`, `"Ben" | 1042 | "South"`, `"Cy" | 1043 | "North"`})
}

func TestARowCanBeGivenItsSheetsNameAndItsRowNumberOnTheSheet(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Sales Nov-26 ").Row(1, "Regional sales").Row(4, "Shop", "Units").Row(5, "Shop 1", 4).Row(6, "Total", 9).Row(8, "Shop 2", 5)
	read := sheetRead(bookFile(t, "sales.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"shop"}, DropRows: []string{"Total"}},
		"shop nvarchar(20)", "units int")
	read.RowColumns = []fileread.RowColumn{{Name: "source_sheet", From: fileread.SheetName}, {Name: "source_row", From: fileread.RowNumber}}
	// The name is the sheet's exactly, and the number the sheet's own: not
	// the row's place among those loaded.
	same(t, loaded(t, db, read), []string{`"Shop 1" | 4 | "Sales Nov-26 " | 5`, `"Shop 2" | 5 | "Sales Nov-26 " | 8`})

	// A header that is the name of a file column of the pipeline fails.
	read.FileColumns = []string{"source_file", "units"}
	refused(t, db, read, `the data file sales.xlsx, sheet "Sales Nov-26 ", has a column "Units" in its header, at B4, and units is a file column of the pipeline`)
}

func TestAWorkbookThatCannotBeReadFailsNamingTheDataFileAndLeavesNoExtractTable(t *testing.T) {
	db := duckDB(t)
	keys := fileread.ExcelKeys{EveryRowHas: []string{"order_no"}}
	listed := []string{"order_no nvarchar(20)", "units int"}
	whole := ordersBook().Bytes()
	for name, c := range map[string]struct{ content, want string }{
		"empty.xlsx":     {"", "the data file empty.xlsx could not be read: "},
		"page.xlsx":      {"<html><body><table><tr><td>Order No</td></tr></table></body></html>", "the data file page.xlsx could not be read: "},
		"cut.xlsx":       {string(whole[:len(whole)*6/10]), "the data file cut.xlsx could not be read: "},
		"locked.xlsx":    {"\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1" + strings.Repeat("\x00", 600), "the workbook is encrypted, and scoot cannot yet open an encrypted workbook"},
		"old/orders.xls": {string(whole), "only .xlsx and .xlsm are read"},
	} {
		read := sheetRead(dataFile(t, name, c.content), keys, listed...)
		refused(t, db, read, c.want, name)
		_, err := read.Into(context.Background(), db, "refused")
		var failure *workbook.Error
		if !errors.As(err, &failure) {
			t.Errorf("%s: the failure is not the format reader's: %v", name, err)
		}
		if strings.Contains(err.Error(), t.TempDir()[:5]) && strings.Contains(err.Error(), "/tmp") {
			t.Errorf("%s: the failure names a path on this machine: %v", name, err)
		}
	}
}

// A zip entry's checksum is known only at its end, after the sheet's rows
// were handed on: the failure fails the statement that fills the extract
// table, which leaves no table (ADR 0015).
func TestAFailureMetAtTheSheetsEndLeavesNoExtractTable(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	s := b.Sheet("Orders").Row(1, "Order No", "Units")
	for n := 2; n <= 6000; n++ {
		s.Row(n, fmt.Sprintf("A-%d", n), n)
	}
	whole := b.Bytes()
	// One byte of the sheet's last row is changed in the packed part, so its
	// checksum no longer matches.
	// The sheet's part is the last in the zip: it ends where the zip's
	// directory begins.
	directory := strings.Index(string(whole), "PK\x01\x02")
	if directory < 0 {
		t.Fatal("the zip's directory was not found in the workbook")
	}
	changed := []byte(string(whole))
	changed[directory-40] ^= 0x01
	read := sheetRead(dataFile(t, "orders.xlsx", string(changed)), fileread.ExcelKeys{EveryRowHas: []string{"order_no"}}, "order_no nvarchar(20)", "units int")
	refused(t, db, read, "the data file orders.xlsx could not be read: ")

	// ends_at that is never found is known only at the sheet's end too.
	late := sheetRead(dataFile(t, "orders.xlsx", string(whole)), fileread.ExcelKeys{EveryRowHas: []string{"order_no"}, EndsAt: "Grand total"}, "order_no nvarchar(20)", "units int")
	refused(t, db, late, `reads "Grand total", where ends_at says the table ends`)
}

func TestASheetTableOfManyBatchesLoadsEveryRowInTheSheetsOrder(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	s := b.Sheet("Ledger").Row(1, "Entry", "Amount")
	const entries = 7000
	for n := 1; n <= entries; n++ {
		s.Row(n+1, n, float64(n)/4)
	}
	read := sheetRead(bookFile(t, "ledger.xlsx", b), fileread.ExcelKeys{EveryRowHas: []string{"entry"}}, "entry int", "amount decimal(18,2)")
	rows := loaded(t, db, read)
	if len(rows) != entries || rows[0] != "1 | 0.25" || rows[entries-1] != "7000 | 1750.00" {
		t.Fatalf("%d rows, the first %s and the last %s; want %d, from 1 | 0.25 to 7000 | 1750.00", len(rows), rows[0], rows[len(rows)-1], entries)
	}
	for i, row := range rows {
		if !strings.HasPrefix(row, fmt.Sprintf("%d | ", i+1)) {
			t.Fatalf("row %d of the extract is %s: the rows are not in the sheet's order", i+1, row)
		}
	}
}
