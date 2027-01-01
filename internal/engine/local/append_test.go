package local_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

func appendPipeline(f *testdb.Fixture, table, target string) string {
	return fmt.Sprintf("source: src\ntable: %s\ntarget: %s\nstrategy: append\n", f.Table(table), f.Table(target))
}

// succeeded is the one pipeline of a run that succeeded.
func succeeded(t *testing.T, result engine.RunResult, err error) engine.PipelineResult {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pipelines) != 1 {
		t.Fatalf("%d pipelines", len(result.Pipelines))
	}
	p := result.Pipelines[0]
	if result.Outcome != engine.OutcomeSucceeded || p.Outcome == nil || *p.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("outcome %s, pipeline error %+v", result.Outcome, p.Error)
	}
	return p
}

// summary is a change summary as text: extracted, inserted, deleted, groups
// replaced.
func summary(p engine.PipelineResult) string {
	show := func(n *int64) string {
		if n == nil {
			return "null"
		}
		return fmt.Sprint(*n)
	}
	return strings.Join([]string{show(p.RowsExtracted), show(p.RowsInserted), show(p.RowsDeleted), show(p.GroupsReplaced)}, " ")
}

// changeRecord is what the pipeline run's row holds of the change: the
// change summary as summary writes it, whether rows were discarded, and the
// definition change.
func changeRecord(t *testing.T, f *testdb.Fixture, runID, pipeline string) (string, bool, any) {
	t.Helper()
	rows := f.Query(`SELECT rows_extracted, rows_inserted, rows_deleted, groups_replaced, discarded, definition_change, outcome
		FROM _scoot.pipeline_runs WHERE run_id = N'` + runID + `' AND pipeline = N'` + pipeline + `'`)
	if len(rows) != 1 {
		t.Fatalf("%d pipeline_runs rows for %s", len(rows), pipeline)
	}
	r := rows[0]
	if got := mssql.String(r[6]); got != "succeeded" {
		t.Errorf("the pipeline run is recorded as %s", got)
	}
	show := func(v any) string {
		if mssql.Null(v) {
			return "null"
		}
		return fmt.Sprint(mssql.Int(v))
	}
	return strings.Join([]string{show(r[0]), show(r[1]), show(r[2]), show(r[3])}, " "), mssql.Bool(r[4]), r[5]
}

// closing is the message of the pipeline's closing log line.
func closing(t *testing.T, sink *events) string {
	t.Helper()
	for _, ev := range sink.list {
		if ev.Event == engine.EventPipelineFinished {
			return ev.Message
		}
	}
	t.Fatal("no pipeline_finished event")
	return ""
}

// indexes counts the indexes of a table: none on a heap.
func indexes(t *testing.T, f *testdb.Fixture, table string) int64 {
	t.Helper()
	return mssql.Int(one(t, f, "SELECT COUNT(*) FROM sys.indexes WHERE object_id = OBJECT_ID(N'"+f.Table(table)+"') AND type <> 0"))
}

