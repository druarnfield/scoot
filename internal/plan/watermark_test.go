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

// changes are the columns of the source of the watermark tests, and
// changesLive the same in the target.
var (
	changes = []source.Column{
		{Name: "id", Type: "int"}, {Name: "Changed_At", Type: "datetime2", Scale: 3, Nullable: true},
		{Name: "change_no", Type: "bigint"}, {Name: "status", Type: "nvarchar", Length: 10},
	}
	changesLive = []definition.Column{
		{Name: "id", Type: "int", Nullable: true}, {Name: "Changed_At", Type: "datetime2(3)", Nullable: true},
		{Name: "change_no", Type: "bigint", Nullable: true}, {Name: "status", Type: "nvarchar(10)", Nullable: true},
	}
)

const ten = "2026-12-20 10:00:00.000000"

// recorded is a watermark of the family datetime as a target holds it.
func recorded(column string, value *string) *source.Watermark {
	return &source.Watermark{Column: column, Family: source.FamilyDatetime, SourceType: "datetime2(3)", Value: value, Source: "erp", Reads: "dbo.orders"}
}

// read is where a decision starts to read, and why, in one line.
func read(d plan.Decision) string {
	if d.Block != nil {
		return "blocked " + string(d.Block.Code)
	}
	w := d.Watermark
	if w == nil {
		return "no watermark"
	}
	from := "everything"
	if w.From != nil {
		from = *w.From
	}
	return fmt.Sprintf("%s %s from %s, %s", w.Column.Name, w.SourceType, from, w.Reason)
}

// Where a merge with a watermark starts to read, and why (#286, sections 5
// and 7): at the recorded value, itself included, and otherwise at the first
// row. A read of every row that nobody asked for is a warning.
func TestDecideWhereAMergeStartsToRead(t *testing.T) {
	target := func(w *source.Watermark, problem string) plan.Target {
		held := lastRun("merge", managed(5, changesLive...))
		held.Key, held.Watermark, held.WatermarkProblem = []string{"id"}, w, problem
		return held
	}
	number := recorded("changed_at", ptr("5"))
	number.Family = source.FamilyNumber
	for name, c := range map[string]struct {
		target plan.Target
		change func(*plan.Input)
		want   string
		// warns is what the warning says; empty when there is none.
		warns []string
	}{
		"a first run": {plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}, nil,
			"Changed_At datetime2(3) from everything, first_run", nil},
		"a recorded value": {target(recorded("CHANGED_AT", ptr(ten)), ""), nil,
			"Changed_At datetime2(3) from " + ten + ", record", nil},
		"a record with no value": {target(recorded("Changed_At", nil), ""), nil,
			"Changed_At datetime2(3) from everything, no_value_recorded", nil},
		"no record": {target(nil, ""), nil,
			"Changed_At datetime2(3) from everything, watermark_missing", []string{"no watermark is recorded for dw.stg.orders", "reads every row of dbo.orders once", "on Changed_At"}},
		"a record that cannot be read": {target(nil, "it is in format 9"), nil,
			"Changed_At datetime2(3) from everything, watermark_missing", []string{"cannot be read: it is in format 9", "reads every row"}},
		"a record of another column": {target(recorded("change_no", ptr(ten)), ""), nil,
			"Changed_At datetime2(3) from everything, watermark_changed", []string{"is of change_no (datetime)", "declares Changed_At (datetime)", "reads every row"}},
		"a record of another family": {target(number, ""), nil,
			"Changed_At datetime2(3) from everything, watermark_changed", []string{"is of changed_at (number)", "declares Changed_At (datetime)"}},
		"a full refresh": {target(recorded("Changed_At", ptr(ten)), ""), func(in *plan.Input) { in.FullRefresh = true },
			"Changed_At datetime2(3) from everything, full_refresh", nil},
		"no watermark declared": {target(recorded("Changed_At", ptr(ten)), ""), func(in *plan.Input) { in.Watermark = "" },
			"no watermark", nil},
		"a column the extract lacks": {target(nil, ""), func(in *plan.Input) { in.Watermark = "edited" },
			"blocked invalid_watermark", nil},
		"a string": {target(nil, ""), func(in *plan.Input) { in.Watermark = "status" },
			"blocked invalid_watermark", nil},
		"a string on a first run": {plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}, func(in *plan.Input) { in.Watermark = "status" },
			"blocked invalid_watermark", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := decideMerge(c.target, func(in *plan.Input) {
				in.Source, in.Watermark = extract(changes...), "changed_at"
				if c.change != nil {
					c.change(in)
				}
			}, "id")
			if read(got) != c.want {
				t.Errorf("got %s, want %s (block %+v)", read(got), c.want, got.Block)
			}
			if (len(got.Warnings) > 0) != (c.warns != nil) || len(got.Warnings) > 1 {
				t.Fatalf("warnings: %+v", got.Warnings)
			}
			for _, w := range got.Warnings {
				if w.Code != engine.WarnReadsEveryRow || w.Column != nil {
					t.Errorf("the warning is %+v", w)
				}
				for _, says := range c.warns {
					if !strings.Contains(w.Message, says) {
						t.Errorf("the warning does not say %q: %s", says, w.Message)
					}
				}
			}
		})
	}
	// A column that cannot be the watermark is named, with why.
	for column, says := range map[string]string{"edited": "column edited is not in the extract of dbo.orders", "status": "column status is nvarchar(10)"} {
		got := decideMerge(target(nil, ""), func(in *plan.Input) { in.Source, in.Watermark = extract(changes...), column }, "id")
		if got.Block == nil || !strings.Contains(got.Block.Message, says) || !strings.Contains(got.Block.Message, "the watermark of orders") {
			t.Errorf("%s: %+v; want it to say %q", column, got.Block, says)
		}
	}
	// A protected pipeline is skipped by a full refresh and reads nothing.
	got := decideMerge(target(nil, ""), func(in *plan.Input) {
		in.Source, in.Watermark, in.FullRefresh, in.Protected = extract(changes...), "changed_at", true, true
	}, "id")
	if got.Skip == nil || got.Watermark != nil || got.Warnings != nil {
		t.Errorf("a skipped pipeline: %+v", got)
	}
}

