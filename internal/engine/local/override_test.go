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

// liveColumns is a table's columns as SQL Server holds them, one a line:
// name, type, collation, nullability.
func liveColumns(t *testing.T, query func(string) [][]any, database, table string) []string {
	t.Helper()
	var out []string
	for _, row := range query(fmt.Sprintf(`SELECT c.name AS col, t.name AS typ, CAST(c.max_length AS int) AS len, CAST(c.precision AS int) AS prec, CAST(c.scale AS int) AS scale,
		COALESCE(c.collation_name, N'-') AS collation, c.is_nullable
		FROM %[1]s.sys.columns c JOIN %[1]s.sys.types t ON t.user_type_id = c.user_type_id
		WHERE c.object_id = OBJECT_ID(N'%[1]s.%[2]s') ORDER BY c.column_id`, sqltext.Bracket(database), table)) {
		null := "NULL"
		if !mssql.Bool(row[6]) {
			null = "NOT NULL"
		}
		out = append(out, fmt.Sprintf("%s %s(%d,%d,%d) %s %s", mssql.String(row[0]), mssql.String(row[1]),
			mssql.Int(row[2]), mssql.Int(row[3]), mssql.Int(row[4]), mssql.String(row[5]), null))
	}
	return out
}

// The step 1 spec, section 5 "Column overrides": the target column is what
// the pipeline declares, in the extract's spelling, and the extract is
// converted to it; only the listed columns change.
func TestColumnOverridesDeclareTheTargetColumnsAndConvertTheExtract(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := f.Table("sales_src")
	f.Exec("CREATE TABLE " + src + ` (Id int NULL, Amount decimal(18,4) NULL, [Customer Name] nvarchar(40) NULL,
		qty nvarchar(10) NULL, placed nvarchar(30) NULL, price float NULL, seen datetime2(6) NULL,
		code varchar(10) COLLATE Greek_CI_AS NULL, kept varchar(10) COLLATE Greek_CI_AS NULL, untouched decimal(18,4) NULL)`)
	f.Exec("INSERT INTO " + src + ` VALUES
		(1, 12.3450, N'Zoë', N'42', N'2024-02-29', 2.25, '2024-02-29 13:45:10.123456', 'abc', N'αβγ', 12.3450),
		(2, -0.0050, N'café', N'-7', N'1999-12-31', -2.35, '2024-02-29 13:45:10.999600', 'xyz', N'Ω', -0.0050),
		(3, 99.9949, N'', NULL, NULL, NULL, NULL, NULL, NULL, NULL)`)
	dir := projectOf(t, f, map[string]string{"sales": fullPipeline(f, "sales_src", "sales") + `columns:
  ID: {nullable: false}
  amount: {type: "decimal(10, 2)"}
  customer name: {type: varchar(40), nullable: false}
  QTY: {type: int}
  placed: {type: date}
  price: {type: "decimal(9,1)", nullable: true}
  seen: {type: datetime2(3)}
  code: {type: varchar(10)}
`})

	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	// Everything shown uses the extract's spelling, and an overridden
	// varchar shows as a plain type.
	wantDefinition := []engine.DefinitionColumn{
		{Column: "Id", Type: "int", Nullable: false},
		{Column: "Amount", Type: "decimal(10,2)", Nullable: true},
		{Column: "Customer Name", Type: "varchar(40)", Nullable: false},
		{Column: "qty", Type: "int", Nullable: true},
		{Column: "placed", Type: "date", Nullable: true},
		{Column: "price", Type: "decimal(9,1)", Nullable: true},
		{Column: "seen", Type: "datetime2(3)", Nullable: true},
		{Column: "code", Type: "varchar(10)", Nullable: true},
		{Column: "kept", Type: "varchar(10) COLLATE Greek_CI_AS", Nullable: true},
		{Column: "untouched", Type: "decimal(18,4)", Nullable: true},
	}
	if p := planned(t, plan, "sales"); p.Outcome != engine.PlanWouldRun || !reflect.DeepEqual(p.Definition, wantDefinition) {
		t.Errorf("the plan: outcome %s, block %+v, definition:\n%+v\nwant:\n%+v", p.Outcome, p.Block, p.Definition, wantDefinition)
	}

	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)

	// The target is what the pipeline declares: an overridden varchar takes
	// the database's default collation, a carried one keeps its source's.
	wantColumns := []string{
		"Id int(4,10,0) - NOT NULL",
		"Amount decimal(9,10,2) - NULL",
		"Customer Name varchar(40,0,0) " + cp1252 + " NOT NULL",
		"qty int(4,10,0) - NULL",
		"placed date(3,10,0) - NULL",
		"price decimal(5,9,1) - NULL",
		"seen datetime2(7,23,3) - NULL",
		"code varchar(10,0,0) " + cp1252 + " NULL",
		"kept varchar(10,0,0) Greek_CI_AS NULL",
		"untouched decimal(9,18,4) - NULL",
	}
	if got := liveColumns(t, f.Query, testdb.Database(), f.Table("sales")); !reflect.DeepEqual(got, wantColumns) {
		t.Errorf("the target's columns:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantColumns, "\n"))
	}

	// The values were converted: a narrower scale or precision rounds.
	var got []string
	for _, row := range f.Query(`SELECT CONCAT_WS(N'|', Id, CONVERT(nvarchar(40), Amount), [Customer Name], COALESCE(CONVERT(nvarchar(20), qty), N'NULL'),
		COALESCE(CONVERT(nvarchar(20), placed, 23), N'NULL'), COALESCE(CONVERT(nvarchar(20), price), N'NULL'),
		COALESCE(CONVERT(nvarchar(30), seen, 121), N'NULL'), COALESCE(code, 'NULL'), COALESCE(CONVERT(nvarchar(40), untouched), N'NULL'))
		AS line FROM ` + f.Table("sales") + " ORDER BY Id") {
		got = append(got, mssql.String(row[0]))
	}
	want := []string{
		"1|12.35|Zoë|42|2024-02-29|2.3|2024-02-29 13:45:10.123|abc|12.3450",
		"2|-0.01|café|-7|1999-12-31|-2.4|2024-02-29 13:45:11.000|xyz|-0.0050",
		"3|99.99||NULL|NULL|NULL|NULL|NULL|NULL",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the target's rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// What the run created is what plan now derives: no definition change.
	later, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, later, "sales"); p.Outcome != engine.PlanWouldRun || len(p.DefinitionChanges) != 0 || p.Action == nil || *p.Action != engine.ActionTruncateAndSwitch {
		t.Errorf("after the run: outcome %s, action %v, block %+v, changes %s", p.Outcome, p.Action, p.Block, changesText(p.DefinitionChanges))
	}
}

