package fileread_test

// With no sheet key, the sheet read is the one a person sees (the fix pass
// of spec #394, entry 7 of the owner's rulings): hidden sheets are not
// counted, as a pattern does not count them, and a workbook whose only sheet
// of cells is hidden reads that one.

import (
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestWithNoSheetKeyHiddenSheetsAreNotCounted(t *testing.T) {
	db := duckDB(t)
	keys := fileread.ExcelKeys{EveryRowHas: []string{"shop"}}
	read := func(name string, b *workbooktest.Book) fileread.Read {
		return sheetRead(bookFile(t, name, b), keys, "shop nvarchar(20)")
	}
	// A supplier adds a hidden lookup sheet: the one sheet in sight is read.
	lookup := workbooktest.New()
	lookup.Sheet("Lookup").Hide().Row(1, "Shop").Row(2, "hidden")
	lookup.Sheet("Export").Row(1, "Shop").Row(2, "seen")
	lookup.ChartSheet("Chart")
	same(t, loaded(t, db, read("lookup.xlsx", lookup)), []string{`"seen"`})

	// Its only sheet of cells is hidden: that one.
	only := workbooktest.New()
	only.Sheet("Export").Hide().Row(1, "Shop").Row(2, "the only one")
	only.ChartSheet("Chart")
	same(t, loaded(t, db, read("only.xlsx", only)), []string{`"the only one"`})

	// Two in sight, or none in sight and two hidden, are not chosen between.
	two := workbooktest.New()
	two.Sheet("Export").Row(1, "Shop").Row(2, "a")
	two.Sheet("Pivot").Row(1, "Shop").Row(2, "b")
	two.Sheet("Lookup").Hide().Row(1, "Shop").Row(2, "c")
	refused(t, db, read("two.xlsx", two),
		`the data file two.xlsx holds 2 sheets a pipeline can read that are not hidden, and the excel block gives no sheet to say which: it has "Export", "Pivot" and "Lookup" (hidden)`)
	hidden := workbooktest.New()
	hidden.Sheet("Old").Hide().Row(1, "Shop").Row(2, "a")
	hidden.Sheet("Older").Hide().Row(1, "Shop").Row(2, "b")
	refused(t, db, read("hidden.xlsx", hidden),
		`the data file hidden.xlsx holds no sheet a pipeline can read that is not hidden, and 2 that are, and the excel block gives no sheet to say which: it has "Old" (hidden) and "Older" (hidden)`)
}
