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

// indexed is a managed target with a clustered index as scoot writes one.
func indexed(target plan.Target, key ...string) plan.Target {
	target.ClusteredIndex = &definition.Index{Name: definition.ClusteredIndexName, Columns: key, Plain: true}
	return target
}

// The step 1 spec, section 5 "Clustered index": refused when a listed
// column is missing, is a max type, or the key exceeds 900 bytes, on a
// first run as on any other and under every strategy.
func TestDecideRefusesAClusteredIndexThatCannotBeBuilt(t *testing.T) {
	id := source.Column{Name: "Id", Type: "int"}
	note := source.Column{Name: "Note", Type: "nvarchar", Length: -1}
	wide := source.Column{Name: "wide", Type: "nvarchar", Length: 500}
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	later := managed(5,
		definition.Column{Name: "Id", Type: "int", Nullable: true},
		definition.Column{Name: "Note", Type: "nvarchar(max)", Nullable: true},
		definition.Column{Name: "wide", Type: "nvarchar(500)", Nullable: true})

	for _, strategy := range []string{"full", "append", "group_replace"} {
		for name, target := range map[string]plan.Target{"a first run": first, "a later run": lastRun(strategy, later)} {
			for _, c := range []struct {
				name string
				key  []string
				says []string
			}{
				{"a missing column", []string{"id", "Month"}, []string{"Month", "not in the extract"}},
				{"a max type", []string{"NOTE"}, []string{"Note", "nvarchar(max)", "max type"}},
				{"a key over 900 bytes", []string{"id", "wide"}, []string{"1004 bytes", "900", "wide"}},
			} {
				t.Run(c.name+" on "+name+" under "+strategy, func(t *testing.T) {
					in := plan.Input{Pipeline: "orders", Strategy: strategy, ClusteredIndex: c.key,
						Source: extract(id, note, wide), Target: target}
					if strategy == "group_replace" {
						in.GroupBy, in.Target.GroupBy = []string{"id"}, []string{"id"}
					}
					got := plan.Decide(in)
					if got.Block == nil || got.Block.Code != engine.BlockInvalidClusteredIndex || got.Action != "" {
						t.Fatalf("got %+v (block %+v), want invalid_clustered_index", got, got.Block)
					}
					for _, text := range append(c.says, "orders") {
						if !strings.Contains(got.Block.Message, text) {
							t.Errorf("the message does not say %q: %s", text, got.Block.Message)
						}
					}
				})
			}
		}
	}
	// An override can stop a column being a max type, and so make the key
	// one that can be built.
	got := plan.Decide(plan.Input{Pipeline: "orders", Strategy: "full", ClusteredIndex: []string{"note"},
		Overrides: []definition.Override{{Column: "Note", Type: "nvarchar(40)"}},
		Source:    extract(id, note), Target: first})
	if got.Block != nil || !reflect.DeepEqual(got.ClusteredIndex, []string{"Note"}) {
		t.Errorf("an overridden key column: %+v (block %+v)", got, got.Block)
	}
}

// A decision carries the key in the extract's spelling; none is a heap.
func TestDecideGivesTheKeyInTheExtractsSpelling(t *testing.T) {
	first := plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true}
	src := extract(source.Column{Name: "MONTH_START", Type: "date"}, source.Column{Name: "Region", Type: "nvarchar", Length: 8})
	got := plan.Decide(plan.Input{Strategy: "full", ClusteredIndex: []string{"region", "month_start"}, Source: src, Target: first})
	if got.Block != nil || !reflect.DeepEqual(got.ClusteredIndex, []string{"Region", "MONTH_START"}) {
		t.Errorf("got key %v (block %+v)", got.ClusteredIndex, got.Block)
	}
	if len(got.Changes) != 0 {
		t.Errorf("a first run has changes: %+v", got.Changes)
	}
	heap := plan.Decide(plan.Input{Strategy: "full", Source: src, Target: first})
	if heap.ClusteredIndex != nil {
		t.Errorf("no declared index gave the key %v", heap.ClusteredIndex)
	}
}

