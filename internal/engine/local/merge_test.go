package local_test

import (
	"context"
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
	says(t, closing(t, sink), "created "+testdb.Database()+"."+f.Table("dst")+" with 4 rows")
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
	says(t, closing(t, sink), "replaced 3 rows, added 2", testdb.Database()+"."+f.Table("dst"))

	// The same extract again replaces every row by itself.
	third, sink, err := runIn(t, f, dir)
	if got := summary(succeeded(t, third, err)); got != "5 5 5 null" {
		t.Errorf("the re-run's change summary = %s, want 5 5 5 null", got)
	}
	if got := held(f, "dst"); !reflect.DeepEqual(got, want) {
		t.Errorf("after the re-run the target holds\n %q, want\n %q", got, want)
	}
	says(t, closing(t, sink), "replaced 5 rows, added 0")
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
				result, sink, err := runIn(t, f, dir)
				p := failedPipeline(t, result, err, engine.FailCheckFailed)
				says(t, p.Error.Message, c.says...)
				// The load table is dropped once, when the control transaction
				// has let go of the target's lock: a drop that could not be
				// made is a warning.
				for _, ev := range sink.list {
					if ev.Level == engine.LevelWarn {
						t.Errorf("%s: a warning: %s", when, ev.Message)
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

// mergeOf makes a source and a merge pipeline whose key is the given columns,
// written as a table writes them. The source's rows are set by the function
// it returns; each has the key's values and then an amount.
func mergeOf(t *testing.T, f *testdb.Fixture, columns string, key ...string) (dir string, source func(rows string)) {
	t.Helper()
	f.Exec("CREATE TABLE " + f.Table("src") + " (" + columns + ", amount int NOT NULL)")
	return projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", key...)}), func(rows string) {
		f.Exec("DELETE FROM " + f.Table("src") + "; INSERT INTO " + f.Table("src") + " VALUES " + rows)
	}
}

// amounts is every amount a target holds, in order.
func amounts(f *testdb.Fixture) string {
	var out []string
	for _, r := range f.Query("SELECT CAST(amount AS nvarchar(10)) FROM " + f.Table("dst") + " ORDER BY amount") {
		out = append(out, mssql.String(r[0]))
	}
	return strings.Join(out, " ")
}

// A key that is not the value the target holds and only compares as equal to
// it stops the merge before the target is touched: whatever the difference,
// one of two rows would be lost. The same value is replaced as ever, and two
// keys the target tells apart are two rows (#286, section 3, rule 4).
func TestAKeyEqualOnlyAsTheTargetComparesStopsTheMerge(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		// column is the type of the key column, and held and arrives its
		// value in the first extract and in the second.
		column, held, arrives string
		// says is the two keys as the error shows them; empty where the
		// second extract's row is another row.
		says []string
	}{
		"case":                      {"varchar(10) COLLATE Latin1_General_CI_AS", "'a1'", "'A1'", []string{"code 'A1'", "code 'a1'"}},
		"case, in nvarchar":         {"nvarchar(10)", "N'a1'", "N'A1'", []string{"code 'A1'", "code 'a1'"}},
		"case, in char":             {"char(4) COLLATE Latin1_General_CI_AS", "'a1'", "'A1'", []string{"code 'A1  '", "code 'a1  '"}},
		"an accent":                 {"varchar(10) COLLATE Latin1_General_CI_AI", "'cafe'", "'caf' + CHAR(233)", []string{"code 'café'", "code 'cafe'"}},
		"width":                     {"varchar(10) COLLATE Japanese_CI_AS", "N'ア'", "N'ｱ'", []string{"code 'ｱ'", "code 'ア'"}},
		"a space more":              {"varchar(10) COLLATE Latin1_General_CI_AS", "'a1'", "'a1 '", []string{"code 'a1 '", "code 'a1'"}},
		"a space less, in binary":   {"varchar(10) COLLATE Latin1_General_BIN2", "'a1 '", "'a1'", []string{"code 'a1'", "code 'a1 '"}},
		"zero bytes at the end":     {"varbinary(4)", "0x01", "0x0100", []string{"code 0x0100", "code 0x01"}},
		"a negative zero":           {"float", "0e0", "-1e0 * 0e0", []string{"code -0.0", "code 0.0"}},
		"case, to a case-sensitive": {"varchar(10) COLLATE Latin1_General_CS_AS", "'a1'", "'A1'", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			dir, source := mergeOf(t, f, "code "+c.column+" NOT NULL", "code")
			source("(" + c.held + ", 1)")
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			source("(" + c.held + ", 2)")
			same, _, err := runIn(t, f, dir)
			if got := summary(succeeded(t, same, err)); got != "1 1 1 null" {
				t.Errorf("the same key again: change summary %s, want 1 1 1 null", got)
			}

			source("(" + c.arrives + ", 3)")
			result, sink, err := runIn(t, f, dir)
			if c.says == nil {
				if got := summary(succeeded(t, result, err)); got != "1 1 0 null" || amounts(f) != "2 3" {
					t.Errorf("a key the target tells apart: change summary %s and amounts %s, want 1 1 0 null and 2 3", got, amounts(f))
				}
				return
			}
			p := failedPipeline(t, result, err, engine.FailCheckFailed)
			says(t, p.Error.Message, append(c.says, "1 key", "--full-refresh", "nothing was changed")...)
			if p.CheckMS == nil || p.LoadMS != nil || p.ApplyMS != nil || p.RowsInserted != nil {
				t.Errorf("the pipeline run got further, or less far, than it should: %+v", p)
			}
			if got := amounts(f); got != "2" {
				t.Errorf("the target holds the amounts %s, want the 2 it held", got)
			}
			if exists(t, f, "scoot_load_dst") {
				t.Error("the load table is still there")
			}
			for _, ev := range sink.list {
				if ev.Level == engine.LevelWarn {
					t.Errorf("a warning: %s", ev.Message)
				}
			}
			// The way out the error names.
			again, _, err := refresh(t, f, dir)
			succeeded(t, again, err)
			if got := amounts(f); got != "3" {
				t.Errorf("after the full refresh the target holds the amounts %s, want 3", got)
			}
		})
	}
}

