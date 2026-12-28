package local_test

// scoot suggest of a pipeline that leaves files out with except (the fix
// pass of spec #394): the draft is made from a file the pipeline reads, and
// keeps the key.

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestSuggestDraftsFromAWorkbookThePipelinesExceptDoesNotLeaveOut(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "")
	writeIn(t, s.dir, map[string]string{"pipelines/orders.yaml": "source: share\nfiles: branch-sales-*.xlsx\nformat: excel\nexcept: [\"*-draft.xlsx\", branch-sales-00.xlsx]\n"})
	s.put(t, "branch-sales-11.xlsx", novemberSales())
	// The newest workbook is one the pipeline leaves out: it is laid out
	// another way.
	other := workbooktest.New()
	other.Sheet("Working").Row(1, "Ref", "Qty").Row(2, "R1", 1).Row(3, "R2", 2)
	s.put(t, "branch-sales-12-draft.xlsx", string(other.Bytes()))
	r, err := suggester(map[string]string{"SHARE_ROOT": s.root}).Suggest(context.Background(), engine.SuggestRequest{ProjectDir: s.dir, Of: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Workbook != "branch-sales-11.xlsx" || r.Sheet != "Sales" {
		t.Errorf("the draft is of %s, sheet %s; want branch-sales-11.xlsx, which except does not leave out", r.Workbook, r.Sheet)
	}
	if want := "files: \"branch-sales-*.xlsx\"\nexcept: [\"*-draft.xlsx\", branch-sales-00.xlsx]\nformat: excel\n"; !strings.Contains(r.Draft, want) {
		t.Errorf("the draft does not keep the pipeline's except:\n%s\nwant in it\n%s", r.Draft, want)
	}
	if p := r.Preview; p == nil || p.File != "branch-sales-11.xlsx" || p.Matched != 1 || len(p.Problems) != 0 {
		t.Errorf("the preview is %+v", p)
	}
}
