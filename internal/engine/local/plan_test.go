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
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// planIn plans the project in dir with the fixture's variables.
func planIn(t *testing.T, f *testdb.Fixture, dir string) (engine.PlanResult, error) {
	t.Helper()
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(f.Env())})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return eng.Plan(ctx, engine.PlanRequest{ProjectDir: dir})
}

// planned is the plan's entry for a pipeline.
func planned(t *testing.T, result engine.PlanResult, pipeline string) engine.PipelinePlan {
	t.Helper()
	for _, p := range result.Pipelines {
		if p.Pipeline == pipeline {
			return p
		}
	}
	t.Fatalf("the plan has no pipeline %s: %+v", pipeline, result.Pipelines)
	return engine.PipelinePlan{}
}

// blockedBy checks a pipeline is blocked with a code, and returns its entry.
func blockedBy(t *testing.T, result engine.PlanResult, pipeline string, code engine.PipelineErrorCode) engine.PipelinePlan {
	t.Helper()
	p := planned(t, result, pipeline)
	if p.Outcome != engine.PlanBlocked || p.Block == nil || p.Block.Code != code || p.Action != nil || p.Definition != nil {
		t.Errorf("%s: outcome %s, block %+v, action %v, definition %v; want it blocked by %s with no action and no definition",
			pipeline, p.Outcome, p.Block, p.Action, p.Definition, code)
	}
	return p
}

// stateRows counts the project's rows in the state schema.
func stateRows(t *testing.T, f *testdb.Fixture) int64 {
	t.Helper()
	ofProject := " WHERE project = N'" + f.Project + "'"
	return mssql.Int(one(t, f, "SELECT (SELECT COUNT(*) FROM _scoot.runs"+ofProject+") + (SELECT COUNT(*) FROM _scoot.targets"+ofProject+
		") + (SELECT COUNT(*) FROM _scoot.pipeline_runs WHERE run_id IN (SELECT run_id FROM _scoot.runs"+ofProject+"))"))
}