// blocksAndFails plans and runs a project whose one pipeline is blocked,
// and returns the plan's block message and the run's error message.
func blocksAndFails(t *testing.T, f *testdb.Fixture, dir, pipeline string, code engine.PipelineErrorCode, says ...string) {
	t.Helper()
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	block := blockedBy(t, plan, pipeline, code).Block
	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	message := failedWith(t, result, code)
	for _, text := range says {
		if block != nil && !strings.Contains(block.Message, text) {
			t.Errorf("the plan's block does not say %q: %s", text, block.Message)
		}
		if !strings.Contains(message, text) {
			t.Errorf("the run's error does not say %q: %s", text, message)
		}
	}
}

// A column named in columns that the extract lacks is an error in plan and
// in run: columns does not rename.
func TestAnOverrideOfAColumnTheExtractLacksBlocksInPlanAndFailsInRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("items_src") + " (id int NULL, name nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + f.Table("items_src") + " VALUES (1, N'one')")
	dir := projectOf(t, f, map[string]string{"items": fullPipeline(f, "items_src", "items") + `columns:
  ID: {nullable: false}
  Title: {type: nvarchar(40)}
`})
	blocksAndFails(t, f, dir, "items", engine.BlockOverrideColumnMissing, "Title", "lacks", "columns does not rename")
	if exists(t, f, "items") {
		t.Error("the target was created")
	}
}

// An override does not lift a refused datetimeoffset.
func TestAnOverrideDoesNotLiftARefusedDatetimeoffset(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("moments_src") + " (id int NULL, moment datetimeoffset(3) NULL)")
	f.Exec("INSERT INTO " + f.Table("moments_src") + " VALUES (1, '2024-02-29 13:45:10.123 +10:00')")
	dir := projectOf(t, f, map[string]string{"moments": fullPipeline(f, "moments_src", "moments") + `columns:
  moment: {type: datetime2(3)}
`})
	blocksAndFails(t, f, dir, "moments", engine.BlockRefusedType, "column moment is datetimeoffset(3)")
	if exists(t, f, "moments") {
		t.Error("the target was created")
	}
}

