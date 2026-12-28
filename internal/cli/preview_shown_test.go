package cli_test

// A workbook's preview says, of a cell that holds a number under a number
// format, the number as shown: what a text column loads from it (ADR 0029;
// issue #417).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

func TestPreviewShowsBesideAStoredNumberWhatItsCellShows(t *testing.T) {
	shown := func(at, stored, format, as string) engine.PreviewCell {
		c := *cellOf(at, "number", stored, format)
		if as != "-" {
			c.Shown = &as
		}
		return c
	}
	result := engine.PreviewResult{
		Pipeline: "orders", Source: "share", Format: "excel", Matched: 1, File: "orders.xlsx", Undeclared: true,
		Sheets: []engine.PreviewSheet{{Sheet: "Export", RowsRead: 1, Rows: []engine.PreviewRow{
			{Row: 2, Last: 2, What: "as_stored", Cells: []engine.PreviewCell{
				shown("A2", "10442", "0000000", "0010442"),
				shown("B2", "46328", "built-in format 14", "-"),
				shown("C2", "0", "0;;;@", ""),
				*cellOf("D2", "number", "12", ""),
			}},
		}}},
	}
	r := runWith(previewEngine{result: result}, "preview", "orders")
	want := `    row 2:  A2 10442 (0000000, shown as "0010442")  B2 46328 (built-in format 14)  C2 0 (0;;;@, shown as "")  D2 12` + "\n"
	if r.code != cli.ExitOK || !strings.Contains(r.stdout, want) {
		t.Errorf("exit %d, stdout:\n%s\nwant the line:\n%s", r.code, r.stdout, want)
	}

	// The JSON document holds it as shown, null where scoot does not show
	// the cell.
	r = runWith(previewEngine{result: result}, "preview", "orders", "--format", "json")
	for _, want := range []string{`"format":"0000000","shown":"0010442"`, `"format":"built-in format 14","shown":null`, `"format":"0;;;@","shown":""`} {
		if !strings.Contains(strings.ReplaceAll(strings.ReplaceAll(r.stdout, " ", ""), "\n", ""), strings.ReplaceAll(want, " ", "")) {
			t.Errorf("the JSON document lacks %s:\n%s", want, r.stdout)
		}
	}
}
