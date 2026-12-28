package local_test

// A workbook's sheet table loads through a pipeline run (file sources spec
// #394, sections 10 and 16, issue #414), tested at the engine interface: the
// rows in the target, the run's record in _scoot, the event of the data file
// with the rows its rules dropped, and a failure that leaves the target as
// it was. Every workbook is generated here, under made-up names.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// branchSales is a project with one local file source, share, and one
// pipeline, sales, that reads a sheet table of its workbooks.
func branchSales(t *testing.T, f *testdb.Fixture, files, strategy string) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"sales": "source: share\nfiles: " + files + "\nformat: excel\ntarget: " + f.Table("sales") + "\nstrategy: " + strategy + `
excel:
  sheet: Sales ???-??
  every_row_has: [order_no, units]
  drop_rows: [Total *]
  ends_at: All shops
  null_words: ["-", "#N/A"]
columns:
  order_no: nvarchar(20)
  order_date: date
  channel: {type: nvarchar(20), optional: true}
  units: int
  net_sales: {type: "decimal(18,2)", thousands_mark: ","}
  paid: {type: bit, nullable: false}
`,
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

// november is a month's workbook, laid out for a person to read: a title,
// the header lower down, a subtotal, a blank row, a grand total and a note
// below it, and a sheet of notes beside the one that is read.
func november() *workbooktest.Book {
	b := workbooktest.New()
	b.Sheet("Notes").Row(1, "Order No", "Units").Row(2, "not an order", 1)
	b.Sheet("Sales Nov-26").
		Row(1, "Branch sales, November 2026").
		Row(3, "Order No", "Order Date", "Units", "Net Sales", "Paid", "Region").
		Row(4, "S-0001", workbooktest.Formatted{Number: "46328", Format: "dd/mm/yyyy"}, 12, 54.5, true, "North").
		HiddenRow(5, "S-0002", "2026-11-03", 3, "1,204.50", "Yes", "South").
		Row(6, "Total North", nil, 15, workbooktest.Formula{Saved: 1259.0}).
		Row(8, "S-0003", workbooktest.Formatted{Number: "46330", Format: "d-mmm-yy"}, 40, workbooktest.Err("#N/A"), "n", "East").
		Row(9, "All shops", nil, 55).
		Row(11, "printed by the office")
	return b
}

