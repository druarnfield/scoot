package local_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// oracleQueryPipeline is a full pipeline with an inline query on the Oracle
// source, as a YAML block, and whatever else follows it.
func oracleQueryPipeline(f *testdb.Fixture, query, target, rest string) string {
	return strings.Replace(queryPipeline(f, query, target, "strategy: full\n"+rest), "source: src", "source: ora", 1)
}

// warnings are a planned pipeline's warnings, each as "code column"; one
// without a column or a message fails the test.
func warnings(t *testing.T, p engine.PipelinePlan) []string {
	t.Helper()
	var out []string
	for _, w := range p.Warnings {
		if w.Column == nil || !strings.Contains(w.Message, *w.Column) {
			t.Errorf("%s: a warning that does not name its column: %+v", p.Pipeline, w)
			continue
		}
		out = append(out, string(w.Code)+" "+*w.Column)
	}
	return out
}

// values are the cells of a target's one row with the given ID, each as
// SQL Server prints it; a NULL is "NULL".
func values(t *testing.T, f *testdb.Fixture, target, id string, expressions ...string) []string {
	t.Helper()
	items := make([]string, len(expressions))
	for i, e := range expressions {
		items[i] = "COALESCE(" + e + ", N'NULL')"
	}
	rows := f.Query("SELECT " + strings.Join(items, ", ") + " FROM " + f.Table(target) + " WHERE ID = " + id)
	if len(rows) != 1 {
		t.Fatalf("%s holds %d rows with ID %s, want 1", target, len(rows), id)
	}
	out := make([]string, len(expressions))
	for i, v := range rows[0] {
		out[i] = mssql.String(v)
	}
	return out
}

