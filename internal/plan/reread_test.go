package plan_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// A reread passes over the recorded watermark and reads every row. Where the
// run would have read every row without it, the reason stays what it was, and
// the run says that the reread had no effect. Nobody is surprised by a read of
// every row that was asked for, so it is no warning (#286, section 8).
func TestDecideAReread(t *testing.T) {
	held := func(w *source.Watermark, damage string) plan.Target {
		target := lastRun("merge", managed(5, changesLive...))
		target.Key, target.Watermark, target.LoadStateDamage = []string{"id"}, w, damage
		return target
	}
	const damage = "its watermark cannot be read: it is in format 9"
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	for name, c := range map[string]struct {
		target plan.Target
		change func(*plan.Input)
		want   string
		// says is what the run says of the reread, and noEffect that it had
		// none.
		says     string
		noEffect bool
	}{
		"a recorded value": {held(recorded("Changed_At", ptr(ten)), ""), nil,
			"Changed_At datetime2(3) from everything, reread", "not from the recorded watermark 2026-12-20 10:00 on", false},
		"with an overlap": {held(recorded("Changed_At", ptr(ten)), ""), func(in *plan.Input) { in.Overlap, _ = source.ParseOverlap("2 hours") },
			"Changed_At datetime2(3) from everything, reread", "not from the recorded watermark 2026-12-20 10:00 on", false},
		"a protected pipeline": {held(recorded("Changed_At", ptr(ten)), ""), func(in *plan.Input) { in.Protected = true },
			"Changed_At datetime2(3) from everything, reread", "not from the recorded watermark", false},
		"a source that changed": {func() plan.Target {
			w := recorded("Changed_At", ptr(ten))
			w.Reads = "dbo.old_orders"
			return held(w, "")
		}(), nil,
			"Changed_At datetime2(3) from everything, reread", "not from the recorded watermark", false},
		"a damaged record": {held(nil, damage), nil,
			"Changed_At datetime2(3) from everything, reread", "is damaged: " + damage, false},
		"a damaged record, protected": {held(nil, damage), func(in *plan.Input) { in.Protected = true },
			"Changed_At datetime2(3) from everything, reread", "is damaged", false},
		"a damaged record and no watermark declared": {held(nil, damage), func(in *plan.Input) { in.Watermark = "" },
			"no watermark", "is damaged", false},
		"no watermark declared": {held(nil, ""), func(in *plan.Input) { in.Watermark = "" },
			"no watermark", "declares no watermark", true},
		"no record": {held(nil, ""), nil,
			"Changed_At datetime2(3) from everything, watermark_missing", "no watermark is recorded", true},
		"a record with no value": {held(recorded("Changed_At", nil), ""), nil,
			"Changed_At datetime2(3) from everything, no_value_recorded", "has no value", true},
		"a record of another column": {held(recorded("change_no", ptr(ten)), ""), nil,
			"Changed_At datetime2(3) from everything, watermark_changed", "is of change_no", true},
		"an added column": {held(recorded("Changed_At", ptr(ten)), ""), func(in *plan.Input) {
			in.Source = extract(append(changes[:len(changes):len(changes)], source.Column{Name: "region", Type: "int"})...)
		},
			"Changed_At datetime2(3) from everything, column_added", "column region is new", true},
		"a first run": {first, nil,
			"Changed_At datetime2(3) from everything, first_run", "the first run", true},
	} {
		t.Run(name, func(t *testing.T) {
			got := decideMerge(c.target, func(in *plan.Input) {
				in.Source, in.Watermark, in.Reread = extract(changes...), "changed_at", true
				if c.change != nil {
					c.change(in)
				}
			}, "id")
			if read(got) != c.want {
				t.Errorf("got %s, want %s (block %+v)", read(got), c.want, got.Block)
			}
			if len(got.Warnings) != 0 {
				t.Errorf("warnings: %+v", got.Warnings)
			}
			if !strings.Contains(got.Reread, c.says) || strings.Contains(got.Reread, "has no effect") != c.noEffect {
				t.Errorf("the run says %q; want %q, and that the reread has no effect: %t", got.Reread, c.says, c.noEffect)
			}
			// The record is passed over: if no row read has a value, the run
			// records none, and does not keep the old one.
			if got.Watermark != nil && (got.Watermark.Record != nil || got.Watermark.Result().Recorded != nil) {
				t.Errorf("the watermark goes on from %+v", got.Watermark.Record)
			}
		})
	}
	if got := decideMerge(held(recorded("Changed_At", ptr(ten)), ""), func(in *plan.Input) {
		in.Source, in.Watermark = extract(changes...), "changed_at"
	}, "id"); got.Reread != "" {
		t.Errorf("a run that is no reread says %q", got.Reread)
	}
	// A pipeline that is not run is not reread.
	for name, change := range map[string]func(*plan.Input){
		"a changed key":        func(in *plan.Input) { in.Target.Key = []string{"status"} },
		"a column that is out": func(in *plan.Input) { in.Source = extract(changes[:3]...) },
	} {
		got := decideMerge(held(recorded("Changed_At", ptr(ten)), damage), func(in *plan.Input) {
			in.Source, in.Watermark, in.Reread = extract(changes...), "changed_at", true
			change(in)
		}, "id")
		if got.Block == nil || !strings.Contains(got.Block.Message, "--full-refresh") || got.Reread != "" {
			t.Errorf("%s: %+v, and says %q; want it blocked", name, got.Block, got.Reread)
		}
	}
}

