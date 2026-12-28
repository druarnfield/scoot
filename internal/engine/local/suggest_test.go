package local_test

// scoot suggest (file sources spec #394, section 22; issue #420), at the
// engine interface: the draft of a workbook's declaration, and the preview of
// what the draft reads, which is the run's own read of it. No test here has a
// database: a draft needs the workbook, and of a pipeline its source.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// novemberSales is a workbook as a branch sends one: a title, a header, rows
// of data and a total.
func novemberSales() string {
	b := workbooktest.New()
	b.Sheet("Sales").
		Row(1, "Branch sales, November").
		Row(3, "Order No", "Customer", "Units", "Net Sales", "Ordered").
		Row(4, "A-1001", "Quill & Sons", 40, workbooktest.Formatted{Number: "212", Format: "#,##0.00"}, workbooktest.Formatted{Number: "46328", Format: "dd/mm/yyyy"}).
		Row(5, "A-1002", "Larkfield Mills", 15, workbooktest.Formatted{Number: "79.5", Format: "#,##0.00"}, workbooktest.Formatted{Number: "46329", Format: "dd/mm/yyyy"}).
		Row(6, "Total", nil, 55, workbooktest.Formatted{Number: "291.5", Format: "#,##0.00"})
	return string(b.Bytes())
}

const novemberDraft = `source:
files: branch-sales-11.xlsx
format: excel
excel:
  every_row_has: [customer]  # filled on every row of data in this file
  drop_rows: [Total]
columns:
  order_no: nvarchar(10)
  customer: nvarchar(30)
  units: int
  net_sales: float
  ordered: date
target:
strategy:
`

// lessItsNotes is a draft less the comment lines it begins with.
func lessItsNotes(draft string) string {
	for strings.HasPrefix(draft, "#") {
		_, draft, _ = strings.Cut(draft, "\n")
	}
	return draft
}

// rowsRead are the rows of data a preview shows, each as its values.
func rowsRead(r engine.PreviewResult) []string {
	var out []string
	for _, sheet := range r.Sheets {
		for _, row := range sheet.Rows {
			if row.What != engine.PreviewRowRead {
				continue
			}
			var line []string
			for _, v := range row.Values {
				line = append(line, orNone(v.Became))
			}
			out = append(out, strings.Join(line, " | "))
		}
	}
	return out
}

// filesIn are the files under a folder, by their paths in it.
func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			out = append(out, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func suggester(vars map[string]string) engine.Engine {
	return local.New(engine.Options{LookupEnv: env(vars)})
}

func TestSuggestDraftsAWorkbookGivenByItsPathAndPreviewsWhatTheDraftReads(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeIn(t, dir, map[string]string{"branch-sales-11.xlsx": novemberSales()})
	r, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: filepath.Join(dir, "branch-sales-11.xlsx")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(r.Draft, "# A draft by scoot suggest from branch-sales-11.xlsx, sheet \"Sales\".\n") || lessItsNotes(r.Draft) != novemberDraft {
		t.Errorf("the draft is\n%s\nwant, below its notes,\n%s", r.Draft, novemberDraft)
	}
	if r.Workbook != "branch-sales-11.xlsx" || r.Sheet != "Sales" || len(r.Unread) != 0 {
		t.Errorf("the draft is of %q, sheet %q, unread for %q", r.Workbook, r.Sheet, r.Unread)
	}
	// The preview is of the draft as a pipeline run would read it.
	p := r.Preview
	if p == nil || p.Format != "excel" || p.File != "branch-sales-11.xlsx" || p.Undeclared || len(p.Problems) != 0 {
		t.Fatalf("the preview is %+v", p)
	}
	sameLines(t, "the draft reads", rowsRead(*p), []string{
		"A-1001 | Quill & Sons | 40 | 212 | 2026-11-02",
		"A-1002 | Larkfield Mills | 15 | 79.5 | 2026-11-03",
	})
	if got := droppedLine(p.Sheets[0].Dropped); got != "blank 0, repeated_header 0, drop_rows: Total 1" {
		t.Errorf("the draft drops %s", got)
	}
	// It writes no file.
	if got := filesIn(t, dir); !slices.Equal(got, []string{"branch-sales-11.xlsx"}) {
		t.Errorf("the workbook's folder holds %q after the draft", got)
	}
}

func TestValidateRefusesADraftAsItStandsForItsThreeBlanksAndNothingElse(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: unused-*.csv\nformat: csv\ncolumns:\n  id: int\n")
	s.put(t, "branch-sales-11.xlsx", novemberSales())
	r, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: filepath.Join(s.root, "branch-sales-11.xlsx")})
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, s.dir, map[string]string{"pipelines/branch_sales.yaml": r.Draft})
	v, err := suggester(nil).Validate(context.Background(), engine.ValidateRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, problem := range v.Problems {
		problems = append(problems, problem.Path+": "+problem.Message)
	}
	sameLines(t, "validate says of the draft", problems, []string{
		"pipelines/branch_sales.yaml: source: expected a string, found nothing",
		"pipelines/branch_sales.yaml: target: expected a string, found nothing",
		"pipelines/branch_sales.yaml: strategy: expected a string, found nothing",
	})
	// With the three filled in by its author it is a pipeline.
	filled := strings.NewReplacer("source:\n", "source: share\n", "target:\n", "target: dbo.branch_sales\n", "strategy:\n", "strategy: full\n").Replace(r.Draft)
	writeIn(t, s.dir, map[string]string{"pipelines/branch_sales.yaml": filled})
	if v, err = suggester(nil).Validate(context.Background(), engine.ValidateRequest{ProjectDir: s.dir}); err != nil || !v.Valid {
		t.Errorf("the draft with its blanks filled: %v, %+v", err, v.Problems)
	}
}

