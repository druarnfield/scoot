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

// A key that does not name one row of the extract fails the pipeline run
// before its target is touched, on a first run as on a later one: a NULL in
// it before anything is sent, and one key on two rows, which the server finds
// in the load table, because only it compares as the target does (#286,
// section 3).
func TestAKeyThatDoesNotNameOneRowFailsThePipelineRun(t *testing.T) {
	t.Parallel()
	const fine = "(N'a1', 1, 10), (N'a1', 2, 20), (N'b1', 1, 30)"
	for name, c := range map[string]struct {
		rows string
		says []string
		// sent says the extract reached the load table.
		sent bool
	}{
		"a NULL": {"(N'a1', 1, 11), (N'b1', NULL, 31), (NULL, NULL, 41)",
			[]string{"column code is part of the key, and 1 row holds NULL", "column line is part of the key, and 2 rows hold NULL"}, false},
		"one key twice": {"(N'a1', 1, 11), (N'b1', 1, 31), (N'b1', 1, 32), (N'b1', 1, 33), (N'c1', 1, 41), (N'c1', 1, 41), (N'c1', 2, 42)",
			[]string{"2 keys on more than one row", "code 'b1', line 1 (3 rows)", "code 'c1', line 1 (2 rows)"}, true},
		"one key to the target's collation": {"(N'a1', 1, 11), (N'A1', 1, 12), (N'b1', 1, 31)",
			[]string{"1 key on more than one row", ", line 1 (2 rows)", "as the target compares"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) COLLATE Latin1_General_BIN2 NULL, line int NULL, amount int NOT NULL)")
			source := func(rows string) {
				f.Exec("DELETE FROM " + f.Table("src") + "; INSERT INTO " + f.Table("src") + " VALUES " + rows)
			}
			dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "code", "line")})
			fails := func(when string) {
				t.Helper()
				result, _, err := runIn(t, f, dir)
				p := failedPipeline(t, result, err, engine.FailCheckFailed)
				for _, says := range c.says {
					if !strings.Contains(p.Error.Message, says) {
						t.Errorf("%s: the message does not say %q: %s", when, says, p.Error.Message)
					}
				}
				if (p.CheckMS != nil) != c.sent || p.LoadMS != nil || p.ApplyMS != nil || p.RowsInserted != nil {
					t.Errorf("%s: the pipeline run got further, or less far, than it should: %+v", when, p)
				}
				if exists(t, f, "scoot_load_dst") {
					t.Errorf("%s: the load table is still there", when)
				}
			}
			source(c.rows)
			fails("a first run")
			if exists(t, f, "dst") {
				t.Error("the failed first run made the target")
			}
			source(fine)
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			source(c.rows)
			fails("a later run")
			var got []string
			for _, r := range f.Query("SELECT CONCAT(code, N' ', line, N' ', amount) AS r FROM " + f.Table("dst") + " ORDER BY r") {
				got = append(got, mssql.String(r[0]))
			}
			if want := []string{"a1 1 10", "a1 2 20", "b1 1 30"}; !reflect.DeepEqual(got, want) {
				t.Errorf("the target holds %q, want it as it was, %q", got, want)
			}
			// A full refresh is held to the rule too.
			result, _, err := refresh(t, f, dir)
			failedPipeline(t, result, err, engine.FailCheckFailed)
			if n := rowsIn(t, f, "dst"); n != 3 {
				t.Errorf("after the failed full refresh the target holds %d rows, want 3", n)
			}
		})
	}
}

// The error for one key on several rows shows up to five of the keys, each
// value as its type prints it.
func TestTheKeysOnMoreThanOneRowAreShownByTheirTypes(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (at datetime2(3) NOT NULL, hash binary(2) NOT NULL, price money NOT NULL, ratio float NOT NULL, n int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " SELECT '2026-12-03T08:15:00.123', 0x01FF, 1.2345, 0.5, v.n FROM (VALUES (1), (2), (3), (4), (5), (6), (7)) AS v(n) CROSS JOIN (VALUES (1), (2)) AS twice(x)")
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "n", "at", "hash", "price", "ratio")})
	result, _, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	for n := 1; n <= 7; n++ {
		says := fmt.Sprintf("n %d, at 2026-12-03 08:15:00.123, hash 0x01FF, price 1.2345, ratio 5.0000000000000000e-001", n)
		if strings.Contains(p.Error.Message, says) != (n <= 5) {
			t.Errorf("the message should show the keys 1 to 5 and no other, and for %q does not: %s", says, p.Error.Message)
		}
	}
	for _, says := range []string{"7 keys on more than one row", "…"} {
		if !strings.Contains(p.Error.Message, says) {
			t.Errorf("the message does not say %q: %s", says, p.Error.Message)
		}
	}
}

