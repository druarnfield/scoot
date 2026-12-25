package local_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// bookings makes the two source tables the query tests join: customers,
// whose name is a code-page string, and their orders.
func bookings(f *testdb.Fixture) {
	f.Exec("CREATE TABLE " + f.Table("customers") + " (id int NOT NULL, name varchar(40) COLLATE Greek_CI_AS NOT NULL, region nchar(2) NOT NULL)")
	f.Exec("CREATE TABLE " + f.Table("orders") + " (id int NOT NULL, customer_id int NOT NULL, amount decimal(18,4) NOT NULL, placed_at datetime2(7) NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("customers") + " VALUES (1, N'Αθηνά', N'GR'), (2, N'Zoe', N'UK'), (3, N'Nobody', N'FR')")
	f.Exec("INSERT INTO " + f.Table("orders") + ` VALUES
		(10, 1, 12.3456, '2024-02-29 23:59:59.9999999'), (11, 1, 0.005, '2024-03-01 00:00:00'),
		(20, 2, -7.5, '2023-12-31 12:00:00'), (99, 4, 1, '2020-01-01 00:00:00')`)
}

// bookingsQuery is a join with renames and casts, written as an author
// would: comments, line breaks, a trailing semicolon.
func bookingsQuery(f *testdb.Fixture) string {
	return `-- one row for each order of a known customer
SELECT o.id AS [Order Id],
       CAST(c.name AS nvarchar(40)) AS [Customer Name],
       c.region AS Region,
       CAST(o.amount AS decimal(9,2)) AS Amount,
       CAST(o.placed_at AS date) AS [Placed On],
       o.amount * 2 AS doubled
FROM ` + f.Table("orders") + ` AS o
JOIN ` + f.Table("customers") + ` AS c ON c.id = o.customer_id; /* no orphans */
`
}

// queryPipeline is a pipeline with an inline query, as a YAML block.
func queryPipeline(f *testdb.Fixture, query, target, rest string) string {
	return "source: src\nquery: |\n  " + strings.ReplaceAll(strings.TrimRight(query, "\n"), "\n", "\n  ") +
		"\ntarget: " + f.Table(target) + "\n" + rest
}

// booked is every row of a bookings target, rendered by the server, in order.
func booked(f *testdb.Fixture, table string) []string {
	rows := f.Query(`SELECT CONCAT([Order Id], N'|', [Customer Name], N'|', Region, N'|', Amount, N'|', CONVERT(nvarchar(10), [Placed On], 23), N'|', doubled) AS r
		FROM ` + f.Table(table) + " ORDER BY [Order Id], Amount")
	out := []string{}
	for _, r := range rows {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

// The definition a describe of bookingsQuery gives, by SQL Server's rules.
var bookingsDefinition = []engine.DefinitionColumn{
	{Column: "Order Id", Type: "int", Nullable: true},
	{Column: "Customer Name", Type: "nvarchar(40)", Nullable: true},
	{Column: "Region", Type: "nchar(2)", Nullable: true},
	{Column: "Amount", Type: "decimal(9,2)", Nullable: true},
	{Column: "Placed On", Type: "date", Nullable: true},
	{Column: "doubled", Type: "decimal(20,4)", Nullable: true},
}

var bookingsRows = []string{
	"10|Αθηνά|GR|12.35|2024-02-29|24.6912",
	"11|Αθηνά|GR|0.01|2024-03-01|0.0100",
	"20|Zoe|UK|-7.50|2023-12-31|-15.0000",
}

// A query pipeline's target is defined by the description of the query's
// result, and the join loads under each strategy. An inline query and a query file are the same pipeline.
func TestAJoinWithRenamesAndCastsLoadsUnderEachStrategy(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bookings(f)
	files := map[string]string{
		"scoot_project.yaml":           f.ProjectFile(),
		"sources/src.yaml":             f.SourceFile(),
		"pipelines/whole.yaml":         queryPipeline(f, bookingsQuery(f), "whole", "strategy: full\n"),
		"pipelines/added.yaml":         "source: src\nquery_file: finance/bookings.sql\ntarget: " + f.Table("added") + "\nstrategy: append\n",
		"pipelines/grouped.yaml":       queryPipeline(f, bookingsQuery(f), "grouped", "strategy: group_replace\ngroup_by: [region]\n"),
		"pipelines/merged.yaml":        "source: src\nquery_file: finance/bookings.sql\ntarget: " + f.Table("merged") + "\nstrategy: merge\nkey: [order id]\n",
		"queries/finance/bookings.sql": bookingsQuery(f),
	}
	dir := writeProject(t, files)

	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"whole", "added", "grouped", "merged"} {
		p := planned(t, plan, name)
		if p.Outcome != engine.PlanWouldRun || !p.FirstRun || !reflect.DeepEqual(p.Definition, bookingsDefinition) {
			t.Errorf("plan of %s: outcome %s, block %+v, definition %+v", name, p.Outcome, p.Block, p.Definition)
		}
	}
	if got := planned(t, plan, "grouped").GroupBy; !reflect.DeepEqual(got, []string{"Region"}) {
		t.Errorf("group_by is shown as %v, want the extract's spelling", got)
	}

	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the first run %s: %s", result.Outcome, outcomes(result))
	}
	for _, name := range []string{"whole", "added", "grouped", "merged"} {
		if got := booked(f, name); !reflect.DeepEqual(got, bookingsRows) {
			t.Errorf("%s after the first run:\n got %q\nwant %q", name, got, bookingsRows)
		}
	}
	wantColumns := []string{"Order Id int null", "Customer Name nvarchar(40) null", "Region nchar null", "Amount decimal(9,2) null", "Placed On date null", "doubled decimal(20,4) null"}
	if got := columnsOf(t, f, "added"); !reflect.DeepEqual(got, wantColumns) {
		t.Errorf("columns of the target:\n got %q\nwant %q", got, wantColumns)
	}

	// The source moves on: the Greek customer's orders are restated, the
	// UK one's are untouched, and a French order appears.
	f.Exec("DELETE FROM " + f.Table("orders") + " WHERE id = 11")
	f.Exec("UPDATE " + f.Table("orders") + " SET amount = 100 WHERE id = 10")
	f.Exec("DELETE FROM " + f.Table("orders") + " WHERE id = 20")
	f.Exec("INSERT INTO " + f.Table("orders") + " VALUES (30, 3, 3, '2025-01-01 00:00:00')")
	now := []string{"10|Αθηνά|GR|100.00|2024-02-29|200.0000", "30|Nobody|FR|3.00|2025-01-01|6.0000"}

	// Each pipeline runs again, its definition unchanged.
	plan, err = planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, action := range map[string]engine.Action{
		"whole": engine.ActionTruncateAndSwitch, "added": engine.ActionInsert, "grouped": engine.ActionReplaceGroups, "merged": engine.ActionMerge,
	} {
		p := planned(t, plan, name)
		if p.Action == nil || *p.Action != action || len(p.DefinitionChanges) != 0 {
			t.Errorf("plan of a later run of %s: action %v, block %+v, changes %+v; want %s and no change", name, p.Action, p.Block, p.DefinitionChanges, action)
		}
	}
	result, _, err = runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != engine.OutcomeSucceeded {
		for _, p := range result.Pipelines {
			t.Logf("%s: %+v", p.Pipeline, p.Error)
		}
		t.Fatalf("the later run %s: %s", result.Outcome, outcomes(result))
	}
	for name, want := range map[string][]string{
		// Full: the table holds the current extract and nothing else.
		"whole": now,
		// Append: every extracted row is added.
		"added": {bookingsRows[0], now[0], bookingsRows[1], bookingsRows[2], now[1]},
		// Group replace: GR is replaced, FR arrives, and UK, absent from the extract, is left alone.
		"grouped": {now[0], bookingsRows[2], now[1]},
		// Merge: order 10 is replaced, 30 is added, and 11 and 20, deleted at the source, stay.
		"merged": {now[0], bookingsRows[1], bookingsRows[2], now[1]},
	} {
		if got := booked(f, name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s after the later run:\n got %q\nwant %q", name, got, want)
		}
	}
}

// The query goes to the source exactly as the author wrote it: scoot adds
// nothing around it and changes nothing in it.
func TestAQueryIsSentToTheSourceAsWritten(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bookings(f)
	query := bookingsQuery(f)
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    f.ProjectFile(),
		"sources/src.yaml":      f.SourceFile(),
		"pipelines/booked.yaml": "source: src\nquery_file: bookings.sql\ntarget: " + f.Table("booked") + "\nstrategy: full\n",
		"queries/bookings.sql":  query,
	})
	sink := &events{}
	eng := local.New(engine.Options{LookupEnv: env(f.Env()), Sink: sink, MinLevel: engine.LevelDebug})
	result, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	succeeded(t, result, err)
	var sent int
	for _, ev := range sink.list {
		if ev.Event == engine.EventLog && ev.Level == engine.LevelDebug && ev.Message == query {
			sent++
		}
	}
	if sent != 1 {
		t.Errorf("the query was sent as written %d times, want once as the extract", sent)
	}
}

