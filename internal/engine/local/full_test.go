package local_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// succeeded is the one pipeline of a run that succeeded.
func succeeded(t *testing.T, result engine.RunResult, err error) engine.PipelineResult {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != engine.OutcomeSucceeded || len(result.Pipelines) != 1 {
		t.Fatalf("outcome %s, pipelines %+v; want one succeeded", result.Outcome, result.Pipelines)
	}
	return result.Pipelines[0]
}

// differing counts the rows that are in one table and not the other, both
// ways, compared on the server.
func differing(t *testing.T, f *testdb.Fixture, a, b string) int64 {
	t.Helper()
	return mssql.Int(one(t, f, fmt.Sprintf(
		"SELECT (SELECT COUNT(*) FROM (SELECT * FROM %[1]s EXCEPT SELECT * FROM %[2]s) a) + (SELECT COUNT(*) FROM (SELECT * FROM %[2]s EXCEPT SELECT * FROM %[1]s) b)",
		f.Table(a), f.Table(b))))
}

func counts(t *testing.T, p engine.PipelineResult, extracted, inserted, deleted int64) {
	t.Helper()
	for name, c := range map[string]struct {
		got  *int64
		want int64
	}{"rows_extracted": {p.RowsExtracted, extracted}, "rows_inserted": {p.RowsInserted, inserted}, "rows_deleted": {p.RowsDeleted, deleted}} {
		if c.got == nil || *c.got != c.want {
			t.Errorf("%s = %v, want %d", name, c.got, c.want)
		}
	}
	if p.GroupsReplaced != nil {
		t.Errorf("groups_replaced = %d, want null", *p.GroupsReplaced)
	}
}

// discarded is what the pipeline run's row says of the target's rows.
func discarded(t *testing.T, f *testdb.Fixture, runID, pipeline string) bool {
	t.Helper()
	return mssql.Bool(one(t, f, "SELECT discarded FROM _scoot.pipeline_runs WHERE run_id = N'"+runID+"' AND pipeline = N'"+pipeline+"'"))
}

// A nightly load: the definition has not changed, so the table is the same
// table afterwards, holding exactly the new extract, and what was granted on
// it and built over it is still there.
func TestALaterFullRunWithTheDefinitionUnchangedKeepsTheTableItsGrantsAndItsViews(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("orders_src") + " " + ordersTable)
	f.Exec("INSERT INTO " + f.Table("orders_src") + " " + ordersRows)
	dir := projectOf(t, f, map[string]string{"orders": fullPipeline(f, "orders_src", "orders")})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)

	target := f.Table("orders")
	role := "role_" + f.Schema
	f.Exec("CREATE ROLE " + role)
	t.Cleanup(func() { f.Exec("DROP ROLE " + role) })
	f.Exec("GRANT SELECT ON " + target + " TO " + role)
	f.Exec("CREATE VIEW " + f.Table("orders_view") + " AS SELECT id, amount FROM " + target)
	granted := "SELECT COUNT(*) FROM sys.database_permissions WHERE major_id = OBJECT_ID(N'" + target + "') AND grantee_principal_id = DATABASE_PRINCIPAL_ID(N'" + role + "')"
	before := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+target+"')"))

	// The source moves on: a row gone, a row changed, two rows new.
	f.Exec("DELETE FROM " + f.Table("orders_src") + " WHERE id = 1")
	f.Exec("UPDATE " + f.Table("orders_src") + " SET amount = 7.2500 WHERE id = 2")
	f.Exec("INSERT INTO " + f.Table("orders_src") + " (id, amount, paid) VALUES (4, 1.0000, 0), (5, 2.0000, 1)")

	result, sink, err := runIn(t, f, dir)
	p := succeeded(t, result, err)
	counts(t, p, 4, 4, 3)
	if n := differing(t, f, "orders_src", "orders"); n != 0 {
		t.Errorf("%d rows differ between the extract and the target", n)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+target)); n != 4 {
		t.Errorf("the target holds %d rows, want 4", n)
	}
	if after := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+target+"')")); after != before {
		t.Errorf("the target is another table: object id %d, was %d", after, before)
	}
	if n := mssql.Int(one(t, f, granted)); n != 1 {
		t.Errorf("the grant on the target did not survive: %d permissions", n)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("orders_view")+" WHERE id IN (2, 3, 4, 5)")); n != 4 {
		t.Errorf("the view over the target shows %d of the new rows, want 4", n)
	}
	if !discarded(t, f, result.RunID, "orders") {
		t.Error("the pipeline run does not record that the target's rows were discarded")
	}
	if exists(t, f, "scoot_load_orders") {
		t.Error("the load table was left behind")
	}
	if got, want := strings.Join(sink.kinds(), " "), "run_started pipeline_started stage_finished:extract stage_finished:check stage_finished:load stage_finished:apply pipeline_finished run_finished"; got != want {
		t.Errorf("events: %s", got)
	}
	if msg := sink.list[len(sink.list)-2].Message; !strings.Contains(msg, "replaced the 3 rows") || !strings.Contains(msg, "4 rows") {
		t.Errorf("the outcome line does not say what became of the target's rows: %s", msg)
	}
}

