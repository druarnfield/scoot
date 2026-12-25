package local_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// watermarkedQuery is a merge by id of a query of a source, past the watermark
// column.
func watermarkedQuery(f *testdb.Fixture, source, query, target, watermark string) string {
	return strings.Replace(queryPipeline(f, query, target, "strategy: merge\nkey: [id]\nwatermark: "+watermark+"\n"), "source: src", "source: "+source, 1)
}

// A query is read on from the watermark as a table is, a tie at it included,
// on every type family of each kind of source, whatever comment ends it.
func TestAMergeOfASQLServerQueryReadsOnFromItsWatermark(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	types := []watermarkedType{
		{"int", "5", "10", "11", "10", 1},
		{"decimal(38,10)", "2", "1234567890123456789012345678.0000000001", "1234567890123456789012345678.0000000002", "1234567890123456789012345678.0000000001", 1},
		{"date", "'2026-12-01'", "'2026-12-20'", "'2026-12-21'", "2026-12-20 00:00:00.000000", 1},
		{"datetime", "'2026-12-01'", "'2026-12-20T10:00:00.003'", "'2026-12-20T10:00:00.007'", "2026-12-20 10:00:00.003333", 1},
		{"datetime2(3)", "'2026-12-01'", "'2026-12-20T10:00:00.123'", "'2026-12-20T10:00:00.124'", "2026-12-20 10:00:00.123000", 1},
		{"datetime2(7)", "'2026-12-01'", "'2026-12-20T10:00:00.1234567'", "'2026-12-20T10:00:00.1234568'", "2026-12-20 10:00:00.123456", 3},
	}
	files := map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": f.SourceFile()}
	table := func(i int) string { return f.Table(fmt.Sprintf("src_%02d", i)) }
	for i, c := range types {
		f.Exec("CREATE TABLE " + table(i) + " (id int NOT NULL, note nvarchar(5) NOT NULL, mark " + c.typ + " NOT NULL)")
		name := fmt.Sprintf("dst_%02d", i)
		query := "SELECT s.id, s.note, s.mark AS [Mark of]\nFROM " + table(i) + " AS s -- newest last"
		files["pipelines/"+name+".yaml"] = watermarkedQuery(f, "src", query, name, "mark of")
		if i%2 == 1 {
			// Every other one from a query file, which no line break ends.
			files["pipelines/"+name+".yaml"] = "source: src\nquery_file: " + name + ".sql\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: mark of\n"
			files["queries/"+name+".sql"] = query
		}
	}
	dir := writeProject(t, files)
	tiesOfEachType(t, f, types,
		func(i, id int, note, value string) {
			f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, N'%s', %s)", table(i), id, note, value))
		},
		func(i, id int, note string) {
			f.Exec(fmt.Sprintf("UPDATE %s SET note = N'%s' WHERE id = %d", table(i), note, id))
		},
		func() engine.RunResult {
			result, sink, err := runIn(t, f, dir)
			if err != nil {
				t.Fatal(err)
			}
			if got := warned(sink); got != nil {
				t.Errorf("warnings of a query that did not change: %q", got)
			}
			return result
		})
}

func TestAMergeOfAnOracleQueryReadsOnFromItsWatermark(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	early := at("2026-12-01 00:00:00.0")
	types := []watermarkedType{
		{"NUMBER(10)", "5", "10", "11", "10", 1},
		{"NUMBER(38)", "5", "99999999999999999999999999999999999998", "99999999999999999999999999999999999999", "99999999999999999999999999999999999998", 1},
		{"NUMBER(10,2)", "-20", "-1.51", "-1.5", "-1.51", 1},
		{"NUMBER(10,-2)", "100", "1200", "1300", "1200", 1},
		{"NUMBER(5,5)", "-0.75", "-0.5", "-0.49999", "-0.50000", 1},
		// Read to ten places, and rounded up to them.
		{"NUMBER", "1", "2.00000000006", "2.00000000007", "2.0000000001", 3},
		{"DATE", early, at("2026-12-20 10:00:00.0"), at("2026-12-20 10:00:01.0"), "2026-12-20 10:00:00.000000", 1},
		{"TIMESTAMP(3)", early, at("2026-12-20 10:00:00.123"), at("2026-12-20 10:00:00.124"), "2026-12-20 10:00:00.123000", 1},
		{"TIMESTAMP(9)", early, at("2026-12-20 10:00:00.123456788"), at("2026-12-20 10:00:00.123456789"), "2026-12-20 10:00:00.123456", 3},
	}
	files := map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/ora.yaml": o.SourceFile()}
	var tables []string
	for i, c := range types {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ+" NOT NULL")
		tables = append(tables, table)
		name := fmt.Sprintf("dst_%02d", i)
		query := "SELECT s.ID, s.NOTE, s.MARK AS \"Mark of\"\nFROM " + table + " s -- newest last"
		files["pipelines/"+name+".yaml"] = watermarkedQuery(f, "ora", query, name, "mark of")
		if i%2 == 1 {
			files["pipelines/"+name+".yaml"] = "source: ora\nquery_file: " + name + ".sql\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: mark of\n"
			files["queries/"+name+".sql"] = query
		}
	}
	dir := writeProject(t, files)
	vars := f.Env()
	for name, value := range o.Env() {
		vars[name] = value
	}
	tiesOfEachType(t, f, types,
		func(i, id int, note, value string) {
			o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, '%s', %s)", tables[i], id, note, value))
		},
		func(i, id int, note string) {
			o.Exec(fmt.Sprintf("UPDATE %s SET NOTE = '%s' WHERE ID = %d", tables[i], note, id))
		},
		func() engine.RunResult {
			result, err := oracleRun(t, vars, dir)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}