// An overlap lowers the start of a read that goes on from the record, and of
// no other: it is worked out from what is declared now, so a change to it
// stops nothing and warns of nothing (#286, sections 5 and 7).
func TestDecideAStartBelowTheWatermark(t *testing.T) {
	held := func(w *source.Watermark) plan.Target {
		target := lastRun("merge", managed(5, changesLive...))
		target.Key, target.Watermark = []string{"id"}, w
		return target
	}
	number := &source.Watermark{Column: "change_no", Family: source.FamilyNumber, SourceType: "bigint", Value: ptr("50"), Source: "erp", Reads: "dbo.orders"}
	for name, c := range map[string]struct {
		target             plan.Target
		watermark, overlap string
		want               string
	}{
		"none":                       {held(recorded("Changed_At", ptr(ten))), "changed_at", "", "Changed_At datetime2(3) from " + ten + ", record"},
		"two hours":                  {held(recorded("Changed_At", ptr(ten))), "changed_at", "2 hours", "Changed_At datetime2(3) from 2026-12-20 08:00:00.000000, record"},
		"widened":                    {held(recorded("Changed_At", ptr(ten))), "changed_at", "30 days", "Changed_At datetime2(3) from 2026-11-20 10:00:00.000000, record"},
		"of a number":                {held(number), "change_no", "100", "change_no bigint from -50, record"},
		"no value":                   {held(recorded("Changed_At", nil)), "changed_at", "2 hours", "Changed_At datetime2(3) from everything, no_value_recorded"},
		"on a first run":             {plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}, "changed_at", "2 hours", "Changed_At datetime2(3) from everything, first_run"},
		"no record":                  {held(nil), "changed_at", "2 hours", "Changed_At datetime2(3) from everything, watermark_missing"},
		"a record of another column": {held(number), "changed_at", "2 hours", "Changed_At datetime2(3) from everything, watermark_changed"},
	} {
		t.Run(name, func(t *testing.T) {
			got := decideMerge(c.target, func(in *plan.Input) {
				in.Source, in.Watermark = extract(changes...), c.watermark
				in.Overlap, _ = source.ParseOverlap(c.overlap)
			}, "id")
			if read(got) != c.want {
				t.Errorf("got %s, want %s (block %+v)", read(got), c.want, got.Block)
			}
			if got.Watermark == nil {
				return
			}
			w := got.Watermark.Result()
			if (w.Overlap == nil) != (c.overlap == "") || w.Overlap != nil && *w.Overlap != c.overlap {
				t.Errorf("the result says the overlap is %v, want %q", w.Overlap, c.overlap)
			}
			if got.Watermark.Reason == engine.ReadFromRecord {
				if len(got.Warnings) != 0 || *w.Recorded != *c.target.Watermark.Value {
					t.Errorf("the result says %+v, with the warnings %+v; want the recorded value as it is and no warning", w, got.Warnings)
				}
			}
		})
	}
	// An Oracle DATE holds a time, where a date of SQL Server does not.
	columns := []source.Column{{Name: "id", Type: "NUMBER", Precision: 9}, {Name: "Changed_At", Type: "DATE"}}
	def, err := definition.FromOracleTable(columns)
	if err != nil {
		t.Fatal(err)
	}
	target := held(recorded("Changed_At", ptr(ten)))
	target.Columns = def.Columns
	got := decideMerge(target, func(in *plan.Input) {
		in.Source = extract(columns...)
		in.Source.Type, in.Watermark = "oracle", "changed_at"
		in.Overlap, _ = source.ParseOverlap("2 hours")
	}, "id")
	if want := "Changed_At DATE from 2026-12-20 08:00:00.000000, record"; read(got) != want {
		t.Errorf("got %s, want %s", read(got), want)
	}
}