// A first run is planned from the source's column metadata alone: the view
// read here fails on its first row, and nothing is created or recorded.
func TestPlanOfAFirstRunReadsNoSourceRowAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("orders_src") + " " + ordersTable)
	f.Exec("INSERT INTO " + f.Table("orders_src") + " " + ordersRows)
	// Any row read from this view divides by zero.
	f.Exec("CREATE VIEW " + f.Table("orders_view") + " AS SELECT s.*, CAST(1 / (s.id - s.id) AS int) AS boom FROM " + f.Table("orders_src") + " s")
	other := f.Schema + "_made"
	dir := projectOf(t, f, map[string]string{
		"orders": fullPipeline(f, "orders_view", "orders"),
		"elsewhere": fmt.Sprintf("source: src\ntable: %s\ntarget: %s.dst\nstrategy: group_replace\ngroup_by: [ID, customer name]\nclustered_index: [PAID, id]\n",
			f.Table("orders_src"), other),
	})

	result, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.Project != f.Project || result.Environment != "test" || result.FullRefresh || result.RunKey != nil || !result.StateSchemaExists {
		t.Errorf("header: %+v", result)
	}
	if want := (engine.PlanSummary{Selected: 2, WouldRun: 2}); result.Summary != want {
		t.Errorf("summary = %+v, want %+v", result.Summary, want)
	}
	if result.Pipelines[0].Pipeline != "elsewhere" || result.Pipelines[1].Pipeline != "orders" {
		t.Errorf("the pipelines are not in name order: %s, %s", result.Pipelines[0].Pipeline, result.Pipelines[1].Pipeline)
	}

	p := planned(t, result, "orders")
	database := testdb.Database()
	if p.Source != "src" || p.Target != database+"."+f.Table("orders") || p.Strategy != "full" {
		t.Errorf("orders: %+v", p)
	}
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionCreateTable || !p.FirstRun ||
		p.CreatesSchema || p.GrantsLost || p.TargetRows != nil || p.Block != nil || p.Skip != nil || p.ClusteredIndex != nil {
		t.Errorf("orders: %+v", p)
	}
	// The whole definition, in the extract's order, with the types the DDL
	// writes.
	want := []engine.DefinitionColumn{
		{Column: "id", Type: "int", Nullable: true},
		{Column: "tiny", Type: "tinyint", Nullable: true},
		{Column: "small", Type: "smallint", Nullable: true},
		{Column: "big", Type: "bigint", Nullable: true},
		{Column: "Customer Name", Type: "nvarchar(40)", Nullable: true},
		{Column: "notes", Type: "nvarchar(max)", Nullable: true},
		{Column: "amount", Type: "decimal(18,4)", Nullable: true},
		{Column: "placed_at", Type: "datetime2(3)", Nullable: true},
		{Column: "exact_at", Type: "datetime2(6)", Nullable: true},
		{Column: "paid", Type: "bit", Nullable: true},
		{Column: "boom", Type: "int", Nullable: true},
	}
	if !reflect.DeepEqual(p.Definition, want) {
		t.Errorf("definition:\n got %+v\nwant %+v", p.Definition, want)
	}

	// A schema the run would create, and the declared columns in the
	// extract's spelling.
	e := planned(t, result, "elsewhere")
	if !e.FirstRun || !e.CreatesSchema || e.Action == nil || *e.Action != engine.ActionCreateTable {
		t.Errorf("elsewhere: %+v", e)
	}
	if !reflect.DeepEqual(e.GroupBy, []string{"id", "Customer Name"}) || !reflect.DeepEqual(e.ClusteredIndex, []string{"paid", "id"}) {
		t.Errorf("elsewhere: group_by %v, clustered_index %v", e.GroupBy, e.ClusteredIndex)
	}

	// Nothing was written.
	if exists(t, f, "orders") || exists(t, f, "scoot_load_orders") {
		t.Error("plan created a table")
	}
	if !mssql.Null(one(t, f, "SELECT SCHEMA_ID(N'"+other+"')")) {
		t.Error("plan created the schema")
	}
	if n := stateRows(t, f); n != 0 {
		t.Errorf("plan wrote %d rows to the state schema", n)
	}
}

// downSource is a source nothing answers for: nothing listens on port 1.
const downSource = `type: sqlserver
host: 127.0.0.1
port: 1
database: nowhere
user: nobody
password: {env: SCOOT_TEST_MSSQL_PASSWORD}
trust_server_certificate: true
`

