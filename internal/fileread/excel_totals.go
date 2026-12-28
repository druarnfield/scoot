package fileread

import "github.com/druarnfield/scoot/internal/workbook"

// RuleTotalsRow is the rule that drops the totals row of an Excel table
// unasked. It is listed only for a read by excel_table of a table that has
// one: the workbook says which row it is, and Excel does not treat it as a
// row of data. The same cells read by a range or a defined name have no
// totals row, since nothing says which row is one.
const RuleTotalsRow = "totals_row"

// totalsRows are the totals rows of the Excel table a sheet table is read
// from: the rows from first to the foot of the cells looked in.
type totalsRows struct {
	first int32 // 0 where the table has none
	rule  int   // the rule's place in the table's dropped, -1 until a row is dropped
}

// totalsOf are the totals rows of a place.
func totalsOf(place sheetPlace) totalsRows {
	if place.totals <= 0 {
		return totalsRows{rule: -1}
	}
	return totalsRows{first: int32(max(place.cells.Row2-place.totals+1, place.cells.Row1)), rule: -1}
}

// listTotals lists the rule among the table's, after every other, where the
// table has a totals row.
func (t *sheetTable) listTotals() {
	if t.totals.first > 0 && t.totals.rule < 0 {
		t.totals.rule = len(t.dropped)
		t.dropped = append(t.dropped, Dropped{Rule: RuleTotalsRow})
	}
}

// totalsRow drops a row below the header that is a totals row of the Excel
// table, and says whether it was one. The rows the sheet does not hold above
// it are blank rows, as they are above any row.
func (t *sheetTable) totalsRow(n int32, cells []workbook.Cell) bool {
	if t.totals.first == 0 || n < t.totals.first {
		return false
	}
	t.listTotals()
	watch := t.r.read.watch
	if gap := int64(n - t.last - 1); gap > 0 && t.blank(t.last+1, gap) {
		watch.below(n)
		return true
	}
	t.last = n
	t.dropped[t.totals.rule].Rows++
	watch.dropped(n, RuleTotalsRow, cells)
	return true
}
