package fileread_test

// The texts of drop_rows, ends_at, like and right_of are matched against an
// error cell and a boolean cell as shown, as a null word is (the owner's
// ruling on the calls of file sources spec #394, entry 6). A number stays
// unmatched. The workbook is generated here.

import (
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestTheRulesOfASheetMatchAnErrorCellAndABooleanCellAsShown(t *testing.T) {
	db := duckDB(t)
	b := workbooktest.New()
	b.Sheet("Count").
		Row(1, workbooktest.Err("#REF!"), "North").
		Row(2, "Item", "Counted").
		Row(3, "Twine", 5).
		Row(4, workbooktest.Err("#N/A"), 3).
		Row(5, "Pail", 7).
		Row(6, true).
		Row(7, "Rope", 2).
		Row(8, 404, 1).
		Row(9, false, 99).
		Row(10, "Below", 1)
	keys := fileread.ExcelKeys{EveryRowHas: []string{"item"}, DropRows: []string{"#N/A", "404"}, EndsAt: "false"}
	read := sheetRead(bookFile(t, "count.xlsx", b), keys, "place nvarchar(10)", "section nvarchar(10)", "item nvarchar(10)", "counted int")
	read.Columns[0].RightOf = "#ref!"
	read.Columns[1].HeadingIn, read.Columns[1].Like = "item", "TRUE"
	var finished fileread.Finished
	read.FileFinished = func(f fileread.Finished) { finished = f }

	// The number 404 is no text: drop_rows passes it by, and it loads.
	same(t, loaded(t, db, read), []string{
		`"North" | NULL | "Twine" | 5`,
		`"North" | NULL | "Pail" | 7`,
		`"North" | "TRUE" | "Rope" | 2`,
		`"North" | "TRUE" | "404" | 1`,
	})
	if got, want := fmt.Sprint(finished.Dropped), "[{blank 0} {repeated_header 0} {heading 1} {drop_rows: #N/A 1} {drop_rows: 404 0}]"; got != want {
		t.Errorf("dropped %s, want %s", got, want)
	}
}