func objectID(t *testing.T, f *testdb.Fixture, table string) int64 {
	t.Helper()
	return mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table(table)+"')"))
}

// The extract's columns in another order, and spelled in another case, are
// the same definition: plan says so and the run keeps the table.
func TestColumnOrderAndTheCaseOfANameAreNoDefinitionChange(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, [Full Name] nvarchar(40) NULL, amount decimal(9,2) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', 1.50), (2, N'b', 2.50)")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)
	before := objectID(t, f, "dst")

	f.Exec("DROP TABLE " + f.Table("src"))
	f.Exec("CREATE TABLE " + f.Table("src") + " (AMOUNT decimal(9,2) NOT NULL, [full name] nvarchar(40) NULL, ID int NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (9.25, N'c', 3), (8.25, N'd', 4), (7.25, NULL, 5)")

	planResult, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, planResult, "dst")
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionTruncateAndSwitch ||
		p.FirstRun || p.GrantsLost || p.CreatesSchema || len(p.DefinitionChanges) != 0 || p.Definition != nil {
		t.Errorf("plan: %+v", p)
	}
	if p.TargetRows == nil || *p.TargetRows != 2 {
		t.Errorf("target_rows = %v, want the 2 rows the target holds", p.TargetRows)
	}

	result, _, err = runIn(t, f, dir)
	counts(t, succeeded(t, result, err), 3, 3, 2)
	if after := objectID(t, f, "dst"); after != before {
		t.Errorf("the target is another table: object id %d, was %d", after, before)
	}
	// The target keeps its own order and spelling, and holds the extract.
	if got := mssql.String(one(t, f, "SELECT STRING_AGG(name, ',') WITHIN GROUP (ORDER BY column_id) FROM sys.columns WHERE object_id = OBJECT_ID(N'"+f.Table("dst")+"')")); got != "id,Full Name,amount" {
		t.Errorf("the target's columns are %s", got)
	}
	diff := mssql.Int(one(t, f, fmt.Sprintf(
		"SELECT (SELECT COUNT(*) FROM (SELECT id, [Full Name], amount FROM %[1]s EXCEPT SELECT id, [Full Name], amount FROM %[2]s) a) + (SELECT COUNT(*) FROM %[2]s)",
		f.Table("src"), f.Table("dst"))))
	if diff != 3 {
		t.Errorf("the target does not hold exactly the 3 extracted rows")
	}
}

// change is a definition change as the plan shows it, sides written as
// "type" or "type NOT NULL", "-" for a side without the column.
func changesOf(p engine.PipelinePlan) []string {
	side := func(s *engine.DefinitionSide) string {
		switch {
		case s == nil:
			return "-"
		case s.ClusteredIndex != nil || s.Type == nil || s.Nullable == nil:
			return "?"
		case !*s.Nullable:
			return *s.Type + " NOT NULL"
		}
		return *s.Type
	}
	var out []string
	for _, c := range p.DefinitionChanges {
		column := "?"
		if c.Column != nil {
			column = *c.Column
		}
		out = append(out, fmt.Sprintf("%s %s: %s -> %s", c.Change, column, side(c.From), side(c.To)))
	}
	return out
}

