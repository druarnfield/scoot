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

// mergedInto is the target of the tests below, with what is recorded for it.
func mergedInto(w *source.Watermark, damage string) plan.Target {
	target := lastRun("merge", managed(5, changesLive...))
	target.Key, target.Watermark, target.LoadStateDamage = []string{"id"}, w, damage
	return target
}

// A reread from a value reads from exactly that value, with no overlap taken
// off, and keeps the record it did not read past. It says so, and what is
// below the value is not read (#286, section 8).
func TestDecideARereadFromAValue(t *testing.T) {
	twoHours := func(in *plan.Input) { in.Overlap, _ = source.ParseOverlap("2 hours") }
	narrower := recorded("Changed_At", ptr("2026-12-20 10:00:00.123456"))
	narrower.SourceType = "datetime2(6)"
	elsewhere := recorded("Changed_At", ptr(ten))
	elsewhere.Reads = "dbo.old_orders"
	for name, c := range map[string]struct {
		record *source.Watermark
		from   string
		change func(*plan.Input)
		want   string
		says   []string
	}{
		"below the record": {recorded("Changed_At", ptr(ten)), "2026-12-13", nil, "2026-12-13 00:00:00.000000",
			[]string{"reads dbo.orders again from 2026-12-13 00:00 on", "would have started at 2026-12-20 10:00"}},
		"below the overlap, which is not taken off": {recorded("Changed_At", ptr(ten)), "2026-12-20 07:59:59.5", twoHours, "2026-12-20 07:59:59.500000",
			[]string{"from 2026-12-20 07:59:59.5 on", "would have started at 2026-12-20 08:00"}},
		"where the run starts already": {recorded("Changed_At", ptr(ten)), "2026-12-20 08:00", twoHours, "2026-12-20 08:00:00.000000",
			[]string{"--reread-from has no effect on what orders reads", "2026-12-20 08:00"}},
		"on a protected pipeline":           {recorded("Changed_At", ptr(ten)), "2026-12-13", func(in *plan.Input) { in.Protected = true }, "2026-12-13 00:00:00.000000", nil},
		"where the column had another type": {narrower, "2026-12-20 10:00:00.123", nil, "2026-12-20 10:00:00.123000", []string{"has no effect"}},
		"from another table":                {elsewhere, "2026-12-13", nil, "2026-12-13 00:00:00.000000", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := decideMerge(mergedInto(c.record, ""), func(in *plan.Input) {
				in.Source, in.Watermark, in.RereadFrom = extract(changes...), "changed_at", c.from
				if c.change != nil {
					c.change(in)
				}
			}, "id")
			if want := "Changed_At datetime2(3) from " + c.want + ", reread"; read(got) != want {
				t.Fatalf("got %s, want %s (block %+v)", read(got), want, got.Block)
			}
			for _, says := range c.says {
				if !strings.Contains(got.Reread, says) {
					t.Errorf("the run says %q, want %q", got.Reread, says)
				}
			}
			if result := got.Watermark.Result(); result.Recorded == nil || *result.Recorded != *c.record.Value {
				t.Errorf("the recorded value is %v, want %s", result.Recorded, *c.record.Value)
			}
			if start := got.Watermark.Start(); start.Value != c.want || start.ReadAs != "" {
				t.Errorf("the read starts at %+v, want the value as it is", start)
			}
			if name != "from another table" {
				if len(got.Warnings) != 0 {
					t.Errorf("warnings: %+v", got.Warnings)
				}
				return
			}
			// What the change brings in below the value is still not read.
			if len(got.Warnings) != 1 || got.Warnings[0].Code != engine.WarnSourceChanged ||
				!strings.Contains(got.Warnings[0].Message, "this run reads from 2026-12-13 00:00 on") {
				t.Errorf("warnings: %+v", got.Warnings)
			}
		})
	}
}