// An overlap that does not fit the watermark's column blocks, on a first run
// as on any other, and the block says what fits.
func TestAnOverlapThatDoesNotFitTheWatermarkBlocks(t *testing.T) {
	columns := append([]source.Column{{Name: "row_ver", Type: "timestamp"}, {Name: "shipped", Type: "date"}}, changes...)
	for _, c := range []struct {
		watermark, overlap string
		says               []string
	}{
		{"change_no", "2 hours", []string{"the overlap of orders cannot be used: it is 2 hours", "change_no is bigint", "a whole number alone, such as 100"}},
		{"changed_at", "100", []string{"it is 100", "Changed_At is datetime2(3)", "minutes, hours or days, such as 2 hours"}},
		{"shipped", "100", []string{"shipped is date", "minutes, hours or days"}},
		{"row_ver", "100", []string{"row_ver is timestamp", "takes no overlap", "take overlap out"}},
		{"row_ver", "1 day", []string{"it is 1 day", "takes no overlap", "take overlap out"}},
	} {
		for _, target := range []plan.Target{
			{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true},
			lastRun("merge", managed(5, changesLive...)),
		} {
			if target.Managed {
				target.Key = []string{"id"}
			}
			got := decideMerge(target, func(in *plan.Input) {
				in.Source, in.Watermark = extract(columns...), c.watermark
				in.Overlap, _ = source.ParseOverlap(c.overlap)
			}, "id")
			if got.Block == nil || got.Block.Code != engine.BlockInvalidWatermark {
				t.Errorf("%s with %s: %s, want it blocked", c.watermark, c.overlap, read(got))
				continue
			}
			for _, says := range c.says {
				if !strings.Contains(got.Block.Message, says) {
					t.Errorf("%s with %s: the block does not say %q: %s", c.watermark, c.overlap, says, got.Block.Message)
				}
			}
		}
	}
}

// A plan of merges past a watermark: a first run, a read from the record, one
// that recorded no value, one with no record, one read from an overlap below
// the record, and a column or an overlap that cannot be used. A blocked one has
// no watermark.
func TestPlanOfMergesPastAWatermark(t *testing.T) {
	names := []string{"dw.stg.empty", "dw.stg.late", "dw.stg.late_numbers", "dw.stg.numbers", "dw.stg.orders", "dw.stg.plain", "dw.stg.unrecorded"}
	c := catalog{
		columns:   map[string][]source.Column{"erp:dbo.orders": changes},
		databases: []string{"dw"}, schemas: []string{"dw.stg"}, tables: names, managed: names,
		key: map[string][]string{}, live: map[string][]definition.Column{}, rows: map[string]int64{},
		watermark: map[string]*source.Watermark{
			"dw.stg.empty": recorded("Changed_At", nil), "dw.stg.orders": recorded("Changed_At", ptr("2026-12-20 10:05:30.120000")),
			"dw.stg.late":         recorded("Changed_At", ptr(ten)),
			"dw.stg.late_numbers": {Column: "change_no", Family: source.FamilyNumber, SourceType: "bigint", Value: ptr("1204000"), Source: "erp", Reads: "dbo.orders"},
			"dw.stg.numbers":      {Column: "change_no", Family: source.FamilyNumber, SourceType: "bigint", Value: ptr("1204000"), Source: "erp", Reads: "dbo.orders"},
		},
	}
	for _, name := range names {
		c.key[name], c.live[name], c.rows[name] = []string{"id"}, changesLive, 91000
	}
	p := func(name, watermark string) pipeline {
		return pipeline{name: name, source: "erp", object: "dbo.orders", target: "dw.stg." + name, strategy: "merge", key: []string{"id"}, watermark: watermark}
	}
	overlapping := func(name, watermark, overlap string) pipeline {
		out := p(name, watermark)
		out.overlap = overlap
		return out
	}
	result := plan.Result(plan.Header{Project: "sales_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		p("empty", "changed_at"), p("fresh", "changed_at"),
		overlapping("late", "changed_at", "2 hours"), overlapping("late_numbers", "change_no", "1000"), overlapping("misfit", "change_no", "2 hours"),
		p("numbers", "change_no"), p("orders", "changed_at"),
		p("plain", ""), p("text", "status"), p("unrecorded", "changed_at"),
	))
	golden(t, "merge_watermark.json", document(t, result))
}
