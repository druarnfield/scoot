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

func groupReplacePipeline(f *testdb.Fixture, table, target string, groupBy ...string) string {
	return fmt.Sprintf("source: src\ntable: %s\ntarget: %s\nstrategy: group_replace\ngroup_by: [%s]\n",
		f.Table(table), f.Table(target), strings.Join(groupBy, ", "))
}

// sales makes the source table of the group replace tests: a period, a
// nullable region, and an amount.
func sales(f *testdb.Fixture, rows string) {
	f.Exec("CREATE TABLE " + f.Table("src") + " (period int NULL, region nvarchar(8) NULL, amount int NOT NULL)")
	restate(f, rows)
}

// restate makes the source hold exactly these rows.
func restate(f *testdb.Fixture, rows string) {
	f.Exec("DELETE FROM " + f.Table("src"))
	if rows != "" {
		f.Exec("INSERT INTO " + f.Table("src") + " (period, region, amount) VALUES " + rows)
	}
}

// held is every row of a sales target, as "period region amount", in order.
func held(f *testdb.Fixture, table string) []string {
	rows := f.Query("SELECT ISNULL(CAST(period AS nvarchar(10)), N'NULL') + N' ' + ISNULL(region, N'NULL') + N' ' + CAST(amount AS nvarchar(10)) AS r FROM " +
		f.Table(table) + " ORDER BY period, region, amount")
	out := []string{}
	for _, r := range rows {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

// A later run of a group replace pipeline replaces the rows of every group
// present in the extract and leaves the other groups alone. A NULL in a
// grouping column is a group that matches itself.
func TestAGroupReplaceRunReplacesTheGroupsPresentInTheExtract(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (1, N'south', 11), (2, N'north', 20), (2, NULL, 21), (2, NULL, 22), (NULL, NULL, 30), (3, N'east', 40)")
	dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "period", "region")})
	first, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, first, err)); got != "7 7 0 6" {
		t.Errorf("the first run's change summary = %s, want 7 rows in 6 groups", got)
	}
	objectID := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')"))

	// Three groups are restated, two of them with a NULL; one is new; the
	// groups (1, south), (2, north) and (3, east) are absent.
	restate(f, "(1, N'north', 100), (1, N'north', 101), (2, NULL, 210), (NULL, NULL, 300), (4, N'west', 400)")
	second, sink, err := runIn(t, f, dir)
	p := succeeded(t, second, err)

	// 5 extracted and inserted; 4 rows removed from the three groups the
	// target held; 4 groups present in the extract.
	if got := summary(p); got != "5 5 4 4" {
		t.Errorf("change summary = %s, want 5 5 4 4", got)
	}
	got, discarded, change := changeRecord(t, f, second.RunID, "dst")
	if got != "5 5 4 4" || discarded || !mssql.Null(change) {
		t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, discarded, change)
	}
	want := []string{
		"NULL NULL 300",
		"1 north 100", "1 north 101", "1 south 11",
		"2 NULL 210", "2 north 20",
		"3 east 40", "4 west 400",
	}
	if got := held(f, "dst"); !reflect.DeepEqual(got, want) {
		t.Errorf("the target holds\n %q, want\n %q", got, want)
	}
	if now := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')")); now != objectID {
		t.Errorf("the target was replaced: object id %d, was %d", now, objectID)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there")
	}
	msg := closing(t, sink)
	for _, text := range []string{"replaced 4 groups", "deleted 4 rows", "inserted 5 rows", testdb.Database() + "." + f.Table("dst")} {
		if !strings.Contains(msg, text) {
			t.Errorf("the closing line does not say %q: %s", text, msg)
		}
	}

	// The same extract again leaves the target identical.
	third, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, third, err)); got != "5 5 5 4" {
		t.Errorf("the re-run's change summary = %s, want 5 5 5 4", got)
	}
	if got := held(f, "dst"); !reflect.DeepEqual(got, want) {
		t.Errorf("after the re-run the target holds\n %q, want\n %q", got, want)
	}
}

// groupByRecorded is a JSON list of grouping columns as a state table holds
// it.
func groupByRecorded(t *testing.T, f *testdb.Fixture, tsql string) string {
	t.Helper()
	v := one(t, f, tsql)
	if mssql.Null(v) {
		return "NULL"
	}
	return mssql.String(v)
}

