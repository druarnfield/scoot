package local_test

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// oracleProject writes the fixture's project with one source, `ora`, on the
// Oracle test database, and returns it with the variables its files refer
// to.
func oracleProject(t *testing.T, f *testdb.Fixture, o *testdb.OracleFixture, pipelines map[string]string, sources ...map[string]string) (string, map[string]string) {
	t.Helper()
	files := map[string]string{
		"scoot_project.yaml": f.ProjectFile(),
		"sources/ora.yaml":   o.SourceFile(),
	}
	for name, text := range pipelines {
		files["pipelines/"+name+".yaml"] = text
	}
	for _, more := range sources {
		for name, text := range more {
			files["sources/"+name+".yaml"] = text
		}
	}
	vars := f.Env()
	maps.Copy(vars, o.Env())
	return writeProject(t, files), vars
}

func oraclePipeline(f *testdb.Fixture, table, target string) string {
	return fmt.Sprintf("source: ora\ntable: %s\ntarget: %s\nstrategy: full\n", table, f.Table(target))
}

func oracleRun(t *testing.T, vars map[string]string, dir string) (engine.RunResult, error) {
	t.Helper()
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(vars)})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return eng.Run(ctx, engine.RunRequest{ProjectDir: dir})
}

func oraclePlan(t *testing.T, vars map[string]string, dir string) (engine.PlanResult, error) {
	t.Helper()
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(vars)})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return eng.Plan(ctx, engine.PlanRequest{ProjectDir: dir})
}

// everySucceeded fails the test unless every pipeline of the run succeeded.
func everySucceeded(t *testing.T, result engine.RunResult, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range result.Pipelines {
		if p.Error != nil {
			t.Fatalf("%s failed: %s: %s", p.Pipeline, p.Error.Code, p.Error.Message)
		}
	}
	if result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("outcome %s", result.Outcome)
	}
}

// targetColumns is a target's columns as SQL Server holds them: name, type
// as the DDL writes it, nullability.
func targetColumns(t *testing.T, f *testdb.Fixture, table string) []string {
	t.Helper()
	rows := f.Query(`SELECT c.name, t.name AS type_name, CAST(c.max_length AS int) AS len, CAST(c.precision AS int) AS p, CAST(c.scale AS int) AS s, c.is_nullable
FROM sys.columns c JOIN sys.types t ON t.user_type_id = c.user_type_id
WHERE c.object_id = OBJECT_ID(N'` + f.Table(table) + `') ORDER BY c.column_id`)
	var out []string
	for _, r := range rows {
		typ, length, precision, scale := mssql.String(r[1]), mssql.Int(r[2]), mssql.Int(r[3]), mssql.Int(r[4])
		switch typ {
		case "nvarchar", "nchar":
			if length > 0 {
				length /= 2
			}
			fallthrough
		case "varchar", "varbinary":
			if length < 0 {
				typ += "(max)"
			} else {
				typ += fmt.Sprintf("(%d)", length)
			}
		case "decimal":
			typ += fmt.Sprintf("(%d,%d)", precision, scale)
		case "datetime2", "datetimeoffset":
			typ += fmt.Sprintf("(%d)", scale)
		}
		null := "NULL"
		if !mssql.Bool(r[5]) {
			null = "NOT NULL"
		}
		out = append(out, mssql.String(r[0])+" "+typ+" "+null)
	}
	return out
}

// The tracer: a table pipeline on an Oracle source creates its target with
// Oracle's names, upper-case where Oracle upper-cased them, and loads the
// rows.
func TestAnOracleTableLoadsIntoATargetWithOraclesNames(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("ORDERS", `order_id NUMBER(10) NOT NULL, customer VARCHAR2(40 CHAR), "Mixed Case" NUMBER(9,2)`)
	o.Exec("INSERT INTO " + table + " VALUES (1, 'Zoë Ångström', 12.5)")
	o.Exec("INSERT INTO " + table + " VALUES (2, NULL, -0.01)")
	// The pipeline names the table as Oracle's SQL would: without quotes,
	// in any case.
	dir, vars := oracleProject(t, f, o, map[string]string{"orders": oraclePipeline(f, strings.ToLower(table), "orders")})

	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)

	want := []string{"ORDER_ID bigint NULL", "CUSTOMER nvarchar(40) NULL", "Mixed Case decimal(9,2) NULL"}
	if got := targetColumns(t, f, "orders"); !reflect.DeepEqual(got, want) {
		t.Errorf("target columns:\n got %q\nwant %q", got, want)
	}
	rows := f.Query("SELECT ORDER_ID, CUSTOMER, CONVERT(varchar(20), [Mixed Case]) FROM " + f.Table("orders") + " ORDER BY ORDER_ID")
	if len(rows) != 2 || mssql.Int(rows[0][0]) != 1 || mssql.String(rows[0][1]) != "Zoë Ångström" || mssql.String(rows[0][2]) != "12.50" ||
		!mssql.Null(rows[1][1]) || mssql.String(rows[1][2]) != "-0.01" {
		t.Errorf("rows: %v", rows)
	}
	if p := result.Pipelines[0]; p.RowsExtracted == nil || *p.RowsExtracted != 2 || p.RowsInserted == nil || *p.RowsInserted != 2 {
		t.Errorf("counts: %+v", p)
	}
}

