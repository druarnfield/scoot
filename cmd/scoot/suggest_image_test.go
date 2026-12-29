package main_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// scoot suggest through the image's CLI (file sources spec #394, section
// 22; issue #420): the draft of a workbook's declaration and then its
// preview, for a workbook given by its path with no project, and for a
// pipeline that declares no columns yet.
func TestImageSuggestDraftsAWorkbooksDeclarationAndPreviewsIt(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	b := workbooktest.New()
	b.Sheet("Sales").
		Row(1, "Monthly sales").
		Row(3, "Shop", "Units", "Sold on").
		Row(4, "Shop 1", 4, workbooktest.Formatted{Number: "46328", Format: "dd/mm/yyyy"}).
		Row(5, "Shop 2", 7, workbooktest.Formatted{Number: "46329", Format: "dd/mm/yyyy"}).
		Row(6, "Total", 11)
	drop := projectDir(t, map[string]string{"in/sales-10.xlsx": string(b.Bytes()), "in/notes.csv": "a,b\n1,2\n"})
	undeclared := imageProject(t, f, map[string]string{
		"sales": "source: share\nfiles: in/sales-*.xlsx\nformat: excel\nstrategy: full\ntarget: " + f.Table("sales") + "\n",
	}, map[string]string{"sources/share.yaml": "type: local\nroot: /drop\n"})
	suggest := func(args ...string) result {
		t.Helper()
		cmd, stdout, stderr := scootContainer(t, img, undeclared, nil, []string{"--volume", drop + ":/drop:ro"}, "suggest", args...)
		if err := cmd.Run(); err != nil {
			if _, exited := err.(*exec.ExitError); !exited {
				t.Fatalf("docker run: %v", err)
			}
		}
		return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
	}
	says := func(what string, r result, code int, texts ...string) {
		t.Helper()
		if r.code != code {
			t.Errorf("%s: exit %d, want %d", what, r.code, code)
		}
		// Runs of spaces are the layout's.
		said := strings.Join(strings.Fields(r.stdout+r.stderr), " ")
		for _, text := range texts {
			if !strings.Contains(said, text) {
				t.Errorf("%s: it does not say %q", what, text)
			}
		}
		if t.Failed() {
			t.Fatalf("%s:\n%s%s", what, r.stdout, r.stderr)
		}
	}
	const columns = "columns: shop: nvarchar(10) units: int sold_on: date target: strategy:"

	says("a workbook by its path", suggest("/drop/in/sales-10.xlsx"), 0,
		`# A draft by scoot suggest from sales-10.xlsx, sheet "Sales".`,
		"source: files: sales-10.xlsx format: excel excel:", "drop_rows: [Total]", columns,
		"What a pipeline run would read through this draft",
		`Sheet "Sales": 2 rows of data read. The header is row 3.`,
		`row 4: read shop A4 "Shop 1" Shop 1 units B4 4 4 sold_on C4 46328 (dd/mm/yyyy) 2026-11-02`,
		`row 6: dropped by drop_rows: Total: A6 "Total" B6 11`)
	says("a pipeline with no columns", suggest("sales", "--table"), 0,
		`# A draft by scoot suggest from in/sales-10.xlsx, sheet "Sales".`,
		`source: files: "in/sales-*.xlsx" format: excel excel:`, columns,
		"Preview of sales: the excel file in/sales-10.xlsx on the source share.",
		"ROW shop units sold_on 4 Shop 1 4 2026-11-02 5 Shop 2 7 2026-11-03")
	says("where the table is, as told", suggest("/drop/in/sales-10.xlsx", "--sheet", "Sales", "--range", "A:B", "--header", "3"), 0,
		"range: A:B", "columns: shop: nvarchar(10) units: int target: strategy:")
	says("a file that is no workbook", suggest("/drop/in/notes.csv"), 2, "suggest_refused", "is not a workbook")

	r := suggest("/drop/in/sales-10.xlsx", "--format", "json")
	var doc struct {
		Workbook string `json:"workbook"`
		Sheet    string `json:"sheet"`
		Draft    string `json:"draft"`
		Preview  struct {
			Sheets []struct {
				RowsRead int64 `json:"rows_read"`
			} `json:"sheets"`
		} `json:"preview"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || r.code != 0 || doc.Sheet != "Sales" || !strings.Contains(doc.Draft, "\nsource:\n") || len(doc.Preview.Sheets) != 1 || doc.Preview.Sheets[0].RowsRead != 2 {
		t.Errorf("--format json: exit %d, %v\n%s%s", r.code, err, r.stdout, r.stderr)
	}
}