// A grouping column matches an extract column ignoring case, and plan and
// the state schema use the extract's spelling, not the file's. Plan shows a
// later run as replace_groups.
func TestGroupingColumnsMatchIgnoringCaseAndAreShownInTheExtractsSpelling(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " ([Period Start] int NULL, Region nvarchar(8) NULL, amount int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'north', 10), (2, N'north', 20)")
	dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "REGION", "period start")})

	want := []string{"Region", "Period Start"}
	first, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, first, "dst"); p.Action == nil || *p.Action != engine.ActionCreateTable || !reflect.DeepEqual(p.GroupBy, want) {
		t.Errorf("the plan of the first run: action %v, group_by %q (block %+v)", p.Action, p.GroupBy, p.Block)
	}
	run, _, err := runIn(t, f, dir)
	succeeded(t, run, err)
	const spelled = `["Region","Period Start"]`
	if got := groupByRecorded(t, f, "SELECT group_by FROM _scoot.pipeline_runs WHERE run_id = N'"+run.RunID+"'"); got != spelled {
		t.Errorf("pipeline_runs.group_by = %s, want %s", got, spelled)
	}
	if got := groupByRecorded(t, f, "SELECT group_by FROM _scoot.targets WHERE project = N'"+f.Project+"'"); got != spelled {
		t.Errorf("targets.group_by = %s, want %s", got, spelled)
	}

	later, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, later, "dst")
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionReplaceGroups || p.FirstRun ||
		!reflect.DeepEqual(p.GroupBy, want) || p.TargetRows == nil || *p.TargetRows != 2 {
		t.Errorf("the plan of a later run: %+v (block %+v)", p, p.Block)
	}
	// The group match finds the columns under the file's spelling.
	f.Exec("UPDATE " + f.Table("src") + " SET amount = amount + 1 WHERE [Period Start] = 2")
	second, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, second, err)); got != "2 2 2 2" {
		t.Errorf("the second run's change summary = %s, want 2 2 2 2", got)
	}
	if got := groupByRecorded(t, f, "SELECT group_by FROM _scoot.pipeline_runs WHERE run_id = N'"+second.RunID+"'"); got != spelled {
		t.Errorf("the later run's pipeline_runs.group_by = %s, want %s", got, spelled)
	}
}

// A grouping column missing from the extract, or one that lands as a max
// type, is refused on a first run as on any other: plan blocks and run
// fails with invalid_group_by, naming the column, and nothing is created.
func TestAGroupingColumnMissingOrOfAMaxTypeIsRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (period int NULL, Body nvarchar(max) NULL, amount int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', 10), (2, N'b', 20)")
	source := "source: src\ntable: " + f.Table("src") + "\nstrategy: group_replace\n"
	dir := projectOf(t, f, map[string]string{
		"fine":    source + "target: " + f.Table("fine") + "\ngroup_by: [period]\n",
		"max":     source + "target: " + f.Table("max") + "\ngroup_by: [period, body]\n",
		"missing": source + "target: " + f.Table("missing") + "\ngroup_by: [Month, period]\n",
	})
	check := func(when string, names map[string]string) {
		t.Helper()
		planResult, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		ran, _, err := runIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ran.Pipelines {
			column, refused := names[p.Pipeline]
			if !refused {
				if p.Outcome == nil || *p.Outcome != engine.OutcomeSucceeded {
					t.Errorf("%s: %s did not succeed: %+v", when, p.Pipeline, p.Error)
				}
				continue
			}
			blocked := blockedBy(t, planResult, p.Pipeline, engine.BlockInvalidGroupBy)
			if p.Error == nil || p.Error.Code != engine.BlockInvalidGroupBy {
				t.Errorf("%s: %s failed with %+v, want invalid_group_by", when, p.Pipeline, p.Error)
				continue
			}
			if p.Error.Message != blocked.Block.Message || !strings.Contains(p.Error.Message, column) {
				t.Errorf("%s: %s: run says %q, plan %q; want both to name %s", when, p.Pipeline, p.Error.Message, blocked.Block.Message, column)
			}
			if p.ExtractMS != nil {
				t.Errorf("%s: %s read its source", when, p.Pipeline)
			}
		}
	}
	check("a first run", map[string]string{"max": "Body", "missing": "Month"})
	for _, table := range []string{"max", "missing", "scoot_load_max", "scoot_load_missing"} {
		if exists(t, f, table) {
			t.Errorf("%s was created for a refused pipeline", table)
		}
	}

	// On a later run too: the grouping column of a managed target leaves the
	// extract.
	f.Exec("ALTER TABLE " + f.Table("src") + " DROP COLUMN period")
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD other int NULL")
	check("a later run", map[string]string{"fine": "period", "max": "Body", "missing": "Month"})
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("fine"))); n != 2 {
		t.Errorf("%d rows in the target of the refused later run, want the 2 of the first run", n)
	}
}