// A later run of an append pipeline adds every extracted row to its target
// and touches nothing else: a second run of the same extract loads the rows
// twice.
func TestASecondRunOfAnAppendPipelineLoadsTheRowsTwice(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one'), (2, N'two'), (3, NULL)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})

	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	objectID := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')"))

	second, sink, err := runIn(t, f, dir)
	p := succeeded(t, second, err)

	if got := summary(p); got != "3 3 0 null" {
		t.Errorf("change summary = %s, want 3 extracted, 3 inserted, 0 deleted and no groups", got)
	}
	got, discarded, change := changeRecord(t, f, second.RunID, "dst")
	if got != "3 3 0 null" || discarded || !mssql.Null(change) {
		t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, discarded, change)
	}
	rows := f.Query("SELECT id, name, COUNT(*) FROM " + f.Table("dst") + " GROUP BY id, name ORDER BY id")
	var held []string
	for _, r := range rows {
		name := "NULL"
		if !mssql.Null(r[1]) {
			name = mssql.String(r[1])
		}
		held = append(held, fmt.Sprintf("%d %s x%d", mssql.Int(r[0]), name, mssql.Int(r[2])))
	}
	if want := []string{"1 one x2", "2 two x2", "3 NULL x2"}; !reflect.DeepEqual(held, want) {
		t.Errorf("the target holds %v, want %v", held, want)
	}
	// The table is the one the first run made: the rows were inserted into
	// it, not swapped in.
	if now := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')")); now != objectID {
		t.Errorf("the target was replaced: object id %d, was %d", now, objectID)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there")
	}
	if n := indexes(t, f, "dst"); n != 0 {
		t.Errorf("the target has %d indexes, want a heap", n)
	}
	// The target's row: created by the first run, last succeeded in the
	// second.
	g := f.Query("SELECT created_run_id, last_success_run_id, strategy FROM _scoot.targets WHERE project = N'" + f.Project + "'")
	if len(g) != 1 || mssql.String(g[0][0]) != first.RunID || mssql.String(g[0][1]) != second.RunID || mssql.String(g[0][2]) != "append" {
		t.Errorf("targets rows: %v", g)
	}
	want := []string{
		"run_started", "pipeline_started",
		"stage_finished:extract", "stage_finished:check", "stage_finished:load", "stage_finished:apply",
		"pipeline_finished", "run_finished",
	}
	if got := sink.kinds(); !reflect.DeepEqual(got, want) {
		t.Errorf("events:\n got %v\nwant %v", got, want)
	}
	if msg := closing(t, sink); !strings.Contains(msg, "inserted 3 rows into "+testdb.Database()+"."+f.Table("dst")) {
		t.Errorf("the closing line does not say what was inserted: %s", msg)
	}
}

// columnsOf is a table's columns in order, each as "name type null|not null".
func columnsOf(t *testing.T, f *testdb.Fixture, table string) []string {
	t.Helper()
	rows := f.Query(`SELECT c.name, t.name + CASE
			WHEN t.name = 'nvarchar' AND c.max_length = -1 THEN '(max)'
			WHEN t.name = 'nvarchar' THEN '(' + CAST(c.max_length / 2 AS varchar(10)) + ')'
			WHEN t.name = 'decimal' THEN '(' + CAST(c.precision AS varchar(10)) + ',' + CAST(c.scale AS varchar(10)) + ')'
			WHEN t.name = 'datetime2' THEN '(' + CAST(c.scale AS varchar(10)) + ')'
			ELSE '' END AS type, c.is_nullable
		FROM sys.columns c JOIN sys.types t ON t.user_type_id = c.user_type_id
		WHERE c.object_id = OBJECT_ID(N'` + f.Table(table) + `') ORDER BY c.column_id`)
	var out []string
	for _, row := range rows {
		null := "not null"
		if mssql.Bool(row[2]) {
			null = "null"
		}
		out = append(out, mssql.String(row[0])+" "+mssql.String(row[1])+" "+null)
	}
	return out
}

func changesOf(p engine.PipelinePlan) []string {
	out := []string{}
	for _, c := range p.DefinitionChanges {
		out = append(out, string(c.Change)+" "+*c.Column)
	}
	return out
}

// Plan shows a later run of an append pipeline as an insert, with the
// target's row count from table metadata.
func TestPlanOfALaterAppendRunIsAnInsert(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one'), (2, N'two'), (3, NULL)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	result, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, result, "dst")
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionInsert || p.FirstRun || p.GrantsLost ||
		p.Definition != nil || len(p.DefinitionChanges) != 0 || p.Block != nil {
		t.Errorf("the plan: %+v", p)
	}
	if p.TargetRows == nil || *p.TargetRows != 3 {
		t.Errorf("target_rows = %v, want 3", p.TargetRows)
	}
}

