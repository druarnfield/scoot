package cli_test

// What plan prints of the loaded files a run would leave out, and what a
// warning line with a code looks like in the JSON log (file sources spec
// #394, sections 17 and 20; issue #405).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// appendPlan is a plan whose append pipeline matched five data files: two it
// would read, one of them changed, and three loaded, one of which the plan
// read to see whether it had changed.
func appendPlan() engine.PlanResult {
	result := filePlan()
	p := &result.Pipelines[0]
	p.Strategy = "append"
	p.Files = &engine.PlanFiles{
		Listed: 6, Matched: 5, Loaded: 3, Fetched: engine.PlanFetched{Files: 2, Bytes: 4096, Hashed: 2},
		FileSet: []engine.PlanFile{
			{Name: "in/orders-1.csv", Reason: engine.FileChanged, NameParts: map[string]string{}},
			{Name: "in/orders-5.csv", Reason: engine.FileNew, NameParts: map[string]string{}},
		},
	}
	return result
}

func TestPlanTextCountsTheLoadedFilesAndSaysWhatItReadAndWhy(t *testing.T) {
	r := planCommand(planEngine{result: appendPlan()}, nil)
	header, _, _ := strings.Cut(r.stdout, "\n\n")
	for _, want := range []string{
		"Metadata only: no source rows were read, no row of a data file was read into a table, and nothing was written.\n",
		"2 data files (4,096 bytes) were read: 2 to see whether they changed. A plan reads no row into a table and opens no other file, so it cannot show a header that lacks a column or a value that does not fit: scoot preview PIPELINE does.\n",
		"A plan does not look for loaded content under a new name: a run of an append pipeline warns of it.\n",
	} {
		if !strings.Contains(header+"\n", want) {
			t.Errorf("the header does not say %q:\n%s", want, header)
		}
	}
	for _, want := range []string{
		"\n    files: 6 names listed, 5 matched, 3 left out as loaded\n",
		"\n    reads 2 data files: 1 changed, 1 new\n",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the plan lacks %q:\n%s", want, r.stdout)
		}
	}

	// A plan that read nothing says so as before, and a pipeline that is no
	// append is told nothing of new names.
	full := filePlan()
	if r := planCommand(planEngine{result: full}, nil); !strings.Contains(r.stdout, "No data file was fetched or opened") || strings.Contains(r.stdout, "under a new name") {
		t.Errorf("the plan of a full pipeline:\n%s", r.stdout)
	}
}

// A pipeline with nothing to review keeps its one row, and the note counts
// what is loaded.
func TestPlanTextNotesTheLoadedFilesOfAPipelineWithNothingToReview(t *testing.T) {
	result := appendPlan()
	p := &result.Pipelines[0]
	action := engine.ActionInsert
	p.Action, p.FirstRun, p.CreatesSchema, p.Definition, p.Warnings = &action, false, false, nil, nil
	r := planCommand(planEngine{result: result}, nil)
	if want := "2 of 5 matching files: 1 changed, 1 new; 3 left out as loaded; 6 names listed\n"; !strings.Contains(r.stdout, want) {
		t.Errorf("the row lacks the note %q:\n%s", want, r.stdout)
	}

	// Every matching file is loaded: a run reads nothing.
	p.Action, p.Files = nil, &engine.PlanFiles{Listed: 6, Matched: 5, Loaded: 5, FileSet: []engine.PlanFile{}}
	r = planCommand(planEngine{result: result}, nil)
	if want := "no new data file: the 5 matching files are loaded, and a run changes nothing; 6 names listed\n"; !strings.Contains(r.stdout, want) || r.code != 0 {
		t.Errorf("exit %d, and the row lacks the note %q:\n%s", r.code, want, r.stdout)
	}
}

func TestAWarningLineWithACodeHasItInTheJSONLog(t *testing.T) {
	eng := succeededRun()
	code := engine.WarnSameContentLoaded
	eng.events = append(eng.events[:2:2], append([]engine.Event{{
		Event: engine.EventLog, Level: engine.LevelWarn, RunID: ptr(runID), Pipeline: ptr("orders"), Code: &code,
		Message: "the data file b.csv has the same content as the loaded file a.csv",
	}}, eng.events[2:]...)...)
	r, _ := logRun(eng, nil, false, "run", "--log-format", "json")
	lines := jsonLines(t, r.stderr)
	if len(lines) != 6 {
		t.Fatalf("%d lines, want 6:\n%s", len(lines), r.stderr)
	}
	if line := lines[2]; line["code"] != "same_content_loaded" || line["level"] != "warn" {
		t.Errorf("the warning's line is %v, want the code same_content_loaded", line)
	}
	// No other line gains the key.
	for i, line := range lines {
		if _, has := line["code"]; has && i != 2 {
			t.Errorf("line %d has a code: %v", i, line)
		}
	}
}
