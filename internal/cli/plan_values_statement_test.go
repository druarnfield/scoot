package cli_test

// What a plan's header says of the values statements the plan ran (issue
// #493): their rows are source rows, so "no source rows were read" was untrue
// of such a plan.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// header is the lines of a plan's text above its table.
func header(stdout string) string {
	head, _, _ := strings.Cut(stdout, "\n\n")
	return head + "\n"
}

// A plan that ran values statements names their pipelines in its header, and
// does not say that no source rows were read.
func TestPlanTextOfValuesStatements(t *testing.T) {
	r := planCommand(planEngine{result: planned(t, "values_statements")}, nil)
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 for the blocked pipeline, and no stderr", r.code, r.stderr)
	}
	goldenText(t, "plan_values_statements.txt", r.stdout)
	const want = "Metadata only, but for the values statements of forecast, sales and stock: each was run to its end, and no other source row was read. " +
		"A clean plan does not prove the account may read the rows.\n"
	if got := header(r.stdout); !strings.Contains(got, "\n"+want) {
		t.Errorf("the header does not say %q:\n%s", want, got)
	}
	if strings.Contains(r.stdout, "no source rows were read") {
		t.Errorf("the plan says no source rows were read, and it ran three values statements:\n%s", r.stdout)
	}
}

// One values statement is named as one.
func TestPlanTextOfOneValuesStatement(t *testing.T) {
	result := firstRun()
	result.Pipelines[0].SourceType = "ssas"
	result.Pipelines[0].ValuesStatementRan = true
	r := planCommand(planEngine{result: result}, nil)
	want := "Metadata only, but for the values statement of " + result.Pipelines[0].Pipeline + ": it was run to its end, and no other source row was read. " +
		"A clean plan does not prove the account may read the rows.\n"
	if got := header(r.stdout); !strings.Contains(got, "\n"+want) {
		t.Errorf("the header does not say %q:\n%s", want, got)
	}
}

// Beside a pipeline that reads data files, the header keeps what it promises
// of them, with the exception in the place of "no source rows were read".
func TestPlanTextOfAValuesStatementBesideDataFiles(t *testing.T) {
	result := engine.PlanResult{Pipelines: []engine.PipelinePlan{
		{Pipeline: "orders", Source: "share", SourceType: "local", Outcome: engine.PlanWouldRun, Files: &engine.PlanFiles{FileSet: []engine.PlanFile{}}},
		{Pipeline: "sales", Source: "cube", SourceType: "ssas", Outcome: engine.PlanWouldRun, ValuesStatementRan: true},
	}}
	r := planCommand(planEngine{result: result}, nil)
	const want = "Metadata only, but for the values statement of sales: it was run to its end, no other source row was read, " +
		"no row of a data file was read into a table, and nothing was written. A clean plan does not prove the account may read the rows.\n"
	if got := header(r.stdout); !strings.Contains(got, "\n"+want) {
		t.Errorf("the header does not say %q:\n%s", want, got)
	}
}

// A plan that ran no values statement says what it said before, word for
// word: of a chunked pipeline whose values are a list, too.
func TestPlanTextWithNoValuesStatementRunIsUnchanged(t *testing.T) {
	result := firstRun()
	result.Pipelines[0].SourceType = "ssas"
	r := planCommand(planEngine{result: result}, nil)
	const want = "Metadata only: no source rows were read. A clean plan does not prove the account may read the rows.\n"
	if got := header(r.stdout); !strings.Contains(got, "\n"+want) {
		t.Errorf("the header does not say %q:\n%s", want, got)
	}
}