// A column added at the source is added to the target in place: nullable,
// at the end, in the commit that inserts the rows.
func TestAColumnAddedAtTheSourceIsAddedToAnAppendTargetInPlace(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one'), (2, N'two')")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	objectID := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')"))

	// The source gains two columns, one of them NOT NULL and in the middle.
	f.Exec("DROP TABLE " + f.Table("src"))
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, [Placed At] datetime2(3) NOT NULL, name nvarchar(20) NULL, amount decimal(9,2) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, '2026-12-18 10:00:00.123', N'three', 1.25)")

	planResult, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, planResult, "dst")
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionInsert {
		t.Fatalf("the plan: %+v (block %+v)", p, p.Block)
	}
	if got, want := changesOf(p), []string{"column_added Placed At", "column_added amount"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("definition changes %v, want %v", got, want)
	}
	added := p.DefinitionChanges[0]
	if added.From != nil || added.To == nil || *added.To.Type != "datetime2(3)" || !*added.To.Nullable {
		t.Errorf("the added column: from %+v, to %+v", added.From, added.To)
	}
	// Plan added nothing.
	if got := columnsOf(t, f, "dst"); len(got) != 2 {
		t.Fatalf("plan changed the target: %v", got)
	}

	second, sink, err := runIn(t, f, dir)
	pr := succeeded(t, second, err)
	if got := summary(pr); got != "1 1 0 null" {
		t.Errorf("change summary = %s", got)
	}
	// At the end, and nullable whatever the source says.
	want := []string{"id int null", "name nvarchar(20) null", "Placed At datetime2(3) null", "amount decimal(9,2) null"}
	if got := columnsOf(t, f, "dst"); !reflect.DeepEqual(got, want) {
		t.Errorf("the target's columns:\n got %q\nwant %q", got, want)
	}
	if now := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')")); now != objectID {
		t.Errorf("the target was replaced: object id %d, was %d", now, objectID)
	}
	// Existing rows hold NULL; the new row holds its values.
	rows := f.Query("SELECT id, CASE WHEN [Placed At] IS NULL AND amount IS NULL THEN N'null' ELSE CONVERT(nvarchar(30), [Placed At], 121) + N' ' + CAST(amount AS nvarchar(20)) END FROM " + f.Table("dst") + " ORDER BY id")
	var held []string
	for _, r := range rows {
		held = append(held, fmt.Sprintf("%d %s", mssql.Int(r[0]), mssql.String(r[1])))
	}
	if want := []string{"1 null", "2 null", "3 2026-12-18 10:00:00.123 1.25"}; !reflect.DeepEqual(held, want) {
		t.Errorf("the target holds %q, want %q", held, want)
	}
	_, _, change := changeRecord(t, f, second.RunID, "dst")
	if mssql.Null(change) {
		t.Fatal("definition_change is NULL")
	}
	for _, text := range []string{"Placed At", "datetime2(3)", "amount", "decimal(9,2)", "added"} {
		if !strings.Contains(mssql.String(change), text) {
			t.Errorf("definition_change does not say %q: %s", text, mssql.String(change))
		}
	}
	if msg := closing(t, sink); !strings.Contains(msg, "inserted 1 row into") || !strings.Contains(msg, "Placed At") {
		t.Errorf("the closing line does not say what was added: %s", msg)
	}

	// The target now matches: the next plan has nothing to review.
	again, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, again, "dst"); len(p.DefinitionChanges) != 0 || p.Action == nil || *p.Action != engine.ActionInsert {
		t.Errorf("the plan after the column was added: %+v", p)
	}
}

