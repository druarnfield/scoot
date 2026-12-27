package fileread_test

// Whether a data file holds a row, without reading it through (file sources
// spec #394, section 15). The files are generated here.

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestWhetherAFileHoldsARow(t *testing.T) {
	csv := func(content string) fileread.Read {
		return fileread.Read{Format: fileread.CSV, Columns: columns("order_no nvarchar(20)", "units int"), Files: []fileread.DataFile{dataFile(t, "orders.csv", content)}}
	}
	parquet := func(query string) fileread.Read {
		return fileread.Read{Format: fileread.Parquet, Columns: untyped("n"), Files: []fileread.DataFile{parquetFile(t, "orders.parquet", query)}}
	}
	book := func(rows ...[]any) fileread.Read {
		b := workbooktest.New()
		sheet := b.Sheet("Orders").Row(1, "Order", "Units")
		for i, row := range rows {
			sheet.Row(i+2, row...)
		}
		return sheetRead(bookFile(t, "orders.xlsx", b), fileread.ExcelKeys{DropRows: []string{"Total*"}}, "Order nvarchar(20)", "Units int")
	}
	long := "order_no,units\n" + strings.Repeat("A-1,1\n", 5_000_000)
	for name, tc := range map[string]struct {
		read  fileread.Read
		holds bool
		fails string
	}{
		"a CSV file with a header alone":                       {csv("order_no,units\n"), false, ""},
		"a CSV file with one row":                              {csv("order_no,units\nA-1,1\n"), true, ""},
		"a long CSV file broken at its end, which is not read": {csv(long + "A-2\n"), true, ""},
		"a CSV file broken before a row arrives":               {csv("order_no,units\nA-1\n"), false, "record 1 has 1 field"},
		"a CSV file with no byte":                              {csv(""), false, "holds no bytes"},
		"a CSV file that lacks a column":                       {csv("order_no\n"), false, "units"},
		"a Parquet file with no row":                           {parquet("SELECT 1 AS n WHERE false"), false, ""},
		"a Parquet file with a row":                            {parquet("SELECT 1 AS n"), true, ""},
		"a workbook with a header alone":                       {book(), false, ""},
		"a workbook whose every row is dropped by the block":   {book([]any{"Total", 0}), false, ""},
		"a workbook with a row":                                {book([]any{"A-1", 1}), true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			db := duckDB(t)
			holds, err := tc.read.HoldsRow(context.Background(), db)
			switch {
			case tc.fails == "" && err != nil:
				t.Errorf("HoldsRow: %v", err)
			case tc.fails != "" && (err == nil || !strings.Contains(err.Error(), tc.fails)):
				t.Errorf("HoldsRow: %v, want an error that says %q", err, tc.fails)
			case holds != tc.holds:
				t.Errorf("HoldsRow: %t, want %t", holds, tc.holds)
			}
			if tableExists(t, db, "scoot_holds_row") {
				t.Error("a table was left")
			}
		})
	}
}
