package cli_test

// How many rows of data scoot preview and scoot suggest show (the fix pass
// of spec #394, the owner's rulings): the first of them by default, with a
// flag for every one, and under a draft the last of them too.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

func TestPreviewAsksForTheFirstRowsOfDataUnlessToldHowMany(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int64
	}{
		{nil, cli.PreviewRecords},
		{[]string{"--records", "7"}, 7},
		{[]string{"--records", "5000"}, 5000},
		{[]string{"--all-records"}, 0},
	} {
		var req engine.PreviewRequest
		r := runWith(previewEngine{result: ordersPreview, request: &req}, append([]string{"preview", "orders"}, c.args...)...)
		if r.code != cli.ExitOK || req.MaxRecords != c.want || req.LastRecords != 0 {
			t.Errorf("preview orders %v: exit %d, the engine was asked for the first %d and the last %d, want the first %d", c.args, r.code, req.MaxRecords, req.LastRecords, c.want)
		}
	}
	if cli.PreviewRecords != 50 {
		t.Errorf("the default is %d rows of data, want 50", cli.PreviewRecords)
	}
	r := runWith(previewEngine{result: ordersPreview}, "preview", "orders", "--records", "7", "--all-records")
	if r.code != cli.ExitFailed || r.stdout != "" || !strings.Contains(r.stderr, "--records and --all-records") {
		t.Errorf("with both: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestPreviewOfACSVFileSaysHowToSeeTheRecordsItDoesNotShow(t *testing.T) {
	value := func(s string) []engine.PreviewValue {
		return []engine.PreviewValue{{Column: "id", InFile: &s, Became: &s}}
	}
	result := engine.PreviewResult{
		Pipeline: "orders", Source: "share", Format: "csv", Matched: 1, File: "orders-1.csv", Sheets: []engine.PreviewSheet{},
		Columns: []engine.PreviewColumn{{Column: "id", Declared: text("int"), LandsAs: text("int"), InFile: text("id")}},
		Records: &engine.PreviewRecords{Count: 1204, Shown: []engine.PreviewRecord{{Number: 1, Values: value("1")}, {Number: 2, Values: value("2")}}},
	}
	r := runWith(previewEngine{result: result}, "preview", "orders")
	if want := "\nThe first 2 of its 1,204 records, each value as the file has it and as it becomes:\n"; !strings.Contains(r.stdout, want) {
		t.Errorf("stdout:\n%s\nwant in it %q", r.stdout, want)
	}
	if want := "\n--records N shows the first N records, and --all-records every one.\n"; !strings.HasSuffix(r.stdout, want) {
		t.Errorf("stdout:\n%s\nwant it to end %q", r.stdout, want)
	}
	// With every record shown there is nothing to say.
	result.Records.Count = 2
	if r := runWith(previewEngine{result: result}, "preview", "orders"); strings.Contains(r.stdout, "--all-records") {
		t.Errorf("with every record shown, stdout:\n%s", r.stdout)
	}
}

// longSheet is a sheet of so many rows of data, with a dropped row among
// them, of which the first and the last are shown with their values.
func longSheet(rows, first, last int64) engine.PreviewResult {
	one := int64(1)
	ended, after := "sheet", rows+2
	read := func(n int64) engine.PreviewRow {
		units := fmt.Sprint(n)
		return engine.PreviewRow{Row: n, Last: n, What: engine.PreviewRowRead, ValuesShown: true, Cells: []engine.PreviewCell{}, Values: []engine.PreviewSheetValue{
			{Column: "units", Cell: &engine.PreviewCell{At: fmt.Sprintf("A%d", n), Kind: "number", Stored: units}, Became: &units},
		}}
	}
	sheet := engine.PreviewSheet{
		Sheet: "Sales", HeaderFirst: &one, HeaderLast: &one, RowsRead: rows, Ended: &ended, EndedAfter: &after,
		Columns: []engine.PreviewSheetColumn{{Column: "units", Header: text("Units"), Letter: text("A")}},
		Rows:    []engine.PreviewRow{{Row: 1, Last: 1, What: engine.PreviewRowHeader, Values: []engine.PreviewSheetValue{}, Cells: []engine.PreviewCell{{At: "A1", Kind: "text", Stored: "Units"}}}},
	}
	for n := int64(2); n < 2+first; n++ {
		sheet.Rows = append(sheet.Rows, read(n))
	}
	if first+last < rows {
		sheet.Rows = append(sheet.Rows, engine.PreviewRow{Row: 2 + first, Last: rows + 1 - last, What: engine.PreviewRowRead, Values: []engine.PreviewSheetValue{}, Cells: []engine.PreviewCell{}})
	}
	for n := rows + 2 - last; n <= rows+1; n++ {
		sheet.Rows = append(sheet.Rows, read(n))
	}
	return engine.PreviewResult{
		Pipeline: "sales", Source: "share", Format: "excel", Matched: 1, File: "sales-11.xlsx", Sheets: []engine.PreviewSheet{sheet},
		Columns: []engine.PreviewColumn{{Column: "units", Declared: text("int"), LandsAs: text("int")}},
	}
}

func TestPreviewOfAWorkbookSaysHowManyRowsOfDataItShowsAndHowToSeeTheRest(t *testing.T) {
	r := runWith(previewEngine{result: longSheet(1204, 2, 0)}, "preview", "sales")
	want := `
  Row by row, each value as the sheet stores it and as it becomes:
    row 1: the header:  A1 "Units"
    row 2: read
        units  A2  2  2
    row 3: read
        units  A3  3  3
    rows 4 to 1205: read, and not among the rows shown

The values of the first 2 rows of data are shown, of 1,204. --records N shows the first N, and --all-records every one.
`
	if r.code != cli.ExitOK || !strings.HasSuffix(r.stdout, want) {
		t.Errorf("exit %d, stdout:\n%s\nwant it to end:\n%s", r.code, r.stdout, want)
	}
	// With every row of data shown there is nothing to say.
	if r := runWith(previewEngine{result: longSheet(3, 3, 0)}, "preview", "sales"); strings.Contains(r.stdout, "--all-records") || strings.Contains(r.stdout, "not among") {
		t.Errorf("with every row shown, stdout:\n%s", r.stdout)
	}
}

func TestSuggestAsksForTheFirstAndTheLastRowsOfDataAndShowsBoth(t *testing.T) {
	for _, c := range []struct {
		args        []string
		first, last int64
	}{
		{nil, cli.SuggestRecords, cli.SuggestLastRecords},
		{[]string{"--records", "30"}, 30, cli.SuggestLastRecords},
		{[]string{"--all-records"}, 0, 0},
	} {
		var req engine.SuggestRequest
		r := runWith(suggestEngine{result: drafted(), request: &req}, append([]string{"suggest", "sales"}, c.args...)...)
		if r.code != 0 || req.MaxRecords != c.first || req.LastRecords != c.last {
			t.Errorf("suggest sales %v: exit %d, the engine was asked for the first %d and the last %d, want %d and %d", c.args, r.code, req.MaxRecords, req.LastRecords, c.first, c.last)
		}
	}
	if cli.SuggestRecords != 10 || cli.SuggestLastRecords != 5 {
		t.Errorf("the defaults are the first %d and the last %d, want 10 and 5", cli.SuggestRecords, cli.SuggestLastRecords)
	}
	if r := runWith(suggestEngine{result: drafted()}, "suggest", "sales", "--records", "7", "--all-records"); r.code != 2 || !strings.Contains(r.stderr, "--records and --all-records") {
		t.Errorf("with both: exit %d, stderr %q", r.code, r.stderr)
	}

	// The rows between the first and the last are one line, row by row and
	// in the table.
	result := drafted()
	*result.Preview = longSheet(1204, 2, 1)
	r := runWith(suggestEngine{result: result}, "suggest", "sales")
	want := `    row 3: read
        units  A3  3  3
    rows 4 to 1204: read, and not among the rows shown
    row 1205: read
        units  A1205  1205  1205

The values of the first 2 and the last 1 of the 1,204 rows of data are shown. --records N shows the first N, and --all-records every one.
`
	if !strings.HasSuffix(r.stdout, want) {
		t.Errorf("stdout:\n%s\nwant it to end:\n%s", r.stdout, want)
	}
	r = runWith(suggestEngine{result: result}, "suggest", "sales", "--table")
	want = `
  The table:
    ROW   units
    2     2
    3     3
    ...
    1205  1205
    and 1,201 rows of data not among the rows shown

The values of the first 2 and the last 1 of the 1,204 rows of data are shown. --records N shows the first N, and --all-records every one.
`
	if !strings.HasSuffix(r.stdout, want) {
		t.Errorf("with --table, stdout:\n%s\nwant it to end:\n%s", r.stdout, want)
	}
}

func TestSuggestPassesTheVariableOfAnEncryptedWorkbooksPassword(t *testing.T) {
	var req engine.SuggestRequest
	r := runWith(suggestEngine{result: drafted(), request: &req}, "suggest", "in/payroll.xlsx", "--password-env", "PAYROLL_PASSWORD")
	if r.code != 0 || req.PasswordEnv != "PAYROLL_PASSWORD" || req.Of != "in/payroll.xlsx" {
		t.Errorf("exit %d, the engine was asked for %+v", r.code, req)
	}
}