// Any definition change but an added column stops an append pipeline before
// it touches its target, and plan blocks it with the same code.
func TestADefinitionChangeAnAppendCannotApplyInPlaceNeedsAFullRefresh(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		// change is run after the first run; %[1]s is the source table and
		// %[2]s the target.
		change  string
		changes []string
		says    []string
	}{
		{"a removed column", "ALTER TABLE %[1]s DROP COLUMN name",
			[]string{"column_removed name"}, []string{"name", "removed"}},
		{"a changed type", "ALTER TABLE %[1]s ALTER COLUMN id bigint NOT NULL",
			[]string{"type_changed id"}, []string{"id", "int", "bigint"}},
		{"a changed length", "ALTER TABLE %[1]s ALTER COLUMN name nvarchar(40) NULL",
			[]string{"type_changed name"}, []string{"nvarchar(20)", "nvarchar(40)"}},
		{"a changed precision", "ALTER TABLE %[1]s ALTER COLUMN amount decimal(18,4) NULL",
			[]string{"type_changed amount"}, []string{"decimal(18,2)", "decimal(18,4)"}},
		{"a changed nullability", "ALTER TABLE %[2]s ALTER COLUMN id int NOT NULL",
			[]string{"nullability_changed id"}, []string{"id", "int NOT NULL"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL, amount decimal(18,2) NULL)")
			f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one', 1.5), (2, N'two', NULL)")
			dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			f.Exec(fmt.Sprintf(c.change, f.Table("src"), f.Table("dst")))
			before := columnsOf(t, f, "dst")

			planResult, err := planIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			blocked := blockedBy(t, planResult, "dst", engine.BlockDefinitionChangeNeedsFullRefresh)
			if got := changesOf(blocked); !reflect.DeepEqual(got, c.changes) {
				t.Errorf("definition changes %v, want %v", got, c.changes)
			}

			result, _, err := runIn(t, f, dir)
			p := failedPipeline(t, result, err, engine.BlockDefinitionChangeNeedsFullRefresh)
			if p.Error.Message != blocked.Block.Message {
				t.Errorf("run and plan say different things:\n run: %s\nplan: %s", p.Error.Message, blocked.Block.Message)
			}
			for _, text := range append(c.says, "--full-refresh", "2 rows", f.Table("dst")) {
				if !strings.Contains(p.Error.Message, text) {
					t.Errorf("the message does not say %q: %s", text, p.Error.Message)
				}
			}
			// Before touching the target: no row was read, nothing was
			// loaded, and the table is as it was.
			if p.ExtractMS != nil || p.RowsExtracted != nil {
				t.Errorf("a blocked pipeline read rows: %+v", p)
			}
			if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 2 {
				t.Errorf("%d rows in the target, want the 2 of the first run", n)
			}
			if got := columnsOf(t, f, "dst"); !reflect.DeepEqual(got, before) {
				t.Errorf("the target's columns changed: %q, were %q", got, before)
			}
			if exists(t, f, "scoot_load_dst") {
				t.Error("a load table was made for a blocked pipeline")
			}
			if outcome, _, message := recorded(t, f, result.RunID, "dst"); outcome != "failed" || message != p.Error.Message {
				t.Errorf("pipeline_runs: outcome %s, error_message %q", outcome, message)
			}
		})
	}
}

// An empty extract leaves a managed append target exactly as it is: the
// pipeline run succeeds with a change summary of zeros, and no load table is
// made.
func TestAnEmptyExtractChangesNothingOfAManagedAppendTarget(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one'), (2, N'two')")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	// The source is emptied and gains a column: a run that moved its no
	// rows would add the column on the way.
	f.Exec("DELETE FROM " + f.Table("src"))
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD extra int NULL")
	modified := one(t, f, "SELECT modify_date FROM sys.tables WHERE object_id = OBJECT_ID(N'"+f.Table("dst")+"')")

	second, sink, err := runIn(t, f, dir)
	p := succeeded(t, second, err)
	if got := summary(p); got != "0 0 0 null" {
		t.Errorf("change summary = %s, want zeros", got)
	}
	got, discarded, change := changeRecord(t, f, second.RunID, "dst")
	if got != "0 0 0 null" || discarded || !mssql.Null(change) {
		t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, discarded, change)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 2 {
		t.Errorf("%d rows in the target, want the 2 of the first run", n)
	}
	// Nothing changes: not even the column the next rows will bring.
	if got, want := columnsOf(t, f, "dst"), []string{"id int null", "name nvarchar(20) null"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the target's columns: %q, want %q", got, want)
	}
	if now := one(t, f, "SELECT modify_date FROM sys.tables WHERE object_id = OBJECT_ID(N'"+f.Table("dst")+"')"); !mssql.Time(now).Equal(mssql.Time(modified)) {
		t.Errorf("the target was modified at %v, was %v", now, modified)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("a load table was left behind")
	}
	if g := f.Query("SELECT last_success_run_id FROM _scoot.targets WHERE project = N'" + f.Project + "'"); len(g) != 1 || mssql.String(g[0][0]) != second.RunID {
		t.Errorf("targets rows: %v", g)
	}
	for _, ev := range sink.list {
		if ev.Message != "" && strings.Contains(ev.Message, "scoot_load_") {
			t.Errorf("an event names a load table: %s", ev.Message)
		}
	}
	if msg := closing(t, sink); !strings.Contains(msg, "empty") || !strings.Contains(msg, "unchanged") {
		t.Errorf("the closing line does not say the extract was empty and the target unchanged: %s", msg)
	}
}