// Plan reads an Oracle table's metadata only: the view read here fails on
// its first row. A NUMBER with no precision lands as decimal(38,10) with the
// warning on its column.
func TestPlanOfAnOracleTableWarnsOfANumberWithNoPrecision(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("LINES", "LINE_ID NUMBER(12) NOT NULL, AMOUNT NUMBER, BOOKED DATE, SEEN TIMESTAMP(9) WITH LOCAL TIME ZONE")
	o.Exec("INSERT INTO " + table + " VALUES (1, 1.5, DATE '2024-02-29', NULL)")
	view := o.Table("LINES_V")
	// Any row read from this view divides by zero.
	o.Admin("CREATE VIEW " + view + " AS SELECT l.*, 1 / (LINE_ID - LINE_ID) AS BOOM FROM " + table + " l")
	o.Dropping("VIEW " + view)
	dir, vars := oracleProject(t, f, o, map[string]string{"lines": oraclePipeline(f, view, "lines")})

	result, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, result, "lines")
	if p.Outcome != engine.PlanWouldRun || p.Action == nil || *p.Action != engine.ActionCreateTable || !p.FirstRun {
		t.Fatalf("lines: %+v (block %+v)", p, p.Block)
	}
	want := []engine.DefinitionColumn{
		{Column: "LINE_ID", Type: "bigint", Nullable: true},
		{Column: "AMOUNT", Type: "decimal(38,10)", Nullable: true},
		{Column: "BOOKED", Type: "datetime2(0)", Nullable: true},
		{Column: "SEEN", Type: "datetimeoffset(6)", Nullable: true},
		{Column: "BOOM", Type: "decimal(38,10)", Nullable: true},
	}
	if !reflect.DeepEqual(p.Definition, want) {
		t.Errorf("definition:\n got %+v\nwant %+v", p.Definition, want)
	}
	var warned []string
	for _, w := range p.Warnings {
		if w.Code != engine.WarnUnconstrainedNumber || w.Column == nil {
			t.Errorf("warning: %+v", w)
			continue
		}
		warned = append(warned, *w.Column)
	}
	if !reflect.DeepEqual(warned, []string{"AMOUNT", "BOOM"}) || result.Summary.Warnings != 2 {
		t.Errorf("warned columns %v, summary %+v; want AMOUNT and BOOM", warned, result.Summary)
	}
	if exists(t, f, "lines") {
		t.Error("plan created the target")
	}
}

