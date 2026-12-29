package local_test

// preview and suggest of one pipeline pass over the problems of files the
// pipeline does not use (the fix pass of spec #394, the owner's ruling): a
// colleague's half-written pipeline does not stand in the way of a look at
// one's own. A problem in the project file, in the pipeline's own file or in
// the source it reads still stops them.

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestPreviewAndSuggestOfOnePipelinePassOverTheProblemsOfFilesItDoesNotUse(t *testing.T) {
	t.Parallel()
	others := map[string]string{
		"pipelines/half_written.yaml": "source: share\nfiles: [\n",
		"pipelines/returns.yaml":      "source: nowhere\ntarget: dbo.returns\nstrategy: sideways\n",
		"sources/other_share.yaml":    "type: local\n",
	}
	vars := map[string]string{"SHARE_ROOT": ""}
	csv := newPreviewed(t, "files: orders-*.csv\nformat: csv\ncolumns:\n  id: int\n")
	csv.put(t, "orders-1.csv", "id\n1\n")
	writeIn(t, csv.dir, others)
	r, err := csv.preview(engine.PreviewRequest{})
	if err != nil || r.Records == nil || r.Records.Count != 1 || len(r.Problems) != 0 {
		t.Errorf("preview beside other files with problems: %v, %+v", err, r)
	}

	book := newPreviewed(t, "")
	writeIn(t, book.dir, map[string]string{"pipelines/orders.yaml": "source: share\nfiles: branch-sales-*.xlsx\nformat: excel\n"})
	book.put(t, "branch-sales-11.xlsx", novemberSales())
	writeIn(t, book.dir, others)
	vars["SHARE_ROOT"] = book.root
	drafted, err := suggester(vars).Suggest(context.Background(), engine.SuggestRequest{ProjectDir: book.dir, Of: "orders"})
	if err != nil || drafted.Preview == nil || len(rowsRead(*drafted.Preview)) != 2 {
		t.Errorf("suggest beside other files with problems: %v, %+v", err, drafted)
	}

	// What the pipeline does use still stops both, and each problem is said.
	for name, c := range map[string]struct {
		file, content, says string
	}{
		"the project file":    {"scoot_project.yaml", "name: demo\nengine: 0.0.0\n", "scoot_project.yaml"},
		"the pipeline's file": {"pipelines/orders.yaml", "source: share\nfiles: branch-sales-*.xlsx\nformat: excel\ntarget: dbo.orders\nstrategy: sideways\n", "pipelines/orders.yaml"},
		"its source's file":   {"sources/share.yaml", "type: local\n", "sources/share.yaml"},
	} {
		s := newPreviewed(t, "files: branch-sales-*.xlsx\nformat: excel\n")
		s.put(t, "branch-sales-11.xlsx", novemberSales())
		writeIn(t, s.dir, others)
		writeIn(t, s.dir, map[string]string{c.file: c.content})
		_, err := s.preview(engine.PreviewRequest{})
		if errorCode(err) != engine.CodeInvalidProject || !problemIn(err, c.says) || problemIn(err, "half_written") || problemIn(err, "other_share") {
			t.Errorf("preview with a problem in %s: %v", name, problemsOf(err))
		}
		if c.file == "pipelines/orders.yaml" {
			// A draft takes the pipeline's source and pattern, whatever
			// else its file declares.
			continue
		}
		_, err = suggester(map[string]string{"SHARE_ROOT": s.root}).Suggest(context.Background(), engine.SuggestRequest{ProjectDir: s.dir, Of: "orders"})
		if errorCode(err) != engine.CodeInvalidProject || !problemIn(err, c.says) || problemIn(err, "half_written") {
			t.Errorf("suggest with a problem in %s: %v", name, problemsOf(err))
		}
	}
}

// problemsOf are the problems an invalid project's error holds, each as its
// path and message.
func problemsOf(err error) []string {
	var out []string
	if e, ok := err.(*engine.Error); ok {
		for _, p := range e.Problems {
			out = append(out, p.Path+": "+p.Message)
		}
	}
	if out == nil && err != nil {
		out = []string{err.Error()}
	}
	return out
}

func problemIn(err error, path string) bool {
	for _, p := range problemsOf(err) {
		if strings.HasPrefix(p, path) || strings.Contains(p, "/"+path) {
			return true
		}
	}
	return false
}
