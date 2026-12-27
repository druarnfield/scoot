package cli_test

// What plan prints of the data files a file pattern picks (file sources spec
// #394, section 17; issue #400).

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// monthsPlan is a plan whose pipeline would read this many data files, twelve
// months to a region.
func monthsPlan(files int) engine.PlanResult {
	result := filePlan()
	listing := &engine.PlanFiles{Listed: int64(files) + 4, Matched: int64(files), Hidden: 1, FileSet: []engine.PlanFile{}}
	for i := range files {
		region, month := fmt.Sprintf("r%d", i/12+1), fmt.Sprintf("%02d", i%12+1)
		listing.FileSet = append(listing.FileSet, engine.PlanFile{
			Name: region + "/sales-" + month + ".csv", Reason: engine.FileNew, NameParts: map[string]string{"region": region, "month": month},
		})
	}
	result.Pipelines[0].Files = listing
	return result
}

func TestPlanTextShowsTheFileSet(t *testing.T) {
	r := planCommand(planEngine{result: monthsPlan(3)}, nil)
	want := `
    files: 7 names listed, 3 matched, 1 passed over as hidden
    reads 3 data files: 3 new
      r1/sales-01.csv  month 01, region r1
      r1/sales-02.csv  month 02, region r1
      r1/sales-03.csv  month 03, region r1
`
	if !strings.Contains(r.stdout, want) || strings.Contains(r.stdout, "more") {
		t.Errorf("the plan lacks %s\nit is\n%s", want, r.stdout)
	}
}

func TestPlanTextShowsTheFirstTenFilesAndEachNamePartsValues(t *testing.T) {
	r := planCommand(planEngine{result: monthsPlan(14)}, nil)
	for _, want := range []string{
		"\n    reads 14 data files: 14 new\n      r1/sales-01.csv ",
		"\n      r1/sales-10.csv  month 10, region r1\n      and 4 more\n",
		"\n      month: 01 (2), 02 (2), 03 (1), 04 (1), 05 (1), 06 (1), 07 (1), 08 (1), 09 (1), 10 (1), 11 (1), 12 (1)\n",
		"\n      region: r1 (12), r2 (2)\n",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the plan lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "r1/sales-11.csv") {
		t.Errorf("the plan names more than ten files:\n%s", r.stdout)
	}
	// Ten are all named, and so need no summary.
	if r := planCommand(planEngine{result: monthsPlan(10)}, nil); strings.Contains(r.stdout, "more\n") || strings.Contains(r.stdout, "month: ") {
		t.Errorf("the plan of ten files sums them up:\n%s", r.stdout)
	}
	// A name part with a value for each file is cut short, and says so.
	many := monthsPlan(60)
	for i := range many.Pipelines[0].Files.FileSet {
		many.Pipelines[0].Files.FileSet[i].NameParts["month"] = fmt.Sprintf("m%03d", i)
	}
	if r := planCommand(planEngine{result: many}, nil); !strings.Contains(r.stdout, "m049 (1) and 10 more values\n") {
		t.Errorf("sixty values are not cut at fifty:\n%s", r.stdout)
	}
}

// A pipeline with nothing to review keeps its one row, with a note.
func TestPlanTextKeepsOneRowForAFilePipelineWithNothingToReview(t *testing.T) {
	result := monthsPlan(3)
	p := &result.Pipelines[0]
	action := engine.ActionTruncateAndSwitch
	p.Action, p.FirstRun, p.CreatesSchema, p.Definition, p.Warnings = &action, false, false, nil, nil
	r := planCommand(planEngine{result: result}, nil)
	if !strings.Contains(r.stdout, "3 of 3 matching files: 3 new; 7 names listed, 1 passed over as hidden\n") {
		t.Errorf("the row has no note of the files:\n%s", r.stdout)
	}
	if strings.Contains(r.stdout, "r1/sales-01.csv") {
		t.Errorf("a pipeline with nothing to review names its files:\n%s", r.stdout)
	}

	// One that finds no file, where that is no failure, says a run does nothing.
	p.Action, p.Files = nil, &engine.PlanFiles{Listed: 4, FileSet: []engine.PlanFile{}}
	r = planCommand(planEngine{result: result}, nil)
	if !strings.Contains(r.stdout, "no matching file: a run changes nothing; 4 names listed\n") || r.code != 0 {
		t.Errorf("exit %d and no note that a run changes nothing:\n%s", r.code, r.stdout)
	}
}

func TestPlanTextShowsTheCountsOfABlockedFilePipeline(t *testing.T) {
	result := monthsPlan(3)
	p := &result.Pipelines[0]
	p.Outcome, p.Action, p.Files = engine.PlanBlocked, nil, &engine.PlanFiles{Listed: 4, Hidden: 1, FileSet: []engine.PlanFile{}}
	p.Block = &engine.Block{Code: engine.BlockNoMatchingFile, Message: "no data file matches"}
	r := planCommand(planEngine{result: result}, nil)
	if !strings.Contains(r.stdout, "\n    files: 4 names listed, none matched, 1 passed over as hidden\n") || strings.Contains(r.stdout, "a run changes nothing") {
		t.Errorf("the blocked entry:\n%s", r.stdout)
	}
}
