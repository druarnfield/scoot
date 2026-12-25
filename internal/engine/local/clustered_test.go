package local_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// clusteredOn is a table's clustered index as "name: key columns in key
// order (kind)", or "heap". The kind is "ascending, not unique, rowstore"
// for an index as scoot writes one.
func clusteredOn(t *testing.T, f *testdb.Fixture, table string) string {
	t.Helper()
	rows := f.Query(`SELECT i.name AS index_name, i.type_desc, i.is_unique, c.name AS column_name, ic.is_descending_key
		FROM sys.indexes i
		JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id AND ic.key_ordinal > 0
		JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
		WHERE i.object_id = OBJECT_ID(N'` + f.Table(table) + `') AND i.index_id = 1 ORDER BY ic.key_ordinal`)
	if len(rows) == 0 {
		return "heap"
	}
	var key []string
	kind := "ascending"
	for _, r := range rows {
		key = append(key, mssql.String(r[3]))
		if mssql.Bool(r[4]) {
			kind = "descending"
		}
	}
	if mssql.Bool(rows[0][2]) {
		kind += ", unique"
	} else {
		kind += ", not unique"
	}
	if mssql.String(rows[0][1]) == "CLUSTERED" {
		kind += ", rowstore"
	} else {
		kind += ", " + mssql.String(rows[0][1])
	}
	return fmt.Sprintf("%s: %s (%s)", mssql.String(rows[0][0]), strings.Join(key, ", "), kind)
}

const asScootWrites = " (ascending, not unique, rowstore)"

// runAtDebug runs the project in dir and returns, with the result, what
// happened in order: each statement sent as its text, and each finished
// stage as "stage_finished:<stage>".
func runAtDebug(t *testing.T, f *testdb.Fixture, dir string) (engine.RunResult, []string, error) {
	t.Helper()
	sink := &events{}
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env()), Sink: sink, MinLevel: engine.LevelDebug})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	result, err := eng.Run(ctx, engine.RunRequest{ProjectDir: dir})
	var happened []string
	for _, ev := range sink.list {
		switch {
		case ev.Event == engine.EventLog && ev.Level == engine.LevelDebug:
			happened = append(happened, ev.Message)
		case ev.Event == engine.EventStageFinished && ev.Stage != nil:
			happened = append(happened, "stage_finished:"+string(*ev.Stage))
		}
	}
	return result, happened, err
}

// position is the index of the first thing that happened containing every
// one of the texts, or -1.
func position(happened []string, texts ...string) int {
next:
	for i, h := range happened {
		for _, text := range texts {
			if !strings.Contains(h, text) {
				continue next
			}
		}
		return i
	}
	return -1
}

// indexChanges is each definition change of a plan entry: a column change
// as "code column", an index change as "code [from] -> [to]" with null for
// a side without an index.
func indexChanges(p engine.PipelinePlan) []string {
	side := func(s *engine.DefinitionSide) string {
		switch {
		case s == nil:
			return "null"
		case s.Type != nil || s.Nullable != nil:
			return "a side with a type"
		}
		return "[" + strings.Join(s.ClusteredIndex, ", ") + "]"
	}
	var out []string
	for _, c := range p.DefinitionChanges {
		if c.Column != nil {
			out = append(out, string(c.Change)+" "+*c.Column)
			continue
		}
		out = append(out, fmt.Sprintf("%s %s -> %s", c.Change, side(c.From), side(c.To)))
	}
	return out
}

func definitionChange(t *testing.T, f *testdb.Fixture, runID, pipeline string) string {
	t.Helper()
	_, _, change := changeRecord(t, f, runID, pipeline)
	if mssql.Null(change) {
		return ""
	}
	return mssql.String(change)
}

func monthly(f *testdb.Fixture) {
	f.Exec("CREATE TABLE " + f.Table("src") + " (Month_Start date NOT NULL, Region nvarchar(8) NULL, amount int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES ('2026-02-01', N'north', 3), ('2026-01-01', N'south', 2), ('2026-01-01', N'north', 1)")
}

