package local_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

func mergePipeline(f *testdb.Fixture, table, target string, key ...string) string {
	return fmt.Sprintf("source: src\ntable: %s\ntarget: %s\nstrategy: merge\nkey: [%s]\n", f.Table(table), f.Table(target), strings.Join(key, ", "))
}

// keyRecorded is the merge key the target's row holds, and its group_by,
// which a merge leaves empty.
func keyRecorded(t *testing.T, f *testdb.Fixture) string {
	t.Helper()
	rows := f.Query("SELECT strategy, ISNULL(merge_key, N'null'), ISNULL(group_by, N'null') FROM _scoot.targets WHERE project = N'" + f.Project + "'")
	if len(rows) != 1 {
		t.Fatalf("%d target rows, want 1", len(rows))
	}
	return mssql.String(rows[0][0]) + " " + mssql.String(rows[0][1]) + " " + mssql.String(rows[0][2])
}

// A later run of a merge pipeline replaces each target row whose key the
// extract holds, adds each row whose key the target lacks, and leaves the
// other rows alone, whether their source rows are still there or not (#286,
// sections 3 and 6).
func TestAMergeRunReplacesTheRowsOfItsKeysAndAddsTheOthers(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (1, N'south', 11), (2, N'north', 20), (3, N'east', 30)")
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "REGION", "period")})
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, plan, "dst"); p.Action == nil || *p.Action != engine.ActionCreateTable || !p.FirstRun || !reflect.DeepEqual(p.Key, []string{"region", "period"}) {
		t.Errorf("the plan of the first run: %+v (block %+v)", p, p.Block)
	}
	first, sink, err := runIn(t, f, dir)
	p := succeeded(t, first, err)
	if got := summary(p); got != "4 4 0 null" {
		t.Errorf("the first run's change summary = %s, want 4 4 0 null", got)
	}
	if !reflect.DeepEqual(p.Key, []string{"region", "period"}) {
		t.Errorf("the result's key = %q, want the extract's spelling", p.Key)
	}
	if msg := closing(t, sink); !strings.Contains(msg, "created "+testdb.Database()+"."+f.Table("dst")+" with 4 rows") {
		t.Errorf("the first run's closing line: %s", msg)
	}
	if got := keyRecorded(t, f); got != `merge ["region","period"] null` {
		t.Errorf("the target's row holds %s", got)
	}
	before := objectID(t, f, "dst")

	// Two rows changed, one is as it was, two are new; (3, east) is gone from
	// the source.
	restate(f, "(1, N'north', 100), (1, N'south', 110), (2, N'north', 20), (2, N'south', 21), (4, N'east', 40)")
	if plan, err = planIn(t, f, dir); err != nil {
		t.Fatal(err)
	}
	if p := planned(t, plan, "dst"); p.Action == nil || *p.Action != engine.ActionMerge || p.FirstRun || p.GrantsLost || len(p.DefinitionChanges) != 0 || p.TargetRows == nil || *p.TargetRows != 4 {
		t.Errorf("the plan of a later run: %+v (block %+v)", p, p.Block)
	}
	second, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, second, err)); got != "5 5 3 null" {
		t.Errorf("change summary = %s, want 5 5 3 null", got)
	}
	got, discarded, change := changeRecord(t, f, second.RunID, "dst")
	if got != "5 5 3 null" || discarded || !mssql.Null(change) {
		t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, discarded, change)
	}
	want := []string{"1 north 100", "1 south 110", "2 north 20", "2 south 21", "3 east 30", "4 east 40"}
	if got := held(f, "dst"); !reflect.DeepEqual(got, want) {
		t.Errorf("the target holds\n %q, want\n %q", got, want)
	}
	if got := totalShown(t, f, dir, second.RunID, "dst"); got != "6, not recorded []" {
		t.Errorf("total rows = %s, want the 6 the target holds", got)
	}
	if objectID(t, f, "dst") != before {
		t.Error("the target was replaced, not changed in place")
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there")
	}
	msg := closing(t, sink)
	for _, text := range []string{"replaced 3 rows, added 2", testdb.Database() + "." + f.Table("dst")} {
		if !strings.Contains(msg, text) {
			t.Errorf("the closing line does not say %q: %s", text, msg)
		}
	}

	// The same extract again replaces every row by itself.
	third, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, third, err)); got != "5 5 5 null" {
		t.Errorf("the re-run's change summary = %s, want 5 5 5 null", got)
	}
	if got := held(f, "dst"); !reflect.DeepEqual(got, want) {
		t.Errorf("after the re-run the target holds\n %q, want\n %q", got, want)
	}
	if msg := closing(t, sink); !strings.Contains(msg, "replaced 5 rows, added 0") {
		t.Errorf("the re-run's closing line: %s", msg)
	}
}
