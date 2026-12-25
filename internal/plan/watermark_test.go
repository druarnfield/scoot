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

// A plan of merges past a watermark: a first run, a read from the record, one
// that recorded no value, one with no record, and a column that cannot carry
// one. The last has no watermark.
func TestPlanOfMergesPastAWatermark(t *testing.T) {
	names := []string{"dw.stg.empty", "dw.stg.numbers", "dw.stg.orders", "dw.stg.plain", "dw.stg.unrecorded"}
	c := catalog{
		columns:   map[string][]source.Column{"erp:dbo.orders": changes},
		databases: []string{"dw"}, schemas: []string{"dw.stg"}, tables: names, managed: names,
		key: map[string][]string{}, live: map[string][]definition.Column{}, rows: map[string]int64{},
		watermark: map[string]*source.Watermark{
			"dw.stg.empty": recorded("Changed_At", nil), "dw.stg.orders": recorded("Changed_At", ptr("2026-12-20 10:05:30.120000")),
			"dw.stg.numbers": {Column: "change_no", Family: source.FamilyNumber, SourceType: "bigint", Value: ptr("1204000"), Source: "erp", Reads: "dbo.orders"},
		},
	}
	for _, name := range names {
		c.key[name], c.live[name], c.rows[name] = []string{"id"}, changesLive, 91000
	}
	p := func(name, watermark string) pipeline {
		return pipeline{name: name, source: "erp", object: "dbo.orders", target: "dw.stg." + name, strategy: "merge", key: []string{"id"}, watermark: watermark}
	}
	result := plan.Result(plan.Header{Project: "sales_dw", Environment: "prod", StateSchemaExists: true}, c.inputs(
		p("empty", "changed_at"), p("fresh", "changed_at"), p("numbers", "change_no"), p("orders", "changed_at"),
		p("plain", ""), p("text", "status"), p("unrecorded", "changed_at"),
	))
	golden(t, "merge_watermark.json", document(t, result))
}