func indexedBy(pipeline string, key ...string) string {
	if len(key) == 0 {
		return pipeline
	}
	return pipeline + "clustered_index: [" + strings.Join(key, ", ") + "]\n"
}

// The step 1 spec, section 9 "Apply": full builds the declared clustered
// index on the load table after it is filled and before the swap, so the
// target arrives with it. Listed columns match extract columns ignoring
// case, and the index is written in the extract's spelling.
func TestAFullPipelineBuildsItsClusteredIndexOnTheLoadTableBeforeTheSwap(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	monthly(f)
	dir := projectOf(t, f, map[string]string{"dst": indexedBy(fullPipeline(f, "src", "dst"), "month_start", "REGION")})

	// Plan says the key before the target exists, outside the definition.
	before, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, before, "dst"); !reflect.DeepEqual(p.ClusteredIndex, []string{"Month_Start", "Region"}) || !p.FirstRun ||
		len(p.Definition) != 3 || len(p.DefinitionChanges) != 0 {
		t.Errorf("the plan of the first run: %+v", p)
	}

	first, happened, err := runAtDebug(t, f, dir)
	succeeded(t, first, err)
	want := "scoot_clustered: Month_Start, Region" + asScootWrites
	if got := clusteredOn(t, f, "dst"); got != want {
		t.Errorf("after the first run the target's index is %s, want %s", got, want)
	}
	// The index goes on the load table, in the load stage: after the rows,
	// before the rename.
	built := position(happened, "CREATE CLUSTERED INDEX", "[scoot_load_dst]", "[Month_Start] ASC, [Region] ASC")
	loaded, renamed := position(happened, "stage_finished:load"), position(happened, "sp_rename")
	if built < 0 || built > loaded || loaded > renamed {
		t.Errorf("the index was built at %d, the load finished at %d and the rename was at %d:\n%s", built, loaded, renamed, strings.Join(happened, "\n"))
	}
	if created := position(happened, "CREATE TABLE", "[scoot_load_dst]"); created < 0 || created > built {
		t.Errorf("the load table was created at %d, after its index at %d", created, built)
	}
	if differing(t, f, "src", "dst") != 0 {
		t.Error("the target does not hold the source's rows")
	}

	// A later run with the index unchanged keeps the table: the load table
	// is given the same index, or the switch would be refused.
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES ('2025-12-01', N'east', 9)")
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, plan, "dst"); p.Action == nil || *p.Action != engine.ActionTruncateAndSwitch || len(p.DefinitionChanges) != 0 ||
		!reflect.DeepEqual(p.ClusteredIndex, []string{"Month_Start", "Region"}) || p.Definition != nil {
		t.Errorf("the plan of a later run: %+v, changes %v", p, indexChanges(p))
	}
	id := objectID(t, f, "dst")
	second, happened, err := runAtDebug(t, f, dir)
	succeeded(t, second, err)
	if now := objectID(t, f, "dst"); now != id {
		t.Errorf("the target was replaced: object id %d, was %d", now, id)
	}
	if got := clusteredOn(t, f, "dst"); got != want {
		t.Errorf("after the second run the target's index is %s, want %s", got, want)
	}
	built, switched := position(happened, "CREATE CLUSTERED INDEX", "[scoot_load_dst]"), position(happened, "SWITCH TO")
	if built < 0 || built > switched {
		t.Errorf("the index was built at %d and the switch was at %d", built, switched)
	}
	if differing(t, f, "src", "dst") != 0 || rowsIn(t, f, "dst") != 4 {
		t.Error("the target does not hold the source's 4 rows")
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there")
	}
	if change := definitionChange(t, f, second.RunID, "dst"); change != "" {
		t.Errorf("an unchanged index is recorded as the change %q", change)
	}
}

