package plan_test

// A merge over a file set as it is decided (file sources spec #394, sections
// 14 and 15; ADR 0022; issue #406).

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// mergedOrders is dailyOrders under a merge by the order's number: one
// changed file, two new ones and two loaded.
func mergedOrders() plan.Input {
	in := dailyOrders()
	in.Strategy, in.Key = project.StrategyMerge, []string{"order_no"}
	in.Target.Strategy, in.Target.Key = project.StrategyMerge, []string{"order_no"}
	return in
}

// agedOrders is mergedOrders with one more column, declared as the
// watermark.
func agedOrders(typ string) plan.Input {
	in := mergedOrders()
	in.Watermark = "changed_on"
	in.Source.Columns = append(in.Source.Columns, source.Column{Name: "changed_on", Type: typ, Nullable: true})
	declared, err := definition.ParseWritableType(typ)
	if err != nil {
		panic(err)
	}
	in.Target.Columns = append(in.Target.Columns, definition.Column{Name: "changed_on", Type: declared.String(), Nullable: true})
	return in
}

func TestAMergeReadsAChangedFileAgainWithTheNewOnes(t *testing.T) {
	d := plan.Decide(mergedOrders())
	if d.Block != nil || d.Action != engine.ActionMerge {
		t.Fatalf("the decision: action %s, block %+v; want a merge", d.Action, d.Block)
	}
	const decided = "reads [day-3.csv changed, day-4.csv new, day-5.csv new]; 2 loaded, relisted [day-2.csv]; hashed 2 (533 bytes); replaces false"
	if got := set(d.Files); got != decided {
		t.Errorf("the file set is\n  %s\nwant\n  %s", got, decided)
	}
}

func TestAMergeThatDoesNotKeepTheNewestRowWarnsOfAChangedFileReadAgain(t *testing.T) {
	warned := func(d plan.Decision) []string {
		var out []string
		for _, w := range d.Warnings {
			if w.Code == engine.WarnChangedFileReadAgain {
				out = append(out, w.Message)
			}
		}
		return out
	}
	got := warned(plan.Decide(mergedOrders()))
	const want = "1 changed file is read again whole: in/day-3.csv; the later read wins, so each of its rows replaces the row dw.stg.orders holds of its key, a newer one too: declare a watermark and duplicate_keys: newest to keep the newest row of each key"
	if len(got) != 1 || got[0] != want {
		t.Errorf("the warnings of a changed file read again are\n  %s\nwant\n  %s", strings.Join(got, "\n  "), want)
	}

	// With no changed file there is nothing to warn of.
	unchanged := mergedOrders()
	unchanged.Source.Files.Matching[2].SHA256 = "cc"
	if got := warned(plan.Decide(unchanged)); got != nil {
		t.Errorf("a merge with no changed file warns: %s", got)
	}
	// A merge that keeps the newest row puts no old value back.
	newest := agedOrders("date")
	newest.Newest = true
	d := plan.Decide(newest)
	if d.Block != nil {
		t.Fatalf("blocked: %s", d.Block.Message)
	}
	if got := warned(d); got != nil {
		t.Errorf("a merge that keeps the newest row warns: %s", got)
	}
}

func TestTheWatermarkOfAFileMergeIsOnlyTheAgeOfARow(t *testing.T) {
	for typ, family := range map[string]source.Family{
		"date": source.FamilyDatetime, "datetime2(3)": source.FamilyDatetime, "int": source.FamilyNumber, "decimal(18,2)": source.FamilyNumber,
	} {
		in := agedOrders(typ)
		// A value recorded by something else is passed over: none is used.
		value := "2026-11-01"
		in.Target.Watermark = &source.Watermark{Column: "changed_on", Family: family, Value: &value}
		d := plan.Decide(in)
		if d.Block != nil {
			t.Fatalf("%s: blocked: %s", typ, d.Block.Message)
		}
		if d.AgedBy == nil || d.AgedBy.Column.Name != "changed_on" || d.AgedBy.Family != family {
			t.Errorf("%s: the rows are aged by %+v, want changed_on of the family %s", typ, d.AgedBy, family)
		}
		// It starts no read and nothing is recorded of it: the plan shows no
		// watermark, and warns of no read of every row.
		if d.Watermark != nil || plan.Entry(in, d).Watermark != nil {
			t.Errorf("%s: the decision has the watermark %+v, want none: a file merge reads by its list of loaded files", typ, d.Watermark)
		}
		for _, w := range d.Warnings {
			if w.Code == engine.WarnReadsEveryRow {
				t.Errorf("%s: the decision warns %q", typ, w.Message)
			}
		}
		if set(d.Files) != set(plan.Decide(mergedOrders()).Files) {
			t.Errorf("%s: the watermark changed the file set to %s", typ, set(d.Files))
		}
	}
}

func TestAFileMergesWatermarkMustHaveAnOrder(t *testing.T) {
	in := agedOrders("nvarchar(10)")
	d := plan.Decide(in)
	const want = "the watermark of orders cannot be used: column changed_on is declared nvarchar(10); name a column that holds a whole or exact number, a date, or a date and time without a time zone"
	if d.Block == nil || d.Block.Code != engine.BlockInvalidWatermark || d.Block.Message != want {
		t.Errorf("the block is %+v\nwant invalid_watermark:\n  %s", d.Block, want)
	}

	in = agedOrders("date")
	in.Watermark = "shipped_on"
	d = plan.Decide(in)
	if d.Block == nil || d.Block.Code != engine.BlockInvalidWatermark || !strings.Contains(d.Block.Message, "column shipped_on is not in the extract") {
		t.Errorf("the block of a watermark that is no column: %+v", d.Block)
	}
}
