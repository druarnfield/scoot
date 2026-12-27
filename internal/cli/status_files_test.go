package cli_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestStatusHistoryTextSaysHowManyLoadedFilesATargetHas(t *testing.T) {
	for _, c := range []struct {
		name   string
		loaded engine.LoadedFilesSummary
		want   string
	}{
		{"loaded", engine.LoadedFilesSummary{Files: 1234, Accepted: 2, Newest: &engine.NewestLoadedFile{
			FileName: "2026/sales-12.csv", LoadedAt: "2026-12-02T02:00:09.000Z", RunID: ptr("0190a2b4-0000-7000-8000-000000000002")}},
			"1,234 loaded files, 2 of them accepted\n    newest loaded: 2026/sales-12.csv, 2026-12-02 02:00:09 by run 0190a2b4-0000-7000-8000-000000000002\n"},
		{"none accepted, no run named", engine.LoadedFilesSummary{Files: 1, Newest: &engine.NewestLoadedFile{
			FileName: "a\nb.csv", LoadedAt: "2026-12-02T02:00:09.000Z"}},
			"1 loaded file, none accepted\n    newest loaded: a b.csv, 2026-12-02 02:00:09\n"},
		{"all accepted", engine.LoadedFilesSummary{Files: 2, Accepted: 2}, "2 loaded files, 2 of them accepted\n"},
		{"all forgotten", engine.LoadedFilesSummary{}, "no loaded file\n"},
	} {
		h := oneHistory()
		h.History.PipelineRuns, h.History.DefinitionHistory, h.History.Failure = nil, nil, nil
		h.History.LoadState, h.History.LoadedFiles = nil, &c.loaded
		r := statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders")
		want := "It has never run in this environment.\n\nLoaded files of the target\n    " + c.want
		if !strings.HasSuffix(r.stdout, want) {
			t.Errorf("%s: the history does not end with %q:\n%s", c.name, want, r.stdout)
		}
	}
}

// A merge over data files has a merge key and no watermark, and none is said
// to be missing.
func TestStatusHistoryOfAFilePipelineSaysNothingOfAWatermark(t *testing.T) {
	h := oneHistory()
	h.History.LoadState.Watermark = nil
	h.History.LoadedFiles = &engine.LoadedFilesSummary{Files: 3}
	r := statusCommand(statusEngine{result: h}, nil, "--history", "fact_orders")
	want := "\nLoad state of the target\n    key: order_id, line_no\n\nLoaded files of the target\n    3 loaded files, none accepted\n\nTarget definition"
	if !strings.Contains(r.stdout, want) || strings.Contains(r.stdout, "watermark") {
		t.Errorf("the history lacks %q or speaks of a watermark:\n%s", want, r.stdout)
	}
}
