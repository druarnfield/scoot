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

// swept is what a decision says of a sweep, in one line.
func swept(d plan.Decision) string {
	switch {
	case d.Sweep == nil:
		return "nothing"
	case d.Sweep.Compares:
		return "compares"
	}
	return "no effect: " + d.Sweep.NoEffect
}

// A sweep compares a merge that reads a table on from a recorded watermark.
// It has no effect on a run that reads every row anyway, and the decision
// says why; nothing is blocked because of it (#321, sections 2 and 7).
func TestDecideASweepOfAMergeWithAWatermark(t *testing.T) {
	held := func(w *source.Watermark) plan.Target {
		target := lastRun("merge", managed(5, changesLive...))
		target.Key, target.Watermark = []string{"id"}, w
		return target
	}
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	for name, c := range map[string]struct {
		target plan.Target
		change func(*plan.Input)
		// want is where the read starts, and says what the decision says of
		// the sweep: "compares", or some of why it has no effect.
		want, says string
	}{
		"a recorded value": {held(recorded("Changed_At", ptr(ten))), nil,
			"Changed_At datetime2(3) from 2026-12-20 10:00:00.000000, record", "compares"},
		"with an overlap": {held(recorded("Changed_At", ptr(ten))), func(in *plan.Input) { in.Overlap, _ = source.ParseOverlap("2 hours") },
			"Changed_At datetime2(3) from 2026-12-20 08:00:00.000000, record", "compares"},
		"a protected pipeline": {held(recorded("Changed_At", ptr(ten))), func(in *plan.Input) { in.Protected = true },
			"Changed_At datetime2(3) from 2026-12-20 10:00:00.000000, record", "compares"},
		"a key that holds the watermark column": {held(recorded("Changed_At", ptr(ten))), func(in *plan.Input) {
			in.Key, in.Target.Key = []string{"id", "changed_at"}, []string{"id", "changed_at"}
		},
			"Changed_At datetime2(3) from 2026-12-20 10:00:00.000000, record", "compares"},
		"the newest row of each key": {held(recorded("Changed_At", ptr(ten))), func(in *plan.Input) { in.Newest = true },
			"Changed_At datetime2(3) from 2026-12-20 10:00:00.000000, record", "compares"},
		"a first run": {first, nil,
			"Changed_At datetime2(3) from everything, first_run", "this is the first run into dw.stg.orders, which reads every row"},
		"no record": {held(nil), nil,
			"Changed_At datetime2(3) from everything, watermark_missing", "no watermark is recorded for dw.stg.orders, so this run reads every row"},
		"a record of another column": {held(recorded("change_no", ptr(ten))), nil,
			"Changed_At datetime2(3) from everything, watermark_changed", "is of change_no (datetime), and the pipeline declares Changed_At (datetime), so this run reads every row"},
		"a record with no value": {held(recorded("Changed_At", nil)), nil,
			"Changed_At datetime2(3) from everything, no_value_recorded", "the watermark recorded for dw.stg.orders has no value, so this run reads every row"},
		"an added column": {held(recorded("Changed_At", ptr(ten))), func(in *plan.Input) {
			in.Source = extract(append(changes[:len(changes):len(changes)], source.Column{Name: "region", Type: "int"})...)
		},
			"Changed_At datetime2(3) from everything, column_added", "column region is new to dw.stg.orders"},
		"no watermark declared": {held(nil), func(in *plan.Input) { in.Watermark = "" },
			"no watermark", "orders declares no watermark, and each of its runs reads every row"},
		"a query": {held(recorded("Changed_At", ptr(ten))), func(in *plan.Input) {
			in.Source.Query, in.Source.Object, in.Source.QuerySHA256, in.Target.Watermark.Reads = true, "the query", "abc", "abc"
		},
			"Changed_At datetime2(3) from 2026-12-20 10:00:00.000000, record", "compares"},
	} {
		t.Run(name, func(t *testing.T) {
			change := func(sweep bool) func(in *plan.Input) {
				return func(in *plan.Input) {
					in.Source, in.Watermark, in.Sweep = extract(changes...), "changed_at", sweep
					if c.change != nil {
						c.change(in)
					}
				}
			}
			got := decideMerge(c.target, change(true), "id")
			if read(got) != c.want {
				t.Errorf("got %s, want %s (block %+v)", read(got), c.want, got.Block)
			}
			if said := swept(got); !strings.Contains(said, c.says) || (c.says == "compares") != (said == "compares") {
				t.Errorf("of the sweep the decision says %q, want %q", said, c.says)
			}
			// A sweep changes nothing else of the decision.
			without := decideMerge(c.target, change(false), "id")
			if without.Sweep != nil {
				t.Errorf("a run with no sweep says of one: %s", swept(without))
			}
			if got.Action != without.Action || read(got) != read(without) || len(got.Warnings) != len(without.Warnings) {
				t.Errorf("with the sweep: %s %s, %d warnings; without: %s %s, %d warnings",
					got.Action, read(got), len(got.Warnings), without.Action, read(without), len(without.Warnings))
			}
		})
	}
}