// The tracer for an Oracle query: the definition comes from the DuckDB type
// of each result column, by the closed table of the spec's section 5, for a
// query and a query_file alike. Each string and each DECIMAL(38,10) carries
// its warning. The query is sent as written, so no read expression is
// applied: a FLOAT and a TIMESTAMP WITH TIME ZONE land as the text Oracle
// printed. A TIMESTAMP(9) is cut to microseconds, and a TIMESTAMP WITH LOCAL
// TIME ZONE selected as it is lands at +00:00.
func TestAnOracleQueryLandsEachDuckDBTypeByTheSpecsTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("EVERY", `ID NUMBER(4) NOT NULL, VC VARCHAR2(20 CHAR), CH CHAR(4), CL CLOB, JS JSON,
		I19 NUMBER(19), N9_2 NUMBER(9,2), N NUMBER, F FLOAT, BF BINARY_FLOAT, BD BINARY_DOUBLE,
		D DATE, T6 TIMESTAMP, T9 TIMESTAMP(9), TL TIMESTAMP WITH LOCAL TIME ZONE, TZ TIMESTAMP WITH TIME ZONE,
		BL BLOB, R RAW(16), RID ROWID`)
	o.Exec("INSERT INTO " + table + ` VALUES (1, 'Zoë Ångström', 'ab', 'a clob', '{"a":1}',
		1234567890123456789, 12.5, 0.12345678905, 1.5, 0.5, 2.5,
		DATE '2024-02-29', TIMESTAMP '2024-02-29 13:45:10.123456', TIMESTAMP '2024-02-29 13:45:10.123456789',
		TIMESTAMP '2024-03-05 12:34:56.123456 +05:00', TIMESTAMP '2024-03-05 12:34:56.123456 +05:00',
		HEXTORAW('00FF10'), HEXTORAW('CAFE'), 'AAAAAAAAAAAAAAAAAB')`)
	// Before 1970, and a fraction that rounding would carry into the next
	// second: both are cut.
	o.Exec("INSERT INTO " + table + ` (ID, T9, TL) VALUES (2, TIMESTAMP '1900-03-05 23:59:59.999999999', TIMESTAMP '1900-03-05 00:00:00.000001 -08:00')`)
	o.Exec("INSERT INTO " + table + " (ID) VALUES (3)")

	query := "SELECT t.*, COUNT(*) OVER () AS \"Rows\", N9_2 * 2 AS DOUBLED, CAST(N AS NUMBER(12,4)) AS N_CAST,\n" +
		"  TO_BINARY_DOUBLE(F) AS F_BD -- the docs' way to a float\n" +
		"FROM " + table + " t"
	dir, vars := oracleProject(t, f, o, map[string]string{
		"written": oracleQueryPipeline(f, query, "written", ""),
		"filed":   "source: ora\nquery_file: gl/every.sql\ntarget: " + f.Table("filed") + "\nstrategy: full\n",
	})
	file := filepath.Join(dir, "queries", "gl", "every.sql")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(query+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	wantDefinition := []engine.DefinitionColumn{
		{Column: "ID", Type: "bigint", Nullable: true},
		{Column: "VC", Type: "nvarchar(4000)", Nullable: true},
		{Column: "CH", Type: "nvarchar(4000)", Nullable: true},
		{Column: "CL", Type: "nvarchar(4000)", Nullable: true},
		{Column: "JS", Type: "nvarchar(max)", Nullable: true},
		{Column: "I19", Type: "decimal(19,0)", Nullable: true},
		{Column: "N9_2", Type: "decimal(9,2)", Nullable: true},
		{Column: "N", Type: "decimal(38,10)", Nullable: true},
		{Column: "F", Type: "nvarchar(4000)", Nullable: true},
		{Column: "BF", Type: "real", Nullable: true},
		{Column: "BD", Type: "float", Nullable: true},
		{Column: "D", Type: "datetime2(6)", Nullable: true},
		{Column: "T6", Type: "datetime2(6)", Nullable: true},
		{Column: "T9", Type: "datetime2(6)", Nullable: true},
		{Column: "TL", Type: "datetimeoffset(6)", Nullable: true},
		{Column: "TZ", Type: "nvarchar(4000)", Nullable: true},
		{Column: "BL", Type: "varbinary(max)", Nullable: true},
		{Column: "R", Type: "varbinary(max)", Nullable: true},
		{Column: "RID", Type: "nvarchar(4000)", Nullable: true},
		{Column: "Rows", Type: "decimal(38,10)", Nullable: true},
		{Column: "DOUBLED", Type: "decimal(38,10)", Nullable: true},
		{Column: "N_CAST", Type: "decimal(12,4)", Nullable: true},
		{Column: "F_BD", Type: "float", Nullable: true},
	}
	wantWarnings := []string{
		"unknown_string_length VC", "unknown_string_length CH", "unknown_string_length CL", "unconstrained_number N",
		"unknown_string_length F", "unknown_string_length TZ", "unknown_string_length RID",
		"unconstrained_number Rows", "unconstrained_number DOUBLED",
	}
	plan, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"written", "filed"} {
		p := planned(t, plan, name)
		if p.Outcome != engine.PlanWouldRun || !p.FirstRun {
			t.Fatalf("%s: outcome %s, block %+v", name, p.Outcome, p.Block)
		}
		if !reflect.DeepEqual(p.Definition, wantDefinition) {
			t.Errorf("%s: definition:\n got %+v\nwant %+v", name, p.Definition, wantDefinition)
		}
		if got := warnings(t, p); !reflect.DeepEqual(got, wantWarnings) {
			t.Errorf("%s: warnings:\n got %q\nwant %q", name, got, wantWarnings)
		}
	}
	if plan.Summary.Warnings != 2*len(wantWarnings) || plan.Summary.WouldRun != 2 || plan.Summary.Blocked != 0 {
		t.Errorf("summary %+v, want two that would run and %d warnings", plan.Summary, 2*len(wantWarnings))
	}

	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)

	wantColumns := make([]string, len(wantDefinition))
	for i, c := range wantDefinition {
		wantColumns[i] = c.Column + " " + c.Type + " NULL"
	}
	for _, target := range []string{"written", "filed"} {
		if got := targetColumns(t, f, target); !reflect.DeepEqual(got, wantColumns) {
			t.Errorf("%s: target columns:\n got %q\nwant %q", target, got, wantColumns)
		}
		got := values(t, f, target, "1",
			"VC", "CONCAT(CH, N'|')", "CL", "JS", "CONVERT(nvarchar(40), I19)", "CONVERT(nvarchar(40), N9_2)", "CONVERT(nvarchar(60), N)",
			"F", "CONVERT(nvarchar(40), BF)", "CONVERT(nvarchar(40), BD)",
			"CONVERT(nvarchar(40), D, 121)", "CONVERT(nvarchar(40), T6, 121)", "CONVERT(nvarchar(40), T9, 121)", "CONVERT(nvarchar(40), TL, 121)", "TZ",
			"CONVERT(nvarchar(40), BL, 2)", "CONVERT(nvarchar(40), R, 2)", "RID",
			"CONVERT(nvarchar(60), [Rows])", "CONVERT(nvarchar(60), DOUBLED)", "CONVERT(nvarchar(40), N_CAST)", "CONVERT(nvarchar(40), F_BD)")
		want := []string{
			"Zoë Ångström", "ab  |", "a clob", `{"a":1}`, "1234567890123456789", "12.50", "0.1234567891",
			"1.5", "0.5", "2.5",
			"2024-02-29 00:00:00.000000", "2024-02-29 13:45:10.123456", "2024-02-29 13:45:10.123456", "2024-03-05 07:34:56.123456 +00:00",
			"2024-03-05 12:34:56.123456000+05:00",
			"00FF10", "CAFE", "AAAAAAAAAAAAAAAAAB",
			"3.0000000000", "25.0000000000", "0.1235", "1.5",
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: row 1:\n got %q\nwant %q", target, got, want)
		}
		got = values(t, f, target, "2", "CONVERT(nvarchar(40), T9, 121)", "CONVERT(nvarchar(40), TL, 121)", "VC")
		if want := []string{"1900-03-05 23:59:59.999999", "1900-03-05 08:00:00.000001 +00:00", "NULL"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: row 2: got %q, want %q", target, got, want)
		}
		got = values(t, f, target, "3", "JS", "CONVERT(nvarchar(40), T9, 121)", "CONVERT(nvarchar(40), TL, 121)", "CONVERT(nvarchar(40), BL, 2)", "CONVERT(nvarchar(40), N)")
		if want := []string{"NULL", "NULL", "NULL", "NULL", "NULL"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: row 3: got %q, want every cell NULL", target, got)
		}
	}
}

