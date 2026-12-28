package local_test

// The number as shown, through a pipeline run and through preview (file
// sources spec #394, section 12; ADR 0029; issue #417), at the engine
// interface: what a text column of the target holds from cells that hold
// numbers, short_date as a pipeline file gives it, and the failure that
// names the cell. The workbook is generated here, under made-up names.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func despatchLog() *workbooktest.Book {
	b := workbooktest.New()
	format := func(number, code string) workbooktest.Formatted {
		return workbooktest.Formatted{Number: number, Format: code}
	}
	b.Sheet("Log").
		Row(1, "Order No", "Raised", "Logged", "Weight", format("46328", "mmm-yy")).
		Row(2, format("10441", "0000000"), workbooktest.BuiltIn{Number: "46328", ID: 14}, workbooktest.BuiltIn{Number: "46328.5", ID: 22}, format("1200.5", "#,##0.00"), 12).
		Row(3, format("10442", "0000000"), format("46329", "mm-dd-yy"), format("46329.25", `d mmm yyyy h:mm`), 9312350001234, format("0", `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`))
	return b
}

func TestATextColumnOfTheTargetHoldsANumberAsItsCellShowsIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	pipeline := func(block, raised string) map[string]string {
		return map[string]string{"log": "source: share\nfiles: log.xlsx\nformat: excel\ntarget: " + f.Table("log") + "\nstrategy: full\nexcel:\n  every_row_has: [order_no]\n" +
			"  null_words: [\"-\"]\n" + block +
			"columns:\n  order_no: nvarchar(10)\n  raised: " + raised + "\n  logged: {type: nvarchar(20), short_date: d.M.yyyy}\n  weight: nvarchar(20)\n" +
			"  units: {type: nvarchar(5), header: Nov-26}\n"}
	}
	s := workbooks(t, f, pipeline("  short_date: dd/MM/yyyy\n", "nvarchar(20)"))
	s.put(t, "log.xlsx", string(despatchLog().Bytes()))
	loaded(t, first(s.run(t)))
	target := func() []string {
		var out []string
		for _, r := range f.Query(`SELECT CONCAT_WS(N' | ', order_no, raised, logged, weight, units) FROM ` + f.Table("log") + ` ORDER BY order_no`) {
			out = append(out, mssql.String(r[0]))
		}
		return out
	}
	// Leading noughts; built-in 14 by the block's short_date and 22 by the
	// column's own, with H:mm; a format of the workbook's own with the code
	// of built-in 14 as its code is written; General in plain digits; a 0
	// shown as - that is not NULL though - is a null word; and a header
	// cell that holds a date, found as it is shown.
	want := []string{
		"0010441 | 02/11/2026 | 2.11.2026 12:00 | 1,200.50 | 12",
		"0010442 | 11-03-26 | 3 Nov 2026 6:00 | 9312350001234 | -",
	}
	sameLines(t, "the target holds", target(), want)

	// The preview shows each number as the run loaded it.
	previews := local.New(engine.Options{LookupEnv: env(map[string]string{"SHARE_ROOT": s.root})})
	preview, err := previews.Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "log"})
	if err != nil || len(preview.Problems) > 0 || len(preview.Sheets) != 1 {
		t.Fatalf("the preview: %v, %q, %d sheets", err, preview.Problems, len(preview.Sheets))
	}
	var became []string
	for _, row := range preview.Sheets[0].Rows {
		if row.What != engine.PreviewRowRead {
			continue
		}
		var values []string
		for _, v := range row.Values {
			if v.Became == nil {
				values = append(values, "NULL")
				continue
			}
			values = append(values, *v.Became)
		}
		became = append(became, strings.Join(values, " | "))
	}
	sameLines(t, "the preview says the rows became", became, want)

	// With no short_date for a column, the run fails naming the cell, the
	// preview says the same, and the target is as it was.
	writeIn(t, s.dir, map[string]string{"pipelines/log.yaml": pipeline("", "nvarchar(20)")["log"]})
	message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	preview, err = previews.Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "log"})
	if err != nil || len(preview.Problems) != 1 || !strings.Contains(message, preview.Problems[0]) {
		t.Fatalf("the preview: %v, %q; the run: %s", err, preview.Problems, message)
	}
	for _, want := range []string{
		`raised: 1 value does not fit nvarchar(20). log.xlsx, sheet "Log", B2: "46328" is a stored number in a cell of built-in format 14, the short date of whoever opens the workbook`,
		"declare short_date on the column or in the excel block to say how that date is written, or make the column a date column, which takes the cell whatever its format",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("the failure lacks\n  %s\nit is\n  %s", want, message)
		}
	}
	sameLines(t, "the target, which the failed run must not touch, holds", target(), want)

	// A date column takes the cell whatever its format.
	writeIn(t, s.dir, map[string]string{"pipelines/log.yaml": pipeline("", "date")["log"]})
	loaded(t, first(s.run(t)))
	sameLines(t, "the target holds, with raised a date", target(), []string{
		"0010441 | 2026-11-02 | 2.11.2026 12:00 | 1,200.50 | 12",
		"0010442 | 2026-11-03 | 3 Nov 2026 6:00 | 9312350001234 | -",
	})
}
