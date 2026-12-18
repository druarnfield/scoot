package plan_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
)

func TestDecide(t *testing.T) {
	there := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	with := func(change func(*plan.Target)) plan.Target {
		target := there
		change(&target)
		return target
	}
	cases := []struct {
		name          string
		in            plan.Input
		action        engine.Action
		firstRun      bool
		createsSchema bool
		block         engine.PipelineErrorCode
	}{
		{name: "a first run creates the table",
			in:     plan.Input{Strategy: "full", CreateSchemas: true, Target: there},
			action: engine.ActionCreateTable, firstRun: true},
		{name: "a first run is the same under append",
			in:     plan.Input{Strategy: "append", CreateSchemas: true, Target: there},
			action: engine.ActionCreateTable, firstRun: true},
		{name: "a first run is the same under group replace",
			in:     plan.Input{Strategy: "group_replace", CreateSchemas: true, Target: there},
			action: engine.ActionCreateTable, firstRun: true},
		{name: "a first run creates a missing schema when the environment allows it",
			in:     plan.Input{Strategy: "full", CreateSchemas: true, Target: with(func(t *plan.Target) { t.SchemaExists = false })},
			action: engine.ActionCreateTable, firstRun: true, createsSchema: true},
		{name: "a missing schema blocks when create_schemas is false",
			in:    plan.Input{Strategy: "full", Target: with(func(t *plan.Target) { t.SchemaExists = false })},
			block: engine.BlockMissingSchema},
		{name: "a missing database blocks: scoot never creates one",
			in:    plan.Input{Strategy: "full", CreateSchemas: true, Target: plan.Target{Name: "dw.stg.orders"}},
			block: engine.BlockMissingDatabase},
		{name: "a table scoot did not create blocks",
			in:    plan.Input{Strategy: "full", CreateSchemas: true, Target: with(func(t *plan.Target) { t.TableExists = true })},
			block: engine.BlockTargetNotManaged},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := plan.Decide(c.in)
			if c.block != "" {
				if got.Block == nil || got.Block.Code != c.block || got.Action != "" {
					t.Fatalf("got %+v (block %+v), want the block %s and no action", got, got.Block, c.block)
				}
				if !strings.Contains(got.Block.Message, "dw.stg.orders") {
					t.Errorf("the message does not name the target: %s", got.Block.Message)
				}
				return
			}
			if got.Block != nil {
				t.Fatalf("blocked: %+v", got.Block)
			}
			if got.Action != c.action || got.FirstRun != c.firstRun || got.CreatesSchema != c.createsSchema {
				t.Errorf("got %+v, want action %s, first run %v, creates schema %v", got, c.action, c.firstRun, c.createsSchema)
			}
		})
	}
}