// A read that goes on from a watermark recorded from another table or query
// warns that the rows the change brings in below it are not loaded. Under a
// sweep that compares they are looked for, and the warning says that instead,
// and that a change to another column still needs a reread (#321, section 7).
func TestASweepLooksForTheRowsAChangedSourceBringsIn(t *testing.T) {
	held := func() plan.Target {
		target := lastRun("merge", managed(5, changesLive...))
		target.Key, target.Watermark = []string{"id"}, recorded("Changed_At", ptr(ten))
		target.Watermark.Source, target.Watermark.Reads = "erp", strings.Repeat("a", 64)
		return target
	}
	edited := func(in *plan.Input) {
		in.Source, in.Watermark = extract(changes...), "changed_at"
		in.Source.Object, in.Source.Query, in.Source.QuerySHA256 = "the query file queries/orders.sql", true, strings.Repeat("b", 64)
	}
	warning := func(change func(*plan.Input)) string {
		t.Helper()
		got := decideMerge(held(), func(in *plan.Input) { edited(in); change(in) }, "id")
		if len(got.Warnings) != 1 || got.Warnings[0].Code != engine.WarnSourceChanged {
			t.Fatalf("warnings: %+v (block %+v)", got.Warnings, got.Block)
		}
		return got.Warnings[0].Message
	}
	const text, notLoaded, looks = "the query file queries/orders.sql is not the text", "is not loaded until it changes", "the sweep looks for the rows the change brings in below it"
	for name, c := range map[string]struct {
		change func(*plan.Input)
		says   []string
		not    string
	}{
		"no sweep":                       {func(*plan.Input) {}, []string{text, notLoaded, "--reread"}, looks},
		"a sweep":                        {func(in *plan.Input) { in.Sweep = true }, []string{text, "reads on from the watermark", looks, "Changed_At", "only a reread loads", "--reread"}, notLoaded},
		"a sweep of the newest of a key": {func(in *plan.Input) { in.Sweep, in.Newest = true, true }, []string{text, looks, "only a reread loads"}, notLoaded},
	} {
		got := warning(c.change)
		for _, says := range c.says {
			if !strings.Contains(got, says) {
				t.Errorf("%s: the warning does not say %q: %s", name, says, got)
			}
		}
		if strings.Contains(got, c.not) {
			t.Errorf("%s: the warning says %q: %s", name, c.not, got)
		}
	}
}

