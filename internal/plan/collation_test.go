package plan_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

// A key or grouping column whose collation is not the default of the
// target's database stops a run that keeps the table, a full refresh
// included, and no run that replaces it (#303).
func TestDecideStopsAtACollationChangedOnAColumnRowsAreMatchedBy(t *testing.T) {
	extracted := []source.Column{
		{Name: "code", Type: "nchar", Length: 4, Nullable: true}, {Name: "region", Type: "nvarchar", Length: 8, Nullable: true},
		{Name: "id", Type: "int", Nullable: true},
	}
	// decide is a later run that matches by code and region, whose live
	// columns have these collations.
	decide := func(strategy, code, region string, change func(*plan.Input)) plan.Decision {
		target := lastRun(strategy, managed(5,
			definition.Column{Name: "Code", Type: "nchar(4)", Collation: code},
			definition.Column{Name: "region", Type: "nvarchar(8)", Nullable: true, Collation: region},
			definition.Column{Name: "id", Type: "int", Nullable: true}))
		target.Collation = "Latin1_General_CI_AS"
		no := false
		in := plan.Input{Pipeline: "orders", Strategy: strategy, Source: extract(extracted...),
			Overrides: []definition.Override{{Column: "code", Nullable: &no}}}
		by := []string{"CODE", "region"}
		if strategy == "merge" {
			in.Key, target.Key = by, by
		} else {
			in.GroupBy, target.GroupBy = by, by
		}
		in.Target = target
		if change != nil {
			change(&in)
		}
		return plan.Decide(in)
	}
	fullRefresh := func(in *plan.Input) { in.FullRefresh = true }
	for strategy, what := range map[string]string{"merge": "key columns", "group_replace": "grouping columns"} {
		// Collation names are compared ignoring case.
		if got := decide(strategy, "latin1_general_ci_as", "Latin1_General_CI_AS", nil); got.Block != nil {
			t.Errorf("%s: the default collation: %+v", strategy, got.Block)
		}
		for name, change := range map[string]func(*plan.Input){
			"a run": nil, "a full refresh": fullRefresh,
			"a full refresh of a protected pipeline": func(in *plan.Input) { in.FullRefresh, in.Protected = true, true },
			"a run that adds a column": func(in *plan.Input) {
				in.Source = extract(append(extracted[:3:3], source.Column{Name: "extra", Type: "int"})...)
			},
			"with damage beside it": func(in *plan.Input) { in.Target.LoadStateDamage = "it is in format 9" },
		} {
			got := decide(strategy, "Greek_CI_AS", "Greek_BIN2", change)
			if got.Block == nil || got.Block.Code != engine.BlockCollationChanged || got.Action != "" || got.Skip != nil {
				t.Errorf("%s, %s: %+v (block %+v)", strategy, name, got, got.Block)
				continue
			}
			for _, text := range []string{"dw.stg.orders", what, "Code", "Greek_CI_AS", "region", "Greek_BIN2",
				"ALTER COLUMN [Code] nchar(4) COLLATE Latin1_General_CI_AS NOT NULL",
				"ALTER COLUMN [region] nvarchar(8) COLLATE Latin1_General_CI_AS NULL"} {
				if !strings.Contains(got.Block.Message, text) {
					t.Errorf("%s, %s: the message does not say %q: %s", strategy, name, text, got.Block.Message)
				}
			}
		}
		// What replaces the table makes the column anew.
		got := decide(strategy, "Greek_CI_AS", "Greek_BIN2", func(in *plan.Input) {
			in.FullRefresh, in.Source = true, extract(append(extracted[:3:3], source.Column{Name: "extra", Type: "int"})...)
		})
		if got.Block != nil || got.Action != engine.ActionDiscardAndReload || !got.GrantsLost {
			t.Errorf("%s: a full refresh that replaces the table: %+v (block %+v)", strategy, got, got.Block)
		}
		// A change that needs a full refresh is said first: that run
		// replaces the table.
		got = decide(strategy, "Greek_CI_AS", "Greek_BIN2", func(in *plan.Input) { in.Source = extract(extracted[:2]...) })
		if got.Block == nil || got.Block.Code != engine.BlockDefinitionChangeNeedsFullRefresh {
			t.Errorf("%s: with a removed column: %+v", strategy, got.Block)
		}
	}
}