func (s share) sales(t *testing.T) []string {
	t.Helper()
	rows := s.f.Query(`SELECT CONCAT_WS(N' | ', order_no, CONVERT(nvarchar(10), order_date, 23), ISNULL(channel, N'NULL'), units,
	ISNULL(CONVERT(nvarchar(30), net_sales), N'NULL'), CONVERT(nvarchar(5), paid))
FROM ` + s.f.Table("sales") + ` ORDER BY order_no`)
	var out []string
	for _, r := range rows {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

func TestAPlainSheetTableLoadsFromAWorkbook(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := branchSales(t, f, "2026/branch-sales-11.xlsx", "full")
	workbook := string(november().Bytes())
	s.put(t, "2026/branch-sales-11.xlsx", workbook)

	result, evs := s.run(t)
	p := loaded(t, result)
	if p.RowsExtracted == nil || *p.RowsExtracted != 3 || p.RowsInserted == nil || *p.RowsInserted != 3 {
		t.Errorf("the change summary: extracted %v, inserted %v; want 3 and 3", p.RowsExtracted, p.RowsInserted)
	}
	// Each cell's stored value converted by its column's type; the hidden
	// row loaded; the subtotal dropped; the optional column the sheet lacks
	// NULL; the error cell NULL as a null word; nothing below the end read.
	sameLines(t, "the target holds", s.sales(t), []string{
		"S-0001 | 2026-11-02 | NULL | 12 | 54.50 | 1",
		"S-0002 | 2026-11-03 | NULL | 3 | 1204.50 | 1",
		"S-0003 | 2026-11-04 | NULL | 40 | NULL | 0",
	})

	// The event of the data file carries the rows dropped, in all and by
	// each rule.
	var finished []engine.Event
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished {
			finished = append(finished, ev)
		}
	}
	if len(finished) != 1 {
		t.Fatalf("%d file_finished events, want 1: %v", len(finished), evs.kinds())
	}
	ev := finished[0]
	doc, _ := json.Marshal(ev)
	dropped, _ := json.Marshal(ev.Dropped)
	if ev.File == nil || *ev.File != "2026/branch-sales-11.xlsx" || ev.Rows == nil || *ev.Rows != 3 || ev.Bytes == nil || *ev.Bytes != int64(len(workbook)) ||
		ev.RowsDropped == nil || *ev.RowsDropped != 2 || string(dropped) != `{"blank":1,"drop_rows: Total *":1,"repeated_header":0}` {
		t.Errorf("the file_finished event is %s\nwant the workbook, 3 rows, %d bytes, 2 rows dropped: 1 blank and 1 by drop_rows: Total *", doc, len(workbook))
	}
	if want := "; 2 rows dropped (1 by blank, 1 by drop_rows: Total *)"; !strings.HasSuffix(ev.Message, want) {
		t.Errorf("the event's message is %q, want it to end %q", ev.Message, want)
	}
	// The run record holds the total and no rule's name.
	record := f.Query(`SELECT CONCAT_WS(N' | ', source_kind, file_pattern, files_matched, files_read, rows_dropped, rows_extracted) FROM _scoot.pipeline_runs WHERE run_id = N'` + result.RunID + `'`)
	if got, want := mssql.String(record[0][0]), "local | 2026/branch-sales-11.xlsx | 1 | 1 | 2 | 3"; got != want {
		t.Errorf("the run record holds\n  %s\nwant\n  %s", got, want)
	}
}

func TestAWorkbookThatFailsLeavesTheTargetAsItWas(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := branchSales(t, f, "branch-sales.xlsx", "full")
	s.put(t, "branch-sales.xlsx", string(november().Bytes()))
	loaded(t, first(s.run(t)))
	before := s.sales(t)

	fails := func(name string, b *workbooktest.Book, wants ...string) {
		t.Helper()
		s.put(t, "branch-sales.xlsx", string(b.Bytes()))
		message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
		for _, want := range wants {
			if !strings.Contains(message, want) {
				t.Errorf("%s: the failure lacks\n  %s\nit is\n  %s", name, want, message)
			}
		}
		sameLines(t, name+": the target, which the failed run must not touch, holds", s.sales(t), before)
	}

	// Values that do not fit, each named by data file, sheet and cell.
	misfits := workbooktest.New()
	misfits.Sheet("Sales Dec-26").
		Row(2, "Order No", "Order Date", "Units", "Net Sales", "Paid").
		Row(3, workbooktest.BuiltIn{Number: "10441", ID: 14}, "03/12/2026", "five", workbooktest.Unsaved{}, nil).
		Row(4, "All shops")
	fails("values that do not fit", misfits,
		"5 values of the data file branch-sales.xlsx do not fit the types its columns declare",
		`order_no: 1 value does not fit nvarchar(20). branch-sales.xlsx, sheet "Sales Dec-26", A3: `,
		`"10441" is a stored number in a cell of built-in format 14, the short date of whoever opens the workbook`,
		"declare short_date on the column or in the excel block",
		`order_date: 1 value does not fit date. branch-sales.xlsx, sheet "Sales Dec-26", B3: "03/12/2026" is not ISO text`,
		`units: 1 value does not fit int. branch-sales.xlsx, sheet "Sales Dec-26", C3: "five" is not a number`,
		`net_sales: 1 value does not fit decimal(18,2). branch-sales.xlsx, sheet "Sales Dec-26", D3: the cell's formula has no saved value`,
		`paid: 1 value does not fit bit. branch-sales.xlsx, sheet "Sales Dec-26", E3: there is no value, and the column is declared nullable: false`)

	// A row that is no row of data and that no rule drops.
	stray := workbooktest.New()
	stray.Sheet("Sales Dec-26").
		Row(2, "Order No", "Order Date", "Units", "Net Sales", "Paid").
		Row(3, "S-0009", "2026-12-01", 1, 2.5, true).
		Row(4, "Carried forward", nil, nil, 99.5).
		Row(5, "All shops")
	fails("a row without a column of every_row_has", stray,
		`the data file branch-sales.xlsx, sheet "Sales Dec-26": row 4 has no units. every_row_has says every row of data holds it`)

	// A lost column, by name.
	lost := workbooktest.New()
	lost.Sheet("Sales Dec-26").Row(2, "Order No", "Order Date", "Net Sales", "Paid").Row(3, "S-0009", "2026-12-01", 2.5, true).Row(4, "All shops")
	fails("a lost column", lost, `the data file branch-sales.xlsx, sheet "Sales Dec-26", has no column units`, "the nearest row to one is row 2")

	// A table whose end is not found, which is known only once every row
	// has been handed on.
	endless := workbooktest.New()
	endless.Sheet("Sales Dec-26").Row(2, "Order No", "Order Date", "Units", "Net Sales", "Paid").Row(3, "S-0009", "2026-12-01", 1, 2.5, true)
	fails("a table whose end is not found", endless, `reads "All shops", where ends_at says the table ends`)

	// No sheet the pattern fits, and a file that is no workbook.
	other := workbooktest.New()
	other.Sheet("Summary").Row(1, "Order No")
	fails("no sheet fits", other, `the data file branch-sales.xlsx has no sheet that sheet: "Sales ???-??" fits: it has "Summary"`)

	s.put(t, "branch-sales.xlsx", "<html><body>Report</body></html>")
	message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	if !strings.Contains(message, "the data file branch-sales.xlsx could not be read") {
		t.Errorf("a web page named .xlsx failed with\n  %s", message)
	}
	s.put(t, "branch-sales.xlsx", "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"+strings.Repeat("\x00", 600))
	message = fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	if !strings.Contains(message, "the encrypted workbook is damaged, in the compound file's header") {
		t.Errorf("a compound file that is no more than its first bytes failed with\n  %s", message)
	}
	sameLines(t, "the target, after every failed run, holds", s.sales(t), before)
}

// A file set of workbooks under append: each loads once, and the hash of how
// files are read is recorded beside the list.
func TestWorkbooksOfAFileSetLoadUnderAppend(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := branchSales(t, f, "branch-sales-*.xlsx", "append")
	s.put(t, "branch-sales-11.xlsx", string(november().Bytes()))
	loaded(t, first(s.run(t)))

	december := workbooktest.New()
	december.Sheet("Sales Dec-26").
		Row(5, "Paid", "Channel", "Units", "Order No", "Order Date", "Net Sales").
		Row(6, false, "Counter", 7, "S-0004", workbooktest.Formatted{Number: "46357", Format: "dd/mm/yyyy"}, 10).
		Row(7, nil, nil, nil, "All shops")
	s.put(t, "branch-sales-12.xlsx", string(december.Bytes()))
	result, evs := s.run(t)
	p := loaded(t, result)
	if p.RowsInserted == nil || *p.RowsInserted != 1 {
		t.Errorf("the second run inserted %v rows, want the 1 of the new workbook", p.RowsInserted)
	}
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished && (ev.File == nil || *ev.File != "branch-sales-12.xlsx") {
			t.Errorf("the second run read %v, want only the new workbook", ev.File)
		}
	}
	sameLines(t, "the target holds", s.sales(t), []string{
		"S-0001 | 2026-11-02 | NULL | 12 | 54.50 | 1",
		"S-0002 | 2026-11-03 | NULL | 3 | 1204.50 | 1",
		"S-0003 | 2026-11-04 | NULL | 40 | NULL | 0",
		"S-0004 | 2026-12-01 | Counter | 7 | 10.00 | 0",
	})
}