// Where a read from a value would skip rows, or would hide that older ones
// were never read, the pipeline is blocked, and the block says what to do
// instead.
func TestARereadFromAValueThatWouldMissRowsIsBlocked(t *testing.T) {
	number := recorded("changed_at", ptr("5"))
	number.Family = source.FamilyNumber
	coarser := recorded("Changed_At", ptr("2026-12-20 10:00:00.123456"))
	coarser.SourceType = "datetime2(6)"
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	const without, refused = "run without --reread-from", engine.BlockRereadRefused
	for name, c := range map[string]struct {
		target plan.Target
		from   string
		change func(*plan.Input)
		code   engine.PipelineErrorCode
		says   []string
	}{
		"past the record": {mergedInto(recorded("Changed_At", ptr(ten)), ""), "2026-12-20 10:00:00.001", nil, refused,
			[]string{"2026-12-20 10:00:00.001 is past 2026-12-20 10:00", "would be skipped", "give 2026-12-20 10:00 or a value before it"}},
		"past the start and not the record": {mergedInto(recorded("Changed_At", ptr(ten)), ""), "2026-12-20 09:00",
			func(in *plan.Input) { in.Overlap, _ = source.ParseOverlap("2 hours") }, refused,
			[]string{"is past 2026-12-20 08:00", "the watermark 2026-12-20 10:00 less 2 hours", "give 2026-12-20 08:00 or a value before it"}},
		"past the start as the column's type has it": {mergedInto(coarser, ""), "2026-12-20 10:00:00.124", nil, refused, []string{"is past 2026-12-20 10:00:00.123,"}},
		"a value of another form": {mergedInto(recorded("Changed_At", ptr(ten)), ""), "20/12/2026", nil, refused,
			[]string{"--reread-from 20/12/2026", "Changed_At is datetime2(3)", "a date and time with at most 3 decimals of a second", "such as 2026-12-20 10:00"}},
		"a value too fine for the column": {mergedInto(recorded("Changed_At", ptr(ten)), ""), "2026-12-13 10:00:00.1234", nil, refused, []string{"at most 3 decimals"}},
		"a first run":                     {first, "2026-12-13", nil, refused, []string{"the first run into dw.stg.orders", without}},
		"no record":                       {mergedInto(nil, ""), "2026-12-13", nil, refused, []string{"no watermark is recorded", "never read", without}},
		"a record with no value":          {mergedInto(recorded("Changed_At", nil), ""), "2026-12-13", nil, refused, []string{"has no value", without}},
		"a record of another column":      {mergedInto(recorded("change_no", ptr(ten)), ""), "2026-12-13", nil, refused, []string{"is of change_no", without}},
		"a record of another family":      {mergedInto(number, ""), "2026-12-13", nil, refused, []string{"(number)", without}},
		"an added column": {mergedInto(recorded("Changed_At", ptr(ten)), ""), "2026-12-13", func(in *plan.Input) {
			in.Source = extract(append(changes[:len(changes):len(changes)], source.Column{Name: "region", Type: "int"})...)
		}, refused, []string{"column region is new", without}},
		"a value the type cannot hold now": {mergedInto(recorded("Changed_At", ptr("1601-05-06 00:00:00.000000")), ""), "1601-05-01", func(in *plan.Input) {
			in.Source = extract(append([]source.Column{{Name: "id", Type: "int"}, {Name: "Changed_At", Type: "datetime"}}, changes[2:]...)...)
			in.Overrides = []definition.Override{{Column: "changed_at", Type: "datetime2(3)"}}
		}, refused, []string{"cannot hold it", without}},
		"a damaged record": {mergedInto(nil, "it is in format 9"), "2026-12-13", nil, engine.BlockLoadStateDamaged, []string{"is damaged", "run with --reread,"}},
		"a changed key": {mergedInto(recorded("Changed_At", ptr(ten)), ""), "2026-12-13", func(in *plan.Input) { in.Key = []string{"status"} },
			engine.BlockKeyChanged, []string{"--full-refresh"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := decideMerge(c.target, func(in *plan.Input) {
				in.Source, in.Watermark, in.RereadFrom = extract(changes...), "changed_at", c.from
				if c.change != nil {
					c.change(in)
				}
			}, "id")
			if got.Block == nil || got.Block.Code != c.code {
				t.Fatalf("got %s (block %+v), want it blocked with %s", read(got), got.Block, c.code)
			}
			for _, says := range c.says {
				if !strings.Contains(got.Block.Message, says) {
					t.Errorf("%q does not say %q", got.Block.Message, says)
				}
			}
			if got.Action != "" || got.Watermark != nil || got.Reread != "" || len(got.Warnings) != 0 {
				t.Errorf("a blocked pipeline has %+v", got)
			}
		})
	}
}