// Section 5 "Definition changes": under full a changed or removed index is
// applied by replacing the table. Plan reports it as the last definition
// change, with column null.
func TestAFullPipelineAppliesAChangedOrRemovedIndexByReplacingTheTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	monthly(f)
	project := func(key ...string) string {
		return projectOf(t, f, map[string]string{"dst": indexedBy(fullPipeline(f, "src", "dst"), key...)})
	}
	first, _, err := runIn(t, f, project("Month_Start"))
	succeeded(t, first, err)

	steps := []struct {
		key     []string
		changes []string
		index   string
		record  string
	}{
		{[]string{"region", "month_start"}, []string{"clustered_index_changed [Month_Start] -> [Region, Month_Start]"},
			"scoot_clustered: Region, Month_Start" + asScootWrites, "changed the clustered index from Month_Start to Region, Month_Start"},
		{nil, []string{"clustered_index_changed [Region, Month_Start] -> null"}, "heap", "removed the clustered index on Region, Month_Start"},
		{[]string{"amount"}, []string{"clustered_index_changed null -> [amount]"},
			"scoot_clustered: amount" + asScootWrites, "added the clustered index on amount"},
	}
	for _, step := range steps {
		dir := project(step.key...)
		plan, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		p := planned(t, plan, "dst")
		if p.Action == nil || *p.Action != engine.ActionReplaceTable || !p.GrantsLost || !reflect.DeepEqual(indexChanges(p), step.changes) {
			t.Errorf("key %v: action %v, grants lost %v, changes %v; want replace_table and %v", step.key, p.Action, p.GrantsLost, indexChanges(p), step.changes)
		}
		id := objectID(t, f, "dst")
		result, _, err := runIn(t, f, dir)
		succeeded(t, result, err)
		if objectID(t, f, "dst") == id {
			t.Errorf("key %v: the table was not replaced", step.key)
		}
		if got := clusteredOn(t, f, "dst"); got != step.index {
			t.Errorf("key %v: the target's index is %s, want %s", step.key, got, step.index)
		}
		if got := definitionChange(t, f, result.RunID, "dst"); got != step.record {
			t.Errorf("key %v: recorded %q, want %q", step.key, got, step.record)
		}
		if differing(t, f, "src", "dst") != 0 {
			t.Errorf("key %v: the target does not hold the source's rows", step.key)
		}
	}

	// A column change and an index change together: the index is last.
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD note nvarchar(10) NULL")
	plan, err := planIn(t, f, project("note", "amount"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := indexChanges(planned(t, plan, "dst")), []string{"column_added note", "clustered_index_changed [amount] -> [note, amount]"}; !reflect.DeepEqual(got, want) {
		t.Errorf("changes %v, want %v", got, want)
	}
}

// Section 9 "Apply": under append, group replace and merge the load table stays a
// heap and the insert sorts into the target's index. A first run is the
// same under every strategy: the load table becomes the target, index and
// all.
func TestAppendGroupReplaceAndMergeInsertIntoTheTargetsIndex(t *testing.T) {
	t.Parallel()
	for strategy, pipeline := range map[string]func(f *testdb.Fixture) string{
		"append":        func(f *testdb.Fixture) string { return appendPipeline(f, "src", "dst") },
		"group_replace": func(f *testdb.Fixture) string { return groupReplacePipeline(f, "src", "dst", "Month_Start") },
		"merge":         func(f *testdb.Fixture) string { return mergePipeline(f, "src", "dst", "month_start", "Region") },
	} {
		t.Run(strategy, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			monthly(f)
			dir := projectOf(t, f, map[string]string{"dst": indexedBy(pipeline(f), "region", "month_start")})

			first, happened, err := runAtDebug(t, f, dir)
			succeeded(t, first, err)
			want := "scoot_clustered: Region, Month_Start" + asScootWrites
			if got := clusteredOn(t, f, "dst"); got != want {
				t.Errorf("after the first run the target's index is %s, want %s", got, want)
			}
			if built, renamed := position(happened, "CREATE CLUSTERED INDEX", "[scoot_load_dst]"), position(happened, "sp_rename"); built < 0 || built > renamed {
				t.Errorf("the first run built the index at %d and renamed at %d", built, renamed)
			}

			plan, err := planIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			if p := planned(t, plan, "dst"); len(p.DefinitionChanges) != 0 || p.GrantsLost ||
				!reflect.DeepEqual(p.ClusteredIndex, []string{"Region", "Month_Start"}) {
				t.Errorf("the plan of a later run: %+v, changes %v", p, indexChanges(p))
			}
			id := objectID(t, f, "dst")
			second, happened, err := runAtDebug(t, f, dir)
			succeeded(t, second, err)
			// The load table stays a heap: no index is built anywhere.
			if at := position(happened, "CLUSTERED INDEX"); at >= 0 {
				t.Errorf("a later run built an index: %s", happened[at])
			}
			if at := position(happened, "INSERT INTO", "[dst]", "[scoot_load_dst]"); at < 0 {
				t.Errorf("no insert from the load table:\n%s", strings.Join(happened, "\n"))
			}
			if objectID(t, f, "dst") != id {
				t.Error("the target was replaced")
			}
			if got := clusteredOn(t, f, "dst"); got != want {
				t.Errorf("after the second run the target's index is %s, want %s", got, want)
			}
			wantRows := int64(6)
			if strategy != "append" {
				wantRows = 3
			}
			if n := rowsIn(t, f, "dst"); n != wantRows {
				t.Errorf("the target holds %d rows, want %d", n, wantRows)
			}
			if change := definitionChange(t, f, second.RunID, "dst"); change != "" {
				t.Errorf("an unchanged index is recorded as the change %q", change)
			}
		})
	}
}

