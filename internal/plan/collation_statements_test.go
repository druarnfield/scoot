package plan_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

// A message of a changed collation gives the statements to run, whole and in
// the order they are run in. The clustered index that holds the column is
// dropped as what it is, an index or a constraint's, and only a run that
// switches needs it created again by hand (#498).
func TestAMessageOfAChangedCollationGivesWholeStatements(t *testing.T) {
	const (
		alter = "ALTER TABLE [dw].[stg].[orders] ALTER COLUMN [region] nvarchar(8) COLLATE Latin1_General_CI_AS NULL"
		drop  = "DROP INDEX [scoot_clustered] ON [dw].[stg].[orders]"
	)
	scoots := &definition.Index{Name: "scoot_clustered", Columns: []string{"region", "id"}, Plain: true}
	for name, c := range map[string]struct {
		index   *definition.Index
		refresh bool
		// ends is how the message ends, from the collation on.
		ends string
	}{
		"a merge run": {nil, false, "run " + alter},
		"a merge run, in the clustered index": {scoots, false,
			"run " + drop + "; then " + alter + "; the next run builds the clustered index again as the pipeline declares it"},
		"a merge run, in a constraint's index": {&definition.Index{Name: "by hand", Columns: []string{"region"}, Constraint: true}, false,
			"run ALTER TABLE [dw].[stg].[orders] DROP CONSTRAINT [by hand]; then " + alter + "; the next run builds the clustered index again as the pipeline declares it"},
		"a run that switches": {nil, true, "run " + alter},
		"a run that switches, in the clustered index": {scoots, true,
			"run " + drop + "; then " + alter + "; then CREATE CLUSTERED INDEX [scoot_clustered] ON [dw].[stg].[orders] ([region] ASC, [id] ASC), " +
				"the index as it was, not unique: a unique one or none is a change of the table's definition, and the run replaces the table and loses the grants made on it"},
	} {
		in := plan.Input{Pipeline: "orders", Strategy: "merge", Key: []string{"region"}, FullRefresh: c.refresh, Source: extract(
			source.Column{Name: "id", Type: "int", Nullable: true}, source.Column{Name: "region", Type: "nvarchar", Length: 8, Nullable: true})}
		in.Target = lastRun("merge", managed(5, definition.Column{Name: "id", Type: "int", Nullable: true},
			definition.Column{Name: "region", Type: "nvarchar(8)", Nullable: true, Collation: "Greek_CI_AS"}))
		in.Target.Table, in.Target.Collation, in.Target.Key, in.Target.ClusteredIndex = ordersTable, "Latin1_General_CI_AS", in.Key, c.index
		if c.index != nil {
			in.ClusteredIndex = []string{"region", "id"}
		}
		got := plan.Decide(in)
		if got.Block == nil {
			t.Errorf("%s: nothing stops it: %+v", name, got)
			continue
		}
		if _, ends, _ := strings.Cut(got.Block.Message, "give the table that collation again: "); ends != c.ends {
			t.Errorf("%s: the message ends\n%s\nwant\n%s", name, ends, c.ends)
		}
	}
}
