package cli_test

// The plan's text of a file pipeline that reads again, or whose source moved
// (file sources spec #394, section 17; issue #408).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestPlanTextCountsTheFilesARereadReads(t *testing.T) {
	result := filePlan()
	result.Pipelines[0].Files = &engine.PlanFiles{Listed: 3, Matched: 3, FileSet: []engine.PlanFile{
		{Name: "a.csv", Reason: engine.FileReread}, {Name: "b.csv", Reason: engine.FileNew}, {Name: "c.csv", Reason: engine.FileReread},
	}}
	if r := planCommand(planEngine{result: result}, nil); !strings.Contains(r.stdout, "3 of 3 matching files: 2 reread, 1 new; 3 names listed") {
		t.Errorf("the plan does not count the files reread:\n%s", r.stdout)
	}
}

// After a move a plan hashes every matching file, and then it does look.
func TestPlanTextSaysOfNewNamesOnlyWhereItDidNotLook(t *testing.T) {
	const says = "A plan does not look for loaded content under a new name"
	appends := func(change func(*engine.PipelinePlan)) string {
		result := filePlan()
		p := &result.Pipelines[0]
		p.Strategy = "append"
		change(p)
		return planCommand(planEngine{result: result}, nil).stdout
	}
	if out := appends(func(*engine.PipelinePlan) {}); !strings.Contains(out, says) {
		t.Errorf("the plan of an append does not say %q:\n%s", says, out)
	}
	for name, change := range map[string]func(*engine.PipelinePlan){
		"a moved root": func(p *engine.PipelinePlan) {
			p.Warnings = []engine.Warning{{Code: engine.WarnRootMoved, Message: "the source share is elsewhere"}}
		},
		"a renamed file": func(p *engine.PipelinePlan) {
			p.Outcome, p.Block = engine.PlanBlocked, &engine.Block{Code: engine.BlockLoadedFileRenamed, Message: "renamed"}
		},
	} {
		if out := appends(change); strings.Contains(out, says) {
			t.Errorf("%s: the plan says %q, and it looked:\n%s", name, says, out)
		}
	}
}