// Under full and group replace every run reads every row already. A damaged
// record under group replace is what a reread gets past.
func TestDecideARereadOfWhatIsReadWholeAlready(t *testing.T) {
	for name, c := range map[string]struct {
		strategy, damage string
		says             string
		noEffect         bool
	}{
		"full":                        {"full", "", "orders is a full pipeline", true},
		"full with a damaged record":  {"full", "it is torn", "orders is a full pipeline", true},
		"group replace":               {"group_replace", "", "orders is a group replace pipeline", true},
		"group replace with a damage": {"group_replace", "it is torn", "is damaged: it is torn", false},
	} {
		target := lastRun(c.strategy, managed(5, changesLive...))
		target.LoadStateDamage = c.damage
		in := plan.Input{Pipeline: "orders", Strategy: c.strategy, Reread: true, Source: extract(changes...), Target: target}
		if c.strategy == project.StrategyGroupReplace {
			in.GroupBy, in.Target.GroupBy = []string{"id"}, []string{"id"}
		}
		got := plan.Decide(in)
		if got.Block != nil || got.Action == engine.ActionDiscardAndReload {
			t.Errorf("%s: %+v (block %+v)", name, got, got.Block)
		}
		if !strings.Contains(got.Reread, c.says) || strings.Contains(got.Reread, "has no effect") != c.noEffect {
			t.Errorf("%s: the run says %q; want %q, and that the reread has no effect: %t", name, got.Reread, c.says, c.noEffect)
		}
	}
}

// A reread is refused as a whole with a full refresh, and when an append
// pipeline is selected, naming each: no strategy but append has rows that a
// second read loads twice.
func TestARereadIsRefused(t *testing.T) {
	selected := func(strategies ...string) []*project.Pipeline {
		var out []*project.Pipeline
		for _, strategy := range strategies {
			out = append(out, &project.Pipeline{Name: "p_" + string(rune('a'+len(out))), File: project.PipelineFile{Strategy: strategy}})
		}
		return out
	}
	for name, c := range map[string]struct {
		fullRefresh bool
		selected    []*project.Pipeline
		says        []string
	}{
		"every strategy but append": {false, selected("full", "group_replace", "merge"), nil},
		"an append pipeline":        {false, selected("merge", "append", "full"), []string{"p_b is an append pipeline", "--exclude"}},
		"two append pipelines":      {false, selected("append", "merge", "append"), []string{"p_a, p_c are append pipelines", "--exclude"}},
		"with a full refresh":       {true, selected("merge"), []string{"--reread", "--full-refresh", "discards"}},
	} {
		err := plan.RefuseReread(c.fullRefresh, c.selected)
		if c.says == nil {
			if err != nil {
				t.Errorf("%s: refused: %v", name, err)
			}
			continue
		}
		var refused *engine.Error
		if !errors.As(err, &refused) || refused.Code != engine.CodeRereadRefused {
			t.Errorf("%s: %v, want it refused", name, err)
			continue
		}
		for _, says := range c.says {
			if !strings.Contains(refused.Message, says) {
				t.Errorf("%s: %q does not say %q", name, refused.Message, says)
			}
		}
	}
}

// A plan of a reread: past a recorded watermark, with none recorded, with none
// declared, and of a pipeline that reads every row already.
func TestPlanOfAReread(t *testing.T) {
	names := []string{"dw.stg.customers", "dw.stg.orders", "dw.stg.plain", "dw.stg.unrecorded"}
	c := catalog{
		columns:   map[string][]source.Column{"erp:dbo.orders": changes},
		databases: []string{"dw"}, schemas: []string{"dw.stg"}, tables: names, managed: names,
		key: map[string][]string{}, live: map[string][]definition.Column{}, rows: map[string]int64{},
		watermark: map[string]*source.Watermark{"dw.stg.orders": recorded("Changed_At", ptr(ten))},
		reread:    true,
	}
	for _, name := range names {
		c.key[name], c.live[name], c.rows[name] = []string{"id"}, changesLive, 91000
	}
	p := func(name, strategy, watermark string) pipeline {
		out := pipeline{name: name, source: "erp", object: "dbo.orders", target: "dw.stg." + name, strategy: strategy, watermark: watermark}
		if strategy == "merge" {
			out.key = []string{"id"}
		}
		return out
	}
	orders := p("orders", "merge", "changed_at")
	orders.overlap = "2 hours"
	result := plan.Result(plan.Header{Project: "sales_dw", Environment: "prod", Reread: true, StateSchemaExists: true}, c.inputs(
		p("customers", "full", ""), orders, p("plain", "merge", ""), p("unrecorded", "merge", "changed_at"),
	))
	golden(t, "reread.json", document(t, result))
}