// A first run with an empty extract creates the empty target, which is a
// managed target from then on.
func TestAFirstAppendRunWithAnEmptyExtractCreatesTheEmptyTarget(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})

	first, sink, err := runIn(t, f, dir)
	p := succeeded(t, first, err)
	if got := summary(p); got != "0 0 0 null" {
		t.Errorf("change summary = %s, want zeros", got)
	}
	if got, discarded, change := changeRecord(t, f, first.RunID, "dst"); got != "0 0 0 null" || discarded || !mssql.Null(change) {
		t.Errorf("recorded: summary %s, discarded %v, definition_change %v", got, discarded, change)
	}
	if got, want := columnsOf(t, f, "dst"), []string{"id int null", "name nvarchar(20) null"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the target's columns: %q, want %q", got, want)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 0 {
		t.Errorf("%d rows in the target", n)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table is still there")
	}
	if msg := closing(t, sink); !strings.Contains(msg, "created "+testdb.Database()+"."+f.Table("dst")+" empty") {
		t.Errorf("the closing line does not say the target was created empty: %s", msg)
	}

	// Managed from then on: the next run inserts into it.
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one')")
	planResult, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, planResult, "dst"); p.Action == nil || *p.Action != engine.ActionInsert || p.TargetRows == nil || *p.TargetRows != 0 {
		t.Errorf("the plan after the empty first run: %+v (block %+v)", p, p.Block)
	}
	second, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, second, err)); got != "1 1 0 null" {
		t.Errorf("the second run's change summary = %s", got)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 1 {
		t.Errorf("%d rows in the target after the second run, want 1", n)
	}
}

// A failure inside the control transaction leaves the target as it was: the
// added column and the inserted rows roll back together.
func TestAFailureInsideTheControlTransactionLeavesAnAppendTargetAsItWas(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'one'), (2, N'two')")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	// A constraint put on the target by hand refuses one of the new rows:
	// the load table takes them all, and the insert into the target fails.
	f.Exec("ALTER TABLE " + f.Table("dst") + " ADD CONSTRAINT ck_small CHECK (id < 100)")
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD extra int NULL")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'three', 3), (500, N'too big', 5)")

	result, sink, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailApplyFailed)
	// 547: the statement conflicted with a CHECK constraint.
	if p.Error.SQLErrorNumber == nil || *p.Error.SQLErrorNumber != 547 {
		t.Errorf("sql_error_number = %v, want 547 (%s)", p.Error.SQLErrorNumber, p.Error.Message)
	}
	if p.ExtractMS == nil || p.CheckMS == nil || p.LoadMS == nil || p.ApplyMS != nil {
		t.Errorf("stage durations: extract %v, check %v, load %v, apply %v; want every stage but apply", p.ExtractMS, p.CheckMS, p.LoadMS, p.ApplyMS)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 2 {
		t.Errorf("%d rows in the target, want the 2 of the first run", n)
	}
	// The column added inside the transaction went with it.
	if got, want := columnsOf(t, f, "dst"), []string{"id int null", "name nvarchar(20) null"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the target's columns: %q, want %q", got, want)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table was left behind")
	}
	outcome, number, message := recorded(t, f, result.RunID, "dst")
	if outcome != "failed" || mssql.Int(number) != 547 || message != p.Error.Message {
		t.Errorf("pipeline_runs: outcome %s, error_number %v, error_message %q", outcome, number, message)
	}
	if g := f.Query("SELECT last_success_run_id FROM _scoot.targets WHERE project = N'" + f.Project + "'"); len(g) != 1 || mssql.String(g[0][0]) != first.RunID {
		t.Errorf("targets rows: %v, want the first run still the last success", g)
	}
	// The log event is the failed pipeline's recap before the closing line.
	want := []string{"run_started", "pipeline_started", "stage_finished:extract", "stage_finished:check", "stage_finished:load", "pipeline_finished", "log", "run_finished"}
	if got := sink.kinds(); !reflect.DeepEqual(got, want) {
		t.Errorf("events:\n got %v\nwant %v", got, want)
	}

	// With the constraint gone the same run goes through.
	f.Exec("ALTER TABLE " + f.Table("dst") + " DROP CONSTRAINT ck_small")
	again, _, err := runIn(t, f, dir)
	if got := summary(succeeded(t, again, err)); got != "4 4 0 null" {
		t.Errorf("the next run's change summary = %s", got)
	}
}