// Every other strategy runs as on any run, and so does a merge of an SSAS
// source, which can declare no watermark (#321, section 11).
func TestDecideASweepOfWhatCannotBeSwept(t *testing.T) {
	for name, c := range map[string]struct {
		strategy, sourceType string
		says                 string
	}{
		"full":          {"full", "", "orders is a full pipeline, and each of its runs reads every row"},
		"append":        {"append", "", "orders is an append pipeline, which has no key and no watermark to compare its rows by"},
		"group replace": {"group_replace", "", "orders is a group replace pipeline, which has no key and no watermark to compare its rows by"},
		"an SSAS merge": {"merge", project.SourceSSAS, "orders reads an SSAS source, where no pipeline can declare a watermark, and each of its runs reads every row"},
	} {
		target := lastRun(c.strategy, managed(5, changesLive...))
		in := plan.Input{Pipeline: "orders", Strategy: c.strategy, Sweep: true, Source: extract(changes...), Target: target}
		switch c.strategy {
		case project.StrategyGroupReplace:
			in.GroupBy, in.Target.GroupBy = []string{"id"}, []string{"id"}
		case project.StrategyMerge:
			in.Key, in.Target.Key = []string{"id"}, []string{"id"}
		}
		if c.sourceType != "" {
			// Its first run: the reason is the pipeline's, and not the run's.
			in.Source = plan.Source{Name: "cube", Type: c.sourceType, Object: "the query", Query: true, Columns: []source.Column{{Name: "id", Type: "xsd:long", Nullable: true}}}
			in.Target = plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
		}
		got := plan.Decide(in)
		if got.Block != nil || got.Skip != nil {
			t.Errorf("%s: block %+v, skip %+v; want it to run", name, got.Block, got.Skip)
			continue
		}
		if said := swept(got); said != "no effect: "+c.says {
			t.Errorf("%s: of the sweep the decision says %q, want that it has no effect: %s", name, said, c.says)
		}
		in.Sweep = false
		if without := plan.Decide(in); without.Action != got.Action || without.Sweep != nil {
			t.Errorf("%s: with the sweep %s; without it %s, and of a sweep: %s", name, got.Action, without.Action, swept(without))
		}
	}
}

// A sweep is refused beside each option that contradicts it, and the error
// says to give one of them. By itself it is refused nothing (#321, section 2).
func TestASweepIsRefusedBesideAFullRefreshAndAReread(t *testing.T) {
	for name, c := range map[string]struct {
		fullRefresh, reread bool
		rereadFrom          string
		says                []string
	}{
		"a full refresh":        {true, false, "", []string{"--sweep and --full-refresh do not go together", "a sweep discards nothing", "give one of them"}},
		"a reread":              {false, true, "", []string{"--sweep and --reread do not go together", "reads every row", "give one of them"}},
		"a reread from a value": {false, false, "2026-12-13", []string{"--sweep and --reread-from do not go together", "give one of them"}},
	} {
		err := plan.RefuseSweep(c.fullRefresh, c.reread, c.rereadFrom)
		var refused *engine.Error
		if !errors.As(err, &refused) || refused.Code != engine.CodeSweepRefused {
			t.Errorf("beside %s: %v, want %s", name, err, engine.CodeSweepRefused)
			continue
		}
		for _, says := range c.says {
			if !strings.Contains(refused.Message, says) {
				t.Errorf("beside %s the error is %q, want it to say %q", name, refused.Message, says)
			}
		}
	}
	if err := plan.RefuseSweep(false, false, ""); err != nil {
		t.Errorf("a sweep by itself: %v", err)
	}
}