// What Oracle takes as the source of a SELECT it takes with the filter as
// well: a WITH, an ORDER BY, and the columns scoot already wraps a query for.
// Read on from a watermark, every row has the values a read of every row gives
// it, an empty LOB, a NULL one and a NULL row id among them.
func TestAnOracleQueryThatIsWrappedAnywayKeepsItsValuesPastAWatermark(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("SRC", `ID NUMBER(9) NOT NULL, CHANGED DATE, BODY CLOB, NBODY NCLOB, SCAN BLOB, RID ROWID, URID UROWID, JS JSON,
		TL TIMESTAMP(6) WITH LOCAL TIME ZONE`)
	insert := func(id int, changed, rest string) {
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, %s, %s)", table, id, changed, rest))
	}
	const (
		full = `'a clob', N'Zoë', HEXTORAW('00FF10'), 'AAAAAAAAAAAAAAAAAB', 'AAAAAAAAAAAAAAAAAC', '{"a":1}', TIMESTAMP '2024-03-05 12:34:56.123456 +05:00'`
		// An empty LOB is not a NULL.
		empty = `EMPTY_CLOB(), EMPTY_CLOB(), EMPTY_BLOB(), NULL, NULL, NULL, TIMESTAMP '1900-03-05 00:00:00.000001 -08:00'`
		null  = `NULL, NULL, NULL, NULL, NULL, NULL, NULL`
	)
	insert(1, "DATE '2026-12-01'", full)
	insert(2, "DATE '2026-12-20'", empty)
	insert(3, "NULL", null)

	const columns = "ID, CHANGED, BODY, NBODY, SCAN, RID, URID, JS, TL"
	queries := map[string]string{
		"plain":   "SELECT " + columns + " FROM " + table,
		"ordered": "SELECT " + columns + " FROM " + table + "\nORDER BY CHANGED DESC, ID -- newest first",
		"named":   "WITH picked AS (SELECT * FROM " + table + ")\nSELECT " + columns + " FROM picked",
		"both":    "-- all\nWITH picked AS (SELECT * FROM " + table + ")\nSELECT " + columns + " FROM picked ORDER BY ID",
	}
	pipelines := map[string]string{}
	for name, query := range queries {
		pipelines["past_"+name] = watermarkedQuery(f, "ora", query, "past_"+name, "changed")
	}
	pipelines["whole"] = strings.Replace(watermarkedQuery(f, "ora", queries["plain"], "whole", "changed"), "watermark: changed\n", "", 1)
	dir, vars := oracleProject(t, f, o, pipelines)
	run := func(read int64) {
		t.Helper()
		result, err := oracleRun(t, vars, dir)
		everySucceeded(t, result, err)
		for _, p := range result.Pipelines {
			if p.Pipeline != "whole" && *p.RowsExtracted != read {
				t.Errorf("%s: read %d rows, want %d", p.Pipeline, *p.RowsExtracted, read)
			}
		}
	}
	run(3)
	insert(4, "DATE '2026-12-20'", full)
	insert(5, "DATE '2026-12-21'", empty)
	insert(6, "DATE '2026-12-22'", null)
	// The two at the watermark, the two past it and the one with no value.
	run(5)

	rows := func(target string) string {
		t.Helper()
		var out []string
		for id := 1; id <= 6; id++ {
			out = append(out, fmt.Sprint(id, values(t, f, target, fmt.Sprint(id), "CONVERT(nvarchar(30), CHANGED, 126)",
				"N'[' + BODY + N']'", "N'[' + NBODY + N']'", "CONVERT(nvarchar(100), SCAN, 1)", "RID", "URID", "JS", "CONVERT(nvarchar(40), TL, 127)")))
		}
		return strings.Join(out, "\n")
	}
	want := rows("whole")
	for _, says := range []string{"[a clob]", "[]", "0x00FF10", "AAAAAAAAAAAAAAAAAB", `{"a":1}`, "2024-03-05T07:34:56.123456"} {
		if !strings.Contains(want, says) {
			t.Fatalf("the rows read without a watermark lack %s:\n%s", says, want)
		}
	}
	for name := range queries {
		if got := rows("past_" + name); got != want {
			t.Errorf("%s: past a watermark the rows are\n%s\nand without one\n%s", name, got, want)
		}
	}
}

