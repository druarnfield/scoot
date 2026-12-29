package local_test

// A preview's words are a run's: the same file, previewed and run (file
// sources spec #394, section 22; issue #403).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestPreviewReportsWhatAFileIsRefusedForAsARunDoes(t *testing.T) {
	t.Parallel()
	s := newShare(t, testdb.New(t), "in/orders.csv")
	header := strings.SplitAfter(novemberOrders, "\n")[0]
	for name, content := range map[string]string{
		"values that do not fit": header + "A-1,five,\"1,204.50\",yes,2/11/2026,,\nA-2,6,,maybe,2026-11-02,,\nA-3,7.5,1,,2026-02-30,,\n",
		"a record too short":     header + "A-1,1,1,,,,\nA-2,2\n",
		"a header renamed":       "Order Number,Units,Net,Paid,Ordered On,Packed At\nA-1,1,1,,,\n",
		"no byte":                "",
	} {
		s.put(t, "in/orders.csv", content)
		result, _ := s.run(t)
		failed := fileRunFailed(t, result, engine.FailExtractFailed)
		r, err := local.New(engine.Options{LookupEnv: env(map[string]string{"SHARE_ROOT": s.root})}).Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "orders"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(r.Problems) != 1 || !strings.Contains(failed, r.Problems[0]) {
			t.Errorf("%s: the preview says\n  %q\nand the run\n  %s", name, r.Problems, failed)
		}
		if len(r.Columns) != 6 {
			t.Errorf("%s: %d columns are shown, want the 6 the pipeline lists", name, len(r.Columns))
		}
	}
}

// What a preview says a value became is what a run loads.
func TestPreviewShowsWhatARunLoads(t *testing.T) {
	t.Parallel()
	s := newShare(t, testdb.New(t), "in/orders.csv")
	s.put(t, "in/orders.csv", novemberOrders)
	result, _ := s.run(t)
	loaded(t, result)
	r, err := local.New(engine.Options{LookupEnv: env(map[string]string{"SHARE_ROOT": s.root})}).Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	var became []string
	for _, record := range r.Records.Shown {
		values := make([]string, len(record.Values))
		for i, v := range record.Values {
			if values[i] = "NULL"; v.Became != nil {
				values[i] = *v.Became
			}
		}
		became = append(became, strings.Join(values, " | "))
	}
	sameLines(t, "the preview shows", became, s.target(t))
}