// Every block plan can see before a target exists; run fails each of the
// same pipelines with the same code and touches nothing.
func TestPlanBlocksWhatRunWouldFail(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1), (2)")
	f.Exec("CREATE TABLE " + f.Table("theirs") + " (kept nvarchar(10))")
	f.Exec("INSERT INTO " + f.Table("theirs") + " VALUES (N'mine')")
	missing := f.Schema + "_missing"
	files := map[string]string{
		"scoot_project.yaml":        f.ProjectFile("create_schemas: false"),
		"sources/src.yaml":          f.SourceFile(),
		"sources/down.yaml":         downSource,
		"pipelines/down_a.yaml":     "source: down\ntable: dbo.a\ntarget: " + f.Table("down_a") + "\nstrategy: full\n",
		"pipelines/down_b.yaml":     "source: down\ntable: dbo.b\ntarget: " + f.Table("down_b") + "\nstrategy: append\n",
		"pipelines/fine.yaml":       fullPipeline(f, "src", "fine"),
		"pipelines/no_db.yaml":      "source: src\ntable: " + f.Table("src") + "\ntarget: scoot_no_such_db." + f.Table("dst") + "\nstrategy: full\n",
		"pipelines/no_schema.yaml":  "source: src\ntable: " + f.Table("src") + "\ntarget: " + missing + ".dst\nstrategy: full\n",
		"pipelines/no_table.yaml":   fullPipeline(f, "no_such_table", "no_table"),
		"pipelines/not_theirs.yaml": fullPipeline(f, "src", "theirs"),
	}
	dir := writeProject(t, files)

	result, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	blocks := map[string]engine.PipelineErrorCode{
		"down_a":     engine.BlockSourceUnreachable,
		"down_b":     engine.BlockSourceUnreachable,
		"no_db":      engine.BlockMissingDatabase,
		"no_schema":  engine.BlockMissingSchema,
		"no_table":   engine.BlockSourceMetadataFailed,
		"not_theirs": engine.BlockTargetNotManaged,
	}
	for pipeline, code := range blocks {
		blockedBy(t, result, pipeline, code)
	}
	// The rest are planned as normal.
	if fine := planned(t, result, "fine"); fine.Outcome != engine.PlanWouldRun || !fine.FirstRun {
		t.Errorf("fine: %+v", fine)
	}
	if want := (engine.PlanSummary{Selected: 7, WouldRun: 1, Blocked: 6}); result.Summary != want {
		t.Errorf("summary = %+v, want %+v", result.Summary, want)
	}
	if msg := planned(t, result, "down_a").Block.Message; !strings.Contains(msg, "down") || !strings.Contains(msg, "127.0.0.1") {
		t.Errorf("source_unreachable does not name the source and carry the connection error: %s", msg)
	}
	if msg := planned(t, result, "no_table").Block.Message; !strings.Contains(msg, "no_such_table") {
		t.Errorf("source_metadata_failed does not name the table: %s", msg)
	}

	// Run fails the same pipelines with the same codes, before any target
	// is touched.
	ran, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ran.Pipelines {
		code, blocked := blocks[p.Pipeline]
		switch {
		case !blocked:
			if p.Outcome == nil || *p.Outcome != engine.OutcomeSucceeded {
				t.Errorf("run: %s did not succeed: %+v", p.Pipeline, p.Error)
			}
		case p.Error == nil || p.Error.Code != code:
			t.Errorf("run: %s failed with %+v, want %s as plan said", p.Pipeline, p.Error, code)
		case p.Error.Message != planned(t, result, p.Pipeline).Block.Message:
			t.Errorf("run: %s says %q, plan said %q", p.Pipeline, p.Error.Message, planned(t, result, p.Pipeline).Block.Message)
		case p.ExtractMS != nil:
			t.Errorf("run: %s read its source", p.Pipeline)
		}
	}
	if got := mssql.String(one(t, f, "SELECT kept FROM "+f.Table("theirs"))); got != "mine" {
		t.Errorf("the table scoot did not create was changed: %q", got)
	}
	for _, table := range []string{"down_a", "down_b", "no_table", "scoot_load_theirs", "scoot_load_no_table"} {
		if exists(t, f, table) {
			t.Errorf("%s was created for a blocked pipeline", table)
		}
	}
	if !mssql.Null(one(t, f, "SELECT SCHEMA_ID(N'"+missing+"')")) {
		t.Error("the schema was created with create_schemas false")
	}
}

// ownDatabase is a project whose environment is a database of the test's
// own, so the test decides what its state schema is. The source stays the
// binary's database.
func ownDatabase(t *testing.T, f *testdb.Fixture, pipelines map[string]string) (*testdb.OwnDatabase, string) {
	t.Helper()
	srv := testdb.NewDatabase(t)
	projectFile := strings.Replace(f.ProjectFile(), "database: "+testdb.Database()+"\n", "database: "+srv.Database()+"\n", 1)
	if projectFile == f.ProjectFile() {
		t.Fatal("the fixture's project file does not name the test database")
	}
	files := map[string]string{"scoot_project.yaml": projectFile, "sources/src.yaml": f.SourceFile()}
	for name, text := range pipelines {
		files["pipelines/"+name+".yaml"] = text
	}
	return srv, writeProject(t, files)
}

