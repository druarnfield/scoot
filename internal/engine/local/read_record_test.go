package local_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// readOf is what a status shows of a pipeline run's read, on one line: where
// it started and ended and why, and which of the three it says were not
// recorded.
func readOf(p engine.PipelineStatus) string {
	reason := "null"
	if p.ReadReason != nil {
		reason = string(*p.ReadReason)
	}
	out := fmt.Sprintf("from %s to %s: %s", text(p.ReadFrom), text(p.ReadTo), reason)
	for _, field := range []string{"read_from", "read_to", "read_reason"} {
		if slices.Contains(p.NotRecorded, field) {
			out += ", not recorded " + field
		}
	}
	return out
}

// readShown is readOf of a pipeline's pipeline run in one run, after checking
// that the pipeline's history shows the same of it.
func readShown(t *testing.T, f *testdb.Fixture, dir, runID, pipeline string) string {
	t.Helper()
	byRun, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, RunID: runID})
	if err != nil {
		t.Fatal(err)
	}
	got := readOf(shown(t, byRun, pipeline))
	history, err := statusOf(t, f, engine.StatusRequest{ProjectDir: dir, History: pipeline})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range history.History.PipelineRuns {
		if p.RunID != nil && *p.RunID == runID {
			if in := readOf(p); in != got {
				t.Errorf("%s: the history shows %q and the run %q", pipeline, in, got)
			}
			return got
		}
	}
	t.Fatalf("the history of %s has no run %s", pipeline, runID)
	return ""
}

// Each pipeline run of a merge records where its read started, the watermark
// it recorded, which the next one starts from, and why.
func TestEachPipelineRunOfAMergeRecordsItsRead(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02')")
	merge := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	without := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "id")})
	recorded := func(dir string, run func(*testing.T, *testdb.Fixture, string) (engine.RunResult, *events, error), want string) {
		t.Helper()
		result, _, err := run(t, f, dir)
		succeeded(t, result, err)
		if got := readShown(t, f, dir, result.RunID, "dst"); got != want {
			t.Errorf("recorded %q, want %q", got, want)
		}
	}
	recorded(merge, runIn, "from null to 2026-01-02 00:00:00.000000: first_run")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'a', '2026-01-03')")
	recorded(merge, runIn, "from 2026-01-02 00:00:00.000000 to 2026-01-03 00:00:00.000000: record")
	// A run that reads no row but the one at the watermark ends where it
	// started.
	recorded(merge, runIn, "from 2026-01-03 00:00:00.000000 to 2026-01-03 00:00:00.000000: record")
	recorded(merge, refresh, "from null to 2026-01-03 00:00:00.000000: full_refresh")
	recorded(without, runIn, "from null to null: no_watermark")
	recorded(without, refresh, "from null to null: no_watermark")
	// The watermark was removed with the run that declared none.
	recorded(merge, runIn, "from null to 2026-01-03 00:00:00.000000: watermark_missing")
}

// A skipped pipeline run records nothing of a read, and neither does one of
// another strategy: the values do not apply, and are not "not recorded". Nor
// do they apply to a pipeline run that ended before its read was decided.
func TestOnlyAMergeThatGotAsFarAsItsReadRecordsOne(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01')")
	dir := projectOf(t, f, map[string]string{
		"a_full":      fullPipeline(f, "src", "a_full"),
		"b_grouped":   groupReplacePipeline(f, "src", "b_grouped", "id"),
		"c_appended":  appendPipeline(f, "src", "c_appended"),
		"d_protected": watermarkPipeline(f, "src", "d_protected", "changed_at") + "protected: true\n",
		"e_blocked":   watermarkPipeline(f, "src", "e_blocked", "edited"),
	})
	first, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := refresh(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(second); got != "a_full:succeeded b_grouped:succeeded c_appended:succeeded d_protected:skipped e_blocked:invalid_watermark" {
		t.Fatalf("the full refresh: %s", got)
	}
	for _, c := range []struct{ run, pipeline string }{
		{first.RunID, "a_full"}, {first.RunID, "b_grouped"}, {first.RunID, "c_appended"}, {first.RunID, "e_blocked"}, {second.RunID, "d_protected"},
	} {
		if got := readShown(t, f, dir, c.run, c.pipeline); got != "from null to null: null" {
			t.Errorf("%s: recorded %q, want none of the three", c.pipeline, got)
		}
	}
}