// A definition change under full is applied by replacing the table: plan
// names every change and says the grants are lost, and the run does it.
func TestAFullRunWithADefinitionChangeReplacesTheTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + ` (
		id int NOT NULL, name nvarchar(40) NULL, amount decimal(18,4) NULL, placed_at datetime2(3) NULL,
		small smallint NULL, kept bigint NULL, dropped bit NULL, strict int NULL)`)
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a', 1.5, '2024-01-01', 1, 10, 1, 5), (2, N'b', 2.5, NULL, 2, 20, 0, 6)")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)

	target := f.Table("dst")
	role := "role_" + f.Schema
	f.Exec("CREATE ROLE " + role)
	t.Cleanup(func() { f.Exec("DROP ROLE " + role) })
	f.Exec("GRANT SELECT ON " + target + " TO " + role)
	// Nullability changed by hand on the live table: scoot would write NULL.
	f.Exec("ALTER TABLE " + target + " ALTER COLUMN strict int NOT NULL")
	before := objectID(t, f, "dst")

	// The source changes: a length, a precision, a scale of a time, a type,
	// a column gone and a column new.
	f.Exec("DROP TABLE " + f.Table("src"))
	f.Exec("CREATE TABLE " + f.Table("src") + ` (
		added nvarchar(max) NULL, ID int NOT NULL, name nvarchar(80) NULL, amount decimal(20,4) NULL, placed_at datetime2(6) NULL,
		small int NULL, kept bigint NULL, strict int NULL)`)
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'x', 3, N'c', 3.5, '2024-01-01 00:00:00.000001', 70000, 30, NULL)")

	planResult, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, planResult, "dst")
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionReplaceTable || !p.GrantsLost || p.FirstRun || p.Definition != nil {
		t.Errorf("plan: %+v", p)
	}
	if p.TargetRows == nil || *p.TargetRows != 2 {
		t.Errorf("target_rows = %v, want 2", p.TargetRows)
	}
	want := []string{
		"column_added added: - -> nvarchar(max)",
		"type_changed name: nvarchar(40) -> nvarchar(80)",
		"type_changed amount: decimal(18,4) -> decimal(20,4)",
		"type_changed placed_at: datetime2(3) -> datetime2(6)",
		"type_changed small: smallint -> int",
		"nullability_changed strict: int NOT NULL -> int",
		"column_removed dropped: bit -> -",
	}
	if got := changesOf(p); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("definition_changes:\n got %s\nwant %s", strings.Join(got, "\n      "), strings.Join(want, "\n      "))
	}
	if objectID(t, f, "dst") != before || mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+target)) != 2 {
		t.Error("plan changed the target")
	}

	result, sink, err := runIn(t, f, dir)
	counts(t, succeeded(t, result, err), 1, 1, 2)
	if objectID(t, f, "dst") == before {
		t.Error("the table was not replaced")
	}
	if n := differing(t, f, "src", "dst"); n != 0 {
		t.Errorf("%d rows differ between the extract and the target", n)
	}
	if got := mssql.String(one(t, f, "SELECT STRING_AGG(name, ',') WITHIN GROUP (ORDER BY column_id) FROM sys.columns WHERE object_id = OBJECT_ID(N'"+target+"')")); got != "added,ID,name,amount,placed_at,small,kept,strict" {
		t.Errorf("the target's columns are %s", got)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM sys.database_permissions WHERE major_id = OBJECT_ID(N'"+target+"')")); n != 0 {
		t.Errorf("%d grants on the replaced table", n)
	}
	if !discarded(t, f, result.RunID, "dst") {
		t.Error("the pipeline run does not record that the target's rows were discarded")
	}
	change := mssql.String(one(t, f, "SELECT definition_change FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'"))
	for _, part := range []string{"added added nvarchar(max) NULL", "changed small from smallint NULL to int NULL", "changed strict from int NOT NULL to int NULL", "removed dropped bit NULL"} {
		if !strings.Contains(change, part) {
			t.Errorf("definition_change lacks %q: %s", part, change)
		}
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table was left behind")
	}
	if msg := sink.list[len(sink.list)-2].Message; !strings.Contains(msg, "replaced the table") || !strings.Contains(msg, "definition changed") {
		t.Errorf("the outcome line does not say the table was replaced: %s", msg)
	}

	// With nothing changed since, the next run keeps the table and records
	// no definition change.
	replaced := objectID(t, f, "dst")
	result, _, err = runIn(t, f, dir)
	counts(t, succeeded(t, result, err), 1, 1, 1)
	if objectID(t, f, "dst") != replaced {
		t.Error("an unchanged definition replaced the table")
	}
	if v := one(t, f, "SELECT definition_change FROM _scoot.pipeline_runs WHERE run_id = N'"+result.RunID+"'"); !mssql.Null(v) {
		t.Errorf("definition_change = %v, want NULL", v)
	}
}

// An empty extract fails a full pipeline and leaves the target as it was;
// with allow_empty it empties the target.
func TestAnEmptyExtractLeavesAManagedTargetUntouchedUnlessAllowed(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(10) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a'), (2, N'b')")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)
	before := objectID(t, f, "dst")

	f.Exec("DELETE FROM " + f.Table("src"))
	result, _, err = runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailEmptyExtract)
	if p.RowsInserted != nil || p.RowsDeleted != nil {
		t.Errorf("a failed run reports a change: %+v", p)
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 2 || objectID(t, f, "dst") != before {
		t.Errorf("the target was touched: %d rows", n)
	}
	if exists(t, f, "scoot_load_dst") {
		t.Error("the load table was left behind")
	}

	dir = projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst") + "allow_empty: true\n"})
	result, _, err = runIn(t, f, dir)
	counts(t, succeeded(t, result, err), 0, 0, 2)
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("dst"))); n != 0 || objectID(t, f, "dst") != before {
		t.Errorf("the target holds %d rows, want none in the same table", n)
	}
}

