package local

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// What a run says of a sweep, word for word: at the start of a pipeline run
// that it sweeps, or that the sweep has no effect and why; as a warning how
// many rows the source no longer has; and on the closing line what the sweep
// found (#321, section 9).
func TestTheTextOfARunWithASweep(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	text := func(v string) *string { return &v }
	succeeded := engine.OutcomeSucceeded
	merged := func(extracted, inserted, deleted int64, sweep *engine.RunSweep) engine.PipelineResult {
		return engine.PipelineResult{
			Pipeline: "orders", Target: "dw.stg.orders", Strategy: "merge", Key: []string{"id"}, Outcome: &succeeded,
			RowsExtracted: n(extracted), RowsInserted: n(inserted), RowsDeleted: n(deleted), Sweep: sweep,
			Watermark: &engine.RunWatermark{
				PlanWatermark: engine.PlanWatermark{Column: "changed_at", Recorded: text("2026-12-20 09:00:00.000000"), ReadsFrom: text("2026-12-19 09:00:00.000000"), Reason: engine.ReadFromRecord},
				Value:         text("2026-12-21 09:00:00.000000"),
			},
		}
	}
	in := plan.Input{Pipeline: "orders", Source: plan.Source{Object: "dbo.orders"}, Target: plan.Target{Name: "dw.stg.orders"}}
	watermark := &plan.Watermark{Column: source.Column{Name: "changed_at"}}
	closing := func(pr engine.PipelineResult) string {
		return pipelineFinished("run", pr, pipelinerun.Applied{Action: engine.ActionMerge}, 4200*time.Millisecond).Message
	}
	lines := []string{
		(&plan.Sweep{Compares: true}).Says(in, watermark),
		(&plan.Sweep{NoEffect: "this is the first run into dw.stg.orders, which reads every row"}).Says(in, watermark),
		definition.RowsNotAtSource("dw.stg.orders", 1200),
		definition.RowsNotAtSource("dw.stg.orders", 1),
		closing(merged(1200, 1002, 1001, &engine.RunSweep{Compared: 150000, Missing: 1, Different: 1, Ranges: 1, MS: 476})),
		closing(merged(1000, 1000, 1000, &engine.RunSweep{Compared: 150000, MS: 61500})),
		closing(merged(1000, 1000, 1000, nil)),
	}
	got := strings.Join(lines, "\n") + "\n"
	path := filepath.Join("testdata", "run_sweep.txt")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run the test with -update to write it)", err)
	}
	if got != string(want) {
		t.Errorf("the text of a run with a sweep:\n got:\n%s\nwant:\n%s", got, want)
	}
	// The spec's own line.
	if !strings.Contains(got, "the sweep compared 150,000 rows in 476 ms: 1 missing, 1 different, read again in 1 range") {
		t.Errorf("the closing line is not the spec's:\n%s", got)
	}
}