// A value that cannot be converted to the declared type fails the pipeline
// run before anything is sent.
func TestAValueThatCannotBeConvertedToTheDeclaredTypeFailsTheRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("counts_src") + " (id int NULL, qty nvarchar(10) NULL)")
	f.Exec("INSERT INTO " + f.Table("counts_src") + " VALUES (1, N'42'), (2, N'many')")
	dir := projectOf(t, f, map[string]string{"counts": fullPipeline(f, "counts_src", "counts") + `columns:
  QTY: {type: int}
`})
	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	message := failedWith(t, result, engine.FailCheckFailed)
	for _, text := range []string{"column qty", "int", "many", "handle the values in the query"} {
		if !strings.Contains(message, text) {
			t.Errorf("the error does not say %q: %s", text, message)
		}
	}
	if exists(t, f, "counts") || exists(t, f, "scoot_load_counts") {
		t.Error("the target or its load table was created")
	}
}

// collated makes a database of the test's own with the given default
// collation, dropped when the test ends, and returns its name.
func collated(t *testing.T, f *testdb.Fixture, collation string) string {
	t.Helper()
	database := testdb.Database() + "_" + f.Schema + "_c"
	f.Exec("CREATE DATABASE " + sqltext.Bracket(database) + " COLLATE " + collation)
	t.Cleanup(func() {
		f.Exec(fmt.Sprintf("ALTER DATABASE %[1]s SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE %[1]s", sqltext.Bracket(database)))
	})
	return database
}

// projectIn is a project whose environment is the given database. The
// source stays the shared test database.
func projectIn(t *testing.T, f *testdb.Fixture, database string, pipelines map[string]string) string {
	t.Helper()
	projectFile := strings.Replace(f.ProjectFile(), "database: "+testdb.Database()+"\n", "database: "+database+"\n", 1)
	if projectFile == f.ProjectFile() {
		t.Fatal("the fixture's project file does not name the test database")
	}
	files := map[string]string{"scoot_project.yaml": projectFile, "sources/src.yaml": f.SourceFile()}
	for name, text := range pipelines {
		files["pipelines/"+name+".yaml"] = text
	}
	return writeProject(t, files)
}

// Where the target database's default code page is multi-byte, a char or
// varchar length is not a count of characters, so any such override is
// refused in plan and in run, and told to declare nchar or nvarchar. A
// column carrying its source's collation is not an override.
func TestACharOrVarcharOverrideIsRefusedInAMultiByteDatabase(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("names_src") + ` (id int NULL, name nvarchar(20) NULL, body nvarchar(max) NULL,
		kept varchar(20) COLLATE Greek_CI_AS NULL)`)
	f.Exec("INSERT INTO " + f.Table("names_src") + " VALUES (1, N'山田', N'長い文章', N'αβγ')")
	pipeline := func(columns string) map[string]string {
		return map[string]string{"names": fmt.Sprintf("source: src\ntable: %s\ntarget: dbo.names\nstrategy: full\ncolumns:\n%s", f.Table("names_src"), columns)}
	}

	database := collated(t, f, "Japanese_CI_AS")

	refused := projectIn(t, f, database, pipeline("  name: {type: varchar(20)}\n  BODY: {type: varchar(max)}\n  id: {type: bigint}\n"))
	blocksAndFails(t, f, refused, "names", engine.BlockMultiByteCodePageOverride,
		"name (varchar(20))", "body (varchar(max))", "Japanese_CI_AS", "932", "nchar or nvarchar")

	// The same database takes Unicode overrides, and a carried collation
	// passes untouched.
	accepted := projectIn(t, f, database, pipeline("  name: {type: nvarchar(30), nullable: false}\n  kept: {nullable: false}\n"))
	result, _, err := runIn(t, f, accepted)
	succeeded(t, result, err)
	want := []string{
		"id int(4,10,0) - NULL",
		"name nvarchar(60,0,0) Japanese_CI_AS NOT NULL",
		"body nvarchar(-1,0,0) Japanese_CI_AS NULL",
		"kept varchar(20,0,0) Greek_CI_AS NOT NULL",
	}
	if got := liveColumns(t, f.Query, database, "dbo.names"); !reflect.DeepEqual(got, want) {
		t.Errorf("the target's columns:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := mssql.String(one(t, f, "SELECT CONCAT(name, N'|', CAST(kept AS nvarchar(20)) COLLATE Japanese_CI_AS) AS line FROM "+sqltext.Bracket(database)+".dbo.names")); got != "山田|αβγ" {
		t.Errorf("the target's row: %s", got)
	}
}