// SQL Server does not take a WITH or an outer ORDER BY as the source of a
// SELECT. Plan and run refuse each, on a first run already, and say what to
// do; an error of the query's own is still the source's.
func TestASQLServerQueryThatCannotBeReadPastAWatermarkIsRefused(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01')")
	from := f.Table("src")
	for query, says := range map[string]string{
		"WITH recent AS (SELECT * FROM " + from + ")\nSELECT id, note, changed_at FROM recent": "write the WITH as a subquery",
		"SELECT id, note, changed_at FROM " + from + "\nORDER BY changed_at":                   "take the ORDER BY out",
	} {
		dir := projectOf(t, f, map[string]string{"dst": watermarkedQuery(f, "src", query, "dst", "changed_at")})
		plan, run := blockedAndFailed(t, f, dir, "dst", engine.BlockInvalidWatermark)
		if run != plan || !strings.Contains(run, says) || !strings.Contains(run, "the watermark of dst cannot be used with the query") {
			t.Errorf("%s: run says %q and plan %q, want both to say %q", query, run, plan, says)
		}
	}
	dir := projectOf(t, f, map[string]string{"dst": watermarkedQuery(f, "src", "SELECT nothing FROM "+from+" ORDER BY nothing", "dst", "changed_at")})
	if plan, _ := blockedAndFailed(t, f, dir, "dst", engine.BlockSourceMetadataFailed); !strings.Contains(plan, "Invalid column name 'nothing'") {
		t.Errorf("a query with an error of its own: %s", plan)
	}
	// With no watermark the same queries are sent as written, and load.
	dir = projectOf(t, f, map[string]string{"dst": queryPipeline(f, "SELECT id, note, changed_at FROM "+from+"\nORDER BY changed_at", "dst", "strategy: merge\nkey: [id]\n")})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)
}