// A reread from a value is refused as a whole where the files alone say that it
// cannot be made: the value is of one column, of one pipeline.
func TestARereadFromAValueIsRefused(t *testing.T) {
	p := func(name, strategy, watermark string) *project.Pipeline {
		return &project.Pipeline{Name: name, File: project.PipelineFile{Strategy: strategy, Watermark: watermark}}
	}
	orders := p("orders", "merge", "changed_at")
	for name, c := range map[string]struct {
		reread, fullRefresh bool
		selected            []*project.Pipeline
		says                []string
	}{
		"a merge with a watermark":    {false, false, []*project.Pipeline{orders}, nil},
		"two pipelines":               {false, false, []*project.Pipeline{orders, p("lines", "merge", "changed_at")}, []string{"2 are selected", "orders, lines", "--select"}},
		"a merge with no watermark":   {false, false, []*project.Pipeline{p("plain", "merge", "")}, []string{"plain declares no watermark", "without --reread-from"}},
		"a full pipeline":             {false, false, []*project.Pipeline{p("whole", "full", "")}, []string{"whole is a full pipeline", "without --reread-from"}},
		"a group replace pipeline":    {false, false, []*project.Pipeline{p("months", "group_replace", "")}, []string{"months is a group replace pipeline", "without --reread-from"}},
		"an append pipeline":          {false, false, []*project.Pipeline{p("log", "append", "")}, []string{"log is an append pipeline", "without --reread-from"}},
		"with a full refresh":         {false, true, []*project.Pipeline{orders}, []string{"--reread-from and --full-refresh do not go together", "give one of them"}},
		"beside a reread of all rows": {true, false, []*project.Pipeline{orders}, []string{"--reread and --reread-from do not go together", "give one of them"}},
	} {
		err := plan.RefuseRereadFrom(c.reread, c.fullRefresh, c.selected)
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

// A plan of a reread from a value, and one of a value that is refused.
func TestPlanOfARereadFromAValue(t *testing.T) {
	const name = "dw.stg.orders"
	c := catalog{
		columns:   map[string][]source.Column{"erp:dbo.orders": changes},
		databases: []string{"dw"}, schemas: []string{"dw.stg"}, tables: []string{name}, managed: []string{name},
		key: map[string][]string{name: {"id"}}, live: map[string][]definition.Column{name: changesLive}, rows: map[string]int64{name: 91000},
		watermark: map[string]*source.Watermark{name: recorded("Changed_At", ptr(ten))},
	}
	orders := pipeline{name: "orders", source: "erp", object: "dbo.orders", target: name, strategy: "merge", key: []string{"id"}, watermark: "changed_at", overlap: "2 hours"}
	for file, from := range map[string]string{"reread_from.json": "2026-12-13", "reread_from_refused.json": "2026-12-21"} {
		c.rereadFrom = from
		golden(t, file, document(t, plan.Result(plan.Header{Project: "sales_dw", Environment: "prod", RereadFrom: from, StateSchemaExists: true}, c.inputs(orders))))
	}
}