// A row of a workbook takes the name of its sheet, its own row number on
// the sheet and its file's name, each declared as a file column (ADR 0024).
func TestARowOfAWorkbookTakesItsSheetsNameAndItsRowNumberOnTheSheet(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"sales": "source: share\nfiles: \"branch-sales-{month}.xlsx\"\nformat: excel\ntarget: " + f.Table("sales") + `
strategy: append
excel:
  sheet: Sales ???-??
  every_row_has: [order_no, units]
  drop_rows: [Total *]
  ends_at: All shops
  null_words: ["#N/A"]
columns:
  order_no: nvarchar(20)
  units: int
  on_sheet: {from: sheet_name}
  at_row: {from: row_number}
  in_file: {from: file_name}
  month: int
`,
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	s.put(t, "branch-sales-11.xlsx", string(november().Bytes()))
	december := workbooktest.New()
	december.Sheet("Sales Dec-26").Row(2, "Units", "Order No").Row(3, 7, "S-0004").Row(4, nil, "All shops")
	s.put(t, "branch-sales-12.xlsx", string(december.Bytes()))

	loaded(t, first(s.run(t)))
	var got []string
	for _, r := range f.Query(`SELECT CONCAT_WS(N' | ', order_no, units, on_sheet, at_row, in_file, month) FROM ` + f.Table("sales") + ` ORDER BY order_no`) {
		got = append(got, mssql.String(r[0]))
	}
	// The row number is the sheet's own: the title, the header, the dropped
	// subtotal and the blank row are counted, so row 8 follows row 5.
	sameLines(t, "the target holds", got, []string{
		"S-0001 | 12 | Sales Nov-26 | 4 | branch-sales-11.xlsx | 11",
		"S-0002 | 3 | Sales Nov-26 | 5 | branch-sales-11.xlsx | 11",
		"S-0003 | 40 | Sales Nov-26 | 8 | branch-sales-11.xlsx | 11",
		"S-0004 | 7 | Sales Dec-26 | 3 | branch-sales-12.xlsx | 12",
	})
	var columns []string
	for _, r := range f.Query(`SELECT CONCAT(c.name, N' ', t.name, N' ', c.max_length) FROM sys.columns AS c JOIN sys.types AS t ON t.user_type_id = c.user_type_id
WHERE c.object_id = OBJECT_ID(N'` + f.Table("sales") + `') AND c.name IN (N'on_sheet', N'at_row') ORDER BY c.column_id`) {
		columns = append(columns, mssql.String(r[0]))
	}
	sameLines(t, "the two file columns are", columns, []string{"on_sheet nvarchar 62", "at_row int 4"})

	// A sheet whose header has the name of a file column fails the run.
	clash := workbooktest.New()
	clash.Sheet("Sales Jan-27").Row(1, "Order No", "Units", "At Row").Row(2, "S-0005", 1, 9).Row(3, "All shops")
	s.put(t, "branch-sales-01.xlsx", string(clash.Bytes()))
	message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	if want := `the data file branch-sales-01.xlsx, sheet "Sales Jan-27", has a column "At Row" in its header, at C1, and at_row is a file column of the pipeline`; !strings.Contains(message, want) {
		t.Errorf("the failure is\n  %s\nwant it to say\n  %s", message, want)
	}
}

