package cli_test

// scoot suggest (file sources spec #394, section 22; issue #420): the
// command's arguments, and that it prints the draft and then its preview.
// The engine is a stand-in: what a draft holds is the engine's, and is held
// there.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// Every fake engine of these tests drafts nothing unless it says so.
func (f fakeEngine) Suggest(context.Context, engine.SuggestRequest) (engine.SuggestResult, error) {
	return engine.SuggestResult{}, nil
}

type suggestEngine struct {
	fakeEngine
	result  engine.SuggestResult
	err     error
	request *engine.SuggestRequest
}

func (s suggestEngine) Suggest(_ context.Context, req engine.SuggestRequest) (engine.SuggestResult, error) {
	if s.request != nil {
		*s.request = req
	}
	return s.result, s.err
}

const salesDraft = `# A draft by scoot suggest from sales-11.xlsx, sheet "Sales".
# Every line is a guess, made once: check it against the preview below.
source:
files: "sales-*.xlsx"
format: excel
excel:
  every_row_has: [shop]  # filled on every row of data in this file
columns:
  shop: nvarchar(20)
  units: int
target:
strategy:
`

func drafted(problems ...string) engine.SuggestResult {
	one, three := int64(1), int64(3)
	sheet, became := "sheet", "Kelso Street"
	return engine.SuggestResult{Workbook: "sales-11.xlsx", Sheet: "Sales", Draft: salesDraft, Unread: []string{}, Preview: &engine.PreviewResult{
		Pipeline: "sales", Source: "share", Format: "excel", Matched: 1, File: "sales-11.xlsx",
		Columns: []engine.PreviewColumn{
			{Column: "shop", Declared: text("nvarchar(20)"), LandsAs: text("nvarchar(20)")},
			{Column: "units", Declared: text("int"), LandsAs: text("int")},
		},
		NotLoaded: []engine.PreviewFileColumn{},
		Sheets: []engine.PreviewSheet{{
			Sheet: "Sales", HeaderFirst: &one, HeaderLast: &one, RowsRead: 2, Ended: &sheet, EndedAfter: &three,
			Columns: []engine.PreviewSheetColumn{{Column: "shop", Header: text("Shop"), Letter: text("A")}, {Column: "units", Header: text("Units"), Letter: text("B")}},
			Rows: []engine.PreviewRow{
				{Row: 1, Last: 1, What: engine.PreviewRowHeader, Cells: []engine.PreviewCell{{At: "A1", Kind: "text", Stored: "Shop"}, {At: "B1", Kind: "text", Stored: "Units"}}},
				{Row: 2, Last: 2, What: engine.PreviewRowRead, ValuesShown: true, Values: []engine.PreviewSheetValue{
					{Column: "shop", Cell: &engine.PreviewCell{At: "A2", Kind: "text", Stored: "Kelso Street"}, Became: &became},
					{Column: "units", Cell: &engine.PreviewCell{At: "B2", Kind: "number", Stored: "12"}, Became: text("12")},
				}},
				{Row: 3, Last: 3, What: engine.PreviewRowRead},
			},
		}},
		Problems: problems,
	}}
}

func TestSuggestPrintsTheDraftAndThenItsPreview(t *testing.T) {
	var req engine.SuggestRequest
	r := runWith(suggestEngine{result: drafted(), request: &req}, "suggest", "sales", "--project-dir", "proj", "--sheet", "Sales*", "--range", "B:J", "--header", "3:4")
	if want := (engine.SuggestRequest{ProjectDir: "proj", Of: "sales", Sheet: "Sales*", Range: "B:J", HeaderFirst: 3, HeaderLast: 4, MaxRecords: 10, LastRecords: 5}); req != want {
		t.Errorf("the engine was asked for %+v, want %+v", req, want)
	}
	want := salesDraft + `
What a pipeline run would read through this draft, once its source, target and strategy are filled in:

Preview of sales: the excel file sales-11.xlsx on the source share.

  COLUMN  DECLARED      LANDS AS
  shop    nvarchar(20)  nvarchar(20)
  units   int           int

Sheet "Sales": 2 rows of data read. The header is row 1. The table ends at row 3, where the sheet ends.

  Where its columns are:
    shop   A  "Shop"
    units  B  "Units"

  Row by row, each value as the sheet stores it and as it becomes:
    row 1: the header:  A1 "Shop"  B1 "Units"
    row 2: read
        shop   A2  "Kelso Street"  Kelso Street
        units  B2  12              12
    row 3: read, and not among the rows shown

The values of the first 1 row of data are shown, of 2. --records N shows the first N, and --all-records every one.
`
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", r.code, r.stderr, r.stdout, want)
	}
}

