package fileread_test

// The cells scoot suggest guesses from (file sources spec #394, section 22;
// issue #420): a workbook as the format reader gives it, with each number as
// it is shown, the merged cells, the Excel tables and the defined names.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/suggest"
	"github.com/druarnfield/scoot/internal/workbook"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestAWorkbookIsHandedToTheGuessAsItsCellsWithEachNumberAsShown(t *testing.T) {
	b := workbooktest.New()
	b.Sheet("Prices").
		Row(1, "Trade prices").
		Row(3, "SKU", "Price", "From", "Stocked", "Worked").
		Row(4, "TW-500", formatted{Number: "5.3", Format: "#,##0.00"}, formatted{Number: "46328", Format: "dd/mm/yyyy"}, true, formatted{Number: "1.5", Format: "[h]:mm"}).
		Row(5, "HS-001", 2, workbooktest.ISO("2026-11-02"), errCell("#N/A"), workbooktest.Unsaved{}).
		Row(6, "GP-010", 3.25).
		Merge("A1:C1").
		Table("PriceList", "A3:C6", false)
	b.Sheet("Old").Hide().Row(1, "x")
	b.ChartSheet("Chart")
	b.Name("Prices_2026", "Prices!$A$3:$C$6").Name("Two_blocks", "Prices!$A$1,Prices!$B$2")
	r := fileread.Read{Format: "excel", Files: []fileread.DataFile{bookFile(t, "prices.xlsx", b)}}
	book, err := r.DraftBook(context.Background(), 4)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, sheet := range book.Sheets {
		lines = append(lines, fmt.Sprintf("%s hidden=%t no cells=%t cut short=%t merged=%v tables=%v", sheet.Name, sheet.Hidden, sheet.NoCells, sheet.CutShort, sheet.Merged, sheet.ExcelTables))
		for _, row := range sheet.Rows {
			line := fmt.Sprint(row.N, ":")
			for _, c := range row.Cells {
				line += fmt.Sprintf(" %d/%d %q shown %q", c.Col, c.Kind, c.Stored, c.Shown)
				if c.DateFormat {
					line += " (date)"
				}
			}
			lines = append(lines, line)
		}
	}
	sameLines(t, "the book is", lines, []string{
		"Prices hidden=false no cells=false cut short=true merged=[{1 1 1 3}] tables=[{PriceList {3 1 6 3}}]",
		`1: 1/0 "Trade prices" shown "Trade prices"`,
		`3: 1/0 "SKU" shown "SKU" 2/0 "Price" shown "Price" 3/0 "From" shown "From" 4/0 "Stocked" shown "Stocked" 5/0 "Worked" shown "Worked"`,
		`4: 1/0 "TW-500" shown "TW-500" 2/1 "5.3" shown "5.30" 3/1 "46328" shown "02/11/2026" (date) 4/2 "TRUE" shown "TRUE" 5/1 "1.5" shown "36:00" (date)`,
		`5: 1/0 "HS-001" shown "HS-001" 2/1 "2" shown "2" 3/4 "2026-11-02" shown "2026-11-02" 4/3 "#N/A" shown "#N/A" 5/5 "" shown ""`,
		"Old hidden=true no cells=false cut short=false merged=[] tables=[]",
		`1: 1/0 "x" shown "x"`,
		"Chart hidden=false no cells=true cut short=false merged=[] tables=[]",
	})
	if got := fmt.Sprint(book.Names); got != "[{Prices_2026 Prices {3 1 6 3}}]" {
		t.Errorf("the names are %s, want the one that is one block of one sheet", got)
	}
	if book.File != "prices.xlsx" || book.HeaderKey("Net Sales") != "net_sales" {
		t.Errorf("the book is of %q and reads a header as %q", book.File, book.HeaderKey("Net Sales"))
	}
	// The guess is of those cells.
	draft, err := suggest.Guess(book, suggest.Hints{})
	if err != nil {
		t.Fatal(err)
	}
	if text := draft.Text(suggest.Written{Files: "prices.xlsx"}); !strings.Contains(text, "  excel_table: PriceList\n") || !strings.Contains(text, "  from: date\n") {
		t.Errorf("the draft is\n%s", text)
	}
}

func TestAWorkbookThatCannotBeReadGivesTheGuessTheReadersOwnFailure(t *testing.T) {
	r := fileread.Read{Format: "excel", Files: []fileread.DataFile{dataFile(t, "prices.xlsx", "<html><body>Sign in</body></html>")}}
	_, err := r.DraftBook(context.Background(), 100)
	if !errors.Is(err, workbook.ErrNotWorkbook) || !strings.Contains(err.Error(), "the data file prices.xlsx could not be read: ") {
		t.Fatalf("a web page under a workbook's name gives %v", err)
	}
}