// A merge from an Oracle table and from an Oracle query: the rows whose keys
// the target holds are replaced, and the others added.
func TestAMergeLoadsFromAnOracleTableAndAnOracleQuery(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("ORDER_LINES", "order_id NUMBER(10) NOT NULL, line NUMBER(4) NOT NULL, status VARCHAR2(20 CHAR)")
	insert := func(rows ...string) {
		for _, row := range rows {
			o.Exec("INSERT INTO " + table + " VALUES " + row)
		}
	}
	insert("(1, 1, 'open')", "(1, 2, 'open')", "(2, 1, 'open')")
	const strategy = "strategy: merge\nkey: [line, order_id]\n"
	query := "SELECT CAST(order_id AS NUMBER(10)) AS order_id, CAST(line AS NUMBER(4)) AS line, status FROM " + table
	dir, vars := oracleProject(t, f, o, map[string]string{
		"from_table": "source: ora\ntable: " + table + "\ntarget: " + f.Table("from_table") + "\n" + strategy,
		"from_query": strings.Replace(queryPipeline(f, query, "from_query", strategy), "source: src", "source: ora", 1),
	})
	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)

	o.Exec("DELETE FROM " + table)
	insert("(1, 1, 'open')", "(1, 2, 'paid')", "(3, 1, 'Zoë')")
	plan, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	result, err = oracleRun(t, vars, dir)
	everySucceeded(t, result, err)
	want := []string{"1 1 open", "1 2 paid", "2 1 open", "3 1 Zoë"}
	for _, p := range result.Pipelines {
		if e := planned(t, plan, p.Pipeline); e.Action == nil || *e.Action != engine.ActionMerge || !reflect.DeepEqual(e.Key, []string{"LINE", "ORDER_ID"}) {
			t.Errorf("%s: the plan: %+v (block %+v)", p.Pipeline, e, e.Block)
		}
		if got := summary(p); got != "3 3 2 null" {
			t.Errorf("%s: change summary = %s, want 3 3 2 null", p.Pipeline, got)
		}
		var got []string
		for _, r := range f.Query("SELECT CONCAT(ORDER_ID, N' ', LINE, N' ', STATUS) AS r FROM " + f.Table(p.Pipeline) + " ORDER BY ORDER_ID, LINE") {
			got = append(got, mssql.String(r[0]))
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s holds %q, want %q", p.Pipeline, got, want)
		}
	}
}

// A key column the extract lacks, or that lands as a max type, blocks in plan
// and fails in run, before anything is made.
func TestAKeyColumnThatIsMissingOrAMaxTypeIsRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (period int NOT NULL, body nvarchar(max) NULL)")
	for name, says := range map[string]string{"body": "body (nvarchar(max))", "month": "column month is not in the extract"} {
		dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "period", name)})
		plan, run := blockedAndFailed(t, f, dir, "dst", engine.BlockInvalidKey)
		if run != plan || !strings.Contains(run, says) {
			t.Errorf("a key with %s: run says %q and plan %q, want both to say %q", name, run, plan, says)
		}
		if exists(t, f, "dst") || exists(t, f, "scoot_load_dst") {
			t.Error("a blocked pipeline made a table")
		}
	}
}

// stopped plans and runs a one-pipeline project whose target is there and
// must be stopped before it reads a row, and returns the message, which the
// two must share.
func stopped(t *testing.T, f *testdb.Fixture, dir string, code engine.PipelineErrorCode) string {
	t.Helper()
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	block := blockedBy(t, plan, "dst", code).Block
	result, _, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, code)
	if p.Error.Message != block.Message {
		t.Errorf("run and plan say different things:\n run: %s\nplan: %s", p.Error.Message, block.Message)
	}
	if p.ExtractMS != nil || exists(t, f, "scoot_load_dst") {
		t.Errorf("a stopped pipeline read rows or made a load table: %+v", p)
	}
	return p.Error.Message
}