// Section 5 "Definition changes" and section 9: under append, group replace
// and merge a changed or removed index is applied in place, by rebuilding the
// index just before the move, protected pipelines included. The table and
// its rows stay.
func TestAppendGroupReplaceAndMergeRebuildAChangedIndexInPlace(t *testing.T) {
	t.Parallel()
	for strategy, pipeline := range map[string]func(f *testdb.Fixture) string{
		"append":        func(f *testdb.Fixture) string { return appendPipeline(f, "src", "dst") },
		"group_replace": func(f *testdb.Fixture) string { return groupReplacePipeline(f, "src", "dst", "Month_Start") },
		"merge":         func(f *testdb.Fixture) string { return mergePipeline(f, "src", "dst", "month_start", "Region") },
	} {
		t.Run(strategy, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			monthly(f)
			project := func(key ...string) string {
				return projectOf(t, f, map[string]string{"dst": indexedBy(pipeline(f)+"protected: true\n", key...)})
			}
			first, _, err := runIn(t, f, project())
			succeeded(t, first, err)
			if got := clusteredOn(t, f, "dst"); got != "heap" {
				t.Fatalf("with no declared index the target is %s", got)
			}
			id := objectID(t, f, "dst")
			action := map[string]engine.Action{
				"append": engine.ActionInsert, "group_replace": engine.ActionReplaceGroups, "merge": engine.ActionMerge,
			}[strategy]

			steps := []struct {
				key     []string
				changes []string
				index   string
				record  string
				// sent are the statements of the change, in order; the
				// move follows them.
				sent []string
			}{
				{[]string{"month_start"}, []string{"clustered_index_changed null -> [Month_Start]"},
					"scoot_clustered: Month_Start" + asScootWrites, "added the clustered index on Month_Start",
					[]string{"CREATE CLUSTERED INDEX"}},
				{[]string{"REGION", "Month_Start"}, []string{"clustered_index_changed [Month_Start] -> [Region, Month_Start]"},
					"scoot_clustered: Region, Month_Start" + asScootWrites, "changed the clustered index from Month_Start to Region, Month_Start",
					[]string{"DROP INDEX", "CREATE CLUSTERED INDEX"}},
				{nil, []string{"clustered_index_changed [Region, Month_Start] -> null"}, "heap", "removed the clustered index on Region, Month_Start",
					[]string{"DROP INDEX"}},
			}
			for _, step := range steps {
				dir := project(step.key...)
				plan, err := planIn(t, f, dir)
				if err != nil {
					t.Fatal(err)
				}
				p := planned(t, plan, "dst")
				if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != action || p.GrantsLost || !reflect.DeepEqual(indexChanges(p), step.changes) {
					t.Errorf("key %v: outcome %s, action %v, grants lost %v, block %+v, changes %v; want %s and %v",
						step.key, p.Outcome, p.Action, p.GrantsLost, p.Block, indexChanges(p), action, step.changes)
				}
				result, happened, err := runAtDebug(t, f, dir)
				succeeded(t, result, err)
				if objectID(t, f, "dst") != id {
					t.Errorf("key %v: the target was replaced", step.key)
				}
				if got := clusteredOn(t, f, "dst"); got != step.index {
					t.Errorf("key %v: the target's index is %s, want %s", step.key, got, step.index)
				}
				if got := definitionChange(t, f, result.RunID, "dst"); got != step.record {
					t.Errorf("key %v: recorded %q, want %q", step.key, got, step.record)
				}
				// The index is changed on the target itself, after the load
				// and just before the move; the load table stays a heap.
				at := position(happened, "stage_finished:load")
				for _, statement := range step.sent {
					next := position(happened[at+1:], statement, "[dst]")
					if next < 0 {
						t.Fatalf("key %v: no %s on the target after position %d:\n%s", step.key, statement, at, strings.Join(happened, "\n"))
					}
					at += 1 + next
				}
				if move := position(happened[at+1:], "INSERT INTO", "[dst]", "[scoot_load_dst]"); move < 0 {
					t.Errorf("key %v: the move does not follow the index change:\n%s", step.key, strings.Join(happened, "\n"))
				}
				if on := position(happened, "CLUSTERED INDEX", "[scoot_load_dst]"); on >= 0 {
					t.Errorf("key %v: an index was built on the load table: %s", step.key, happened[on])
				}
			}
			// Nothing was discarded: every append added the three rows; a
			// group replace and a merge hold the extract's.
			wantRows := int64(12)
			if strategy != "append" {
				wantRows = 3
			}
			if n := rowsIn(t, f, "dst"); n != wantRows {
				t.Errorf("the target holds %d rows, want %d", n, wantRows)
			}
		})
	}
}

