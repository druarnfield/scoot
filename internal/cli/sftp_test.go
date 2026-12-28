package cli_test

// What the commands print of a pipeline whose data files are fetched (file
// sources spec #394, sections 17 and 20; issue #421).

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// A plan says what it fetched and why. A local file hashed where it is
// counts as read, and is counted in the same line.
func TestPlanSaysWhatItFetchedAndWhy(t *testing.T) {
	for want, c := range map[string]struct {
		sourceType string
		fetched    engine.PlanFetched
	}{
		"3 data files (4,096 bytes) were fetched: 2 to compare their columns, 1 to see whether it changed. A plan reads no row into a table and opens no other file, so it cannot show": {
			"sftp", engine.PlanFetched{Files: 3, Bytes: 4096, Compared: 2, Hashed: 1}},
		"1 data file (4,096 bytes) was fetched to see whether it changed: a plan reads no row into a table and opens no other file, so it cannot show": {
			"sftp", engine.PlanFetched{Files: 1, Bytes: 4096, Hashed: 1}},
		"1 data file (4,096 bytes) was read to see whether it changed: a plan reads no row": {
			"local", engine.PlanFetched{Files: 1, Bytes: 4096, Hashed: 1}},
		"No data file was fetched or opened: a plan lists data files": {"sftp", engine.PlanFetched{}},
	} {
		result := filePlan()
		p := &result.Pipelines[0]
		p.Source, p.SourceType, p.Files.Fetched = "drop", c.sourceType, c.fetched
		r := planCommand(planEngine{result: result}, nil)
		if header, _, _ := strings.Cut(r.stdout, "\n\n"); !strings.Contains(header, want) {
			t.Errorf("the header of a plan of an %s source does not say %q:\n%s", c.sourceType, want, header)
		}
		if !strings.Contains(r.stdout, "no row of a data file was read into a table") {
			t.Errorf("the plan of an %s source lost a file pipeline's promise:\n%s", c.sourceType, r.stdout)
		}
	}
	// Files of both, in one line: fetched, since some were.
	both := filePlan()
	both.Pipelines = append(both.Pipelines, both.Pipelines[0])
	second := *both.Pipelines[0].Files
	both.Pipelines[1].Pipeline, both.Pipelines[1].SourceType, both.Pipelines[1].Files = "returns", "sftp", &second
	both.Pipelines[0].Files.Fetched = engine.PlanFetched{Files: 1, Bytes: 96, Hashed: 1}
	both.Pipelines[1].Files.Fetched = engine.PlanFetched{Files: 2, Bytes: 4000, Hashed: 2}
	r := planCommand(planEngine{result: both}, nil)
	if want := "3 data files (4,096 bytes) were fetched or read where they are: 3 to see whether they changed."; !strings.Contains(r.stdout, want) {
		t.Errorf("the plan of a local and an sftp source does not say %q:\n%s", want, r.stdout)
	}
}

func TestAFilesFetchedLogLineHasTheFilesTheirBytesAndTheDuration(t *testing.T) {
	eng := succeededRun()
	eng.events = append(eng.events[:2:2], append([]engine.Event{{
		Event: engine.EventFilesFetched, Level: engine.LevelInfo, RunID: ptr(runID), Pipeline: ptr("orders"),
		Files: ptr(int64(12)), Bytes: ptr(int64(340000000)), DurationMS: ptr(int64(41000)),
		Message: "fetched 12 files, 340,000,000 bytes in 41.0 s",
	}}, eng.events[2:]...)...)
	r, _ := logRun(eng, nil, false, "run", "--log-format", "json")
	lines := jsonLines(t, r.stderr)
	if len(lines) != 6 {
		t.Fatalf("%d lines, want 6:\n%s", len(lines), r.stderr)
	}
	line := lines[2]
	if got, want := keys(line), []string{"bytes", "duration_ms", "event", "files", "level", "msg", "pipeline", "run_id", "time"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files_fetched keys = %v, want %v", got, want)
	}
	if line["event"] != "files_fetched" || line["files"] != 12.0 || line["bytes"] != 340000000.0 || line["duration_ms"] != 41000.0 {
		t.Errorf("files_fetched = %v", line)
	}
	// No other line gains the field.
	for i, l := range lines {
		if _, has := l["files"]; has && i != 2 {
			t.Errorf("line %d has files: %v", i+1, l)
		}
	}
	text, _ := logRun(eng, nil, false, "run")
	if !strings.Contains(text.stderr, "fetched 12 files, 340,000,000 bytes in 41.0 s") {
		t.Errorf("the text log lacks the fetch's line:\n%s", text.stderr)
	}
}
