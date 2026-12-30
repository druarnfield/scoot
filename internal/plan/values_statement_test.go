package plan_test

// What a plan's document says of the values statements the plan ran (issue
// #493).

import (
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

// A plan's document says, of each pipeline, whether the plan ran its values
// statement: of one whose statement ran, would it run or is it blocked, and
// not of one whose chunk values are a list, nor of one that reads no chunks.
func TestPlanOfValuesStatements(t *testing.T) {
	months := []source.Column{
		{Name: "Month", Type: "xsd:long", Nullable: true},
		{Name: "Amount", Type: "xsd:decimal", Nullable: true},
	}
	c := catalog{
		types: map[string]string{"cube": "ssas"},
		columns: map[string][]source.Column{
			"cube:the query file queries/budget.dax":   months,
			"cube:the query file queries/forecast.dax": months,
			"cube:the query file queries/sales.dax":    months,
			"cube:the query file queries/stock.dax":    months,
			"cube:the query file queries/totals.dax":   months,
		},
		databases:     []string{"dw"},
		schemas:       []string{"dw.stg"},
		createSchemas: true,
	}
	of := func(name string) pipeline {
		return pipeline{name: name, source: "cube", object: "the query file queries/" + name + ".dax", query: true, target: "dw.stg." + name, strategy: "full"}
	}
	inputs := c.inputs(of("budget"), of("forecast"), of("sales"), of("stock"), of("totals"))
	// budget lists its chunk values. forecast and sales each have a values
	// statement that ran, and stock one whose values cannot be chunk values.
	// totals reads no chunks.
	for _, i := range []int{0, 1, 2, 3} {
		inputs[i].Source.Chunked = true
	}
	for _, i := range []int{1, 2, 3} {
		inputs[i].Source.ValuesStatementRan = true
	}
	inputs[3].Source.Columns = nil
	inputs[3].Source.InvalidChunkValues = "it returned 1 twice, in rows 1 and 3"

	result := plan.Result(plan.Header{Project: "finance_dw", Environment: "prod", StateSchemaExists: true}, inputs)
	golden(t, "values_statements.json", document(t, result))

	ran := map[string]bool{}
	for _, p := range result.Pipelines {
		ran[p.Pipeline] = p.ValuesStatementRan
	}
	for name, want := range map[string]bool{"budget": false, "forecast": true, "sales": true, "stock": true, "totals": false} {
		if ran[name] != want {
			t.Errorf("%s: values_statement_ran is %v, want %v", name, ran[name], want)
		}
	}
	if b := result.Pipelines[3].Block; b == nil || b.Code != engine.BlockInvalidChunkValues {
		t.Errorf("stock: block %+v, want %s", b, engine.BlockInvalidChunkValues)
	}
}