// What plan blocks, run fails with the same code, and the target is never
// created.
func TestAnOracleSourceThatCannotGiveADefinitionBlocksInPlanAndFailsInRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	refused := o.CreateTable("REFUSED", `ID NUMBER(10), TZ TIMESTAMP WITH TIME ZONE, IYM INTERVAL YEAR TO MONTH,
		IDS INTERVAL DAY TO SECOND, BF BFILE, URID UROWID`)
	typ := o.Table("ADDR")
	o.Admin("CREATE TYPE " + typ + " AS OBJECT (STREET VARCHAR2(10))")
	o.Dropping("TYPE " + typ)
	object := o.CreateTable("OBJ", "ID NUMBER(10), HOME "+typ)
	// A user who can connect and has no privilege on the table.
	user := o.Name("U")
	password := "Pw_" + f.Schema
	o.Admin(fmt.Sprintf(`CREATE USER %s IDENTIFIED BY "%s"`, user, password))
	o.Dropping("USER " + user + " CASCADE")
	o.Admin("GRANT CREATE SESSION TO " + user)
	seen := o.CreateTable("SEEN", "ID NUMBER(10)")

	stranger := strings.NewReplacer("{env: "+testdb.EnvOracleUser+"}", user, testdb.EnvOraclePassword, "STRANGER_PASSWORD").Replace(o.SourceFile())
	down := strings.Replace(o.SourceFile(), "{env: "+testdb.EnvOraclePort+"}", "1", 1)
	pipelines := map[string]string{
		"refused":   oraclePipeline(f, refused, "refused"),
		"object":    oraclePipeline(f, object, "object"),
		"missing":   oraclePipeline(f, o.Table("NO_SUCH_TABLE"), "missing"),
		"three":     oraclePipeline(f, "A.B.C", "three"),
		"unseen":    fmt.Sprintf("source: stranger\ntable: %s\ntarget: %s\nstrategy: full\n", seen, f.Table("unseen")),
		"elsewhere": fmt.Sprintf("source: down\ntable: %s\ntarget: %s\nstrategy: full\n", seen, f.Table("elsewhere")),
	}
	// A VECTOR exists from Oracle 23ai on.
	if o.Version() >= 23 {
		pipelines["vector"] = oraclePipeline(f, o.CreateTable("VEC", "ID NUMBER(10), V VECTOR(3, FLOAT32)"), "vector")
	}
	dir, vars := oracleProject(t, f, o, pipelines, map[string]string{"stranger": stranger, "down": down})
	vars["STRANGER_PASSWORD"] = password

	type want struct {
		pipeline string
		code     engine.PipelineErrorCode
		says     []string
	}
	wants := []want{
		{"refused", engine.BlockRefusedType, []string{
			"TZ is TIMESTAMP(6) WITH TIME ZONE", "IYM is INTERVAL YEAR(2) TO MONTH", "IDS is INTERVAL DAY(2) TO SECOND(6)",
			"BF is BFILE", "URID is UROWID", "cast or drop the column in a query"}},
		{"object", engine.BlockRefusedType, []string{"HOME is " + typ}},
		{"missing", engine.BlockSourceMetadataFailed, []string{"NO_SUCH_TABLE", "does not exist on the source, or the user has no privilege on it"}},
		{"three", engine.BlockSourceMetadataFailed, []string{"A.B.C", "SCHEMA.TABLE"}},
		{"unseen", engine.BlockSourceMetadataFailed, []string{"stranger", "does not exist on the source, or the user has no privilege on it"}},
		{"elsewhere", engine.BlockSourceUnreachable, []string{"down"}},
	}
	if _, has := pipelines["vector"]; has {
		wants = append(wants, want{"vector", engine.BlockRefusedType, []string{"V is VECTOR"}})
	}

	planResult, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range wants {
		p := blockedBy(t, planResult, want.pipeline, want.code)
		for _, text := range want.says {
			if p.Block != nil && !strings.Contains(p.Block.Message, text) {
				t.Errorf("plan, %s: the message does not say %q: %s", want.pipeline, text, p.Block.Message)
			}
		}
	}

	runResult, err := oracleRun(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range wants {
		var got *engine.PipelineError
		for _, p := range runResult.Pipelines {
			if p.Pipeline == want.pipeline {
				got = p.Error
			}
		}
		if got == nil || got.Code != want.code {
			t.Errorf("run, %s: error %+v, want %s", want.pipeline, got, want.code)
			continue
		}
		for _, text := range want.says {
			if !strings.Contains(got.Message, text) {
				t.Errorf("run, %s: the message does not say %q: %s", want.pipeline, text, got.Message)
			}
		}
		if exists(t, f, want.pipeline) {
			t.Errorf("run, %s: the target was created", want.pipeline)
		}
	}
}

// A TIMESTAMP(7-9) is read as the text Oracle printed and never relabelled.
// A value there that is not a date SQL Server can hold is an unloadable
// date for the check before writing, which shows it as Oracle printed it;
// the target is untouched.
func TestAnOracleTimestampReadAsTextThatIsNoLoadableDateFailsTheCheck(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	cases := []struct {
		name, typ, value, says string
	}{
		// 1500 was a leap year in the Julian calendar Oracle uses before
		// 1582, and is not one in the calendar SQL Server uses.
		{"LEAP", "TIMESTAMP(7)", "TIMESTAMP '1500-02-29 12:00:00.1234567'", "1500-02-29 12:00:00.123456700"},
		{"BC", "TIMESTAMP(9)", "TO_TIMESTAMP('-0044-03-15 12:00:00.123456789', 'SYYYY-MM-DD HH24:MI:SS.FF9')", "-0044-03-15 12:00:00.123456789"},
		{"BC_LOCAL", "TIMESTAMP(9) WITH LOCAL TIME ZONE",
			"FROM_TZ(TO_TIMESTAMP('-0044-03-15 12:00:00.123456789', 'SYYYY-MM-DD HH24:MI:SS.FF9'), '+00:00')", "-0044-03-15 12:00:00.123456789"},
	}
	pipelines := map[string]string{}
	for _, c := range cases {
		table := o.CreateTable(c.name, "ID NUMBER(4), WHEN_AT "+c.typ)
		o.Exec("INSERT INTO " + table + " VALUES (1, TIMESTAMP '2020-06-15 01:02:03.123456789')")
		o.Exec("INSERT INTO " + table + " VALUES (2, " + c.value + ")")
		pipelines[strings.ToLower(c.name)] = oraclePipeline(f, table, strings.ToLower(c.name))
	}
	dir, vars := oracleProject(t, f, o, pipelines)

	result, err := oracleRun(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		name := strings.ToLower(c.name)
		var got *engine.PipelineError
		for _, p := range result.Pipelines {
			if p.Pipeline == name {
				got = p.Error
			}
		}
		if got == nil || got.Code != engine.FailCheckFailed {
			t.Errorf("%s: error %+v, want check_failed", name, got)
			continue
		}
		for _, text := range []string{"column WHEN_AT is ", "and 1 row holds an Oracle date the calendar SQL Server uses does not have", ": " + c.says + ";"} {
			if !strings.Contains(got.Message, text) {
				t.Errorf("%s: the message does not say %q: %s", name, text, got.Message)
			}
		}
		if exists(t, f, name) {
			t.Errorf("%s: the target was created", name)
		}
	}
}

