package plan_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

// orderLines are the columns of the source of the merge tests, and
// orderLinesLive the same in the target.
var (
	orderLines = []source.Column{
		{Name: "Order_Id", Type: "int"}, {Name: "line", Type: "smallint", Nullable: true},
		{Name: "status", Type: "nvarchar", Length: 10, Nullable: true}, {Name: "Note", Type: "nvarchar", Length: -1, Nullable: true},
	}
	orderLinesLive = []definition.Column{
		{Name: "Order_Id", Type: "int", Nullable: true}, {Name: "line", Type: "smallint", Nullable: true},
		{Name: "status", Type: "nvarchar(10)", Nullable: true}, {Name: "Note", Type: "nvarchar(max)", Nullable: true},
	}
)

// merged is a managed target whose last successful pipeline run was a merge
// by the key.
func merged(rows int64, key ...string) plan.Target {
	target := lastRun("merge", managed(rows, orderLinesLive...))
	target.Key = key
	return target
}

func decideMerge(target plan.Target, change func(*plan.Input), key ...string) plan.Decision {
	in := plan.Input{Pipeline: "orders", Strategy: "merge", Key: key, Source: extract(orderLines...), Target: target}
	if change != nil {
		change(&in)
	}
	return plan.Decide(in)
}

// The step 1 spec, section 4 as #286 changes it: a first run is that of any
// strategy, a later one merges into the table that is there, and a full
// refresh discards it.
func TestDecideAMerge(t *testing.T) {
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	if got := decideMerge(first, nil, "order_id"); got.Block != nil || got.Action != engine.ActionCreateTable || !got.FirstRun {
		t.Errorf("a first run: %+v (block %+v)", got, got.Block)
	}
	if got := decideMerge(merged(5, "Order_Id"), nil, "order_id"); got.Block != nil || got.Action != engine.ActionMerge || got.FirstRun || len(got.Changes) != 0 {
		t.Errorf("a later run: %+v (block %+v)", got, got.Block)
	}
	got := decideMerge(merged(5, "Order_Id"), func(in *plan.Input) { in.FullRefresh = true }, "order_id")
	if got.Block != nil || got.Action != engine.ActionDiscardAndReload || got.GrantsLost {
		t.Errorf("a full refresh: %+v (block %+v)", got, got.Block)
	}
	// A column added and an index changed are made in the table that is there.
	got = decideMerge(merged(5, "Order_Id"), func(in *plan.Input) {
		in.Source.Columns = append(append([]source.Column{}, orderLines...), source.Column{Name: "channel", Type: "int"})
		in.ClusteredIndex = []string{"order_id"}
	}, "order_id")
	if got.Block != nil || got.Action != engine.ActionMerge || got.GrantsLost ||
		!reflect.DeepEqual(changeCodes(got), []string{"column_added channel", "clustered_index_changed "}) {
		t.Errorf("an added column and a new index: %+v (block %+v)", got, got.Block)
	}
	got = decideMerge(merged(5, "Order_Id"), func(in *plan.Input) { in.Source.Columns = orderLines[:3] }, "order_id")
	if got.Block == nil || got.Block.Code != engine.BlockDefinitionChangeNeedsFullRefresh || !strings.Contains(got.Block.Message, "a merge pipeline") {
		t.Errorf("a removed column: %+v (block %+v)", got, got.Block)
	}
}

// Each key column is a column of the extract that does not land as a max
// type, on a first run as on any other.
func TestDecideRefusesAKeyColumnThatIsMissingOrAMaxType(t *testing.T) {
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	for name, target := range map[string]plan.Target{"a first run": first, "a later run": merged(5, "Order_Id")} {
		got := decideMerge(target, nil, "order_id", "region", "NOTE")
		if got.Block == nil || got.Block.Code != engine.BlockInvalidKey || got.Action != "" {
			t.Fatalf("%s: got %+v (block %+v), want invalid_key", name, got, got.Block)
		}
		for _, says := range []string{"the key of orders", "column region is not in the extract of dbo.orders", "Note (nvarchar(max))", "cannot be a key column"} {
			if !strings.Contains(got.Block.Message, says) {
				t.Errorf("%s: the message does not say %q: %s", name, says, got.Block.Message)
			}
		}
		if strings.Contains(strings.ToLower(got.Block.Message), "order_id") {
			t.Errorf("%s: the message names a column that is fine: %s", name, got.Block.Message)
		}
	}
	// An override can stop a column being a max type.
	short, err := definition.ParseWritableType("nvarchar(20)")
	if err != nil {
		t.Fatal(err)
	}
	got := decideMerge(first, func(in *plan.Input) { in.Overrides = []definition.Override{{Column: "note", Type: short.String()}} }, "note")
	if got.Block != nil {
		t.Errorf("a key column an override makes short enough: %+v", got.Block)
	}
}