// A column override replaces any cell of the table and silences the
// column's warning: a FLOAT that arrived as text lands as a float, a string
// takes its declared length, a COUNT its integer type. The columns left
// alone keep their warnings.
func TestAColumnOverrideOnAnOracleQueryReplacesTheTypeAndSilencesTheWarning(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("RATES", "ID NUMBER(4), NAME VARCHAR2(20 CHAR), NOTE VARCHAR2(20 CHAR), RATE FLOAT, AMOUNT NUMBER")
	o.Exec("INSERT INTO " + table + " VALUES (1, 'Zoë', 'kept', 0.125, 2.5)")
	dir, vars := oracleProject(t, f, o, map[string]string{"rates": oracleQueryPipeline(f,
		"SELECT ID, NAME, NOTE, RATE, AMOUNT, COUNT(*) OVER () AS LINES, AMOUNT * 2 AS TWICE FROM "+table, "rates", `columns:
  name: {type: nvarchar(20), nullable: false}
  rate: {type: float}
  lines: {type: int}
  amount: {nullable: true}
`)})

	plan, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, plan, "rates")
	if got, want := warnings(t, p), []string{"unknown_string_length NOTE", "unconstrained_number TWICE"}; p.Outcome != engine.PlanWouldRun || !reflect.DeepEqual(got, want) {
		t.Errorf("outcome %s, block %+v, warnings %q, want %q", p.Outcome, p.Block, got, want)
	}

	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)
	wantColumns := []string{"ID bigint NULL", "NAME nvarchar(20) NOT NULL", "NOTE nvarchar(4000) NULL", "RATE float NULL",
		"AMOUNT decimal(38,10) NULL", "LINES int NULL", "TWICE decimal(38,10) NULL"}
	if got := targetColumns(t, f, "rates"); !reflect.DeepEqual(got, wantColumns) {
		t.Errorf("target columns:\n got %q\nwant %q", got, wantColumns)
	}
	got := values(t, f, "rates", "1", "NAME", "CONVERT(nvarchar(40), RATE)", "CONVERT(nvarchar(40), LINES)", "CONVERT(nvarchar(40), TWICE)")
	if want := []string{"Zoë", "0.125", "1", "5.0000000000"}; !reflect.DeepEqual(got, want) {
		t.Errorf("row: got %q, want %q", got, want)
	}
}