// Plan describes a query and never runs it: this one fails on its first row.
func TestPlanOfAQueryPipelineReadsNoSourceRow(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bookings(f)
	dir := projectOf(t, f, map[string]string{"ratios": queryPipeline(f,
		"SELECT o.id, 1 / (o.id - o.id) AS ratio FROM "+f.Table("orders")+" AS o", "ratios", "strategy: full\n")})
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := planned(t, plan, "ratios")
	want := []engine.DefinitionColumn{{Column: "id", Type: "int", Nullable: true}, {Column: "ratio", Type: "int", Nullable: true}}
	if p.Outcome != engine.PlanWouldRun || !reflect.DeepEqual(p.Definition, want) {
		t.Errorf("outcome %s, block %+v, definition %+v", p.Outcome, p.Block, p.Definition)
	}
	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	if message := failedWith(t, result, engine.FailExtractFailed); !strings.Contains(message, "Divide by zero") {
		t.Errorf("the run's error does not carry the source's: %s", message)
	}
}

// blockedAndFailed plans and runs a one-pipeline project that must be
// blocked in plan and fail in run with the same code, and returns both
// messages. Nothing may be created.
func blockedAndFailed(t *testing.T, f *testdb.Fixture, dir, pipeline string, code engine.PipelineErrorCode) (string, string) {
	t.Helper()
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	block := blockedBy(t, plan, pipeline, code).Block
	if block == nil {
		t.FailNow()
	}
	result, _, err := runIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	message := failedWith(t, result, code)
	if exists(t, f, pipeline) {
		t.Error("the target was created")
	}
	return block.Message, message
}