// A workbook is a data file to a merge as a CSV file is: a later month's
// workbook updates the rows whose key it holds and inserts the rest.
func TestWorkbooksOfAFileSetLoadUnderMerge(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := branchSales(t, f, "branch-sales-*.xlsx", "merge\nkey: [order_no]")
	s.put(t, "branch-sales-11.xlsx", string(november().Bytes()))
	loaded(t, first(s.run(t)))

	december := workbooktest.New()
	december.Sheet("Sales Dec-26").
		Row(5, "Paid", "Channel", "Units", "Order No", "Order Date", "Net Sales").
		Row(6, true, "Counter", 41, "S-0003", workbooktest.Formatted{Number: "46330", Format: "dd/mm/yyyy"}, 310.25).
		Row(7, false, "Counter", 7, "S-0004", workbooktest.Formatted{Number: "46357", Format: "dd/mm/yyyy"}, 10).
		Row(8, nil, nil, nil, "All shops")
	s.put(t, "branch-sales-12.xlsx", string(december.Bytes()))
	result, evs := s.run(t)
	loaded(t, result)
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished && (ev.File == nil || *ev.File != "branch-sales-12.xlsx") {
			t.Errorf("the second run read %v, want only the new workbook", ev.File)
		}
	}
	sameLines(t, "the target holds", s.sales(t), []string{
		"S-0001 | 2026-11-02 | NULL | 12 | 54.50 | 1",
		"S-0002 | 2026-11-03 | NULL | 3 | 1204.50 | 1",
		"S-0003 | 2026-11-04 | Counter | 41 | 310.25 | 1",
		"S-0004 | 2026-12-01 | Counter | 7 | 10.00 | 0",
	})
}