func value(t *testing.T, srv *testdb.OwnDatabase, tsql string) any {
	t.Helper()
	rows, err := srv.Query(context.Background(), tsql)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%s: %v, %v", tsql, rows, err)
	}
	return rows[0][0]
}

func TestPlanTreatsAMissingStateSchemaAsHoldingNoRecords(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	srv, dir := ownDatabase(t, f, map[string]string{
		"fresh":  "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.fresh\nstrategy: full\n",
		"theirs": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.theirs\nstrategy: append\n",
	})
	if _, err := srv.Exec(context.Background(), "CREATE TABLE dbo.theirs (id int)"); err != nil {
		t.Fatal(err)
	}

	result, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.StateSchemaExists {
		t.Error("state_schema_exists is true with no state schema")
	}
	if p := planned(t, result, "fresh"); p.Outcome != engine.PlanWouldRun || !p.FirstRun || p.Target != srv.Database()+".dbo.fresh" {
		t.Errorf("fresh: %+v", p)
	}
	blockedBy(t, result, "theirs", engine.BlockTargetNotManaged)

	// plan never writes: the state schema is still missing.
	if !mssql.Null(value(t, srv, "SELECT SCHEMA_ID(N'_scoot')")) {
		t.Error("plan created the state schema")
	}

	// An empty _scoot schema made ahead of time counts as missing.
	if _, err := srv.Exec(context.Background(), "EXEC(N'CREATE SCHEMA _scoot')"); err != nil {
		t.Fatal(err)
	}
	if result, err := planIn(t, f, dir); err != nil || result.StateSchemaExists {
		t.Errorf("with an empty _scoot schema: state_schema_exists %v, %v", result.StateSchemaExists, err)
	}
}

func migrated(t *testing.T, srv *testdb.OwnDatabase, version int) {
	t.Helper()
	ctx := context.Background()
	// Migrate is scoot's own code, and takes a transaction of scoot's own.
	tx, err := srv.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := state.Migrate(ctx, tx, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Exec(ctx, fmt.Sprintf("UPDATE _scoot.schema_version SET version = %d", version)); err != nil {
		t.Fatal(err)
	}
}

func TestPlanRefusesAStateSchemaNewerThanTheEngine(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	srv, dir := ownDatabase(t, f, map[string]string{"fresh": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.fresh\nstrategy: full\n"})
	migrated(t, srv, 999)

	_, err := planIn(t, f, dir)
	engErr := engineError(t, err, engine.CodeStateSchemaNewer)
	if !strings.Contains(engErr.Message, "999") || !strings.Contains(engErr.Message, fmt.Sprint(state.Version)) {
		t.Errorf("the message does not name both versions: %s", engErr.Message)
	}
}

func TestPlanRefusesAStateSchemaOlderThanTheEngineAndSaysTheNextRunMigratesIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	srv, dir := ownDatabase(t, f, map[string]string{"fresh": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.fresh\nstrategy: full\n"})
	migrated(t, srv, 0)

	_, err := planIn(t, f, dir)
	engErr := engineError(t, err, engine.CodeStateSchemaOlder)
	if !strings.Contains(engErr.Message, "next run") || !strings.Contains(engErr.Message, "migrate") {
		t.Errorf("the message does not say the next run migrates it: %s", engErr.Message)
	}
	if got := mssql.Int(value(t, srv, "SELECT version FROM _scoot.schema_version")); got != 0 {
		t.Errorf("plan migrated the state schema to version %d", got)
	}
}

func TestPlanValidatesTheProjectFirst(t *testing.T) {
	t.Parallel()
	files := runFiles()
	files["pipelines/orders.yaml"] += "nonsense: true\n"
	_, err := local.New(engine.Options{}).Plan(context.Background(), engine.PlanRequest{ProjectDir: writeProject(t, files)})
	if engErr := engineError(t, err, engine.CodeInvalidProject); len(engErr.Problems) != 1 {
		t.Errorf("problems: %+v", engErr.Problems)
	}
}