// The rows a target holds were matched by the key of its last successful
// pipeline run: another key stops the run, and naming the same columns
// otherwise does not (#286, section 3).
func TestDecideGuardsAChangedKey(t *testing.T) {
	for name, c := range map[string]struct {
		recorded, declared []string
		says               []string
	}{
		"a column added":   {[]string{"Order_Id"}, []string{"Order_Id", "line"}, []string{"is Order_Id, line,", "matched by Order_Id;"}},
		"a column removed": {[]string{"Order_Id", "line"}, []string{"line"}, []string{"is line,", "matched by Order_Id, line;"}},
	} {
		got := decideMerge(merged(1500, c.recorded...), nil, c.declared...)
		if got.Block == nil || got.Block.Code != engine.BlockKeyChanged || got.Action != "" {
			t.Fatalf("%s: got %+v (block %+v), want key_changed", name, got, got.Block)
		}
		for _, says := range append(c.says, "the key of orders", "dw.stg.orders", "--full-refresh", "1,500 rows") {
			if !strings.Contains(got.Block.Message, says) {
				t.Errorf("%s: the message does not say %q: %s", name, says, got.Block.Message)
			}
		}
		// A full refresh skips a protected pipeline, so the message says what
		// comes first, and a full refresh is refused as an ordinary run is.
		for _, full := range []bool{false, true} {
			got = decideMerge(merged(1500, c.recorded...), func(in *plan.Input) { in.Protected, in.FullRefresh = true, full }, c.declared...)
			if got.Block == nil || got.Block.Code != engine.BlockKeyChanged || !strings.Contains(got.Block.Message, "take protected out") {
				t.Errorf("%s, protected, full refresh %v: got %+v (block %+v)", name, full, got, got.Block)
			}
		}
		if got = decideMerge(merged(1500, c.recorded...), func(in *plan.Input) { in.FullRefresh = true }, c.declared...); got.Block != nil {
			t.Errorf("%s: a full refresh is blocked: %+v", name, got.Block)
		}
	}
	for name, declared := range map[string][]string{"re-ordered": {"line", "Order_Id"}, "re-cased": {"ORDER_ID", "Line"}} {
		if got := decideMerge(merged(5, "Order_Id", "line"), nil, declared...); got.Block != nil || got.Action != engine.ActionMerge {
			t.Errorf("a key %s: %+v (block %+v)", name, got, got.Block)
		}
	}
	for _, other := range []string{"full", "append", "group_replace"} {
		if got := decideMerge(lastRun(other, managed(5, orderLinesLive...)), nil, "order_id"); got.Block == nil || got.Block.Code != engine.BlockStrategyChanged {
			t.Errorf("%s became merge: %+v (block %+v)", other, got, got.Block)
		}
		got := decideMerge(merged(5, "Order_Id"), func(in *plan.Input) { in.Strategy, in.Key, in.GroupBy = other, nil, []string{"line"} })
		if got.Block == nil || got.Block.Code != engine.BlockStrategyChanged {
			t.Errorf("merge became %s: %+v (block %+v)", other, got, got.Block)
		}
	}
}

// A plan of merge pipelines: a first run, a later run, a column added in
// place, a full refresh is elsewhere, and every block of the strategy.
func TestPlanOfMergePipelines(t *testing.T) {
	c := catalog{
		columns: map[string][]source.Column{
			"erp:dbo.lines":  orderLines,
			"erp:dbo.orders": append(append([]source.Column{}, orderLines...), source.Column{Name: "channel", Type: "nvarchar", Length: 40}),
		},
		databases: []string{"dw"},
		schemas:   []string{"dw.stg"},
		tables:    []string{"dw.stg.lines", "dw.stg.orders", "dw.stg.moved", "dw.stg.kept"},
		managed:   []string{"dw.stg.lines", "dw.stg.orders", "dw.stg.moved", "dw.stg.kept"},
		strategy:  map[string]string{"dw.stg.moved": "append"},
		key: map[string][]string{
			"dw.stg.lines": {"Order_Id", "line"}, "dw.stg.orders": {"Order_Id"}, "dw.stg.kept": {"Order_Id"},
		},
		live: map[string][]definition.Column{
			"dw.stg.lines": orderLinesLive, "dw.stg.orders": orderLinesLive, "dw.stg.moved": orderLinesLive, "dw.stg.kept": orderLinesLive,
		},
		rows: map[string]int64{"dw.stg.lines": 4810220, "dw.stg.orders": 91000, "dw.stg.moved": 1250, "dw.stg.kept": 300},
	}
	p := func(name, object string, protected bool, key ...string) pipeline {
		return pipeline{name: name, source: "erp", object: object, target: "dw.stg." + name, strategy: "merge", key: key, protected: protected}
	}
	result := plan.Result(plan.Header{Project: "sales_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		p("fresh", "dbo.lines", false, "ORDER_ID", "line"),
		p("kept", "dbo.lines", true, "line"),
		p("lines", "dbo.lines", false, "LINE", "order_id"),
		p("moved", "dbo.lines", false, "order_id"),
		p("notes", "dbo.lines", false, "note", "region"),
		p("orders", "dbo.orders", false, "order_id"),
	))
	golden(t, "merge.json", document(t, result))

	want := map[string]string{
		"fresh": "create_table Order_Id|line", "kept": "key_changed line", "lines": "merge line|Order_Id",
		"moved": "strategy_changed Order_Id", "notes": "invalid_key Note|region", "orders": "merge Order_Id",
	}
	for _, entry := range result.Pipelines {
		got := ""
		if entry.Action != nil {
			got = string(*entry.Action)
		} else if entry.Block != nil {
			got = string(entry.Block.Code)
		}
		if got += " " + strings.Join(entry.Key, "|"); got != want[entry.Pipeline] {
			t.Errorf("%s: %s, want %s", entry.Pipeline, got, want[entry.Pipeline])
		}
	}
}