func TestSuggestTakesAHeaderOfOneRowOrOfSeveralAndAsManyRowsAsAsked(t *testing.T) {
	var req engine.SuggestRequest
	r := runWith(suggestEngine{result: drafted(), request: &req}, "suggest", "in/sales-11.xlsx", "--header", "3", "--records", "50", "--table")
	if want := (engine.SuggestRequest{ProjectDir: ".", Of: "in/sales-11.xlsx", HeaderFirst: 3, HeaderLast: 3, MaxRecords: 50, LastRecords: 5}); req != want || r.code != 0 {
		t.Errorf("exit %d; the engine was asked for %+v, want %+v", r.code, req, want)
	}
	if !strings.Contains(r.stdout, "  The table:\n") || strings.Contains(r.stdout, "Row by row") {
		t.Errorf("with --table the preview is not the table:\n%s", r.stdout)
	}
	for _, header := range []string{"three", "4:3", "0", "3:", "1:2:3", "2:40"} {
		r := runWith(suggestEngine{result: drafted()}, "suggest", "sales", "--header", header)
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "--header is the header's row, as 3, or its first and last rows, as 3:4") {
			t.Errorf("--header %s: exit %d, stdout %q, stderr %q", header, r.code, r.stdout, r.stderr)
		}
	}
	for _, args := range [][]string{{"suggest"}, {"suggest", "--sheet", "Sales"}, {"suggest", "sales", "--records", "0"}, {"suggest", "sales", "--format", "yaml"}, {"suggest", "sales", "--file", "x.xlsx"}} {
		if r := runWith(suggestEngine{result: drafted()}, args...); r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "see scoot --help") {
			t.Errorf("scoot %s: exit %d, stdout %q, stderr %q", strings.Join(args, " "), r.code, r.stdout, r.stderr)
		}
	}
}

func TestSuggestExitsWithAProblemWhenARunThroughTheDraftWouldFail(t *testing.T) {
	r := runWith(suggestEngine{result: drafted(`the data file sales-11.xlsx, sheet "Sales": row 3 has no shop`)}, "suggest", "sales")
	if r.code != 1 || !strings.HasPrefix(r.stdout, salesDraft) || !strings.HasSuffix(r.stdout, "\nA run would fail:\n  the data file sales-11.xlsx, sheet \"Sales\": row 3 has no shop\n") {
		t.Errorf("exit %d, stdout:\n%s", r.code, r.stdout)
	}

	// A draft that is no pipeline file even with its blanks filled in is
	// printed all the same, with why it has no preview.
	unread := drafted()
	unread.Preview, unread.Unread = nil, []string{`columns: "2026" is not a column name`}
	r = runWith(suggestEngine{result: unread}, "suggest", "sales")
	want := salesDraft + "\nThe draft cannot be read back as a pipeline file, so it has no preview. With its source, target and strategy filled in, validate would still say:\n  columns: \"2026\" is not a column name\n"
	if r.code != 1 || r.stdout != want {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s", r.code, r.stdout, want)
	}

	// What cannot be drafted from is the engine's error, and exits 2.
	r = runWith(suggestEngine{err: engine.Errorf(engine.CodeSuggestRefused, "there is no file in/sales-12.xlsx")}, "suggest", "in/sales-12.xlsx")
	if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "suggest_refused: there is no file in/sales-12.xlsx") {
		t.Errorf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestSuggestPrintsItsResultAsOneJSONDocument(t *testing.T) {
	r := runWith(suggestEngine{result: drafted()}, "suggest", "sales", "--format", "json")
	var got engine.SuggestResult
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || r.code != 0 {
		t.Fatalf("exit %d, %v: %s", r.code, err, r.stdout)
	}
	if got.Draft != salesDraft || got.Preview == nil || got.Preview.File != "sales-11.xlsx" || got.Workbook != "sales-11.xlsx" || got.Sheet != "Sales" {
		t.Errorf("the document holds %+v", got)
	}
}

func TestThePreviewOfAWorkbookNothingIsDeclaredOfPointsToSuggest(t *testing.T) {
	one := engine.PreviewResult{Pipeline: "sales", Source: "share", Format: "excel", File: "sales-11.xlsx", Undeclared: true, Problems: []string{},
		Sheets: []engine.PreviewSheet{{Sheet: "Sales", RowsRead: 1, Rows: []engine.PreviewRow{{Row: 1, Last: 1, What: engine.PreviewRowAsStored, Cells: []engine.PreviewCell{{At: "A1", Kind: "text", Stored: "Shop"}}}}}}}
	r := runWith(previewEngine{result: one}, "preview", "sales")
	if want := "\nscoot suggest sales drafts the pipeline's excel block and columns from these cells, for you to check.\n"; r.code != 0 || !strings.HasSuffix(r.stdout, want) {
		t.Errorf("exit %d; the preview ends\n%s\nwant it to end%s", r.code, r.stdout, want)
	}
	// A declared workbook's preview says nothing of it.
	if r := runWith(previewEngine{result: workbookPreview()}, "preview", "sales"); strings.Contains(r.stdout, "suggest") {
		t.Errorf("a declared workbook's preview names suggest:\n%s", r.stdout)
	}
}

func TestHelpListsSuggestWithItsArguments(t *testing.T) {
	r := runWith(fakeEngine{}, "--help")
	for _, want := range []string{"scoot suggest PIPELINE|FILE", "[--sheet NAME]", "[--range CELLS]", "[--header ROW|FIRST:LAST]"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("--help does not hold %q", want)
		}
	}
}