// A changed key stops plan and run and names both keys, since the rows held
// were matched by the other. The same columns in another order or case are
// the same key. A full refresh loads the target by the new key and records it
// (#286, section 3).
func TestAChangedKeyStopsThePipelineUntilAFullRefresh(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'north', 20)")
	with := func(key ...string) string {
		return projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", key...)})
	}
	first, _, err := runIn(t, f, with("period", "region"))
	succeeded(t, first, err)
	same, _, err := runIn(t, f, with("REGION", "Period"))
	if got := summary(succeeded(t, same, err)); got != "2 2 2 null" {
		t.Errorf("the key in another order and case: change summary %s, want 2 2 2 null", got)
	}

	dir := with("Period")
	run := stopped(t, f, dir, engine.BlockKeyChanged)
	for _, says := range []string{"the key of dst is Period,", "matched by region, period;", "--full-refresh", "2 rows"} {
		if !strings.Contains(run, says) {
			t.Errorf("the message does not say %q: %s", says, run)
		}
	}
	if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"1 north 10", "2 north 20"}) {
		t.Errorf("the target changed: %q", got)
	}
	result, sink, err := refresh(t, f, dir)
	succeeded(t, result, err)
	if msg := closing(t, sink); !strings.Contains(msg, "discarded the 2 rows") {
		t.Errorf("the full refresh's closing line: %s", msg)
	}
	if got := keyRecorded(t, f); got != `merge ["period"] null` {
		t.Errorf("after the full refresh the target's row holds %s", got)
	}
	next, _, err := runIn(t, f, dir)
	succeeded(t, next, err)
}

// The rules append has for an empty extract, an added column and an empty
// first run hold for merge.
func TestMergeKeepsTheRulesOfAppend(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "")
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "period")})
	first, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, first, err)); got != "0 0 0 null" || !exists(t, f, "dst") {
		t.Errorf("an empty first run: change summary %s, want zeros and an empty target", got)
	}
	if msg := closing(t, sink); !strings.Contains(msg, "created "+testdb.Database()+"."+f.Table("dst")+" empty") {
		t.Errorf("an empty first run's closing line: %s", msg)
	}
	restate(f, "(1, N'north', 10), (2, N'north', 20)")
	second, _, err := runIn(t, f, dir)
	succeeded(t, second, err)
	before := objectID(t, f, "dst")

	// An empty extract changes nothing, and an added column waits for rows.
	restate(f, "")
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD booked_by nvarchar(20) NULL")
	empty, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, empty, err)); got != "0 0 0 null" {
		t.Errorf("an empty extract: change summary %s, want zeros", got)
	}
	if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"1 north 10", "2 north 20"}) || len(columnsOf(t, f, "dst")) != 3 {
		t.Errorf("an empty extract changed the target: %q, %q", got, columnsOf(t, f, "dst"))
	}
	if msg := closing(t, sink); !strings.Contains(msg, "the extract is empty") || !strings.Contains(msg, "unchanged") {
		t.Errorf("an empty extract's closing line: %s", msg)
	}
	if got := mssql.String(one(t, f, "SELECT last_success_run_id FROM _scoot.targets WHERE project = N'"+f.Project+"'")); got != empty.RunID {
		t.Errorf("the target's last success is %s, want the run with the empty extract, %s", got, empty.RunID)
	}

	// With rows the column is added in place: the rows left alone hold NULL.
	restate(f, "(2, N'south', 21), (3, N'south', 30)")
	f.Exec("UPDATE " + f.Table("src") + " SET booked_by = N'kim'")
	added, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, added, err)); got != "2 2 1 null" {
		t.Errorf("a run that adds a column: change summary %s, want 2 2 1 null", got)
	}
	var rows []string
	for _, r := range f.Query("SELECT CONCAT(period, N' ', amount, N' ', ISNULL(booked_by, N'NULL')) AS r FROM " + f.Table("dst") + " ORDER BY period") {
		rows = append(rows, mssql.String(r[0]))
	}
	if want := []string{"1 10 NULL", "2 21 kim", "3 30 kim"}; !reflect.DeepEqual(rows, want) {
		t.Errorf("the target holds %q, want %q", rows, want)
	}
	if objectID(t, f, "dst") != before {
		t.Error("the target was replaced")
	}
	msg := closing(t, sink)
	for _, says := range []string{"replaced 1 row, added 1", "added column booked_by nvarchar(20)"} {
		if !strings.Contains(msg, says) {
			t.Errorf("the closing line does not say %q: %s", says, msg)
		}
	}

	// Any other change of the definition needs a full refresh.
	f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN region nvarchar(30) NULL")
	if run := stopped(t, f, dir, engine.BlockDefinitionChangeNeedsFullRefresh); !strings.Contains(run, "--full-refresh") {
		t.Errorf("a changed type: %s", run)
	}
}