// A column added in place can be a key column of the index rebuilt in the
// same pipeline run: the column is added first.
func TestAnIndexOnAColumnAddedInPlace(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	monthly(f)
	first, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": indexedBy(appendPipeline(f, "src", "dst"), "Month_Start")}))
	succeeded(t, first, err)

	f.Exec("ALTER TABLE " + f.Table("src") + " ADD batch int NULL")
	dir := projectOf(t, f, map[string]string{"dst": indexedBy(appendPipeline(f, "src", "dst"), "batch", "Month_Start")})
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := indexChanges(planned(t, plan, "dst")), []string{"column_added batch", "clustered_index_changed [Month_Start] -> [batch, Month_Start]"}; !reflect.DeepEqual(got, want) {
		t.Errorf("changes %v, want %v", got, want)
	}
	second, _, err := runIn(t, f, dir)
	succeeded(t, second, err)
	if got, want := clusteredOn(t, f, "dst"), "scoot_clustered: batch, Month_Start"+asScootWrites; got != want {
		t.Errorf("the target's index is %s, want %s", got, want)
	}
	if got, want := definitionChange(t, f, second.RunID, "dst"),
		"added column batch int; changed the clustered index from Month_Start to batch, Month_Start"; got != want {
		t.Errorf("recorded %q, want %q", got, want)
	}
	if n := rowsIn(t, f, "dst"); n != 6 {
		t.Errorf("the target holds %d rows, want 6", n)
	}
}

