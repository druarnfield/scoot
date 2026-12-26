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
	target := func(w *source.Watermark, damage string) plan.Target {
		held := lastRun("merge", managed(5, changesLive...))
		held.Key, held.Watermark, held.LoadStateDamage = []string{"id"}, w, damage
		return held
	}
	number := recorded("changed_at", ptr("5"))
	number.Family = source.FamilyNumber
	typed := func(sourceType string, value *string) *source.Watermark {
		w := recorded("changed_at", value)
		w.SourceType = sourceType
		return w
	}
	// widened gives the extract two columns the target lacks.
	widened := func(in *plan.Input) {
		in.Source = extract(append(changes[:len(changes):len(changes)], source.Column{Name: "region", Type: "int"}, source.Column{Name: "branch", Type: "int"})...)
	}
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
		"a damaged record": {target(nil, "its watermark cannot be read: it is in format 9"), nil,
			"blocked load_state_damaged", nil},
		"a damaged record under a full refresh": {target(nil, "its watermark cannot be read: it is in format 9"), func(in *plan.Input) { in.FullRefresh = true },
			"Changed_At datetime2(3) from everything, full_refresh", nil},
		"a record of another column": {target(recorded("change_no", ptr(ten)), ""), nil,
			"Changed_At datetime2(3) from everything, watermark_changed", []string{"is of change_no (datetime)", "declares Changed_At (datetime)", "reads every row"}},
		"a record of another family": {target(number, ""), nil,
			"Changed_At datetime2(3) from everything, watermark_changed", []string{"is of changed_at (number)", "declares Changed_At (datetime)"}},
		"a type changed within its family": {target(typed("datetime", ptr(ten)), ""), nil,
			"Changed_At datetime2(3) from " + ten + ", record", nil},
		"a value the column's type cannot hold now": {target(typed("datetime2(3)", ptr("1601-05-06 00:00:00.000000")), ""), func(in *plan.Input) {
			in.Source = extract(append([]source.Column{{Name: "id", Type: "int"}, {Name: "Changed_At", Type: "datetime"}}, changes[2:]...)...)
			in.Overrides = []definition.Override{{Column: "changed_at", Type: "datetime2(3)"}}
		},
			"Changed_At datetime from everything, watermark_changed", []string{"1601-05-06", "datetime2(3)", "Changed_At is datetime now and cannot hold it", "reads every row"}},
		"added columns": {target(recorded("Changed_At", ptr(ten)), ""), widened,
			"Changed_At datetime2(3) from everything, column_added", []string{"columns region, branch are new to dw.stg.orders", "reads every row of dbo.orders once", "on Changed_At"}},
		"added columns and a record with no value": {target(recorded("Changed_At", nil), ""), widened,
			"Changed_At datetime2(3) from everything, column_added", []string{"columns region, branch are new"}},
		"added columns and a record of another column": {target(recorded("change_no", ptr(ten)), ""), widened,
			"Changed_At datetime2(3) from everything, watermark_changed", []string{"is of change_no"}},
		"added columns and no watermark": {target(recorded("Changed_At", ptr(ten)), ""), func(in *plan.Input) { widened(in); in.Watermark = "" },
			"no watermark", nil},
		"added columns under a full refresh": {target(recorded("Changed_At", ptr(ten)), ""), func(in *plan.Input) { widened(in); in.FullRefresh = true },
			"Changed_At datetime2(3) from everything, full_refresh", nil},
		"another column, protected": {target(recorded("change_no", ptr(ten)), ""), func(in *plan.Input) { in.Protected = true },
			"Changed_At datetime2(3) from everything, watermark_changed", []string{"is of change_no"}},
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