// extensionsWithout is a copy of the extension directory lacking one
// extension.
func extensionsWithout(t *testing.T, missing string) string {
	t.Helper()
	from, _ := testdb.ExtensionDir()
	to := t.TempDir()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		switch {
		case d.IsDir():
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		case strings.HasPrefix(d.Name(), missing+"."):
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return to
}

// oracle_scanner is loaded only when a selected pipeline uses an Oracle
// source: an image without it still plans and runs every other pipeline, and
// fails naming it, and the version the lock expects, when one is selected.
func TestOracleScannerIsLoadedOnlyWhenASelectedPipelineUsesAnOracleSource(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	f.Exec("CREATE TABLE " + f.Table("orders_src") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("orders_src") + " VALUES (1)")
	table := o.CreateTable("LINES", "ID NUMBER(10)")
	dir, vars := oracleProject(t, f, o, map[string]string{
		"from_mssql":  fullPipeline(f, "orders_src", "from_mssql"),
		"from_oracle": oraclePipeline(f, table, "from_oracle"),
	}, map[string]string{"src": f.SourceFile()})
	vars[engine.EnvExtensionDir] = extensionsWithout(t, "oracle_scanner")
	var eng engine.Engine = local.New(engine.Options{LookupEnv: env(vars)})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	planResult, err := eng.Plan(ctx, engine.PlanRequest{ProjectDir: dir, Select: []string{"from_mssql"}})
	if err != nil {
		t.Fatalf("plan of the SQL Server pipeline alone: %v", err)
	}
	if p := planned(t, planResult, "from_mssql"); p.Outcome != engine.PlanWouldRun {
		t.Errorf("plan: %+v (block %+v)", p, p.Block)
	}
	runResult, err := eng.Run(ctx, engine.RunRequest{ProjectDir: dir, Select: []string{"from_mssql"}})
	everySucceeded(t, runResult, err)

	_, planErr := eng.Plan(ctx, engine.PlanRequest{ProjectDir: dir})
	_, runErr := eng.Run(ctx, engine.RunRequest{ProjectDir: dir, Select: []string{"from_oracle"}})
	for _, err := range []error{planErr, runErr} {
		e := engineError(t, err, engine.CodeExtensionUnavailable)
		for _, want := range []string{"oracle_scanner", "expected 0.9.0", "found no file"} {
			if !strings.Contains(e.Message, want) {
				t.Errorf("message %q does not say %q", e.Message, want)
			}
		}
	}
	if exists(t, f, "from_oracle") {
		t.Error("the Oracle pipeline's target was created")
	}
}

// At debug a run says every statement it sends, not only SQL Server's: the
// SELECT Oracle is sent, and the statements DuckDB runs over the staged
// extract for the check.
func TestOracleAndDuckDBStatementsAppearAtDebug(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("TRACED", `order_id NUMBER(10) NOT NULL, customer VARCHAR2(40 CHAR)`)
	o.Exec("INSERT INTO " + table + " VALUES (1, 'a')")
	dir, vars := oracleProject(t, f, o, map[string]string{"traced": oraclePipeline(f, table, "traced")})

	sink := &events{}
	eng := local.New(engine.Options{LookupEnv: env(vars), Sink: sink, MinLevel: engine.LevelDebug})
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	everySucceeded(t, result, err)

	var toOracle, inDuckDB bool
	for _, ev := range sink.list {
		if ev.Event != engine.EventLog || ev.Level != engine.LevelDebug {
			continue
		}
		if strings.HasPrefix(ev.Message, "SELECT ") && strings.Contains(ev.Message, `"ORDER_ID"`) && strings.Contains(ev.Message, "TRACED") &&
			!strings.Contains(ev.Message, "[") {
			toOracle = true
		}
		if strings.Contains(ev.Message, "count(*) FILTER") && strings.Contains(ev.Message, "stage_") {
			inDuckDB = true
		}
	}
	if !toOracle || !inDuckDB {
		t.Errorf("debug events: the SELECT sent to Oracle %t, the check's statement in DuckDB %t; want both", toOracle, inDuckDB)
	}
}