// A pipeline whose strategy differs from that of its target's last
// successful pipeline run, or whose grouping columns differ as sets, is
// stopped before it touches the target; plan blocks with the same code.
// Re-ordering or re-casing group_by is no change.
func TestAChangedStrategyOrGroupingColumnsStopsThePipeline(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, before, after string
		code                engine.PipelineErrorCode
	}{
		{"append to group replace", "strategy: append\n", "strategy: group_replace\ngroup_by: [period]\n", engine.BlockStrategyChanged},
		{"group replace to append", "strategy: group_replace\ngroup_by: [period]\n", "strategy: append\n", engine.BlockStrategyChanged},
		{"full to group replace", "strategy: full\n", "strategy: group_replace\ngroup_by: [period]\n", engine.BlockStrategyChanged},
		{"group replace to full", "strategy: group_replace\ngroup_by: [period]\n", "strategy: full\n", engine.BlockStrategyChanged},
		{"another grouping column", "strategy: group_replace\ngroup_by: [period]\n", "strategy: group_replace\ngroup_by: [period, region]\n", engine.BlockGroupByChanged},
		{"group replace to merge", "strategy: group_replace\ngroup_by: [period]\n", "strategy: merge\nkey: [amount]\n", engine.BlockStrategyChanged},
		{"merge to full", "strategy: merge\nkey: [amount]\n", "strategy: full\n", engine.BlockStrategyChanged},
		{"re-ordered and re-cased", "strategy: group_replace\ngroup_by: [period, region]\n", "strategy: group_replace\ngroup_by: [REGION, Period]\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "(1, N'north', 10), (2, N'north', 20), (2, N'south', 21)")
			head := "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("dst") + "\n"
			first, _, err := runIn(t, f, projectOf(t, f, map[string]string{"dst": head + c.before}))
			succeeded(t, first, err)

			dir := projectOf(t, f, map[string]string{"dst": head + c.after})
			planResult, err := planIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			result, _, err := runIn(t, f, dir)
			if c.code == "" {
				if p := planned(t, planResult, "dst"); p.Action == nil || *p.Action != engine.ActionReplaceGroups {
					t.Errorf("the plan: %+v (block %+v)", p, p.Block)
				}
				if got := summary(succeeded(t, result, err)); got != "3 3 3 3" {
					t.Errorf("change summary = %s, want 3 3 3 3", got)
				}
				return
			}
			blocked := blockedBy(t, planResult, "dst", c.code)
			p := failedPipeline(t, result, err, c.code)
			if p.Error.Message != blocked.Block.Message {
				t.Errorf("run and plan say different things:\n run: %s\nplan: %s", p.Error.Message, blocked.Block.Message)
			}
			for _, text := range []string{"--full-refresh", "3 rows", f.Table("dst")} {
				if !strings.Contains(p.Error.Message, text) {
					t.Errorf("the message does not say %q: %s", text, p.Error.Message)
				}
			}
			if p.ExtractMS != nil || exists(t, f, "scoot_load_dst") {
				t.Errorf("a stopped pipeline read rows or made a load table: %+v", p)
			}
			if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"1 north 10", "2 north 20", "2 south 21"}) {
				t.Errorf("the target changed: %q", got)
			}
			// The record still says what the last successful run was.
			if got := mssql.String(one(t, f, "SELECT last_success_run_id FROM _scoot.targets WHERE project = N'"+f.Project+"'")); got != first.RunID {
				t.Errorf("targets.last_success_run_id = %s, want the first run %s", got, first.RunID)
			}
		})
	}
}