// A char, varchar or text column of a query's result in a collation that is
// not UTF-8 is refused, each column named with the cast to write. With the
// cast written, the column lands as the Unicode type and holds its text.
func TestACodePageStringInAQueryIsRefusedWithTheCastToWrite(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("people") + ` (id int NOT NULL, name varchar(40) COLLATE Greek_CI_AS NULL, code char(3) NULL,
		bio text COLLATE Greek_CI_AS NULL, alias varchar(20) COLLATE Latin1_General_100_CI_AS_SC_UTF8 NULL, title nvarchar(20) NULL)`)
	f.Exec("INSERT INTO " + f.Table("people") + " VALUES (1, N'Αθηνά', 'ab', N'θεά', N'Ζωή 😀', N'κυρία')")
	dir := projectOf(t, f, map[string]string{"landed": queryPipeline(f,
		"SELECT p.id, p.name AS [Full Name], p.code, p.bio, p.alias, p.title FROM "+f.Table("people")+" AS p", "landed", "strategy: full\n")})

	block, message := blockedAndFailed(t, f, dir, "landed", engine.BlockCodePageStringInQuery)
	for _, text := range []string{
		"column Full Name is varchar(40) COLLATE Greek_CI_AS: write CAST(<expression> AS nvarchar(40)) AS [Full Name]",
		"column code is char(3) COLLATE SQL_Latin1_General_CP1_CI_AS: write CAST(<expression> AS nchar(3)) AS [code]",
		"column bio is text COLLATE Greek_CI_AS: write CAST(<expression> AS nvarchar(max)) AS [bio]",
	} {
		if !strings.Contains(block, text) {
			t.Errorf("the plan's block does not say %q: %s", text, block)
		}
		if !strings.Contains(message, text) {
			t.Errorf("the run's error does not say %q: %s", text, message)
		}
	}
	for _, text := range []string{"column alias", "column title", "column id"} {
		if strings.Contains(block, text) {
			t.Errorf("the block names a column that is no code-page string (%s): %s", text, block)
		}
	}

	// The casts the message gives, written: the pipeline runs, the cast
	// columns are Unicode, and the UTF-8 column keeps its type and collation.
	dir = projectOf(t, f, map[string]string{"landed": queryPipeline(f,
		"SELECT p.id, CAST(p.name AS nvarchar(40)) AS [Full Name], CAST(p.code AS nchar(3)) AS [code], CAST(p.bio AS nvarchar(max)) AS [bio], p.alias, p.title FROM "+
			f.Table("people")+" AS p", "landed", "strategy: full\n")})
	plan, err := planIn(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.DefinitionColumn{
		{Column: "id", Type: "int", Nullable: true}, {Column: "Full Name", Type: "nvarchar(40)", Nullable: true},
		{Column: "code", Type: "nchar(3)", Nullable: true}, {Column: "bio", Type: "nvarchar(max)", Nullable: true},
		{Column: "alias", Type: "varchar(20) COLLATE Latin1_General_100_CI_AS_SC_UTF8", Nullable: true},
		{Column: "title", Type: "nvarchar(20)", Nullable: true},
	}
	if p := planned(t, plan, "landed"); !reflect.DeepEqual(p.Definition, want) {
		t.Errorf("definition %+v, block %+v", p.Definition, p.Block)
	}
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)
	got := mssql.String(one(t, f, "SELECT CONCAT([Full Name], N'|', code, N'|', bio, N'|', CAST(alias AS nvarchar(20)) COLLATE DATABASE_DEFAULT, N'|', title) FROM "+f.Table("landed")))
	if got != "Αθηνά|ab |θεά|Ζωή 😀|κυρία" {
		t.Errorf("the target holds %q", got)
	}
}

