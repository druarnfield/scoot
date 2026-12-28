package local_test

// The last rows of data of a sheet, shown beside the first (the fix pass of
// spec #394, the owner's ruling): the preview under a draft shows both, so
// that a summary row at the foot of a long table is seen.

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// longSales is a workbook of two sheets of twelve rows of data each, the
// first with a blank row among them and a summary at its foot.
func longSales() string {
	b := workbooktest.New()
	for _, name := range []string{"North", "South"} {
		sheet := b.Sheet(name).Row(1, "Shop", "Units")
		for n := 2; n <= 12; n++ {
			at := n
			if n > 6 {
				at++ // row 7 is blank
			}
			sheet.Row(at, fmt.Sprintf("Shop %d", n-1), n*10)
		}
		sheet.Row(14, "All shops", 770)
	}
	return string(b.Bytes())
}

// shownRows are a sheet's rows as first-last what, with the first value of a
// row shown with its values.
func shownRows(sheet engine.PreviewSheet) []string {
	var out []string
	for _, row := range sheet.Rows {
		line := fmt.Sprintf("%d-%d %s", row.Row, row.Last, row.What)
		if row.ValuesShown {
			line += " " + orNone(row.Values[0].Became)
		}
		out = append(out, line)
	}
	return out
}

func TestPreviewShowsTheLastRowsOfDataOfEachSheetBesideTheFirstWhenAsked(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: sales.xlsx\nformat: excel\nexcel:\n  sheets: \"*th\"\n  every_row_has: [shop]\ncolumns:\n  shop: nvarchar(20)\n  units: int\n")
	s.put(t, "sales.xlsx", longSales())
	r := s.shown(t, engine.PreviewRequest{MaxRecords: 3, LastRecords: 2})
	if len(r.Sheets) != 2 || len(r.Problems) != 0 {
		t.Fatalf("the preview has %d sheets and the problems %q", len(r.Sheets), r.Problems)
	}
	// The first rows are counted over the workbook, and the last of each
	// sheet are shown: each table has a foot.
	sameLines(t, "the first sheet's rows are", shownRows(r.Sheets[0]), []string{
		"1-1 header", "2-2 read Shop 1", "3-3 read Shop 2", "4-4 read Shop 3", "5-6 read", "7-7 blank", "8-12 read", "13-13 read Shop 11", "14-14 read All shops",
	})
	sameLines(t, "the second sheet's rows are", shownRows(r.Sheets[1]), []string{
		"1-1 header", "2-6 read", "7-7 blank", "8-12 read", "13-13 read Shop 11", "14-14 read All shops",
	})
	if r.Sheets[0].RowsRead != 12 || r.Sheets[1].RowsRead != 12 {
		t.Errorf("the sheets gave %d and %d rows of data, want 12 each", r.Sheets[0].RowsRead, r.Sheets[1].RowsRead)
	}

	// Where the first and the last meet, each row is shown once.
	r = s.shown(t, engine.PreviewRequest{MaxRecords: 11, LastRecords: 5})
	if got := shownRows(r.Sheets[0]); len(got) != 14 || got[13] != "14-14 read All shops" || got[12] != "13-13 read Shop 11" {
		t.Errorf("with the first 11 and the last 5 of 12, the first sheet's rows are %q", got)
	}
	// Without it only the first are, as before.
	r = s.shown(t, engine.PreviewRequest{MaxRecords: 3})
	sameLines(t, "with no last rows asked for", shownRows(r.Sheets[0]), []string{
		"1-1 header", "2-2 read Shop 1", "3-3 read Shop 2", "4-4 read Shop 3", "5-6 read", "7-7 blank", "8-14 read",
	})
}

func TestThePreviewUnderADraftShowsTheLastRowsOfDataToo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeIn(t, dir, map[string]string{"sales.xlsx": longSales()})
	r, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: filepath.Join(dir, "sales.xlsx"), Sheet: "North", MaxRecords: 2, LastRecords: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.Preview == nil || len(r.Preview.Sheets) != 1 {
		t.Fatalf("the draft's preview is %+v\n%s", r.Preview, r.Draft)
	}
	got := shownRows(r.Preview.Sheets[0])
	if len(got) < 3 || got[1] != "2-2 read Shop 1" || got[2] != "3-3 read Shop 2" || got[len(got)-1] != "14-14 read All shops" {
		t.Errorf("the draft's preview shows %q, want the first two rows of data and the summary at the foot\n%s", got, r.Draft)
	}
}