// A source, a table or a query that is not the one the watermark was recorded
// from stops nothing: the read goes on from the watermark, with a warning of
// what that leaves out (#286, section 7). What reads every row leaves nothing
// out, so it has no such warning.
func TestDecideAMergeWhoseSourceOrQueryChangedReadsOnWithAWarning(t *testing.T) {
	was, now := strings.Repeat("0a", 32), strings.Repeat("1b", 32)
	record := func(from, reads string) *source.Watermark {
		w := recorded("Changed_At", ptr(ten))
		w.Source, w.Reads = from, reads
		return w
	}
	query := func(in *plan.Input) {
		in.Source.Object, in.Source.Query, in.Source.QuerySHA256 = "the query file queries/orders.sql", true, now
	}
	for name, c := range map[string]struct {
		record *source.Watermark
		change func(*plan.Input)
		// says is what the warning says; nil when there is none.
		says []string
	}{
		"the same table":               {record("erp", "dbo.orders"), nil, nil},
		"the same query":               {record("erp", now), query, nil},
		"another table":                {record("erp", "dbo.old_orders"), nil, []string{"was dbo.old_orders", "is now dbo.orders"}},
		"another source":               {record("crm", "dbo.orders"), nil, []string{"was dbo.orders of the source crm", "is now dbo.orders of the source erp"}},
		"an edited query":              {record("erp", was), query, []string{"the query file queries/orders.sql", "is not the text", "an edited comment counts"}},
		"a table, now read by a query": {record("erp", "dbo.orders"), query, []string{"was dbo.orders", "is now the query file queries/orders.sql"}},
		"a query, now a table":         {record("erp", was), nil, []string{"was a query", "is now dbo.orders"}},
		"a full refresh":               {record("erp", "dbo.old_orders"), func(in *plan.Input) { in.FullRefresh = true }, nil},
		"a record with no value":       {func() *source.Watermark { w := record("erp", "dbo.old_orders"); w.Value = nil; return w }(), nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			held := lastRun("merge", managed(5, changesLive...))
			held.Key, held.Watermark = []string{"id"}, c.record
			got := decideMerge(held, func(in *plan.Input) {
				in.Source, in.Watermark = extract(changes...), "changed_at"
				if c.change != nil {
					c.change(in)
				}
			}, "id")
			if got.Watermark == nil {
				t.Fatalf("blocked: %+v", got.Block)
			}
			if c.says == nil {
				if len(got.Warnings) > 0 {
					t.Errorf("warnings: %+v", got.Warnings)
				}
				return
			}
			if got.Watermark.Reason != engine.ReadFromRecord || got.Watermark.From == nil {
				t.Errorf("reads from %v for %s, want from the record", got.Watermark.From, got.Watermark.Reason)
			}
			if len(got.Warnings) != 1 || got.Warnings[0].Code != engine.WarnSourceChanged || got.Warnings[0].Column != nil {
				t.Fatalf("warnings: %+v", got.Warnings)
			}
			for _, says := range append(c.says, "reads on from the watermark", "is not loaded until it changes", "--reread") {
				if !strings.Contains(got.Warnings[0].Message, says) {
					t.Errorf("the warning does not say %q: %s", says, got.Warnings[0].Message)
				}
			}
		})
	}
}

// A query that the source does not take as the source of a SELECT blocks a
// merge past a watermark on a first run as on any other, in words that name
// the pipeline and carry what to do.
func TestDecideAMergeOfAQueryThatCannotBeReadPastAWatermark(t *testing.T) {
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	got := decideMerge(first, func(in *plan.Input) {
		in.Source, in.Watermark = plan.Source{Name: "erp", Object: "the query", Query: true, Unwrappable: "it has a WITH; write it as a subquery"}, "changed_at"
	}, "id")
	if got.Block == nil || got.Block.Code != engine.BlockInvalidWatermark ||
		got.Block.Message != "the watermark of orders cannot be used with the query: it has a WITH; write it as a subquery" {
		t.Errorf("block %+v", got.Block)
	}
}

