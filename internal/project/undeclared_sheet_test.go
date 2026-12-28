package project_test

// A workbook pipeline that declares no columns yet (file sources spec #394,
// section 22; issue #416): validate refuses it, and a preview is let
// through to show its sheets' cells.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

func TestAWorkbookPipelineWithNoColumnsIsRefusedByValidateAndLetThroughToAPreview(t *testing.T) {
	const top = "source: sales_share\nfiles: sales-*.xlsx\nformat: excel\ntarget: stg.sales\nstrategy: full\n"
	orders := func(loaded *project.Loaded) *project.Pipeline {
		for _, p := range loaded.Project.Pipelines {
			if p.Name == "orders" {
				return p
			}
		}
		t.Fatal("the pipeline was not loaded")
		return nil
	}
	for name, text := range map[string]string{
		"nothing declared":  top,
		"only the sheet":    top + "excel:\n  sheet: Sales*\n  range: B:F\n",
		"an empty block":    top + "excel: {}\n",
		"a sheet's pattern": top + "excel:\n  sheets: Sales {month}\n",
	} {
		loaded := load(t, share("type: local\nroot: /mnt/sales\n", text))
		p := orders(loaded)
		if len(loaded.Problems) == 0 || !p.DeclaresNoColumns() {
			t.Errorf("%s: validate finds %d problems and DeclaresNoColumns is %t, want some and true", name, len(loaded.Problems), p.DeclaresNoColumns())
		}
		if left := loaded.ProblemsOfAPreview(p); len(left) != 0 {
			t.Errorf("%s: a preview is refused for %v", name, left)
		}
	}
	// Any other problem stands in a preview's way, and so does every one of
	// a pipeline that lists its columns.
	loaded := load(t, share("type: local\nroot: /mnt/sales\n", top+"excel:\n  sheet: ''\n  ends_at: ''\n"))
	left := loaded.ProblemsOfAPreview(orders(loaded))
	if len(left) != 2 || !strings.Contains(left[0].Message, "sheet:") || !strings.Contains(left[1].Message, "ends_at:") {
		t.Errorf("a preview is refused for %v, want the two problems of the keys given", left)
	}
	loaded = load(t, share("type: local\nroot: /mnt/sales\n", top+"columns:\n  shop: nvarchar(20)\n"))
	if p := orders(loaded); p.DeclaresNoColumns() || len(loaded.ProblemsOfAPreview(p)) != len(loaded.Problems) || len(loaded.Problems) == 0 {
		t.Errorf("a pipeline that lists columns: %v of its %v problems stand in a preview's way", loaded.ProblemsOfAPreview(p), loaded.Problems)
	}
}