// Columns match by name ignoring case, so a source that re-cases a column
// changes nothing. In a case-sensitive target database the statements that
// move the rows must then name each target column as the target spells it.
func TestARecasedColumnMovesIntoACaseSensitiveTargetThatIsChangedInPlace(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	database := f.CollatedDatabase("Latin1_General_CS_AS")
	f.Exec("CREATE TABLE " + f.Table("base") + " (Id int NOT NULL, Region nvarchar(10) NULL, Amount int NULL)")
	f.Exec("INSERT INTO " + f.Table("base") + " VALUES (1, N'north', 10), (2, N'south', 20)")
	f.Exec("CREATE VIEW " + f.Table("sales_src") + " AS SELECT Id, Region, Amount FROM " + f.Table("base"))
	dir := projectIn(t, f, database, map[string]string{
		"appended": fmt.Sprintf("source: src\ntable: %s\ntarget: dbo.appended\nstrategy: append\n", f.Table("sales_src")),
		"grouped":  fmt.Sprintf("source: src\ntable: %s\ntarget: dbo.grouped\nstrategy: group_replace\ngroup_by: [region]\nclustered_index: [region]\n", f.Table("sales_src")),
		"merged":   fmt.Sprintf("source: src\ntable: %s\ntarget: dbo.merged\nstrategy: merge\nkey: [ID, region]\nclustered_index: [id]\n", f.Table("sales_src")),
	})
	result, _, err := runIn(t, f, dir)
	everySucceeded(t, result, err)

	// The source re-cases every column and gains one.
	f.Exec("UPDATE " + f.Table("base") + " SET Amount = Amount + 1")
	f.Exec("ALTER VIEW " + f.Table("sales_src") + " AS SELECT Id AS ID, Region AS REGION, Amount AS amount, CAST(1 AS bit) AS Extra FROM " + f.Table("base"))
	result, _, err = runIn(t, f, dir)
	everySucceeded(t, result, err)

	in := sqltext.Bracket(database) + ".dbo."
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+in+"appended")); n != 4 {
		t.Errorf("the append target holds %d rows, want 4", n)
	}
	for _, replaced := range []string{"grouped", "merged"} {
		if got := mssql.Int(one(t, f, "SELECT SUM(Amount) FROM "+in+replaced+" WHERE Extra = 1")); got != 32 {
			t.Errorf("the amounts of %s sum to %d, want the replaced rows' 32", replaced, got)
		}
		if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+in+replaced)); n != 2 {
			t.Errorf("%s holds %d rows, want 2", replaced, n)
		}
	}
	// The target keeps its own spelling of the columns it had.
	var names []string
	for _, row := range f.Query("SELECT name FROM " + sqltext.Bracket(database) + ".sys.columns WHERE object_id = OBJECT_ID(N'" + database + ".dbo.grouped') ORDER BY column_id") {
		names = append(names, mssql.String(row[0]))
	}
	if want := []string{"Id", "Region", "Amount", "Extra"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the target's columns are %v, want %v", names, want)
	}
}
