package main_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// scoot preview of a workbook through the image's CLI (file sources spec
// #394, section 22; issue #416): row by row, as a table, as its stored cells
// where no column is declared, and a workbook a run would fail on ends it
// with exit code 1.
func TestImagePreviewOfAWorkbook(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	b := workbooktest.New()
	b.Sheet("Sales").
		Row(1, "Monthly sales").
		Row(3, "Shop", "Units", "Sold on").
		Row(4, "Shop 1", 4, workbooktest.Formatted{Number: "46328", Format: "dd/mm/yyyy"}).
		Row(5, "Total", 4)
	drop := projectDir(t, map[string]string{
		"in/sales-10.xlsx": string(b.Bytes()),
		"in/sales-11.xlsx": "<html><body>Sign in</body></html>",
	})
	const top = "source: share\nfiles: in/sales-*.xlsx\nformat: excel\nstrategy: full\n"
	share := map[string]string{"sources/share.yaml": "type: local\nroot: /drop\n"}
	declared := imageProject(t, f, map[string]string{
		"sales": top + "target: " + f.Table("sales") + "\nexcel:\n  every_row_has: [shop]\n  drop_rows: [Total]\ncolumns:\n  shop: nvarchar(20)\n  units: int\n  sold_on: date\n",
	}, share)
	// A pipeline with no columns is not valid, and so has a project of its
	// own: it is previewed all the same.
	draft := imageProject(t, f, map[string]string{"sales": top + "target: " + f.Table("sales") + "\n"}, share)
	preview := func(dir string, args ...string) result {
		t.Helper()
		cmd, stdout, stderr := scootContainer(t, img, dir, nil, []string{"--volume", drop + ":/drop:ro"}, "preview", append([]string{"sales"}, args...)...)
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
		said := strings.Join(strings.Fields(r.stdout), " ")
		for _, text := range texts {
			if !strings.Contains(said, text) {
				t.Errorf("%s: it does not say %q", what, text)
			}
		}
		if t.Failed() {
			t.Fatalf("%s:\n%s%s", what, r.stdout, r.stderr)
		}
	}

	says("row by row", preview(declared, "--file", "in/sales-10.xlsx"), 0,
		"the excel file in/sales-10.xlsx on the source share, one of 2 data files that match",
		`Sheet "Sales": 1 row of data read. The header is row 3. The table ends at row 5, where the sheet ends.`,
		`shop A "Shop"`, "row 1: above the header", "row 3: the header",
		`row 4: read shop A4 "Shop 1" Shop 1 units B4 4 4 sold_on C4 46328 (dd/mm/yyyy) 2026-11-02`,
		`row 5: dropped by drop_rows: Total: A5 "Total" B5 4`)
	says("as a table", preview(declared, "--file", "in/sales-10.xlsx", "--table"), 0,
		"ROW shop units sold_on 4 Shop 1 4 2026-11-02", "Rows not read, by reason:", `dropped by drop_rows: Total row 5 A5 "Total" B5 4`)
	says("a file that is no workbook", preview(declared, "--file", "in/sales-11.xlsx"), 1,
		"A run would fail:", "the data file in/sales-11.xlsx could not be read", "it begins as a web page does")
	says("with no columns declared", preview(draft, "--file", "in/sales-10.xlsx", "--records", "2"), 0,
		"The pipeline declares no columns, so these are the cells of its sheets as the workbook stores them.",
		`Sheet "Sales": 4 rows hold a cell.`, `row 3: A3 "Shop" B3 "Units" C3 "Sold on"`, "The first 2 rows that hold a cell are shown, of 4.")

	r := preview(declared, "--file", "in/sales-10.xlsx", "--format", "json")
	var doc struct {
		File   string `json:"file"`
		Sheets []struct {
			Sheet    string `json:"sheet"`
			RowsRead int64  `json:"rows_read"`
		} `json:"sheets"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || r.code != 0 || doc.File != "in/sales-10.xlsx" || len(doc.Sheets) != 1 || doc.Sheets[0].RowsRead != 1 {
		t.Errorf("--format json: exit %d, %v\n%s%s", r.code, err, r.stdout, r.stderr)
	}
}