// Section 5 "Clustered index": a listed column that is missing, is a max
// type, or a key over 900 bytes is refused with invalid_clustered_index, in
// plan and in run, before a target exists.
func TestAClusteredIndexThatCannotBeBuiltBlocksInPlanAndFailsInRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, Body nvarchar(max) NULL, wide nvarchar(449) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', N'b')")
	for name, c := range map[string]struct {
		key  []string
		says []string
	}{
		"missing":  {[]string{"id", "nope"}, []string{"nope", "not in the extract"}},
		"max_type": {[]string{"body"}, []string{"Body (nvarchar(max))", "max type"}},
		// 898 bytes and 4 are 902.
		"too_wide": {[]string{"wide", "id"}, []string{"902 bytes", "wide (nvarchar(449), 898 bytes)", "id (int, 4 bytes)"}},
	} {
		dir := projectOf(t, f, map[string]string{name: indexedBy(fullPipeline(f, "src", name), c.key...)})
		blocksAndFails(t, f, dir, name, engine.BlockInvalidClusteredIndex, c.says...)
		if exists(t, f, name) || exists(t, f, "scoot_load_"+name) {
			t.Errorf("%s: a table was made", name)
		}
	}
	// A key of exactly 900 bytes is built.
	dir := projectOf(t, f, map[string]string{"fits": indexedBy(fullPipeline(f, "src", "fits"), "wide")})
	f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN wide nvarchar(450) NULL")
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)
	if got, want := clusteredOn(t, f, "fits"), "scoot_clustered: wide"+asScootWrites; got != want {
		t.Errorf("the target's index is %s, want %s", got, want)
	}
}

// A full refresh of an append pipeline takes the swap full takes, its
// clustered index included: a changed index replaces the table, an
// unchanged one is switched into with the index it has. A protected
// pipeline is skipped, its index as it was.
func TestAFullRefreshTakesTheClusteredIndexIntoAccount(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	monthly(f)
	project := func(protected bool, key ...string) string {
		p := appendPipeline(f, "src", "dst")
		if protected {
			p += "protected: true\n"
		}
		return projectOf(t, f, map[string]string{"dst": indexedBy(p, key...)})
	}
	first, _, err := runIn(t, f, project(false, "month_start"))
	succeeded(t, first, err)
	first, _, err = runIn(t, f, project(false, "month_start"))
	succeeded(t, first, err)
	id := objectID(t, f, "dst")

	// Protected: skipped, whatever the index change.
	dir := project(true, "region")
	p := planned(t, planRefresh(t, f, dir), "dst")
	if p.Outcome != engine.PlanSkipped || p.Skip == nil || p.Skip.Code != engine.SkipProtected {
		t.Errorf("protected: the plan %+v", p)
	}
	result, _, err := refresh(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(result); got != "dst:skipped" {
		t.Errorf("protected: %s", got)
	}
	if got := clusteredOn(t, f, "dst"); got != "scoot_clustered: Month_Start"+asScootWrites {
		t.Errorf("protected: the index is %s", got)
	}

	// The index unchanged: the table keeps its identity and its index.
	dir = project(false, "month_start")
	p = planned(t, planRefresh(t, f, dir), "dst")
	if p.Action == nil || *p.Action != engine.ActionDiscardAndReload || p.GrantsLost || len(p.DefinitionChanges) != 0 {
		t.Errorf("unchanged: the plan %+v", p)
	}
	result, _, err = refresh(t, f, dir)
	succeeded(t, result, err)
	if objectID(t, f, "dst") != id || clusteredOn(t, f, "dst") != "scoot_clustered: Month_Start"+asScootWrites || rowsIn(t, f, "dst") != 3 {
		t.Errorf("unchanged: object id %d (was %d), index %s, %d rows", objectID(t, f, "dst"), id, clusteredOn(t, f, "dst"), rowsIn(t, f, "dst"))
	}

	// The index changed: the table is replaced with the declared index.
	dir = project(false, "region")
	p = planned(t, planRefresh(t, f, dir), "dst")
	if p.Action == nil || *p.Action != engine.ActionDiscardAndReload || !p.GrantsLost ||
		!reflect.DeepEqual(indexChanges(p), []string{"clustered_index_changed [Month_Start] -> [Region]"}) {
		t.Errorf("changed: the plan: action %v, grants lost %v, changes %v", p.Action, p.GrantsLost, indexChanges(p))
	}
	result, _, err = refresh(t, f, dir)
	succeeded(t, result, err)
	if got := clusteredOn(t, f, "dst"); got != "scoot_clustered: Region"+asScootWrites {
		t.Errorf("changed: the index is %s", got)
	}
	if objectID(t, f, "dst") == id || rowsIn(t, f, "dst") != 3 {
		t.Errorf("changed: the table was not replaced, or holds %d rows", rowsIn(t, f, "dst"))
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there")
	}
}
