package cli_test

// What the commands print of a pipeline that reads data files (file sources
// spec #394, sections 17 and 20).

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// filePlan is the plan of one pipeline that reads a CSV file from a local
// source, on its first run.
func filePlan() engine.PlanResult {
	result := firstRun()
	p := &result.Pipelines[0]
	p.Source, p.SourceType = "share", "local"
	p.Files = &engine.PlanFiles{Listed: 3, Matched: 1, FileSet: []engine.PlanFile{{Name: "2026/orders.csv", Reason: engine.FileNew, NameParts: map[string]string{}}}}
	return result
}

// The promise of a plan is worded for a file pipeline: no row of a data file
// is read into a table, and a plan that opens no data file cannot show what
// only reading one finds.
func TestPlanTextWordsItsPromiseForAFilePipeline(t *testing.T) {
	r := planCommand(planEngine{result: filePlan()}, nil)
	header, _, _ := strings.Cut(r.stdout, "\n\n")
	for _, want := range []string{
		"Metadata only: no source rows were read, no row of a data file was read into a table, and nothing was written.\n",
		"No data file was fetched or opened: a plan lists data files, so it cannot show a header that lacks a column or a value that does not fit: scoot preview PIPELINE does.\n",
	} {
		if !strings.Contains(header+"\n", want) {
			t.Errorf("the header does not say %q:\n%s", want, header)
		}
	}
	// A source that could not be listed has no files, and is a file source
	// all the same.
	unlisted := filePlan()
	unlisted.Pipelines[0].Files = nil
	if r := planCommand(planEngine{result: unlisted}, nil); !strings.Contains(r.stdout, "no row of a data file was read into a table") {
		t.Errorf("the plan of a file source that was not listed keeps the promise of a database:\n%s", r.stdout)
	}
	// A plan with no file pipeline says what it always has.
	if r := planCommand(planEngine{result: firstRun()}, nil); !strings.Contains(r.stdout, "\nMetadata only: no source rows were read.\n") || strings.Contains(r.stdout, "data file") {
		t.Errorf("the plan of a database pipeline speaks of data files, or lost its line:\n%s", r.stdout)
	}
}

func TestAFileFinishedLogLineHasTheFileAndItsBytes(t *testing.T) {
	eng := succeededRun()
	eng.events = append(eng.events[:2:2], append([]engine.Event{{
		Event: engine.EventFileFinished, Level: engine.LevelInfo, RunID: ptr(runID), Pipeline: ptr("orders"),
		File: ptr("2026/orders.csv"), Rows: ptr(int64(3)), Bytes: ptr(int64(212)), DurationMS: ptr(int64(0)),
		Message: "file 2026/orders.csv finished: 3 rows, 212 bytes in 0.0 s",
	}}, eng.events[2:]...)...)
	r, _ := logRun(eng, nil, false, "run", "--log-format", "json")
	lines := jsonLines(t, r.stderr)
	if len(lines) != 6 {
		t.Fatalf("%d lines, want 6:\n%s", len(lines), r.stderr)
	}
	line := lines[2]
	if got, want := keys(line), []string{"bytes", "duration_ms", "event", "file", "level", "msg", "pipeline", "rows", "run_id", "time"}; !reflect.DeepEqual(got, want) {
		t.Errorf("file_finished keys = %v, want %v", got, want)
	}
	if line["event"] != "file_finished" || line["file"] != "2026/orders.csv" || line["rows"] != 3.0 || line["bytes"] != 212.0 || line["duration_ms"] != 0.0 {
		t.Errorf("file_finished = %v", line)
	}
	// No other line gains the fields.
	for i, l := range lines {
		if _, has := l["file"]; has && i != 2 {
			t.Errorf("line %d has a file: %v", i+1, l)
		}
		if _, has := l["bytes"]; has && i != 2 {
			t.Errorf("line %d has bytes: %v", i+1, l)
		}
	}
	// The text log says the same in words.
	text, _ := logRun(eng, nil, false, "run")
	if !strings.Contains(text.stderr, "file 2026/orders.csv finished: 3 rows, 212 bytes in 0.0 s") {
		t.Errorf("the text log lacks the file's line:\n%s", text.stderr)
	}
}

func TestStatusOfOneRunShowsAFilePipelinesPatternAndItsFiles(t *testing.T) {
	h := oneRun()
	p := &h.Pipelines[0]
	p.Source, p.SourceKind, p.SourceObject = ptr("share"), ptr("local"), ptr("")
	p.FilePattern = ptr("2026/orders.csv")
	p.FilesListed, p.FilesMatched, p.FilesRead, p.FilesLeftOut, p.RowsDropped = ptr(int64(36)), ptr(int64(3)), ptr(int64(2)), ptr(int64(1)), ptr(int64(0))
	r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
	for _, want := range []string{"\n    source: share (local), files 2026/orders.csv\n", "\n    files: 3 matched, 2 read, 1 left out\n"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the status lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "not recorded") && !strings.Contains(statusCommand(statusEngine{result: oneRun()}, nil, "--run", h.Run.RunID).stdout, "not recorded") {
		t.Errorf("the status says a value of the file pipeline was not recorded:\n%s", r.stdout)
	}

	// A pipeline run that failed before it read a file shows what it listed,
	// and rows dropped are shown when there are some.
	p.FilesRead, p.RowsDropped = nil, nil
	if r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID); !strings.Contains(r.stdout, "\n    files: 3 matched, 1 left out\n") {
		t.Errorf("the status of a run that read no file:\n%s", r.stdout)
	}
	p.FilesRead, p.RowsDropped = ptr(int64(2)), ptr(int64(14))
	if r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID); !strings.Contains(r.stdout, "\n    files: 3 matched, 2 read, 1 left out; 14 rows dropped\n") {
		t.Errorf("the status of a run that dropped rows:\n%s", r.stdout)
	}
	// One whose file pattern its engine did not record says so.
	p.FilePattern, p.NotRecorded = nil, []string{"file_pattern"}
	if r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID); !strings.Contains(r.stdout, "\n    source: share (local), files not recorded\n") {
		t.Errorf("the status of a run with no file pattern:\n%s", r.stdout)
	}
}
