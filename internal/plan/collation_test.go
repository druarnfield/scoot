package plan_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

// ordersTable is the target every message here is about, dw.stg.orders.
var ordersTable = definition.Table{Database: "dw", Schema: "stg", Name: "orders"}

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
		target.Collation, target.Table = "Latin1_General_CI_AS", ordersTable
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
			// A full refresh matches nothing: it switches.
			reason := what
			if name == "a full refresh" {
				reason = "a switch takes one collation on both sides"
			}
			for _, text := range []string{"dw.stg.orders", reason, "Code", "Greek_CI_AS", "region", "Greek_BIN2",
				"ALTER TABLE [dw].[stg].[orders] ALTER COLUMN [Code] nchar(4) COLLATE Latin1_General_CI_AS NOT NULL",
				"ALTER TABLE [dw].[stg].[orders] ALTER COLUMN [region] nvarchar(8) COLLATE Latin1_General_CI_AS NULL"} {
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

// A run that switches into the table it keeps stops at any nchar or nvarchar
// column with another collation than the default of the target's database: a
// full pipeline, and a full refresh of any other. An ordinary run of the
// others does not look at a column no row is matched by, and a run that
// replaces the table makes the column anew (#310).
func TestDecideStopsARunThatSwitchesAtACollationChangedOnAnyColumn(t *testing.T) {
	extracted := []source.Column{{Name: "id", Type: "int", Nullable: true}, {Name: "note", Type: "nvarchar", Length: -1, Nullable: true}}
	decide := func(strategy, collation string, change func(*plan.Input)) plan.Decision {
		in := plan.Input{Pipeline: "orders", Strategy: strategy, Source: extract(extracted...), ClusteredIndex: []string{"id"}}
		in.Target = lastRun(strategy, managed(5,
			definition.Column{Name: "id", Type: "int", Nullable: true},
			definition.Column{Name: "Note", Type: "nvarchar(max)", Nullable: true, Collation: collation}))
		in.Target.Collation, in.Target.Table = "Latin1_General_CI_AS", ordersTable
		in.Target.ClusteredIndex = &definition.Index{Name: "scoot_clustered", Columns: []string{"id"}, Plain: true}
		switch strategy {
		case "merge":
			in.Key, in.Target.Key = []string{"id"}, []string{"id"}
		case "group_replace":
			in.GroupBy, in.Target.GroupBy = []string{"id"}, []string{"id"}
		}
		if change != nil {
			change(&in)
		}
		return plan.Decide(in)
	}
	fullRefresh := func(in *plan.Input) { in.FullRefresh = true }
	for _, strategy := range []string{"full", "append", "group_replace", "merge"} {
		if got := decide(strategy, "latin1_general_ci_as", fullRefresh); got.Block != nil {
			t.Errorf("%s: the default collation: %+v", strategy, got.Block)
		}
		for name, change := range map[string]func(*plan.Input){"a run": nil, "a full refresh": fullRefresh} {
			got := decide(strategy, "Greek_CI_AS", change)
			if name == "a run" && strategy != "full" {
				if got.Block != nil {
					t.Errorf("%s: a run that matches nothing by the column: %+v", strategy, got.Block)
				}
				continue
			}
			if got.Block == nil || got.Block.Code != engine.BlockCollationChanged || got.Action != "" {
				t.Errorf("%s, %s: %+v (block %+v)", strategy, name, got, got.Block)
				continue
			}
			for _, text := range []string{"dw.stg.orders", "Note", "Greek_CI_AS", "ALTER TABLE [dw].[stg].[orders] ALTER COLUMN [Note] nvarchar(max) COLLATE Latin1_General_CI_AS NULL"} {
				if !strings.Contains(got.Block.Message, text) {
					t.Errorf("%s, %s: the message does not say %q: %s", strategy, name, text, got.Block.Message)
				}
			}
			// The index is on another column, and is not in the way.
			if strings.Contains(strings.ToLower(got.Block.Message), "index") {
				t.Errorf("%s, %s: the message names an index: %s", strategy, name, got.Block.Message)
			}
		}
		got := decide(strategy, "Greek_CI_AS", func(in *plan.Input) {
			in.FullRefresh, in.Source = true, extract(append(extracted[:2:2], source.Column{Name: "extra", Type: "int"})...)
		})
		if got.Block != nil || !got.GrantsLost {
			t.Errorf("%s: a run that replaces the table: %+v (block %+v)", strategy, got, got.Block)
		}
	}
	// A protected full pipeline is decided as its ordinary run is, which
	// switches; a protected append is skipped as ever.
	protected := func(in *plan.Input) { in.FullRefresh, in.Protected = true, true }
	if got := decide("full", "Greek_CI_AS", protected); got.Block == nil || got.Block.Code != engine.BlockCollationChanged {
		t.Errorf("a protected full pipeline: %+v", got)
	}
	if got := decide("append", "Greek_CI_AS", protected); got.Block != nil || got.Skip == nil {
		t.Errorf("a protected append: %+v (block %+v)", got, got.Block)
	}
}

// Once the database's own default was changed, every text column differs. The
// message counts them all, names the first five, writes one statement, says a
// collation they share once, and names the clustered index wherever its column stands
// (#310).
func TestAMessageOfManyChangedCollationsStaysReadable(t *testing.T) {
	message := func(count int, collation func(i int) string) string {
		var extracted []source.Column
		var live []definition.Column
		for i := 1; i <= count; i++ {
			name := fmt.Sprintf("col%02d", i)
			extracted = append(extracted, source.Column{Name: name, Type: "nvarchar", Length: 20, Nullable: true})
			live = append(live, definition.Column{Name: name, Type: "nvarchar(20)", Nullable: true, Collation: collation(i)})
		}
		last := []string{live[count-1].Name}
		target := lastRun("full", managed(5, live...))
		target.Collation, target.Table = "Latin1_General_CI_AS", ordersTable
		target.ClusteredIndex = &definition.Index{Name: "scoot_clustered", Columns: last, Plain: true}
		got := plan.Decide(plan.Input{Pipeline: "orders", Strategy: "full", Source: extract(extracted...), ClusteredIndex: last, Target: target})
		if got.Block == nil || got.Block.Code != engine.BlockCollationChanged {
			t.Fatalf("%d columns: %+v (block %+v)", count, got, got.Block)
		}
		return got.Block.Message
	}
	same := func(int) string { return "Greek_CI_AS" }

	forty := message(40, same)
	for _, text := range []string{"col01, col02, col03, col04, col05 and 35 more", "all have Greek_CI_AS", "the other 39",
		"DROP INDEX [scoot_clustered] ON [dw].[stg].[orders]",
		"ALTER TABLE [dw].[stg].[orders] ALTER COLUMN [col01] nvarchar(20) COLLATE Latin1_General_CI_AS NULL",
		"CREATE CLUSTERED INDEX [scoot_clustered] ON [dw].[stg].[orders] ([col40] ASC)", "not unique"} {
		if !strings.Contains(forty, text) {
			t.Errorf("40 columns: the message does not say %q: %s", text, forty)
		}
	}
	if n := strings.Count(forty, "ALTER COLUMN"); n != 1 || strings.Contains(forty, "col06") || strings.Count(forty, "Greek_CI_AS") != 1 || len(forty) > 800 {
		t.Errorf("40 columns: %d ALTER COLUMN in %d characters: %s", n, len(forty), forty)
	}
	mixed := message(7, func(i int) string { return map[bool]string{true: "Greek_CI_AS", false: "Greek_BIN2"}[i%2 == 1] })
	for _, text := range []string{"and 2 more", "col01 has Greek_CI_AS", "col02 has Greek_BIN2"} {
		if !strings.Contains(mixed, text) {
			t.Errorf("7 columns: the message does not say %q: %s", text, mixed)
		}
	}
	five := message(5, same)
	if strings.Contains(five, "more") || strings.Contains(five, "the other") || strings.Count(five, "ALTER TABLE [dw].[stg].[orders] ALTER COLUMN") != 5 {
		t.Errorf("5 columns: %s", five)
	}
}
