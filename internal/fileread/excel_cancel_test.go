package fileread_test

import (
	"context"
	"errors"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// A cancel is seen while a sheet's rows are passed over without being loaded
// (#465): each sheet here gives no row of data, and the pass over it is
// cancelled before its first row, so nothing rests on when the cancel comes.
func TestACancelIsSeenWhileRowsArePassedOverWithoutBeingLoaded(t *testing.T) {
	const rows = 3000
	// Three rows, and then many more below them.
	sheet := func(first, second, third string) fileread.DataFile {
		b := workbooktest.New()
		s := b.Sheet("Orders").Row(1, first).Row(2, second).Row(3, third)
		for n := 4; n <= rows; n++ {
			s.Row(n, "passed over")
		}
		return bookFile(t, "orders.xlsx", b)
	}
	for _, c := range []struct {
		name string
		file fileread.DataFile
		keys fileread.ExcelKeys
		// uncancelled says the read passes when nothing cancels it.
		uncancelled bool
	}{
		{"the header is never found", sheet("a", "b", "c"), fileread.ExcelKeys{}, false},
		{"a header of two rows is never found", sheet("a", "b", "c"), fileread.ExcelKeys{HeaderRows: 2}, false},
		{"below the text the table ends at", sheet("Units", "Total", "c"), fileread.ExcelKeys{EndsAt: "Total"}, true},
		{"below the cells looked in", sheet("Units", "", "c"), fileread.ExcelKeys{Range: "A1:B2"}, true},
		{"above the cells looked in", sheet("a", "b", "c"), fileread.ExcelKeys{Range: "A2999:B3000"}, false},
		{"beside the cells looked in", sheet("a", "b", "c"), fileread.ExcelKeys{Range: "C1:D3000"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			read := sheetRead(c.file, c.keys, "units int")
			if err := fileread.PassOverSheet(context.Background(), read); (err == nil) != c.uncancelled {
				t.Fatalf("not cancelled: got %v; want it to pass: %t", err, c.uncancelled)
			}
			why := errors.New("the run was cancelled")
			ctx, cancel := context.WithCancelCause(context.Background())
			cancel(why)
			if err := fileread.PassOverSheet(ctx, read); err != why {
				t.Errorf("got %v, want the cancel's cause: the sheet was passed over to its end", err)
			}
		})
	}
}