// A query the source rejects blocks the pipeline with the source's own
// error text, whatever is wrong with it.
func TestAQueryTheSourceRejectsIsSourceMetadataFailed(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	bookings(f)
	for name, c := range map[string]struct{ query, says string }{
		"missing_table":  {"SELECT id FROM " + f.Table("no_such_table"), "Invalid object name '" + f.Table("no_such_table") + "'"},
		"missing_column": {"SELECT o.no_such_column FROM " + f.Table("orders") + " AS o", "Invalid column name 'no_such_column'"},
		"bad_syntax":     {"SELECT id FROM WHERE", "Incorrect syntax near the keyword 'WHERE'"},
		"no_result":      {"DELETE FROM " + f.Table("orders"), "returns no result set"},
		"no_name":        {"SELECT o.id, o.amount * 2 FROM " + f.Table("orders") + " AS o", "column 2 has no name"},
	} {
		dir := projectOf(t, f, map[string]string{name: queryPipeline(f, c.query, name, "strategy: full\n")})
		block, message := blockedAndFailed(t, f, dir, name, engine.BlockSourceMetadataFailed)
		for _, text := range []string{c.says, "the query", "src"} {
			if !strings.Contains(block, text) {
				t.Errorf("%s: the plan's block does not say %q: %s", name, text, block)
			}
			if !strings.Contains(message, text) {
				t.Errorf("%s: the run's error does not say %q: %s", name, text, message)
			}
		}
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("orders"))); n != 4 {
		t.Errorf("the source holds %d orders, want the 4 it had: a query was run to describe it", n)
	}
}

// The types refused of a table are refused of a query's result, and a query
// file is named in what the author is told.
func TestARefusedTypeInAQueryBlocksAsItDoesForATable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("places_src") + ` (id int NOT NULL, seen datetimeoffset(3) NULL, anything sql_variant NULL,
		node hierarchyid NULL, place geography NULL, shape geometry NULL)`)
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":     f.ProjectFile(),
		"sources/src.yaml":       f.SourceFile(),
		"pipelines/places.yaml":  "source: src\nquery_file: geo/places.sql\ntarget: " + f.Table("places") + "\nstrategy: append\n",
		"queries/geo/places.sql": fmt.Sprintf("SELECT p.id, p.seen AS [Seen At], p.anything, p.node, p.place, p.shape, SYSDATETIMEOFFSET() AS loaded FROM %s AS p\n", f.Table("places_src")),
	})
	block, message := blockedAndFailed(t, f, dir, "places", engine.BlockRefusedType)
	for _, text := range []string{"queries/geo/places.sql", "column Seen At is datetimeoffset(3)", "column anything is sql_variant", "column node is hierarchyid",
		"column place is geography", "column shape is geometry", "column loaded is datetimeoffset(7)", "cast or drop the column in a query"} {
		if !strings.Contains(block, text) {
			t.Errorf("the plan's block does not say %q: %s", text, block)
		}
		if !strings.Contains(message, text) {
			t.Errorf("the run's error does not say %q: %s", text, message)
		}
	}
}