// The rules append has for an added column, a blocked definition change, an
// empty extract and an empty first run hold for group replace.
func TestGroupReplaceKeepsTheRulesOfAppend(t *testing.T) {
	t.Parallel()
	t.Run("an empty first run creates the empty target with no groups", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		sales(f, "")
		dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "period")})
		first, sink, err := runIn(t, f, dir)
		if got := summary(succeeded(t, first, err)); got != "0 0 0 0" {
			t.Errorf("change summary = %s, want zeros with groups_replaced 0", got)
		}
		if got, discarded, change := changeRecord(t, f, first.RunID, "dst"); got != "0 0 0 0" || discarded || !mssql.Null(change) {
			t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, discarded, change)
		}
		if !exists(t, f, "dst") || exists(t, f, "scoot_load_dst") {
			t.Error("the empty target was not created, or its load table was left")
		}
		if msg := closing(t, sink); !strings.Contains(msg, "created "+testdb.Database()+"."+f.Table("dst")+" empty") {
			t.Errorf("the closing line does not say the target was created empty: %s", msg)
		}
		// Managed from then on.
		restate(f, "(1, N'north', 10)")
		second, _, err := runIn(t, f, dir)
		if got := summary(succeeded(t, second, err)); got != "1 1 0 1" {
			t.Errorf("the second run's change summary = %s, want 1 1 0 1", got)
		}
	})
	t.Run("an empty extract changes nothing of a managed target", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		sales(f, "(1, N'north', 10), (2, N'north', 20)")
		dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "period")})
		first, _, err := runIn(t, f, dir)
		succeeded(t, first, err)
		restate(f, "")
		f.Exec("ALTER TABLE " + f.Table("src") + " ADD extra int NULL")
		second, sink, err := runIn(t, f, dir)
		if got := summary(succeeded(t, second, err)); got != "0 0 0 0" {
			t.Errorf("change summary = %s, want zeros", got)
		}
		if got, discarded, change := changeRecord(t, f, second.RunID, "dst"); got != "0 0 0 0" || discarded || !mssql.Null(change) {
			t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, discarded, change)
		}
		if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"1 north 10", "2 north 20"}) {
			t.Errorf("the target holds %q", got)
		}
		if got := columnsOf(t, f, "dst"); len(got) != 3 {
			t.Errorf("the target's columns changed: %q", got)
		}
		if exists(t, f, "scoot_load_dst") {
			t.Error("a load table was left behind")
		}
		if msg := closing(t, sink); !strings.Contains(msg, "empty") || !strings.Contains(msg, "unchanged") {
			t.Errorf("the closing line does not say the extract was empty and the target unchanged: %s", msg)
		}
	})
	t.Run("a column added at the source is added in place", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		sales(f, "(1, N'north', 10), (2, N'north', 20)")
		dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "period")})
		first, _, err := runIn(t, f, dir)
		succeeded(t, first, err)
		objectID := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')"))

		f.Exec("ALTER TABLE " + f.Table("src") + " ADD booked_by nvarchar(20) NULL")
		restate(f, "(2, N'north', 21)")
		f.Exec("UPDATE " + f.Table("src") + " SET booked_by = N'kim'")
		planResult, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		p := planned(t, planResult, "dst")
		if p.Action == nil || *p.Action != engine.ActionReplaceGroups || !reflect.DeepEqual(changesOf(p), []string{"column_added booked_by"}) {
			t.Fatalf("the plan: %+v (block %+v)", p, p.Block)
		}
		second, sink, err := runIn(t, f, dir)
		if got := summary(succeeded(t, second, err)); got != "1 1 1 1" {
			t.Errorf("change summary = %s, want 1 1 1 1", got)
		}
		want := []string{"period int null", "region nvarchar(8) null", "amount int null", "booked_by nvarchar(20) null"}
		if got := columnsOf(t, f, "dst"); !reflect.DeepEqual(got, want) {
			t.Errorf("the target's columns:\n got %q\nwant %q", got, want)
		}
		if now := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')")); now != objectID {
			t.Errorf("the target was replaced: object id %d, was %d", now, objectID)
		}
		rows := f.Query("SELECT CAST(period AS nvarchar(10)) + N' ' + CAST(amount AS nvarchar(10)) + N' ' + ISNULL(booked_by, N'NULL') FROM " + f.Table("dst") + " ORDER BY period")
		var got []string
		for _, r := range rows {
			got = append(got, mssql.String(r[0]))
		}
		if !reflect.DeepEqual(got, []string{"1 10 NULL", "2 21 kim"}) {
			t.Errorf("the target holds %q", got)
		}
		if _, _, change := changeRecord(t, f, second.RunID, "dst"); mssql.Null(change) || !strings.Contains(mssql.String(change), "booked_by") {
			t.Errorf("definition_change = %v", change)
		}
		if msg := closing(t, sink); !strings.Contains(msg, "replaced 1 group") || !strings.Contains(msg, "booked_by") {
			t.Errorf("the closing line does not say what was replaced and added: %s", msg)
		}
	})
	t.Run("any other definition change needs a full refresh", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		sales(f, "(1, N'north', 10), (2, N'north', 20)")
		dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "period")})
		first, _, err := runIn(t, f, dir)
		succeeded(t, first, err)
		f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN region nvarchar(30) NULL")

		planResult, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		blocked := blockedBy(t, planResult, "dst", engine.BlockDefinitionChangeNeedsFullRefresh)
		result, _, err := runIn(t, f, dir)
		p := failedPipeline(t, result, err, engine.BlockDefinitionChangeNeedsFullRefresh)
		if p.Error.Message != blocked.Block.Message || !strings.Contains(p.Error.Message, "nvarchar(30)") || !strings.Contains(p.Error.Message, "--full-refresh") {
			t.Errorf("run says %q, plan %q", p.Error.Message, blocked.Block.Message)
		}
		if p.ExtractMS != nil || exists(t, f, "scoot_load_dst") {
			t.Errorf("a blocked pipeline read rows or made a load table: %+v", p)
		}
		if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"1 north 10", "2 north 20"}) {
			t.Errorf("the target changed: %q", got)
		}
	})
}

