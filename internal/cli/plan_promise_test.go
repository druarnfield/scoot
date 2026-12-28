package cli_test

// What a plan promises of the data files it read (the fix pass of spec
// #394). Under a group replace that groups by more than a file's name gives,
// a plan looks in each changed file for a first row, so "a plan reads no
// row" was untrue there: its promise is section 17's, that no row is read
// into a table.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestThePlanPromisesOnlyThatNoRowIsReadIntoATable(t *testing.T) {
	for want, fetched := range map[string]engine.PlanFetched{
		"2 data files (4,096 bytes) were read: 2 to see whether they changed. A plan reads no row into a table and opens no other file, so it cannot show": {Files: 2, Bytes: 4096, Hashed: 2},
		"1 data file (4,096 bytes) was read to see whether it changed: a plan reads no row into a table and opens no other file, so it cannot show":        {Files: 1, Bytes: 4096, Hashed: 1},
	} {
		result := engine.PlanResult{Pipelines: []engine.PipelinePlan{{Pipeline: "orders", Source: "share", Outcome: engine.PlanWouldRun, Files: &engine.PlanFiles{Fetched: fetched, FileSet: []engine.PlanFile{}}}}}
		r := runWith(planEngine{result: result}, "plan")
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the plan says\n%s\nwant it to hold\n  %s", r.stdout, want)
		}
		if strings.Contains(r.stdout, "reads no row and") {
			t.Errorf("the plan says it reads no row:\n%s", r.stdout)
		}
	}
}