// Section 5 "Definition changes": a changed or removed index is applied
// under full by replacing the table, and under append and group replace in
// place. Its change is the last one.
func TestDecideAChangedClusteredIndex(t *testing.T) {
	id := definition.Column{Name: "id", Type: "int", Nullable: true}
	name := definition.Column{Name: "name", Type: "nvarchar(20)", Nullable: true}
	srcID := source.Column{Name: "id", Type: "int"}
	srcName := source.Column{Name: "name", Type: "nvarchar", Length: 20}
	index := func(from, to []string) definition.Change {
		return definition.Change{Change: engine.ChangeClusteredIndexChanged, FromIndex: from, ToIndex: to}
	}
	cases := []struct {
		name     string
		live     plan.Target
		declared []string
		want     *definition.Change
	}{
		{"added", managed(5, id, name), []string{"ID"}, ptr(index(nil, []string{"id"}))},
		{"removed", indexed(managed(5, id, name), "id"), nil, ptr(index([]string{"id"}, nil))},
		{"altered", indexed(managed(5, id, name), "id"), []string{"name", "id"}, ptr(index([]string{"id"}, []string{"name", "id"}))},
		{"unchanged", indexed(managed(5, id, name), "ID"), []string{"id"}, nil},
	}
	for _, c := range cases {
		for strategy, unchanged := range map[string]engine.Action{
			"full": engine.ActionTruncateAndSwitch, "append": engine.ActionInsert, "group_replace": engine.ActionReplaceGroups,
		} {
			t.Run(c.name+" under "+strategy, func(t *testing.T) {
				in := plan.Input{Strategy: strategy, ClusteredIndex: c.declared, Source: extract(srcID, srcName), Target: lastRun(strategy, c.live)}
				if strategy == "group_replace" {
					in.GroupBy, in.Target.GroupBy = []string{"id"}, []string{"id"}
				}
				got := plan.Decide(in)
				if got.Block != nil {
					t.Fatalf("blocked: %+v", got.Block)
				}
				want, action, grantsLost := []definition.Change(nil), unchanged, false
				if c.want != nil {
					want = []definition.Change{*c.want}
					if strategy == "full" {
						action, grantsLost = engine.ActionReplaceTable, true
					}
				}
				if got.Action != action || got.GrantsLost != grantsLost || !reflect.DeepEqual(got.Changes, want) {
					t.Errorf("got action %s, grants lost %v, changes %+v; want %s, %v, %+v", got.Action, got.GrantsLost, got.Changes, action, grantsLost, want)
				}
			})
		}
	}

	t.Run("the index change comes last, after removed columns", func(t *testing.T) {
		got := plan.Decide(plan.Input{Strategy: "full", ClusteredIndex: []string{"id"},
			Source: extract(srcID, source.Column{Name: "extra", Type: "bit"}), Target: lastRun("full", managed(5, id, name))})
		if codes := changeCodes(got); !reflect.DeepEqual(codes, []string{"column_added extra", "column_removed name", "clustered_index_changed "}) {
			t.Errorf("changes %v", codes)
		}
	})
	t.Run("an index change does not excuse a change that needs a full refresh", func(t *testing.T) {
		got := plan.Decide(plan.Input{Strategy: "append", ClusteredIndex: []string{"id"},
			Source: extract(srcID), Target: lastRun("append", managed(5, id, name))})
		if got.Block == nil || got.Block.Code != engine.BlockDefinitionChangeNeedsFullRefresh {
			t.Fatalf("got %+v (block %+v)", got, got.Block)
		}
		if codes := changeCodes(got); !reflect.DeepEqual(codes, []string{"column_removed name", "clustered_index_changed "}) {
			t.Errorf("changes %v", codes)
		}
	})
	t.Run("an index on a column added in place", func(t *testing.T) {
		got := plan.Decide(plan.Input{Strategy: "append", ClusteredIndex: []string{"name"},
			Source: extract(srcID, srcName), Target: lastRun("append", managed(5, id))})
		if got.Block != nil || got.Action != engine.ActionInsert {
			t.Fatalf("got %+v (block %+v)", got, got.Block)
		}
		if codes := changeCodes(got); !reflect.DeepEqual(codes, []string{"column_added name", "clustered_index_changed "}) {
			t.Errorf("changes %v", codes)
		}
	})
}

func ptr[T any](v T) *T { return &v }

// Section 13: plan always fills clustered_index, or null for a heap, and an
// index change has column null and fills only the sides' clustered_index.
func TestAPlanEntryShowsTheIndexAndItsChange(t *testing.T) {
	id := definition.Column{Name: "Id", Type: "int", Nullable: true}
	in := plan.Input{Pipeline: "orders", Strategy: "append", ClusteredIndex: []string{"id"},
		Source: extract(source.Column{Name: "Id", Type: "int"}), Target: lastRun("append", indexed(managed(5, id), "Id"))}

	same := plan.Entry(in, plan.Decide(in))
	if !reflect.DeepEqual(same.ClusteredIndex, []string{"Id"}) || len(same.DefinitionChanges) != 0 || same.Definition != nil {
		t.Errorf("a later run with its index unchanged: %+v", same)
	}

	in.ClusteredIndex = nil
	removed := plan.Entry(in, plan.Decide(in))
	if removed.ClusteredIndex != nil {
		t.Errorf("a heap's clustered_index = %v, want null", removed.ClusteredIndex)
	}
	want := []engine.DefinitionChange{{Change: engine.ChangeClusteredIndexChanged,
		From: &engine.DefinitionSide{ClusteredIndex: []string{"Id"}}}}
	if !reflect.DeepEqual(removed.DefinitionChanges, want) {
		t.Errorf("a removed index: %+v", removed.DefinitionChanges)
	}

	in.ClusteredIndex, in.Target.ClusteredIndex = []string{"ID"}, nil
	added := plan.Entry(in, plan.Decide(in))
	want = []engine.DefinitionChange{{Change: engine.ChangeClusteredIndexChanged,
		To: &engine.DefinitionSide{ClusteredIndex: []string{"Id"}}}}
	if !reflect.DeepEqual(added.DefinitionChanges, want) {
		t.Errorf("an added index: %+v", added.DefinitionChanges)
	}

	// A blocked pipeline still says what it declares.
	in.ClusteredIndex = []string{"nope"}
	blocked := plan.Entry(in, plan.Decide(in))
	if blocked.Outcome != engine.PlanBlocked || !reflect.DeepEqual(blocked.ClusteredIndex, []string{"nope"}) {
		t.Errorf("a blocked pipeline: %+v", blocked)
	}
}
