package local_test

// What a plan says of the values statement it ran (issue #493), through the
// engine against the fake server.

import (
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// A plan that ran a pipeline's values statement to its end says so of that
// pipeline: the statement's rows are source rows, and the plan read them.
func TestPlanSaysItRanThePipelinesValuesStatement(t *testing.T) {
	t.Parallel()
	c := newValuesCube(t, "strategy: full\n")
	c.months("xsd:long", "7", "1")
	c.month("7", cubeMonths, []string{"7", "north", "1.5"})

	p := planned(t, c.plan(t), "sales")
	if p.Outcome != engine.PlanWouldRun {
		t.Fatalf("the plan of sales is %s, want one that would run: %+v", p.Outcome, p.Block)
	}
	if !p.ValuesStatementRan {
		t.Error("the plan ran the values statement of sales, and its result does not say so")
	}
	if stats := c.srv.Stats(); stats.Statements != 2 {
		t.Errorf("the server saw %d statements, want the values statement and the first chunk's", stats.Statements)
	}
}

// A chunked pipeline whose chunk values are a list has no values statement,
// and its plan says none ran.
func TestPlanOfListedChunkValuesSaysNoValuesStatementRan(t *testing.T) {
	t.Parallel()
	c := newChunkedCube(t, "7, 1", "strategy: full\n")
	c.month("7", cubeMonths, []string{"7", "north", "1.5"})

	p := planned(t, c.plan(t), "sales")
	if p.Outcome != engine.PlanWouldRun {
		t.Fatalf("the plan of sales is %s, want one that would run: %+v", p.Outcome, p.Block)
	}
	if p.ValuesStatementRan {
		t.Error("the plan says it ran a values statement, and the pipeline lists its chunk values")
	}
}

// The values statement ran to its end whatever came of the plan after it: a
// pipeline blocked by what the statement returned, or by the pipeline's own
// statement, still had its values read.
func TestABlockedPlanStillSaysItRanTheValuesStatement(t *testing.T) {
	t.Parallel()
	refused := xmlatest.Fault(xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."})
	for name, tc := range map[string]struct {
		serve func(c *cube)
		code  engine.PipelineErrorCode
	}{
		"values that cannot be chunk values": {
			func(c *cube) { c.months("xsd:long", "1", "2", "1") }, engine.BlockInvalidChunkValues,
		},
		"its own statement refused": {
			func(c *cube) {
				c.months("xsd:long", "7")
				c.srv.Reply(monthOf("7"), refused)
			}, engine.BlockSourceMetadataFailed,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newValuesCube(t, "strategy: full\n")
			tc.serve(c)
			if p := blockedBy(t, c.plan(t), "sales", tc.code); !p.ValuesStatementRan {
				t.Error("the plan ran the values statement of sales to its end, and its result does not say so")
			}
		})
	}
}

// A values statement the server refused did not run: no row of it was read.
func TestAPlanWhoseValuesStatementWasRefusedSaysNoneRan(t *testing.T) {
	t.Parallel()
	c := newValuesCube(t, "strategy: full\n")
	c.srv.Reply(monthsStatement, xmlatest.Fault(xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."}))
	if p := blockedBy(t, c.plan(t), "sales", engine.BlockSourceMetadataFailed); p.ValuesStatementRan {
		t.Error("the plan says the values statement ran, and the server refused it")
	}
}

// A values statement scoot refused on seeing its columns, more than one or
// one that cannot hold chunk values, was not run to its end: no row of it was
// read, and the plan does not say that one was.
func TestAPlanThatRefusedAValuesStatementAtItsColumnsSaysNoneRan(t *testing.T) {
	t.Parallel()
	for name, document := range map[string]string{
		"two columns": cubeRowset([]xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:long"}, {Name: "Sales[Region]", Type: "xsd:string"}},
			[]string{"7", "north"}),
		"a column of a type no chunk value has": cubeRowset([]xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:double"}}, []string{"7.5"}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newValuesCube(t, "strategy: full\n")
			c.srv.Reply(monthsStatement, document)
			if p := blockedBy(t, c.plan(t), "sales", engine.BlockInvalidChunkValues); p.ValuesStatementRan {
				t.Errorf("the plan says it ran the values statement to its end, and read no row of it: %s", p.Block.Message)
			}
		})
	}
}

// One read whole was run to its end, whatever is wrong with its values.
func TestAPlanThatReadAValuesStatementOfBadValuesSaysItRan(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]func(c *cube){
		"a value twice":               func(c *cube) { c.months("xsd:long", "1", "1") },
		"a NULL":                      func(c *cube) { c.months("xsd:long", "1", "") },
		"a date with a time":          func(c *cube) { c.months("xsd:dateTime", "2026-07-01T09:30:00") },
		"no value, for it has no row": func(c *cube) { c.months("xsd:long") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newValuesCube(t, "strategy: full\n")
			answer(c)
			if p := blockedBy(t, c.plan(t), "sales", engine.BlockInvalidChunkValues); !p.ValuesStatementRan {
				t.Error("the plan read every row of the values statement, and its result does not say that it ran")
			}
		})
	}
}