// A widened query, another table and another source each warn once, in plan and
// in the run, and read on from the watermark. The same query with other line
// endings is no change.
func TestAChangedSourceTableOrQueryWarnsOnceAndReadsOn(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02'), (3, N'x', '2026-01-01'), (4, N'x', '2026-01-03')")
	f.Exec("CREATE VIEW " + f.Table("other") + " AS SELECT * FROM " + f.Table("src"))
	project := func(pipeline, query string) string {
		return writeProject(t, map[string]string{
			"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": f.SourceFile(), "sources/moved.yaml": f.SourceFile(),
			"pipelines/dst.yaml": pipeline, "queries/orders.sql": query,
		})
	}
	const rest = "\nstrategy: merge\nkey: [id]\nwatermark: changed_at\n"
	filed := "source: src\nquery_file: orders.sql\ntarget: " + f.Table("dst") + rest
	narrow := "SELECT id, note, changed_at\nFROM " + f.Table("src") + "\nWHERE note = N'a'\n"
	wide := strings.Replace(narrow, "WHERE note = N'a'\n", "", 1)
	const on = "is not loaded until it changes"
	for i, c := range []struct {
		dir string
		// says is what the one warning says; nil when there is none.
		says []string
		// held is what the target then holds.
		held string
	}{
		{project(filed, narrow), nil, "1a 2a"},
		{project(filed, strings.ReplaceAll(narrow, "\n", "\r\n")), nil, "1a 2a"},
		{project(filed, "\uFEFF"+narrow), nil, "1a 2a"},
		// Row 3, which the wider query brings in below the watermark, stays out.
		{project(filed, wide), []string{"the query file queries/orders.sql is not the text", on}, "1a 2a 4x"},
		{project(filed, wide+"-- every note\n"), []string{"an edited comment counts", on}, "1a 2a 4x"},
		{project("source: src\ntable: "+f.Table("src")+"\ntarget: "+f.Table("dst")+rest, wide), []string{"was a query", "is now " + f.Table("src"), on}, "1a 2a 4x"},
		{project("source: src\ntable: "+f.Table("other")+"\ntarget: "+f.Table("dst")+rest, wide), []string{"was " + f.Table("src"), "is now " + f.Table("other"), on}, "1a 2a 4x"},
		{project("source: moved\ntable: "+f.Table("other")+"\ntarget: "+f.Table("dst")+rest, wide), []string{"of the source src", "of the source moved", on}, "1a 2a 4x"},
	} {
		for _, again := range []bool{false, true} {
			plan, err := planIn(t, f, c.dir)
			if err != nil {
				t.Fatal(err)
			}
			var planned []string
			for _, w := range plan.Pipelines[0].Warnings {
				if w.Code != engine.WarnSourceChanged {
					t.Errorf("change %d: the plan warns of %s: %s", i, w.Code, w.Message)
				}
				planned = append(planned, w.Message)
			}
			result, sink, err := runIn(t, f, c.dir)
			p := succeeded(t, result, err)
			if got := warned(sink); !slices.Equal(got, planned) {
				t.Errorf("change %d: the run warns %q and the plan %q", i, got, planned)
			}
			switch {
			case c.says == nil || again:
				if planned != nil {
					t.Errorf("change %d, again %t: warnings %q, want none", i, again, planned)
				}
			case len(planned) != 1:
				t.Errorf("change %d: warnings %q, want one", i, planned)
			default:
				says(t, planned[0], c.says...)
			}
			if first := i == 0 && !again; !first && p.Watermark.Reason != engine.ReadFromRecord {
				t.Errorf("change %d: read for %s, want from the record", i, p.Watermark.Reason)
			}
			if got := idsIn(f, "dst"); got != c.held {
				t.Errorf("change %d: the target holds %s, want %s", i, got, c.held)
			}
		}
	}
}

// pinnedQuery is pinned for a query of a table. The query stays as it is when
// the type of the table's column changes, so it warns of nothing.
func pinnedQuery(source, table, target, pin string) string {
	return "source: " + source + "\nquery: |\n  SELECT s.id, s.mark\n  FROM " + table + " s -- newest last\ntarget: " + target +
		"\nstrategy: merge\nkey: [id]\nwatermark: mark\ncolumns:\n  mark:\n    type: " + pin + "\n"
}

// A query whose watermark column changes type within its family loses no row
// and does not stop, as a table does not: a number recorded as 10.50 whose
// column is now a whole number among them.
func TestAMergeOfAQueryReadsOnWhenASQLServerWatermarkChangesType(t *testing.T) {
	t.Parallel()
	const day, number = "datetime2(6)", "decimal(38,10)"
	cases := []changedType{
		{"decimal(9,2)", "int", "1", "10.50", number},
		{"decimal(9,2)", "int", "-20", "-1.51", number},
		{"money", "int", "1", "10.4999", "decimal(38,4)"},
		{"datetime", "datetime2(7)", "'2026-12-01'", "'2026-12-20T10:00:00.003'", day},
		{"datetime2(7)", "datetime", "'2026-12-01'", "'2026-12-20T10:00:00.0049999'", day},
		{"datetime2(3)", "date", "'2026-12-01'", "'2026-12-20T10:00:00.600'", day},
	}
	readsOnAfterASQLServerTypeChange(t, cases, pinnedQuery)
}

func TestAMergeOfAQueryReadsOnWhenAnOracleWatermarkChangesType(t *testing.T) {
	t.Parallel()
	const day, number = "datetime2(6)", "decimal(38,10)"
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	early := at("2026-12-01 00:00:00.0")
	cases := []changedType{
		{"NUMBER(10,2)", "NUMBER(10)", "1", "10.50", number},
		{"NUMBER(10,2)", "NUMBER(10)", "-20", "-1.51", number},
		{"NUMBER", "NUMBER(20,3)", "1", "2.00049999996", number},
		{"DATE", "TIMESTAMP(6)", early, at("2026-12-20 10:00:00.0"), day},
		{"TIMESTAMP(6)", "DATE", early, at("2026-12-20 10:00:00.6"), day},
		{"TIMESTAMP(9)", "TIMESTAMP(6)", early, at("2026-12-20 10:00:00.123456789"), day},
	}
	readsOnAfterAnOracleTypeChange(t, cases, pinnedQuery)
}