func TestSuggestDraftsForAPipelineFromTheNewestWorkbookItsSourceHolds(t *testing.T) {
	t.Parallel()
	// The pipeline is as its author begins it: a source and a pattern.
	s := newPreviewed(t, "")
	writeIn(t, s.dir, map[string]string{"pipelines/orders.yaml": "source: share\nfiles: branch-sales-{month}.xlsx\nformat: excel\n"})
	old := workbooktest.New()
	old.Sheet("Sales").Row(1, "Ref", "Qty").Row(2, "R1", 1)
	s.put(t, "branch-sales-10.xlsx", string(old.Bytes()))
	s.put(t, "branch-sales-11.xlsx", novemberSales())
	earlier := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(s.root, "branch-sales-10.xlsx"), earlier, earlier); err != nil {
		t.Fatal(err)
	}
	before := filesIn(t, s.dir)
	r, err := suggester(map[string]string{"SHARE_ROOT": s.root}).Suggest(context.Background(), engine.SuggestRequest{ProjectDir: s.dir, Of: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	// The draft keeps the pipeline's pattern, and still leaves its source
	// blank: it is a draft to check, not the pipeline's file.
	want := strings.Replace(novemberDraft, "files: branch-sales-11.xlsx", `files: "branch-sales-{month}.xlsx"`, 1)
	if lessItsNotes(r.Draft) != want {
		t.Errorf("the draft is\n%s\nwant, below its notes,\n%s", r.Draft, want)
	}
	if p := r.Preview; p == nil || p.Pipeline != "orders" || p.Source != "share" || p.File != "branch-sales-11.xlsx" || p.Matched != 2 || len(rowsRead(*p)) != 2 {
		t.Errorf("the preview is %+v", p)
	}
	if after := filesIn(t, s.dir); !slices.Equal(before, after) {
		t.Errorf("the project holds %q after the draft, and held %q", after, before)
	}
}

func TestSuggestTakesWhereTheTableIsFromWhoeverAsks(t *testing.T) {
	t.Parallel()
	b := workbooktest.New()
	b.Sheet("Notes").Row(1, "Read me first")
	b.Sheet("Board").
		Row(1, nil, "Depots", nil, nil, "Contacts").
		Row(2, nil, "Depot", "Orders", nil, "Name", "Town").
		Row(3, nil, "Kelso Street", 410, nil, "A. Marsh", "Kelso").
		Row(4, nil, "Harbour Lane", 388, nil, "B. Okoro", "Leith")
	dir := t.TempDir()
	writeIn(t, dir, map[string]string{"board.xlsx": string(b.Bytes())})
	of := filepath.Join(dir, "board.xlsx")
	r, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: of, Sheet: "Board", Range: "E:F", HeaderFirst: 2, HeaderLast: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"  sheet: Board\n", "  range: E:F\n", "  name: nvarchar(20)\n", "  town: nvarchar(10)\n"} {
		if !strings.Contains(r.Draft, line) {
			t.Errorf("the draft has no line %q:\n%s", line, r.Draft)
		}
	}
	sameLines(t, "the draft reads", rowsRead(*r.Preview), []string{"A. Marsh | Kelso", "B. Okoro | Leith"})

	// A sheet of words alone has no row that looks like a header, and says
	// how to give one.
	_, err = suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: of, Sheet: "Board", Range: "E:F"})
	if errorCode(err) != engine.CodeSuggestRefused || !strings.Contains(err.Error(), "--header 3") {
		t.Errorf("with no header to find: %v", err)
	}
	_, err = suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: of, Sheet: "Bored"})
	if errorCode(err) != engine.CodeSuggestRefused || !strings.Contains(err.Error(), `no sheet of the workbook is named Bored: its sheets are Notes, Board`) {
		t.Errorf("with a sheet that is not there: %v", err)
	}
}