// One column of a key that differs is enough, the error shows five of the
// keys at most, each with the one it would replace, and one such key stops
// the rows beside it too.
func TestTheErrorForAKeyOnlyEqualToTheTargetsShowsFiveOfThem(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir, source := mergeOf(t, f, "line int NOT NULL, code varchar(10) COLLATE Latin1_General_CI_AS NOT NULL, day date NOT NULL", "code", "line", "day")
	source("(1, 'a', '2026-12-03', 1), (2, 'a', '2026-12-03', 2), (3, 'a', '2026-12-03', 3), (4, 'a', '2026-12-03', 4), (5, 'a', '2026-12-03', 5), (6, 'a', '2026-12-03', 6), (7, 'a', '2026-12-03', 7)")
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	// One key: another row's is the same value, and one is new.
	source("(1, 'a', '2026-12-03', 11), (2, 'A', '2026-12-03', 12), (2, 'A', '2026-12-04', 13)")
	result, _, err := runIn(t, f, dir)
	message := failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message
	says(t, message, "1 key ", "code 'A', line 2, day 2026-12-03 would replace code 'a', line 2, day 2026-12-03")
	if strings.Contains(message, "line 1") || strings.Contains(message, "2026-12-04") || strings.Contains(message, "…") {
		t.Errorf("the message shows a key that is fine: %s", message)
	}

	source("(1, 'A', '2026-12-03', 11), (2, 'A', '2026-12-03', 12), (3, 'A', '2026-12-03', 13), (4, 'A', '2026-12-03', 14), (5, 'A', '2026-12-03', 15), (6, 'A', '2026-12-03', 16), (7, 'a', '2026-12-03', 17)")
	result, _, err = runIn(t, f, dir)
	message = failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message
	says(t, message, "6 keys ", "…")
	for line := 1; line <= 7; line++ {
		if shown := fmt.Sprintf("code 'A', line %d, day 2026-12-03 would replace", line); strings.Contains(message, shown) != (line <= 5) {
			t.Errorf("the message should show the lines 1 to 5 and no other, and for %d does not: %s", line, message)
		}
	}
	if got := amounts(f); got != "1 2 3 4 5 6 7" {
		t.Errorf("the target holds the amounts %s, want those it held", got)
	}

	// A full refresh skips a protected pipeline, so the error says what has
	// to go first.
	writePipeline(t, dir, "dst", mergePipeline(f, "src", "dst", "code", "line", "day")+"protected: true\n")
	result, _, err = runIn(t, f, dir)
	says(t, failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message, "dst is protected", "take protected out", "--full-refresh")
}

// The target is read for its keys under the lock wait: a pipeline run does not
// wait for ever for a session that is changing the target.
func TestAMergeWaitsForTheTargetsKeysNoLongerThanTheLockWait(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10)")
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "period", "region")}, "lock_wait_seconds: 1")
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	ctx := context.Background()
	other, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if is(ev, engine.EventStageFinished, "dst") && *ev.Stage == engine.StageCheck {
			if _, err := other.Exec(ctx, "UPDATE "+f.Table("dst")+" WITH (TABLOCKX) SET amount = 11"); err != nil {
				t.Error(err)
			}
		}
	})
	p := failedPipeline(t, result, err, engine.FailLockTimeout)
	says(t, p.Error.Message, "could not compare the keys", "lock_wait_seconds")
	if p.LoadMS != nil || p.ApplyMS != nil {
		t.Errorf("the pipeline run got further than it should: %+v", p)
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
		key := fmt.Sprintf("n %d, at 2026-12-03 08:15:00.123, hash 0x01FF, price 1.2345, ratio 5.0000000000000000e-001", n)
		if strings.Contains(p.Error.Message, key) != (n <= 5) {
			t.Errorf("the message should show the keys 1 to 5 and no other, and for %q does not: %s", key, p.Error.Message)
		}
	}
	says(t, p.Error.Message, "7 keys on more than one row", "…")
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
	for name, reason := range map[string]string{"body": "body (nvarchar(max))", "month": "column month is not in the extract"} {
		dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "period", name)})
		plan, run := blockedAndFailed(t, f, dir, "dst", engine.BlockInvalidKey)
		if run != plan || !strings.Contains(run, reason) {
			t.Errorf("a key with %s: run says %q and plan %q, want both to say %q", name, run, plan, reason)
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
	says(t, run, "the key of dst is Period,", "matched by region, period;", "--full-refresh", "2 rows")
	if got := held(f, "dst"); !reflect.DeepEqual(got, []string{"1 north 10", "2 north 20"}) {
		t.Errorf("the target changed: %q", got)
	}
	result, sink, err := refresh(t, f, dir)
	succeeded(t, result, err)
	says(t, closing(t, sink), "discarded the 2 rows")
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
	says(t, closing(t, sink), "created "+testdb.Database()+"."+f.Table("dst")+" empty")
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
	says(t, closing(t, sink), "the extract is empty", "unchanged")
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
	says(t, closing(t, sink), "replaced 1 row, added 1", "added column booked_by nvarchar(20)")

	// Any other change of the definition needs a full refresh.
	f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN region nvarchar(30) NULL")
	says(t, stopped(t, f, dir, engine.BlockDefinitionChangeNeedsFullRefresh), "--full-refresh")
}