// Plan describes an Oracle query and reads none of its rows: this one fails
// on its first row, which only the run meets.
func TestPlanOfAnOracleQueryReadsNoSourceRow(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("LINES", "ID NUMBER(4)")
	o.Exec("INSERT INTO " + table + " VALUES (7)")
	dir, vars := oracleProject(t, f, o, map[string]string{"ratios": oracleQueryPipeline(f,
		"SELECT ID, 1 / (ID - ID) AS RATIO FROM "+table, "ratios", "")})

	plan, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, plan, "ratios")
	want := []engine.DefinitionColumn{{Column: "ID", Type: "bigint", Nullable: true}, {Column: "RATIO", Type: "decimal(38,10)", Nullable: true}}
	if p.Outcome != engine.PlanWouldRun || !reflect.DeepEqual(p.Definition, want) {
		t.Errorf("outcome %s, block %+v, definition %+v", p.Outcome, p.Block, p.Definition)
	}

	result, err := oracleRun(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	if message := failedWith(t, result, engine.FailExtractFailed); !strings.Contains(message, "ORA-01476") {
		t.Errorf("the run's error does not carry Oracle's: %s", message)
	}
	if exists(t, f, "ratios") {
		t.Error("the failed run left a target")
	}
}

// What plan blocks, run fails with the same code, and no target is made. An
// INTERVAL of either kind and an XMLTYPE selected as they are are refused
// under Oracle's name for the type when the query is opened; a query Oracle
// cannot describe is source_metadata_failed with its own words.
func TestAnOracleQueryThatCannotGiveADefinitionBlocksInPlanAndFailsInRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("ODD", "ID NUMBER(4), IYM INTERVAL YEAR TO MONTH, IDS INTERVAL DAY TO SECOND, X XMLTYPE")
	o.Exec("INSERT INTO " + table + " (ID, IYM, IDS) VALUES (1, INTERVAL '1-2' YEAR TO MONTH, INTERVAL '3 04:05:06.5' DAY TO SECOND)")
	dir, vars := oracleProject(t, f, o, map[string]string{
		"spans":     oracleQueryPipeline(f, "SELECT ID, IYM, IDS, SYSDATE - SYSDATE AS NO_SPAN FROM "+table, "spans", ""),
		"overrode":  oracleQueryPipeline(f, "SELECT ID, IYM FROM "+table, "overrode", "columns:\n  IYM: {type: nvarchar(40)}\n"),
		"xml":       oracleQueryPipeline(f, "SELECT ID, X FROM "+table, "xml", ""),
		"missing":   oracleQueryPipeline(f, "SELECT ID FROM "+o.Table("NO_SUCH_TABLE"), "missing", ""),
		"semicolon": oracleQueryPipeline(f, "SELECT ID FROM "+table+";", "semicolon", ""),
		"twice":     oracleQueryPipeline(f, "SELECT ID, ID AS \"id\" FROM "+table, "twice", ""),
	})

	type want struct {
		pipeline string
		code     engine.PipelineErrorCode
		says     []string
	}
	wants := []want{
		{"spans", engine.BlockRefusedType, []string{"the query has types scoot cannot carry", "column IYM is INTERVAL YEAR TO MONTH,", "column IDS is INTERVAL DAY TO SECOND;", "cast or drop the column in a query"}},
		{"overrode", engine.BlockRefusedType, []string{"column IYM is INTERVAL YEAR TO MONTH;"}},
		{"xml", engine.BlockRefusedType, []string{"column X is XMLTYPE;", "cast or drop the column in a query"}},
		{"missing", engine.BlockSourceMetadataFailed, []string{"ORA-00942"}},
		{"semicolon", engine.BlockSourceMetadataFailed, []string{"semicolon"}},
		{"twice", engine.BlockSourceMetadataFailed, []string{"duplicate column name"}},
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

// The spec's last "not run" for an Oracle query: an override of a date type
// on a column that arrived as text converts the text in DuckDB. A
// time-zone timestamp is better converted in the query, as the spec says.
func TestADateOverrideOnAnOracleQueryColumnThatArrivedAsText(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("DAYS", "ID NUMBER(4), D DATE, TZ TIMESTAMP WITH TIME ZONE")
	o.Exec("INSERT INTO " + table + " VALUES (1, DATE '2024-02-29', TIMESTAMP '2024-03-05 12:34:56.123456 +05:00')")
	o.Exec("INSERT INTO " + table + " VALUES (2, NULL, NULL)")
	dir, vars := oracleProject(t, f, o, map[string]string{"days": oracleQueryPipeline(f,
		"SELECT ID, TO_CHAR(D, 'YYYY-MM-DD') AS DAY, TO_CHAR(D, 'YYYY-MM-DD HH24:MI:SS') AS MOMENT, TZ FROM "+table, "days", `columns:
  DAY: {type: date}
  MOMENT: {type: datetime2(0)}
  TZ: {type: datetime2(6)}
`)})

	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)
	wantColumns := []string{"ID bigint NULL", "DAY date NULL", "MOMENT datetime2(0) NULL", "TZ datetime2(6) NULL"}
	if got := targetColumns(t, f, "days"); !reflect.DeepEqual(got, wantColumns) {
		t.Errorf("target columns:\n got %q\nwant %q", got, wantColumns)
	}
	got := values(t, f, "days", "1", "CONVERT(nvarchar(40), DAY, 23)", "CONVERT(nvarchar(40), MOMENT, 121)", "CONVERT(nvarchar(40), TZ, 121)")
	// Measured, DuckDB v2.0.1: the text of a TIMESTAMP WITH TIME ZONE keeps
	// the wall clock Oracle printed, and its offset is dropped, not applied.
	if want := []string{"2024-02-29", "2024-02-29 00:00:00", "2024-03-05 12:34:56.123456"}; !reflect.DeepEqual(got, want) {
		t.Errorf("row 1: got %q, want %q", got, want)
	}
	if got := values(t, f, "days", "2", "CONVERT(nvarchar(40), DAY, 23)", "CONVERT(nvarchar(40), TZ, 121)"); !reflect.DeepEqual(got, []string{"NULL", "NULL"}) {
		t.Errorf("row 2: got %q, want NULLs", got)
	}
}