// A reader in the middle of the target while a full run loads sees the rows
// the target held before, right up to the swap: the load fills another
// table, and the swap waits for the reader rather than cutting it off.
func TestAReaderSeesTheOldRowsUntilTheSwap(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(10) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'old'), (2, N'old')")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)
	f.Exec("UPDATE " + f.Table("src") + " SET name = N'new'")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'new')")

	// The reader: a transaction that has read the target and is not done
	// with it.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	reader, err := f.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()
	read := func() string {
		t.Helper()
		rows, err := reader.Query(ctx, "SELECT STRING_AGG(CAST(id AS varchar(10)) + name, ',') WITHIN GROUP (ORDER BY id) AS seen FROM "+f.Table("dst")+" WITH (TABLOCK, HOLDLOCK)")
		if err != nil {
			t.Fatal(err)
		}
		return mssql.String(rows[0][0])
	}
	if got := read(); got != "1old,2old" {
		t.Fatalf("the reader sees %s before the run", got)
	}

	sink := &events{}
	type ran struct {
		result engine.RunResult
		err    error
	}
	done := make(chan ran, 1)
	go func() {
		eng := local.New(engine.Options{LookupEnv: env(f.Env()), Sink: sink, MinLevel: engine.LevelInfo})
		result, err := eng.Run(ctx, engine.RunRequest{ProjectDir: dir})
		done <- ran{result, err}
	}()

	// The run extracts and fills its load table while the reader is there,
	// then waits at the swap.
	loaded := func() bool {
		sink.mu.Lock()
		defer sink.mu.Unlock()
		for _, kind := range sink.kinds() {
			if kind == "stage_finished:load" {
				return true
			}
		}
		return false
	}
	for !loaded() {
		select {
		case r := <-done:
			t.Fatalf("the run ended before its load finished: %+v, %v", r.result.Pipelines, r.err)
		case <-ctx.Done():
			t.Fatal("the load did not finish")
		case <-time.After(20 * time.Millisecond):
		}
	}
	if got := read(); got != "1old,2old" {
		t.Errorf("with the new rows loaded and the swap not made, the reader sees %s", got)
	}
	select {
	case r := <-done:
		t.Fatalf("the run finished under a reader of the target: %+v, %v", r.result.Pipelines, r.err)
	case <-time.After(500 * time.Millisecond):
	}
	if got := read(); got != "1old,2old" {
		t.Errorf("while the swap waits, the reader sees %s", got)
	}

	// The reader finishes; the swap goes through.
	reader.Rollback()
	r := <-done
	counts(t, succeeded(t, r.result, r.err), 3, 3, 2)
	if got := mssql.String(one(t, f, "SELECT STRING_AGG(CAST(id AS varchar(10)) + name, ',') WITHIN GROUP (ORDER BY id) FROM "+f.Table("dst"))); got != "1new,2new,3new" {
		t.Errorf("after the swap the target holds %s", got)
	}
}

// A target named with three parts, in a database that is not the
// environment's default, is swapped the same way.
func TestALaterFullRunOfATargetInAnotherDatabase(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	other := testdb.NewDatabase(t)
	target := other.Database() + ".dbo.dst"
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(10) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'a'), (2, N'b')")
	dir := projectOf(t, f, map[string]string{"dst": fmt.Sprintf("source: src\ntable: %s\ntarget: %s\nstrategy: full\n", f.Table("src"), target)})
	result, _, err := runIn(t, f, dir)
	counts(t, succeeded(t, result, err), 2, 2, 0)
	id := func() int64 { return mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+target+"')")) }
	created := id()

	// Unchanged: the table is kept.
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'c')")
	result, _, err = runIn(t, f, dir)
	counts(t, succeeded(t, result, err), 3, 3, 2)
	if id() != created || mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+target)) != 3 {
		t.Error("the table was not kept with the 3 extracted rows")
	}

	// Changed: the table is replaced.
	f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN name nvarchar(20) NULL")
	result, _, err = runIn(t, f, dir)
	counts(t, succeeded(t, result, err), 3, 3, 3)
	if id() == created || mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+target)) != 3 {
		t.Error("the table was not replaced with the 3 extracted rows")
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+other.Database()+".sys.tables")); n != 1 {
		t.Errorf("%d tables in the target's database, want only the target", n)
	}
}