// A pipeline that does not run says nothing of a sweep, and a damaged record
// stops a sweep as it stops any run, naming --reread.
func TestAPipelineThatDoesNotRunIsNotSwept(t *testing.T) {
	held := func() plan.Target {
		target := lastRun("merge", managed(5, changesLive...))
		target.Key, target.Watermark = []string{"id"}, recorded("Changed_At", ptr(ten))
		return target
	}
	for name, c := range map[string]struct {
		change func(*plan.Input)
		code   engine.PipelineErrorCode
		says   string
	}{
		"a changed key": {func(in *plan.Input) { in.Target.Key = []string{"status"} }, engine.BlockKeyChanged, "--full-refresh"},
		"a damaged record": {func(in *plan.Input) {
			in.Target.Watermark, in.Target.LoadStateDamage = nil, "its watermark cannot be read: it is in format 9"
		}, engine.BlockLoadStateDamaged, "run with --reread"},
		"a damaged record, protected": {func(in *plan.Input) {
			in.Target.Watermark, in.Target.LoadStateDamage, in.Protected = nil, "its watermark cannot be read: it is in format 9", true
		}, engine.BlockLoadStateDamaged, "run with --reread"},
	} {
		got := decideMerge(held(), func(in *plan.Input) {
			in.Source, in.Watermark, in.Sweep = extract(changes...), "changed_at", true
			c.change(in)
		}, "id")
		if got.Block == nil || got.Block.Code != c.code || !strings.Contains(got.Block.Message, c.says) || got.Sweep != nil {
			t.Errorf("%s: block %+v, and of the sweep %s; want it blocked with %s", name, got.Block, swept(got), c.code)
		}
	}
	skipped := plan.Decide(plan.Input{Pipeline: "orders", Strategy: "merge", Sweep: true, Succeeded: &plan.EarlierSuccess{RunKey: "k", RunID: "r"}})
	if skipped.Skip == nil || skipped.Sweep != nil {
		t.Errorf("a pipeline that succeeded under the run key: skip %+v, and of the sweep %s", skipped.Skip, swept(skipped))
	}
}

// A plan of a sweep: a merge it compares, with and without an overlap, and
// each pipeline it has no effect on, with why.
func TestPlanOfASweep(t *testing.T) {
	names := []string{"dw.stg.customers", "dw.stg.events", "dw.stg.lines", "dw.stg.orders", "dw.stg.plain", "dw.stg.totals", "dw.stg.unrecorded", "dw.stg.versions"}
	c := catalog{
		columns:   map[string][]source.Column{"erp:dbo.orders": changes},
		databases: []string{"dw"}, schemas: []string{"dw.stg"}, tables: names, managed: names,
		key: map[string][]string{}, live: map[string][]definition.Column{}, rows: map[string]int64{},
		strategy: map[string]string{}, groupBy: map[string][]string{"dw.stg.totals": {"status"}},
		watermark: map[string]*source.Watermark{
			"dw.stg.orders": recorded("Changed_At", ptr(ten)), "dw.stg.lines": recorded("Changed_At", ptr(ten)), "dw.stg.versions": recorded("Changed_At", ptr(ten)),
		},
		sweep: true,
	}
	p := func(name, strategy, watermark string) pipeline {
		out := pipeline{name: name, source: "erp", object: "dbo.orders", target: "dw.stg." + name, strategy: strategy, watermark: watermark}
		c.live["dw.stg."+name], c.rows["dw.stg."+name], c.strategy["dw.stg."+name] = changesLive, 91000, strategy
		if strategy == "merge" {
			out.key = []string{"id"}
			c.key["dw.stg."+name] = []string{"id"}
		}
		return out
	}
	orders := p("orders", "merge", "changed_at")
	orders.overlap = "1 day"
	versions := p("versions", "merge", "changed_at")
	versions.newest = true
	totals := p("totals", "group_replace", "")
	totals.groupBy = []string{"status"}
	first := pipeline{name: "first", source: "erp", object: "dbo.orders", target: "dw.stg.first", strategy: "merge", watermark: "changed_at", key: []string{"id"}}
	inputs := c.inputs(
		p("customers", "full", ""), p("events", "append", ""), first, p("lines", "merge", "changed_at"), orders, p("plain", "merge", ""),
		totals, p("unrecorded", "merge", "changed_at"), versions,
	)
	result := plan.Result(plan.Header{Project: "sales_dw", Environment: "prod", Sweep: true, StateSchemaExists: true}, inputs)
	if !result.Sweep || result.Summary.WouldRun != len(inputs) {
		t.Errorf("sweep %t, %d of %d would run", result.Sweep, result.Summary.WouldRun, len(inputs))
	}
	golden(t, "sweep.json", document(t, result))
}