// The columns of an Oracle query are the DuckDB types it is read as, and a
// watermark on one is told by them.
func TestDecideAWatermarkOnAnOracleQuery(t *testing.T) {
	columns := []source.Column{{Name: "ID", Type: "BIGINT", Nullable: true}, {Name: "CHANGED_AT", Type: "TIMESTAMP", Nullable: true}, {Name: "RATIO", Type: "VARCHAR", Nullable: true}}
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	for column, want := range map[string]string{
		"id": "ID BIGINT from everything, first_run", "changed_at": "CHANGED_AT TIMESTAMP from everything, first_run", "ratio": "blocked invalid_watermark",
	} {
		got := decideMerge(first, func(in *plan.Input) {
			in.Source, in.Watermark = plan.Source{Name: "ora", Type: "oracle", Object: "the query", Query: true, Columns: columns}, column
		}, "id")
		if read(got) != want {
			t.Errorf("%s: %s, want %s (block %+v)", column, read(got), want, got.Block)
		}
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

// Load state that is damaged stops every strategy that builds on the rows the
// target holds, whatever the pipeline declares (#286, section 10, rule 8). It
// does not stop one that replaces every row: full, a full refresh and a first
// run. A change that only a full refresh clears is said first, since that
// clears the damage too.
func TestDecideOnDamagedLoadState(t *testing.T) {
	const damage = "its watermark cannot be read: it is in format 9"
	strategies := map[string]func(*plan.Input){
		"merge":         func(in *plan.Input) { in.Key, in.Target.Key = []string{"id"}, []string{"id"} },
		"group_replace": func(in *plan.Input) { in.GroupBy, in.Target.GroupBy = []string{"id"}, []string{"id"} },
		"append":        func(*plan.Input) {},
		"full":          func(*plan.Input) {},
	}
	decide := func(strategy string, change func(*plan.Input)) plan.Decision {
		target := lastRun(strategy, managed(5, changesLive...))
		target.LoadStateDamage = damage
		in := plan.Input{Pipeline: "orders", Strategy: strategy, Source: extract(changes...), Target: target}
		strategies[strategy](&in)
		if change != nil {
			change(&in)
		}
		return plan.Decide(in)
	}
	for strategy := range strategies {
		stops := strategy != "full"
		got := decide(strategy, nil)
		if (got.Block != nil) != stops {
			t.Errorf("%s: block %+v, want one: %t", strategy, got.Block, stops)
		}
		if stops && got.Block != nil {
			// The way out discards nothing, but under append, which a reread
			// would load twice.
			wayOut := []string{"--reread", "discards nothing"}
			if strategy == "append" {
				wayOut = []string{"--full-refresh", "5 rows"}
			}
			for _, says := range append(wayOut, "dw.stg.orders", damage) {
				if got.Block.Code != engine.BlockLoadStateDamaged || !strings.Contains(got.Block.Message, says) {
					t.Errorf("%s: %+v; want load_state_damaged and %q", strategy, got.Block, says)
				}
			}
			protected := decide(strategy, func(in *plan.Input) { in.Protected = true })
			if protected.Block == nil || strings.Contains(protected.Block.Message, "take protected out") != (strategy == "append") {
				t.Errorf("%s, protected: %+v", strategy, protected.Block)
			}
		}
		if got := decide(strategy, func(in *plan.Input) { in.FullRefresh = true }); got.Block != nil || got.Skip != nil {
			t.Errorf("%s: a full refresh: %+v, %+v", strategy, got.Block, got.Skip)
		}
		if got := decide(strategy, func(in *plan.Input) { in.Target.TableExists = false }); !got.FirstRun {
			t.Errorf("%s: with the table gone: %+v (block %+v), want a first run", strategy, got, got.Block)
		}
	}
	for want, change := range map[engine.PipelineErrorCode]func(*plan.Input){
		engine.BlockStrategyChanged:                  func(in *plan.Input) { in.Target.Strategy = "append" },
		engine.BlockKeyChanged:                       func(in *plan.Input) { in.Target.Key = []string{"status"} },
		engine.BlockDefinitionChangeNeedsFullRefresh: func(in *plan.Input) { in.Source = extract(changes[:3]...) },
	} {
		if got := decide("merge", change); got.Block == nil || got.Block.Code != want {
			t.Errorf("with damage beside it: %+v, want %s", got.Block, want)
		}
	}
}
