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

// Of an index dropped to repair a collation, a merge or a group replace says
// what the next run does about it, which is the pipeline's to declare: with
// no clustered_index declared, that run builds none and the table stays a
// heap. Its index was made by hand, a primary key for instance.
func TestAChangedCollationsMessagePromisesAnIndexOnlyToAPipelineThatDeclaresOne(t *testing.T) {
	const (
		rebuilt = "; the next run builds the clustered index again as the pipeline declares it"
		heap    = "; the next run leaves the table a heap, because the pipeline declares no clustered index"
	)
	// message is the block of a run that matches by the first of so many
	// columns, all of them changed and in the index made by hand.
	message := func(strategy string, count int, declared []string) string {
		var extracted []source.Column
		var live []definition.Column
		var names []string
		for i := 1; i <= count; i++ {
			name := fmt.Sprintf("col%02d", i)
			names = append(names, name)
			extracted = append(extracted, source.Column{Name: name, Type: "nvarchar", Length: 20, Nullable: true})
			live = append(live, definition.Column{Name: name, Type: "nvarchar(20)", Nullable: true, Collation: "Greek_CI_AS"})
		}
		in := plan.Input{Pipeline: "orders", Strategy: strategy, Source: extract(extracted...), ClusteredIndex: declared}
		in.Target = lastRun(strategy, managed(5, live...))
		in.Target.Collation, in.Target.Table = "Latin1_General_CI_AS", ordersTable
		in.Target.ClusteredIndex = &definition.Index{Name: "PK_orders", Columns: names, Constraint: true}
		if strategy == "merge" {
			in.Key, in.Target.Key = names, names
		} else {
			in.GroupBy, in.Target.GroupBy = names, names
		}
		got := plan.Decide(in)
		if got.Block == nil || got.Block.Code != engine.BlockCollationChanged {
			t.Fatalf("%s, %d columns: %+v (block %+v)", strategy, count, got, got.Block)
		}
		return got.Block.Message
	}
	for _, strategy := range []string{"merge", "group_replace"} {
		for ends, declared := range map[string][]string{rebuilt: {"col01"}, heap: nil} {
			one := message(strategy, 1, declared)
			if !strings.HasSuffix(one, " COLLATE Latin1_General_CI_AS NULL"+ends) {
				t.Errorf("%s, declaring %q: the message is\n%s\nwant it to end\n%s", strategy, declared, one, ends)
			}
			if forty := message(strategy, 40, declared); !strings.HasSuffix(forty, ends) || len(forty) > 800 {
				t.Errorf("%s, declaring %q, 40 columns: %d characters, want at most 800 and to end\n%s\n%s", strategy, declared, len(forty), ends, forty)
			}
		}
	}
}