func TestSuggestOpensAnEncryptedWorkbookWithThePasswordItsPipelineDeclares(t *testing.T) {
	t.Parallel()
	locked, err := os.ReadFile(filepath.Join(messyWorkbooks, "payroll-2026-10-protected-agile.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	s := newPreviewed(t, "")
	writeIn(t, s.dir, map[string]string{"pipelines/orders.yaml": "source: share\nfiles: payroll-*.xlsx\nformat: excel\nexcel:\n  password: {env: PAYROLL_PASSWORD}\n"})
	s.put(t, "payroll-2026-10.xlsx", string(locked))
	vars := map[string]string{"SHARE_ROOT": s.root, "PAYROLL_PASSWORD": "Harbour-Lane-26"}
	r, err := suggester(vars).Suggest(context.Background(), engine.SuggestRequest{ProjectDir: s.dir, Of: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	// The draft declares the password as the pipeline does, and its preview
	// opens the workbook with it.
	if !strings.Contains(r.Draft, "excel:\n  password: {env: PAYROLL_PASSWORD}\n") || strings.Contains(r.Draft, "Harbour") {
		t.Errorf("the draft is\n%s", r.Draft)
	}
	if p := r.Preview; p == nil || len(p.Problems) != 0 || len(rowsRead(*p)) == 0 {
		t.Errorf("the preview is %+v", p)
	}

	// The variable unset is refused before anything is read, as a run does.
	_, err = suggester(map[string]string{"SHARE_ROOT": s.root}).Suggest(context.Background(), engine.SuggestRequest{ProjectDir: s.dir, Of: "orders"})
	if errorCode(err) != engine.CodeMissingEnvVar || !strings.Contains(err.Error(), "PAYROLL_PASSWORD") {
		t.Errorf("with the password's variable unset: %v", err)
	}
	// By its path there is no pipeline to declare a password, and the
	// refusal says where one is declared.
	_, err = suggester(vars).Suggest(context.Background(), engine.SuggestRequest{Of: filepath.Join(s.root, "payroll-2026-10.xlsx")})
	if errorCode(err) != engine.CodeSuggestRefused || !strings.Contains(err.Error(), "the workbook is encrypted") || !strings.Contains(err.Error(), "scoot suggest PIPELINE") {
		t.Errorf("an encrypted workbook by its path: %v", err)
	}
}

func TestSuggestRefusesWhatItCannotDraftFromAndSaysWhy(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: orders-*.csv\nformat: csv\ncolumns:\n  id: int\n")
	s.put(t, "orders-1.csv", "id\n1\n")
	s.put(t, "page.xlsx", "<html><body>Sign in</body></html>")
	vars := map[string]string{"SHARE_ROOT": s.root}
	for _, c := range []struct {
		of   string
		code engine.ErrorCode
		says string
	}{
		{"orders", engine.CodeSuggestRefused, "the pipeline orders reads csv files: suggest drafts the declaration of a workbook"},
		{"returns", engine.CodeUnknownPipeline, `there is no pipeline "returns"`},
		{filepath.Join(s.root, "missing.xlsx"), engine.CodeSuggestRefused, "there is no file"},
		{filepath.Join(s.root, "orders-1.csv"), engine.CodeSuggestRefused, "suggest drafts the declaration of a workbook, an .xlsx or .xlsm file"},
		{filepath.Join(s.root, "page.xlsx"), engine.CodeSuggestRefused, `the data file page.xlsx could not be read: the workbook "page.xlsx": not a workbook: it begins as a web page does`},
	} {
		_, err := suggester(vars).Suggest(context.Background(), engine.SuggestRequest{ProjectDir: s.dir, Of: c.of})
		if errorCode(err) != c.code || !strings.Contains(err.Error(), c.says) {
			t.Errorf("suggest %s: %v\nwant %s, saying %s", c.of, err, c.code, c.says)
		}
	}
}
