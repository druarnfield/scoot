package cli_test

// What plan prints of data files read again with their group (file sources
// spec #394, section 17; issue #407).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestPlanTextCountsTheFilesReadAgainWithTheirGroupApart(t *testing.T) {
	result := appendPlan()
	p := &result.Pipelines[0]
	p.Strategy = "group_replace"
	again := func(name string) engine.PlanFile {
		return engine.PlanFile{Name: name, Reason: engine.FileGroupReadAgain, NameParts: map[string]string{}}
	}
	p.Files.FileSet = append(p.Files.FileSet, again("in/orders-6.csv"))
	if r := planCommand(planEngine{result: result}, nil); !strings.Contains(r.stdout, "\n    reads 3 data files: 1 changed, 1 new, 1 read again with its group\n") {
		t.Errorf("the plan does not count one file read again with its group:\n%s", r.stdout)
	}
	p.Files.FileSet = append(p.Files.FileSet, again("in/orders-7.csv"))
	if r := planCommand(planEngine{result: result}, nil); !strings.Contains(r.stdout, "\n    reads 4 data files: 1 changed, 1 new, 2 read again with their group\n") {
		t.Errorf("the plan does not count two files read again with their group:\n%s", r.stdout)
	}
}
