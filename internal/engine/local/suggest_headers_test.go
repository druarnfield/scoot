package local_test

// The guess of scoot suggest reads a header as a run reads it (the fix pass
// of spec #394): each of these headers was read another way by the guess,
// and its draft failed its own preview.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestADraftReadsAHeaderAsARunDoesSoItsOwnPreviewReadsIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		header []any
		row    []any
		// lines are lines the draft must hold.
		lines []string
		reads string
	}{
		{
			// Two headers a run takes for one name: they differ in what a
			// run reads as _ alone.
			name:   "two headers of one key",
			header: []any{"Ref", "Net Sales", "net-sales"},
			row:    []any{"R1", 10, 11},
			lines:  []string{"  net_sales: {type: int, header: Net Sales, column: B}", "  net_sales_2: {type: int, header: net-sales, column: C}"},
			reads:  "R1 | 10 | 11",
		},
		{
			// A header of nothing a run reads: the column has no header.
			name:   "a header a run reads nothing of",
			header: []any{"Ref", "-", "Qty"},
			row:    []any{"R1", "x", 3},
			lines:  []string{`  column_b: {type: nvarchar(10), column: B}`},
			reads:  "R1 | x | 3",
		},
		{
			// A number scoot does not show is no header to a run.
			name:   "a number that is not shown",
			header: []any{"Ref", workbooktest.BuiltIn{Number: "5", ID: 42}, "Qty"},
			row:    []any{"R1", "x", 3},
			lines:  []string{`  column_b: {type: nvarchar(10), column: B}`},
			reads:  "R1 | x | 3",
		},
		{
			// The date cell of a strict workbook is a header to a run, as
			// the number it stands for.
			name:   "a date of a strict workbook",
			header: []any{"Ref", workbooktest.ISO("2026-11-01"), "Qty"},
			row:    []any{"R1", 7, 3},
			lines:  []string{`  "46327": int`},
			reads:  "R1 | 7 | 3",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := workbooktest.New()
			second := append([]any{"R2"}, c.row[1:]...)
			b.Sheet("Sales").Row(1, c.header...).Row(2, c.row...).Row(3, second...)
			dir := t.TempDir()
			writeIn(t, dir, map[string]string{"sales.xlsx": string(b.Bytes())})
			r, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: filepath.Join(dir, "sales.xlsx"), HeaderFirst: 1, HeaderLast: 1})
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range c.lines {
				if !strings.Contains(r.Draft, line) {
					t.Errorf("the draft has no %q:\n%s", line, r.Draft)
				}
			}
			if r.Preview == nil {
				t.Fatalf("the draft is not read back: %q\n%s", r.Unread, r.Draft)
			}
			if len(r.Preview.Problems) > 0 {
				t.Errorf("the draft's own preview fails: %q\n%s", r.Preview.Problems, r.Draft)
			}
			if got := rowsRead(*r.Preview); len(got) != 2 || got[0] != c.reads {
				t.Errorf("the draft reads %q, want first %q\n%s", got, c.reads, r.Draft)
			}
		})
	}
}
