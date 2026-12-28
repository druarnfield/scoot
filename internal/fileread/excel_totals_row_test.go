package fileread_test

// An Excel table's totals row is no row of data (the fix pass of spec #394,
// entry 4 of the owner's rulings): the workbook says which row it is, and
// excel_table leaves it out unasked, counted as a dropped row under a rule
// of its own.

import (
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestAnExcelTablesTotalsRowIsLeftOutAndCountedUnderARuleOfItsOwn(t *testing.T) {
	db := duckDB(t)
	file := bookFile(t, "ops.xlsx", dashboard())
	listed := []string{"carrier nvarchar(20)", "parcels int"}
	table := sheetRead(file, fileread.ExcelKeys{ExcelTable: "carriers", EveryRowHas: []string{"carrier"}}, listed...)
	var finished fileread.Finished
	table.FileFinished = func(f fileread.Finished) { finished = f }
	same(t, loaded(t, db, table), []string{`"Swiftway" | 410`, `"Own van" | 90`})
	if want := "[{blank 0} {repeated_header 0} {totals_row 1}]"; fmt.Sprint(finished.Dropped) != want || finished.Rows != 2 {
		t.Errorf("the file finished with %d rows and %v dropped, want 2 rows and %s", finished.Rows, finished.Dropped, want)
	}
	// Its rule stands after the texts of drop_rows, and a text that reads
	// like the totals row's label drops nothing: the row is gone before it.
	table.Excel.DropRows = []string{"Carriers"}
	same(t, loaded(t, db, table), []string{`"Swiftway" | 410`, `"Own van" | 90`})
	if want := "[{blank 0} {repeated_header 0} {drop_rows: Carriers 0} {totals_row 1}]"; fmt.Sprint(finished.Dropped) != want {
		t.Errorf("with a text of drop_rows, dropped %v, want %s", finished.Dropped, want)
	}

	// A blank row above the totals row is counted as one, and a table with
	// no totals row has no such rule: its last row is a row of data.
	b := workbooktest.New()
	b.Sheet("Prices").
		Row(1, "SKU", "Price").Row(2, "TW-500", 5.3).Row(4, "Items", 1).Table("PriceList", "A1:B4", true).
		Row(7, "SKU", "Price").Row(8, "HS-001", 2.95).Row(9, "Total", 2.95).Table("Plain", "A7:B9", false)
	prices := sheetRead(bookFile(t, "prices.xlsx", b), fileread.ExcelKeys{ExcelTable: "PriceList", EveryRowHas: []string{"sku"}}, "sku nvarchar(10)", "price float")
	prices.FileFinished = func(f fileread.Finished) { finished = f }
	same(t, loaded(t, db, prices), []string{`"TW-500" | 5.3`})
	if want := "[{blank 1} {repeated_header 0} {totals_row 1}]"; fmt.Sprint(finished.Dropped) != want {
		t.Errorf("with a blank row above the totals row, dropped %v, want %s", finished.Dropped, want)
	}
	prices.Excel.ExcelTable = "Plain"
	same(t, loaded(t, db, prices), []string{`"HS-001" | 2.95`, `"Total" | 2.95`})
	if want := "[{blank 0} {repeated_header 0}]"; fmt.Sprint(finished.Dropped) != want {
		t.Errorf("a table with no totals row dropped %v, want %s", finished.Dropped, want)
	}
	// The same cells by their range are a range: nothing says which row is
	// a total, and it is read.
	prices.Excel.ExcelTable, prices.Excel.Sheet, prices.Excel.Range = "", "Prices", "A1:B4"
	same(t, loaded(t, db, prices), []string{`"TW-500" | 5.3`, `"Items" | 1.0`})
}
