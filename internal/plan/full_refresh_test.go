package plan_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

// A full refresh means the same for every strategy: the target's rows are
// discarded and the current extract loaded, whatever the last successful
// pipeline run recorded.
func TestDecideAFullRefresh(t *testing.T) {
	period := source.Column{Name: "Period", Type: "int", Nullable: true}
	region := source.Column{Name: "region", Type: "nvarchar", Length: 8, Nullable: true}
	livePeriod := definition.Column{Name: "Period", Type: "int", Nullable: true}
	liveRegion := definition.Column{Name: "region", Type: "nvarchar(8)", Nullable: true}
	target := func(strategy string, groupBy ...string) plan.Target {
		t := managed(1500, livePeriod, liveRegion)
		t.Strategy, t.GroupBy = strategy, groupBy
		return t
	}
	narrower := func(strategy string, groupBy ...string) plan.Target {
		t := managed(1500, livePeriod, definition.Column{Name: "region", Type: "nvarchar(4)", Nullable: true})
		t.Strategy, t.GroupBy = strategy, groupBy
		return t
	}
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}

	cases := []struct {
		name       string
		strategy   string
		groupBy    []string
		target     plan.Target
		action     engine.Action
		grantsLost bool
		changes    int
		firstRun   bool
	}{
		{name: "an append pipeline discards and reloads", strategy: "append", target: target("append"),
			action: engine.ActionDiscardAndReload},
		{name: "a group replace pipeline discards and reloads", strategy: "group_replace", groupBy: []string{"Period"},
			target: target("group_replace", "Period"), action: engine.ActionDiscardAndReload},
		{name: "a changed definition replaces the table of an append pipeline", strategy: "append", target: narrower("append"),
			action: engine.ActionDiscardAndReload, grantsLost: true, changes: 1},
		{name: "a changed definition replaces the table of a group replace pipeline", strategy: "group_replace", groupBy: []string{"Period"},
			target: narrower("group_replace", "Period"), action: engine.ActionDiscardAndReload, grantsLost: true, changes: 1},
		{name: "a changed strategy is cleared", strategy: "append", target: target("full"),
			action: engine.ActionDiscardAndReload},
		{name: "a strategy changed to full is cleared", strategy: "full", target: target("append"),
			action: engine.ActionTruncateAndSwitch},
		{name: "changed grouping columns are cleared", strategy: "group_replace", groupBy: []string{"region"},
			target: target("group_replace", "Period"), action: engine.ActionDiscardAndReload},
		{name: "the flag changes nothing on a full pipeline", strategy: "full", target: target("full"),
			action: engine.ActionTruncateAndSwitch},
		{name: "the flag changes nothing on a full pipeline whose definition changed", strategy: "full", target: narrower("full"),
			action: engine.ActionReplaceTable, grantsLost: true, changes: 1},
		{name: "the flag has no effect on a first run", strategy: "append", target: first,
			action: engine.ActionCreateTable, firstRun: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := plan.Decide(plan.Input{Pipeline: "orders", Strategy: c.strategy, GroupBy: c.groupBy, FullRefresh: true,
				CreateSchemas: true, Source: extract(period, region), Target: c.target})
			if got.Block != nil || got.Skip != nil {
				t.Fatalf("got the block %+v, the skip %+v", got.Block, got.Skip)
			}
			if got.Action != c.action || got.GrantsLost != c.grantsLost || len(got.Changes) != c.changes || got.FirstRun != c.firstRun {
				t.Errorf("got %+v, want action %s, grants lost %v, %d changes", got, c.action, c.grantsLost, c.changes)
			}
		})
	}
}

// A protected pipeline is never discarded: a full refresh skips it. Its
// first run is as any other, and a block only a full refresh clears stays.
func TestDecideAProtectedPipeline(t *testing.T) {
	period := source.Column{Name: "Period", Type: "int", Nullable: true}
	livePeriod := definition.Column{Name: "Period", Type: "int", Nullable: true}
	target := func(strategy string, groupBy ...string) plan.Target {
		t := managed(1500, livePeriod)
		t.Strategy, t.GroupBy = strategy, groupBy
		return t
	}
	decide := func(strategy string, groupBy []string, fullRefresh bool, target plan.Target) plan.Decision {
		return plan.Decide(plan.Input{Pipeline: "orders", Strategy: strategy, GroupBy: groupBy, Protected: true, FullRefresh: fullRefresh,
			CreateSchemas: true, Source: extract(period), Target: target})
	}

	for _, strategy := range []string{"append", "group_replace", "full"} {
		t.Run("a full refresh skips a "+strategy+" pipeline", func(t *testing.T) {
			var groupBy []string
			if strategy == "group_replace" {
				groupBy = []string{"Period"}
			}
			got := decide(strategy, groupBy, true, target(strategy, groupBy...))
			if got.Skip == nil || got.Skip.Code != engine.SkipProtected || got.Action != "" || got.Block != nil {
				t.Fatalf("got %+v (skip %+v, block %+v)", got, got.Skip, got.Block)
			}
			for _, text := range []string{"protected", "1,500 rows", "dw.stg.orders"} {
				if !strings.Contains(got.Skip.Message, text) {
					t.Errorf("the reason does not say %q: %s", text, got.Skip.Message)
				}
			}
		})
	}
	t.Run("without the flag it runs as any other", func(t *testing.T) {
		got := decide("append", nil, false, target("append"))
		if got.Skip != nil || got.Action != engine.ActionInsert {
			t.Errorf("got %+v (skip %+v)", got, got.Skip)
		}
	})
	t.Run("its first run is not affected", func(t *testing.T) {
		got := decide("append", nil, true, plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true})
		if got.Skip != nil || got.Action != engine.ActionCreateTable || !got.FirstRun {
			t.Errorf("got %+v (skip %+v)", got, got.Skip)
		}
	})

	blocks := []struct {
		name     string
		strategy string
		groupBy  []string
		target   plan.Target
		code     engine.PipelineErrorCode
	}{
		{"a changed strategy", "append", nil, target("full"), engine.BlockStrategyChanged},
		{"changed grouping columns", "group_replace", []string{"Period"}, target("group_replace", "region"), engine.BlockGroupByChanged},
		{"a definition change", "append", nil,
			lastRun("append", managed(1500, definition.Column{Name: "Period", Type: "bigint", Nullable: true})),
			engine.BlockDefinitionChangeNeedsFullRefresh},
	}
	for _, c := range blocks {
		for _, fullRefresh := range []bool{true, false} {
			name := c.name + " stays blocked"
			if fullRefresh {
				name += " under a full refresh"
			}
			t.Run(name, func(t *testing.T) {
				got := decide(c.strategy, c.groupBy, fullRefresh, c.target)
				if got.Block == nil || got.Block.Code != c.code || got.Skip != nil || got.Action != "" {
					t.Fatalf("got %+v (block %+v, skip %+v), want %s", got, got.Block, got.Skip, c.code)
				}
				// The way out is to take the protection off first, and it
				// still says what a full refresh would then discard.
				for _, text := range []string{"protected", "--full-refresh", "1,500 rows"} {
					if !strings.Contains(got.Block.Message, text) {
						t.Errorf("the message does not say %q: %s", text, got.Block.Message)
					}
				}
			})
		}
	}
}