// What a query's author meets with a TIMESTAMP(7-9) WITH LOCAL TIME ZONE
// selected as it is: it plans as datetimeoffset(6) and loads, cut to
// microseconds. It failed the read through the extension; go-ora does not
// report a timestamp's digits, so the failure cannot be kept (the Go drivers
// spec #209, allowed difference 2).
func TestAnOracleQuerysLocalTimeZoneTimestampPastMicrosecondsIsCut(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("SEEN", "ID NUMBER(4), TL9 TIMESTAMP(9) WITH LOCAL TIME ZONE")
	o.Exec("INSERT INTO " + table + " VALUES (1, TIMESTAMP '2024-03-05 12:34:56.123456789 +05:00')")
	dir, vars := oracleProject(t, f, o, map[string]string{"seen": oracleQueryPipeline(f, "SELECT ID, TL9 FROM "+table, "seen", "")})

	plan, err := oraclePlan(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.DefinitionColumn{{Column: "ID", Type: "bigint", Nullable: true}, {Column: "TL9", Type: "datetimeoffset(6)", Nullable: true}}
	if p := planned(t, plan, "seen"); p.Outcome != engine.PlanWouldRun || !reflect.DeepEqual(p.Definition, want) {
		t.Errorf("outcome %s, block %+v, definition %+v", p.Outcome, p.Block, p.Definition)
	}
	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)
	if got := values(t, f, "seen", "1", "CONVERT(nvarchar(40), TL9, 121)"); !reflect.DeepEqual(got, []string{"2024-03-05 07:34:56.123456 +00:00"}) {
		t.Errorf("got %q, want the value at +00:00, cut to microseconds", got)
	}
}