// A failure inside the control transaction leaves a group replace target as
// it was: the rows deleted from the replaced groups come back.
func TestAFailureInsideTheControlTransactionLeavesAGroupReplaceTargetAsItWas(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20)")
	dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "period")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	// The delete of group 1 goes through; a constraint put on the target by
	// hand then refuses a row of the insert.
	f.Exec("ALTER TABLE " + f.Table("dst") + " ADD CONSTRAINT ck_small CHECK (amount < 1000)")
	restate(f, "(1, N'north', 11), (1, N'south', 5000)")
	result, _, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailApplyFailed)
	if p.Error.SQLErrorNumber == nil || *p.Error.SQLErrorNumber != 547 {
		t.Errorf("sql_error_number = %v, want 547 (%s)", p.Error.SQLErrorNumber, p.Error.Message)
	}
	if p.RowsDeleted != nil || p.GroupsReplaced != nil || p.RowsInserted != nil {
		t.Errorf("a failed pipeline run has a change summary: %s", summary(p))
	}
	if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"1 north 10", "2 north 20"}) {
		t.Errorf("the target holds %q, want the rows of the first run", got)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table was left behind")
	}
}

// A float or real grouping column is allowed and matched exactly as stored.
func TestAFloatOrRealGroupingColumnIsAllowed(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (rate float NULL, weight real NULL, amount int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (0.1, 1.5, 10), (0.1, 1.5, 11), (0.30000000000000004, 2.5, 20), (NULL, 2.5, 30)")
	dir := projectOf(t, f, map[string]string{"dst": groupReplacePipeline(f, "src", "dst", "rate", "weight")})
	planResult, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, planResult, "dst"); p.Block != nil || p.Action == nil || *p.Action != engine.ActionCreateTable {
		t.Fatalf("the plan: %+v (block %+v)", p, p.Block)
	}
	first, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, first, err)); got != "4 4 0 3" {
		t.Errorf("the first run's change summary = %s, want 4 4 0 3", got)
	}
	// 0.3 is not the 0.30000000000000004 the target holds: that group stays.
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE amount IN (11, 20)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (0.3, 2.5, 21)")
	second, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, second, err)); got != "3 3 3 3" {
		t.Errorf("the second run's change summary = %s, want 3 3 3 3", got)
	}
	rows := f.Query("SELECT amount FROM " + f.Table("dst") + " ORDER BY amount")
	var got []int64
	for _, r := range rows {
		got = append(got, mssql.Int(r[0]))
	}
	if want := []int64{10, 20, 21, 30}; !reflect.DeepEqual(got, want) {
		t.Errorf("the target holds amounts %v, want %v", got, want)
	}
}