// Section 5 "Collation": adding or removing an override that changes a
// carried collation is a type change, with both collations in full; an
// override whose column already has the database's default collation is no
// change; a change of nullability alone is nullability_changed.
func TestAddingOrRemovingAnOverrideIsADefinitionChangeInPlan(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := f.Table("codes_src")
	f.Exec("CREATE TABLE " + src + ` (id int NULL, carried varchar(10) COLLATE Greek_CI_AS NULL,
		declared varchar(10) COLLATE Greek_CI_AS NULL, plain varchar(10) NULL)`)
	f.Exec("INSERT INTO " + src + " VALUES (1, N'αβγ', 'abc', 'abc')")
	base := fmt.Sprintf("source: src\ntable: %s\ntarget: %s\nstrategy: append\n", src, f.Table("codes"))
	with := func(columns string) string {
		if columns == "" {
			return projectOf(t, f, map[string]string{"codes": base})
		}
		return projectOf(t, f, map[string]string{"codes": base + "columns:\n" + columns})
	}

	first := with("  declared: {type: varchar(10)}\n")
	result, _, err := runIn(t, f, first)
	succeeded(t, result, err)

	// Nothing changed: the overridden column has the database's default
	// collation, which is what an override writes.
	same, err := planIn(t, f, first)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, same, "codes"); p.Outcome != engine.PlanWouldRun || len(p.DefinitionChanges) != 0 {
		t.Errorf("with the same overrides: outcome %s, block %+v, changes %s", p.Outcome, p.Block, changesText(p.DefinitionChanges))
	}
	// An override of a column whose carried collation is the default's is
	// no change either.
	alike, err := planIn(t, f, with("  declared: {type: varchar(10)}\n  PLAIN: {type: varchar(10)}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, alike, "codes"); p.Outcome != engine.PlanWouldRun || len(p.DefinitionChanges) != 0 {
		t.Errorf("an override in the default collation: outcome %s, block %+v, changes %s", p.Outcome, p.Block, changesText(p.DefinitionChanges))
	}

	change := func(code engine.DefinitionChangeCode, column, from string, fromNull bool, to string, toNull bool) engine.DefinitionChange {
		return engine.DefinitionChange{Change: code, Column: &column,
			From: &engine.DefinitionSide{Type: &from, Nullable: &fromNull}, To: &engine.DefinitionSide{Type: &to, Nullable: &toNull}}
	}
	// One override added over a carried collation, one removed, and one of
	// nullability alone.
	changed, err := planIn(t, f, with("  Carried: {type: varchar(10)}\n  ID: {nullable: false}\n"))
	if err != nil {
		t.Fatal(err)
	}
	p := blockedBy(t, changed, "codes", engine.BlockDefinitionChangeNeedsFullRefresh)
	want := []engine.DefinitionChange{
		change(engine.ChangeNullabilityChanged, "id", "int", true, "int", false),
		change(engine.ChangeTypeChanged, "carried", "varchar(10) COLLATE Greek_CI_AS", true, "varchar(10) COLLATE "+cp1252, true),
		change(engine.ChangeTypeChanged, "declared", "varchar(10) COLLATE "+cp1252, true, "varchar(10) COLLATE Greek_CI_AS", true),
	}
	if !reflect.DeepEqual(p.DefinitionChanges, want) {
		t.Errorf("definition changes:%s\nwant:%s", changesText(p.DefinitionChanges), changesText(want))
	}
}

// SQL Server's metadata spells some types differently from how T-SQL lets
// them be written (float(24) is real, a bare decimal is decimal(18,0)). An
// override written either way must not show as a definition change once the
// column exists.
func TestAnOverrideTypeSQLServerSpellsDifferentlyIsNoDefinitionChange(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("spelt_src") + " (a nvarchar(20) NULL, b nvarchar(20) NULL, c nvarchar(20) NULL, d nvarchar(20) NULL, e nvarchar(20) NULL, g nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + f.Table("spelt_src") + " VALUES (N'1.5', N'2.5', N'3', N'4', N'12:34:56', N'6')")
	dir := projectOf(t, f, map[string]string{"spelt": appendPipeline(f, "spelt_src", "spelt") + `columns:
  a: {type: float(53)}
  b: {type: float(24)}
  c: {type: decimal}
  d: {type: decimal(10)}
  e: {type: time}
  g: {type: numeric}
`})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)

	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, plan, "spelt"); p.Outcome != engine.PlanWouldRun || len(p.DefinitionChanges) != 0 {
		t.Errorf("the plan of a second run: outcome %s, block %+v, changes %v; want an insert with no definition change", p.Outcome, p.Block, changesOf(p))
	}
	result, _, err = runIn(t, f, dir)
	succeeded(t, result, err)
}
